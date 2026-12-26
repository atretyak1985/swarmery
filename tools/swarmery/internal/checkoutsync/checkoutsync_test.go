package checkoutsync

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// fixture is a bare remote, the operator's clone of it (local — the checkout
// under test) and a second clone (other) that pushes the commits local lags
// behind. Real git, temp directories only.
type fixture struct {
	remote, local, other string
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := worktree.ExecGit{}.Run(dir, args...)
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return strings.TrimSpace(out)
}

func configure(t *testing.T, dir string) {
	t.Helper()
	gitIn(t, dir, "config", "user.email", "test@example.com")
	gitIn(t, dir, "config", "user.name", "Test")
	gitIn(t, dir, "config", "commit.gpgsign", "false")
}

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	if testing.Short() {
		t.Skip("needs a real git binary; skipped in -short")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	base := t.TempDir()
	f := fixture{
		remote: filepath.Join(base, "remote.git"),
		local:  filepath.Join(base, "local"),
		other:  filepath.Join(base, "other"),
	}
	for _, d := range []string{f.remote, f.other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, f.remote, "init", "-q", "--bare", "-b", "main")
	gitIn(t, f.other, "init", "-q", "-b", "main")
	configure(t, f.other)
	writeFile(t, f.other, "base.txt", "base\n")
	gitIn(t, f.other, "add", "base.txt")
	gitIn(t, f.other, "commit", "-q", "-m", "init")
	gitIn(t, f.other, "remote", "add", "origin", f.remote)
	gitIn(t, f.other, "push", "-q", "-u", "origin", "main")
	gitIn(t, base, "clone", "-q", f.remote, f.local)
	configure(t, f.local)
	return f
}

// push adds one commit per name on other — each creating that file — and
// pushes them. It returns the remote's new tip.
func (f fixture) push(t *testing.T, names ...string) string {
	t.Helper()
	for _, n := range names {
		writeFile(t, f.other, n, "upstream "+n+"\n")
		gitIn(t, f.other, "add", n)
		gitIn(t, f.other, "commit", "-q", "-m", "add "+n)
	}
	gitIn(t, f.other, "push", "-q", "origin", "main")
	return gitIn(t, f.remote, "rev-parse", "main")
}

func (f fixture) checkout() Checkout {
	return Checkout{Git: worktree.ExecGit{}, Root: f.local}
}

// snapshot is what a refusal must leave untouched: HEAD and the working tree.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	return gitIn(t, dir, "rev-parse", "HEAD") + "\n" + gitIn(t, dir, "status", "--porcelain", "--untracked-files=all")
}

