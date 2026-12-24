package landpoll

// SC-6 (plan 099): the refusal paths of the autopilot merge pass that
// automerge_test.go does not reach, over the same scripted host and fake hooks
// (newAutoMergeCase). Each one leaves the phase unmerged and records nothing;
// only a conflict or the host's merge rules write anything (landing_error).

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// decisionAfterFake opens a decision on the phase after the gate was read:
// OpenDecisions answers 0 the first time and 1 from then on.
type decisionAfterFake struct {
	*autoMergeFake
	calls int
}

func (f *decisionAfterFake) OpenDecisions(int64) (int, error) {
	f.calls++
	if f.calls > 1 {
		return 1, nil
	}
	return 0, nil
}

// failingHookFake answers one hook with an error.
type failingHookFake struct {
	*autoMergeFake
	fail string // "autopilot" | "green" | "decisions" | "head"
}

var errHook = errors.New("hook unreadable")

func (f *failingHookFake) AutopilotOn(id int64) (bool, error) {
	if f.fail == "autopilot" {
		return false, errHook
	}
	return f.autoMergeFake.AutopilotOn(id)
}

func (f *failingHookFake) PhaseGreen(id int64) (bool, string, error) {
	if f.fail == "green" {
		return false, "", errHook
	}
	return f.autoMergeFake.PhaseGreen(id)
}

func (f *failingHookFake) OpenDecisions(id int64) (int, error) {
	if f.fail == "decisions" {
		return 0, errHook
	}
	return f.autoMergeFake.OpenDecisions(id)
}

func (f *failingHookFake) HeadSHA(id int64) (string, error) {
	if f.fail == "head" {
		return "", errHook
	}
	return f.autoMergeFake.HeadSHA(id)
}

// recordFailFake fails RecordMerge after counting it.
type recordFailFake struct {
	*autoMergeFake
	calls int
}

func (f *recordFailFake) RecordMerge(int64, string) error {
	f.calls++
	return errors.New("doc not writable")
}

// logsMatching counts the poller's log lines containing sub.
func (h *harness) logsMatching(sub string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, l := range h.logs {
		if strings.Contains(l, sub) {
			n++
		}
	}
	return n
}

