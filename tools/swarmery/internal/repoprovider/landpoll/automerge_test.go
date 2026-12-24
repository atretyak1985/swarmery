package landpoll

// SC-6 (plan 099): on a plan whose autopilot switch is on, the landing poller
// merges a pr_open phase only when verify, review and test-first are each pass
// or off, the PR is open, not draft and its CI is success or none, no run holds
// the phase's slot and no decision is open; otherwise it does nothing. A merge
// is pinned to the head the gates judged (`--match-head-commit`) and recorded
// through RecordMerge, which appends the `(auto: merge)` decision line.
//
// MergeReady is the pure rule. The pass runs inside RunOnce, over the real
// GitHub provider and a scripted repoprovider.FakeExec host, with the phaserun
// side (autopilot switch, gates, run slot, open decisions, head, the record)
// behind the Poller's AutoMerge hook — a scripted autoMergeFake here. The store
// carries the same facts the fake reports (the plan_autopilot switch, the gate
// columns, an open decision row), so the pass sees one consistent phase however
// it reads them.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// mergeHead is the head commit the phase's gates judged.
const mergeHead = "9f2c4e1a7b3d5f6081a2b3c4d5e6f708192a3b4c"

// mergePR is the phase's pull request number on the scripted host.
const mergePR = 42

// greenMerge is a MergeInput on which every condition holds.
func greenMerge() MergeInput {
	return MergeInput{
		Autopilot: true,
		Status: repoprovider.ChangeStatus{
			State:  repoprovider.StateOpen,
			CI:     repoprovider.CISuccess,
			Review: repoprovider.ReviewNone,
		},
		Green:   true,
		HeadSHA: mergeHead,
	}
}

// SC-6: MergeReady is true only when every condition holds, and says why not
// whenever one does not.
func TestMergeReady(t *testing.T) {
	cases := []struct {
		name string
		edit func(in *MergeInput)
		want bool
	}{
		{"all green", func(*MergeInput) {}, true},
		{"CI none, everything else green", func(in *MergeInput) { in.Status.CI = repoprovider.CINone }, true},
		{"autopilot off", func(in *MergeInput) { in.Autopilot = false }, false},
		{"draft", func(in *MergeInput) { in.Status.Draft = true }, false},
		{"PR closed", func(in *MergeInput) { in.Status.State = repoprovider.StateClosed }, false},
		{"PR already merged", func(in *MergeInput) { in.Status.State = repoprovider.StateMerged }, false},
		{"CI failure", func(in *MergeInput) { in.Status.CI = repoprovider.CIFailure }, false},
		{"CI pending", func(in *MergeInput) { in.Status.CI = repoprovider.CIPending }, false},
		{"CI never read", func(in *MergeInput) { in.Status.CI = "" }, false},
		{"not green", func(in *MergeInput) { in.Green, in.GreenReason = false, "verify: fail" }, false},
		{"run live", func(in *MergeInput) { in.RunLive = true }, false},
		{"1 open decision", func(in *MergeInput) { in.OpenDecisions = 1 }, false},
		{"empty head SHA", func(in *MergeInput) { in.HeadSHA = "" }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := greenMerge()
			c.edit(&in)
			ok, reason := MergeReady(in)
			if ok != c.want {
				t.Fatalf("MergeReady(%+v) = %v (%q), want %v", in, ok, reason, c.want)
			}
			if !c.want && strings.TrimSpace(reason) == "" {
				t.Fatalf("MergeReady(%+v) = false with an empty reason", in)
			}
		})
	}
}

// recordedMerge is one RecordMerge call.
type recordedMerge struct {
	phaseID int64
	head    string
}

// autoMergeFake is the phaserun side of the pass, scripted. Every method the
// pass may ask is here; arguments are ids, so a fact is the fake's whatever id
// it is asked for.
type autoMergeFake struct {
	mu            sync.Mutex
	autopilot     bool
	green         bool
	greenReason   string
	head          string
	openDecisions int
	// liveAfter: RunLive answers false this many times, then true. < 0: never live.
	liveAfter int
	liveCalls int
	recorded  []recordedMerge
	// stacked: another run branch is built on the phase's head. stackErr: the
	// hook cannot tell.
	stacked  bool
	stackErr error
	// conflicts are the RaiseMergeConflict calls. Each one opens a decision, as
	// the real hook does, unless raiseErr refuses it.
	conflicts []raisedConflict
	raiseErr  error
}

