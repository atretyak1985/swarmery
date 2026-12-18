package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// SC-16: the daemon's scanner config loads with no AGENT_WORKSPACE_ROOT or
// SWARMERY_WORKSPACE_ROOT in the environment and no ~/swarmery-workspace on
// disk — `swarmery wscan`, the CLI twin of the serve path's scanner, exits 0
// and indexes the project's specs/ plan.
func TestWscanRunsWithoutAWorkspaceRoot(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	code := filepath.Join(base, "code", "acme")
	if err := os.MkdirAll(code, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", code).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	mpWrite(t, filepath.Join(code, "specs", "001-alpha", "README.md"), "# Alpha plan\n\n"+
		"**Started:** 2026-02-05 · **Status:** active\n\n## Phase sequencing\n\n"+
		"| # | Phase | Doc | Depends on |\n|---|---|---|---|\n| 1 | Schema | `phase-1-schema.md` | — |\n")
	mpWrite(t, filepath.Join(code, "specs", "001-alpha", "phase-1-schema.md"),
		"# Phase 1 — Schema\n\n## Acceptance criteria\n\n- [x] Table created.\n")
	db, err := store.Open(filepath.Join(home, ".swarmery", "swarmery.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO projects (path, slug, name, first_seen)
		VALUES (?, 'acme', 'Acme', '2026-01-01T00:00:00Z')`, code); err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal([]string{"wscan"})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k == "HOME" || strings.HasPrefix(k, "SWARMERY_") || strings.HasPrefix(k, "AGENT_") || strings.HasPrefix(k, "CLAUDE_") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, mpMainArgsEnv+"="+string(raw), "HOME="+home)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("swarmery wscan without a workspace root: %v\n%s", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(home, "swarmery-workspace")); !os.IsNotExist(err) {
		t.Errorf("wscan created the default workspace root (stat err %v)", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE external_id = '001-alpha'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("specs/001-alpha indexed %d times (%v), want once\n%s", n, err, out.String())
	}
}
