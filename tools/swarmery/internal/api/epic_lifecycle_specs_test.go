package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

const specsLifecycleReadme = "# Demo plan\n\n" +
	"**Started:** 2026-07-20\n" +
	"**Status:** active\n\n" +
	"Some prose the archive must not touch.\n\n" +
	"| # | Phase | Doc | Depends on |\n|---|---|---|---|\n" +
	"| 1 | Demo | `phase-1-demo.md` | — |\n"

const specsLifecyclePhase = "# Phase 1 — Demo\n\n## Acceptance criteria\n- [x] a\n- [ ] b\n\n## Completion Report\n"

// specsLifecycleFixture builds a server over a REAL scanned layout: a workspace
// namespace "demo" whose overlay maps it to a git project carrying
// specs/001-demo/{README.md,phase-1-demo.md}. Returns the server, db, the
// 001-demo task id and the plan dir.
func specsLifecycleFixture(t *testing.T) (*httptest.Server, *sql.DB, int64, string) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "lifecycle-specs.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	base := t.TempDir()
	wsRoot := filepath.Join(base, "ws")
	projRoot := filepath.Join(base, "proj")
	planDir := filepath.Join(projRoot, "specs", "001-demo")
	for _, d := range []string{
		filepath.Join(wsRoot, "demo", "workspace", "working"),
		filepath.Join(wsRoot, "demo", "overlay"),
		filepath.Join(projRoot, ".git"),
		planDir,
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	overlay, err := json.Marshal(map[string]string{"name": "demo", "codePath": projRoot})
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(wsRoot, "demo", "overlay", "project.json"), string(overlay))
	write(filepath.Join(projRoot, "specs", "constitution.md"), "# Constitution\n")
	write(filepath.Join(planDir, "README.md"), specsLifecycleReadme)
	write(filepath.Join(planDir, "phase-1-demo.md"), specsLifecyclePhase)
	if _, err := wsingest.New(db, wsingest.Config{WorkspaceRoot: wsRoot}).Scan(); err != nil {
		t.Fatalf("workspace scan: %v", err)
	}
	var taskID int64
	if err := db.QueryRow(`SELECT id FROM tasks WHERE external_id='001-demo'`).Scan(&taskID); err != nil {
		t.Fatalf("001-demo task row (specs/ plan not indexed): %v", err)
	}

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, db, taskID, planDir
}

// SC-11: a specs/ plan shows up in GET /api/epics (the Plans page) with id
// 001-demo and the active status its **Status:** line declares.
func TestEpicListShowsSpecsPlan_SC11(t *testing.T) {
	srv, _, taskID, _ := specsLifecycleFixture(t)

	var epics []epicDTO
	getJSON(t, srv.URL+"/api/epics", &epics)
	for _, e := range epics {
		if e.TaskID != taskID {
			continue
		}
		if e.ExternalID != "001-demo" {
			t.Errorf("epic externalId = %q, want 001-demo", e.ExternalID)
		}
		if e.Status != "active" {
			t.Errorf("epic status = %q, want active", e.Status)
		}
		return
	}
	t.Fatalf("specs plan 001-demo (task %d) not in GET /api/epics", taskID)
}

// SC-11: archiving a specs/ plan rewrites ONLY the **Status:** line of its
// README.md; the plan folder stays where it is and nothing else changes.
func TestEpicLifecycleArchiveSpecsPlanKeepsFolder_SC11(t *testing.T) {
	srv, db, taskID, planDir := specsLifecycleFixture(t)

	code, derived := postLifecycle(t, srv.URL, taskID, "archive")
	if code != http.StatusOK || derived != "archived" {
		t.Fatalf("archive = %d %q, want 200 archived", code, derived)
	}

	// The folder is still in place, with the same files.
	if fi, err := os.Stat(planDir); err != nil || !fi.IsDir() {
		t.Fatalf("specs/001-demo moved or vanished after archive: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(planDir), "archive")); !os.IsNotExist(err) {
		t.Errorf("archive created a specs/archive dir (err=%v); the plan must not move", err)
	}
	phase, err := os.ReadFile(filepath.Join(planDir, "phase-1-demo.md"))
	if err != nil {
		t.Fatalf("phase doc gone after archive: %v", err)
	}
	if string(phase) != specsLifecyclePhase {
		t.Errorf("phase doc changed by archive:\n%s", phase)
	}

	// README: same lines, except the **Status:** line, which now says archived.
	raw, err := os.ReadFile(filepath.Join(planDir, "README.md"))
	if err != nil {
		t.Fatalf("README gone after archive: %v", err)
	}
	before := strings.Split(specsLifecycleReadme, "\n")
	after := strings.Split(string(raw), "\n")
	if len(after) != len(before) {
		t.Fatalf("archive changed the README line count %d → %d:\n%s", len(before), len(after), raw)
	}
	statusChanged := false
	for i := range before {
		if before[i] == after[i] {
			continue
		}
		if strings.HasPrefix(before[i], "**Status:**") && strings.HasPrefix(after[i], "**Status:**") {
			if !strings.Contains(strings.ToLower(after[i]), "archived") {
				t.Errorf("Status line after archive = %q, want it to say archived", after[i])
			}
			statusChanged = true
			continue
		}
		t.Errorf("archive changed README line %d: %q → %q (only **Status:** may change)", i+1, before[i], after[i])
	}
	if !statusChanged {
		t.Errorf("archive did not rewrite the **Status:** line:\n%s", raw)
	}

	// The DB row and the Plans page agree it is archived.
	var archivedAt sql.NullString
	if err := db.QueryRow(`SELECT archived_at FROM tasks WHERE id = ?`, taskID).Scan(&archivedAt); err != nil {
		t.Fatal(err)
	}
	if !archivedAt.Valid {
		t.Errorf("tasks.archived_at is NULL after archive")
	}
	if got := epicStatus(t, srv.URL, taskID); got != "archived" {
		t.Errorf("GET /api/epics after archive = %q, want archived", got)
	}
}

// SC-11: a rescan after the archive converges on the README line — the plan
// stays archived, keeps its id and is not duplicated.
func TestEpicLifecycleSpecsArchiveSurvivesRescan_SC11(t *testing.T) {
	srv, db, taskID, planDir := specsLifecycleFixture(t)

	if code, _ := postLifecycle(t, srv.URL, taskID, "archive"); code != http.StatusOK {
		t.Fatalf("archive = %d, want 200", code)
	}
	wsRoot := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(planDir))), "ws")
	if _, err := wsingest.New(db, wsingest.Config{WorkspaceRoot: wsRoot}).Scan(); err != nil {
		t.Fatalf("rescan: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE external_id='001-demo'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("001-demo rows after archive + rescan = %d, want 1", n)
	}
	if got := epicStatus(t, srv.URL, taskID); got != "archived" {
		t.Errorf("GET /api/epics after archive + rescan = %q, want archived", got)
	}
}
