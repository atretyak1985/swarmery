package wsingest

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// specsWrite writes one file, creating its parent dirs.
func specsWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// specsPlanReadme is a specs/NNN-slug/README.md: the plan's first file carries
// its start date and status, plus the usual phase sequencing table.
func specsPlanReadme(title, started, status string) string {
	return "# " + title + "\n\n" +
		"**Started:** " + started + "\n" +
		"**Status:** " + status + "\n\n" +
		"| # | Phase | Doc | Depends on |\n|---|---|---|---|\n" +
		"| 1 | Demo | `phase-1-demo.md` | — |\n"
}

const specsPhaseDoc = "# Phase 1 — Demo\n\n## Acceptance criteria\n- [x] a\n- [ ] b\n\n## Completion Report\n"

// specsFixture lays out one workspace namespace "demo" whose overlay maps it to
// a project checkout (codePath), and returns (workspaceRoot, projectRoot). The
// project dir is created empty; callers add .git / specs / .claude as needed.
// The legacy workspace also carries one old-style plan card, so both layouts
// are present in the same scan pass.
func specsFixture(t *testing.T) (wsRoot, projRoot string) {
	t.Helper()
	base := t.TempDir()
	wsRoot = filepath.Join(base, "ws")
	projRoot = filepath.Join(base, "proj")
	if err := os.MkdirAll(projRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]string{"name": "demo", "codePath": projRoot})
	if err != nil {
		t.Fatal(err)
	}
	specsWrite(t, filepath.Join(wsRoot, "demo", "overlay", "project.json"), string(overlay))

	legacy := filepath.Join(wsRoot, "demo", "workspace", "working", "2026", "07", "01", "legacy-plan")
	specsWrite(t, filepath.Join(legacy, "README.md"),
		"# Task: Legacy plan\n\n- **Статус**: active\n- **Ціль**: legacy goal\n")
	specsWrite(t, filepath.Join(legacy, "plan", "README.md"), "# Legacy plan\n\n"+
		"| # | Phase | Doc | Depends on |\n|---|---|---|---|\n"+
		"| 1 | One | `phase-1-one.md` | — |\n"+
		"| 2 | Two | `phase-2-two.md` | 1 |\n")
	specsWrite(t, filepath.Join(legacy, "plan", "phase-1-one.md"),
		"# Phase 1 — One\n\n## Acceptance criteria\n- [x] a\n\n## Completion Report\n")
	specsWrite(t, filepath.Join(legacy, "plan", "phase-2-two.md"),
		"# Phase 2 — Two\n\n## Acceptance criteria\n- [ ] b\n\n## Completion Report\n")
	return wsRoot, projRoot
}

