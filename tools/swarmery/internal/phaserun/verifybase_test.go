package phaserun

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

func gitService(r *tempRepo) *Service { return &Service{Git: r.git} }

// The phase 36 shape: run cut from a stale main, upstream main moved on, the
// executor merged it in. The base moves to the merged-in main commit.
func TestEffectiveVerifyBase_MovesPastAMergedInBase(t *testing.T) {
	r := newTempRepo(t)
	stale := r.tip("main")
	r.branch("swarm/phase-1", "main", 2)
	r.commit("upstream pr 1")
	merged := r.commit("upstream pr 2")
	r.run("checkout", "-q", "swarm/phase-1")
	r.run("merge", "-q", "--no-edit", "main")
	r.run("checkout", "-q", "main")

	got := gitService(r).effectiveVerifyBase(r.dir, stale, "swarm/phase-1")
	if got != merged {
		t.Fatalf("base = %s, want the merged-in main %s (stale %s)", got, merged, stale)
	}
	files := strings.Fields(r.run("diff", "--name-only", got+"...swarm/phase-1"))
	if len(files) != 2 {
		t.Errorf("diff from the moved base = %v, want only the phase's 2 files", files)
	}
}

func TestEffectiveVerifyBase_NoMergeKeepsStart(t *testing.T) {
	r := newTempRepo(t)
	start := r.tip("main")
	r.branch("swarm/phase-1", "main", 2)
	if got := gitService(r).effectiveVerifyBase(r.dir, start, "swarm/phase-1"); got != start {
		t.Fatalf("base = %s, want start %s", got, start)
	}
}

// A merged-in side that already holds the phase's own commits is not a base:
// moving onto it would hide the phase's work from the verifier.
func TestEffectiveVerifyBase_IgnoresASideHoldingOwnWork(t *testing.T) {
	r := newTempRepo(t)
	start := r.tip("main")
	r.branch("swarm/phase-1", "main", 1)
	r.run("checkout", "-q", "-b", "side", "swarm/phase-1")
	r.commit("side work")
	r.run("checkout", "-q", "swarm/phase-1")
	r.run("merge", "-q", "--no-ff", "--no-edit", "side")
	r.run("checkout", "-q", "main")

	if got := gitService(r).effectiveVerifyBase(r.dir, start, "swarm/phase-1"); got != start {
		t.Fatalf("base = %s, want start %s", got, start)
	}
}

// The source-tree phase 4 shape: the run was cut from a base that lacked a
// dependency landed minutes earlier, and the executor fast-forwarded onto the
// moved base before its first commit. No merge commit exists, and the base
// still has to move — otherwise the dependency's commit reads as the run's own
// first one.
func TestEffectiveVerifyBase_MovesPastAFastForwardedBase(t *testing.T) {
	r := newTempRepo(t)
	stale := r.tip("main")
	r.run("branch", "swarm/phase-1", "main")
	r.commit("dependency landed 1")
	moved := r.commit("dependency landed 2")
	r.run("checkout", "-q", "swarm/phase-1")
	r.run("merge", "-q", "--ff-only", "main")
	first := r.commit("phase tests")
	r.commit("phase code")
	r.run("checkout", "-q", "main")
	r.commit("unrelated work landed later")

	got := gitService(r).effectiveVerifyBase(r.dir, stale, "swarm/phase-1")
	if got != moved {
		t.Fatalf("base = %s, want the fast-forwarded main %s (stale %s)", got, moved, stale)
	}
	own := strings.Fields(r.run("rev-list", "--reverse", got+"..swarm/phase-1"))
	if len(own) != 2 || own[0] != first {
		t.Errorf("commits after the moved base = %v, want the phase's 2 starting at %s", own, first)
	}
}

// The same answer from inside a worktree of the run branch, which is where the
// verifier and the review ask: HEAD there is the run branch, not the base line.
func TestEffectiveVerifyBase_FastForwardSeenFromTheRunWorktree(t *testing.T) {
	r := newTempRepo(t)
	stale := r.tip("main")
	r.run("branch", "swarm/phase-1", "main")
	moved := r.commit("dependency landed")
	wt := filepath.Join(t.TempDir(), "wt")
	r.run("worktree", "add", "-q", wt, "swarm/phase-1")
	r.runIn(wt, "merge", "-q", "--ff-only", "main")
	r.commitIn(wt, "phase tests")

	if got := gitService(r).effectiveVerifyBase(wt, stale, "swarm/phase-1"); got != moved {
		t.Fatalf("base = %s, want the fast-forwarded main %s", got, moved)
	}
}