func TestAutoMergePass_Refusals(t *testing.T) {
	// SC-6: a decision that opens after the gate was read and before the merge
	// call holds the merge — the count is asked again right before it.
	t.Run("a decision that opens between selection and merge stops it", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		f := &decisionAfterFake{autoMergeFake: c.fake}
		c.h.poller.AutoMerge = f
		c.runOnce(t)
		c.assertNoMerge(t)
		if f.calls < 2 {
			t.Errorf("OpenDecisions asked %d times, want it asked again right before the merge", f.calls)
		}
	})

	// SC-6: the host's merge rules refuse — the refusal is stamped as
	// merge-blocked, the phase stays pr_open, nothing is recorded.
	t.Run("a merge the host's rules block stamps merge-blocked", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) {
			c.host.mergeErr = `X Pull request acme/widgets#42 is not mergeable: Required status check "e2e" is expected.`
		})
		c.runOnce(t)
		if calls := c.mergeCalls(); len(calls) != 1 {
			t.Fatalf("merge calls = %q, want 1", calls)
		}
		if rec := c.fake.records(); len(rec) != 0 {
			t.Errorf("RecordMerge calls = %+v, want none", rec)
		}
		l := c.h.landing(c.phaseID)
		if !strings.HasPrefix(l.landingError.String, CodeMergeBlocked+": ") {
			t.Errorf("landing_error = %q, want it to start with %q", l.landingError.String, CodeMergeBlocked+": ")
		}
		if l.state != StatePROpen {
			t.Errorf("landing_state = %q, want pr_open", l.state)
		}
	})

	// A conflict is stamped with its own code and handed to the operator as a
	// decision, once. The open decision holds the merge: a later tick does not
	// call the host again, because no tick can clear a conflict.
	t.Run("a conflict is stamped, raised to the operator once and not retried", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) {
			c.host.mergeErr = "X Pull request acme/widgets#42 is not mergeable: the merge commit cannot be cleanly created."
		})
		c.runOnce(t)
		// The stamp is the refusing tick's: the next clean status read clears
		// landing_error, and from then on the decision is what says why.
		if l := c.h.landing(c.phaseID); !strings.HasPrefix(l.landingError.String, CodeMergeConflict+": ") {
			t.Errorf("landing_error = %q, want it to start with %q", l.landingError.String, CodeMergeConflict+": ")
		}
		c.h.now = t0.Add(3 * time.Minute)
		c.runOnce(t)
		if calls := c.mergeCalls(); len(calls) != 1 {
			t.Fatalf("merge calls = %q, want 1 — the open decision holds the second tick", calls)
		}
		raised := c.fake.raised()
		if len(raised) != 1 || raised[0].phaseID != c.phaseID || !strings.Contains(raised[0].detail, "cannot be cleanly created") {
			t.Fatalf("RaiseMergeConflict calls = %+v, want one for phase %d carrying the host's answer", raised, c.phaseID)
		}
		if n := c.h.logsMatching("refused the autopilot merge"); n != 1 {
			t.Errorf("refusal logged %d times over two ticks, want once", n)
		}
	})

	// Once the operator answers the decision the merge is tried again, and a
	// conflict that is still there asks again.
	t.Run("an answered conflict decision lets the next tick try again", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) {
			c.host.mergeErr = "X Pull request acme/widgets#42 is not mergeable: the merge commit cannot be cleanly created."
		})
		c.runOnce(t)
		c.fake.mu.Lock()
		c.fake.openDecisions = 0 // the operator answered
		c.fake.mu.Unlock()
		c.h.now = t0.Add(3 * time.Minute)
		c.runOnce(t)
		if calls := c.mergeCalls(); len(calls) != 2 {
			t.Fatalf("merge calls = %q, want a second try after the answer", calls)
		}
		if raised := c.fake.raised(); len(raised) != 2 {
			t.Errorf("RaiseMergeConflict calls = %+v, want the still-conflicting merge raised again", raised)
		}
	})

	// A decision that could not be raised is logged and the conflict stays
	// stamped; the next tick's refusal raises it again.
	t.Run("a conflict decision that cannot be raised is tried again next tick", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) {
			c.host.mergeErr = "X Pull request acme/widgets#42 is not mergeable: the merge commit cannot be cleanly created."
			c.fake.raiseErr = errors.New("store locked")
		})
		c.runOnce(t)
		if n := c.h.logsMatching("was not handed to the operator"); n != 1 {
			t.Errorf("failed hand-over logged %d times, want once", n)
		}
		c.fake.mu.Lock()
		c.fake.raiseErr = nil
		c.fake.mu.Unlock()
		c.h.now = t0.Add(3 * time.Minute)
		c.runOnce(t)
		if raised := c.fake.raised(); len(raised) != 1 {
			t.Errorf("RaiseMergeConflict calls = %+v, want the second tick to raise it", raised)
		}
	})

	// The host's merge rules are not a conflict: nothing is raised for them.
	t.Run("a blocked merge raises no conflict decision", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) {
			c.host.mergeErr = `X Pull request acme/widgets#42 is not mergeable: Required status check "e2e" is expected.`
		})
		c.runOnce(t)
		if raised := c.fake.raised(); len(raised) != 0 {
			t.Errorf("RaiseMergeConflict calls = %+v, want none for a blocked merge", raised)
		}
	})

	// SC-6: a head that moved past the judged one is refused by the host; that
	// refusal is logged and stores nothing — the next tick tries again.
	t.Run("a moved head is refused and stores nothing", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) {
			c.host.mergeErr = "GraphQL: Head branch was modified. Review and try the merge again. (mergePullRequest)"
		})
		c.runOnce(t)
		if calls := c.mergeCalls(); len(calls) != 1 {
			t.Fatalf("merge calls = %q, want 1", calls)
		}
		if rec := c.fake.records(); len(rec) != 0 {
			t.Errorf("RecordMerge calls = %+v, want none", rec)
		}
		if l := c.h.landing(c.phaseID); strings.TrimSpace(l.landingError.String) != "" {
			t.Errorf("landing_error = %q, want none for a moved head", l.landingError.String)
		}
		if n := c.h.logsMatching("merge-head-moved"); n != 1 {
			t.Errorf("moved-head refusal logged %d times, want once", n)
		}
	})

	// SC-6: only a status read in this tick is judged — a phase whose read
	// failed is not merged on the status stored by an earlier tick.
	t.Run("a phase whose status read failed this tick is not merged", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		prev := c.h.fake.Fn
		c.h.fake.Fn = func(dir string, env []string, name string, args []string) (string, string, error, bool) {
			if name == "gh" && len(args) >= 2 && args[0] == "pr" && args[1] == "view" {
				return "", "HTTP 502: Bad Gateway", errors.New("exit status 1"), true
			}
			return prev(dir, env, name, args)
		}
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: the hook's switch decides as well as the selection's — a switch
	// turned off between the two merges nothing.
	t.Run("a switch the hook reads as off merges nothing", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		c.fake.mu.Lock()
		c.fake.autopilot = false // the store still says on
		c.fake.mu.Unlock()
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: a plan that is archived is never merged, whatever its switch.
	t.Run("an archived plan is not merged", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		c.h.exec(`UPDATE tasks SET archived_at = '2026-10-09T00:00:00Z' WHERE id = ?`, c.h.taskID)
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: no judged head, no merge.
	t.Run("an empty head from the hook is not merged", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.fake.head = "" })
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: a hook that cannot answer skips the phase for the tick and says so
	// once.
	for _, which := range []string{"autopilot", "green", "decisions", "head"} {
		t.Run("a "+which+" hook that cannot answer skips the phase", func(t *testing.T) {
			c := newAutoMergeCase(t, nil)
			c.h.poller.AutoMerge = &failingHookFake{autoMergeFake: c.fake, fail: which}
			c.runOnce(t)
			c.h.now = t0.Add(3 * time.Minute)
			c.runOnce(t)
			c.assertNoMerge(t)
			if n := c.h.logsMatching(errHook.Error()); n != 1 {
				t.Errorf("hook failure logged %d times over two ticks, want once", n)
			}
		})
	}

	// SC-6: with no hooks wired the pass is off — the daemon merges nothing.
	t.Run("a poller without AutoMerge merges nothing", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		c.h.poller.AutoMerge = nil
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: a merge the host accepted stands even when its record cannot be
	// written; the failure is logged and the merge is not repeated.
	t.Run("a failed record leaves the merge standing and logged", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		f := &recordFailFake{autoMergeFake: c.fake}
		c.h.poller.AutoMerge = f
		c.runOnce(t)
		if calls := c.mergeCalls(); len(calls) != 1 {
			t.Fatalf("merge calls = %q, want 1", calls)
		}
		if f.calls != 1 {
			t.Errorf("RecordMerge called %d times, want 1", f.calls)
		}
		if n := c.h.logsMatching("recording the merge failed"); n != 1 {
			t.Errorf("record failure logged %d times, want once", n)
		}
		c.h.now = t0.Add(3 * time.Minute)
		c.runOnce(t)
		if calls := c.mergeCalls(); len(calls) != 1 {
			t.Errorf("merge calls after the next tick = %q, want still 1", calls)
		}
		if l := c.h.landing(c.phaseID); l.state != StateMerged {
			t.Errorf("landing_state after the next read = %q, want merged", l.state)
		}
	})
}

// SC-6: the operator's refresh of a green autopilot phase goes through the same
// pass, and answers with the change request read again after the merge.
func TestRefreshOneAutoMerge(t *testing.T) {
	t.Run("a green autopilot phase is merged by the refresh and reads merged", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		st, state, err := c.h.poller.RefreshOne(context.Background(), c.phaseID)
		if err != nil {
			t.Fatalf("RefreshOne: %v", err)
		}
		if calls := c.mergeCalls(); len(calls) != 1 || !strings.Contains(calls[0], "--match-head-commit "+mergeHead) {
			t.Fatalf("merge calls = %q, want 1 pinned to %s", calls, mergeHead)
		}
		if rec := c.fake.records(); len(rec) != 1 {
			t.Errorf("RecordMerge calls = %+v, want 1", rec)
		}
		if state != StateMerged || st.State != repoprovider.StateMerged {
			t.Errorf("RefreshOne = %q / %q, want merged / merged", state, st.State)
		}
		if l := c.h.landing(c.phaseID); l.state != StateMerged {
			t.Errorf("landing_state = %q, want merged", l.state)
		}
	})

	t.Run("a refresh of a phase whose gates are not green merges nothing", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.fake.green, c.fake.greenReason = false, "review: fail" })
		_, state, err := c.h.poller.RefreshOne(context.Background(), c.phaseID)
		if err != nil {
			t.Fatalf("RefreshOne: %v", err)
		}
		c.assertNoMerge(t)
		if state != StatePROpen {
			t.Errorf("RefreshOne state = %q, want pr_open", state)
		}
	})

	t.Run("a refresh without AutoMerge merges nothing", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		c.h.poller.AutoMerge = nil
		if _, _, err := c.h.poller.RefreshOne(context.Background(), c.phaseID); err != nil {
			t.Fatalf("RefreshOne: %v", err)
		}
		c.assertNoMerge(t)
	})
}

