package planstate_test

// The world every planstate test starts from: a code host (a bare "origin"
// repository whose default branch is main), the operator's own checkout of it
// (the project root, where the planning wizard writes its drafts into specs/),
// and a teammate's clone that merges plans and pushes plan branches behind the
// operator's back. The default branch starts with two plans, 001-alpha and
// 002-beta.
//
// Nothing here knows how planstate works: it only builds the "before" with the
// git binary and reads the "after" with it.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

type world struct {
	t      *testing.T
	base   string
	origin string // the bare repository on the "code host"
	code   string // the operator's checkout: the project root
	mate   string // a teammate's clone of origin
	home   planhome.Home
}

func newWorld(t *testing.T) *world {
	t.Helper()
	base := t.TempDir()
	w := &world{
		t:      t,
		base:   base,
		origin: filepath.Join(base, "host", "acme.git"),
		code:   filepath.Join(base, "code", "acme"),
		mate:   filepath.Join(base, "mate", "acme"),
	}

	// Hermetic git and daemon state: no global config, no prompts, a fixed
	// identity, and a $HOME of our own for anything the daemon keeps there.
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv("GIT_AUTHOR_NAME", "Planstate Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "planstate@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "Planstate Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "planstate@example.test")
	t.Setenv("AGENT_WORKSPACE_ROOT", filepath.Join(home, "swarmery-workspace"))
	t.Setenv("SWARMERY_WORKSPACE_ROOT", filepath.Join(home, "swarmery-workspace"))
	// The phase's behaviour sits behind this setting until phase 14.
	t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "1")

	// The default branch as the host holds it.
	seed := filepath.Join(base, "seed")
	runGit(t, base, "init", "-q", "-b", "main", seed)
	writeFile(t, filepath.Join(seed, "README.md"), "# acme\n")
	writeFile(t, filepath.Join(seed, "specs", "constitution.md"), "# Constitution\n")
	writePlan(t, seed, "001-alpha", "Alpha")
	writePlan(t, seed, "002-beta", "Beta")
	runGit(t, seed, "add", "-A")
	runGit(t, seed, "commit", "-q", "-m", "seed")
	if err := os.MkdirAll(filepath.Dir(w.origin), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, base, "init", "-q", "--bare", "-b", "main", w.origin)
	runGit(t, seed, "push", "-q", w.origin, "main")

	for _, dir := range []string{w.code, w.mate} {
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		runGit(t, base, "clone", "-q", w.origin, dir)
	}

	h, err := planhome.Resolve(w.code)
	if err != nil {
		t.Fatalf("planhome.Resolve(%s): %v", w.code, err)
	}
	w.home = h
	return w
}

// writeDraft writes a plan into the operator's checkout the way the planning
// wizard does: untracked files under specs/<id>/.
func (w *world) writeDraft(id, title string) {
	w.t.Helper()
	writePlan(w.t, w.code, id, title)
}

// draftDir is specs/<id>/ in the operator's checkout.
func (w *world) draftDir(id string) string { return filepath.Join(w.code, "specs", id) }

// fetch brings the operator's remote-tracking refs up to date — what the
// daemon's refs look like once it has heard from the host.
func (w *world) fetch() {
	w.t.Helper()
	runGit(w.t, w.code, "fetch", "-q", "--prune", "origin")
}

// mateMerges lands plan id on the default branch from the teammate's clone,
// then the operator fetches (but does not pull: their own main stays behind).
func (w *world) mateMerges(id, title string) {
	w.t.Helper()
	runGit(w.t, w.mate, "checkout", "-q", "main")
	runGit(w.t, w.mate, "pull", "-q", "--ff-only", "origin", "main")
	writePlan(w.t, w.mate, id, title)
	runGit(w.t, w.mate, "add", "-A")
	runGit(w.t, w.mate, "commit", "-q", "-m", "plan "+id)
	runGit(w.t, w.mate, "push", "-q", "origin", "main")
	w.fetch()
}

// matePushesPlanBranch puts plan id on its own branch plan/<id> on the host,
// one commit on top of the default branch, and leaves main alone.
func (w *world) matePushesPlanBranch(id, title string) {
	w.t.Helper()
	runGit(w.t, w.mate, "fetch", "-q", "origin")
	runGit(w.t, w.mate, "checkout", "-q", "-B", "plan/"+id, "origin/main")
	writePlan(w.t, w.mate, id, title)
	runGit(w.t, w.mate, "add", "-A")
	runGit(w.t, w.mate, "commit", "-q", "-m", "plan "+id)
	runGit(w.t, w.mate, "push", "-q", "origin", "plan/"+id)
	runGit(w.t, w.mate, "checkout", "-q", "main")
	w.fetch()
}

// mateMergesPlanBranch merges plan/<id> into the default branch on the host and
// leaves the plan branch where it is (nobody deleted it yet).
func (w *world) mateMergesPlanBranch(id string) {
	w.t.Helper()
	runGit(w.t, w.mate, "checkout", "-q", "main")
	runGit(w.t, w.mate, "pull", "-q", "--ff-only", "origin", "main")
	runGit(w.t, w.mate, "merge", "-q", "--no-ff", "-m", "merge plan "+id, "origin/plan/"+id)
	runGit(w.t, w.mate, "push", "-q", "origin", "main")
	w.fetch()
}