// A base line that holds the whole branch says the work landed; it is not a
// start point, and moving onto it would leave nothing to grade.
func TestEffectiveVerifyBase_LandedBranchKeepsStart(t *testing.T) {
	r := newTempRepo(t)
	start := r.tip("main")
	r.branch("swarm/phase-1", "main", 2)
	r.run("merge", "-q", "--no-ff", "--no-edit", "swarm/phase-1")
	r.commit("later work")

	if got := gitService(r).effectiveVerifyBase(r.dir, start, "swarm/phase-1"); got != start {
		t.Fatalf("base = %s, want start %s", got, start)
	}
}

// A stacked run starts at a dependency tip the base line does not hold. The
// base line moving on must not pull the base back off the dependency.
func TestEffectiveVerifyBase_StackedStartStaysOnTheDependency(t *testing.T) {
	r := newTempRepo(t)
	dep := r.branch("swarm/phase-0", "main", 2)
	r.branch("swarm/phase-1", "swarm/phase-0", 2)
	r.commit("base line moves on")

	if got := gitService(r).effectiveVerifyBase(r.dir, dep, "swarm/phase-1"); got != dep {
		t.Fatalf("base = %s, want the dependency tip %s", got, dep)
	}
}

// divergedStart builds the run cut from a local branch the base line does not
// hold: `feature` is one commit ahead of main, the run branch starts there, and
// main then moves on at the remote. It returns the run's start point and leaves
// the repo on the run branch.
func divergedStart(t *testing.T) (r *tempRepo, start string) {
	t.Helper()
	r = newTempRepo(t)
	r.run("checkout", "-q", "-b", "feature", "main")
	start = r.commit("local work the base line lacks")
	r.run("checkout", "-q", "main")
	r.commit("upstream pr")
	r.run("update-ref", "refs/remotes/origin/main", "main")
	r.run("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	r.run("reset", "-q", "--hard", "HEAD~1") // local main stays behind the remote
	r.run("checkout", "-q", "feature")
	r.run("checkout", "-q", "-b", "swarm/phase-1")
	return r, start
}

// The run was cut from a local branch ahead of the base line, and the executor
// merged the moved base line in before its first commit. The start point is not
// an ancestor of what was merged in, so the base moves to the merge itself:
// from there the diff is the phase's own commits and nothing the merge brought.
func TestEffectiveVerifyBase_MovesToACleanBaseMergeOnADivergedStart(t *testing.T) {
	r, start := divergedStart(t)
	r.run("merge", "-q", "--no-edit", "origin/main")
	merge := r.tip("HEAD")
	r.commit("phase tests")
	r.commit("phase code")
	r.run("checkout", "-q", "feature")

	got := gitService(r).effectiveVerifyBase(r.dir, start, "swarm/phase-1")
	if got != merge {
		t.Fatalf("base = %s, want the merge of the base line %s (start %s)", got, merge, start)
	}
	if files := strings.Fields(r.run("diff", "--name-only", got, "swarm/phase-1")); len(files) != 2 {
		t.Errorf("diff from the moved base = %v, want only the phase's 2 files", files)
	}
}

// A merge the executor edited by hand is not the base line moving: the edit is
// the run's own change and has to stay in the diff.
func TestEffectiveVerifyBase_AnEditedBaseMergeKeepsStart(t *testing.T) {
	r, start := divergedStart(t)
	r.run("merge", "-q", "--no-commit", "--no-ff", "origin/main")
	r.run("rm", "-q", "f1.txt")
	r.run("commit", "-q", "-m", "merge the base line, dropping a file")
	r.commit("phase tests")
	r.run("checkout", "-q", "feature")

	if got := gitService(r).effectiveVerifyBase(r.dir, start, "swarm/phase-1"); got != start {
		t.Fatalf("base = %s, want start %s", got, start)
	}
}

// A side branch merged in before the phase's first commit is not the base line.
func TestEffectiveVerifyBase_AMergedSideOffTheBaseLineKeepsStart(t *testing.T) {
	r, start := divergedStart(t)
	r.run("checkout", "-q", "-b", "side", "main")
	r.commit("side work")
	r.run("checkout", "-q", "swarm/phase-1")
	r.run("merge", "-q", "--no-edit", "side")
	r.commit("phase tests")
	r.run("checkout", "-q", "feature")

	if got := gitService(r).effectiveVerifyBase(r.dir, start, "swarm/phase-1"); got != start {
		t.Fatalf("base = %s, want start %s", got, start)
	}
}

// A phase whose dependency landed and lost its run branch, started from a
// checkout that lacks what the remote's default branch holds: the daemon cuts
// the run where it always did and names the ref the executor has to merge.
func TestResolveBase_NamesTheDefaultBranchABaseLacks(t *testing.T) {
	r, start := divergedStart(t)
	r.run("checkout", "-q", "feature")

	res, err := resolveBase(r.git, r.dir, []string{"swarm/phase-landed-and-deleted"})
	if err != nil {
		t.Fatalf("resolveBase: %v", err)
	}
	if res.CatchUp != "origin/main" {
		t.Errorf("CatchUp = %q, want origin/main", res.CatchUp)
	}
	if res.StartRef != "" || res.BaseTip != start {
		t.Errorf("StartRef = %q, BaseTip = %s; want the checkout's own tip %s — local commits are never dropped", res.StartRef, res.BaseTip, start)
	}

	// Once the checkout holds the default branch there is nothing to catch up with.
	r.run("merge", "-q", "--no-edit", "origin/main")
	if res, err = resolveBase(r.git, r.dir, []string{"swarm/phase-landed-and-deleted"}); err != nil || res.CatchUp != "" {
		t.Errorf("after the merge: CatchUp = %q, err = %v; want none", res.CatchUp, err)
	}
}

// No dependency, or one whose branch is still there to measure, asks for no
// catch-up: the base is only suspect when a dependency's work can be nowhere
// but on the remote.
func TestResolveBase_NoCatchUpWithoutALandedDependency(t *testing.T) {
	r, _ := divergedStart(t)
	r.run("checkout", "-q", "feature")
	if res, err := resolveBase(r.git, r.dir, nil); err != nil || res.CatchUp != "" {
		t.Errorf("no dependencies: CatchUp = %q, err = %v; want none", res.CatchUp, err)
	}
}

func TestCatchUpNote(t *testing.T) {
	if got := CatchUpNote(""); got != "" {
		t.Errorf("CatchUpNote(\"\") = %q, want nothing", got)
	}
	got := CatchUpNote("origin/main")
	for _, want := range []string{"git fetch origin main", "git merge --no-edit origin/main", "PHASE BLOCKED"} {
		if !strings.Contains(got, want) {
			t.Errorf("CatchUpNote lacks %q:\n%s", want, got)
		}
	}
}

func TestEffectiveVerifyBase_DegradesToStart(t *testing.T) {
	s := &Service{Git: &stubGit{head: "tip0ffee"}}
	if got := s.effectiveVerifyBase("/x", "start0ffee", "swarm/phase-1"); got != "start0ffee" {
		t.Fatalf("base = %s, want start on an unparsable history", got)
	}
	if got := s.effectiveVerifyBase("/x", "", "swarm/phase-1"); got != "" {
		t.Fatalf("base = %q, want empty start kept", got)
	}
}

func TestRestoreRunBranch_FromOrigin(t *testing.T) {
	r := newTempRepo(t)
	tip := r.branch("swarm/phase-7", "main", 1)
	r.run("update-ref", "refs/remotes/origin/swarm/phase-7", tip)
	r.run("branch", "-D", "swarm/phase-7")

	s := gitService(r)
	got, err := s.restoreRunBranch(r.dir, "swarm/phase-7")
	if err != nil || got != tip {
		t.Fatalf("restore = %q, %v; want %s", got, err, tip)
	}
	if s.branchTip(r.dir, "swarm/phase-7") != tip {
		t.Error("local branch not recreated at the remote tip")
	}
}

func TestRestoreRunBranch_NoRemoteCopy(t *testing.T) {
	r := newTempRepo(t)
	got, err := gitService(r).restoreRunBranch(r.dir, "swarm/phase-7")
	if err != nil || got != "" {
		t.Fatalf("restore = %q, %v; want nothing restored", got, err)
	}
}

// A landed phase whose local run branch was deleted: "Verify again" restores it
// from origin and grades it instead of refusing no-run-branch.
func TestReverifyRestoresALandedRunBranch(t *testing.T) {
	repo := newTempRepo(t)
	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE projects SET path=? WHERE id=1`, repo.dir)
	mainTip := repo.tip("main")
	branch := runcore.PhaseBranch(p1)
	branchTip := repo.branch(branch, "main", 2)
	repo.run("update-ref", "refs/remotes/origin/"+branch, branchTip)
	repo.run("branch", "-D", branch)
	readyForReverify(t, db, p1, mainTip)

	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.Wt = &worktree.Manager{Git: repo.git, Root: t.TempDir()}
	s.Git = repo.git
	v := &stubVerifier{}
	s.Verify = v

	start, err := s.AdmitReverify(p1)
	if err != nil {
		t.Fatalf("AdmitReverify: %v", err)
	}
	start()
	if calls := v.calls(); len(calls) != 1 || calls[0].Branch != branch {
		t.Fatalf("calls = %+v, want one grade of %s", calls, branch)
	}
	if got := repo.tip("refs/heads/" + branch); got != branchTip {
		t.Errorf("restored branch tip = %s, want %s", got, branchTip)
	}
}

// landedPhaseOnRealRepo is a merged phase whose run branch holds 2 commits in a
// real repo, with no remote copy (a squash-merged PR whose head branch the host
// deleted) and NO verdict: a restart killed the settle before it graded.
func landedPhaseOnRealRepo(t *testing.T) (s *Service, repo *tempRepo, p1 int64, branch, branchTip string, v *stubVerifier) {
	t.Helper()
	repo = newTempRepo(t)
	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE projects SET path=? WHERE id=1`, repo.dir)
	mainTip := repo.tip("main")
	branch = runcore.PhaseBranch(p1)
	branchTip = repo.branch(branch, "main", 2)
	readyForReverify(t, db, p1, mainTip)
	mustExec(t, db, `UPDATE epic_phases SET verify_verdict='', landing_state='merged',
		landed_at='2026-12-10T16:52:13Z' WHERE id=?`, p1)

	s = newTestService(db, &stubRunner{}, &stubWt{})
	s.Wt = &worktree.Manager{Git: repo.git, Root: t.TempDir()}
	s.Git = repo.git
	v = &stubVerifier{}
	s.Verify = v
	return s, repo, p1, branch, branchTip, v
}

