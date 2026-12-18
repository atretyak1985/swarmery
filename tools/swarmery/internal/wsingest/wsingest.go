// Package wsingest is the phase-3.5 workspace ingester: a READ-ONLY scanner
// over the agent-work.sh workspace repo
// ($AGENT_WORKSPACE_ROOT/<slug>/workspace/{working,archive}) that indexes
// task cards into the tasks table and stitches them to telemetry sessions
// (task_sessions, explicit via logs/sessions.md + heuristic via cwd/time
// overlap). It NEVER writes to the workspace — its only output is DB rows
// (plus the optional NotifyPlan callback on plan-hash changes). Scans run
// periodically AND on debounced fsnotify events over the indexed task dirs
// (plans-page-lifecycle phase 1).
//
// Tolerant by contract: a broken card, missing README field, junk id in
// logs/sessions.md, or an unmapped workspace warns and degrades — one bad
// workspace never stops the scan.
package wsingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/workaround"
)

// DefaultRescanInterval is the fallback periodic rescan cadence. Workspace
// cards change on human/agent cadence, not telemetry cadence — 60s is plenty
// as the convergence net behind the fsnotify watcher Run sets up
// (plans-page-lifecycle phase 1 revoked the earlier E-lite "no fsnotify"
// decision: plan checkbox flips now reach the DB, and the plan_updated WS
// message, within ~1 s instead of on the next tick).
const DefaultRescanInterval = 60 * time.Second

// DefaultWorkspaceRoot is the machine-neutral fallback workspace repo location
// (~/swarmery-workspace) used when neither workspace-root env var nor
// --workspace-root is set. Per-user by construction — nothing host-specific is
// baked in.
func DefaultWorkspaceRoot() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "swarmery-workspace")
	}
	return "swarmery-workspace"
}

// Root resolves the workspace root: $AGENT_WORKSPACE_ROOT (the per-project
// runtime var consumer settings carry), else $SWARMERY_WORKSPACE_ROOT (the
// machine-level var scripts/init.sh reads and `swarmery install
// --workspace-root` bakes into the launchd plist), else the default.
func Root() string {
	if v := os.Getenv("AGENT_WORKSPACE_ROOT"); v != "" {
		return v
	}
	if v := settings.Getenv("SWARMERY_WORKSPACE_ROOT"); v != "" {
		return v
	}
	return DefaultWorkspaceRoot()
}

// Config tunes the scanner. Zero values fall back to defaults.
type Config struct {
	WorkspaceRoot  string
	RescanInterval time.Duration
	// NotifyPlan, when non-nil, is called with the tasks.id of every task
	// whose plan/ content hash changed during a scan pass. The serve path
	// wires it to a bus.Publish(plan_updated) closure; the one-shot scan
	// subcommand leaves it nil (no publishing). Kept as a plain callback so
	// wsingest stays free of api/bus imports (pattern: api/dispatch.go Notify).
	NotifyPlan func(taskID int64)
	// HealPlan, when non-nil, is called with the tasks.id of every task whose
	// plan/ change was committed by a scan pass, AFTER the commit — so the
	// re-derived checkbox counts are what it reads. The serve path wires it to
	// the phase-run service's stale-blocked heal (phaserun.HealResolvedBlocked,
	// decision D-7); a callback for the same reason NotifyPlan is one: wsingest
	// must not import phaserun (phaserun imports wsingest).
	HealPlan func(taskID int64)
}

func (c Config) withDefaults() Config {
	if c.WorkspaceRoot == "" {
		c.WorkspaceRoot = Root()
	}
	if c.RescanInterval <= 0 {
		c.RescanInterval = DefaultRescanInterval
	}
	return c
}

// Stats counts the state after one scan pass (totals, not deltas — the scan
// is a converging upsert, so re-runs report the same numbers).
type Stats struct {
	Workspaces  int // workspace dirs indexed
	Tasks       int // workspace-sourced tasks rows
	Explicit    int // task_sessions rows with link_source='explicit'
	Heuristic   int // task_sessions rows with link_source='heuristic'
	Retros      int // task_retros rows (parsed 09-retrospective.md docs)
	Loops       int // task_loops rows (ORCHESTRATION.md re-dispatch journal)
	Delegations int // task_delegations rows (logs/agents.md ledger)
	EpicPhases  int // epic_phases rows (plan/ README table + phase docs)
	Warnings    int // tolerated parse/mapping stumbles this pass
}

func (s Stats) String() string {
	return fmt.Sprintf("workspaces=%d tasks=%d links(explicit=%d heuristic=%d) artifacts(retros=%d loops=%d delegations=%d epic_phases=%d) warnings=%d",
		s.Workspaces, s.Tasks, s.Explicit, s.Heuristic, s.Retros, s.Loops, s.Delegations, s.EpicPhases, s.Warnings)
}

// Scanner runs idempotent scan passes against one DB.
type Scanner struct {
	db  *sql.DB
	cfg Config

	mu        sync.Mutex
	watchList []string // task dirs + their plan/ subdirs from the last Scan pass
	// conflicts holds the "<workspace slug>|<external id>" pairs already logged
	// as present in both a service tree and a legacy namespace, so a conflict
	// is written to the log once per daemon run, not on every pass.
	conflicts map[string]bool
}

// New builds a scanner.
func New(db *sql.DB, cfg Config) *Scanner {
	return &Scanner{db: db, cfg: cfg.withDefaults()}
}

