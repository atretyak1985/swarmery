package phasestate

import (
	"encoding/json"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

const testPRURL = "https://github.com/acme/widgets/pull/9"

// finished is a phase whose run ended done with every criterion ticked and
// nothing landed — the common base each row below bends one way.
func finished() Facts {
	return Facts{
		PhaseID: 7, TaskID: 1, DocPath: "/ws/plan/phase-7-x.md",
		RunState: "done", RunBranch: "swarm/phase-7",
		RunStartedAt: "2026-12-01T10:00:00Z", RunEndedAt: "2026-12-01T10:30:00Z",
		CriteriaTotal: 3, CriteriaDone: 3, LandingState: "none",
	}
}

// waitCode is "" for a nil wait.
func waitCode(a *Action) string {
	if a == nil || a.WaitingFor == nil {
		return ""
	}
	return a.WaitingFor.Code
}

// TestDerive_Table is the phase doc's priority table, one row per blocker code:
// the Blocker, the Next action, whether it is enabled and what it waits on.
func TestDerive_Table(t *testing.T) {
	cases := []struct {
		name    string
		facts   func(f *Facts)
		code    string
		next    string // "" ⇔ Next == nil
		enabled bool
		wait    string
	}{
		{"running", func(f *Facts) {
			f.RunState, f.CriteriaDone, f.RunEndedAt = "running", 0, ""
			f.InFlight, f.ExecutorInFlight = true, true
		}, CodeRunning, ActionWait, false, WaitExecutorRunning},
		{"decision-open", func(f *Facts) {
			f.RunState, f.CriteriaDone = "blocked", 1
			f.Decision = &Decision{ID: "D-4", Source: DecisionSourceStop, Options: []Option{{ID: "allow-add-to-scope"}, {ID: "reject"}}}
		}, CodeDecisionOpen, ActionAnswerDecision, true, ""},
		{"access-missing", func(f *Facts) {
			f.RunState, f.CriteriaDone = "blocked", 1
			f.Decision = accessDecision(Need{Index: 0, Kind: "login", Label: "AWS SSO", Done: true}, Need{Index: 1, Kind: "operator-check", Label: "prod DB"})
		}, CodeAccessMissing, ActionRestoreAccess, true, ""},
		{"deps", func(f *Facts) {
			f.RunState, f.RunBranch, f.CriteriaDone, f.RunStartedAt, f.RunEndedAt = "idle", "", 0, "", ""
			f.Deps = []Dep{{Kind: "dep-incomplete", Summary: "Phase 1 is only 1/3 complete"}}
		}, CodeDeps, ActionWait, false, ""},
		{"verify-failed", func(f *Facts) {
			f.VerifyFailed, f.VerifyVerdict, f.VerifyDetail = true, "fail", "criterion 2 not met"
		}, CodeVerifyFailed, ActionRetry, true, ""},
		{"branch-conflict", func(f *Facts) {
			f.RunState, f.CriteriaDone = "partial", 1
			f.BranchDirty, f.BranchAhead, f.BranchBase = true, 2, "main"
		}, CodeBranchConflict, ActionPushPR, true, ""},
		{"already-landed", func(f *Facts) {
			f.CriteriaDone, f.LandOpen, f.AlreadyLanded = 2, 1, true
		}, CodeAlreadyLanded, ActionClosePhase, true, ""},
		{"not-pushed", func(f *Facts) {
			f.CriteriaDone, f.LandOpen = 2, 1
		}, CodeNotPushed, ActionPushPR, true, ""},
		{"pr-open", func(f *Facts) {
			f.CriteriaDone, f.LandOpen = 2, 1
			f.LandingState, f.PRURL, f.PRNumber = "pr_open", testPRURL, 9
			f.PRStatus = &repoprovider.ChangeStatus{State: "open", CI: "success", Review: "approved"}
		}, CodePROpen, ActionMergePR, true, ""},
		{"pr-open ci failure", func(f *Facts) {
			f.CriteriaDone, f.LandOpen = 2, 1
			f.LandingState, f.PRURL, f.PRNumber = "pr_open", testPRURL, 9
			f.PRStatus = &repoprovider.ChangeStatus{State: "open", CI: "failure"}
		}, CodePROpen, ActionReturnCI, true, ""},
		{"pr-open closed", func(f *Facts) {
			f.CriteriaDone, f.LandOpen = 2, 1
			f.LandingState, f.PRURL, f.PRNumber = "pr_open", testPRURL, 9
			f.PRStatus = &repoprovider.ChangeStatus{State: "closed", CI: "failure"}
		}, CodePROpen, ActionPushPR, true, ""},
		{"manual-open", func(f *Facts) {
			f.CriteriaDone, f.ManualOpen, f.LandingState = 2, 1, "merged"
		}, CodeManualOpen, ActionManualTick, true, ""},
		{"not-started", func(f *Facts) {
			f.RunState, f.RunBranch, f.CriteriaDone, f.RunStartedAt, f.RunEndedAt = "idle", "", 0, "", ""
		}, CodeNotStarted, ActionRun, true, ""},
		{"done", func(f *Facts) {
			f.LandingState = "merged"
		}, CodeDone, "", false, ""},
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := finished()
			tc.facts(&f)
			st := Derive(f)
			seen[st.Blocker.Code] = true
			if st.Blocker.Code != tc.code {
				t.Fatalf("Blocker = %q, want %q (others %v)", st.Blocker.Code, tc.code, st.Others)
			}
			if tc.next == "" {
				if st.Next != nil {
					t.Fatalf("Next = %+v, want nil", st.Next)
				}
				return
			}
			if st.Next == nil {
				t.Fatalf("Next = nil, want %q", tc.next)
			}
			if st.Next.ID != tc.next || st.Next.Enabled != tc.enabled || waitCode(st.Next) != tc.wait {
				t.Errorf("Next = {%s enabled=%v wait=%q}, want {%s enabled=%v wait=%q}",
					st.Next.ID, st.Next.Enabled, waitCode(st.Next), tc.next, tc.enabled, tc.wait)
			}
		})
	}
	all := []string{CodeRunning, CodeAccessMissing, CodeDecisionOpen, CodeDeps, CodeVerifyFailed, CodeBranchConflict,
		CodeAlreadyLanded, CodeNotPushed, CodePROpen, CodeManualOpen, CodeNotStarted, CodeDone}
	for _, c := range all {
		if !seen[c] {
			t.Errorf("no row produced blocker %q", c)
		}
	}
}