// raisedConflict is one RaiseMergeConflict call.
type raisedConflict struct {
	phaseID int64
	detail  string
}

func (f *autoMergeFake) StackedOn(int64, string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stacked, f.stackErr
}

func (f *autoMergeFake) RaiseMergeConflict(phaseID int64, detail string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.raiseErr != nil {
		return f.raiseErr
	}
	f.conflicts = append(f.conflicts, raisedConflict{phaseID: phaseID, detail: detail})
	f.openDecisions++
	return nil
}

func (f *autoMergeFake) raised() []raisedConflict {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]raisedConflict(nil), f.conflicts...)
}

func (f *autoMergeFake) AutopilotOn(int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.autopilot, nil
}

func (f *autoMergeFake) PhaseGreen(int64) (bool, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.green, f.greenReason, nil
}

func (f *autoMergeFake) RunLive(int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.liveCalls++
	return f.liveAfter >= 0 && f.liveCalls > f.liveAfter
}

func (f *autoMergeFake) OpenDecisions(int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.openDecisions, nil
}

func (f *autoMergeFake) HeadSHA(int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.head, nil
}

func (f *autoMergeFake) RecordMerge(phaseID int64, headSHA string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recorded = append(f.recorded, recordedMerge{phaseID: phaseID, head: headSHA})
	return nil
}

func (f *autoMergeFake) records() []recordedMerge {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recordedMerge(nil), f.recorded...)
}

// mergeHost is the scripted code host of the pass: `gh pr view` answers the
// PR's status (MERGED once a merge went through), `gh pr merge` merges or
// refuses with mergeErr, and a local `git rev-parse` answers the head.
type mergeHost struct {
	mu       sync.Mutex
	draft    bool
	check    string // the one statusCheckRollup entry; "" = no checks (CI none)
	mergeErr string // stderr of a refused merge; "" = the merge goes through
	merged   bool
}

func (m *mergeHost) view() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, mergedAt := "OPEN", ""
	if m.merged {
		state, mergedAt = "MERGED", "2026-10-09T12:00:30Z"
	}
	return fmt.Sprintf(`{"state":%q,"isDraft":%t,"mergedAt":%q,"reviewDecision":"","statusCheckRollup":[%s],"url":"https://github.com/acme/widgets/pull/%d","headRefOid":%q}`,
		state, m.draft, mergedAt, m.check, mergePR, mergeHead)
}

// status is what the poller stores for the host's current answer.
func (m *mergeHost) status() repoprovider.ChangeStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	ci := repoprovider.CINone
	switch m.check {
	case runOK:
		ci = repoprovider.CISuccess
	case runPending:
		ci = repoprovider.CIPending
	}
	return repoprovider.ChangeStatus{State: repoprovider.StateOpen, Draft: m.draft, CI: ci, Review: repoprovider.ReviewNone, CheckedAt: t0}
}

// autoMergeCase is one pass scenario: a green phase on an autopilot plan unless
// setup says otherwise.
type autoMergeCase struct {
	h       *harness
	fake    *autoMergeFake
	host    *mergeHost
	phaseID int64
}

