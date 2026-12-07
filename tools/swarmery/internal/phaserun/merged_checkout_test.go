package phaserun

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// mergedCheckoutFixture is a finished phase whose run left its own checkout
// behind on a run branch that is pushed to a remote — the state a merged change
// request leaves when the run's worktree was never removed.
func mergedCheckoutFixture(t *testing.T) (*Service, *tempRepo, int64, worktree.Acquired) {
	t.Helper()
	repo := newTempRepo(t)
	remote := t.TempDir()
	repo.runIn(remote, "init", "-q", "--bare")
	repo.run("remote", "add", "origin", remote)
	repo.run("push", "-q", "origin", "main")

	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE projects SET path=? WHERE id=1`, repo.dir)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	mgr := &worktree.Manager{Git: repo.git, Root: filepath.Join(t.TempDir(), "wts")}
	s.Wt, s.Git = mgr, repo.git

	acq, err := mgr.Acquire(repo.dir, "proj", runcore.PhaseTaskName(p1))
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	repo.commitIn(acq.Path, "phase work")
	repo.run("push", "-q", "origin", acq.Branch)
	mustExec(t, db, `UPDATE epic_phases SET run_state='done', run_branch=? WHERE id=?`, acq.Branch, p1)
	return s, repo, p1, acq
}

// The leftover checkout of a merged phase holds nothing that can be lost: it is
// removed, the branch survives it, and the branch delete that follows — which
// git refused while the checkout held the branch — now succeeds.
func TestReleaseMergedCheckoutRemovesCleanPushedCheckout(t *testing.T) {
	s, repo, p1, acq := mergedCheckoutFixture(t)

	if _, _, err := s.DeleteRunBranch(p1); err == nil {
		t.Fatal("DeleteRunBranch succeeded while the checkout held the branch (premise)")
	}
	path, removed, err := s.ReleaseMergedCheckout(p1)
	if err != nil || !removed {
		t.Fatalf("release = %q %v %v, want removed", path, removed, err)
	}
	if _, err := os.Stat(acq.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("checkout %s still on disk (stat err %v)", acq.Path, err)
	}
	if repo.tip("refs/heads/"+acq.Branch) == "" {
		t.Error("the branch went with the checkout — deleting it is DeleteRunBranch's job")
	}
	if _, existed, err := s.DeleteRunBranch(p1); err != nil || !existed {
		t.Fatalf("DeleteRunBranch after release = %v %v, want the branch deleted", existed, err)
	}
}

// An untracked file the manager did not place there is someone's work.
func TestReleaseMergedCheckoutKeepsUncommittedWork(t *testing.T) {
	s, _, p1, acq := mergedCheckoutFixture(t)
	mustWriteDoc(t, filepath.Join(acq.Path, "notes.txt"), "not committed\n")

	if _, removed, err := s.ReleaseMergedCheckout(p1); !errors.Is(err, ErrCheckoutHasWork) || removed {
		t.Fatalf("release = %v %v, want ErrCheckoutHasWork", removed, err)
	}
	if _, err := os.Stat(filepath.Join(acq.Path, "notes.txt")); err != nil {
		t.Errorf("the uncommitted file is gone: %v", err)
	}
}

// A commit made after the push is on no remote: the merge does not cover it.
func TestReleaseMergedCheckoutKeepsUnpushedCommits(t *testing.T) {
	s, repo, p1, acq := mergedCheckoutFixture(t)
	repo.commitIn(acq.Path, "after the merge")

	if _, removed, err := s.ReleaseMergedCheckout(p1); !errors.Is(err, ErrCheckoutUnpushed) || removed {
		t.Fatalf("release = %v %v, want ErrCheckoutUnpushed", removed, err)
	}
	if _, err := os.Stat(acq.Path); err != nil {
		t.Errorf("the checkout is gone: %v", err)
	}
}

// No checkout of the branch: nothing to do, and not an error.
func TestReleaseMergedCheckoutWithoutCheckout(t *testing.T) {
	s, repo, p1, acq := mergedCheckoutFixture(t)
	repo.run("worktree", "remove", "--force", acq.Path)

	if path, removed, err := s.ReleaseMergedCheckout(p1); err != nil || removed || path != "" {
		t.Fatalf("release = %q %v %v, want a no-op", path, removed, err)
	}
}