// TestDerive_ExactlyOneBlocker sweeps every combination of the facts the table
// ranks: there is always one Blocker, Others never repeats it (or itself, or
// done), and Next is nil exactly when the phase is done.
func TestDerive_ExactlyOneBlocker(t *testing.T) {
	landings := []string{"none", "pushed", "pr_open", "merged", "returned"}
	const dims = 11
	for mask := 0; mask < 1<<dims; mask++ {
		for _, landing := range landings {
			bit := func(i int) bool { return mask&(1<<i) != 0 }
			f := finished()
			f.LandingState = landing
			f.ExecutorInFlight = bit(0)
			f.InFlight = bit(0) || bit(1)
			if bit(2) {
				f.Decision = &Decision{ID: "D-1", Source: DecisionSourceStop}
			}
			if bit(3) {
				f.Deps = []Dep{{Kind: "dep-unmerged", Summary: "x"}}
			}
			f.VerifyFailed = bit(4)
			f.BranchDirty = bit(5)
			f.AlreadyLanded = bit(6)
			done := 3
			if bit(7) {
				f.LandOpen++
				done--
			}
			if bit(8) {
				f.ManualOpen++
				done--
			}
			if bit(9) {
				done-- // one executable criterion open
			}
			f.CriteriaDone = done
			if bit(10) {
				f.RunBranch = ""
			}
			if landing == "pr_open" {
				f.PRURL = testPRURL
				f.PRStatus = &repoprovider.ChangeStatus{State: "open", CI: "pending"}
			}

			st := Derive(f)
			if st.Blocker.Code == "" {
				t.Fatalf("mask %b/%s: empty blocker", mask, landing)
			}
			if (st.Next == nil) != (st.Blocker.Code == CodeDone) {
				t.Fatalf("mask %b/%s: blocker %q with next %+v", mask, landing, st.Blocker.Code, st.Next)
			}
			if st.Others == nil {
				t.Fatalf("mask %b/%s: Others is nil, want []", mask, landing)
			}
			codes := map[string]bool{st.Blocker.Code: true}
			for _, o := range st.Others {
				if o.Code == CodeDone {
					t.Fatalf("mask %b/%s: done in Others %v", mask, landing, st.Others)
				}
				if codes[o.Code] {
					t.Fatalf("mask %b/%s: %q twice (blocker %q, others %v)", mask, landing, o.Code, st.Blocker.Code, st.Others)
				}
				codes[o.Code] = true
			}
		}
	}
}