// Deleting a merged phase's run branch keeps its tip under
// refs/swarmery/landed/<branch>: the branch was the only name for the work the
// verifier and the test-first check grade, and the host deletes its own copy.
func TestDeleteRunBranchArchivesALandedTip(t *testing.T) {
	s, repo, p1, branch, branchTip, _ := landedPhaseOnRealRepo(t)

	if _, existed, err := s.DeleteRunBranch(p1); err != nil || !existed {
		t.Fatalf("DeleteRunBranch = existed %v, %v; want a real deletion", existed, err)
	}
	if got := s.branchTip(repo.dir, branch); got != "" {
		t.Fatalf("branch still resolves to %s after the delete", got)
	}
	if got := repo.tip(LandedArchiveRef(branch)); got != branchTip {
		t.Fatalf("archive ref = %q, want the deleted tip %s", got, branchTip)
	}
}

// A phase that did NOT land keeps no archive: an operator discarding a branch
// meant to drop that work, and nothing may resurrect it.
func TestDeleteRunBranchKeepsNoArchiveWhenNotLanded(t *testing.T) {
	s, repo, p1, _, _, _ := landedPhaseOnRealRepo(t)
	mustExec(t, s.DB, `UPDATE epic_phases SET landing_state='none', landed_at=NULL WHERE id=?`, p1)

	if _, existed, err := s.DeleteRunBranch(p1); err != nil || !existed {
		t.Fatalf("DeleteRunBranch = existed %v, %v; want a real deletion", existed, err)
	}
	if out, err := repo.git.Run(repo.dir, "for-each-ref", "refs/swarmery/landed/"); err != nil || strings.TrimSpace(out) != "" {
		t.Fatalf("landed archive refs = %q (%v), want none for a phase that did not land", out, err)
	}
}

