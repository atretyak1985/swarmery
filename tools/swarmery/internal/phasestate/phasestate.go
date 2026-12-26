// Package phasestate derives ONE answer per plan phase: the reason it is not
// moving (a single Blocker, the rest in Others), the one action that moves it
// (Next) and whether that action can be taken right now (Next.Enabled, with
// WaitingFor naming what it waits on when it cannot).
//
// Before this package five surfaces — the phase card, the diagnosis modal, the
// Review tab, the needs-you queue and the run endpoint's 409s — each decided on
// their own what blocks a phase, and the screens contradicted one another. The
// facts still come from where they always did (phasediag for blockers, the
// epic_phases row for landing and criteria, git for "already landed"); this
// package only ranks them and maps the winner onto an action, in Derive, which is
// pure so the ranking is a table test rather than a property of five handlers.
package phasestate

import (
	"slices"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Blocker codes, in priority order: Derive reports the FIRST that holds as the
// Blocker and every other one that holds in Others. A closed vocabulary — the
// UI renders these and the action routes are tested against them.
const (
	CodeRunning       = "running"
	CodeAccessMissing = "access-missing"
	CodeDecisionOpen  = "decision-open"
	CodeDeps          = "deps"
	CodeVerifyFailed  = "verify-failed"
	// CodeMergedBeforeVerdict: the change request merged while verification was
	// still running, never ran, or came back FAIL — so "done" would be a lie
	// about work nobody confirmed (bloomblum 12.12.2026). Ranks above
	// verify-failed and the landing-done codes: once this holds, the merge
	// already happened and none of those actions (retry, close, push) apply —
	// the only ways on are waiting for a running verification or opening a
	// follow-up phase for the criteria it left unconfirmed.
	CodeMergedBeforeVerdict = "merged-before-verdict"
	CodeBranchConflict      = "branch-conflict"
	CodeAlreadyLanded       = "already-landed"
	CodeNotPushed           = "not-pushed"
	CodePROpen              = "pr-open"
	CodeManualOpen          = "manual-open"
	CodeNotStarted          = "not-started"
	CodeDone                = "done"
	// CodeSkipped: the operator skipped the phase (`Status: Skipped`). It is
	// the only blocker and asks for nothing — reopen undoes it.
	CodeSkipped = "skipped"
)

// Action ids — what Next asks the operator to do.
const (
	ActionRun            = "run"
	ActionRetry          = "retry"
	ActionAnswerDecision = "answer-decision"
	// ActionRestoreAccess: an access-error stop listed what a human has to do
	// (Action.Needs); the operator does it and marks each need done — the last
	// mark answers the stop access-restored, and retry follows.
	ActionRestoreAccess = "restore-access"
	ActionPushPR        = "push-pr"
	// ActionReturnCI: the open change request's checks failed — return the phase
	// to its agent with what failed (land {action:"return", reason:"ci-failure"});
	// the agent fixes it on the same branch and the push updates the same PR.
	ActionReturnCI   = "return-ci"
	ActionOpenPR     = "open-pr"
	ActionMergePR    = "merge-pr"
	ActionClosePhase = "close-phase"
	// ActionLandedAs: the change request was closed unmerged and the run branch
	// is gone, so nothing can be pushed — the operator names the merged change
	// request that carried the work (POST …/close {changeRequest}).
	ActionLandedAs   = "landed-as"
	ActionManualTick = "manual-tick"
	// ActionCreateFollowUp: merged-before-verdict's one fix — POST …/follow-up
	// moves the criteria the merge left unconfirmed into a new phase that
	// depends on this one, and marks this phase done (superseded-by-follow-up)
	// so its own dependents release.
	ActionCreateFollowUp = "create-follow-up"
	ActionWait           = "wait"
)

// Wait codes — what a disabled action waits on.
const (
	// WaitExecutorRunning: the executor is working; nothing to do but wait.
	WaitExecutorRunning = "executor-running"
	// WaitSettling: the executor exited and the daemon is still tearing the run
	// down (doc return, review, verification, worktree removal). Every action
	// that would change what that teardown reads waits for it.
	WaitSettling = "settling"
	// WaitCIPending: the change request's checks have not finished.
	WaitCIPending = "ci-pending"
	// WaitStatusUnread: the change request's status was never read from the
	// host — nothing is known about its checks, and it may already be merged.
	// Distinct from ci-pending so the dashboard never claims checks are running
	// on a change request nobody has asked about yet.
	WaitStatusUnread = "status-unread"
	// WaitVerifyPending: a verification of this merged phase is running right
	// now — the merged-before-verdict blocker's own wait while the grade it is
	// missing is already on its way.
	WaitVerifyPending = "verify-pending"
)

// Option consequence codes (answer-decision): what an answer does to the stopped
// run's branch, judged by phasediag.AnswerContinuesBranch — the rule the run
// engine applies, so the button can say it before the operator answers.
const (
	ConsequenceKeepsBranch = "keeps-branch"
	ConsequenceDropsBranch = "drops-branch"
)

// Decision sources: the phase's own stop or review decision, or a plan decision
// the phase's doc declares it depends on (`**Depends on decisions:**`).
const (
	DecisionSourceStop   = "stop"
	DecisionSourceReview = "review"
	DecisionSourcePlan   = "plan"
)

// Landing states as stored in epic_phases.landing_state (landpoll's and the
// api's wire values). `ready` is derived by the api layer and never reaches here.
const (
	landingNone     = "none"
	landingPushed   = "pushed"
	landingPROpen   = "pr_open"
	landingMerged   = "merged"
	landingReturned = "returned"
)

// PhaseState is the one answer for one phase.
type PhaseState struct {
	Blocker Blocker `json:"blocker"`
	// Next is the action that moves the phase; nil ⇔ Blocker.Code is "done" or
	// "skipped".
	Next   *Action   `json:"next"`
	Others []Blocker `json:"others"`
	Story  Story     `json:"story"`
	Checks Checks    `json:"checks"`
}

// Blocker is one reason the phase is not moving. Params carries the data a
// surface needs to say it (a branch, a decision id, the dependencies); Since is
// when it started to hold, when known.
//
// Headline, HeadlineKey and Evidence are set only for CodeDecisionOpen and
// CodeAccessMissing (headline.go): a short operator-facing question templated
// from the decision's own facts — never a model call — and the chips backing
// it, in a fixed order (PR, commit, merge, file, check). HeadlineKey is the
// template's closed-vocabulary id, for an SPA that renders its own
// translation instead of the computed sentence.
type Blocker struct {
	Code        string         `json:"code"`
	Params      map[string]any `json:"params,omitempty"`
	Since       string         `json:"since,omitempty"`
	Headline    string         `json:"headline,omitempty"`
	HeadlineKey string         `json:"headlineKey,omitempty"`
	Evidence    []Evidence     `json:"evidence,omitempty"`
}

// Action is what the operator does next.
type Action struct {
	ID         string `json:"id"`
	Enabled    bool   `json:"enabled"`
	WaitingFor *Wait  `json:"waitingFor,omitempty"`
	// Href is where the action happens off the dashboard: the change request
	// (merge-pr) or a plan decision's planning turn (answer-decision).
	Href string `json:"href,omitempty"`
	// Options are the answers an answer-decision offers — and, on
	// restore-access, the agent's options for answering the stop otherwise.
	Options []Option `json:"options,omitempty"`
	// Needs are what a restore-access asks the operator to do, with whether
	// each is done.
	Needs []Need `json:"needs,omitempty"`
}

// Need is one thing an access-error stop says a human has to do
// (phaserun.AccessNeed), as the restore-access action shows it. Index is what
// the mark endpoint (POST …/decisions/{id}/needs/{index}) addresses.
type Need struct {
	Index int    `json:"index"`
	Kind  string `json:"kind"` // login | operator-check | external
	Label string `json:"label"`
	// Command is the login command the operator runs themself — the daemon
	// never executes it.
	Command string `json:"command,omitempty"`
	// Ref is an external need's change-request URL.
	Ref  string `json:"ref,omitempty"`
	Done bool   `json:"done"`
	// DoneBy is operator | provider once done.
	DoneBy string `json:"doneBy,omitempty"`
	// Note is what the operator saw (an operator-check).
	Note string `json:"note,omitempty"`
}

// Wait names what a disabled action waits on.
type Wait struct {
	Code string `json:"code"`
}

// Option is one answer of a decision.
type Option struct {
	ID string `json:"id"`
	// Label is the agent's own wording for a stop block's option; "" for the
	// daemon's guard and review options, which the UI labels itself.
	Label string `json:"label,omitempty"`
	// Consequence is a code (ConsequenceKeepsBranch | ConsequenceDropsBranch) on a
	// stop decision's options; "" where the answer does not touch a branch.
	Consequence string `json:"consequence,omitempty"`
	// NeedsPaths marks allow-add-to-scope on a decision that names no path the
	// allow could release: the answer must carry the operator's own `paths`.
	NeedsPaths bool `json:"needsPaths,omitempty"`
	// Recommended marks the one answer headline.go's rule table judges safe to
	// take without reading the agent's own explanation — set only where the
	// facts are unambiguous (Risks: a wrong guess misleads); false is a silent
	// "no opinion", not "this option is bad".
	Recommended bool `json:"recommended,omitempty"`
}

// Evidence is one piece of proof behind a decision's headline — a chip the
// decision card shows, linking to where the operator can confirm it
// themselves. Kind is one of the Evidence constants below.
type Evidence struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Href  string `json:"href,omitempty"`
}

