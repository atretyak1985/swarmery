package phaserun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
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

// staleWithWork is staleEnv plus the interrupted run's work: 1 commit of its own
// and 2 uncommitted files in the leftover worktree.
func staleWithWork(t *testing.T) (e *stackEnv, path, branch, newTip string) {
	t.Helper()
	e, path, branch, newTip = staleEnv(t)
	e.repo.commitIn(path, "half of phase 2")
	mustWriteDoc(t, filepath.Join(path, "wip-1.txt"), "uncommitted 1\n")
	mustWriteDoc(t, filepath.Join(path, "wip-2.txt"), "uncommitted 2\n")
	return e, path, branch, newTip
}

// SC-2, SC-3: the daemon resolves a leftover worktree the two ways an operator
// would by hand, and refuses both while a run holds the phase or when nothing is
// stale.
func TestResolveStaleWorktree(t *testing.T) {
	// SC-2: continue keeps everything — the uncommitted files become one wip:
	// commit, the missing commit is merged in, and the next run is admitted.
	t.Run("continue", func(t *testing.T) {
		e, path, branch, newTip := staleWithWork(t)
		before := e.repo.tip("refs/heads/" + branch)

		res, err := e.svc.ResolveStaleWorktree(e.p2, "continue", "")
		if err != nil {
			t.Fatalf("ResolveStaleWorktree(continue): %v", err)
		}
		if res.Action != "continue" || res.Branch != branch || !res.Committed {
			t.Errorf("result = %+v, want action continue, branch %s, committed", res, branch)
		}
		// 1 wip: commit and 1 merge commit on top of the branch as it was.
		log := strings.Fields(e.repo.run("rev-list", "--first-parent", before+"..refs/heads/"+branch))
		if len(log) != 2 {
			t.Fatalf("first-parent commits added = %d (%v), want 2 (wip + merge)", len(log), log)
		}
		merge, wip := log[0], log[1]
		if res.MergeCommit != merge || res.WipCommit != wip {
			t.Errorf("result commits = wip %s merge %s, want wip %s merge %s", res.WipCommit, res.MergeCommit, wip, merge)
		}
		if subj := strings.TrimSpace(e.repo.run("log", "-1", "--format=%s", wip)); !strings.HasPrefix(subj, "wip:") {
			t.Errorf("wip commit subject = %q, want it to start with wip:", subj)
		}
		files := strings.Fields(e.repo.run("diff-tree", "--no-commit-id", "--name-only", "-r", wip))
		if len(files) != 2 || files[0] != "wip-1.txt" || files[1] != "wip-2.txt" {
			t.Errorf("wip commit files = %v, want [wip-1.txt wip-2.txt]", files)
		}
		parents := strings.Fields(e.repo.run("log", "-1", "--format=%P", merge))
		if len(parents) != 2 || parents[1] != newTip {
			t.Errorf("merge parents = %v, want [%s %s]", parents, wip, newTip)
		}
		if st := strings.TrimSpace(e.repo.runIn(path, "status", "--porcelain")); st != "" {
			t.Errorf("worktree still dirty:\n%s", st)
		}
		if sw, err := e.svc.StaleWorktree(e.p2); err != nil || sw != nil {
			t.Errorf("StaleWorktree after continue = %+v, %v; want nil, nil", sw, err)
		}
		if e.svc.Slots.IsActive(e.svc.slotKey(e.p2)) {
			t.Error("the run slot is still held after the call")
		}
		if n := e.runner.specCount(); n != 0 {
			t.Errorf("resolve spawned %d run(s), want 0 — it never starts a run", n)
		}
		if _, err := e.svc.Start(e.p2, "", ""); errors.Is(err, ErrCannotStack) {
			t.Errorf("the next Start is still refused: %v", err)
		}
	})

	// SC-2: a conflicting merge is aborted, names the conflicting file, and the
	// wip: commit — the only copy of the work — stays on the branch.
	t.Run("conflict", func(t *testing.T) {
		e := newStackEnv(t)
		leftover := e.leftoverWorktree(t, e.depTip)
		mustWriteDoc(t, filepath.Join(leftover.Path, "clash.txt"), "the interrupted run's version\n")
		e.repo.run("checkout", "-q", e.depBranch)
		mustWriteDoc(t, filepath.Join(e.repo.dir, "clash.txt"), "the dependency's version\n")
		e.repo.run("add", "clash.txt")
		e.repo.run("commit", "-q", "-m", "the dependency writes clash.txt too")
		e.repo.run("checkout", "-q", "main")

		_, err := e.svc.ResolveStaleWorktree(e.p2, "continue", "")
		var mc *MergeConflictError
		if !errors.As(err, &mc) || !errors.Is(err, ErrMergeConflict) {
			t.Fatalf("err = %v, want a *MergeConflictError", err)
		}
		if len(mc.Files) != 1 || mc.Files[0] != "clash.txt" {
			t.Errorf("conflicting files = %v, want [clash.txt]", mc.Files)
		}
		gitDir := strings.TrimSpace(e.repo.runIn(leftover.Path, "rev-parse", "--git-dir"))
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(leftover.Path, gitDir)
		}
		if _, statErr := os.Stat(filepath.Join(gitDir, "MERGE_HEAD")); !os.IsNotExist(statErr) {
			t.Errorf("MERGE_HEAD still present (stat err %v): the merge was not aborted", statErr)
		}
		tip := e.repo.tip("refs/heads/" + leftover.Branch)
		if subj := strings.TrimSpace(e.repo.run("log", "-1", "--format=%s", tip)); !strings.HasPrefix(subj, "wip:") {
			t.Errorf("branch tip subject = %q, want the wip: commit kept", subj)
		}
		if mc.WipCommit != tip {
			t.Errorf("MergeConflictError.WipCommit = %s, want the branch tip %s", mc.WipCommit, tip)
		}
		if e.svc.Slots.IsActive(e.svc.slotKey(e.p2)) {
			t.Error("the run slot is still held after the call")
		}
	})

	// SC-3: discard needs the branch name; with it the worktree and the branch go,
	// with anything else nothing at all changes.
	t.Run("discard", func(t *testing.T) {
		e, path, branch, _ := staleWithWork(t)
		tipBefore := e.repo.tip("refs/heads/" + branch)
		wip1, _ := os.ReadFile(filepath.Join(path, "wip-1.txt"))
		wip2, _ := os.ReadFile(filepath.Join(path, "wip-2.txt"))

		for _, wrong := range []string{"", "swarm/phase-1", branch + " ", strings.ToUpper(branch)} {
			if _, err := e.svc.ResolveStaleWorktree(e.p2, "discard", wrong); !errors.Is(err, ErrConfirmMismatch) {
				t.Errorf("confirm %q: err = %v, want ErrConfirmMismatch", wrong, err)
			}
		}
		if got := e.repo.tip("refs/heads/" + branch); got != tipBefore {
			t.Errorf("branch moved after a wrong confirm: %s → %s", tipBefore, got)
		}
		for name, want := range map[string][]byte{"wip-1.txt": wip1, "wip-2.txt": wip2} {
			got, err := os.ReadFile(filepath.Join(path, name))
			if err != nil || string(got) != string(want) {
				t.Errorf("%s after a wrong confirm = %q, %v; want %q", name, got, err, want)
			}
		}

		res, err := e.svc.ResolveStaleWorktree(e.p2, "discard", branch)
		if err != nil {
			t.Fatalf("ResolveStaleWorktree(discard): %v", err)
		}
		if res.Action != "discard" || res.Branch != branch || res.DiscardedCommits != 1 || res.DiscardedFiles != 2 {
			t.Errorf("result = %+v, want discard of %s with 1 commit and 2 files", res, branch)
		}
		if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
			t.Errorf("worktree directory still there (stat err %v)", statErr)
		}
		if out, _ := e.repo.git.Run(e.repo.dir, "rev-parse", "--verify", "-q", "refs/heads/"+branch); strings.TrimSpace(out) != "" {
			t.Errorf("branch %s still exists at %s", branch, out)
		}
		if e.svc.Slots.IsActive(e.svc.slotKey(e.p2)) {
			t.Error("the run slot is still held after the call")
		}
	})

	// SC-3: a run in flight owns the worktree; nothing stale means nothing to do.
	t.Run("refusals", func(t *testing.T) {
		e, _, branch, _ := staleWithWork(t)
		release, err := e.svc.Slots.TryAcquire(e.svc.slotKey(e.p2), "live-run", nil)
		if err != nil {
			t.Fatalf("hold the slot: %v", err)
		}
		tip := e.repo.tip("refs/heads/" + branch)
		if _, err := e.svc.ResolveStaleWorktree(e.p2, "continue", ""); !errors.Is(err, ErrRunning) {
			t.Errorf("continue while running: err = %v, want ErrRunning", err)
		}
		if _, err := e.svc.ResolveStaleWorktree(e.p2, "discard", branch); !errors.Is(err, ErrRunning) {
			t.Errorf("discard while running: err = %v, want ErrRunning", err)
		}
		if got := e.repo.tip("refs/heads/" + branch); got != tip {
			t.Errorf("branch moved while a run held the phase: %s → %s", tip, got)
		}
		release()

		fresh := newStackEnv(t)
		for _, action := range []string{"continue", "discard"} {
			if _, err := fresh.svc.ResolveStaleWorktree(fresh.p2, action, runcore.PhaseBranch(fresh.p2)); !errors.Is(err, ErrNotStale) {
				t.Errorf("%s without a stale worktree: err = %v, want ErrNotStale", action, err)
			}
		}
		if _, err := fresh.svc.ResolveStaleWorktree(fresh.p2, "rebase", ""); !errors.Is(err, ErrUnknownResolveAction) {
			t.Errorf("unknown action: err = %v, want ErrUnknownResolveAction", err)
		}
	})
}