// Run scans immediately, then rescans on debounced fsnotify events over the
// indexed task dirs and on every RescanInterval tick until ctx ends. Scan
// errors are logged, never fatal — the loop always keeps ticking (pattern:
// internal/sysscan).
func (s *Scanner) Run(ctx context.Context) error {
	// The pass time is logged because the loop is serial: a doc change that lands
	// while a pass runs waits for it to end, then for a whole new pass, so the
	// index lags the doc by up to two of these. Without the number a slow pass
	// looks like a missed fsnotify event.
	scan := func() {
		start := time.Now()
		stats, err := s.Scan()
		took := time.Since(start).Round(time.Millisecond)
		if err != nil {
			log.Printf("error: wsingest scan (after %s): %v", took, err)
			return
		}
		log.Printf("wsingest: %s took=%s", stats, took)
	}

	// Before the first pass, once per daemon start: fold the lesson titles that
	// predate migration 0070. It runs here and not inside Scan() because it is a
	// history walk, not a rescan concern — the insert path has folded every new
	// row since 0070, so after the first successful pass this is a no-op query.
	// A failure is logged and swallowed for the same reason a scan error is: an
	// un-backfilled row degrades grouping, it does not justify refusing to index.
	if n, err := s.BackfillNormTitles(); err != nil {
		log.Printf("warn: wsingest: retro lesson backfill: %v", err)
	} else if n > 0 {
		log.Printf("wsingest: retro lessons backfilled: %d", n)
	}

	scan()

	// fsnotify is a latency optimization: a plan checkbox flip should reach
	// the DB (and the plan_updated WS message) within ~1 s, not on the next
	// 60 s tick. On any setup failure the scanner silently degrades to
	// rescan-only operation; the periodic ticker remains the convergence net
	// either way — it also picks up brand-new task dirs, whose parents are
	// not watched.
	var fsEvents chan fsnotify.Event
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("warn: wsingest: fsnotify unavailable (%v) — rescan-only mode", err)
	} else {
		defer watcher.Close()
		s.addWatches(watcher)
		fsEvents = make(chan fsnotify.Event, 256)
		go func() {
			for {
				select {
				case ev, ok := <-watcher.Events:
					if !ok {
						return
					}
					select {
					case fsEvents <- ev:
					default: // burst overflow — rescan covers it
					}
				case werr, ok := <-watcher.Errors:
					if !ok {
						return
					}
					log.Printf("warn: wsingest: fsnotify: %v", werr)
				}
			}
		}()
	}

	rescanT := time.NewTicker(s.cfg.RescanInterval)
	defer rescanT.Stop()
	debounceT := time.NewTicker(500 * time.Millisecond)
	defer debounceT.Stop()
	dirty := false

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case ev := <-fsEvents:
			// Chmod-only events and backup churn (.backups/ trees the doc
			// editor + lifecycle endpoint write) never change parse results.
			if !ev.Op.Has(fsnotify.Chmod) && !inBackups(ev.Name) {
				dirty = true
			}

		case <-debounceT.C:
			if dirty {
				dirty = false
				scan() // full pass: idempotent + hash-gated, no partial states
				if watcher != nil {
					s.addWatches(watcher)
				}
			}

		case <-rescanT.C:
			scan()
			if watcher != nil {
				s.addWatches(watcher)
			}
		}
	}
}

// inBackups reports whether the path IS a .backups dir or lives inside one —
// a whole-segment match, so a task slug that merely contains ".backups" as a
// substring (e.g. ".backups-migration") still triggers a rescan.
func inBackups(path string) bool {
	sep := string(os.PathSeparator)
	return strings.Contains(path, sep+".backups"+sep) ||
		filepath.Base(path) == ".backups"
}

// addWatches reconciles the watcher with the task dirs (and plan/ subdirs) the
// last scan pass indexed: wanted dirs are added, no-longer-wanted ones removed
// — archive/restore renames would otherwise leave stale inode-based watches
// accumulating (fd creep on kqueue). Failures are tolerated silently in both
// directions — Add because the rescan ticker is the safety net (macOS kqueue
// needs per-directory watches and can hit fd limits; re-adding an
// already-watched dir is a no-op in fsnotify), Remove because the watch may
// already be dead.
func (s *Scanner) addWatches(w *fsnotify.Watcher) {
	s.mu.Lock()
	dirs := s.watchList
	s.mu.Unlock()
	want := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		want[d] = true
		_ = w.Add(d)
	}
	for _, d := range w.WatchList() {
		if !want[d] {
			_ = w.Remove(d)
		}
	}
}

// setWatchList records the dirs a scan pass indexed for the watcher.
func (s *Scanner) setWatchList(dirs []string) {
	s.mu.Lock()
	s.watchList = dirs
	s.mu.Unlock()
}

// ─── workspace discovery & project mapping ─────────────────────────────────

// overlayProject is the subset of overlay/project.json wsingest reads.
type overlayProject struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	CodePath    string `json:"codePath"`
}

// normPath canonicalizes a path for matching: absolute, symlinks resolved
// (best-effort — unresolvable paths keep their cleaned form), no trailing
// slash, lower-cased (macOS default FS is case-insensitive).
func normPath(p string) string {
	p = strings.TrimRight(strings.TrimSpace(p), "/")
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return strings.ToLower(filepath.Clean(p))
}

type workspace struct {
	id          int64
	slug        string
	rootPath    string
	codePath    string // "" when unmapped
	displayName string
	projectID   sql.NullInt64
}

// workspaceCodeNorms normalizes each workspace's codePath exactly once.
// normPath resolves symlinks (a real filesystem walk), so computing it inside
// a loop keyed by card or session rather than by workspace redoes the same
// walk for every row that shares a workspace — see the heuristic-link loop in
// Scan, which used to call normPath once per (session, card) pair.
func workspaceCodeNorms(workspaces []*workspace) []string {
	out := make([]string, len(workspaces))
	for i, ws := range workspaces {
		out[i] = normPath(ws.codePath)
	}
	return out
}

type projectRow struct {
	id       int64
	path     string
	norm     string
	slug     string
	name     string
	archived bool
}

// migrated reports whether dir carries the marker the migration leaves on a
// legacy namespace or task dir it has moved into a project's service tree.
func migrated(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, planhome.MigratedMarker))
	return err == nil
}