// TestDerive_Phase7Shape: a change request is open and its checks are still
// running — the merge is the next step, and it waits on CI.
func TestDerive_Phase7Shape(t *testing.T) {
	f := finished()
	f.CriteriaDone, f.LandOpen = 2, 1
	f.LandingState, f.PRURL, f.PRNumber = "pr_open", testPRURL, 9
	f.PRStatus = &repoprovider.ChangeStatus{State: "open", CI: "pending", Review: "review_required"}
	f.BranchDirty, f.BranchAhead = true, 3 // the branch still holds its commits, as phasediag says

	st := Derive(f)
	if st.Blocker.Code != CodePROpen {
		t.Fatalf("Blocker = %q, want pr-open (others %v)", st.Blocker.Code, st.Others)
	}
	if st.Next == nil || st.Next.ID != ActionMergePR || st.Next.Enabled || waitCode(st.Next) != WaitCIPending {
		t.Fatalf("Next = %+v, want disabled merge-pr waiting for ci-pending", st.Next)
	}
	if st.Next.Href != testPRURL {
		t.Errorf("Href = %q, want %q", st.Next.Href, testPRURL)
	}
	if st.Blocker.Params["ci"] != "pending" || st.Blocker.Params["review"] != "review_required" {
		t.Errorf("params = %v, want ci pending + review_required", st.Blocker.Params)
	}
	for _, o := range st.Others {
		if o.Code == CodeBranchConflict {
			t.Errorf("a PR's branch reported as a conflict: %v", st.Others)
		}
	}
}

// TestDerive_Phase1Shape: the work already reached the default branch by
// another road and only [LAND] is open — close the phase, even though the run
// branch still holds its (squashed) commits.
func TestDerive_Phase1Shape(t *testing.T) {
	f := finished()
	f.CriteriaDone, f.LandOpen = 2, 1
	f.BranchDirty, f.BranchAhead, f.BranchBase = true, 4, "main"
	f.AlreadyLanded, f.GitKnown = true, true

	st := Derive(f)
	if st.Blocker.Code != CodeAlreadyLanded {
		t.Fatalf("Blocker = %q, want already-landed (others %v)", st.Blocker.Code, st.Others)
	}
	if st.Next == nil || st.Next.ID != ActionClosePhase || !st.Next.Enabled || st.Next.WaitingFor != nil {
		t.Fatalf("Next = %+v, want enabled close-phase", st.Next)
	}
	if st.Blocker.Params["branch"] != "swarm/phase-7" {
		t.Errorf("params = %v, want the run branch", st.Blocker.Params)
	}
	if len(st.Others) != 1 || st.Others[0].Code != CodeNotPushed {
		t.Errorf("Others = %v, want [not-pushed]", st.Others)
	}
}