// SC-7: the status reads the last known remote ref — it never fetches — and
// names the files in the way.
func TestStatus(t *testing.T) {
	t.Run("does not fetch, then counts after a fetch", func(t *testing.T) {
		f := newFixture(t)
		f.push(t, "a.txt", "b.txt", "c.txt")
		st, err := f.checkout().Status()
		if err != nil {
			t.Fatal(err)
		}
		if st.Behind != 0 || st.Reason != ReasonUpToDate || st.CanFastForward {
			t.Fatalf("before a fetch = %+v, want behind 0, up-to-date (no fetch)", st)
		}
		gitIn(t, f.local, "fetch", "-q", "origin")
		st, err = f.checkout().Status()
		if err != nil {
			t.Fatal(err)
		}
		if st.Branch != "main" || st.DefaultBranch != "main" || st.RemoteRef != "origin/main" {
			t.Errorf("branches = %q %q %q, want main main origin/main", st.Branch, st.DefaultBranch, st.RemoteRef)
		}
		if st.Behind != 3 || st.Ahead != 0 || !st.CanFastForward || st.Reason != "" {
			t.Errorf("after a fetch = %+v, want behind 3, ahead 0, can fast-forward", st)
		}
		if st.DirtyFiles == nil || st.BlockingFiles == nil {
			t.Errorf("file lists must be empty arrays, not nil: %+v", st)
		}
	})

	t.Run("names dirty and blocking files", func(t *testing.T) {
		f := newFixture(t)
		f.push(t, "a.txt", "dir/b.txt")
		gitIn(t, f.local, "fetch", "-q", "origin")
		writeFile(t, f.local, "base.txt", "mine\n")
		writeFile(t, f.local, "dir/b.txt", "mine\n")
		writeFile(t, f.local, "notes.txt", "mine\n")
		st, err := f.checkout().Status()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(st.DirtyFiles, ",") != "base.txt" {
			t.Errorf("dirtyFiles = %v, want [base.txt]", st.DirtyFiles)
		}
		if strings.Join(st.BlockingFiles, ",") != "dir/b.txt" {
			t.Errorf("blockingFiles = %v, want [dir/b.txt]", st.BlockingFiles)
		}
		if st.Reason != ReasonDirty || st.CanFastForward {
			t.Errorf("reason = %q, want dirty", st.Reason)
		}
	})

	t.Run("live sessions are counted", func(t *testing.T) {
		f := newFixture(t)
		c := f.checkout()
		var asked string
		c.Sessions = func(root string) (int, error) { asked = root; return 2, nil }
		st, err := c.Status()
		if err != nil {
			t.Fatal(err)
		}
		if st.LiveSessions != 2 || asked != f.local {
			t.Errorf("liveSessions = %d (asked %q), want 2 for %q", st.LiveSessions, asked, f.local)
		}
	})

	t.Run("no remote is no error", func(t *testing.T) {
		f := newFixture(t)
		gitIn(t, f.local, "remote", "remove", "origin")
		st, err := f.checkout().Status()
		if err != nil {
			t.Fatal(err)
		}
		if st.Behind != 0 || st.CanFastForward || st.Reason != ReasonNoRemote {
			t.Errorf("no remote = %+v, want behind 0, reason no-remote", st)
		}
	})

	t.Run("not the repository root", func(t *testing.T) {
		f := newFixture(t)
		sub := filepath.Join(f.local, "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, root := range []string{sub, t.TempDir()} {
			st, err := (Checkout{Git: worktree.ExecGit{}, Root: root}).Status()
			if err != nil {
				t.Fatal(err)
			}
			if st.CanFastForward || st.Reason != ReasonNoRepository {
				t.Errorf("%s = %+v, want reason no-repository", root, st)
			}
		}
	})
}

