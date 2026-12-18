package wsingest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskdir"
)

// SC-16: once a project's legacy namespace is gone (migrated, then deleted, or
// no longer under the workspace root), its service tree is filed under the
// workspaces row that namespace left — the row its tasks already live on —
// instead of a new one that would index every moved plan a second time.
func TestScan_ServiceTreeReusesTheRowOfItsGoneNamespace(t *testing.T) {
	db := testDB(t)
	project, legacyRoot := serviceRootFixture(t)
	mustExec(t, db, `INSERT INTO projects (id, path, slug, name, first_seen)
		VALUES (7, ?, 'projalpha', 'Proj Alpha', '2026-06-01T00:00:00Z')`, project)
	ns := filepath.Join(legacyRoot, "legacyname")
	if err := os.MkdirAll(filepath.Join(ns, "overlay"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(ns, "overlay", "project.json"), `{"name":"legacyname","codePath":"`+project+`"}`)
	writeLegacyCard(t, legacyRoot, "legacyname", "2026-11-02", "old-task", "Old task")
	if _, err := New(db, Config{WorkspaceRoot: legacyRoot}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	var wsID int64
	if err := db.QueryRow(`SELECT id FROM workspaces WHERE slug = 'legacyname'`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}

	// The namespace is gone; the project's service tree holds a card now.
	if _, err := taskdir.MintMicroPlanIn(filepath.Join(project, ".swarmery"), taskdir.Card{ExternalID: "T-7", Title: "t", Prompt: "p"},
		time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if _, err := New(db, Config{WorkspaceRoot: filepath.Join(t.TempDir(), "gone")}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}

	if n := count(t, db, `SELECT COUNT(*) FROM workspaces WHERE project_id = 7`); n != 1 {
		t.Errorf("project 7 has %d workspaces rows, want the one its namespace left", n)
	}
	var cardWS int64
	if err := db.QueryRow(`SELECT workspace_id FROM tasks WHERE external_id = '2026-12-17-card-t-7'`).Scan(&cardWS); err != nil {
		t.Fatal(err)
	}
	if cardWS != wsID {
		t.Errorf("the service tree's card is on workspace %d, want %d (the namespace's row)", cardWS, wsID)
	}
}
