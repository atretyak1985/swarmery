package planstate_test

// PhaseDoc and OverlayDir (phase 13): where a phase document of a merged plan
// is read from while its phase runs on a branch (SC-19), and the lend mode's
// overlay for the phases that cannot write into git (SC-20).

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

const pdPlan = "001-alpha"
const pdDoc = "phase-1-core.md"

// SC-20: the overlay of a plan sits in the project's service tree.
func TestOverlayDir_IsInTheProjectsServiceTree(t *testing.T) {
	w := newWorld(t)
	want := filepath.Join(w.home.ProjectPath, ".swarmery", "workspace", "plan-record", pdPlan)
	if got := planstate.OverlayDir(w.home, pdPlan); got != want {
		t.Errorf("OverlayDir = %s, want %s", got, want)
	}
}

func pdRead(t *testing.T, w *world, info planstate.Info, run planstate.RunRef) (string, string) {
	t.Helper()
	content, origin, err := planstate.PhaseDoc(context.Background(), info, w.home, pdDoc, run)
	if err != nil {
		t.Fatalf("PhaseDoc(%+v): %v", run, err)
	}
	return string(content), origin
}

// SC-19, SC-20: the sources are read in order — the run's live worktree, the
// run's branch, the overlay, the plan's own dir — and the answer names the one
// it came from.
func TestPhaseDoc_ReadsTheSourcesInOrder(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	info, err := planstate.Resolve(ctx, w.home, pdPlan, planstate.Deps{})
	if err != nil || info.State != planstate.Merged {
		t.Fatalf("Resolve(%s) = %+v, %v; want a merged plan", pdPlan, info, err)
	}
	rel := "specs/" + pdPlan + "/" + pdDoc

	// No run, no overlay: the plan's dir.
	if got, origin := pdRead(t, w, info, planstate.RunRef{}); origin != planstate.OriginMain || !strings.Contains(got, "- [ ] The Alpha core exists.") {
		t.Errorf("plain read = origin %q:\n%s\nwant origin %q", origin, got, planstate.OriginMain)
	}

	// An overlay copy outranks the plan's dir.
	overlay := filepath.Join(planstate.OverlayDir(w.home, pdPlan), pdDoc)
	writeFile(t, overlay, "# overlay copy\n")
	if got, origin := pdRead(t, w, info, planstate.RunRef{}); origin != planstate.OriginOverlay || got != "# overlay copy\n" {
		t.Errorf("with an overlay = origin %q:\n%s\nwant origin %q", origin, got, planstate.OriginOverlay)
	}

	// The run's branch outranks the overlay; its live worktree outranks the branch.
	branch := "swarm/phase-7"
	wt := filepath.Join(w.base, "wt")
	runGit(t, w.code, "worktree", "add", "-q", "-b", branch, wt, "origin/main")
	writeFile(t, filepath.Join(wt, filepath.FromSlash(rel)), "# branch tick\n")
	runGit(t, wt, "add", "--", rel)
	runGit(t, wt, "commit", "-q", "-m", "docs(specs): record phase 1 progress")
	writeFile(t, filepath.Join(wt, filepath.FromSlash(rel)), "# worktree tick\n")
	run := planstate.RunRef{Repo: w.code, Branch: branch}
	if got, origin := pdRead(t, w, info, run); origin != planstate.OriginWorktree || got != "# worktree tick\n" {
		t.Errorf("with a live worktree = origin %q:\n%s\nwant origin %q", origin, got, planstate.OriginWorktree)
	}
	if got, origin := pdRead(t, w, info, planstate.RunRef{Repo: w.code, Branch: branch, Worktree: wt}); origin != planstate.OriginWorktree || got != "# worktree tick\n" {
		t.Errorf("with the worktree named = origin %q:\n%s\nwant origin %q", origin, got, planstate.OriginWorktree)
	}

	runGit(t, w.code, "worktree", "remove", "--force", wt)
	if got, origin := pdRead(t, w, info, run); origin != planstate.OriginBranch || got != "# branch tick\n" {
		t.Errorf("after the worktree is gone = origin %q:\n%s\nwant origin %q", origin, got, planstate.OriginBranch)
	}

	runGit(t, w.code, "branch", "-D", branch)
	if _, origin := pdRead(t, w, info, run); origin != planstate.OriginOverlay {
		t.Errorf("after the branch is gone = origin %q, want %q", origin, planstate.OriginOverlay)
	}
	if err := os.Remove(overlay); err != nil {
		t.Fatal(err)
	}
	if _, origin := pdRead(t, w, info, run); origin != planstate.OriginMain {
		t.Errorf("with nothing but the plan's dir = origin %q, want %q", origin, planstate.OriginMain)
	}
}

// SC-20: a local plan is lent, so its run branch never carries the doc's
// progress: PhaseDoc reads the plan's own dir even when a run branch with the
// same path exists.
func TestPhaseDoc_LocalPlanIgnoresTheRunBranch(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	id := "003-gamma"
	w.writeDraft(id, "Gamma")
	info, err := planstate.Resolve(ctx, w.home, id, planstate.Deps{})
	if err != nil || info.State != planstate.Local {
		t.Fatalf("Resolve(%s) = %+v, %v; want a local plan", id, info, err)
	}
	branch := "swarm/phase-9"
	wt := filepath.Join(w.base, "wt9")
	runGit(t, w.code, "worktree", "add", "-q", "-b", branch, wt, "origin/main")
	rel := "specs/" + id + "/" + pdDoc
	writeFile(t, filepath.Join(wt, filepath.FromSlash(rel)), "# stale copy on a branch\n")
	runGit(t, wt, "add", "--", rel)
	runGit(t, wt, "commit", "-q", "-m", "stale")

	content, origin, err := planstate.PhaseDoc(ctx, info, w.home, pdDoc, planstate.RunRef{Repo: w.code, Branch: branch})
	if err != nil {
		t.Fatal(err)
	}
	if origin != planstate.OriginMain || !strings.Contains(string(content), "Core of Gamma") {
		t.Errorf("local plan = origin %q:\n%s\nwant origin %q from the checkout's draft", origin, content, planstate.OriginMain)
	}
}

// A path that leaves the plan's dir is refused; a doc found nowhere is
// fs.ErrNotExist.
func TestPhaseDoc_RefusesEscapesAndReportsMissing(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	info, err := planstate.Resolve(ctx, w.home, pdPlan, planstate.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"../002-beta/phase-1-core.md", "/etc/passwd", ""} {
		if _, _, err := planstate.PhaseDoc(ctx, info, w.home, rel, planstate.RunRef{}); err == nil {
			t.Errorf("PhaseDoc(%q) = nil error, want a refusal", rel)
		}
	}
	if _, _, err := planstate.PhaseDoc(ctx, info, w.home, "phase-9-none.md", planstate.RunRef{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("PhaseDoc(missing) = %v, want fs.ErrNotExist", err)
	}
}