// Evidence kinds, in the fixed order headline.go lists them.
const (
	EvidenceKindPR     = "pr"
	EvidenceKindCommit = "commit"
	EvidenceKindMerge  = "merge"
	EvidenceKindFile   = "file"
	EvidenceKindCheck  = "check"
)

// Story is what the last run did, for the phase's narrative.
type Story struct {
	RunOutcome string `json:"runOutcome"`
	// CriteriaBefore is nil when the run's baseline was never measured
	// (phasediag.Diagnosis.CriteriaBefore's NULL policy).
	CriteriaBefore *int                    `json:"criteriaBefore"`
	CriteriaAfter  int                     `json:"criteriaAfter"`
	CriteriaTotal  int                     `json:"criteriaTotal"`
	AgentMessage   *phasediag.AgentMessage `json:"agentMessage"`
	// GuardBlocks is how many attempts the phase guard refused during the run.
	GuardBlocks int `json:"guardBlocks"`
	// Runs is how many runs the phase has had.
	Runs int `json:"runs"`
}

// Checks are the graders' answers about the work.
type Checks struct {
	// VerifyVerdict is pass | fail | inconclusive, "" when never graded.
	VerifyVerdict string `json:"verifyVerdict"`
	VerifyDetail  string `json:"verifyDetail"`
	// ReviewVerdict is the newest phase review's pass | fail | inconclusive, ""
	// when the phase was never reviewed.
	ReviewVerdict string `json:"reviewVerdict"`
	// ReviewFindings counts the review findings no later round resolved.
	ReviewFindings int `json:"reviewFindings"`
	// VerifyAcceptedAt is when the operator accepted an inconclusive verdict
	// without a re-grade (POST …/verify/accept), "" when never accepted.
	VerifyAcceptedAt string `json:"verifyAcceptedAt,omitempty"`
	// VerifyAcceptReason is the operator's own reason text for that acceptance.
	VerifyAcceptReason string `json:"verifyAcceptReason,omitempty"`
}

