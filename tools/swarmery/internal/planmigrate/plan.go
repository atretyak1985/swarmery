package planmigrate

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Move kinds.
const (
	KindPlan    = "plan"    // a task dir with plan/README.md → specs/NNN-slug/
	KindCard    = "card"    // a card-* task dir → the project's service tree, same id
	KindService = "service" // any other workspace entry → the project's service tree
)

// Why a move is left where it is. A skipped entry is listed, never moved.
const (
	// SkipActiveRun: a phase or plan run of it is running (or a phase run is
	// blocked on a decision), a planning session is open on its folder, or —
	// with Options.HoldInProgress — one of its phase docs says
	// `Status: In progress`. The same command moves it once that ends.
	SkipActiveRun = "active-run"
	// SkipAlreadyMigrated: the old dir carries the .migrated marker.
	SkipAlreadyMigrated = "already-migrated"
	// SkipNoReadme: a task dir that is neither a card nor holds plan/README.md.
	SkipNoReadme = "no-readme"
	// SkipNoPlansHome: the project has no plans home — not a git repository and
	// no plansRepo setting in its .claude/project.json.
	SkipNoPlansHome = "no-plans-home"
	// SkipNoProject: the namespace maps to no project checkout, so there is no
	// project to move it into.
	SkipNoProject = "no-project"
	// SkipTargetExists: a card's or a plan's attic target is already there.
	SkipTargetExists = "target-exists"
)

// Move is one entry of the migration: what it is, where it is, where it goes.
type Move struct {
	Project string // the namespace in the old workspace
	Kind    string // KindPlan | KindCard | KindService
	OldID   string // "2026-12-16-source-tree"; a service entry's name
	OldDir  string
	NewID   string // "012-source-tree" for a plan; a card keeps its id
	NewDir  string
	Started time.Time // the start date in the old path
	// Archived: the plan sat in archive/ — its README gets Status: archived.
	Archived bool
	Skip     string // "" or one of the Skip* reasons
	Reason   string // what the skip means for this entry, when there is more to say
	Files    int    // files the move copies
	// AtticDir is where a plan's task-dir files outside plan/ go ("" when the
	// task dir holds nothing else).
	AtticDir string
	// Status is the **Status:** value a plan's README gets.
	Status      string
	ProjectPath string // the project checkout the namespace maps to
	// Done is set by Apply once the entry has moved.
	Done bool
	// Conflicts counts the service files Apply left in the old tree because
	// the target already held a different file of that name.
	Conflicts int
	// InProgressDoc names the phase doc (a basename in plan/) whose
	// `Status: In progress` row held the plan as active-run; "" otherwise.
	InProgressDoc string

	slug        string
	home        planhome.Home
	workspaceID int64
	taskID      int64
	// oldDirsDB are other spellings of OldDir the index may hold: the root the
	// daemon scanned with need not be the one this run was given.
	oldDirsDB []string
}

// Options select what a run covers.
type Options struct {
	// WorkspaceRoot is the old private workspace; "" → wsingest.Root().
	WorkspaceRoot string
	// Project limits the run to one namespace (its dir name); "" → all.
	Project string
	// HoldInProgress leaves a plan where it is (SkipActiveRun) when one of its
	// phase docs says `Status: In progress` — the row an executor writes when it
	// starts a phase, and the only trace of a phase worked on by hand, which has
	// no run in the database. `swarmery migrate-plans` sets it unless the
	// operator passes --include-in-progress for rows left stale by work that
	// ended. Runs, plan runs and open planning sessions hold a plan either way.
	HoldInProgress bool
}

func (o Options) root() string {
	if o.WorkspaceRoot != "" {
		return o.WorkspaceRoot
	}
	return wsingest.Root()
}

