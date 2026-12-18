package wsingest

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// specsInsertProject registers a telemetry project row (what ingest writes the
// first time a session runs in that checkout) and returns its id.
func specsInsertProject(t *testing.T, db *sql.DB, path, slug string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO projects (path, slug, name, first_seen) VALUES (?, ?, ?, '2026-07-01T00:00:00Z')`,
		path, slug, slug)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// SC-11: the specs walk covers every known project, not only the ones that
// have a workspace namespace — a project row whose checkout holds
// specs/001-demo/ yields the plan, filed under a workspace row of its own.
func TestSpecsScan_SC11_ProjectWithoutNamespaceIsWalked(t *testing.T) {
	db := testDB(t)
	base := t.TempDir()
	wsRoot := filepath.Join(base, "ws")
	if err := os.MkdirAll(wsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	projRoot := filepath.Join(base, "solo")
	specsGitProject(t, projRoot)
	pid := specsInsertProject(t, db, projRoot, "solo")

	specsScan(t, db, wsRoot)
	specsScan(t, db, wsRoot) // idempotent: still one row each

	r := specsTask(t, db, "001-demo")
	if r.archived {
		t.Errorf("001-demo archived, want working")
	}
	if !specsTask(t, db, "002-old").archived {
		t.Errorf("002-old not archived")
	}
	var gotPID int64
	if err := db.QueryRow(`SELECT project_id FROM tasks WHERE external_id='001-demo'`).Scan(&gotPID); err != nil {
		t.Fatal(err)
	}
	if gotPID != pid {
		t.Errorf("001-demo project_id = %d, want %d", gotPID, pid)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM workspaces WHERE project_id = ?`, pid); n != 1 {
		t.Errorf("workspace rows for the project = %d, want 1", n)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM epic_phases e JOIN tasks t ON t.id = e.workspace_task_id WHERE t.external_id='001-demo'`); n != 1 {
		t.Errorf("001-demo phases = %d, want 1", n)
	}
}

// A known project with no plans home, or a home with no plan dirs, gets no
// workspace row: the walk only files plans, it does not register projects.
func TestSpecsScan_SC11_ProjectWithoutPlansGetsNoWorkspaceRow(t *testing.T) {
	db := testDB(t)
	base := t.TempDir()
	wsRoot := filepath.Join(base, "ws")
	plain := filepath.Join(base, "plain") // no .git
	empty := filepath.Join(base, "empty") // git, specs/ holds only constitution.md
	for _, d := range []string{wsRoot, plain, filepath.Join(empty, ".git")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	specsWrite(t, filepath.Join(empty, "specs", "constitution.md"), "# Constitution\n")
	specsInsertProject(t, db, plain, "plain")
	specsInsertProject(t, db, empty, "empty")

	specsScan(t, db, wsRoot)
	if n := count(t, db, `SELECT COUNT(*) FROM workspaces`); n != 0 {
		t.Errorf("workspace rows = %d, want 0", n)
	}
}

// A project already walked through its namespace is not walked again through
// its project row (no second task row), and a project row whose slug equals a
// namespace mapped elsewhere does not take that namespace's workspace row.
func TestSpecsScan_SC11_ProjectRowDoesNotDuplicateOrClobberNamespace(t *testing.T) {
	db := testDB(t)
	wsRoot, projRoot := specsFixture(t) // namespace "demo" → projRoot
	specsGitProject(t, projRoot)
	// The namespace's project carries a registry slug of its own ("proj"), so
	// the slug "demo" is free for another project row.
	specsInsertProject(t, db, projRoot, "proj")
	specsScan(t, db, wsRoot)

	other := filepath.Join(filepath.Dir(projRoot), "other")
	specsGitProject(t, other)
	otherPID := specsInsertProject(t, db, other, "demo") // same slug as the namespace

	specsScan(t, db, wsRoot)

	var code string
	if err := db.QueryRow(`SELECT code_path FROM workspaces WHERE slug='demo'`).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if code != projRoot {
		t.Errorf("namespace demo code_path = %q, want %q (clobbered)", code, projRoot)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id='001-demo' AND project_id = ?`, otherPID); n != 1 {
		t.Errorf("other project's 001-demo rows = %d, want 1", n)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id='001-demo'`); n != 2 {
		t.Errorf("001-demo rows across both projects = %d, want 2", n)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id='2026-07-01-legacy-plan'`); n != 1 {
		t.Errorf("legacy plan rows = %d, want 1", n)
	}
}