// scanUnit is one workspaces row and the trees a pass reads for it: the
// project's service tree first, then its legacy namespace — same zone layout,
// same external-id rule, same row.
type scanUnit struct {
	ws    *workspace
	wsIdx int
	trees []string // dirs holding working/ and archive/, service tree first
}

// serviceSlug names the workspaces row of a project whose service tree has no
// legacy namespace to join: the project's registry slug, unless that slug
// already names another tree (a legacy namespace this pass, or a row with a
// different root) — then "<slug>-<project id>".
func (s *Scanner) serviceSlug(pr projectRow, units []*scanUnit) string {
	if slug := s.ownedSlug(pr, units); slug != "" {
		return slug
	}
	base := pr.slug
	if base == "" {
		base = filepath.Base(pr.path)
	}
	root := planhome.ServiceRoot(pr.path)
	taken := false
	for _, u := range units {
		if u.ws.slug == base && u.ws.rootPath != root {
			taken = true
			break
		}
	}
	if !taken {
		var existing string
		err := s.db.QueryRow(`SELECT root_path FROM workspaces WHERE slug = ?`, base).Scan(&existing)
		taken = err == nil && existing != root
	}
	if taken {
		return fmt.Sprintf("%s-%d", base, pr.id)
	}
	return base
}

// ownedSlug is the slug of a workspaces row that already files this project's
// tasks — its project and its checkout — and that no namespace claimed this
// pass. That is the row of a namespace that is gone: migrated into the project
// (`swarmery migrate-plans`) and then deleted, or no longer under the workspace
// root. Its tasks — the plans the migration renamed in place — stay on it
// instead of being filed a second time under a new row. "" when there is none.
func (s *Scanner) ownedSlug(pr projectRow, units []*scanUnit) string {
	claimed := map[string]bool{}
	for _, u := range units {
		claimed[u.ws.slug] = true
	}
	rows, err := s.db.Query(`SELECT slug, COALESCE(code_path, '') FROM workspaces WHERE project_id = ? ORDER BY id`, pr.id)
	if err != nil {
		return ""
	}
	type row struct{ slug, code string }
	var cands []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.slug, &r.code) == nil {
			cands = append(cands, r)
		}
	}
	rows.Close() // collect, then read further: the store runs on one connection
	for _, r := range cands {
		if !claimed[r.slug] && r.code != "" && normPath(r.code) == pr.norm {
			return r.slug
		}
	}
	return ""
}

// warnConflictOnce logs, once per daemon run, that a card exists in both trees
// of one workspace row and that the service tree's copy is the one indexed.
func (s *Scanner) warnConflictOnce(wsSlug, externalID, winner, loser string, warn func(string, ...any)) {
	key := wsSlug + "|" + externalID
	s.mu.Lock()
	if s.conflicts == nil {
		s.conflicts = map[string]bool{}
	}
	seen := s.conflicts[key]
	s.conflicts[key] = true
	s.mu.Unlock()
	if !seen {
		warn("workspace %s: card %s exists in both the service tree (%s) and the legacy workspace (%s) — indexing the service tree's copy",
			wsSlug, externalID, winner, loser)
	}
}

// resolveCodePath maps a workspace slug to its consumer project checkout:
// overlay/project.json codePath first, then <projects.path>/.claude/project.json
// with a matching name, then a projects.path whose basename matches the slug
// (probe finding: northwind/swarmery ship empty overlay/ dirs).
func resolveCodePath(wsDir, slug string, projects []projectRow, warn func(string, ...any)) (code, display string) {
	ov := filepath.Join(wsDir, "overlay", "project.json")
	if raw, err := os.ReadFile(ov); err == nil {
		var p overlayProject
		if err := json.Unmarshal(raw, &p); err != nil {
			warn("workspace %s: unparseable %s: %v", slug, ov, err)
		} else if p.CodePath != "" {
			return p.CodePath, p.DisplayName
		}
	}
	// fallback 1: a telemetry project whose .claude/project.json names this slug
	for _, pr := range projects {
		raw, err := os.ReadFile(filepath.Join(pr.path, ".claude", "project.json"))
		if err != nil {
			continue
		}
		var p overlayProject
		if err := json.Unmarshal(raw, &p); err != nil {
			continue
		}
		if strings.EqualFold(p.Name, slug) {
			if p.CodePath != "" {
				return p.CodePath, p.DisplayName
			}
			return pr.path, p.DisplayName
		}
	}
	// fallback 2: projects.path basename ↔ slug
	for _, pr := range projects {
		if strings.EqualFold(filepath.Base(pr.path), slug) {
			return pr.path, ""
		}
	}
	warn("workspace %s: no overlay/project.json and no project fallback — unmapped (heuristic linking disabled)", slug)
	return "", ""
}

// ─── card parsing (tolerant, per agent-work.sh v5.2 conventions) ────────────

var (
	// `- **Field**: value` card lines; field names vary per card vintage.
	fieldRe = func(names ...string) *regexp.Regexp {
		return regexp.MustCompile(`(?im)\*\*(?:` + strings.Join(names, "|") + `)\*\*:\s*(.+?)\s*(?:·|$)`)
	}
	statusRe = fieldRe("Статус", "status")
	goalRe   = fieldRe("Ціль", "goal")
	// Completion dates appear mid-line (`… · **Завершено**: 2026-07-12`) or as
	// `**status**: **ARCHIVED 2026-07-01**` — search anywhere in the README.
	doneDateRe = regexp.MustCompile(`\*\*Завершено\*\*:\s*(\d{4}-\d{2}-\d{2})`)
	archDateRe = regexp.MustCompile(`ARCHIVED\s+(\d{4}-\d{2}-\d{2})`)
	titleRe    = regexp.MustCompile(`(?m)^#\s+(?:Task:\s*)?(.+?)\s*$`)
	// Task dir date prefix working/YYYY/MM/DD/<slug>.
	datePartRe = regexp.MustCompile(`^\d{4}/\d{2}/\d{2}$`)
	// Session references in logs/sessions.md: full uuid, or a ≥8-hex prefix.
	// The probe showed 20/21 legacy cells hold junk 5-digit ids — length ≥8
	// hex filters them out; only agent-work.sh/hook-written uuids match.
	uuidRe = regexp.MustCompile(`\b[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\b`)
	hex8Re = regexp.MustCompile(`\b[0-9a-f]{8,}\b`)
)

