package srctree

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// gitCommitAll stages everything in dir and commits it.
func gitCommitAll(t *testing.T, dir, msg string) {
	t.Helper()
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", msg)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// gitCalls records the argument lists of every git the package runs while the
// test is alive; the real git still runs.
type gitCalls struct {
	mu    sync.Mutex
	calls [][]string
}

func recordGit(t *testing.T) *gitCalls {
	t.Helper()
	rec := &gitCalls{}
	orig := runGit
	runGit = func(ctx context.Context, dir string, w io.Writer, args ...string) error {
		rec.mu.Lock()
		rec.calls = append(rec.calls, append([]string(nil), args...))
		rec.mu.Unlock()
		return orig(ctx, dir, w, args...)
	}
	t.Cleanup(func() { runGit = orig })
	return rec
}

// ran reports whether any recorded git call carried sub as an argument.
func (r *gitCalls) ran(sub string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.calls {
		for _, a := range c {
			if a == sub {
				return true
			}
		}
	}
	return false
}

func (r *gitCalls) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

// wtFixture is a repo on main with one commit (README.md, b.go, dir/c.go,
// gone.txt) and a linked worktree on swarm/x that has COMMITTED a new a.go,
// and left b.go edited but uncommitted.
type wtFixture struct {
	repo, wt string
	root     Root
}

func newWorktreeFixture(t *testing.T) *wtFixture {
	t.Helper()
	base := realDir(t)
	repo := filepath.Join(base, "repo")
	mkdir(t, repo)
	gitRun(t, repo, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(repo, "README.md"), "# repo\n")
	writeFile(t, filepath.Join(repo, "b.go"), "package b\n")
	writeFile(t, filepath.Join(repo, "dir", "c.go"), "package dir\n")
	writeFile(t, filepath.Join(repo, "gone.txt"), "bye\n")
	gitCommitAll(t, repo, "init")

	wt := filepath.Join(base, "wt")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "swarm/x", wt)
	writeFile(t, filepath.Join(wt, "a.go"), "package a\n\nfunc A() {}\n")
	gitCommitAll(t, wt, "add a.go")
	writeFile(t, filepath.Join(wt, "b.go"), "package b\n\nvar B = 1\n")
	return &wtFixture{repo: repo, wt: wt, root: newRoot(wt, repo, "swarm/x", KindWorktree, false)}
}

// SC-4: a file the agent committed on its branch is "added", its uncommitted
// edit to a tracked file is "modified" — relative to the main branch.
func TestComputeStatus_WorktreeCommittedAndUncommitted_SC4(t *testing.T) {
	f := newWorktreeFixture(t)
	st, err := ComputeStatus(f.root, nil)
	if err != nil {
		t.Fatalf("ComputeStatus: %v", err)
	}
	for path, want := range map[string]string{"a.go": "added", "b.go": "modified"} {
		got := st.Of(path)
		if got == nil || *got != want {
			t.Errorf("Of(%q) = %v, want %q", path, deref(got), want)
		}
	}
	for _, clean := range []string{"README.md", "dir/c.go", "gone.txt"} {
		if got := st.Of(clean); got != nil {
			t.Errorf("Of(%q) = %q, want nil (unchanged)", clean, *got)
		}
	}
}