// originHas reports whether the host has ref (e.g. "refs/heads/plan/003-x").
func (w *world) originHas(ref string) bool {
	w.t.Helper()
	return gitOK(w.origin, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
}

// originPlanBranches lists the plan/* branches on the host, sorted.
func (w *world) originPlanBranches() []string {
	w.t.Helper()
	out := runGit(w.t, w.origin, "for-each-ref", "--format=%(refname:short)", "refs/heads/plan/")
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			names = append(names, line)
		}
	}
	sort.Strings(names)
	return names
}

// commitsAhead is how many commits branch has that the host's main lacks.
func (w *world) commitsAhead(branch string) string {
	w.t.Helper()
	return runGit(w.t, w.origin, "rev-list", "--count", "main.."+branch)
}

// filesOfTip lists the paths the tip commit of branch (on the host) changed.
func (w *world) filesOfTip(branch string) []string {
	w.t.Helper()
	out := runGit(w.t, w.origin, "diff-tree", "--no-commit-id", "--name-only", "-r", branch)
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			files = append(files, line)
		}
	}
	sort.Strings(files)
	return files
}

// treeDirs lists the dirs directly under specs/ in rev's tree on the host.
func (w *world) treeDirs(rev string) []string {
	w.t.Helper()
	out := runGit(w.t, w.origin, "ls-tree", "-d", "--name-only", rev, "specs/")
	var dirs []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			dirs = append(dirs, filepath.Base(line))
		}
	}
	sort.Strings(dirs)
	return dirs
}

// showOnOrigin is the content of path at rev on the host.
func (w *world) showOnOrigin(rev, path string) string {
	w.t.Helper()
	return runGitRaw(w.t, w.origin, "show", rev+":"+path)
}

// codeBranch is the branch the operator's checkout has checked out.
func (w *world) codeBranch() string {
	w.t.Helper()
	return runGit(w.t, w.code, "rev-parse", "--abbrev-ref", "HEAD")
}

// codeStatus is `git status --porcelain` of the operator's checkout.
func (w *world) codeStatus() string {
	w.t.Helper()
	return runGit(w.t, w.code, "status", "--porcelain", "--untracked-files=all")
}

// ─── the daemon's index ─────────────────────────────────────────────────────

// indexedDB opens a daemon database, registers the operator's checkout as a
// project and lets the scanner index every plan in its specs/ — the state the
// daemon is in when the wizard's third stage is approved.
func (w *world) indexedDB() *sql.DB {
	w.t.Helper()
	db, err := store.Open(filepath.Join(os.Getenv("HOME"), ".swarmery", "swarmery.db"))
	if err != nil {
		w.t.Fatalf("open store: %v", err)
	}
	w.t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO projects (path, slug, name, first_seen)
		VALUES (?, 'acme', 'Acme', '2026-12-01T00:00:00Z')`, w.code); err != nil {
		w.t.Fatalf("seed project: %v", err)
	}
	root := os.Getenv("SWARMERY_WORKSPACE_ROOT")
	if err := os.MkdirAll(root, 0o755); err != nil {
		w.t.Fatal(err)
	}
	if _, err := wsingest.New(db, wsingest.Config{WorkspaceRoot: root}).Scan(); err != nil {
		w.t.Fatalf("scan: %v", err)
	}
	return db
}

// taskIDOf is the id of the task the index files under externalID (0 = none).
func taskIDOf(t *testing.T, db *sql.DB, externalID string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(`SELECT id FROM tasks WHERE external_id = ? ORDER BY id DESC LIMIT 1`, externalID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0
	}
	if err != nil {
		t.Fatalf("task %s: %v", externalID, err)
	}
	return id
}

// aliasTarget is the external id of the task the alias resolves to through
// task_aliases ("" when no alias row names it).
func aliasTarget(t *testing.T, db *sql.DB, alias string) string {
	t.Helper()
	var ext string
	err := db.QueryRow(`SELECT t.external_id FROM task_aliases a JOIN tasks t ON t.id = a.task_id
		WHERE a.alias = ? ORDER BY a.rowid DESC LIMIT 1`, alias).Scan(&ext)
	if errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatalf("alias %s: %v", alias, err)
	}
	return ext
}

// aliasRows counts the task_aliases rows naming alias.
func aliasRows(t *testing.T, db *sql.DB, alias string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM task_aliases WHERE alias = ?`, alias).Scan(&n); err != nil {
		t.Fatalf("count aliases %s: %v", alias, err)
	}
	return n
}

// ─── a code host that records what it was asked ─────────────────────────────

// fakeHost is a repoprovider.Provider for the test's own bare origin: Push is a
// real `git push` (refused for any repository whose remote is not the test's
// origin, so a test can never push anywhere real), and OpenChangeRequest only
// records the request and answers with a made-up PR.
type fakeHost struct {
	origin string

	mu     sync.Mutex
	pushes []string
	opened []repoprovider.ChangeRequest
}