// newAutoMergeCase builds the harness, the host and the fake for one phase with
// an open PR, its run done on its run branch, every gate off and the plan on
// autopilot; setup edits the scenario before the store is written.
func newAutoMergeCase(t *testing.T, setup func(c *autoMergeCase)) *autoMergeCase {
	t.Helper()
	c := &autoMergeCase{
		h:    newHarness(t),
		fake: &autoMergeFake{autopilot: true, green: true, head: mergeHead, liveAfter: -1},
		host: &mergeHost{check: runOK},
	}
	c.phaseID = c.h.phase(1, StatePROpen, "github", mergePR, "")
	if setup != nil {
		setup(c)
	}

	prev := c.h.fake.Fn
	c.h.fake.Fn = func(dir string, env []string, name string, args []string) (string, string, error, bool) {
		switch {
		case name == "gh" && len(args) >= 2 && args[0] == "pr" && args[1] == "merge":
			c.host.mu.Lock()
			defer c.host.mu.Unlock()
			if c.host.mergeErr != "" {
				return "", c.host.mergeErr, errors.New("exit status 1"), true
			}
			c.host.merged = true
			return "", "", nil, true
		case name == "gh" && len(args) >= 2 && args[0] == "pr" && args[1] == "view":
			return c.host.view(), "", nil, true
		case name == "git" && len(args) >= 1 && args[0] == "rev-parse":
			return mergeHead + "\n", "", nil, true
		case name == "git" && len(args) >= 1 && args[0] == "ls-remote":
			return fmt.Sprintf("%s\trefs/heads/swarm/phase-%d\n", mergeHead, c.phaseID), "", nil, true
		}
		return prev(dir, env, name, args)
	}

	// The phase's doc: its work is ticked, only the [LAND] criterion the merge
	// closes is open.
	doc := filepath.Join(c.h.dir, "plan", "phase-1-auto-merge.md")
	if err := os.MkdirAll(filepath.Dir(doc), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc, []byte("# Phase 1 — Auto merge\n\n- [x] the work\n- [ ] [LAND] phase PR merged into main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(c.host.status())
	if err != nil {
		t.Fatal(err)
	}
	c.h.exec(`UPDATE epic_phases SET doc_path = ?, run_state = 'done', run_branch = ?, pr_status = ?, pr_checked_at = ?,
		checkboxes_total = 2, checkboxes_done = 1, criteria_land_open = 1
		WHERE id = ?`, doc, fmt.Sprintf("swarm/phase-%d", c.phaseID), string(raw), "2026-10-09T11:00:00Z", c.phaseID)
	if err := store.SetPlanAutopilot(c.h.db, c.h.taskID, c.fake.autopilot, "2026-10-09T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if !c.fake.green {
		c.h.exec(`UPDATE epic_phases SET verify_mode = 'normal', verify_verdict = 'fail' WHERE id = ?`, c.phaseID)
	}
	if c.fake.openDecisions > 0 {
		if _, _, err := store.UpsertReviewDecision(c.h.db, c.h.taskID, c.phaseID,
			"Review round 2 did not settle. Repeat the review or accept it as is?",
			[]string{"repeat-review", "accept-as-is"}, "2026-10-09T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}
	c.h.poller.AutoMerge = c.fake
	return c
}

// mergeCalls are the `gh pr merge` calls the host received.
func (c *autoMergeCase) mergeCalls() []string {
	var out []string
	for _, call := range c.h.fake.Calls {
		if strings.HasPrefix(call, "gh pr merge") {
			out = append(out, call)
		}
	}
	return out
}

func (c *autoMergeCase) runOnce(t *testing.T) {
	t.Helper()
	if _, _, err := c.h.poller.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
}

// assertNoMerge: nothing was merged and nothing was recorded.
func (c *autoMergeCase) assertNoMerge(t *testing.T) {
	t.Helper()
	if calls := c.mergeCalls(); len(calls) != 0 {
		t.Errorf("merge calls = %q, want none", calls)
	}
	if rec := c.fake.records(); len(rec) != 0 {
		t.Errorf("RecordMerge calls = %+v, want none", rec)
	}
}

func TestAutoMergePass(t *testing.T) {
	// SC-6: one green phase of an autopilot plan, PR open with green CI, no run,
	// no decision — the tick merges it exactly once, pinned to the judged head,
	// and records the merge once. A later tick does not merge it again.
	t.Run("a green autopilot phase is merged once at its head", func(t *testing.T) {
		c := newAutoMergeCase(t, nil)
		c.runOnce(t)

		calls := c.mergeCalls()
		if len(calls) != 1 {
			t.Fatalf("merge calls = %q, want exactly 1", calls)
		}
		if !strings.HasPrefix(calls[0], fmt.Sprintf("gh pr merge %d ", mergePR)) {
			t.Errorf("merge call %q does not merge PR %d", calls[0], mergePR)
		}
		if !strings.Contains(calls[0], "--match-head-commit "+mergeHead) {
			t.Errorf("merge call %q is not pinned with --match-head-commit %s", calls[0], mergeHead)
		}
		if !strings.Contains(calls[0], " --squash ") {
			t.Errorf("merge call %q of a phase nothing is built on is not a squash", calls[0])
		}
		rec := c.fake.records()
		if len(rec) != 1 || rec[0].phaseID != c.phaseID || rec[0].head != mergeHead {
			t.Fatalf("RecordMerge calls = %+v, want one for phase %d at %s", rec, c.phaseID, mergeHead)
		}
		if l := c.h.landing(c.phaseID); strings.TrimSpace(l.landingError.String) != "" {
			t.Errorf("landing_error = %q after a merge that went through", l.landingError.String)
		}

		c.h.now = t0.Add(time.Minute)
		c.runOnce(t)
		if calls := c.mergeCalls(); len(calls) != 1 {
			t.Errorf("merge calls after a second tick = %q, want still exactly 1", calls)
		}
		if rec := c.fake.records(); len(rec) != 1 {
			t.Errorf("RecordMerge calls after a second tick = %+v, want still 1", rec)
		}
	})

	// SC-6: the switch decides — a plan with autopilot off is never merged by
	// the daemon, however green its phase is.
	t.Run("a plan with autopilot off is not merged", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.fake.autopilot = false })
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: a run that takes the phase's slot after the pass selected the phase
	// and before it merges stops the merge. RunLive answers false the first time
	// it is asked (the selection) and true from then on, so a pass that asks
	// again right before the merge — as it must — merges nothing.
	t.Run("a run that starts between selection and merge stops it", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.fake.liveAfter = 1 })
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// A phase another run branch is built on is merged with a merge commit: a
	// squash would leave the dependent's change request in conflict with the
	// base. Still pinned to the judged head, still recorded once.
	t.Run("a phase another run branch is built on is merged with a merge commit", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.fake.stacked = true })
		c.runOnce(t)

		calls := c.mergeCalls()
		if len(calls) != 1 {
			t.Fatalf("merge calls = %q, want exactly 1", calls)
		}
		if !strings.Contains(calls[0], " --merge ") || strings.Contains(calls[0], "--squash") {
			t.Errorf("merge call %q is not a merge commit", calls[0])
		}
		if !strings.Contains(calls[0], "--match-head-commit "+mergeHead) {
			t.Errorf("merge call %q is not pinned with --match-head-commit %s", calls[0], mergeHead)
		}
		if rec := c.fake.records(); len(rec) != 1 {
			t.Errorf("RecordMerge calls = %+v, want 1", rec)
		}
	})

	// The method is never picked on a guess: a hook that cannot tell whether
	// something is built on the head leaves the phase for the next tick.
	t.Run("an unreadable stack merges nothing", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.fake.stackErr = errors.New("git: lock held") })
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: a host that refuses the merge for a conflict leaves the phase pr_open
	// with the refusal on landing_error, and nothing is recorded as merged.
	t.Run("a merge conflict stamps landing_error and records no merge", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) {
			c.host.mergeErr = fmt.Sprintf("X Pull request acme/widgets#%d is not mergeable: the merge commit cannot be cleanly created.", mergePR)
		})
		c.runOnce(t)

		if calls := c.mergeCalls(); len(calls) != 1 {
			t.Fatalf("merge calls = %q, want exactly 1 — one try, no retry in the same tick", calls)
		}
		if rec := c.fake.records(); len(rec) != 0 {
			t.Errorf("RecordMerge calls = %+v, want none — the merge was refused", rec)
		}
		l := c.h.landing(c.phaseID)
		if !l.landingError.Valid || strings.TrimSpace(l.landingError.String) == "" {
			t.Errorf("landing_error = %q (valid=%v), want the refused merge stamped", l.landingError.String, l.landingError.Valid)
		}
		if l.state != StatePROpen {
			t.Errorf("landing_state = %q, want still pr_open", l.state)
		}
	})

	// SC-6: a phase whose gates are not each pass or off waits.
	t.Run("a phase whose gates are not green is not merged", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.fake.green, c.fake.greenReason = false, "verify: fail" })
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: an open decision on the phase holds the merge.
	t.Run("an open decision holds the merge", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.fake.openDecisions = 1 })
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: a draft PR is not merged.
	t.Run("a draft PR is not merged", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.host.draft = true })
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: CI still running — the pass does nothing and waits.
	t.Run("a PR whose CI is pending is not merged", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.host.check = runPending })
		c.runOnce(t)
		c.assertNoMerge(t)
	})

	// SC-6: CI none (no checks at all) is as good as success.
	t.Run("a PR with no CI checks is merged", func(t *testing.T) {
		c := newAutoMergeCase(t, func(c *autoMergeCase) { c.host.check = "" })
		c.runOnce(t)
		if calls := c.mergeCalls(); len(calls) != 1 || !strings.Contains(calls[0], "--match-head-commit "+mergeHead) {
			t.Fatalf("merge calls = %q, want exactly 1 pinned to %s", calls, mergeHead)
		}
		if rec := c.fake.records(); len(rec) != 1 {
			t.Errorf("RecordMerge calls = %+v, want 1", rec)
		}
	})
}