// card is one parsed task directory.
type card struct {
	externalID string // yyyy-mm-dd-slug
	slug       string // leaf dir name
	dir        string
	archived   bool
	title      string
	goal       string
	status     string     // tasks.status value: running | done
	startedAt  time.Time  // card start date (external_id date), UTC midnight
	archivedAt *time.Time // archive zone only
	specs      bool       // a specs/NNN-slug/ plan: dir is the plan dir itself
}

// taskCard is one indexed card of a scan pass and the workspace it belongs to.
type taskCard struct {
	taskID int64
	card   card
	wsIdx  int
}

// planPrefix is the path prefix of the card's plan files: <dir>/plan/ for a
// workspace card, <dir>/ for a specs/ plan.
func (c card) planPrefix() string {
	if c.specs {
		return c.dir + string(filepath.Separator)
	}
	return planPrefix(c.dir)
}

// parseCard reads one task dir tolerantly; it never fails — missing/broken
// pieces degrade to defaults and a warning.
func parseCard(dir, zone, externalID string, warn func(string, ...any)) card {
	c := card{externalID: externalID, slug: filepath.Base(dir), dir: dir, archived: zone == "archive"}
	c.title = c.slug
	c.status = "running"

	if start, err := time.ParseInLocation("2006-01-02", externalID[:10], time.UTC); err == nil {
		c.startedAt = start
	} else {
		c.startedAt = time.Now().UTC().Truncate(24 * time.Hour)
	}

	var text string
	if raw, err := os.ReadFile(filepath.Join(dir, "README.md")); err == nil {
		text = string(raw)
	} else {
		warn("card %s: README.md missing — indexing from dir name only", externalID)
	}

	if m := titleRe.FindStringSubmatch(text); m != nil {
		c.title = m[1]
	}
	if m := goalRe.FindStringSubmatch(text); m != nil {
		c.goal = m[1]
	}
	if m := statusRe.FindStringSubmatch(text); m != nil {
		switch v := strings.ToLower(strings.TrimSpace(m[1])); {
		case strings.HasPrefix(v, "done"), strings.Contains(v, "archived"):
			c.status = "done"
		case strings.HasPrefix(v, "active"):
			c.status = "running"
		// plans-page-lifecycle phase 1: the pause lifecycle action writes this
		// value; the archive-zone override below still wins with "done".
		case strings.HasPrefix(v, "paused"):
			c.status = "paused"
		}
	}

	if c.archived {
		c.status = "done"
		var when time.Time
		if m := doneDateRe.FindStringSubmatch(text); m != nil {
			when, _ = time.ParseInLocation("2006-01-02", m[1], time.UTC)
			when = when.Add(24*time.Hour - time.Second) // end of that day
		} else if m := archDateRe.FindStringSubmatch(text); m != nil {
			when, _ = time.ParseInLocation("2006-01-02", m[1], time.UTC)
			when = when.Add(24*time.Hour - time.Second)
		} else if fi, err := os.Stat(dir); err == nil {
			when = fi.ModTime().UTC() // probe fallback: dir mtime
			warn("card %s: archived without a completion date — using dir mtime %s", externalID, when.Format("2006-01-02"))
		} else {
			when = time.Now().UTC()
		}
		c.archivedAt = &when
	}
	return c
}

// explicitRefs extracts uuid-shaped session references from logs/sessions.md
// (2nd table column, tolerant of prose around the id). Junk values — 5-digit
// ids, "phase-3", dates — never match.
func explicitRefs(dir string) []string {
	raw, err := os.ReadFile(filepath.Join(dir, "logs", "sessions.md"))
	if err != nil {
		return nil // probe finding: some cards have no sessions.md — fine
	}
	seen := map[string]bool{}
	var refs []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cols := strings.Split(strings.Trim(line, "|"), "|")
		if len(cols) < 2 {
			continue
		}
		cell := strings.ToLower(strings.TrimSpace(cols[1]))
		if cell == "" || cell == "сесія" || strings.HasPrefix(cell, "---") {
			continue
		}
		for _, tok := range append(uuidRe.FindAllString(cell, -1), hex8Re.FindAllString(cell, -1)...) {
			if !seen[tok] {
				seen[tok] = true
				refs = append(refs, tok)
			}
		}
	}
	return refs
}

// ─── the scan pass ──────────────────────────────────────────────────────────

type sessionRow struct {
	id      int64
	uuid    string
	cwdNorm string
	start   time.Time
	end     time.Time
	ok      bool // started_at parsed
}