func newFakeHost(w *world) *fakeHost { return &fakeHost{origin: w.origin} }

func (*fakeHost) Kind() repoprovider.Kind   { return repoprovider.KindGitHub }
func (*fakeHost) Terms() repoprovider.Terms { return repoprovider.TermsFor(repoprovider.KindGitHub) }

func (*fakeHost) AuthStatus(context.Context, string) (repoprovider.AuthStatus, error) {
	return repoprovider.AuthStatus{Status: repoprovider.AuthOK, Login: "operator", Source: repoprovider.SourceStore}, nil
}

func (f *fakeHost) Push(ctx context.Context, t repoprovider.Target, branch string) error {
	if t.RepoDir == "" {
		return errors.New("fake host: push without a repository dir")
	}
	remote := t.RemoteName
	if remote == "" {
		remote = repoprovider.DefaultRemote
	}
	url, err := exec.CommandContext(ctx, "git", "-C", t.RepoDir, "remote", "get-url", remote).Output()
	if err != nil {
		return fmt.Errorf("fake host: remote %q of %s: %w", remote, t.RepoDir, err)
	}
	if !samePath(strings.TrimSpace(string(url)), f.origin) {
		return fmt.Errorf("fake host: refusing to push %s to %s (not the test origin)", t.RepoDir, strings.TrimSpace(string(url)))
	}
	out, err := exec.CommandContext(ctx, "git", "-C", t.RepoDir, "push", "-u", remote, branch).CombinedOutput()
	if err != nil {
		return fmt.Errorf("fake host: push %s: %v\n%s", branch, err, out)
	}
	f.mu.Lock()
	f.pushes = append(f.pushes, branch)
	f.mu.Unlock()
	return nil
}

func (f *fakeHost) OpenChangeRequest(_ context.Context, _ repoprovider.Target, req repoprovider.ChangeRequest) (repoprovider.ChangeRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, req)
	n := 100 + len(f.opened)
	return repoprovider.ChangeRef{
		URL:      fmt.Sprintf("https://code.example.test/acme/pull/%d", n),
		Number:   n,
		Provider: repoprovider.KindGitHub,
	}, nil
}

func (*fakeHost) Status(context.Context, repoprovider.Target, repoprovider.ChangeRef) (repoprovider.ChangeStatus, error) {
	return repoprovider.ChangeStatus{State: repoprovider.StateOpen, CI: repoprovider.CINone, Review: repoprovider.ReviewNone}, nil
}

func (*fakeHost) FindChangeRequest(context.Context, repoprovider.Target, string) (repoprovider.ChangeRef, bool, error) {
	return repoprovider.ChangeRef{}, false, nil
}

// Merge is scripted by mergingHost (mergepr_test.go); here it only satisfies
// the interface.
func (*fakeHost) Merge(context.Context, repoprovider.Target, repoprovider.ChangeRef, repoprovider.MergeRequest) error {
	return errors.New("fakeHost: Merge is not scripted")
}

func (f *fakeHost) requests() []repoprovider.ChangeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]repoprovider.ChangeRequest(nil), f.opened...)
}

// samePath compares two filesystem paths after resolving symlinks (macOS's
// /var → /private/var).
func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// ─── files and git ──────────────────────────────────────────────────────────

// planFiles are the files every test plan carries, relative to specs/<id>/.
var planFiles = []string{"README.md", "phase-1-core.md", "spec.md"}

// writePlan writes a complete plan dir specs/<id>/ under root.
func writePlan(t *testing.T, root, id, title string) {
	t.Helper()
	dir := filepath.Join(root, "specs", id)
	writeFile(t, filepath.Join(dir, "README.md"), planReadme(id, title))
	writeFile(t, filepath.Join(dir, "phase-1-core.md"), fmt.Sprintf(`# Phase 1 — Core of %[1]s

**Covers:** SC-1

## Acceptance criteria

- [ ] The %[1]s core exists.

## Completion Report
`, title))
	writeFile(t, filepath.Join(dir, "spec.md"), fmt.Sprintf(`# Spec — %[1]s

- [ ] **SC-1** — the %[1]s core exists
`, title))
}

// planReadme is the README.md writePlan gives plan id.
func planReadme(id, title string) string {
	return fmt.Sprintf(`# %s

**Started:** 2026-12-18 · **Status:** active

Objective: ship %s (%s).

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Core | `+"`phase-1-core.md`"+` | — |
`, title, title, id)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// runGit runs git in dir and returns its trimmed stdout, failing the test on error.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(runGitRaw(t, dir, args...))
}

// runGitRaw is runGit without the trim.
func runGitRaw(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s (in %s): %v\n%s", strings.Join(args, " "), dir, err, stderr.String())
	}
	return string(out)
}

// gitOK runs git in dir and reports whether it exited 0.
func gitOK(dir string, args ...string) bool {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	return cmd.Run() == nil
}
