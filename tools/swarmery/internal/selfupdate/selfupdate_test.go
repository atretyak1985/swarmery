package selfupdate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(childEnv(os.Environ()), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, repo, path, body, subject string) string {
	t.Helper()
	p := filepath.Join(repo, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", subject)
	return git(t, repo, "rev-parse", "HEAD")
}

// upstream is a stand-in for the GitHub repository whose `make install` runs
// recipe; it returns the repo and its first commit.
func upstream(t *testing.T, recipe string) (string, string) {
	t.Helper()
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	return repo, commit(t, repo, "tools/swarmery/Makefile", "install:\n\t"+recipe+"\n", "first")
}

func service(t *testing.T, repo, build string) *Service {
	t.Helper()
	s := New(t.TempDir(), build)
	s.Repo = repo
	s.restartGrace = 0
	return s
}

func build(sha string) string { return "0.2.3-4-g" + sha[:8] }

func waitDone(t *testing.T, s *Service) Status {
	t.Helper()
	for range 400 {
		if st := s.Status(); !st.Running {
			return st
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("the update never finished")
	return Status{}
}

func TestCheckCountsOnlyCommitsThatChangeTheDaemon(t *testing.T) {
	repo, first := upstream(t, "true")
	s := service(t, repo, build(first))
	if st := s.Check(context.Background()); st.State != StateUpToDate || st.CheckedAt.IsZero() || st.CheckFailed {
		t.Fatalf("at main's tip: %+v", st)
	}
	commit(t, repo, "site/index.html", "x", "site only")
	commit(t, repo, "docs/video/a.mp4", "x", "video only")
	if st := s.Check(context.Background()); st.State != StateUpToDate {
		t.Fatalf("after commits outside the daemon: %+v", st)
	}
	commit(t, repo, "tools/swarmery/a.go", "x", "daemon change")
	commit(t, repo, "docs/USAGE.md", "x", "docs change")
	st := s.Check(context.Background())
	if st.State != StateAvailable || st.Commits != 2 || !slices.Equal(st.Subjects, []string{"docs change", "daemon change"}) {
		t.Fatalf("after two daemon commits: %+v", st)
	}
}

func TestCheckLeavesOwnCodeAlone(t *testing.T) {
	repo, first := upstream(t, "true")
	commit(t, repo, "tools/swarmery/a.go", "x", "newer")
	for name, b := range map[string]string{
		"a commit main does not have": "0.2.3-4-gdeadbeef",
		"uncommitted changes":         build(first) + "-dirty",
		"no commit at all":            "dev",
	} {
		t.Run(name, func(t *testing.T) {
			s := service(t, repo, b)
			if st := s.Check(context.Background()); st.State != StateOwnCode {
				t.Fatalf("state = %q, want own_code", st.State)
			}
			if err := s.Start(); err != ErrNothing {
				t.Fatalf("Start = %v, want ErrNothing", err)
			}
		})
	}
}

func TestReleaseBuildIsNeverChecked(t *testing.T) {
	s := service(t, "/nowhere", "0.2.3")
	if st := s.Check(context.Background()); st.State != StateRelease || st.CheckFailed {
		t.Fatalf("%+v", st)
	}
	if err := s.Start(); err != ErrNothing {
		t.Fatalf("Start = %v", err)
	}
}

func TestFailedCheckKeepsTheLastAnswer(t *testing.T) {
	repo, first := upstream(t, "true")
	commit(t, repo, "tools/swarmery/a.go", "x", "newer")
	s := service(t, repo, build(first))
	s.Check(context.Background())
	if err := os.Rename(repo, repo+".gone"); err != nil {
		t.Fatal(err)
	}
	if st := s.Check(context.Background()); !st.CheckFailed || st.State != StateAvailable || st.Commits != 1 {
		t.Fatalf("%+v", st)
	}

	never := service(t, repo, build(first))
	if st := never.Check(context.Background()); !st.CheckFailed || st.State != StateUnknown {
		t.Fatalf("first check failed: %+v", st)
	}
}

func TestStartInstallsMainWithACleanEnvironment(t *testing.T) {
	t.Setenv("SWARMERY_ROUTE_PHASERUN", "active")
	t.Setenv("NODE_ENV", "production")
	repo, first := upstream(t, `echo "route=$$SWARMERY_ROUTE_PHASERUN node=$$NODE_ENV" > installed; cat a.go >> installed`)
	commit(t, repo, "tools/swarmery/a.go", "new code\n", "newer")
	s := service(t, repo, build(first))
	s.Check(context.Background())
	// Main moves on between the check and the click: the click takes the newest.
	commit(t, repo, "tools/swarmery/a.go", "newest code\n", "newest")
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	// This process outlived a successful install, so the restart did not come.
	if st := waitDone(t, s); st.Cause != CauseRestart {
		t.Fatalf("cause = %q", st.Cause)
	}
	got, err := os.ReadFile(filepath.Join(s.Dir, "tools", "swarmery", "installed"))
	if err != nil || string(got) != "route= node=\nnewest code\n" {
		t.Fatalf("installed = %q, %v", got, err)
	}
}

func TestFailedBuildIsReportedWithItsLog(t *testing.T) {
	repo, first := upstream(t, "echo boom >&2; exit 3")
	commit(t, repo, "tools/swarmery/a.go", "x", "newer")
	s := service(t, repo, build(first))
	s.Check(context.Background())
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	st := waitDone(t, s)
	if st.Cause != CauseBuild {
		t.Fatalf("cause = %q", st.Cause)
	}
	if out, _ := os.ReadFile(st.LogPath); !strings.Contains(string(out), "boom") {
		t.Fatalf("log = %q", out)
	}
	if err := s.Start(); err != nil {
		t.Fatalf("a second try after a failure: %v", err)
	}
	waitDone(t, s)
}

func TestOneUpdateAtATime(t *testing.T) {
	repo, first := upstream(t, "sleep 1")
	commit(t, repo, "tools/swarmery/a.go", "x", "newer")
	s := service(t, repo, build(first))
	s.Check(context.Background())
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != ErrBusy {
		t.Fatalf("second Start = %v, want ErrBusy", err)
	}
	waitDone(t, s)
}

func TestInterruptedCloneIsReplaced(t *testing.T) {
	repo, first := upstream(t, "true")
	s := service(t, repo, build(first))
	if err := os.MkdirAll(filepath.Join(s.Dir+".partial", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if st := s.Check(context.Background()); st.State != StateUpToDate {
		t.Fatalf("%+v", st)
	}
}
