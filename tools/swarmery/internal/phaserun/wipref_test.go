package phaserun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// wipFixture is a phase's run checkout acquired by the real worktree manager
// on a real repository, with the service's Git seam wired to real git.
func wipFixture(t *testing.T) (*Service, *tempRepo, int64, worktree.Acquired) {
	t.Helper()
	repo := newTempRepo(t)
	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE projects SET path=? WHERE id=1`, repo.dir)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	mgr := &worktree.Manager{Git: repo.git, Root: filepath.Join(t.TempDir(), "wts")}
	s.Wt, s.Git = mgr, repo.git
	acq, err := mgr.Acquire(repo.dir, "proj", runcore.PhaseTaskName(p1))
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	return s, repo, p1, acq
}

func wipRefs(t *testing.T, repo *tempRepo) string {
	t.Helper()
	return strings.TrimSpace(repo.run("for-each-ref", "--format=%(refname)", "refs/swarmery/"))
}

// SC-3: the uncommitted work of a run checkout is kept in a ref, and the
// checkout, its index and its branch are left exactly as they were.
func TestKeepUncommittedSnapshotsWork(t *testing.T) {
	s, repo, p1, acq := wipFixture(t)
	mustWriteDoc(t, filepath.Join(acq.Path, "f1.txt"), "edited by the run\n")
	if err := os.MkdirAll(filepath.Join(acq.Path, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteDoc(t, filepath.Join(acq.Path, "notes", "new.txt"), "untracked work\n")
	// A file the worktree manager places itself is not the run's work.
	if err := os.MkdirAll(filepath.Join(acq.Path, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteDoc(t, filepath.Join(acq.Path, ".claude", "settings.local.json"), "{}\n")

	tipBefore := repo.tip("refs/heads/" + acq.Branch)
	statusBefore := repo.runIn(acq.Path, "status", "--porcelain")

	ref, err := s.keepUncommitted(p1, repo.dir, acq, "run-uuid-1")
	if err != nil {
		t.Fatalf("keepUncommitted: %v", err)
	}
	want := fmt.Sprintf("refs/swarmery/wip/phase-%d/run-uuid-1", p1)
	if ref != want {
		t.Fatalf("ref = %q, want %q", ref, want)
	}
	if got := repo.run("show", ref+":f1.txt"); got != "edited by the run\n" {
		t.Errorf("ref's f1.txt = %q, want the edit", got)
	}
	if got := repo.run("show", ref+":notes/new.txt"); got != "untracked work\n" {
		t.Errorf("ref's notes/new.txt = %q, want the untracked file", got)
	}
	tree := repo.run("ls-tree", "-r", "--name-only", ref)
	if strings.Contains(tree, "settings.local.json") {
		t.Errorf("a manager-placed path is in the ref's tree:\n%s", tree)
	}
	if parent := repo.tip(ref + "^"); parent != tipBefore {
		t.Errorf("wip commit parent = %s, want the checkout's HEAD %s", parent, tipBefore)
	}
	if got := repo.tip("refs/heads/" + acq.Branch); got != tipBefore {
		t.Errorf("run branch moved %s → %s", tipBefore, got)
	}
	if got := repo.runIn(acq.Path, "status", "--porcelain"); got != statusBefore {
		t.Errorf("checkout status changed:\nbefore %q\nafter  %q", statusBefore, got)
	}
}

// SC-3: a clean checkout keeps nothing and writes no ref.
func TestKeepUncommittedCleanCheckout(t *testing.T) {
	s, repo, p1, acq := wipFixture(t)
	ref, err := s.keepUncommitted(p1, repo.dir, acq, "run-uuid-2")
	if err != nil || ref != "" {
		t.Fatalf("keepUncommitted = %q, %v; want \"\", nil", ref, err)
	}
	if refs := wipRefs(t, repo); refs != "" {
		t.Errorf("refs written for a clean checkout: %s", refs)
	}
}

// SC-3: only manager-placed files ⇒ nothing of the run's to keep.
func TestKeepUncommittedOnlyPlacedPaths(t *testing.T) {
	s, repo, p1, acq := wipFixture(t)
	if err := os.MkdirAll(filepath.Join(acq.Path, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteDoc(t, filepath.Join(acq.Path, ".claude", "settings.local.json"), "{}\n")
	ref, err := s.keepUncommitted(p1, repo.dir, acq, "run-uuid-3")
	if err != nil || ref != "" {
		t.Fatalf("keepUncommitted = %q, %v; want \"\", nil", ref, err)
	}
	if refs := wipRefs(t, repo); refs != "" {
		t.Errorf("refs written for placed paths only: %s", refs)
	}
}

// SC-3: an untracked file over the size cap is left out of the snapshot.
func TestKeepUncommittedSkipsHugeUntracked(t *testing.T) {
	s, repo, p1, acq := wipFixture(t)
	old := wipMaxFileBytes
	wipMaxFileBytes = 16
	t.Cleanup(func() { wipMaxFileBytes = old })
	mustWriteDoc(t, filepath.Join(acq.Path, "small.txt"), "kept\n")
	mustWriteDoc(t, filepath.Join(acq.Path, "huge.db"), strings.Repeat("x", 64))

	ref, err := s.keepUncommitted(p1, repo.dir, acq, "run-uuid-4")
	if err != nil || ref == "" {
		t.Fatalf("keepUncommitted = %q, %v; want a ref", ref, err)
	}
	tree := repo.run("ls-tree", "-r", "--name-only", ref)
	if !strings.Contains(tree, "small.txt") {
		t.Errorf("small.txt missing from the ref's tree:\n%s", tree)
	}
	if strings.Contains(tree, "huge.db") {
		t.Errorf("huge.db over the cap is in the ref's tree:\n%s", tree)
	}
}

// SC-2 + SC-3: a run stopped by SIGTERM that left an uncommitted edit ends
// with its cause stored and its work kept after the worktree is gone.
func TestRunTeardownKeepsWork(t *testing.T) {
	repo := newTempRepo(t)
	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE projects SET path=? WHERE id=1`, repo.dir)
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{})
	s.Wt = &worktree.Manager{Git: repo.git, Root: filepath.Join(t.TempDir(), "wts")}
	s.Git = repo.git

	var cwd string
	r.runFn = func(spec RunSpec) (*Run, error) {
		cwd = spec.Cwd
		mustWriteDoc(t, filepath.Join(spec.Cwd, "f1.txt"), "half-done edit\n")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 143, Stderr: pluginWarnings}, nil
	}
	if _, err := s.StartWith(p1, StartOptions{}); err != nil {
		t.Fatalf("start: %v", err)
	}
	if cwd == "" {
		t.Fatal("the run never spawned (premise)")
	}
	if _, err := os.Stat(cwd); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("worktree %s still on disk (stat err %v)", cwd, err)
	}
	ref := fmt.Sprintf("refs/swarmery/wip/phase-%d/uuid-1", p1)
	if got := repo.run("show", ref+":f1.txt"); got != "half-done edit\n" {
		t.Errorf("wip ref's f1.txt = %q, want the run's edit", got)
	}
	_, _, _, runErr := phaseRow(t, db, p1)
	if !strings.HasPrefix(runErr.String, "stopped by signal SIGTERM") {
		t.Errorf("run_error = %q, want it to start with the signal", runErr.String)
	}
	if !strings.Contains(runErr.String, "refs/swarmery/wip/") {
		t.Errorf("run_error = %q, want it to name the wip ref", runErr.String)
	}
	if strings.Contains(runErr.String, "isn't installed") {
		t.Errorf("run_error = %q still carries the plugin warnings", runErr.String)
	}
}
