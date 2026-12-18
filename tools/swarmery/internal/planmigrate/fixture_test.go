package planmigrate_test

// The world every planmigrate test starts from: a legacy private workspace
// (<HOME>/swarmery-workspace/acme/workspace/{working,archive}/YYYY/MM/DD/<slug>/
// with a plan/ dir each) that the daemon has already indexed, and the
// project's own git checkout with no specs/ yet. Nothing here knows how the
// migration works — it only builds the "before" and reads the "after".

import (
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planmigrate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// legacyPlan is one plan as the old workspace holds it. Its date is the task's
// start date (the YYYY/MM/DD of its folder); oldID is the id links carry today.
type legacyPlan struct {
	zone  string // "working" or "archive"
	date  string // YYYY-MM-DD
	slug  string
	title string
}

func (p legacyPlan) oldID() string { return p.date + "-" + p.slug }

var (
	zulu  = legacyPlan{zone: "archive", date: "2026-01-10", slug: "zulu", title: "Zulu archived plan"}
	alpha = legacyPlan{zone: "working", date: "2026-02-05", slug: "alpha", title: "Alpha working plan"}
	mike  = legacyPlan{zone: "working", date: "2026-03-01", slug: "mike", title: "Mike working plan"}
	kilo  = legacyPlan{zone: "working", date: "2026-04-12", slug: "kilo", title: "Kilo working plan"}

	// Neither alphabetical nor in date order, and working/ and archive/ mixed:
	// only the start date can put them in the order the tests expect.
	allPlans = []legacyPlan{alpha, kilo, mike, zulu}
)

// The plan files every legacy plan carries in its plan/ dir.
const (
	planReadme = "README.md"
	phaseOne   = "phase-1-schema.md"
	phaseTwo   = "phase-2-parser.md"
	planSpec   = "spec.md"
)

type fixture struct {
	home string // $HOME for the test
	root string // the legacy workspace root: <home>/swarmery-workspace
	ns   string // the project's namespace in it: <root>/acme
	code string // the project's git checkout, where specs/ belongs
	db   *sql.DB
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	f := &fixture{home: filepath.Join(base, "home")}
	f.root = filepath.Join(f.home, "swarmery-workspace")
	f.ns = filepath.Join(f.root, "acme")
	f.code = filepath.Join(base, "code", "acme")

	t.Setenv("HOME", f.home)
	t.Setenv("AGENT_WORKSPACE_ROOT", f.root)
	t.Setenv("SWARMERY_WORKSPACE_ROOT", f.root)

	// The project checkout: a git repository that keeps no plans yet.
	if err := os.MkdirAll(f.code, 0o755); err != nil {
		t.Fatal(err)
	}
	git := exec.Command("git", "init", "-q", f.code)
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	writeFile(t, filepath.Join(f.code, ".claude", "project.json"), `{"name": "acme"}`+"\n")

	// The legacy namespace, mapped to the checkout the way consumers map it.
	writeFile(t, filepath.Join(f.ns, "overlay", "project.json"),
		fmt.Sprintf(`{"name": "acme", "codePath": %q}`+"\n", f.code))
	for _, p := range allPlans {
		f.writeLegacyPlan(t, p)
	}

	db, err := store.Open(filepath.Join(f.home, ".swarmery", "swarmery.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	f.db = db
	if _, err := db.Exec(`INSERT INTO projects (path, slug, name, first_seen)
		VALUES (?, 'acme', 'Acme', '2026-01-01T00:00:00Z')`, f.code); err != nil {
		t.Fatalf("seed project: %v", err)
	}

	// The daemon has indexed the old workspace: every plan is a task with its
	// two phases, under its old id.
	f.scan(t, wsingest.Config{WorkspaceRoot: f.root})
	for _, p := range allPlans {
		if n := f.count(t, `SELECT COUNT(*) FROM epic_phases WHERE workspace_task_id =
			(SELECT id FROM tasks WHERE external_id = ? ORDER BY id DESC LIMIT 1)`, p.oldID()); n != 2 {
			t.Fatalf("fixture: plan %s indexed with %d phases, want 2", p.oldID(), n)
		}
	}
	return f
}

func (f *fixture) options() planmigrate.Options {
	return planmigrate.Options{WorkspaceRoot: f.root}
}

func (f *fixture) apply(t *testing.T) {
	t.Helper()
	if _, err := planmigrate.Apply(f.db, f.options()); err != nil {
		t.Fatalf("Apply: %v", err)
	}
}

func (f *fixture) scan(t *testing.T, cfg wsingest.Config) {
	t.Helper()
	if _, err := wsingest.New(f.db, cfg).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}
}

// taskDir is the plan's task folder in the legacy workspace.
func (f *fixture) taskDir(p legacyPlan) string {
	return filepath.Join(f.ns, "workspace", p.zone, p.date[0:4], p.date[5:7], p.date[8:10], p.slug)
}

func (f *fixture) specsDir() string { return filepath.Join(f.code, "specs") }

// specsPlans lists the NNN-slug plan dirs in the checkout's specs/, sorted.
func (f *fixture) specsPlans(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(f.specsDir())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && specsNameRe.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

var specsNameRe = regexp.MustCompile(`^\d{3,}-[a-z0-9][a-z0-9-]*$`)

// migratedDir is the one specs/NNN-<slug> dir the plan moved to.
func (f *fixture) migratedDir(t *testing.T, p legacyPlan) string {
	t.Helper()
	var hits []string
	for _, name := range f.specsPlans(t) {
		if strings.HasSuffix(name, "-"+p.slug) {
			hits = append(hits, name)
		}
	}
	if len(hits) != 1 {
		t.Fatalf("plan %s: specs/ holds %v for it, want exactly one NNN-%s dir", p.oldID(), hits, p.slug)
	}
	return filepath.Join(f.specsDir(), hits[0])
}

// markRun sets the run state of the plan's first phase ("running" starts a
// run, "done" ends it) — what the daemon records while an agent works on it.
func (f *fixture) markRun(t *testing.T, p legacyPlan, state string) {
	t.Helper()
	res, err := f.db.Exec(`UPDATE epic_phases SET run_state = ?, run_started_at = '2026-04-12T09:00:00Z'
		WHERE seq = 1 AND workspace_task_id IN (SELECT id FROM tasks WHERE external_id = ?)`, state, p.oldID())
	if err != nil {
		t.Fatalf("mark run %s: %v", state, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		t.Fatalf("mark run %s: plan %s has no indexed phase 1", state, p.oldID())
	}
}

func (f *fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

// doneCheckboxes is what the index says about a plan's phases: ticked boxes
// summed over its phases, for the newest task carrying that id.
func (f *fixture) doneCheckboxes(t *testing.T, externalID string) (phases, done int) {
	t.Helper()
	err := f.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(checkboxes_done), 0) FROM epic_phases
		WHERE workspace_task_id = (SELECT id FROM tasks WHERE external_id = ? ORDER BY id DESC LIMIT 1)`,
		externalID).Scan(&phases, &done)
	if err != nil {
		t.Fatalf("checkboxes of %s: %v", externalID, err)
	}
	return phases, done
}

// aliasRowsNaming counts the task_aliases rows with any column equal to v —
// read without assuming the table's column names.
func aliasRowsNaming(t *testing.T, db *sql.DB, v string) int {
	t.Helper()
	rows, err := db.Query(`SELECT * FROM task_aliases`)
	if err != nil {
		t.Fatalf("read task_aliases: %v", err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		for _, c := range vals {
			if cellString(c) == v {
				n++
				break
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return n
}

func cellString(v any) string {
	switch x := v.(type) {
	case nil:
		return "<NULL>"
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

// markerAtOrAbove reports whether a .migrated marker sits in dir or in any of
// its parents up to and including stop.
func markerAtOrAbove(dir, stop string) bool {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".migrated")); err == nil {
			return true
		}
		if d == stop || d == filepath.Dir(d) {
			return false
		}
	}
}

// snapshot maps every file and dir under the roots to its content ("<dir>" for
// a dir); .git internals are left out — git may refresh its own index.
func snapshot(t *testing.T, roots ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == ".git" {
				return filepath.SkipDir
			}
			if d.IsDir() {
				out[path] = "<dir>"
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[path] = string(raw)
			return nil
		})
		if err != nil {
			t.Fatalf("snapshot %s: %v", root, err)
		}
	}
	return out
}

// snapshotDiff names what changed between two snapshots ("" when nothing).
func snapshotDiff(before, after map[string]string) string {
	var diffs []string
	for p, v := range before {
		w, ok := after[p]
		switch {
		case !ok:
			diffs = append(diffs, "removed "+p)
		case w != v:
			diffs = append(diffs, "changed "+p)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			diffs = append(diffs, "added "+p)
		}
	}
	sort.Strings(diffs)
	return strings.Join(diffs, "\n")
}

// dumpTables renders the rows of the tables a migration could touch, in a
// stable order, so two dumps compare equal exactly when the rows are equal.
func dumpTables(t *testing.T, db *sql.DB) string {
	t.Helper()
	var b strings.Builder
	for _, table := range []string{"projects", "workspaces", "tasks", "task_artifacts", "epic_phases",
		"plan_runs", "task_sessions", "task_aliases"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			fmt.Fprintf(&b, "== %s (absent)\n", table)
			continue
		}
		rows, err := db.Query(`SELECT * FROM ` + table)
		if err != nil {
			t.Fatalf("dump %s: %v", table, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			cells := make([]string, len(vals))
			for i, v := range vals {
				cells[i] = cellString(v)
			}
			lines = append(lines, strings.Join(cells, " | "))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		sort.Strings(lines)
		fmt.Fprintf(&b, "== %s (%s)\n%s\n", table, strings.Join(cols, ","), strings.Join(lines, "\n"))
	}
	return b.String()
}

// keptLines is what must survive the move byte for byte: every checkbox line
// and every Status: line, in order.
func keptLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if checkboxLineRe.MatchString(line) || statusLineRe.MatchString(line) {
			out = append(out, line)
		}
	}
	return out
}

var (
	checkboxLineRe = regexp.MustCompile(`^\s*[-*+]\s+\[[ xX]\]`)
	statusLineRe   = regexp.MustCompile(`^\*{0,2}Status:`)
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

// writeLegacyPlan writes the task card and its plan/ dir: a README with the
// phase-sequencing table, two phase docs with ticked and open boxes and their
// own Status: rows (bold and bare), and a spec with criteria boxes.
func (f *fixture) writeLegacyPlan(t *testing.T, p legacyPlan) {
	t.Helper()
	dir := f.taskDir(p)
	status, finished := "active", "—"
	if p.zone == "archive" {
		status, finished = "done", p.date
	}
	writeFile(t, filepath.Join(dir, "README.md"), fmt.Sprintf(`# Task: %s

- **ID**: %s
- **Статус**: %s
- **Старт**: %s · **Завершено**: %s
- **Ціль**: carry the %s work through two phases
`, p.title, p.oldID(), status, p.date, finished, p.slug))

	plan := filepath.Join(dir, "plan")
	writeFile(t, filepath.Join(plan, planReadme), fmt.Sprintf(`# %s

Objective: carry the %s work through two phases.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Schema | `+"`%s`"+` | — |
| 2 | Parser | `+"`%s`"+` | 1 |

**Critical path:** 1 → 2.
`, p.title, p.slug, phaseOne, phaseTwo))

	writeFile(t, filepath.Join(plan, phaseOne), fmt.Sprintf(`# Phase 1 — Schema

**Status:** Done · base 1a2b3c4
**Covers:** SC-1

## Objective

Add the %[1]s table.

## Acceptance criteria

- [x] Migration for %[1]s created and applied.
- [X] Store helper upserts a %[1]s row.
  - [x] Nested check stays nested.
- [ ] Endpoint returns 201 with the %[1]s DTO.

## Completion Report

Shipped the %[1]s table.
`, p.slug))

	writeFile(t, filepath.Join(plan, phaseTwo), fmt.Sprintf(`# Phase 2 — Parser

Status: In progress — task 2 of 4

## Acceptance criteria

- [x] Parser reads the %[1]s header.
- [ ]  Parser reads the %[1]s body (two spaces after the box).
* [ ] Star bullets for %[1]s count too.

## Completion Report
`, p.slug))

	writeFile(t, filepath.Join(plan, planSpec), fmt.Sprintf(`# Spec — %[1]s

- [x] **SC-1** — the %[1]s table exists
- [ ] **SC-2** — the parser reads %[1]s
`, p.slug))
}
