package phaserun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The leftover-worktree refusal as DATA: where the worktree is, which branch,
// which commit it lacks, and what it holds — for the refusal Start returns and for
// the read-only question the diagnosis asks.

// staleEnv is a crashed run of phase 2 whose worktree is still registered, cut
// from the dependency's tip as it was; the dependency branch has since gained one
// commit (newTip), which the leftover does not contain.
func staleEnv(t *testing.T) (e *stackEnv, leftoverPath, leftoverBranch, newTip string) {
	t.Helper()
	e = newStackEnv(t)
	leftover := e.leftoverWorktree(t, e.depTip)
	e.repo.run("checkout", "-q", e.depBranch)
	newTip = e.repo.commit("a fix on the dependency branch")
	e.repo.run("checkout", "-q", "main")
	return e, leftover.Path, leftover.Branch, newTip
}

// SC-1: a leftover worktree with 1 commit of its own and 2 uncommitted files,
// whose base (the dependency branch it stacks on) moved by 1 commit, is described
// field by field — and the description is the cannot-stack refusal.
func TestStaleWorktreeFacts(t *testing.T) {
	e, path, branch, newTip := staleEnv(t)
	e.repo.commitIn(path, "half of phase 2")
	mustWriteDoc(t, filepath.Join(path, "wip-1.txt"), "uncommitted\n")
	mustWriteDoc(t, filepath.Join(path, "wip-2.txt"), "uncommitted\n")
	branchTipBefore := e.repo.tip("refs/heads/" + branch)
	listBefore := e.repo.run("worktree", "list", "--porcelain")

	sw, err := e.svc.StaleWorktree(e.p2)
	if err != nil {
		t.Fatalf("StaleWorktree: %v", err)
	}
	if sw == nil {
		t.Fatal("StaleWorktree = nil, want the leftover described")
	}
	if sw.CommitsAhead != 1 {
		t.Errorf("CommitsAhead = %d, want 1", sw.CommitsAhead)
	}
	if sw.DirtyFiles != 2 {
		t.Errorf("DirtyFiles = %d, want 2", sw.DirtyFiles)
	}
	if sw.MissingTip != newTip {
		t.Errorf("MissingTip = %s, want the dependency's new tip %s", sw.MissingTip, newTip)
	}
	if sw.ForkPoint != e.depTip {
		t.Errorf("ForkPoint = %s, want the tip the leftover was cut from %s", sw.ForkPoint, e.depTip)
	}
	if sw.Path != path || sw.Branch != branch || sw.StackedOn != e.depBranch {
		t.Errorf("path/branch/stackedOn = %q/%q/%q, want %q/%q/%q",
			sw.Path, sw.Branch, sw.StackedOn, path, branch, e.depBranch)
	}
	var err2 error = sw
	if !errors.Is(err2, ErrCannotStack) {
		t.Errorf("errors.Is(%v, ErrCannotStack) = false, want true", err2)
	}

	// Read-only: nothing acquired, nothing stamped, no slot taken.
	if got := e.repo.tip("refs/heads/" + branch); got != branchTipBefore {
		t.Errorf("leftover branch moved: %s → %s", branchTipBefore, got)
	}
	if got := e.repo.run("worktree", "list", "--porcelain"); got != listBefore {
		t.Errorf("worktree list changed:\n%s\n→\n%s", listBefore, got)
	}
	if e.svc.Slots.IsActive(e.svc.slotKey(e.p2)) {
		t.Error("StaleWorktree took the run slot")
	}
	if state, uuid, _, runErr := phaseRow(t, e.db, e.p2); state != "failed" || uuid.Valid || runErr.String != "daemon restart" {
		t.Errorf("row = %q / %v / %q, want it untouched", state, uuid, runErr.String)
	}
	if n := e.runner.specCount(); n != 0 {
		t.Errorf("spawned %d times, want 0", n)
	}
}

// SC-1: Start's refusal of a warm-reused leftover is a *StaleWorktreeError,
// still wrapped as `worktree acquire: …` with today's sentence, and still
// errors.Is ErrCannotStack.
func TestStaleWorktreeStartRefusal(t *testing.T) {
	e, path, branch, newTip := staleEnv(t)
	mustWriteDoc(t, filepath.Join(path, "uncommitted.txt"), "the crashed run's work in progress\n")

	_, err := e.svc.Start(e.p2, "", "")
	if !errors.Is(err, ErrCannotStack) {
		t.Fatalf("err = %v, want ErrCannotStack", err)
	}
	var sw *StaleWorktreeError
	if !errors.As(err, &sw) {
		t.Fatalf("err = %v, want a *StaleWorktreeError", err)
	}
	if sw.Path != path || sw.Branch != branch || sw.StackedOn != e.depBranch ||
		sw.ForkPoint != e.depTip || sw.MissingTip != newTip {
		t.Errorf("facts = %+v, want path %s branch %s stackedOn %s fork %s missing %s",
			*sw, path, branch, e.depBranch, e.depTip, newTip)
	}
	if sw.CommitsAhead != 0 || sw.DirtyFiles != 1 {
		t.Errorf("commitsAhead/dirtyFiles = %d/%d, want 0/1", sw.CommitsAhead, sw.DirtyFiles)
	}
	if !strings.HasPrefix(err.Error(), "worktree acquire: ") {
		t.Errorf("message %q lost its `worktree acquire:` prefix", err.Error())
	}
	for _, want := range []string{path, branch, e.depBranch, e.depTip, newTip, "git worktree remove"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q does not carry %q", err.Error(), want)
		}
	}
	if _, statErr := os.Stat(filepath.Join(path, "uncommitted.txt")); statErr != nil {
		t.Errorf("the leftover's uncommitted work is gone: %v", statErr)
	}
}

// SC-1: no leftover, or a leftover that already contains the commit the next run
// starts on, is not stale.
func TestStaleWorktreeNotStale(t *testing.T) {
	t.Run("no leftover", func(t *testing.T) {
		e := newStackEnv(t)
		sw, err := e.svc.StaleWorktree(e.p2)
		if err != nil || sw != nil {
			t.Errorf("StaleWorktree = %+v, %v; want nil, nil", sw, err)
		}
	})
	t.Run("leftover on the current tip", func(t *testing.T) {
		e := newStackEnv(t)
		e.leftoverWorktree(t, e.depTip)
		sw, err := e.svc.StaleWorktree(e.p2)
		if err != nil || sw != nil {
			t.Errorf("StaleWorktree = %+v, %v; want nil, nil", sw, err)
		}
	})
	t.Run("unknown phase", func(t *testing.T) {
		e := newStackEnv(t)
		if _, err := e.svc.StaleWorktree(987654); !errors.Is(err, ErrPhaseNotFound) {
			t.Errorf("err = %v, want ErrPhaseNotFound", err)
		}
	})
}

// The counts are best-effort: a count git cannot give is 0, never an error, so
// the refusal is still returned.
func TestStaleWorktreeCountsDegradeToZero(t *testing.T) {
	e := newStackEnv(t)
	sw := e.svc.staleWorktreeError(e.repo.dir, filepath.Join(t.TempDir(), "gone"), "swarm/phase-0", "dep", "aaaa", "bbbb")
	if sw == nil || sw.CommitsAhead != 0 || sw.DirtyFiles != 0 {
		t.Errorf("facts = %+v, want a refusal with 0/0", sw)
	}
	if !errors.Is(sw, ErrCannotStack) {
		t.Error("the degraded refusal is not ErrCannotStack")
	}
}
