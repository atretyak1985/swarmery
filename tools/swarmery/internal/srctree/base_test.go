package srctree

import (
	"path/filepath"
	"testing"
)

// remoteFixture is a bare "origin" with main, a clone of it (repo) whose
// origin/HEAD points at origin/main, a worktree of the clone on swarm/r, and
// a second commit pushed to origin AFTER the clone — so the clone's
// origin/main is one commit behind until something fetches.
type remoteFixture struct {
	origin, repo, wt string
	root             Root
	seenMain         string // origin/main in the clone right after cloning
	remoteMain       string // main on the bare origin (one ahead)
}

func newRemoteFixture(t *testing.T) *remoteFixture {
	t.Helper()
	base := realDir(t)
	origin := filepath.Join(base, "origin.git")
	gitRun(t, base, "init", "-q", "--bare", "-b", "main", origin)

	seed := filepath.Join(base, "seed")
	mkdir(t, seed)
	gitRun(t, seed, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(seed, "README.md"), "# r\n")
	gitCommitAll(t, seed, "init")
	gitRun(t, seed, "remote", "add", "origin", origin)
	gitRun(t, seed, "push", "-q", "origin", "main")

	repo := filepath.Join(base, "repo")
	gitRun(t, base, "clone", "-q", origin, repo)
	wt := filepath.Join(base, "wt")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "swarm/r", wt)
	writeFile(t, filepath.Join(wt, "w.go"), "package w\n")
	gitCommitAll(t, wt, "add w.go")

	writeFile(t, filepath.Join(seed, "later.txt"), "later\n")
	gitCommitAll(t, seed, "later")
	gitRun(t, seed, "push", "-q", "origin", "main")

	r := &remoteFixture{origin: origin, repo: repo, wt: wt,
		root: newRoot(wt, repo, "swarm/r", KindWorktree, false)}
	r.seenMain = r.originMain(t)
	r.remoteMain = gitOut(t, seed, "rev-parse", "HEAD")
	if r.seenMain == r.remoteMain {
		t.Fatal("fixture: the clone's origin/main must lag the remote")
	}
	return r
}

func (r *remoteFixture) originMain(t *testing.T) string {
	t.Helper()
	return gitOut(t, r.repo, "rev-parse", "origin/main")
}

func TestLocalBase_PrefersOriginHEAD(t *testing.T) {
	r := newRemoteFixture(t)
	if got := LocalBase(r.repo); got != "origin/HEAD" {
		t.Errorf("LocalBase(clone) = %q, want origin/HEAD", got)
	}
	// The worktree shares the clone's refs.
	if got := LocalBase(r.wt); got != "origin/HEAD" {
		t.Errorf("LocalBase(worktree) = %q, want origin/HEAD", got)
	}
}

func TestLocalBase_FallsBackToLocalBranches(t *testing.T) {
	main := filepath.Join(realDir(t), "m")
	gitInit(t, main) // branch main, no remote
	if got := LocalBase(main); got != "main" {
		t.Errorf("LocalBase(main-only) = %q, want main", got)
	}

	master := filepath.Join(realDir(t), "ms")
	mkdir(t, master)
	gitRun(t, master, "init", "-q", "-b", "master")
	writeFile(t, filepath.Join(master, "x"), "x")
	gitCommitAll(t, master, "init")
	if got := LocalBase(master); got != "master" {
		t.Errorf("LocalBase(master-only) = %q, want master", got)
	}

	none := filepath.Join(realDir(t), "n")
	mkdir(t, none)
	gitRun(t, none, "init", "-q", "-b", "trunk")
	writeFile(t, filepath.Join(none, "x"), "x")
	gitCommitAll(t, none, "init")
	if got := LocalBase(none); got != "" {
		t.Errorf("LocalBase(trunk-only) = %q, want empty", got)
	}
}

func TestLocalBase_NeverFetches(t *testing.T) {
	r := newRemoteFixture(t)
	rec := recordGit(t)
	LocalBase(r.wt)
	if rec.ran("fetch") {
		t.Errorf("LocalBase ran git fetch: %v", rec.calls)
	}
}

// RefreshBase is the one call allowed to reach the network: it fetches the
// default branch, which moves the remote-tracking ref.
func TestRefreshBase_Fetches(t *testing.T) {
	r := newRemoteFixture(t)
	rec := recordGit(t)
	if err := RefreshBase(r.wt); err != nil {
		t.Fatalf("RefreshBase: %v", err)
	}
	if !rec.ran("fetch") {
		t.Errorf("RefreshBase did not run git fetch: %v", rec.calls)
	}
	if got := r.originMain(t); got != r.remoteMain {
		t.Errorf("origin/main after RefreshBase = %s, want the remote's %s", got, r.remoteMain)
	}
}

func TestRefreshBase_NoRemoteIsAnError(t *testing.T) {
	repo := filepath.Join(realDir(t), "r")
	gitInit(t, repo)
	if err := RefreshBase(repo); err == nil {
		t.Error("RefreshBase without an origin must fail")
	}
}