// SC-7: a clean checkout behind its remote is fast-forwarded on request; in
// every other state nothing changes.
func TestFastForward(t *testing.T) {
	t.Run("clean", func(t *testing.T) {
		f := newFixture(t)
		old := gitIn(t, f.local, "rev-parse", "HEAD")
		tip := f.push(t, "a.txt", "b.txt", "c.txt")
		res, err := f.checkout().FastForward(false)
		if err != nil {
			t.Fatalf("FastForward: %v", err)
		}
		if res.OldCommit != old || res.NewCommit != tip {
			t.Errorf("result = %+v, want %s → %s", res, old, tip)
		}
		if head := gitIn(t, f.local, "rev-parse", "HEAD"); head != tip {
			t.Errorf("HEAD = %s, want the remote's %s", head, tip)
		}
		if merges := gitIn(t, f.local, "rev-list", "--merges", "HEAD"); merges != "" {
			t.Errorf("a merge commit was made: %s", merges)
		}
		if n := gitIn(t, f.local, "rev-list", "--count", "HEAD"); n != "4" {
			t.Errorf("history length = %s, want 4", n)
		}
		if b := gitIn(t, f.local, "symbolic-ref", "--short", "HEAD"); b != "main" {
			t.Errorf("branch = %s, want main", b)
		}
		if res.Status.Behind != 0 || res.Status.Reason != ReasonUpToDate {
			t.Errorf("status after = %+v, want up-to-date", res.Status)
		}
	})

	cases := []struct {
		reason string
		setup  func(t *testing.T, f fixture)
	}{
		{ReasonOtherBranch, func(t *testing.T, f fixture) {
			f.push(t, "a.txt", "b.txt", "c.txt")
			gitIn(t, f.local, "checkout", "-q", "-b", "feature")
		}},
		{ReasonAhead, func(t *testing.T, f fixture) {
			f.push(t, "a.txt", "b.txt", "c.txt")
			writeFile(t, f.local, "local.txt", "mine\n")
			gitIn(t, f.local, "add", "local.txt")
			gitIn(t, f.local, "commit", "-q", "-m", "local work")
		}},
		{ReasonUpToDate, func(t *testing.T, f fixture) {}},
		{ReasonDirty, func(t *testing.T, f fixture) {
			f.push(t, "a.txt", "b.txt", "c.txt")
			writeFile(t, f.local, "base.txt", "mine\n")
		}},
		{ReasonBlockedByUntracked, func(t *testing.T, f fixture) {
			f.push(t, "a.txt", "b.txt", "c.txt")
			writeFile(t, f.local, "b.txt", "mine\n")
		}},
		{ReasonOperationInProgress, func(t *testing.T, f fixture) {
			f.push(t, "a.txt", "b.txt", "c.txt")
			gitIn(t, f.local, "checkout", "-q", "-b", "side")
			writeFile(t, f.local, "side.txt", "side\n")
			gitIn(t, f.local, "add", "side.txt")
			gitIn(t, f.local, "commit", "-q", "-m", "side")
			gitIn(t, f.local, "checkout", "-q", "main")
			// A merge that changes nothing yet leaves MERGE_HEAD: in progress,
			// with a clean working tree.
			gitIn(t, f.local, "merge", "-q", "--no-commit", "--no-ff", "-s", "ours", "side")
		}},
	}
	for _, tc := range cases {
		t.Run("refuses/"+tc.reason, func(t *testing.T) {
			f := newFixture(t)
			tc.setup(t, f)
			before := snapshot(t, f.local)
			_, err := f.checkout().FastForward(true)
			var refused *RefusedError
			if !errors.As(err, &refused) {
				t.Fatalf("err = %v, want a *RefusedError", err)
			}
			if refused.Reason != tc.reason || refused.Status.Reason != tc.reason {
				t.Errorf("reason = %q (status %q), want %q", refused.Reason, refused.Status.Reason, tc.reason)
			}
			if after := snapshot(t, f.local); after != before {
				t.Errorf("the refusal changed the checkout:\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}

	t.Run("refuses/live-sessions", func(t *testing.T) {
		f := newFixture(t)
		tip := f.push(t, "a.txt", "b.txt", "c.txt")
		c := f.checkout()
		c.Sessions = func(string) (int, error) { return 1, nil }
		before := snapshot(t, f.local)
		_, err := c.FastForward(false)
		var refused *RefusedError
		if !errors.As(err, &refused) || refused.Reason != ReasonLiveSessions {
			t.Fatalf("err = %v, want refused live-sessions", err)
		}
		if refused.Status.LiveSessions != 1 {
			t.Errorf("liveSessions = %d, want 1", refused.Status.LiveSessions)
		}
		if after := snapshot(t, f.local); after != before {
			t.Errorf("the refusal changed the checkout:\nbefore:\n%s\nafter:\n%s", before, after)
		}
		res, err := c.FastForward(true)
		if err != nil {
			t.Fatalf("confirmed FastForward: %v", err)
		}
		if res.NewCommit != tip {
			t.Errorf("new = %s, want %s", res.NewCommit, tip)
		}
	})

	t.Run("fetch failure changes nothing", func(t *testing.T) {
		f := newFixture(t)
		f.push(t, "a.txt")
		gitIn(t, f.local, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
		before := snapshot(t, f.local)
		_, err := f.checkout().FastForward(true)
		if !errors.Is(err, ErrFetchFailed) {
			t.Fatalf("err = %v, want ErrFetchFailed", err)
		}
		if after := snapshot(t, f.local); after != before {
			t.Errorf("a failed fetch changed the checkout")
		}
	})
}