// candidate is one blocker that holds, with the action it implies.
type candidate struct {
	blocker Blocker
	next    *Action
}

// Derive ranks the facts into one PhaseState. Pure: every input is in f.
//
// The ranking is the phase doc's table, read with three rules the table's
// one-line conditions leave implicit — each because a literal reading would
// shadow the real next step of a phase that is simply finished:
//
//   - deps, a plan decision's hold and branch-conflict only hold while the phase
//     still needs a run (executable criteria open). A dependency and a plan
//     decision gate a run's START, and a finished run's branch is the
//     deliverable, not a conflict: phasediag reports every unlanded run branch
//     with commits as branch-dirty.
//   - [MANUAL] criteria never gate a landing action (already-landed, not-pushed):
//     they are the hand checks that follow a merge, which is how the land flow
//     and landpoll's settle already treat them.
//   - already-landed holds only where close can finish — the same qualification
//     landpoll's settle applies (a finished run, no change request recorded,
//     landing none or pushed) — so the state never offers a close that would
//     delete the branch and then fail to settle.
func Derive(f Facts) PhaseState {
	if f.DocStatus == wsingest.DocStatusSkipped {
		// A skipped phase is settled by the operator's word: no run, landing
		// or decision is offered, and nothing else is reported beside it.
		return PhaseState{
			Blocker: Blocker{Code: CodeSkipped},
			Others:  []Blocker{},
			Story: Story{
				RunOutcome:     f.RunOutcome,
				CriteriaBefore: f.CriteriaBefore,
				CriteriaAfter:  f.CriteriaAfter,
				CriteriaTotal:  f.CriteriaTotal,
				AgentMessage:   f.AgentMessage,
				GuardBlocks:    f.GuardBlocks,
				Runs:           f.Runs,
			},
		}
	}
	found := candidates(f)
	if len(found) == 0 {
		// Unreachable while the counters agree (done holds for every phase
		// whose criteria are met); a phase whose counters disagree is offered
		// a run, the one action that re-measures it.
		found = []candidate{{blocker: Blocker{Code: CodeNotStarted}, next: &Action{ID: ActionRun, Enabled: true}}}
	}
	st := PhaseState{
		Blocker: found[0].blocker,
		Next:    found[0].next,
		Others:  []Blocker{},
		Story: Story{
			RunOutcome:     f.RunOutcome,
			CriteriaBefore: f.CriteriaBefore,
			CriteriaAfter:  f.CriteriaAfter,
			CriteriaTotal:  f.CriteriaTotal,
			AgentMessage:   f.AgentMessage,
			GuardBlocks:    f.GuardBlocks,
			Runs:           f.Runs,
		},
		Checks: Checks{
			VerifyVerdict:      f.VerifyVerdict,
			VerifyDetail:       verifyReasons(f.VerifyDetail),
			ReviewVerdict:      f.ReviewVerdict,
			ReviewFindings:     f.ReviewFindings,
			VerifyAcceptedAt:   f.VerifyAcceptedAt,
			VerifyAcceptReason: f.VerifyAcceptReason,
		},
	}
	for _, c := range found[1:] {
		// done is the absence of a blocker, never a second reason; and one
		// code is reported once.
		if c.blocker.Code == CodeDone || c.blocker.Code == st.Blocker.Code {
			continue
		}
		if slices.ContainsFunc(st.Others, func(b Blocker) bool { return b.Code == c.blocker.Code }) {
			continue
		}
		st.Others = append(st.Others, c.blocker)
	}
	if st.Next != nil && f.InFlight && !f.ExecutorInFlight && waitsForSettle(st.Next.ID) {
		st.Next.Enabled = false
		st.Next.WaitingFor = &Wait{Code: WaitSettling}
	}
	return st
}