func TestDerive_AlreadyLandedNeedsASettleablePhase(t *testing.T) {
	for _, tc := range []struct {
		name string
		bend func(f *Facts)
	}{
		{"executable criterion open", func(f *Facts) { f.CriteriaDone = 1 }},
		{"change request recorded", func(f *Facts) { f.PRURL = testPRURL }},
		{"run failed", func(f *Facts) { f.RunState = "failed" }},
		{"no run branch", func(f *Facts) { f.RunBranch = "" }},
		{"returned", func(f *Facts) { f.LandingState = "returned" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := finished()
			f.CriteriaDone, f.LandOpen, f.AlreadyLanded = 2, 1, true
			tc.bend(&f)
			if st := Derive(f); st.Blocker.Code == CodeAlreadyLanded {
				t.Fatalf("close offered for a phase settle would refuse: %+v", st)
			}
		})
	}
	f := finished()
	f.CriteriaDone, f.LandOpen, f.ManualOpen, f.AlreadyLanded = 1, 1, 1, true
	f.RunState = "blocked"
	if st := Derive(f); st.Blocker.Code != CodeAlreadyLanded {
		t.Errorf("an open [MANUAL] criterion held back close: %q", st.Blocker.Code)
	}
}

func TestDerive_SettlingDisablesRunActions(t *testing.T) {
	f := finished()
	f.CriteriaDone = 1
	f.InFlight = true // the slot is held, the executor is gone: teardown
	st := Derive(f)
	if st.Blocker.Code != CodeNotStarted || st.Next.ID != ActionRun {
		t.Fatalf("got %q/%+v, want not-started/run", st.Blocker.Code, st.Next)
	}
	if st.Next.Enabled || waitCode(st.Next) != WaitSettling {
		t.Errorf("Next = %+v, want disabled, waiting for settling", st.Next)
	}

	f.Decision = &Decision{ID: "D-2", Source: DecisionSourceReview, Since: "2026-12-01T10:31:00Z"}
	st = Derive(f)
	if st.Next.ID != ActionAnswerDecision || !st.Next.Enabled || st.Next.WaitingFor != nil {
		t.Errorf("answering waits for the settle: %+v", st.Next)
	}
	if st.Blocker.Since != "2026-12-01T10:31:00Z" || st.Blocker.Params["source"] != DecisionSourceReview {
		t.Errorf("blocker = %+v", st.Blocker)
	}
}

func TestDerive_PROpenChecks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  *repoprovider.ChangeStatus
		next    string
		enabled bool
		wait    string
	}{
		{"never polled", nil, ActionMergePR, false, WaitStatusUnread},
		{"no checks at all", &repoprovider.ChangeStatus{State: "open", CI: "none"}, ActionMergePR, true, ""},
		{"checks failed", &repoprovider.ChangeStatus{State: "open", CI: "failure"}, ActionReturnCI, true, ""},
		{"closed unmerged", &repoprovider.ChangeStatus{State: "closed", CI: "success"}, ActionPushPR, true, ""},
		{"pending", &repoprovider.ChangeStatus{State: "open", CI: "pending"}, ActionMergePR, false, WaitCIPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := finished()
			f.LandingState, f.PRURL, f.PRStatus = "pr_open", testPRURL, tc.status
			st := Derive(f)
			if st.Blocker.Code != CodePROpen || st.Next.ID != tc.next {
				t.Fatalf("got %q/%+v, want pr-open/%s", st.Blocker.Code, st.Next, tc.next)
			}
			if st.Next.Enabled != tc.enabled || waitCode(st.Next) != tc.wait {
				t.Errorf("Next = {enabled=%v wait=%q}, want {%v %q}", st.Next.Enabled, waitCode(st.Next), tc.enabled, tc.wait)
			}
		})
	}
}

