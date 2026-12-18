package api

// Plan migration: a plan moved from the private workspace into its project's
// specs/NNN-slug/ gets a new canonical id, and every link minted before the
// move — /api/tasks/<yyyy-mm-dd-slug>, /p/<slug>/plans/<yyyy-mm-dd-slug> —
// still carries the old one.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planmigrate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

func aliasWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// SC-15: after the migration a request with the plan's old id answers 200
// with the plan's canonical id — the same plan the new id opens.
func TestGetTaskByPreMigrationIDReturnsCanonicalID(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	root := filepath.Join(home, "swarmery-workspace")
	ns := filepath.Join(root, "acme")
	code := filepath.Join(base, "code", "acme")
	t.Setenv("HOME", home)
	t.Setenv("AGENT_WORKSPACE_ROOT", root)
	t.Setenv("SWARMERY_WORKSPACE_ROOT", root)

	// The project's checkout, and its one plan in the old private workspace.
	if err := os.MkdirAll(code, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", code).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	aliasWrite(t, filepath.Join(code, ".claude", "project.json"), `{"name": "acme"}`+"\n")
	aliasWrite(t, filepath.Join(ns, "overlay", "project.json"),
		fmt.Sprintf(`{"name": "acme", "codePath": %q}`+"\n", code))
	task := filepath.Join(ns, "workspace", "working", "2026", "02", "05", "alpha")
	aliasWrite(t, filepath.Join(task, "README.md"), "# Task: Alpha plan\n\n"+
		"- **ID**: 2026-02-05-alpha\n- **Статус**: active\n"+
		"- **Старт**: 2026-02-05 · **Завершено**: —\n- **Ціль**: ship alpha\n")
	aliasWrite(t, filepath.Join(task, "plan", "README.md"), "# Alpha plan\n\n"+
		"## Phase sequencing\n\n| # | Phase | Doc | Depends on |\n|---|---|---|---|\n"+
		"| 1 | Schema | `phase-1-schema.md` | — |\n")
	aliasWrite(t, filepath.Join(task, "plan", "phase-1-schema.md"), "# Phase 1 — Schema\n\n"+
		"**Status:** In progress\n\n## Acceptance criteria\n\n- [x] Table created.\n- [ ] Endpoint added.\n")

	db, err := store.Open(filepath.Join(home, ".swarmery", "swarmery.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO projects (path, slug, name, first_seen)
		VALUES (?, 'acme', 'Acme', '2026-01-01T00:00:00Z')`, code); err != nil {
		t.Fatal(err)
	}
	scan := func() {
		t.Helper()
		if _, err := wsingest.New(db, wsingest.Config{WorkspaceRoot: root}).Scan(); err != nil {
			t.Fatalf("scan: %v", err)
		}
	}
	scan() // the daemon indexed the old workspace

	if _, err := planmigrate.Apply(db, planmigrate.Options{WorkspaceRoot: root}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	scan() // the daemon restarts on the migrated plans

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	var canonical map[string]any
	getJSON(t, srv.URL+"/api/tasks/001-alpha", &canonical)

	resp, err := http.Get(srv.URL + "/api/tasks/2026-02-05-alpha")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/tasks/2026-02-05-alpha (the pre-migration id): status %d, want 200", resp.StatusCode)
	}
	var old map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&old); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if old["externalId"] != "001-alpha" {
		t.Errorf("old id answers externalId %v, want the canonical 001-alpha", old["externalId"])
	}
	if old["id"] != canonical["id"] {
		t.Errorf("old id answers task %v, the canonical id task %v — want the same plan", old["id"], canonical["id"])
	}
}
