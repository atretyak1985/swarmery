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
	mustExec(t, db, `UPDATE epic_phases SET run_state='done', run_branch=?, landing_state='merged' WHERE id=?`, acq.Branch, p1)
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

// An untracked file in a merged run's checkout is scratch output of a change
// that already landed: it no longer holds the branch (observed: 3.4 GB of
// evidence dumps kept a squash-merged phase's branch alive). It goes with the
// checkout.
func TestReleaseMergedCheckoutDropsUntrackedScratch(t *testing.T) {
	s, _, p1, acq := mergedCheckoutFixture(t)
	if err := os.MkdirAll(filepath.Join(acq.Path, "scratch-evidence"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteDoc(t, filepath.Join(acq.Path, "scratch-evidence", "dump.txt"), "not committed\n")

	if _, removed, err := s.ReleaseMergedCheckout(p1); err != nil || !removed {
		t.Fatalf("release = %v %v, want removed", removed, err)
	}
	if _, err := os.Stat(acq.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("checkout %s still on disk (stat err %v)", acq.Path, err)
	}
}

// An edit to a tracked file is deliberate and outside the merged change: kept.
func TestReleaseMergedCheckoutKeepsTrackedEdit(t *testing.T) {
	s, _, p1, acq := mergedCheckoutFixture(t)
	// f2.txt is the file the fixture's "phase work" commit added: tracked.
	mustWriteDoc(t, filepath.Join(acq.Path, "f2.txt"), "edited after the merge\n")

	if _, removed, err := s.ReleaseMergedCheckout(p1); !errors.Is(err, ErrCheckoutHasWork) || removed {
		t.Fatalf("release = %v %v, want ErrCheckoutHasWork", removed, err)
	}
	if _, err := os.Stat(filepath.Join(acq.Path, "f2.txt")); err != nil {
		t.Errorf("the edited file is gone: %v", err)
	}
}

// A squash merge leaves every run-branch commit on no remote once the host
// deletes the remote branch. The tip is archived under LandedArchiveRef, then
// the checkout goes — nothing is lost and the branch no longer lingers.
func TestReleaseMergedCheckoutArchivesUnpushedCommits(t *testing.T) {
	s, repo, p1, acq := mergedCheckoutFixture(t)
	repo.commitIn(acq.Path, "after the merge")
	repo.run("push", "-q", "origin", "--delete", acq.Branch)
	repo.run("fetch", "-q", "--prune", "origin")
	tip := repo.tip("refs/heads/" + acq.Branch)

	if _, removed, err := s.ReleaseMergedCheckout(p1); err != nil || !removed {
		t.Fatalf("release = %v %v, want removed", removed, err)
	}
	if got := repo.tip(LandedArchiveRef(acq.Branch)); got != tip {
		t.Errorf("archive ref = %q, want the branch tip %q", got, tip)
	}
	if _, existed, err := s.DeleteRunBranch(p1); err != nil || !existed {
		t.Fatalf("DeleteRunBranch after release = %v %v, want the branch deleted", existed, err)
	}
}

// A phase not recorded as landed cannot be archived: unpushed commits refuse.
func TestReleaseMergedCheckoutKeepsUnpushedCommitsOfUnlandedPhase(t *testing.T) {
	s, repo, p1, acq := mergedCheckoutFixture(t)
	mustExec(t, s.DB, `UPDATE epic_phases SET landing_state='pr_open', landed_at=NULL WHERE id=?`, p1)
	repo.commitIn(acq.Path, "after the push")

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