func TestDerive_NotPushedVariants(t *testing.T) {
	f := finished()
	f.CriteriaDone, f.LandOpen, f.LandingState = 2, 1, "pushed"
	if st := Derive(f); st.Blocker.Code != CodeNotPushed || st.Next.ID != ActionOpenPR || !st.Next.Enabled {
		t.Errorf("pushed: %q/%+v, want not-pushed/open-pr", st.Blocker.Code, st.Next)
	}

	f = finished()
	f.CriteriaDone, f.LandOpen, f.RunBranch = 2, 1, ""
	if st := Derive(f); st.Blocker.Code != CodeNotPushed || st.Next.ID != ActionPushPR || st.Next.Enabled {
		t.Errorf("no branch: %q/%+v, want a disabled push-pr", st.Blocker.Code, st.Next)
	}

	// [LAND] and [MANUAL] both open: land first, the hand check follows the merge.
	f = finished()
	f.CriteriaDone, f.LandOpen, f.ManualOpen = 1, 1, 1
	st := Derive(f)
	if st.Blocker.Code != CodeNotPushed || len(st.Others) != 1 || st.Others[0].Code != CodeManualOpen {
		t.Errorf("land+manual: %q others %v, want not-pushed then manual-open", st.Blocker.Code, st.Others)
	}

	// A dependency does not hold back the landing of a finished phase.
	f = finished()
	f.CriteriaDone, f.LandOpen = 2, 1
	f.Deps = []Dep{{Kind: "dep-incomplete", Summary: "Phase 1 is only 2/3 complete"}}
	if st := Derive(f); st.Blocker.Code != CodeNotPushed || len(st.Others) != 0 {
		t.Errorf("deps on a finished phase: %q others %v", st.Blocker.Code, st.Others)
	}
}

func TestDerive_BranchConflictRetries(t *testing.T) {
	for _, tc := range []struct {
		name string
		bend func(f *Facts)
	}{
		{"empty leftover", func(f *Facts) { f.BranchDirty, f.BranchBlocksRetry = false, true }},
		{"continues", func(f *Facts) { f.BranchContinues = true }},
		{"returned", func(f *Facts) { f.LandingState = "returned" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := finished()
			f.RunState, f.CriteriaDone, f.BranchDirty = "partial", 1, true
			tc.bend(&f)
			st := Derive(f)
			if st.Blocker.Code != CodeBranchConflict || st.Next.ID != ActionRetry || !st.Next.Enabled {
				t.Errorf("got %q/%+v, want branch-conflict/retry", st.Blocker.Code, st.Next)
			}
		})
	}
}

func TestDerive_DoneShapes(t *testing.T) {
	f := finished() // every criterion ticked, nothing landed, no [LAND] criterion
	if st := Derive(f); st.Blocker.Code != CodeDone || st.Next != nil {
		t.Errorf("criteria met: %q/%+v, want done", st.Blocker.Code, st.Next)
	}
	f = finished()
	f.CriteriaTotal, f.CriteriaDone, f.DocStatus = 0, 0, "done"
	if st := Derive(f); st.Blocker.Code != CodeDone {
		t.Errorf("doc done without criteria: %q", st.Blocker.Code)
	}
	f.DocStatus = ""
	if st := Derive(f); st.Blocker.Code != CodeNotStarted || st.Next.ID != ActionRun {
		t.Errorf("no criteria, not done: %q/%+v, want not-started/run", st.Blocker.Code, st.Next)
	}
}

// TestDerive_Skipped: `Status: Skipped` is the only blocker — whatever else
// would hold (a failed verify, an open decision, an open PR) — and it offers
// no action.
func TestDerive_Skipped(t *testing.T) {
	f := finished()
	f.DocStatus = "skipped"
	f.CriteriaDone = 1
	f.VerifyFailed, f.VerifyVerdict = true, "fail"
	f.Decision = &Decision{ID: "D-4", Source: DecisionSourceStop, Options: []Option{{ID: "reject"}}}
	f.LandingState, f.PRURL = "pr_open", testPRURL
	st := Derive(f)
	if st.Blocker.Code != CodeSkipped {
		t.Errorf("blocker %q, want skipped", st.Blocker.Code)
	}
	if st.Next != nil {
		t.Errorf("next %+v, want nil", st.Next)
	}
	if st.Others == nil || len(st.Others) != 0 {
		t.Errorf("others %+v, want an empty list", st.Others)
	}
	if st.Story.CriteriaTotal != 3 {
		t.Errorf("story criteria total %d, want the facts' 3", st.Story.CriteriaTotal)
	}
}

