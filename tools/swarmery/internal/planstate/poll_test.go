package planstate_test

// The plan PR's edges: a push the host refuses, a plan git ignores, a
// repository with no origin, and the poller settling a plan PR the host
// merged, closed or still holds open.

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// scriptedHost is the fake host with a push it can refuse and a PR state it
// reports.
type scriptedHost struct {
	*fakeHost
	pushErr error
	state   string
}

func (h *scriptedHost) Push(ctx context.Context, t repoprovider.Target, branch string) error {
	if h.pushErr != nil {
		return h.pushErr
	}
	return h.fakeHost.Push(ctx, t, branch)
}

func (h *scriptedHost) Status(context.Context, repoprovider.Target, repoprovider.ChangeRef) (repoprovider.ChangeStatus, error) {
	st := h.state
	if st == "" {
		st = repoprovider.StateOpen
	}
	return repoprovider.ChangeStatus{State: st, CI: repoprovider.CINone, Review: repoprovider.ReviewNone}, nil
}

func resolve(t *testing.T, db *sql.DB, h planhome.Home, id string) planstate.Info {
	t.Helper()
	info, err := planstate.Resolve(context.Background(), h, id, planstate.Deps{DB: db})
	if err != nil {
		t.Fatalf("planstate.Resolve(%s): %v", id, err)
	}
	return info
}

// openedPlan is a world whose draft 003 has its PR open through a scripted host.
func openedPlan(t *testing.T) (*world, *sql.DB, *scriptedHost) {
	t.Helper()
	w := newWorld(t)
	w.writeDraft(draftID, "Bulk export")
	db := w.indexedDB()
	host := &scriptedHost{fakeHost: newFakeHost(w)}
	if _, err := planstate.OpenPlanPR(context.Background(), db, w.home, draftID, host); err != nil {
		t.Fatalf("planstate.OpenPlanPR(%s): %v", draftID, err)
	}
	return w, db, host
}

func poller(db *sql.DB, host repoprovider.Provider, published *[]int64) *planstate.Poller {
	return &planstate.Poller{
		DB: db,
		Provider: func(context.Context, string) (repoprovider.Provider, error) {
			return host, nil
		},
		Publish: func(id int64) { *published = append(*published, id) },
	}
}

// SC-17: a push the host refuses leaves the draft where it was, nothing on the
// host, and the plan local with the reason; the retry then goes through.
func TestSC17_RefusedPushLeavesTheDraftLocal(t *testing.T) {
	w := newWorld(t)
	w.writeDraft(draftID, "Bulk export")
	db := w.indexedDB()
	host := &scriptedHost{fakeHost: newFakeHost(w), pushErr: errors.New("push refused: no push access")}

	if _, err := planstate.OpenPlanPR(context.Background(), db, w.home, draftID, host); err == nil {
		t.Fatal("OpenPlanPR with a refused push returned no error")
	}
	if got, want := readFile(t, filepath.Join(w.draftDir(draftID), "README.md")), planReadme(draftID, "Bulk export"); got != want {
		t.Errorf("the draft changed after a refused push: %q", got)
	}
	if w.originHas("refs/heads/plan/" + draftID) {
		t.Error("the host has the plan branch after a refused push")
	}
	if n := len(host.requests()); n != 0 {
		t.Errorf("PRs requested after a refused push = %d, want 0", n)
	}
	info := resolve(t, db, w.home, draftID)
	if info.State != planstate.Local || !strings.Contains(info.Error, "no push access") {
		t.Errorf("after a refused push: state %q error %q, want local with the push's reason", info.State, info.Error)
	}

	host.pushErr = nil
	if _, err := planstate.OpenPlanPR(context.Background(), db, w.home, draftID, host); err != nil {
		t.Fatalf("retry of OpenPlanPR: %v", err)
	}
	if info := resolve(t, db, w.home, draftID); info.State != planstate.PROpen || info.Error != "" {
		t.Errorf("after the retry: state %q error %q, want pr-open with no error", info.State, info.Error)
	}
}

// SC-17: a plan git ignores is local for good — its PR is refused.
func TestSC17_IgnoredPlanStaysLocal(t *testing.T) {
	w := newWorld(t)
	writeFile(t, filepath.Join(w.code, ".gitignore"), "specs/"+draftID+"/\n")
	w.writeDraft(draftID, "Bulk export")
	db := w.indexedDB()

	info := resolve(t, db, w.home, draftID)
	if info.State != planstate.Local || !info.Ignored {
		t.Errorf("ignored plan: state %q ignored %v, want local and ignored", info.State, info.Ignored)
	}
	_, err := planstate.OpenPlanPR(context.Background(), db, w.home, draftID, newFakeHost(w))
	if !errors.Is(err, planstate.ErrIgnored) {
		t.Errorf("OpenPlanPR of an ignored plan = %v, want ErrIgnored", err)
	}
	if !exists(filepath.Join(w.draftDir(draftID), "README.md")) {
		t.Error("the ignored draft left the checkout")
	}
}