// Plan lists every move of a run without changing anything — files or
// database. Two calls over the same state return the same list: namespaces by
// name, then each namespace's task dirs by path, then its service entries; plan
// numbers follow (start date, slug).
func Plan(db *sql.DB, o Options) ([]Move, error) {
	root := o.root()
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // no old workspace: nothing to move
	}
	if err != nil {
		return nil, fmt.Errorf("planmigrate: workspace root: %w", err)
	}
	var moves []Move
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
			continue
		}
		if o.Project != "" && name != o.Project {
			continue
		}
		dir := filepath.Join(root, name)
		if !isDir(filepath.Join(dir, "workspace")) {
			continue // not a namespace (a stray dir)
		}
		nsMoves, err := planNamespace(db, name, dir, o.HoldInProgress)
		if err != nil {
			return nil, err
		}
		moves = append(moves, nsMoves...)
	}
	if err := number(moves); err != nil {
		return nil, err
	}
	return moves, nil
}

// namespace is one <root>/<slug> dir and what the index knows about it.
type namespace struct {
	slug    string
	dir     string
	wsID    int64  // its workspaces row (0 when never scanned)
	wsRoot  string // that row's root_path
	project string // the project checkout ("" when unmapped)
	home    planhome.Home
	homeErr error
	// holdInProgress is Options.HoldInProgress.
	holdInProgress bool
}

func loadNamespace(db *sql.DB, slug, dir string) (namespace, error) {
	ns := namespace{slug: slug, dir: dir}
	var root, code sql.NullString
	err := db.QueryRow(`SELECT id, root_path, code_path FROM workspaces WHERE slug = ?`, slug).
		Scan(&ns.wsID, &root, &code)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ns, fmt.Errorf("planmigrate: workspace %s: %w", slug, err)
	}
	ns.wsRoot = root.String
	// The overlay first, the way the scanner maps a namespace; the indexed
	// code_path covers the scanner's fallbacks (a project.json name, a basename).
	ns.project = overlayCodePath(dir)
	if ns.project == "" {
		ns.project = code.String
	}
	// A code path that is not a directory on this machine — a placeholder left
	// in a committed project.json, a checkout that moved — maps nothing. The
	// workspace row's own project is then the checkout: the scanner linked it.
	if ns.wsID != 0 && !isDir(ns.project) {
		if linked := linkedProjectPath(db, ns.wsID); isDir(linked) {
			ns.project = linked
		}
	}
	ns.home, ns.homeErr = planhome.Resolve(ns.project)
	return ns, nil
}

// linkedProjectPath is the path of the project the workspace row is linked to
// (workspaces.project_id); "" when it has none.
func linkedProjectPath(db *sql.DB, wsID int64) string {
	var path sql.NullString
	if err := db.QueryRow(`SELECT p.path FROM workspaces w JOIN projects p ON p.id = w.project_id WHERE w.id = ?`, wsID).
		Scan(&path); err != nil {
		return ""
	}
	return path.String
}

