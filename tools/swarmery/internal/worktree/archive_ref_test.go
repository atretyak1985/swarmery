package worktree

import (
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

// archiveRepo is a real git repo with one commit on main and a run branch
// swarm/phase-1 one commit ahead of it. It returns the repo and the branch tip.
func archiveRepo(t *testing.T) (repo, tip string) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test needs a real git binary; skipped in -short")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	repo = t.TempDir()
	git := ExecGit{}
	run := func(args ...string) string {
		t.Helper()
		out, err := git.Run(repo, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(out)
	}
	run("init", "-q", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	mustWrite(t, repo+"/README.md", "hello\n")
	run("add", "README.md")
	run("commit", "-q", "-m", "init")
	run("checkout", "-q", "-b", "swarm/phase-1")
	mustWrite(t, repo+"/work.go", "package work\n")
	run("add", "work.go")
	run("commit", "-q", "-m", "work")
	run("checkout", "-q", "main")
	return repo, run("rev-parse", "refs/heads/swarm/phase-1")
}

// ArchiveRef writes the ref at the branch's tip, and the ref outlives the
// branch: that is the whole point of archiving before a relaunch deletes it.
func TestArchiveRefCreatesTheRefAtTheTip(t *testing.T) {
	repo, want := archiveRepo(t)
	m := &Manager{Git: ExecGit{}}

	tip, err := m.ArchiveRef(repo, "swarm/phase-1", "refs/swarmery/attempts/phase-1/1")
	if err != nil {
		t.Fatalf("ArchiveRef: %v", err)
	}
	if tip != want {
		t.Fatalf("ArchiveRef tip = %q, want %q", tip, want)
	}
	if _, err := m.DeleteBranch(repo, "swarm/phase-1"); err != nil {
		t.Fatalf("DeleteBranch: %v", err)
	}
	got, err := ExecGit{}.Run(repo, "rev-parse", "refs/swarmery/attempts/phase-1/1")
	if err != nil {
		t.Fatalf("the archived ref does not resolve after the branch was deleted: %v\n%s", err, got)
	}
	if strings.TrimSpace(got) != want {
		t.Errorf("archived ref = %q, want the deleted branch's tip %q", strings.TrimSpace(got), want)
	}
}

// ArchiveRef is create-only: an existing ref is never moved, so two attempts can
// never end up sharing (or overwriting) one ref.
func TestArchiveRefRefusesToOverwrite(t *testing.T) {
	repo, _ := archiveRepo(t)
	m := &Manager{Git: ExecGit{}}
	main, err := ExecGit{}.Run(repo, "rev-parse", "refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	main = strings.TrimSpace(main)
	if out, err := (ExecGit{}).Run(repo, "update-ref", "refs/swarmery/attempts/phase-1/1", main); err != nil {
		t.Fatalf("seed ref: %v\n%s", err, out)
	}

	if _, err := m.ArchiveRef(repo, "swarm/phase-1", "refs/swarmery/attempts/phase-1/1"); err == nil {
		t.Fatal("ArchiveRef overwrote an existing ref, want an error")
	}
	got, _ := ExecGit{}.Run(repo, "rev-parse", "refs/swarmery/attempts/phase-1/1")
	if strings.TrimSpace(got) != main {
		t.Errorf("the existing ref moved to %q, want it left at %q", strings.TrimSpace(got), main)
	}
}

// A branch that is not there has nothing to archive: ("", nil), and no ref.
func TestArchiveRefMissingBranch(t *testing.T) {
	repo, _ := archiveRepo(t)
	m := &Manager{Git: ExecGit{}}
	tip, err := m.ArchiveRef(repo, "swarm/phase-missing", "refs/swarmery/attempts/phase-9/1")
	if err != nil || tip != "" {
		t.Fatalf("ArchiveRef(missing branch) = %q, %v; want \"\", nil", tip, err)
	}
	refs, err := m.ListRefs(repo, "refs/swarmery/attempts/phase-9/")
	if err != nil || len(refs) != 0 {
		t.Fatalf("refs after a no-op archive = %v, %v; want none", refs, err)
	}
}

// ListRefs lists by prefix, and the prefix is a path: phase-1/ never matches
// phase-12/.
func TestListRefsByPrefix(t *testing.T) {
	repo, _ := archiveRepo(t)
	m := &Manager{Git: ExecGit{}}
	for _, ref := range []string{
		"refs/swarmery/attempts/phase-1/1",
		"refs/swarmery/attempts/phase-1/2",
		"refs/swarmery/attempts/phase-12/1",
	} {
		if _, err := m.ArchiveRef(repo, "swarm/phase-1", ref); err != nil {
			t.Fatalf("ArchiveRef %s: %v", ref, err)
		}
	}
	got, err := m.ListRefs(repo, "refs/swarmery/attempts/phase-1/")
	if err != nil {
		t.Fatalf("ListRefs: %v", err)
	}
	want := []string{"refs/swarmery/attempts/phase-1/1", "refs/swarmery/attempts/phase-1/2"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ListRefs = %v, want %v", got, want)
	}
	none, err := m.ListRefs(repo, "refs/swarmery/attempts/phase-7/")
	if err != nil || len(none) != 0 {
		t.Errorf("ListRefs(no match) = %v, %v; want empty", none, err)
	}
}