// SC-17: with no origin there is nothing to review against: every plan is local.
func TestSC17_NoOriginIsLocal(t *testing.T) {
	w := newWorld(t)
	solo := filepath.Join(w.base, "solo")
	runGit(t, w.base, "init", "-q", "-b", "main", solo)
	writePlan(t, solo, "001-alone", "Alone")
	runGit(t, solo, "add", "-A")
	runGit(t, solo, "commit", "-q", "-m", "seed")
	h, err := planhome.Resolve(solo)
	if err != nil {
		t.Fatal(err)
	}
	if info := resolve(t, nil, h, "001-alone"); info.State != planstate.Local {
		t.Errorf("plan of a repository with no origin: state %q, want local", info.State)
	}
}

// SC-17: the poller settles a merged plan PR: the plan reads merged, from the
// mirror of the default branch, and the branch's working copy is gone.
func TestSC17_PollerSettlesAMergedPlanPR(t *testing.T) {
	w, db, host := openedPlan(t)
	before := resolve(t, db, w.home, draftID)
	if before.State != planstate.PROpen || before.Dir == "" {
		t.Fatalf("fixture: state %q dir %q, want pr-open read from the branch's working copy", before.State, before.Dir)
	}
	runGit(t, w.mate, "fetch", "-q", "origin")
	w.mateMergesPlanBranch(draftID)
	host.state = repoprovider.StateMerged

	var published []int64
	checked, changed, err := poller(db, host, &published).PollPlanPRs(context.Background())
	if err != nil {
		t.Fatalf("PollPlanPRs: %v", err)
	}
	if checked != 1 || changed != 1 {
		t.Errorf("PollPlanPRs = %d checked, %d changed; want 1, 1", checked, changed)
	}
	after := resolve(t, db, w.home, draftID)
	if after.State != planstate.Merged {
		t.Errorf("after the merge: state %q, want merged", after.State)
	}
	if !planstate.UnderMirrors(after.Dir) || !exists(filepath.Join(after.Dir, "README.md")) {
		t.Errorf("merged plan read from %q, want the mirror's specs/%s", after.Dir, draftID)
	}
	if exists(before.Dir) {
		t.Errorf("the plan branch's working copy %s is still there", before.Dir)
	}
	if want := taskIDOf(t, db, draftID); len(published) != 1 || published[0] != want {
		t.Errorf("published %v, want the plan's task %d once", published, want)
	}
}

// SC-17: a plan PR closed without merging brings the plan back to the
// operator's checkout, local again.
func TestSC17_PollerReturnsAClosedPlanToTheCheckout(t *testing.T) {
	w, db, host := openedPlan(t)
	if exists(w.draftDir(draftID)) {
		t.Fatalf("fixture: the draft is still in the checkout")
	}
	host.state = repoprovider.StateClosed

	var published []int64
	if _, changed, err := poller(db, host, &published).PollPlanPRs(context.Background()); err != nil || changed != 1 {
		t.Fatalf("PollPlanPRs = changed %d, err %v; want 1, nil", changed, err)
	}
	if got, want := readFile(t, filepath.Join(w.draftDir(draftID), "README.md")), planReadme(draftID, "Bulk export"); got != want {
		t.Errorf("the plan back in the checkout reads %q", got)
	}
	info := resolve(t, db, w.home, draftID)
	if info.State != planstate.Local || filepath.Clean(info.Dir) != filepath.Clean(w.draftDir(draftID)) {
		t.Errorf("after the close: state %q dir %q, want local from the checkout", info.State, info.Dir)
	}
}

// SC-17: an open plan PR whose number is still free is read and left alone.
func TestSC17_PollerLeavesAnOpenPlanPR(t *testing.T) {
	w, db, host := openedPlan(t)
	var published []int64
	checked, changed, err := poller(db, host, &published).PollPlanPRs(context.Background())
	if err != nil || checked != 1 || changed != 0 {
		t.Fatalf("PollPlanPRs = %d checked, %d changed, err %v; want 1, 0, nil", checked, changed, err)
	}
	if info := resolve(t, db, w.home, draftID); info.State != planstate.PROpen {
		t.Errorf("state %q, want pr-open", info.State)
	}
}

// SC-17: with the setting off the poller does nothing.
func TestSC17_PollerIsOffWithTheSetting(t *testing.T) {
	_, db, host := openedPlan(t)
	t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "0")
	host.state = repoprovider.StateMerged
	var published []int64
	checked, changed, err := poller(db, host, &published).PollPlanPRs(context.Background())
	if err != nil || checked != 0 || changed != 0 {
		t.Errorf("PollPlanPRs with the setting off = %d, %d, %v; want 0, 0, nil", checked, changed, err)
	}
}
