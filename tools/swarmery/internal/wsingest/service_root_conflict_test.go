package wsingest

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskdir"
)

// SC-14: the same external id in a project's service tree and in its legacy
// namespace resolves to the service tree, and the conflict is logged once per
// daemon run, not once per pass.
func TestScan_SC14_SameIDInBothRootsResolvesToTheServiceTree(t *testing.T) {
	db := testDB(t)
	project, legacyRoot := serviceRootFixture(t)
	mustExec(t, db, `INSERT INTO projects (id, path, slug, name, first_seen)
		VALUES (7, ?, 'projalpha', 'Proj Alpha', '2026-06-01T00:00:00Z')`, project)

	day := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	svc, err := taskdir.MintMicroPlanIn(filepath.Join(project, ".swarmery"), taskdir.Card{ExternalID: "T-7", Title: "Service copy", Prompt: "p"}, day)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := taskdir.MintMicroPlanIn(filepath.Join(legacyRoot, "projalpha"), taskdir.Card{ExternalID: "T-7", Title: "Legacy copy", Prompt: "p"}, day); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	sc := New(db, Config{WorkspaceRoot: legacyRoot})
	for i := 0; i < 2; i++ {
		if _, err := sc.Scan(); err != nil {
			t.Fatalf("scan #%d: %v", i+1, err)
		}
	}

	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE source='workspace' AND external_id='2026-12-17-card-t-7'`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	var title, docPath string
	if err := db.QueryRow(`SELECT t.title, ep.doc_path FROM tasks t JOIN epic_phases ep ON ep.workspace_task_id = t.id
		 WHERE t.external_id='2026-12-17-card-t-7'`).Scan(&title, &docPath); err != nil {
		t.Fatal(err)
	}
	if title != "Service copy" || docPath != taskdir.PhaseDocPath(svc) {
		t.Errorf("indexed (%q, %q), want the service tree's (%q, %q)", title, docPath, "Service copy", taskdir.PhaseDocPath(svc))
	}
	if n := strings.Count(buf.String(), "exists in both the service tree"); n != 1 {
		t.Errorf("conflict logged %d times over two passes, want 1:\n%s", n, buf.String())
	}
}

// SC-14: a legacy workspace root that does not exist does not stop the
// service trees from being scanned.
func TestScan_SC14_MissingLegacyRootStillScansServiceTrees(t *testing.T) {
	db := testDB(t)
	project, _ := serviceRootFixture(t)
	mustExec(t, db, `INSERT INTO projects (id, path, slug, name, first_seen)
		VALUES (7, ?, 'projalpha', 'Proj Alpha', '2026-06-01T00:00:00Z')`, project)
	if _, err := taskdir.MintMicroPlanIn(filepath.Join(project, ".swarmery"), taskdir.Card{ExternalID: "T-7", Title: "t", Prompt: "p"},
		time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}

	if _, err := New(db, Config{WorkspaceRoot: filepath.Join(t.TempDir(), "gone")}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE source='workspace' AND project_id=7`); n != 1 {
		t.Fatalf("service-tree rows = %d, want 1", n)
	}
}

// SC-14: a service tree whose project slug already names ANOTHER project's
// legacy namespace gets its own workspaces row instead of hijacking that one.
func TestScan_SC14_ServiceTreeDoesNotTakeOverAnotherProjectsNamespaceSlug(t *testing.T) {
	db := testDB(t)
	project, legacyRoot := serviceRootFixture(t)
	other := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO projects (id, path, slug, name, first_seen) VALUES
		(7, ?, 'shared', 'Proj Alpha', '2026-06-01T00:00:00Z'),
		(8, ?, 'other', 'Other', '2026-06-01T00:00:00Z')`, project, other)
	// Legacy namespace "shared" pinned to project 8 by its overlay.
	ns := filepath.Join(legacyRoot, "shared")
	if err := os.MkdirAll(filepath.Join(ns, "overlay"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(ns, "overlay", "project.json"), `{"name":"shared","codePath":"`+other+`"}`)
	writeLegacyCard(t, legacyRoot, "shared", "2026-11-02", "old-task", "Other's task")
	if _, err := taskdir.MintMicroPlanIn(filepath.Join(project, ".swarmery"), taskdir.Card{ExternalID: "T-7", Title: "t", Prompt: "p"},
		time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}

	if _, err := New(db, Config{WorkspaceRoot: legacyRoot}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	var slug string
	if err := db.QueryRow(`SELECT w.slug FROM tasks t JOIN workspaces w ON w.id = t.workspace_id
		 WHERE t.external_id='2026-12-17-card-t-7'`).Scan(&slug); err != nil {
		t.Fatal(err)
	}
	if slug != "shared-7" {
		t.Errorf("service tree's workspace slug = %q, want shared-7", slug)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id='2026-11-02-old-task' AND project_id=8`); n != 1 {
		t.Errorf("the legacy namespace's card moved off its project (rows on project 8 = %d)", n)
	}
}