// waitsForSettle reports whether an action changes what a run's teardown reads
// (the doc, the run branch, the landing) — the ones the daemon refuses while the
// run slot is held. Answering a decision does not wait (the answer is read by the
// NEXT run), and a merge happens on the host.
func waitsForSettle(id string) bool {
	switch id {
	case ActionRun, ActionRetry, ActionPushPR, ActionOpenPR, ActionClosePhase, ActionLandedAs, ActionManualTick, ActionReturnCI:
		return true
	}
	return false
}

// candidates lists every blocker that holds, in priority order.
func candidates(f Facts) []candidate {
	var out []candidate
	add := func(b Blocker, a *Action) { out = append(out, candidate{blocker: b, next: a}) }
	needsRun := f.needsRun()

	if f.ExecutorInFlight {
		add(Blocker{Code: CodeRunning, Since: f.RunStartedAt},
			&Action{ID: ActionWait, WaitingFor: &Wait{Code: WaitExecutorRunning}})
	}

	// A plan decision is a START gate (phasegate.HoldsForDecisions): it stops new
	// work being built on a guess and says nothing about finished work. The
	// phase's own stop or review decision is about this run's work, so it holds
	// whatever is open.
	// An access-error stop that listed what a human has to do is not a question
	// to answer but a list to work through: access-missing replaces the
	// decision-open of the same decision. Without needs it stays a decision.
	if d := f.Decision; d.accessMissing() {
		params := map[string]any{"decisionId": d.ID, "source": d.Source, "trigger": d.Trigger}
		if d.Question != "" {
			params["question"] = d.Question
		}
		open := 0
		for _, n := range d.Needs {
			if !n.Done {
				open++
			}
		}
		params["needsOpen"] = open
		text, key := headline(d)
		recommendOptions(f)
		add(Blocker{Code: CodeAccessMissing, Params: params, Since: d.Since, Headline: text, HeadlineKey: key, Evidence: evidence(f)},
			&Action{ID: ActionRestoreAccess, Enabled: true, Options: d.Options, Needs: d.Needs})
	} else if d != nil && (d.Source != DecisionSourcePlan || needsRun) {
		params := map[string]any{"decisionId": d.ID, "source": d.Source}
		if d.Trigger != "" {
			params["trigger"] = d.Trigger
		}
		if d.Question != "" {
			params["question"] = d.Question
		}
		text, key := headline(d)
		recommendOptions(f)
		add(Blocker{Code: CodeDecisionOpen, Params: params, Since: d.Since, Headline: text, HeadlineKey: key, Evidence: evidence(f)},
			&Action{ID: ActionAnswerDecision, Enabled: true, Href: d.Href, Options: d.Options})
	}

	if len(f.Deps) > 0 && needsRun {
		add(Blocker{Code: CodeDeps, Params: map[string]any{"deps": f.Deps}},
			&Action{ID: ActionWait})
	}

	// merged-before-verdict ranks above verify-failed and every landing-done
	// code: the merge already happened, so retry/close/push no longer apply —
	// the only ways on are waiting for a running grade or opening a follow-up
	// phase for the criteria it left unconfirmed.
	if mb, verdict := f.mergedBeforeVerdict(); mb {
		params := map[string]any{"verdict": verdict}
		if f.PRNumber > 0 {
			params["prNumber"] = f.PRNumber
		}
		next := &Action{ID: ActionCreateFollowUp, Enabled: true}
		if verdict == "pending" {
			next = &Action{ID: ActionWait, WaitingFor: &Wait{Code: WaitVerifyPending}}
		}
		add(Blocker{Code: CodeMergedBeforeVerdict, Params: params, Since: f.RunEndedAt}, next)
	}

	if f.VerifyFailed {
		params := map[string]any{}
		detail := f.VerifyDetail
		if reasons, fd, ok := verify.DecodeFailDetail(f.VerifyDetail); ok {
			detail = reasons
			params["failedCommand"] = fd.Command
			params["exitCode"] = fd.ExitCode
			params["outputTail"] = fd.OutputTail
		}
		if detail != "" {
			params["detail"] = detail
		}
		add(Blocker{Code: CodeVerifyFailed, Params: nilIfEmpty(params), Since: f.RunEndedAt},
			&Action{ID: ActionRetry, Enabled: true})
	}

	if (f.BranchDirty || f.BranchBlocksRetry) && needsRun && !f.landingIs(landingPROpen, landingMerged) {
		params := map[string]any{}
		if f.RunBranch != "" {
			params["branch"] = f.RunBranch
		}
		if f.BranchAhead > 0 {
			params["commitsAhead"] = f.BranchAhead
		}
		if f.BranchBase != "" {
			params["base"] = f.BranchBase
		}
		next := &Action{ID: ActionPushPR, Enabled: f.RunBranch != ""}
		// The branch does not stand in a retry's way when the retry continues on
		// it (an answered stop, the run's own worktree, a returned phase) or
		// reclaims it (an empty leftover).
		if f.BranchBlocksRetry || f.BranchContinues || f.landingIs(landingReturned) {
			next = &Action{ID: ActionRetry, Enabled: true}
		}
		add(Blocker{Code: CodeBranchConflict, Params: nilIfEmpty(params), Since: f.RunEndedAt}, next)
	}

	if f.closable() {
		// noChanges tells "this phase changed nothing, so no change request
		// can exist" from "the work landed by another road"; remoteBranch says
		// the close will delete the branch on origin as well.
		params := map[string]any{"branch": f.RunBranch}
		if f.BranchNoChanges {
			params["noChanges"] = true
		}
		if f.RemoteBranch {
			params["remoteBranch"] = true
		}
		add(Blocker{Code: CodeAlreadyLanded, Params: params, Since: f.RunEndedAt},
			&Action{ID: ActionClosePhase, Enabled: true})
	}

	if f.LandOpen > 0 && f.autoOpen() == 0 && f.landingIs(landingNone, landingPushed, landingReturned) {
		params := map[string]any{"landOpen": f.LandOpen}
		if f.RunBranch != "" {
			params["branch"] = f.RunBranch
		}
		// A branch that was pushed but whose change request was never opened
		// needs the second half of the land, not the first.
		next := &Action{ID: ActionPushPR, Enabled: f.RunBranch != ""}
		if f.landingIs(landingPushed) {
			params["landingState"] = landingPushed
			next = &Action{ID: ActionOpenPR, Enabled: f.RunBranch != ""}
		}
		add(Blocker{Code: CodeNotPushed, Params: params, Since: f.RunEndedAt}, next)
	}

	if f.landingIs(landingPROpen) {
		add(prOpen(f))
	}

	if f.ManualOpen > 0 && f.autoOpen() == 0 {
		add(Blocker{Code: CodeManualOpen, Params: map[string]any{"manualOpen": f.ManualOpen}, Since: f.RunEndedAt},
			&Action{ID: ActionManualTick, Enabled: true})
	}

	if needsRun && !f.ExecutorInFlight {
		params := map[string]any{}
		if open := f.autoOpen(); open > 0 {
			params["open"] = open
		}
		// A phase whose blocked run was answered continues on its own branch:
		// that is a retry of the stopped run (phasediag: "Retry continues on …"),
		// not a fresh run.
		next := &Action{ID: ActionRun, Enabled: true}
		if f.BranchContinues {
			next = &Action{ID: ActionRetry, Enabled: true}
		}
		add(Blocker{Code: CodeNotStarted, Params: nilIfEmpty(params)}, next)
	}

	if f.done() {
		add(Blocker{Code: CodeDone}, nil)
	}
	return out
}