func TestComputeStatus_CheckoutUntrackedModifiedDeleted(t *testing.T) {
	f := newWorktreeFixture(t)
	writeFile(t, filepath.Join(f.repo, "new", "deep", "u.txt"), "u\n")
	writeFile(t, filepath.Join(f.repo, "dir", "c.go"), "package dir\n\nvar C = 1\n")
	if err := os.Remove(filepath.Join(f.repo, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	root := newRoot(f.repo, f.repo, "main", KindCheckout, true)
	st, err := ComputeStatus(root, nil)
	if err != nil {
		t.Fatalf("ComputeStatus: %v", err)
	}
	for path, want := range map[string]string{
		"new/deep/u.txt": "untracked",
		"dir/c.go":       "modified",
		"gone.txt":       "deleted",
	} {
		if got := st.Of(path); got == nil || *got != want {
			t.Errorf("Of(%q) = %v, want %q", path, deref(got), want)
		}
	}
	// The checkout sees its own uncommitted state only — not the worktree's branch.
	if got := st.Of("a.go"); got != nil {
		t.Errorf("checkout Of(a.go) = %q, want nil", *got)
	}

	if !st.HasChangesUnder("dir") || !st.HasChangesUnder("new") || !st.HasChangesUnder("new/deep") || !st.HasChangesUnder("") {
		t.Error("HasChangesUnder must be true for a directory with a changed descendant")
	}
	if st.HasChangesUnder("di") || st.HasChangesUnder("README.md") {
		t.Error("HasChangesUnder must match whole path segments only")
	}
	if got := st.Deleted(""); len(got) != 1 || got[0] != "gone.txt" {
		t.Errorf(`Deleted("") = %v, want [gone.txt]`, got)
	}
	if got := st.Deleted("dir"); len(got) != 0 {
		t.Errorf(`Deleted("dir") = %v, want none`, got)
	}
}

func TestComputeStatus_RenameTakesNewPath(t *testing.T) {
	f := newWorktreeFixture(t)
	gitRun(t, f.repo, "mv", "gone.txt", "kept.txt")
	st, err := ComputeStatus(newRoot(f.repo, f.repo, "main", KindCheckout, true), nil)
	if err != nil {
		t.Fatalf("ComputeStatus: %v", err)
	}
	if got := st.Of("kept.txt"); got == nil || *got != "renamed" {
		t.Errorf("Of(kept.txt) = %v, want renamed", deref(got))
	}
}

// A worktree whose repository has no main/master/origin base is read like a
// checkout: its own uncommitted state against HEAD.
func TestComputeStatus_WorktreeWithoutBase(t *testing.T) {
	base := realDir(t)
	repo := filepath.Join(base, "repo")
	mkdir(t, repo)
	gitRun(t, repo, "init", "-q", "-b", "trunk")
	writeFile(t, filepath.Join(repo, "x.txt"), "x\n")
	gitCommitAll(t, repo, "init")
	wt := filepath.Join(base, "wt")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "swarm/y", wt)
	writeFile(t, filepath.Join(wt, "x.txt"), "y\n")

	st, err := ComputeStatus(newRoot(wt, repo, "swarm/y", KindWorktree, false), nil)
	if err != nil {
		t.Fatalf("ComputeStatus: %v", err)
	}
	if got := st.Of("x.txt"); got == nil || *got != "modified" {
		t.Errorf("Of(x.txt) = %v, want modified", deref(got))
	}
}

// Kind=project merges each repository's status under the repo's path
// relative to the project.
func TestComputeStatus_ProjectMergesRepos(t *testing.T) {
	proj := realDir(t)
	a := filepath.Join(proj, "repoA")
	b := filepath.Join(proj, "group", "repoB")
	gitInit(t, a)
	gitInit(t, b)
	writeFile(t, filepath.Join(a, "README.md"), "# changed\n")
	writeFile(t, filepath.Join(b, "src", "n.go"), "package n\n")

	st, err := ComputeStatus(newRoot(proj, "", "", KindProject, false), []string{a, b})
	if err != nil {
		t.Fatalf("ComputeStatus: %v", err)
	}
	if got := st.Of("repoA/README.md"); got == nil || *got != "modified" {
		t.Errorf("Of(repoA/README.md) = %v, want modified", deref(got))
	}
	if got := st.Of("group/repoB/src/n.go"); got == nil || *got != "untracked" {
		t.Errorf("Of(group/repoB/src/n.go) = %v, want untracked", deref(got))
	}
	if !st.HasChangesUnder("group") {
		t.Error("HasChangesUnder(group) = false, want true")
	}
}

// A nil *Status (no repository, or status not computed) answers "no change".
func TestStatus_NilIsEmpty(t *testing.T) {
	var st *Status
	if st.Of("x") != nil || st.HasChangesUnder("") || len(st.Deleted("")) != 0 {
		t.Error("nil *Status must report no changes")
	}
}

func TestStatusCache_TTLAndNewCommit(t *testing.T) {
	f := newWorktreeFixture(t)
	c := NewStatusCache(time.Hour)

	first, err := c.Get(f.root, nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	again, err := c.Get(f.root, nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if again != first {
		t.Error("within ttl and with nothing committed, Get must return the cached *Status")
	}

	writeFile(t, filepath.Join(f.wt, "d.go"), "package d\n")
	gitCommitAll(t, f.wt, "add d.go")
	after, err := c.Get(f.root, nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if after == first {
		t.Fatal("after a new commit Get must recompute, not return the cached *Status")
	}
	if got := after.Of("d.go"); got == nil || *got != "added" {
		t.Errorf("Of(d.go) = %v, want added", deref(got))
	}

	c.Invalidate(f.root.ID)
	if fresh, _ := c.Get(f.root, nil); fresh == after {
		t.Error("Invalidate must drop the cached *Status")
	}
}

func TestStatusCache_ExpiresAfterTTL(t *testing.T) {
	f := newWorktreeFixture(t)
	c := NewStatusCache(time.Nanosecond)
	first, err := c.Get(f.root, nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	time.Sleep(time.Millisecond)
	second, err := c.Get(f.root, nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if second == first {
		t.Error("past the ttl Get must recompute")
	}
}

// Polling never touches the network: neither ComputeStatus nor the cache runs
// git fetch, for a worktree whose base is a remote-tracking ref.
func TestComputeStatus_NeverFetches(t *testing.T) {
	r := newRemoteFixture(t)
	rec := recordGit(t)
	if _, err := ComputeStatus(r.root, nil); err != nil {
		t.Fatalf("ComputeStatus: %v", err)
	}
	if _, err := NewStatusCache(time.Second).Get(r.root, nil); err != nil {
		t.Fatalf("cache Get: %v", err)
	}
	if rec.count() == 0 {
		t.Fatal("git runner was not used — the recorder proves nothing")
	}
	if rec.ran("fetch") {
		t.Errorf("ComputeStatus ran git fetch: %v", rec.calls)
	}
	if got := r.originMain(t); got != r.seenMain {
		t.Errorf("origin/main moved to %s without a refresh", got)
	}
}

func deref(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

