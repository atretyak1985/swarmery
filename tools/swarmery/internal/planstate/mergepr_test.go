package planstate_test

// Merging a plan PR from the dashboard: the merge is pinned to the branch's
// head and settles the plan at once; what is not ready is refused before the
// host is asked.

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// mergingHost is a scriptedHost whose Merge lands the plan branch on main.
type mergingHost struct {
	*scriptedHost
	w        *world
	status   repoprovider.ChangeStatus
	found    *repoprovider.ChangeRef
	mergeErr error
	merges   []repoprovider.MergeRequest
	refs     []repoprovider.ChangeRef
}

func (h *mergingHost) Status(context.Context, repoprovider.Target, repoprovider.ChangeRef) (repoprovider.ChangeStatus, error) {
	return h.status, nil
}

func (h *mergingHost) FindChangeRequest(context.Context, repoprovider.Target, string) (repoprovider.ChangeRef, bool, error) {
	if h.found == nil {
		return repoprovider.ChangeRef{}, false, nil
	}
	return *h.found, true, nil
}

func (h *mergingHost) Merge(_ context.Context, _ repoprovider.Target, ref repoprovider.ChangeRef, req repoprovider.MergeRequest) error {
	h.merges = append(h.merges, req)
	h.refs = append(h.refs, ref)
	if h.mergeErr != nil {
		return h.mergeErr
	}
	runGit(h.w.t, h.w.mate, "fetch", "-q", "origin")
	h.w.mateMergesPlanBranch(draftID)
	return nil
}

func openStatus() repoprovider.ChangeStatus {
	return repoprovider.ChangeStatus{State: repoprovider.StateOpen, CI: repoprovider.CISuccess, Review: repoprovider.ReviewNone}
}

func TestMergePlanPR_MergesAtTheHeadAndSettles(t *testing.T) {
	w, db, scripted := openedPlan(t)
	host := &mergingHost{scriptedHost: scripted, w: w, status: openStatus()}
	before := resolve(t, db, w.home, draftID)
	head := strings.TrimSpace(runGit(t, w.origin, "rev-parse", "refs/heads/plan/"+draftID))

	info, err := planstate.MergePlanPR(context.Background(), w.home, draftID, planstate.Deps{DB: db, Provider: host})
	if err != nil {
		t.Fatalf("MergePlanPR: %v", err)
	}
	if len(host.merges) != 1 || host.merges[0].HeadSHA != head || host.merges[0].Method != repoprovider.MergeSquash {
		t.Fatalf("merges = %+v, want one squash pinned to %s", host.merges, head)
	}
	if info.State != planstate.Merged || !planstate.UnderMirrors(info.Dir) {
		t.Errorf("answer: state %q dir %q, want merged, read from the mirror", info.State, info.Dir)
	}
	if after := resolve(t, db, w.home, draftID); after.State != planstate.Merged {
		t.Errorf("after the merge: state %q, want merged", after.State)
	}
	if exists(before.Dir) {
		t.Errorf("the plan branch's working copy %s is still there", before.Dir)
	}

	// A second click has nothing left to merge.
	if _, err := planstate.MergePlanPR(context.Background(), w.home, draftID, planstate.Deps{DB: db, Provider: host}); err != nil {
		t.Errorf("a second MergePlanPR: %v", err)
	}
	if len(host.merges) != 1 {
		t.Errorf("a merged plan was merged again")
	}
}

func TestMergePlanPR_RefusesWhatIsNotReady(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(*repoprovider.ChangeStatus)
		want error
	}{
		{"ci pending", func(s *repoprovider.ChangeStatus) { s.CI = repoprovider.CIPending }, planstate.ErrPlanCI},
		{"ci failed", func(s *repoprovider.ChangeStatus) { s.CI = repoprovider.CIFailure }, planstate.ErrPlanCI},
		{"draft", func(s *repoprovider.ChangeStatus) { s.Draft = true }, repoprovider.ErrMergeDraft},
		{"closed", func(s *repoprovider.ChangeStatus) { s.State = repoprovider.StateClosed }, repoprovider.ErrMergeClosed},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, db, scripted := openedPlan(t)
			host := &mergingHost{scriptedHost: scripted, w: w, status: openStatus()}
			c.edit(&host.status)
			_, err := planstate.MergePlanPR(context.Background(), w.home, draftID, planstate.Deps{DB: db, Provider: host})
			if !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
			if len(host.merges) != 0 {
				t.Errorf("the host was asked to merge")
			}
		})
	}
}

func TestMergePlanPR_HostRefusalLeavesThePlanUnderReview(t *testing.T) {
	w, db, scripted := openedPlan(t)
	host := &mergingHost{scriptedHost: scripted, w: w, status: openStatus(), mergeErr: repoprovider.ErrMergeBlocked}
	_, err := planstate.MergePlanPR(context.Background(), w.home, draftID, planstate.Deps{DB: db, Provider: host})
	if !errors.Is(err, repoprovider.ErrMergeBlocked) {
		t.Errorf("err = %v, want ErrMergeBlocked", err)
	}
	if info := resolve(t, db, w.home, draftID); info.State != planstate.PROpen || !exists(info.Dir) {
		t.Errorf("after a refused merge: state %q dir %q, want pr-open with its working copy", info.State, info.Dir)
	}
}

func TestMergePlanPR_UnpushedEditsAreRefused(t *testing.T) {
	w, db, scripted := openedPlan(t)
	host := &mergingHost{scriptedHost: scripted, w: w, status: openStatus()}
	dir := resolve(t, db, w.home, draftID).Dir
	writeFile(t, filepath.Join(dir, "README.md"), planReadme(draftID, "Edited"))
	merge := func() error {
		_, err := planstate.MergePlanPR(context.Background(), w.home, draftID, planstate.Deps{DB: db, Provider: host})
		return err
	}
	if err := merge(); !errors.Is(err, planstate.ErrPlanUnpushed) {
		t.Errorf("uncommitted edit: err = %v, want ErrPlanUnpushed", err)
	}
	runGit(t, dir, "commit", "-q", "-am", "edit")
	if err := merge(); !errors.Is(err, planstate.ErrPlanUnpushed) {
		t.Errorf("unpushed commit: err = %v, want ErrPlanUnpushed", err)
	}
	if len(host.merges) != 0 {
		t.Error("the host was asked to merge over unpushed edits")
	}
}

// A plan branch with no plan_prs row (a teammate's): the host names its PR.
func TestMergePlanPR_FindsATeammatesPR(t *testing.T) {
	w, db, scripted := openedPlan(t)
	if _, err := db.Exec("DELETE FROM plan_prs"); err != nil {
		t.Fatal(err)
	}
	host := &mergingHost{scriptedHost: scripted, w: w, status: openStatus()}
	deps := planstate.Deps{DB: db, Provider: host}
	if _, err := planstate.MergePlanPR(context.Background(), w.home, draftID, deps); !errors.Is(err, planstate.ErrNotUnderReview) {
		t.Errorf("a branch with no PR: err = %v, want ErrNotUnderReview", err)
	}
	host.found = &repoprovider.ChangeRef{Number: 42}
	info, err := planstate.MergePlanPR(context.Background(), w.home, draftID, deps)
	if err != nil || info.State != planstate.Merged {
		t.Fatalf("MergePlanPR = %q, %v; want merged", info.State, err)
	}
	if len(host.refs) != 1 || host.refs[0].Number != 42 {
		t.Errorf("merged %+v, want #42", host.refs)
	}
}