// TestDerive_FallbackOnDisagreeingCounters: counters no rule can read (an
// unknown landing state with only [LAND] open) still produce one blocker and an
// action, never an empty state.
func TestDerive_FallbackOnDisagreeingCounters(t *testing.T) {
	f := finished()
	f.CriteriaDone, f.LandOpen, f.LandingState = 2, 1, "weird"
	st := Derive(f)
	if st.Blocker.Code != CodeNotStarted || st.Next == nil || st.Next.ID != ActionRun {
		t.Errorf("got %q/%+v, want the not-started fallback", st.Blocker.Code, st.Next)
	}
}

func TestDerive_StoryAndChecksCarryTheFacts(t *testing.T) {
	before := 1
	f := finished()
	f.RunOutcome, f.CriteriaBefore, f.CriteriaAfter = "completed", &before, 3
	f.GuardBlocks, f.Runs = 2, 3
	f.VerifyVerdict, f.VerifyDetail, f.ReviewVerdict, f.ReviewFindings = "pass", "ok", "fail", 4
	f.VerifyAccepted, f.VerifyAcceptedAt, f.VerifyAcceptReason = true, "2026-12-13T09:00:00Z", "env flaky"
	st := Derive(f)
	if st.Story.RunOutcome != "completed" || *st.Story.CriteriaBefore != 1 || st.Story.CriteriaAfter != 3 ||
		st.Story.CriteriaTotal != 3 || st.Story.GuardBlocks != 2 || st.Story.Runs != 3 {
		t.Errorf("story = %+v", st.Story)
	}
	if st.Checks != (Checks{
		VerifyVerdict: "pass", VerifyDetail: "ok", ReviewVerdict: "fail", ReviewFindings: 4,
		VerifyAcceptedAt: "2026-12-13T09:00:00Z", VerifyAcceptReason: "env flaky",
	}) {
		t.Errorf("checks = %+v", st.Checks)
	}

	// The wire shape: next is null for done, others is an array.
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back["next"] != nil {
		t.Errorf("next = %v, want null", back["next"])
	}
	if others, ok := back["others"].([]any); !ok || len(others) != 0 {
		t.Errorf("others = %#v, want []", back["others"])
	}
}

// accessDecision is an open access-error stop with needs.
func accessDecision(needs ...Need) *Decision {
	return &Decision{ID: "D-3", Source: DecisionSourceStop, Trigger: "access-error", Question: "prod DB unreachable",
		Since: "2026-12-01T10:31:00Z", Options: []Option{{ID: "wait-for-access"}, {ID: "drop-checks"}}, Needs: needs}
}