// SC-6: MergeReady names the condition that failed.
func TestMergeReadyReasons(t *testing.T) {
	for _, c := range []struct {
		edit func(in *MergeInput)
		want string
	}{
		{func(in *MergeInput) { in.Autopilot = false }, "autopilot"},
		{func(in *MergeInput) { in.Status.State = repoprovider.StateClosed }, "closed"},
		{func(in *MergeInput) { in.Status.Draft = true }, "draft"},
		{func(in *MergeInput) { in.Status.CI = repoprovider.CIFailure }, "CI failed"},
		{func(in *MergeInput) { in.Status.CI = repoprovider.CIPending }, "CI is still running"},
		{func(in *MergeInput) { in.Green, in.GreenReason = false, "verify: fail" }, "verify: fail"},
		{func(in *MergeInput) { in.Green = false }, "not green"},
		{func(in *MergeInput) { in.RunLive = true }, "slot"},
		{func(in *MergeInput) { in.OpenDecisions = 2 }, "2 decision"},
		{func(in *MergeInput) { in.HeadSHA = "  " }, "head"},
	} {
		in := greenMerge()
		c.edit(&in)
		ok, why := MergeReady(in)
		if ok || !strings.Contains(why, c.want) {
			t.Errorf("MergeReady(%+v) = %v, %q; want false naming %q", in, ok, why, c.want)
		}
	}
	if ok, why := MergeReady(greenMerge()); !ok || why != "" {
		t.Errorf("MergeReady(all green) = %v, %q; want true, \"\"", ok, why)
	}
}
