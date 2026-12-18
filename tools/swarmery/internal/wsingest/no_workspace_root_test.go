package wsingest

// After the plan migration the private workspace folder is optional: the
// daemon reads plans from each project's own specs/ and must start and scan
// with no workspace root on disk and no AGENT_WORKSPACE_ROOT in its env.

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// noRootSpecsProject registers a project whose git checkout keeps one plan,
// specs/001-alpha/, with one phase doc — and nothing else on disk.
func noRootSpecsProject(t *testing.T, db *sql.DB, base string) {
	t.Helper()
	code := filepath.Join(base, "code", "acme")
	if err := os.MkdirAll(code, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", code).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	plan := filepath.Join(code, "specs", "001-alpha")
	noRootWrite(t, filepath.Join(plan, "README.md"), "# Alpha plan\n\n"+
		"**Started:** 2026-02-05 · **Status:** active\n\n"+
		"## Phase sequencing\n\n"+
		"| # | Phase | Doc | Depends on |\n|---|---|---|---|\n"+
		"| 1 | Schema | `phase-1-schema.md` | — |\n")
	noRootWrite(t, filepath.Join(plan, "phase-1-schema.md"), "# Phase 1 — Schema\n\n"+
		"**Status:** In progress\n\n## Acceptance criteria\n\n- [x] Table created.\n- [ ] Endpoint added.\n")
	mustExec(t, db, `INSERT INTO projects (path, slug, name, first_seen)
		VALUES (?, 'acme', 'Acme', '2026-01-01T00:00:00Z')`, code)
}

func noRootWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// SC-16: a scan whose workspace root does not exist reads the project's
// specs/ plan, phases included, and reports no error.
func TestScanWithoutWorkspaceRootReadsSpecsPlan(t *testing.T) {
	base := t.TempDir()
	db := testDB(t)
	noRootSpecsProject(t, db, base)
	missing := filepath.Join(base, "swarmery-workspace")

	if _, err := New(db, Config{WorkspaceRoot: missing}).Scan(); err != nil {
		t.Fatalf("Scan with no workspace root on disk: %v", err)
	}

	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id = '001-alpha'`); n != 1 {
		t.Fatalf("specs/001-alpha indexed %d times, want once", n)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM epic_phases WHERE workspace_task_id =
		(SELECT id FROM tasks WHERE external_id = '001-alpha')`); n != 1 {
		t.Errorf("specs/001-alpha has %d indexed phases, want 1", n)
	}
}

// SC-16: the daemon's scanner config loads with AGENT_WORKSPACE_ROOT (and
// SWARMERY_WORKSPACE_ROOT) unset and no ~/swarmery-workspace on disk, and its
// pass succeeds and reads the project's specs/ plan.
func TestDefaultConfigScansWithoutWorkspaceRootEnv(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", filepath.Join(base, "home"))
	t.Setenv("AGENT_WORKSPACE_ROOT", "")
	t.Setenv("SWARMERY_WORKSPACE_ROOT", "")
	db := testDB(t)
	noRootSpecsProject(t, db, base)

	if _, err := New(db, Config{}).Scan(); err != nil {
		t.Fatalf("Scan with the default config and no workspace root: %v", err)
	}

	if n := count(t, db, `SELECT COUNT(*) FROM tasks WHERE external_id = '001-alpha'`); n != 1 {
		t.Errorf("specs/001-alpha indexed %d times, want once", n)
	}
}