// The access-error stop's lifecycle (SC-15): access-missing with restore-access
// while needs are open; decision-open never doubles it; an access-error stop
// without needs is an ordinary decision; once the last need closed the stop is
// answered (no open decision) and the next action is retry.
func TestDerive_AccessMissing(t *testing.T) {
	blocked := func() Facts {
		f := finished()
		f.RunState, f.CriteriaDone = "blocked", 1
		return f
	}

	f := blocked()
	f.Decision = accessDecision(Need{Index: 0, Kind: "login", Label: "AWS SSO", Command: "aws sso login"},
		Need{Index: 1, Kind: "external", Label: "PR 114", Ref: "https://github.com/acme/widgets/pull/114"})
	f.BranchContinues, f.BranchAhead = true, 2
	st := Derive(f)
	if st.Blocker.Code != CodeAccessMissing || st.Next.ID != ActionRestoreAccess || !st.Next.Enabled {
		t.Fatalf("open needs: %q/%+v, want access-missing/restore-access", st.Blocker.Code, st.Next)
	}
	if len(st.Next.Needs) != 2 || st.Next.Needs[0].Command != "aws sso login" || len(st.Next.Options) != 2 {
		t.Errorf("restore-access = %+v", st.Next)
	}
	if p := st.Blocker.Params; p["decisionId"] != "D-3" || p["trigger"] != "access-error" || p["needsOpen"] != 2 || p["question"] != "prod DB unreachable" {
		t.Errorf("params = %v", p)
	}
	if st.Blocker.Since != "2026-12-01T10:31:00Z" {
		t.Errorf("since = %q", st.Blocker.Since)
	}
	for _, o := range st.Others {
		if o.Code == CodeDecisionOpen || o.Code == CodeAccessMissing {
			t.Errorf("the access stop is reported twice: %v", st.Others)
		}
	}
	// Answering waits for nothing, as answering a decision does.
	f.InFlight = true
	if st := Derive(f); !st.Next.Enabled || st.Next.WaitingFor != nil {
		t.Errorf("restore-access waits for the settle: %+v", st.Next)
	}

	// No needs listed: an ordinary decision.
	f = blocked()
	f.Decision = accessDecision()
	if st := Derive(f); st.Blocker.Code != CodeDecisionOpen || st.Next.ID != ActionAnswerDecision {
		t.Errorf("access-error without needs: %q/%+v, want decision-open", st.Blocker.Code, st.Next)
	}
	// Needs on another trigger (a stored row cannot carry them, but the rule is
	// the trigger's): an ordinary decision too.
	f.Decision = accessDecision(Need{Index: 0, Kind: "login", Label: "x"})
	f.Decision.Trigger = "out-of-scope"
	if st := Derive(f); st.Blocker.Code != CodeDecisionOpen {
		t.Errorf("needs on out-of-scope: %q, want decision-open", st.Blocker.Code)
	}

	// Every need closed: the stop was answered access-restored, no decision is
	// open, and the retry continues on the stopped run's branch...
	f = blocked()
	f.BranchContinues, f.BranchAhead = true, 2
	if st := Derive(f); st.Blocker.Code != CodeNotStarted || st.Next.ID != ActionRetry || !st.Next.Enabled {
		t.Errorf("after access-restored: %q/%+v, want not-started/retry", st.Blocker.Code, st.Next)
	}
	// ...or reclaims the empty branch the stopped run left.
	f = blocked()
	f.BranchBlocksRetry = true
	if st := Derive(f); st.Blocker.Code != CodeBranchConflict || st.Next.ID != ActionRetry || !st.Next.Enabled {
		t.Errorf("after access-restored, empty branch: %q/%+v, want branch-conflict/retry", st.Blocker.Code, st.Next)
	}
}

// TestDerive_PROpenDeadEndsCarryWhatTheUINeeds (SC-12): failed checks return the
// phase with the change request's link; a closed one is re-pushed, its params
// saying closed, and only while there is a branch to push.
func TestDerive_PROpenDeadEndsCarryWhatTheUINeeds(t *testing.T) {
	f := finished()
	f.LandingState, f.PRURL = "pr_open", testPRURL
	f.PRStatus = &repoprovider.ChangeStatus{State: "open", CI: "failure"}
	st := Derive(f)
	if st.Next.Href != testPRURL || st.Blocker.Params["ci"] != "failure" {
		t.Errorf("ci failure: next %+v params %v", st.Next, st.Blocker.Params)
	}

	f.PRStatus = &repoprovider.ChangeStatus{State: "closed", CI: "success"}
	st = Derive(f)
	if st.Blocker.Params["state"] != "closed" {
		t.Errorf("closed: params %v, want state closed", st.Blocker.Params)
	}
	f.RunBranch = ""
	if st = Derive(f); st.Next.ID != ActionPushPR || st.Next.Enabled {
		t.Errorf("closed without a branch: %+v, want a disabled push-pr", st.Next)
	}

	// The settle holds return-ci like every action that restarts the run.
	f = finished()
	f.LandingState, f.PRURL = "pr_open", testPRURL
	f.PRStatus = &repoprovider.ChangeStatus{State: "open", CI: "failure"}
	f.InFlight = true
	if st = Derive(f); st.Next.Enabled || waitCode(st.Next) != WaitSettling {
		t.Errorf("settling: %+v, want return-ci waiting on the settle", st.Next)
	}
}