// prOpen is the pr-open blocker and its action. The merge is enabled once the
// change request's checks are green — or when it has none, since a repo without
// CI would otherwise wait forever. Neither dead end leaves the operator without a
// move: failed checks offer return-ci (the agent fixes the branch, the push
// updates the same change request), and a change request closed without merging
// offers push-pr (push again and open a new one; params.state says closed), or
// landed-as once the run branch is gone and there is nothing left to push.
func prOpen(f Facts) (Blocker, *Action) {
	params := map[string]any{}
	if f.PRURL != "" {
		params["prUrl"] = f.PRURL
	}
	if f.PRNumber > 0 {
		params["prNumber"] = f.PRNumber
	}
	next := &Action{ID: ActionMergePR, Href: f.PRURL}
	st := f.PRStatus
	switch {
	case st == nil:
		next.WaitingFor = &Wait{Code: WaitStatusUnread}
	default:
		params["ci"] = st.CI
		if st.State != "" {
			params["state"] = st.State
		}
		if st.Review != "" && st.Review != repoprovider.ReviewNone {
			params["review"] = st.Review
		}
		switch {
		case st.State == repoprovider.StateClosed:
			// Closed without merging: the host will not reopen it on a push, so
			// the way on is a fresh push and a new change request.
			next = &Action{ID: ActionPushPR, Enabled: f.RunBranch != ""}
			if f.BranchGone && f.LandedAsRefusal() == "" {
				next = &Action{ID: ActionLandedAs, Enabled: true}
			}
		case st.CI == repoprovider.CISuccess || st.CI == repoprovider.CINone:
			next.Enabled = true
		case st.CI == repoprovider.CIFailure:
			next = &Action{ID: ActionReturnCI, Enabled: true, Href: f.PRURL}
		default:
			next.WaitingFor = &Wait{Code: WaitCIPending}
		}
	}
	return Blocker{Code: CodePROpen, Params: params}, next
}

func nilIfEmpty(m map[string]any) map[string]any {
	if len(m) == 0 {
		return nil
	}
	return m
}

// verifyReasons is f.VerifyDetail with any verify.FailDetail suffix
// (verify.EncodeFailDetail) stripped, so every surface that shows the
// verdict's reasons — Checks.VerifyDetail included — sees readable text; the
// structured failedCommand/exitCode/outputTail live only in the verify-failed
// blocker's own params (candidates, above).
func verifyReasons(detail string) string {
	return verify.VisibleDetail(detail)
}