// Scan performs one full idempotent pass: workspaces → tasks → links.
// READ-ONLY on disk; every DB write is an upsert (no dupes on re-scan).
func (s *Scanner) Scan() (Stats, error) {
	var stats Stats
	warn := func(format string, args ...any) {
		stats.Warnings++
		log.Printf("warn: wsingest: "+format, args...)
	}

	root := s.cfg.WorkspaceRoot
	// A legacy workspace root that does not exist is an empty one, not an
	// error: projects' own service trees (<project>/.swarmery/workspace) are
	// scanned either way.
	entries, err := os.ReadDir(root)
	if err != nil && !os.IsNotExist(err) {
		return stats, fmt.Errorf("workspace root: %w", err)
	}

	projects, err := s.loadProjects()
	if err != nil {
		return stats, err
	}
	sessions, err := s.loadSessions()
	if err != nil {
		return stats, err
	}

	now := time.Now().UTC()
	var workspaces []*workspace
	var cards []taskCard
	// specs/ dirs already walked this pass: two namespaces mapped to one
	// checkout must not index its plans twice under two workspace rows.
	specsSeen := map[string]bool{}
	var specsDirs []string

	var units []*scanUnit

	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "_") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		slug := e.Name()
		wsDir := filepath.Join(root, slug)
		if fi, err := os.Stat(filepath.Join(wsDir, "workspace")); err != nil || !fi.IsDir() {
			continue // not a workspace namespace (stray dir)
		}
		if migrated(wsDir) {
			continue // moved into its project's service tree; that copy is the live one
		}

		code, display := resolveCodePath(wsDir, slug, projects, warn)
		ws := &workspace{slug: slug, rootPath: wsDir, codePath: code, displayName: display}
		if code != "" {
			cn := normPath(code)
			for _, pr := range projects {
				if pr.norm == cn {
					ws.projectID = sql.NullInt64{Int64: pr.id, Valid: true}
					break
				}
			}
		}
		if err := s.upsertWorkspace(ws, now); err != nil {
			warn("workspace %s: upsert failed: %v", slug, err)
			continue
		}
		units = append(units, &scanUnit{ws: ws, wsIdx: len(workspaces), trees: []string{filepath.Join(wsDir, "workspace")}})
		workspaces = append(workspaces, ws)
	}

	// Service trees: a registered project with <path>/.swarmery/workspace joins
	// the workspace row its legacy namespace maps to, or gets a row of its own.
	seenTrees := map[string]bool{}
	for _, pr := range projects {
		tree := planhome.ServiceWorkspace(pr.path)
		if fi, err := os.Stat(tree); err != nil || !fi.IsDir() {
			continue
		}
		if n := normPath(tree); seenTrees[n] {
			continue // two registry rows for one checkout: the lowest id owns it
		} else {
			seenTrees[n] = true
		}
		var joined bool
		for _, u := range units {
			if u.ws.projectID.Valid && u.ws.projectID.Int64 == pr.id {
				u.trees = append([]string{tree}, u.trees...)
				joined = true
				break
			}
		}
		if joined {
			continue
		}
		ws := &workspace{
			slug:      s.serviceSlug(pr, units),
			rootPath:  planhome.ServiceRoot(pr.path),
			codePath:  pr.path,
			projectID: sql.NullInt64{Int64: pr.id, Valid: true},
		}
		if err := s.upsertWorkspace(ws, now); err != nil {
			warn("service tree %s: upsert failed: %v", tree, err)
			continue
		}
		units = append(units, &scanUnit{ws: ws, wsIdx: len(workspaces), trees: []string{tree}})
		workspaces = append(workspaces, ws)
	}

	for _, u := range units {
		ws := u.ws
		// External ids an earlier (higher-priority) tree already indexed for this
		// row. Within one tree the old behaviour stands untouched.
		won := map[string]string{}
		for _, tree := range u.trees {
			cur := map[string]string{}
			for _, zone := range []string{"working", "archive"} {
				base := filepath.Join(tree, zone)
				dirs, _ := filepath.Glob(filepath.Join(base, "[0-9][0-9][0-9][0-9]", "[0-9][0-9]", "[0-9][0-9]", "*"))
				sort.Strings(dirs)
				for _, dir := range dirs {
					if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
						continue
					}
					if migrated(dir) {
						continue
					}
					rel, err := filepath.Rel(base, filepath.Dir(dir))
					if err != nil || !datePartRe.MatchString(filepath.ToSlash(rel)) {
						continue
					}
					externalID := strings.ReplaceAll(filepath.ToSlash(rel), "/", "-") + "-" + filepath.Base(dir)
					if winner, dup := won[externalID]; dup {
						s.warnConflictOnce(ws.slug, externalID, winner, dir, warn)
						continue
					}
					cur[externalID] = dir
					c := parseCard(dir, zone, externalID, warn)
					taskID, err := s.upsertTask(ws, c, now)
					if err != nil {
						warn("card %s: upsert failed: %v", externalID, err)
						continue
					}
					cards = append(cards, taskCard{taskID: taskID, card: c, wsIdx: u.wsIdx})
					// phase 2: retro artifacts (09-retrospective / ORCHESTRATION /
					// agents.md ledger) — hash-gated, tolerant, never fails the scan.
					s.scanArtifacts(taskID, dir, warn)
					// fusion phase 10: a plan/ dir makes this task an epic — parse its
					// README phase table + phase docs into epic_phases (same hash-gated,
					// tolerant contract).
					s.scanEpics(taskID, dir, warn)
				}
			}
			for id, dir := range cur {
				won[id] = dir
			}
		}

		// The second layout: plans kept in the project's own specs/ tree.
		specCards, specsDir := s.scanSpecs(ws, u.wsIdx, specsSeen, now, warn)
		cards = append(cards, specCards...)
		if specsDir != "" {
			specsDirs = append(specsDirs, specsDir)
		}
	}
	// Every other known project: one whose checkout keeps plans in specs/ but
	// that no namespace above mapped. The namespaces run first, so a checkout
	// they covered is in specsSeen and is not walked twice.
	for _, pr := range projects {
		if pr.archived {
			continue
		}
		ws, specCards, specsDir := s.scanProjectSpecs(pr, root, len(workspaces), specsSeen, now, warn)
		if ws != nil {
			workspaces = append(workspaces, ws)
			cards = append(cards, specCards...)
		}
		if specsDir != "" {
			specsDirs = append(specsDirs, specsDir)
		}
	}
	stats.Workspaces = len(workspaces)

	// Record the indexed task dirs (+ their plan/ subdirs) for the fsnotify
	// watcher in Run — .backups trees are filtered at event time, not here.
	// A specs/ dir is watched itself too, so a new NNN-slug/ plan dir is seen
	// within a second rather than on the next periodic tick.
	watch := make([]string, 0, 2*len(cards)+len(specsDirs))
	for _, tc := range cards {
		watch = append(watch, tc.card.dir)
		if tc.card.specs {
			continue // the plan dir IS the card dir
		}
		if fi, err := os.Stat(filepath.Join(tc.card.dir, "plan")); err == nil && fi.IsDir() {
			watch = append(watch, filepath.Join(tc.card.dir, "plan"))
		}
	}
	watch = append(watch, specsDirs...)
	s.setWatchList(watch)

	// Explicit links: logs/sessions.md uuid refs → task_sessions('explicit').
	explicitSessions := map[int64]bool{}
	for _, tc := range cards {
		for _, ref := range explicitRefs(tc.card.dir) {
			for _, sess := range sessions {
				if sess.uuid == ref || (len(ref) >= 8 && strings.HasPrefix(sess.uuid, ref)) {
					if err := s.upsertLink(tc.taskID, sess.id, "explicit", nil); err != nil {
						warn("explicit link %s→%s: %v", tc.card.externalID, sess.uuid, err)
						continue
					}
					explicitSessions[sess.id] = true
				}
			}
		}
	}

	// Heuristic links: cwd under the workspace code_path AND time overlap with
	// the card's [start, archived|now] window → best card per session, with
	// confidence = overlap fraction of the session duration. codeNorms is
	// computed once per workspace, not once per (session, card) pair — see
	// workspaceCodeNorms.
	codeNorms := workspaceCodeNorms(workspaces)
	for _, sess := range sessions {
		if !sess.ok || sess.cwdNorm == "" || explicitSessions[sess.id] {
			continue
		}
		var bestTask int64
		var bestStart time.Time
		best := 0.0
		for _, tc := range cards {
			cp := codeNorms[tc.wsIdx]
			if cp == "" || (sess.cwdNorm != cp && !strings.HasPrefix(sess.cwdNorm, cp+"/")) {
				continue
			}
			cardEnd := now
			if tc.card.archivedAt != nil {
				cardEnd = *tc.card.archivedAt
			}
			overlap := minTime(sess.end, cardEnd).Sub(maxTime(sess.start, tc.card.startedAt)).Seconds()
			if overlap <= 0 {
				continue
			}
			ratio := 1.0
			if dur := sess.end.Sub(sess.start).Seconds(); dur > 0 {
				ratio = overlap / dur
			}
			// Tie-break equal overlap (several open cards fully covering the
			// session) toward the most recently started card — the session
			// almost surely belongs to the newest in-flight task.
			if ratio > best || (ratio == best && tc.card.startedAt.After(bestStart)) {
				best, bestTask, bestStart = ratio, tc.taskID, tc.card.startedAt
			}
		}
		if bestTask != 0 {
			conf := best
			if err := s.upsertLink(bestTask, sess.id, "heuristic", &conf); err != nil {
				warn("heuristic link task#%d→session#%d: %v", bestTask, sess.id, err)
			}
		}
	}

	// Convergence arm for daemon-spawned runs: a phase/plan run links its own session
	// at start and at exit, but both calls can miss (ingest is a separate pipeline
	// with its own lag, and at start the transcript does not exist yet). The uuid is
	// on the run row either way, so this pass finishes the job — which is what makes
	// "the sessions panel lists every run of this plan" true rather than racy.
	s.linkRunSessions(warn)

	// Inferred links for the THIRD execution path: interactive sessions. /run-plan, a
	// tech-lead session, an ad-hoc chat — none of them is daemon-spawned, so nothing
	// registers them anywhere, and their cost and outcome used to attach to no plan at
	// all. A session that EDITED FILES under a task's plan/ dir was working on that
	// plan; that is evidence, not registration (decision D3: read-only inference, no
	// slot accounting, no changes to how those sessions run).
	for _, tc := range cards {
		s.linkPlanDirEditors(tc.taskID, tc.card.planPrefix(), warn)
	}

	if err := s.db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE source = 'workspace'`).Scan(&stats.Tasks); err != nil {
		return stats, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM task_sessions WHERE link_source = 'explicit'`).Scan(&stats.Explicit); err != nil {
		return stats, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM task_sessions WHERE link_source = 'heuristic'`).Scan(&stats.Heuristic); err != nil {
		return stats, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM task_retros`).Scan(&stats.Retros); err != nil {
		return stats, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM task_loops`).Scan(&stats.Loops); err != nil {
		return stats, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM task_delegations`).Scan(&stats.Delegations); err != nil {
		return stats, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM epic_phases`).Scan(&stats.EpicPhases); err != nil {
		return stats, err
	}
	return stats, nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// ─── DB plumbing (all writes are converging upserts) ────────────────────────

func (s *Scanner) loadProjects() ([]projectRow, error) {
	rows, err := s.db.Query(`SELECT id, path, COALESCE(slug, ''), COALESCE(name, ''), archived FROM projects ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []projectRow
	for rows.Next() {
		var pr projectRow
		if err := rows.Scan(&pr.id, &pr.path, &pr.slug, &pr.name, &pr.archived); err != nil {
			return nil, err
		}
		pr.norm = normPath(pr.path)
		out = append(out, pr)
	}
	return out, rows.Err()
}