// done() and the dependency gate give one answer: a merge does not make a phase
// done while a criterion a run closes is still open (D-3 / SC-8). Each row is the
// merged phase with a different set of criteria left.
func TestDerive_DoneRequiresExecutableClosed(t *testing.T) {
	cases := []struct {
		name     string
		facts    func(f *Facts)
		done     bool
		code     string
		next     string
		openLeft int // params.open on not-started
	}{
		{"merged with executable open", func(f *Facts) {
			f.LandingState, f.CriteriaDone = "merged", 1
		}, false, CodeNotStarted, ActionRun, 2},
		{"doc says done with executable open", func(f *Facts) {
			f.DocStatus, f.CriteriaDone = "done", 2
		}, false, CodeNotStarted, ActionRun, 1},
		{"merged with only [MANUAL] open", func(f *Facts) {
			f.LandingState, f.CriteriaDone, f.ManualOpen = "merged", 1, 2
		}, true, CodeManualOpen, ActionManualTick, 0},
		{"all ticked", func(f *Facts) {}, true, CodeDone, "", 0},
		{"merged, all ticked", func(f *Facts) { f.LandingState = "merged" }, true, CodeDone, "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := finished()
			tc.facts(&f)
			if got := f.done(); got != tc.done {
				t.Errorf("done() = %v, want %v", got, tc.done)
			}
			st := Derive(f)
			if st.Blocker.Code != tc.code {
				t.Fatalf("Blocker = %q, want %q (others %v)", st.Blocker.Code, tc.code, st.Others)
			}
			switch {
			case tc.next == "" && st.Next != nil:
				t.Errorf("Next = %+v, want nil", st.Next)
			case tc.next != "" && (st.Next == nil || st.Next.ID != tc.next || !st.Next.Enabled):
				t.Errorf("Next = %+v, want %s enabled", st.Next, tc.next)
			}
			if tc.openLeft > 0 && st.Blocker.Params["open"] != tc.openLeft {
				t.Errorf("params = %v, want open %d", st.Blocker.Params, tc.openLeft)
			}
		})
	}

	// While the executor works on the rest, the merged phase is running — done is
	// not in the ranking at all.
	f := finished()
	f.LandingState, f.CriteriaDone, f.InFlight, f.ExecutorInFlight = "merged", 1, true, true
	for _, c := range candidates(f) {
		if c.blocker.Code == CodeDone {
			t.Errorf("a merged phase with executable criteria open ranked done: %+v", candidates(f))
		}
	}
}

// TestDerive_VerifyFailed_FailDetailParams: a FAIL verdict whose verify_detail
// carries a verify.FailDetail suffix (phase 13 — "a failed verdict names the
// command that failed") surfaces failedCommand/exitCode/outputTail on the
// verify-failed blocker's params, and Checks.VerifyDetail shows only the
// human-readable reasons — never the encoded suffix.
func TestDerive_VerifyFailed_FailDetailParams(t *testing.T) {
	fd := verify.FailDetail{Command: "go test ./internal/plan/...", ExitCode: 1, OutputTail: "no packages to test"}
	stored := verify.EncodeFailDetail("the suite named a package that does not exist", fd)

	f := finished()
	f.VerifyFailed, f.VerifyVerdict, f.VerifyDetail = true, "fail", stored

	st := Derive(f)
	if st.Blocker.Code != CodeVerifyFailed {
		t.Fatalf("Blocker.Code = %q, want %q", st.Blocker.Code, CodeVerifyFailed)
	}
	if got := st.Blocker.Params["failedCommand"]; got != fd.Command {
		t.Errorf("params[failedCommand] = %v, want %q", got, fd.Command)
	}
	if got := st.Blocker.Params["exitCode"]; got != fd.ExitCode {
		t.Errorf("params[exitCode] = %v, want %d", got, fd.ExitCode)
	}
	if got := st.Blocker.Params["outputTail"]; got != fd.OutputTail {
		t.Errorf("params[outputTail] = %v, want %q", got, fd.OutputTail)
	}
	if got := st.Blocker.Params["detail"]; got != "the suite named a package that does not exist" {
		t.Errorf(`params[detail] = %v, want the plain reasons`, got)
	}
	if st.Checks.VerifyDetail != "the suite named a package that does not exist" {
		t.Errorf("Checks.VerifyDetail = %q, want the plain reasons, not the encoded suffix", st.Checks.VerifyDetail)
	}
}
