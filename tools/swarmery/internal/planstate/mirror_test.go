package planstate_test

// SC-17: the daemon keeps a mirror of the default branch — a directory holding
// the default branch's tree — so merged plans are read from what the host has,
// whichever branch the operator's checkout is on, and without touching that
// checkout.

import (
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

func (w *world) mirror() string {
	w.t.Helper()
	dir, err := planstate.Mirror(w.home)
	if err != nil {
		w.t.Fatalf("planstate.Mirror: %v", err)
	}
	if dir == "" {
		w.t.Fatal("planstate.Mirror returned an empty dir")
	}
	if samePath(dir, w.code) {
		w.t.Fatalf("planstate.Mirror returned the operator's checkout %s itself", dir)
	}
	return dir
}

// SC-17: the mirror holds the default branch's plans, byte for byte.
func TestSC17_MirrorHoldsTheDefaultBranch(t *testing.T) {
	w := newWorld(t)
	dir := w.mirror()
	for _, id := range []string{"001-alpha", "002-beta"} {
		for _, name := range planFiles {
			rel := filepath.Join("specs", id, name)
			want := w.showOnOrigin("main", "specs/"+id+"/"+name)
			if got := readFile(t, filepath.Join(dir, rel)); got != want {
				t.Errorf("mirror %s = %q, want the default branch's %q", rel, got, want)
			}
		}
	}
}

// SC-17: the mirror does not depend on the checkout's branch: with a feature
// branch checked out that rewrote one plan, deleted another and holds a draft,
// the mirror still shows the default branch — and the checkout is left exactly
// as it was.
func TestSC17_MirrorIgnoresTheCheckoutsBranch(t *testing.T) {
	w := newWorld(t)
	runGit(t, w.code, "checkout", "-q", "-b", "feature/rework")
	writeFile(t, filepath.Join(w.draftDir("001-alpha"), "README.md"), "# Alpha, rewritten on a feature branch\n")
	runGit(t, w.code, "rm", "-q", "-r", "specs/002-beta")
	runGit(t, w.code, "add", "-A")
	runGit(t, w.code, "commit", "-q", "-m", "rework")
	w.writeDraft("003-bulk-export", "Bulk export")

	branchBefore, statusBefore := w.codeBranch(), w.codeStatus()
	headBefore := runGit(t, w.code, "rev-parse", "HEAD")
	featureReadme := readFile(t, filepath.Join(w.draftDir("001-alpha"), "README.md"))

	dir := w.mirror()

	if got, want := readFile(t, filepath.Join(dir, "specs", "001-alpha", "README.md")), planReadme("001-alpha", "Alpha"); got != want {
		t.Errorf("mirror 001-alpha/README.md = %q, want the default branch's %q", got, want)
	}
	if !exists(filepath.Join(dir, "specs", "002-beta", "README.md")) {
		t.Error("mirror lost 002-beta, which only the checkout's feature branch deleted")
	}
	if exists(filepath.Join(dir, "specs", "003-bulk-export")) {
		t.Error("mirror holds 003-bulk-export, a draft that is only on the operator's disk")
	}

	if got := w.codeBranch(); got != branchBefore {
		t.Errorf("checkout branch = %q after Mirror, want it left on %q", got, branchBefore)
	}
	if got := runGit(t, w.code, "rev-parse", "HEAD"); got != headBefore {
		t.Errorf("checkout HEAD moved from %s to %s", headBefore, got)
	}
	if got := w.codeStatus(); got != statusBefore {
		t.Errorf("checkout status changed:\nbefore:\n%s\nafter:\n%s", statusBefore, got)
	}
	if got := readFile(t, filepath.Join(w.draftDir("001-alpha"), "README.md")); got != featureReadme {
		t.Errorf("checkout's own 001-alpha/README.md changed to %q", got)
	}
}

// SC-17: the mirror follows the default branch as it moves: a plan merged on
// the host after the first read is in the mirror on the next.
func TestSC17_MirrorFollowsTheDefaultBranch(t *testing.T) {
	w := newWorld(t)
	first := w.mirror()
	if exists(filepath.Join(first, "specs", "003-other")) {
		t.Fatal("mirror holds 003-other before anyone merged it")
	}
	w.mateMerges("003-other", "Other")
	dir := w.mirror()
	if got, want := readFile(t, filepath.Join(dir, "specs", "003-other", "README.md")), planReadme("003-other", "Other"); got != want {
		t.Errorf("mirror 003-other/README.md = %q, want %q", got, want)
	}
}