func overlayCodePath(nsDir string) string {
	raw, err := os.ReadFile(filepath.Join(nsDir, "overlay", "project.json"))
	if err != nil {
		return ""
	}
	var p struct {
		CodePath string `json:"codePath"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return ""
	}
	return strings.TrimSpace(p.CodePath)
}

func planNamespace(db *sql.DB, slug, dir string, holdInProgress bool) ([]Move, error) {
	wsDir := filepath.Join(dir, "workspace")
	if migrated(dir) {
		return []Move{{Project: slug, Kind: KindService, OldID: "workspace", OldDir: wsDir,
			Skip: SkipAlreadyMigrated, Reason: "the namespace carries " + planhome.MigratedMarker}}, nil
	}
	ns, err := loadNamespace(db, slug, dir)
	if err != nil {
		return nil, err
	}
	ns.holdInProgress = holdInProgress
	var moves []Move
	for _, zone := range []string{"working", "archive"} {
		dirs, _ := filepath.Glob(filepath.Join(wsDir, zone, "[0-9][0-9][0-9][0-9]", "[0-9][0-9]", "[0-9][0-9]", "*"))
		sort.Strings(dirs)
		for _, d := range dirs {
			if strings.HasPrefix(filepath.Base(d), ".") || !isDir(d) {
				continue
			}
			m, err := planTask(db, ns, zone, d)
			if err != nil {
				return nil, err
			}
			moves = append(moves, m)
		}
	}
	entries, err := os.ReadDir(wsDir)
	if err != nil {
		return nil, fmt.Errorf("planmigrate: read %s: %w", wsDir, err)
	}
	for _, e := range entries {
		name := e.Name()
		if name == "working" || name == "archive" || strings.HasPrefix(name, ".") {
			continue
		}
		moves = append(moves, planService(ns, filepath.Join(wsDir, name)))
	}
	return moves, nil
}

func planTask(db *sql.DB, ns namespace, zone, dir string) (Move, error) {
	zoneDir := filepath.Join(ns.dir, "workspace", zone)
	rel, err := filepath.Rel(zoneDir, dir)
	if err != nil {
		return Move{}, err
	}
	leaf := filepath.Base(dir)
	oldID := strings.ReplaceAll(filepath.ToSlash(filepath.Dir(rel)), "/", "-") + "-" + leaf
	m := Move{
		Project: ns.slug, Kind: KindPlan, OldID: oldID, OldDir: dir,
		Archived: zone == "archive", ProjectPath: ns.project, workspaceID: ns.wsID,
	}
	if t, err := time.ParseInLocation("2006-01-02", oldID[:10], time.UTC); err == nil {
		m.Started = t
	}
	if ns.wsRoot != "" && filepath.Clean(ns.wsRoot) != filepath.Clean(ns.dir) {
		m.oldDirsDB = []string{filepath.Join(ns.wsRoot, "workspace", zone, rel)}
	}
	card := strings.HasPrefix(leaf, "card-")
	if card {
		m.Kind = KindCard
	}
	if ns.wsID != 0 {
		err := db.QueryRow(`SELECT id FROM tasks WHERE workspace_id = ? AND external_id = ?`, ns.wsID, oldID).Scan(&m.taskID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return m, fmt.Errorf("planmigrate: task %s: %w", oldID, err)
		}
	}

	switch {
	case migrated(dir):
		m.Skip, m.NewID = SkipAlreadyMigrated, readMarker(dir)
		if m.NewID != "" {
			m.Reason = "moved to " + m.NewID
		}
		return m, nil
	case ns.project == "":
		m.Skip, m.Reason = SkipNoProject, "namespace "+ns.slug+" maps to no project checkout (overlay/project.json codePath)"
		return m, nil
	case !card && !isFile(filepath.Join(dir, "plan", "README.md")):
		m.Skip, m.Reason = SkipNoReadme, "no plan/README.md"
		return m, nil
	case !card && ns.homeErr != nil:
		m.Skip, m.Reason = SkipNoPlansHome, noHomeReason(ns)
		return m, nil
	}
	active, why, err := activeRun(db, m.taskID, dir)
	if err != nil {
		return m, err
	}
	if active {
		m.Skip, m.Reason = SkipActiveRun, why
		return m, nil
	}
	if !card && ns.holdInProgress {
		doc, err := inProgressDoc(filepath.Join(dir, "plan"))
		if err != nil {
			return m, err
		}
		if doc != "" {
			m.Skip, m.InProgressDoc = SkipActiveRun, doc
			m.Reason = doc + " says Status: In progress"
			return m, nil
		}
	}

	service := planhome.ServiceWorkspace(ns.project)
	if card {
		m.NewID = oldID
		m.NewDir = filepath.Join(service, zone, rel)
		m.Files = countFiles(dir, nil)
		if exists(m.NewDir) {
			m.Skip, m.Reason = SkipTargetExists, m.NewDir+" already exists"
		}
		return m, nil
	}

	m.slug = slugify(leaf)
	m.home = ns.home
	m.Status = planStatus(dir, m.Archived)
	m.Files = countFiles(filepath.Join(dir, "plan"), skipBackups)
	if hasRest(dir) {
		m.AtticDir = filepath.Join(service, "attic", oldID)
		m.Files += countFiles(dir, skipPlanAndMarker(dir))
		if exists(m.AtticDir) {
			m.Skip, m.Reason = SkipTargetExists, m.AtticDir+" already exists"
		}
	}
	return m, nil
}

func noHomeReason(ns namespace) string {
	if errors.Is(ns.homeErr, planhome.ErrNoHome) {
		return ns.project + " is not a git repository and its .claude/project.json names no plansRepo"
	}
	return ns.homeErr.Error()
}

func planService(ns namespace, old string) Move {
	name := filepath.Base(old)
	m := Move{Project: ns.slug, Kind: KindService, OldID: name, OldDir: old, ProjectPath: ns.project}
	if ns.project == "" {
		m.Skip, m.Reason = SkipNoProject, "namespace "+ns.slug+" maps to no project checkout (overlay/project.json codePath)"
		return m
	}
	m.NewDir = filepath.Join(planhome.ServiceWorkspace(ns.project), name)
	m.NewID = m.NewDir
	if isDir(old) {
		if migrated(old) {
			m.Skip = SkipAlreadyMigrated
			return m
		}
		m.Files = countFiles(old, skipMarker(old))
		return m
	}
	if sameFile(old, m.NewDir) {
		m.Skip = SkipAlreadyMigrated
		return m
	}
	m.Files = 1
	return m
}

// number gives every plan that moves its NNN: per plans home, ordered by
// (start date, slug, old id), consecutive from planhome.NextNumber.
func number(moves []Move) error {
	groups := map[string][]int{}
	homes := map[string]planhome.Home{}
	for i := range moves {
		m := &moves[i]
		if m.Kind != KindPlan || m.Skip != "" {
			continue
		}
		groups[m.home.SpecsDir] = append(groups[m.home.SpecsDir], i)
		homes[m.home.SpecsDir] = m.home
	}
	dirs := make([]string, 0, len(groups))
	for d := range groups {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		idx := groups[dir]
		sort.SliceStable(idx, func(a, b int) bool {
			ma, mb := moves[idx[a]], moves[idx[b]]
			if !ma.Started.Equal(mb.Started) {
				return ma.Started.Before(mb.Started)
			}
			if ma.slug != mb.slug {
				return ma.slug < mb.slug
			}
			return ma.OldID < mb.OldID
		})
		next, err := planhome.NextNumber(homes[dir])
		if err != nil {
			// One project whose repository cannot be read (a broken .git) holds
			// its own plans, never every other project's.
			for _, i := range idx {
				moves[i].Skip, moves[i].Reason = SkipNoPlansHome, "the next plan number in "+dir+" cannot be read: "+err.Error()
			}
			continue
		}
		for _, i := range idx {
			m := &moves[i]
			m.NewID = planhome.DirName(next, m.slug)
			m.NewDir = filepath.Join(dir, m.NewID)
			if exists(m.NewDir) {
				m.Skip, m.Reason = SkipTargetExists, m.NewDir+" already exists"
				m.NewID, m.NewDir = "", ""
				continue
			}
			next++
		}
	}
	return nil
}

// activeRun reports whether the database shows the plan being worked on right
// now: a phase run running or blocked on a decision, a test-writer stage
// running, a plan run running, or a planning session (a new plan or a revision)
// still open on it. The phase docs' own `Status: In progress` rows are read
// apart (inProgressDoc), under Options.HoldInProgress.
func activeRun(db *sql.DB, taskID int64, dir string) (bool, string, error) {
	var n int
	if taskID != 0 {
		if err := db.QueryRow(`SELECT COUNT(*) FROM epic_phases WHERE workspace_task_id = ?
			AND (run_state IN ('running', 'blocked') OR testwriter_state = 'running')`, taskID).Scan(&n); err != nil {
			return false, "", fmt.Errorf("planmigrate: phase runs of task %d: %w", taskID, err)
		}
		if n > 0 {
			return true, "a phase run is running or waiting on a decision", nil
		}
		if err := db.QueryRow(`SELECT COUNT(*) FROM plan_runs WHERE workspace_task_id = ? AND run_state = 'running'`,
			taskID).Scan(&n); err != nil {
			return false, "", fmt.Errorf("planmigrate: plan run of task %d: %w", taskID, err)
		}
		if n > 0 {
			return true, "a plan run is running", nil
		}
	}
	planDir := filepath.Join(dir, "plan")
	sep := string(filepath.Separator)
	if err := db.QueryRow(`SELECT COUNT(*) FROM planning_sessions
		WHERE status NOT IN ('done', 'failed', 'cancelled')
		  AND ((mode = 'revise' AND revise_task_id = ?) OR plan_dir IN (?, ?, ?, ?))`,
		taskID, planDir, planDir+sep, dir, dir+sep).Scan(&n); err != nil {
		return false, "", fmt.Errorf("planmigrate: planning sessions on %s: %w", dir, err)
	}
	if n > 0 {
		return true, "a planning session is open on it", nil
	}
	return false, "", nil
}

// phaseDocRe matches a plan dir's phase docs the way the scanner lists them:
// phase-<n>-<slug>.md and the legacy step-<nn>-<name>.md. The plan README and
// spec.md are not phase docs — a README's `**Status:** active` row is the plan's
// own state, not a phase being worked on.
var phaseDocRe = regexp.MustCompile(`(?i)^(?:phase|step)-.*\.md$`)

// docStatusInProgress is wsingest.DocStatusOf's value for `Status: In progress`
// (and its spellings: WIP, active, running, started, partial).
const docStatusInProgress = "in_progress"

// inProgressDoc returns the first phase doc of planDir, by name, whose header
// says `Status: In progress` as the scanner reads it (wsingest.DocStatusOf);
// "" when none does.
func inProgressDoc(planDir string) (string, error) {
	entries, err := os.ReadDir(planDir)
	if err != nil {
		return "", fmt.Errorf("planmigrate: read %s: %w", planDir, err)
	}
	for _, e := range entries {
		if e.IsDir() || !phaseDocRe.MatchString(e.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(planDir, e.Name()))
		if err != nil {
			return "", fmt.Errorf("planmigrate: read %s: %w", filepath.Join(planDir, e.Name()), err)
		}
		if wsingest.DocStatusOf(string(raw)) == docStatusInProgress {
			return e.Name(), nil
		}
	}
	return "", nil
}

// cardStatusRe is the task card's `- **Статус**: …` field, as the scanner reads it.
var cardStatusRe = regexp.MustCompile(`(?im)\*\*(?:Статус|status)\*\*:\s*(.+?)\s*(?:·|$)`)

// planStatus is the README Status a moved plan gets: archived from archive/,
// paused when its card says so, active otherwise.
func planStatus(dir string, archived bool) string {
	if archived {
		return planhome.StatusArchived
	}
	raw, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err == nil {
		if m := cardStatusRe.FindStringSubmatch(string(raw)); m != nil &&
			strings.HasPrefix(strings.ToLower(strings.TrimSpace(m[1])), "paused") {
			return planhome.StatusPaused
		}
	}
	return planhome.StatusActive
}

// slugify turns a task dir name into the lower-case kebab slug a specs/ dir
// name requires (planhome.ParseDirName).
func slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	if s := strings.TrimRight(b.String(), "-"); s != "" {
		return s
	}
	return "plan"
}

// ─── filesystem reads ───────────────────────────────────────────────────────

func migrated(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, planhome.MigratedMarker))
	return err == nil
}

func readMarker(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, planhome.MigratedMarker))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func sameFile(a, b string) bool {
	ra, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	rb, err := os.ReadFile(b)
	return err == nil && string(ra) == string(rb)
}

// skipFunc reports whether a path under a copied tree is left out (a dir
// skipped this way is not descended into).
type skipFunc func(path string, d fs.DirEntry) bool

// skipBackups leaves the editor's .backups/ trees out of a plan copy.
func skipBackups(_ string, d fs.DirEntry) bool {
	return d.IsDir() && d.Name() == ".backups"
}

// skipMarker leaves root's own .migrated marker out.
func skipMarker(root string) skipFunc {
	marker := filepath.Join(root, planhome.MigratedMarker)
	return func(path string, _ fs.DirEntry) bool { return path == marker }
}

// skipPlanAndMarker is the rest of a task dir: everything but plan/ and the marker.
func skipPlanAndMarker(root string) skipFunc {
	plan := filepath.Join(root, "plan")
	marker := filepath.Join(root, planhome.MigratedMarker)
	return func(path string, _ fs.DirEntry) bool { return path == plan || path == marker }
}

// hasRest reports whether a task dir holds anything besides plan/ and the marker.
func hasRest(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name() != "plan" && e.Name() != planhome.MigratedMarker {
			return true
		}
	}
	return false
}

// countFiles counts the non-dir entries under root that a copy would write.
func countFiles(root string, skip skipFunc) int {
	n := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path != root && skip != nil && skip(path, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}