func (s *Scanner) loadSessions() ([]sessionRow, error) {
	rows, err := s.db.Query(`SELECT id, session_uuid, cwd, started_at, ended_at FROM sessions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now().UTC()
	var out []sessionRow
	for rows.Next() {
		var (
			sr           sessionRow
			cwd, endedAt sql.NullString
			startedAt    string
		)
		if err := rows.Scan(&sr.id, &sr.uuid, &cwd, &startedAt, &endedAt); err != nil {
			return nil, err
		}
		sr.uuid = strings.ToLower(sr.uuid)
		if cwd.Valid {
			sr.cwdNorm = normPath(cwd.String)
		}
		if t, err := time.Parse(time.RFC3339, startedAt); err == nil {
			sr.start, sr.ok = t.UTC(), true
		}
		sr.end = now
		if endedAt.Valid {
			if t, err := time.Parse(time.RFC3339, endedAt.String); err == nil {
				sr.end = t.UTC()
			}
		}
		if sr.end.Before(sr.start) {
			sr.end = sr.start
		}
		out = append(out, sr)
	}
	return out, rows.Err()
}

func (s *Scanner) upsertWorkspace(ws *workspace, now time.Time) error {
	_, err := s.db.Exec(`
		INSERT INTO workspaces (slug, root_path, code_path, project_id, display_name, last_scanned)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(slug) DO UPDATE SET
			root_path    = excluded.root_path,
			code_path    = excluded.code_path,
			project_id   = COALESCE(excluded.project_id, workspaces.project_id),
			display_name = COALESCE(excluded.display_name, workspaces.display_name),
			last_scanned = excluded.last_scanned`,
		ws.slug, ws.rootPath, nullStr(ws.codePath), ws.projectID, nullStr(ws.displayName), now.Format(time.RFC3339))
	if err != nil {
		return err
	}
	return s.db.QueryRow(`SELECT id, project_id FROM workspaces WHERE slug = ?`, ws.slug).
		Scan(&ws.id, &ws.projectID)
}

// taskProjectID returns the project row for a workspace's tasks, creating a
// registry entry when telemetry has never seen the project (tasks.project_id
// is NOT NULL) — a DB-only write, the workspace itself is untouched.
func (s *Scanner) taskProjectID(ws *workspace, now time.Time) (int64, error) {
	if ws.projectID.Valid {
		return ws.projectID.Int64, nil
	}
	path := ws.codePath
	if path == "" {
		path = ws.rootPath
	}
	name := ws.displayName
	if name == "" {
		name = ws.slug
	}
	// Through ingest.InsertProject, never a bare INSERT: projects.slug is
	// unique, and a workspace dir named after a slug another project already
	// holds (a registry slug, a path-derived one) must still get its row — a
	// failed insert here would drop every card of the workspace on every scan.
	id, _, err := ingest.InsertProject(s.db, path, ws.slug, name, now.Format(time.RFC3339), nil)
	if err != nil {
		return 0, err
	}
	ws.projectID = sql.NullInt64{Int64: id, Valid: true}
	_, err = s.db.Exec(`UPDATE workspaces SET project_id = ? WHERE id = ?`, id, ws.id)
	return id, err
}

func (s *Scanner) upsertTask(ws *workspace, c card, now time.Time) (int64, error) {
	projectID, err := s.taskProjectID(ws, now)
	if err != nil {
		return 0, err
	}
	var archivedAt, finishedAt any
	if c.archivedAt != nil {
		ts := c.archivedAt.Format(time.RFC3339)
		archivedAt, finishedAt = ts, ts
	}
	started := c.startedAt.Format(time.RFC3339)
	_, err = s.db.Exec(`
		INSERT INTO tasks (project_id, title, prompt, status, created_at, started_at, finished_at,
		                   source, external_id, workspace_id, archived_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'workspace', ?, ?, ?)
		ON CONFLICT(workspace_id, external_id) WHERE workspace_id IS NOT NULL DO UPDATE SET
			project_id  = excluded.project_id,
			title       = excluded.title,
			prompt      = excluded.prompt,
			status      = excluded.status,
			finished_at = excluded.finished_at,
			archived_at = excluded.archived_at`,
		projectID, c.title, c.goal, c.status, started, started, finishedAt,
		c.externalID, ws.id, archivedAt)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.db.QueryRow(`SELECT id FROM tasks WHERE workspace_id = ? AND external_id = ?`,
		ws.id, c.externalID).Scan(&id)
	return id, err
}

// linkRunSessions links every phase/plan run's session to its workspace task, for
// the runs whose own link attempt happened before ingest caught up. Explicit,
// because the daemon spawned the session with that very uuid — this is a reconcile
// of a known fact, not a guess.
//
// Bounded by the number of runs that have ever happened, and every write is a no-op
// after the first, so it is cheap enough for the same pass as everything else.
func (s *Scanner) linkRunSessions(warn func(string, ...any)) {
	type pair struct{ taskID, sessionID int64 }
	// COLLECT, then write. The store runs on a single connection
	// (store.SetMaxOpenConns(1)), so an Exec issued while a Rows cursor from the same
	// connection is still open deadlocks: the write waits for the connection the read
	// holds. Every other scan in this file has the same shape for the same reason.
	var pairs []pair
	rows, err := s.db.Query(`
		SELECT p.workspace_task_id, se.id
		  FROM epic_phases p JOIN sessions se ON se.session_uuid = p.run_session_uuid
		 WHERE p.run_session_uuid IS NOT NULL AND p.run_session_uuid <> ''
		UNION
		SELECT r.workspace_task_id, se.id
		  FROM plan_runs r JOIN sessions se ON se.session_uuid = r.run_session_uuid
		 WHERE r.run_session_uuid IS NOT NULL AND r.run_session_uuid <> ''`)
	if err != nil {
		warn("run-session links: %v", err)
		return
	}
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.taskID, &p.sessionID); err != nil {
			rows.Close()
			warn("run-session links: %v", err)
			return
		}
		pairs = append(pairs, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		warn("run-session links: %v", err)
		return
	}

	one := 1.0
	for _, p := range pairs {
		if err := s.upsertLink(p.taskID, p.sessionID, "explicit", &one); err != nil {
			warn("run-session link task#%d→session#%d: %v", p.taskID, p.sessionID, err)
		}
	}
}

// planDirLinkConfidence is the confidence of a link inferred from edited paths. High
// but not certain: editing a plan doc is strong evidence the session served that
// plan, and it is still weaker than the daemon saying "I spawned this session for
// this task" — which is exactly what the explicit/heuristic distinction encodes, so
// upsertLink can never let this overwrite one.
const planDirLinkConfidence = 0.9

// linkPlanDirEditorsQuery is a half-open range seek on idx_fc_path, not a LIKE:
// on the live table (file_changes, ~20k rows then, growing with every edit)
// `file_path LIKE ? ESCAPE '\'` planned as a full SCAN using idx_fc_session —
// SQLite will not turn a LIKE with a bound parameter into an index range on
// its own — and this query runs once per workspace task card on every
// wsingest tick (phase-1-profile-before.txt: ~25% cumulative CPU share under
// wsingest.(*Scanner).Scan). prefixRange's [lo, hi) bounds make the planner
// SEARCH idx_fc_path instead (see TestLinkPlanDirEditorsRangeQueryPlan).
//
// Two forms, chosen in Go rather than with an "upper bound is the empty string OR …" guard in one
// query: that guard alone made SQLite give up the index range plan and fall
// back to the same full SCAN this fix exists to avoid (checked by hand
// against the live-sized copy). linkPlanDirEditorsQueryNoUpper is the
// practically-never-taken path (prefixRange returns "" only for an
// all-0xFF or empty prefix; task directories are never either).
const linkPlanDirEditorsQuery = `
	SELECT DISTINCT session_id FROM file_changes
	 WHERE file_path >= ? AND file_path < ?`
const linkPlanDirEditorsQueryNoUpper = `
	SELECT DISTINCT session_id FROM file_changes
	 WHERE file_path >= ?`

// planPrefix is the exact prefix linkPlanDirEditors seeks: taskDir's
// plan/ subdirectory plus a trailing separator, so a sibling directory whose
// name merely starts with "plan" (or a slug sharing a prefix) never matches.
func planPrefix(taskDir string) string {
	return filepath.Join(taskDir, "plan") + string(filepath.Separator)
}

// prefixRange turns a literal path prefix into the half-open byte range
// [lo, hi) equivalent to `col LIKE prefix || '%'` under SQLite's default
// BINARY collation: lo is the prefix itself, hi is the prefix with its last
// byte that is below 0xFF incremented, after trimming any trailing 0xFF bytes
// (which already compare as the maximum and can never be incremented). hi is
// "" when every byte is 0xFF (or the prefix is empty) — the range is then
// open-ended above, which the caller must treat as "no upper bound".
func prefixRange(prefix string) (lo, hi string) {
	b := []byte(prefix)
	i := len(b)
	for i > 0 && b[i-1] == 0xFF {
		i--
	}
	if i == 0 {
		return prefix, ""
	}
	hiBytes := make([]byte, i)
	copy(hiBytes, b[:i])
	hiBytes[i-1]++
	return prefix, string(hiBytes)
}

// linkPlanDirEditors links sessions that edited files under the task's plan dir
// (prefix: the dir plus a trailing separator, see card.planPrefix) to that task. Both zones are covered because the caller iterates every card, working and
// archive alike — a session may well keep editing a plan after it was archived.
func (s *Scanner) linkPlanDirEditors(taskID int64, prefix string, warn func(string, ...any)) {
	if prefix == "" {
		return
	}
	lo, hi := prefixRange(prefix)
	// Collect before writing — single connection, see linkRunSessions.
	var sessionIDs []int64
	var rows *sql.Rows
	var err error
	if hi == "" {
		rows, err = s.db.Query(linkPlanDirEditorsQueryNoUpper, lo)
	} else {
		rows, err = s.db.Query(linkPlanDirEditorsQuery, lo, hi)
	}
	if err != nil {
		warn("plan-dir links task#%d: %v", taskID, err)
		return
	}
	for rows.Next() {
		var sessionID int64
		if err := rows.Scan(&sessionID); err != nil {
			rows.Close()
			warn("plan-dir links task#%d: %v", taskID, err)
			return
		}
		sessionIDs = append(sessionIDs, sessionID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		warn("plan-dir links task#%d: %v", taskID, err)
		return
	}

	conf := planDirLinkConfidence
	for _, sessionID := range sessionIDs {
		if err := s.upsertLink(taskID, sessionID, "heuristic", &conf); err != nil {
			warn("plan-dir link task#%d→session#%d: %v", taskID, sessionID, err)
		}
	}
}

// escapeLike neutralises LIKE's wildcards in a literal prefix.
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	return strings.ReplaceAll(s, "_", `\_`)
}

// upsertLink writes one task↔session link, with the never-downgrade rule that now
// lives in internal/runcore — the run engines write explicit links through the same
// statement, and two copies of "explicit always wins" is one copy too many for a
// rule whose whole job is to be consistent across writers.
//
// A link that did not exist before also triggers one workaround-words scan of
// the session (verify-not-trust phase 5): an interactive run-plan session is
// tailed BEFORE this pass links it to its plan, so the ingest hook — which only
// scans phase-linked sessions — saw nothing to do for it. Callers never hold a
// cursor here (single connection), which the scan's own reads rely on.
func (s *Scanner) upsertLink(taskID, sessionID int64, source string, confidence *float64) error {
	var existed int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM task_sessions WHERE task_id = ? AND session_id = ?`,
		taskID, sessionID).Scan(&existed); err != nil {
		return err
	}
	if err := runcore.UpsertLink(s.db, taskID, sessionID, source, confidence); err != nil {
		return err
	}
	if existed == 0 {
		s.scanWorkaround(sessionID)
	}
	return nil
}

// scanWorkaround scans a newly linked session for workaround words. Best-effort:
// the hits are a hint, so a failure is logged and the link stands.
func (s *Scanner) scanWorkaround(sessionID int64) {
	var uuid string
	if err := s.db.QueryRow(`SELECT session_uuid FROM sessions WHERE id = ?`, sessionID).Scan(&uuid); err != nil {
		return
	}
	if _, err := workaround.ScanSession(s.db, workaround.Default(), uuid, time.Now()); err != nil {
		log.Printf("warn: wsingest: workaround scan of session %s: %v", uuid, err)
	}
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