// specsGitProject makes projRoot a git repo carrying specs/001-demo (active),
// specs/002-old (archived) and the repo's specs/constitution.md.
func specsGitProject(t *testing.T, projRoot string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(projRoot, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	specs := filepath.Join(projRoot, "specs")
	specsWrite(t, filepath.Join(specs, "constitution.md"), "# Constitution\n\n### C-1 — Something\n")
	specsWrite(t, filepath.Join(specs, "001-demo", "README.md"), specsPlanReadme("Demo plan", "2026-07-20", "active"))
	specsWrite(t, filepath.Join(specs, "001-demo", "phase-1-demo.md"), specsPhaseDoc)
	specsWrite(t, filepath.Join(specs, "002-old", "README.md"), specsPlanReadme("Old plan", "2026-06-02", "archived"))
	specsWrite(t, filepath.Join(specs, "002-old", "phase-1-demo.md"), specsPhaseDoc)
}

func specsScan(t *testing.T, db *sql.DB, wsRoot string) {
	t.Helper()
	if _, err := New(db, Config{WorkspaceRoot: wsRoot}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}
}

type specsTaskRow struct {
	status    string
	startedAt string
	archived  bool
}

// specsTask loads the single tasks row with that external id; zero or several
// rows fail the test.
func specsTask(t *testing.T, db *sql.DB, externalID string) specsTaskRow {
	t.Helper()
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id = ?`, externalID); n != 1 {
		t.Fatalf("tasks rows with external_id %q = %d, want exactly 1", externalID, n)
	}
	var r specsTaskRow
	var archivedAt sql.NullString
	if err := db.QueryRow(`SELECT status, started_at, archived_at FROM tasks WHERE external_id = ?`, externalID).
		Scan(&r.status, &r.startedAt, &archivedAt); err != nil {
		t.Fatal(err)
	}
	r.archived = archivedAt.Valid
	return r
}

// SC-11: specs/001-demo/ in the project repo root becomes a plan with id
// "001-demo" — not a date-prefixed workspace id.
func TestSpecsScan_SC11_PlanDirBecomesTaskWithItsDirName(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	specsScan(t, db, wsRoot)

	specsTask(t, db, "001-demo")
}

// SC-11: the plan's start date is the **Started:** line of its README.md.
func TestSpecsScan_SC11_StartedLineIsTheStartDate(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	specsScan(t, db, wsRoot)

	if r := specsTask(t, db, "001-demo"); len(r.startedAt) < 10 || r.startedAt[:10] != "2026-07-20" {
		t.Errorf("001-demo started_at = %q, want the **Started:** date 2026-07-20", r.startedAt)
	}
}

// SC-11: **Status:** active keeps the plan in the working zone (not archived).
func TestSpecsScan_SC11_StatusActiveIsNotArchived(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	specsScan(t, db, wsRoot)

	r := specsTask(t, db, "001-demo")
	if r.archived {
		t.Errorf("001-demo (**Status:** active) is archived, want working zone")
	}
	if r.status != "running" {
		t.Errorf("001-demo status = %q, want running", r.status)
	}
}

// SC-11: **Status:** archived puts the plan in the archive zone — the folder
// never moves, the README line alone says it is archived.
func TestSpecsScan_SC11_StatusArchivedIsArchived(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	specsScan(t, db, wsRoot)

	r := specsTask(t, db, "002-old")
	if !r.archived {
		t.Errorf("002-old (**Status:** archived) has no archived_at, want archive zone")
	}
	if r.status != "done" {
		t.Errorf("002-old status = %q, want done", r.status)
	}
}

// SC-11: the plan's phases are indexed, which is what puts it on the Plans page.
func TestSpecsScan_SC11_PlanPhasesAreIndexed(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	specsScan(t, db, wsRoot)

	if n := count(t, db, `SELECT COUNT(*) FROM epic_phases e JOIN tasks t ON t.id = e.workspace_task_id
		WHERE t.external_id = '001-demo'`); n != 1 {
		t.Errorf("001-demo epic_phases = %d, want 1", n)
	}
}

// SC-11: specs/constitution.md is a file next to the plans, not a plan.
func TestSpecsScan_SC11_ConstitutionIsNotAPlan(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	specsScan(t, db, wsRoot)

	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id LIKE '%constitution%'`); n != 0 {
		t.Errorf("constitution.md became %d task row(s), want none", n)
	}
	// Exactly the two specs plans plus the one legacy card.
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE source = 'workspace'`); n != 3 {
		t.Errorf("workspace tasks = %d, want 3 (001-demo, 002-old, legacy card)", n)
	}
}

// SC-12: a project root that is not a git repo reads plans from
// <plansRepo>/specs/, plansRepo taken from the project's .claude/project.json.
func TestSpecsScan_SC12_NonGitRootReadsPlansRepoSpecs(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	plansRepo := filepath.Join(projRoot, "plans-repo")
	if err := os.MkdirAll(filepath.Join(plansRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	specsWrite(t, filepath.Join(projRoot, ".claude", "project.json"), `{"name":"demo","plansRepo":"plans-repo"}`)
	specsWrite(t, filepath.Join(plansRepo, "specs", "003-multi", "README.md"), specsPlanReadme("Multi plan", "2026-08-03", "active"))
	specsWrite(t, filepath.Join(plansRepo, "specs", "003-multi", "phase-1-demo.md"), specsPhaseDoc)
	specsScan(t, db, wsRoot)

	r := specsTask(t, db, "003-multi")
	if len(r.startedAt) < 10 || r.startedAt[:10] != "2026-08-03" {
		t.Errorf("003-multi started_at = %q, want 2026-08-03", r.startedAt)
	}
	if r.archived {
		t.Errorf("003-multi archived, want working zone")
	}
}

// SC-11 (compatibility): a plan in the old workspace layout, scanned in the
// same pass as specs/ plans, keeps its date-prefixed id and its phases.
func TestSpecsScan_SC11_LegacyWorkspacePlanKeepsIdAndPhases(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t)
	specsGitProject(t, projRoot)
	specsScan(t, db, wsRoot)

	// The specs plan is there in this very pass …
	specsTask(t, db, "001-demo")
	// … and the legacy card is still indexed under its old id, with both phases.
	if r := specsTask(t, db, "2026-07-01-legacy-plan"); r.archived || r.status != "running" {
		t.Errorf("legacy plan row = %+v, want running, not archived", r)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM epic_phases e JOIN tasks t ON t.id = e.workspace_task_id
		WHERE t.external_id = '2026-07-01-legacy-plan'`); n != 2 {
		t.Errorf("legacy plan epic_phases = %d, want 2", n)
	}
}
