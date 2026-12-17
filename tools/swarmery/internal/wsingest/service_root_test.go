package wsingest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskdir"
)

// serviceRootFixture registers one project (a git checkout) and returns its
// root plus an empty legacy workspace root for the scanner's config.
func serviceRootFixture(t *testing.T) (project, legacyRoot string) {
	t.Helper()
	project = filepath.Join(t.TempDir(), "projalpha")
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	legacyRoot = t.TempDir()
	return project, legacyRoot
}

// writeLegacyCard writes a hand-made card into the old workspace layout
// <root>/<slug>/workspace/working/YYYY/MM/DD/<leaf>/README.md and returns its dir.
func writeLegacyCard(t *testing.T, root, slug, date, leaf, title string) string {
	t.Helper()
	dir := filepath.Join(root, slug, "workspace", "working", date[0:4], date[5:7], date[8:10], leaf)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(dir, "README.md"), "# "+title+"\n\n- **Status**: active\n- **Goal**: legacy goal\n")
	return dir
}

// SC-14: a card micro-plan minted into <project>/.swarmery/workspace/working/…
// is indexed: its task row exists, belongs to that project, and its phase row
// points at the doc in the service tree.
func TestScan_SC14_IndexesACardUnderTheProjectServiceRoot(t *testing.T) {
	db := testDB(t)
	project, legacyRoot := serviceRootFixture(t)
	mustExec(t, db, `INSERT INTO projects (id, path, slug, name, first_seen)
		VALUES (7, ?, 'projalpha', 'Proj Alpha', '2026-06-01T00:00:00Z')`, project)

	minted, err := taskdir.MintMicroPlanIn(filepath.Join(project, ".swarmery"), taskdir.Card{
		ExternalID: "T-7", Title: "Card in the service tree", Prompt: "do it",
	}, time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("MintMicroPlanIn: %v", err)
	}

	if _, err := New(db, Config{WorkspaceRoot: legacyRoot}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}

	var (
		taskID    int64
		projectID int64
		title     string
	)
	if err := db.QueryRow(`SELECT id, project_id, title FROM tasks
		 WHERE source='workspace' AND external_id='2026-12-17-card-t-7'`).Scan(&taskID, &projectID, &title); err != nil {
		t.Fatalf("the card under the project's service root was not indexed: %v", err)
	}
	if projectID != 7 {
		t.Errorf("project_id = %d, want 7 (the project whose .swarmery/ holds the card)", projectID)
	}
	if title != "Card in the service tree" {
		t.Errorf("title = %q, want the card's", title)
	}
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE workspace_task_id = ?`, taskID).Scan(&docPath); err != nil {
		t.Fatalf("no phase row for the service-tree micro-plan: %v", err)
	}
	if want := taskdir.PhaseDocPath(minted); docPath != want {
		t.Errorf("doc_path = %q, want %q", docPath, want)
	}
}

// SC-14: the old workspace keeps showing on the dashboard — a card that already
// lives in the legacy workspace tree is still indexed next to the new tree.
func TestScan_SC14_KeepsIndexingTheLegacyWorkspaceBesideTheServiceRoot(t *testing.T) {
	db := testDB(t)
	project, legacyRoot := serviceRootFixture(t)
	mustExec(t, db, `INSERT INTO projects (id, path, slug, name, first_seen)
		VALUES (7, ?, 'projalpha', 'Proj Alpha', '2026-06-01T00:00:00Z')`, project)

	if _, err := taskdir.MintMicroPlanIn(filepath.Join(project, ".swarmery"), taskdir.Card{
		ExternalID: "T-7", Title: "new", Prompt: "p",
	}, time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	writeLegacyCard(t, legacyRoot, "projalpha", "2026-11-02", "old-task", "Old legacy task")

	if _, err := New(db, Config{WorkspaceRoot: legacyRoot}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}

	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE source='workspace' AND external_id='2026-11-02-old-task'`); n != 1 {
		t.Errorf("legacy workspace card rows = %d, want 1 — the old tree must stay visible", n)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE source='workspace' AND external_id='2026-12-17-card-t-7'`); n != 1 {
		t.Errorf("service-tree card rows = %d, want 1", n)
	}
}

// SC-14: a legacy tree marked .migrated has already been moved into the
// project's service tree, so the scanner skips it — the moved card is indexed
// once, from its new home, never a second time from the old copy.
//
// The marker is placed on the namespace dir AND on the task dir: what this
// phase promises is that a dir carrying .migrated is not read, whichever level
// the migration marks.
func TestScan_SC14_SkipsALegacyDirMarkedMigrated(t *testing.T) {
	db := testDB(t)
	project, legacyRoot := serviceRootFixture(t)
	mustExec(t, db, `INSERT INTO projects (id, path, slug, name, first_seen)
		VALUES (7, ?, 'projalpha', 'Proj Alpha', '2026-06-01T00:00:00Z')`, project)

	// The moved copy, in the service tree.
	moved, err := taskdir.MintMicroPlanIn(filepath.Join(project, ".swarmery"), taskdir.Card{
		ExternalID: "T-9", Title: "Moved card", Prompt: "p",
	}, time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	// The old copy it was moved from, marked migrated.
	old := writeLegacyCard(t, legacyRoot, "projalpha-old", "2026-10-05", "card-t-9", "Moved card (old copy)")
	mustWriteFile(t, filepath.Join(legacyRoot, "projalpha-old", ".migrated"), "")
	mustWriteFile(t, filepath.Join(old, ".migrated"), "")

	if _, err := New(db, Config{WorkspaceRoot: legacyRoot}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}

	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE source='workspace' AND external_id='2026-10-05-card-t-9'`); n != 1 {
		t.Fatalf("rows for the moved card = %d, want exactly 1 (the .migrated copy must be skipped)", n)
	}
	var docPath string
	if err := db.QueryRow(`SELECT ep.doc_path FROM epic_phases ep JOIN tasks t ON t.id = ep.workspace_task_id
		 WHERE t.source='workspace' AND t.external_id='2026-10-05-card-t-9'`).Scan(&docPath); err != nil {
		t.Fatalf("the moved card has no phase row from its new home: %v", err)
	}
	if want := taskdir.PhaseDocPath(moved); docPath != want {
		t.Errorf("doc_path = %q, want the service-tree copy %q", docPath, want)
	}
}