// The whole dead end, end to end: a merged phase, never graded, whose run branch
// landing deleted (no remote copy left). "Verify again" — and the daemon's own
// sweep, which admits through the same gate — restores the branch from the
// archive and grades it, rather than refusing landed / no-run-branch forever.
func TestReverifyGradesALandedPhaseThatWasNeverGraded(t *testing.T) {
	s, repo, p1, branch, branchTip, v := landedPhaseOnRealRepo(t)
	if _, _, err := s.DeleteRunBranch(p1); err != nil {
		t.Fatalf("DeleteRunBranch: %v", err)
	}

	start, err := s.AdmitReverify(p1)
	if err != nil {
		t.Fatalf("AdmitReverify: %v", err)
	}
	start()
	if calls := v.calls(); len(calls) != 1 || calls[0].Branch != branch {
		t.Fatalf("calls = %+v, want one grade of %s", calls, branch)
	}
	if got := repo.tip("refs/heads/" + branch); got != branchTip {
		t.Errorf("restored branch tip = %s, want the archived %s", got, branchTip)
	}
}

func TestRestoreRunBranch_FromLandedArchive(t *testing.T) {
	r := newTempRepo(t)
	tip := r.branch("swarm/phase-7", "main", 1)
	r.run("update-ref", LandedArchiveRef("swarm/phase-7"), tip)
	r.run("branch", "-D", "swarm/phase-7")

	s := gitService(r)
	got, err := s.restoreRunBranch(r.dir, "swarm/phase-7")
	if err != nil || got != tip {
		t.Fatalf("restore = %q, %v; want %s from the landed archive", got, err, tip)
	}
}
