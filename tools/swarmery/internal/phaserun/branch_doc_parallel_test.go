package phaserun

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// SC-19: two phases of one merged plan run side by side — each worktree is cut
// from the same default-branch commit before either lands — and each edits only
// its own phase document. The host then squash-merges both PRs, one after the
// other, into main: neither merge conflicts on the plan's files, and main ends
// with BOTH documents carrying their ticks and Completion Reports.
//
// The runs execute one after the other here (the Go seam is synchronous), which
// is what matters for the merge: the second branch forks from the commit the
// first one forked from, not from the first one's work.
func TestBranchDoc_ParallelPhasesSquashMergeWithoutPlanConflicts(t *testing.T) {
	w := bdNewWorld(t, nil)
	p1, p2 := w.phases[0], w.phases[1]
	seen := map[string]*bdRun{}
	s := w.service(t, bdAgent(t, []string{p1.name, p2.name}, seen, bdShipAll))
	base := runGit(t, w.checkout, "rev-parse", "origin/main")

	bdStart(t, s, p1.id)
	bdStart(t, s, p2.id)
	b1, b2 := w.runBranch(t, p1.id), w.runBranch(t, p2.id)
	if b1 == b2 {
		t.Fatalf("both phases ran on the same branch %s", b1)
	}
	for _, b := range []string{b1, b2} {
		if mb := runGit(t, w.checkout, "merge-base", base, b); mb != base {
			t.Fatalf("run branch %s does not fork from the default branch's %s (merge-base %s)", b, base, mb)
		}
	}

	// The host: both branches pushed, then squash-merged into main in turn.
	runGit(t, w.checkout, "push", "-q", "origin", b1, b2)
	host := filepath.Join(bdDir(t), "host")
	runGit(t, filepath.Dir(host), "clone", "-q", w.origin, filepath.Base(host))
	for _, b := range []string{b1, b2} {
		cmd := exec.Command("git", "-c", "core.hooksPath=/dev/null", "merge", "--squash", "origin/"+b)
		cmd.Dir = host
		if out, err := cmd.CombinedOutput(); err != nil {
			st := runGit(t, host, "status", "--porcelain")
			t.Fatalf("squash-merging %s into main conflicted: %v\n%s\nstatus:\n%s", b, err, out, st)
		}
		runGit(t, host, "commit", "-q", "-m", "squash "+b)
	}

	for _, p := range []bdPhase{p1, p2} {
		b, err := os.ReadFile(filepath.Join(host, filepath.FromSlash(p.rel)))
		if err != nil {
			t.Fatal(err)
		}
		doc := string(b)
		if strings.Contains(doc, "- [ ] ") {
			t.Errorf("%s on main after both squash merges still has open criteria:\n%s", p.rel, doc)
		}
		if !strings.Contains(doc, bdReport(p.name)) {
			t.Errorf("%s on main after both squash merges lacks its Completion Report %q:\n%s", p.rel, bdReport(p.name), doc)
		}
	}
}
