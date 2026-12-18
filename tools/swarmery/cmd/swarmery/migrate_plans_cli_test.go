package main

// `swarmery migrate-plans --dry-run|--apply`, driven exactly as the operator
// drives it: the real entry point, in its own process, against a HOME holding
// the default database and the old private workspace.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// mpMainArgsEnv, when set, turns this test binary into the swarmery binary:
// TestMain runs main() with the JSON-encoded args instead of the tests.
const mpMainArgsEnv = "SWARMERY_TEST_MAIN_ARGS"

func TestMain(m *testing.M) {
	if raw, ok := os.LookupEnv(mpMainArgsEnv); ok {
		var args []string
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			fmt.Fprintf(os.Stderr, "bad %s: %v\n", mpMainArgsEnv, err)
			os.Exit(3)
		}
		os.Args = append([]string{"swarmery"}, args...)
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type mpFixture struct {
	home, root, code string
	db               *sql.DB
}

// newMPFixture builds a HOME whose default database (~/.swarmery/swarmery.db)
// has indexed the old workspace (~/swarmery-workspace) with two plans of
// project acme: zulu (archive/, started 2026-01-10) and alpha (working/,
// started 2026-02-05). The project's checkout is a git repo with no specs/.
func newMPFixture(t *testing.T) *mpFixture {
	t.Helper()
	base := t.TempDir()
	f := &mpFixture{home: filepath.Join(base, "home"), code: filepath.Join(base, "code", "acme")}
	f.root = filepath.Join(f.home, "swarmery-workspace")
	ns := filepath.Join(f.root, "acme")
	t.Setenv("HOME", f.home)
	t.Setenv("AGENT_WORKSPACE_ROOT", f.root)
	t.Setenv("SWARMERY_WORKSPACE_ROOT", f.root)

	if err := os.MkdirAll(f.code, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", f.code).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	mpWrite(t, filepath.Join(f.code, ".claude", "project.json"), `{"name": "acme"}`+"\n")
	mpWrite(t, filepath.Join(ns, "overlay", "project.json"),
		fmt.Sprintf(`{"name": "acme", "codePath": %q}`+"\n", f.code))
	for _, p := range []struct{ zone, date, slug string }{
		{"working", "2026-02-05", "alpha"},
		{"archive", "2026-01-10", "zulu"},
	} {
		task := filepath.Join(ns, "workspace", p.zone, p.date[0:4], p.date[5:7], p.date[8:10], p.slug)
		mpWrite(t, filepath.Join(task, "README.md"), fmt.Sprintf("# Task: %[1]s plan\n\n"+
			"- **ID**: %[2]s-%[1]s\n- **Старт**: %[2]s\n- **Ціль**: ship %[1]s\n", p.slug, p.date))
		mpWrite(t, filepath.Join(task, "plan", "README.md"), fmt.Sprintf("# %s plan\n\n"+
			"## Phase sequencing\n\n| # | Phase | Doc | Depends on |\n|---|---|---|---|\n"+
			"| 1 | Schema | `phase-1-schema.md` | — |\n", p.slug))
		mpWrite(t, filepath.Join(task, "plan", "phase-1-schema.md"), "# Phase 1 — Schema\n\n"+
			"**Status:** Done\n\n## Acceptance criteria\n\n- [x] Table created.\n- [ ] Endpoint added.\n")
	}

	db, err := store.Open(filepath.Join(f.home, ".swarmery", "swarmery.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	f.db = db
	if _, err := db.Exec(`INSERT INTO projects (path, slug, name, first_seen)
		VALUES (?, 'acme', 'Acme', '2026-01-01T00:00:00Z')`, f.code); err != nil {
		t.Fatal(err)
	}
	if _, err := wsingest.New(db, wsingest.Config{WorkspaceRoot: f.root}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	return f
}

// runSwarmery runs `swarmery <args…>` in a child process with the fixture's
// HOME and workspace env, a port no daemon listens on, and no stdin.
func runSwarmery(t *testing.T, f *mpFixture, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k == "HOME" || strings.HasPrefix(k, "SWARMERY_") || strings.HasPrefix(k, "AGENT_") ||
			strings.HasPrefix(k, "CLAUDE_") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env,
		mpMainArgsEnv+"="+string(raw),
		"HOME="+f.home,
		"AGENT_WORKSPACE_ROOT="+f.root,
		"SWARMERY_WORKSPACE_ROOT="+f.root,
		"SWARMERY_PORT="+strconv.Itoa(mpFreePort(t)),
	)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("run swarmery %v: %v", args, err)
		}
		code = ee.ExitCode()
	}
	return code, out.String(), errb.String()
}

// mpFreePort is a loopback port nothing listens on, so a running-daemon probe
// in the child finds no daemon.
func mpFreePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func mpWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// mpSnapshot maps every file and dir under the roots to its content ("<dir>"
// for a dir), .git internals left out.
func mpSnapshot(t *testing.T, roots ...string) map[string]string {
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

func mpSnapshotDiff(before, after map[string]string) string {
	var diffs []string
	for p, v := range before {
		if w, ok := after[p]; !ok {
			diffs = append(diffs, "removed "+p)
		} else if w != v {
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

// mpDumpTables renders the rows of the tables a migration could touch (those
// that exist), sorted, so two dumps are equal exactly when the rows are.
func mpDumpTables(t *testing.T, db *sql.DB) string {
	t.Helper()
	var b strings.Builder
	for _, table := range []string{"projects", "workspaces", "tasks", "task_artifacts", "epic_phases",
		"plan_runs", "task_sessions", "task_aliases"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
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
				if bs, ok := v.([]byte); ok {
					v = string(bs)
				}
				cells[i] = fmt.Sprint(v)
			}
			lines = append(lines, strings.Join(cells, " | "))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		sort.Strings(lines)
		fmt.Fprintf(&b, "== %s\n%s\n", table, strings.Join(lines, "\n"))
	}
	return b.String()
}

// SC-15: `swarmery migrate-plans --dry-run` succeeds and touches nothing —
// neither the old workspace, nor the checkout, nor the database.
func TestMigratePlansDryRunChangesNothing(t *testing.T) {
	f := newMPFixture(t)
	filesBefore := mpSnapshot(t, f.root, f.code)
	dbBefore := mpDumpTables(t, f.db)

	code, stdout, stderr := runSwarmery(t, f, "migrate-plans", "--dry-run")

	if code != 0 {
		t.Fatalf("migrate-plans --dry-run exited %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if diff := mpSnapshotDiff(filesBefore, mpSnapshot(t, f.root, f.code)); diff != "" {
		t.Errorf("--dry-run changed files:\n%s", diff)
	}
	if got := mpDumpTables(t, f.db); got != dbBefore {
		t.Errorf("--dry-run changed the database\nbefore:\n%s\nafter:\n%s", dbBefore, got)
	}
}

// SC-15: before anything moves, the dry run shows the whole list of what goes
// where — each plan's old id and the specs/NNN-slug it will get, numbered by
// start date.
func TestMigratePlansDryRunListsEveryPlanAndItsNewPlace(t *testing.T) {
	f := newMPFixture(t)

	code, stdout, stderr := runSwarmery(t, f, "migrate-plans", "--dry-run")

	if code != 0 {
		t.Fatalf("migrate-plans --dry-run exited %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	for _, want := range []string{"2026-01-10-zulu", "001-zulu", "2026-02-05-alpha", "002-alpha"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the dry-run listing does not mention %q:\n%s", want, stdout)
		}
	}
}

// SC-15: `--apply` while another process holds the database's write lock (a
// daemon still running) refuses with exit code 2 and moves nothing; the 2 is
// the busy database's — once the lock is gone, the same command succeeds.
func TestMigratePlansApplyOnBusyDatabaseExitsTwo(t *testing.T) {
	f := newMPFixture(t)
	filesBefore := mpSnapshot(t, f.root, f.code)

	ctx := context.Background()
	conn, err := f.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		t.Fatalf("take the write lock: %v", err)
	}
	code, stdout, stderr := runSwarmery(t, f, "migrate-plans", "--apply")
	if _, err := conn.ExecContext(ctx, `ROLLBACK`); err != nil {
		t.Fatalf("release the write lock: %v", err)
	}
	conn.Close()

	if code != 2 {
		t.Fatalf("migrate-plans --apply on a busy database exited %d, want 2\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if diff := mpSnapshotDiff(filesBefore, mpSnapshot(t, f.root, f.code)); diff != "" {
		t.Errorf("a refused --apply changed files:\n%s", diff)
	}

	code, stdout, stderr = runSwarmery(t, f, "migrate-plans", "--apply")
	if code != 0 {
		t.Fatalf("migrate-plans --apply with the lock released exited %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(f.code, "specs", "001-zulu", "README.md")); err != nil {
		t.Errorf("after a successful --apply specs/001-zulu/README.md is missing: %v", err)
	}
}
