package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// maxDecisionNoteLen bounds the operator's free-text note on an answer.
const maxDecisionNoteLen = 2000

// maxAllowPaths bounds the operator's own allow entries on one answer.
const maxAllowPaths = 32

// codeAllowNeedsPaths: allow-add-to-scope on a decision that named no path to
// open, sent without `paths` (400) — the allow would open nothing.
const codeAllowNeedsPaths = "allow-needs-paths"

// answerPhaseDecision — POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}
// {option: "allow-add-to-scope"|"reject", note?, rerun?, paths?}. requireLocalOrigin.
//
// paths: on allow-add-to-scope for a decision that names no releasable path,
// the operator's own `allow:` entries (globs allowed, each under one of the
// doc's protected globs); without them 400 code allow-needs-paths.
//
// rerun (D-1, "answer and rerun"): once the answer is recorded, the phase's
// state is derived again and, when its next action is run or retry, the run is
// started through the Run button's gates. The body is then {decision, rerun:
// {started, sessionUuid?, code?, message?}} — code not-needed when the answer
// left no run to make (a hand-over leaves the phase to be pushed), or the run
// endpoint's refusal code (no-free-run-slot, low_quota, …). The decision is
// decided either way. Without rerun the body is the bare decided row.
//
// Answers a review decision (source 'review', verify-not-trust phase 9) with
// {option: "repeat-review"|"accept-as-is"}: repeat-review admits one more review
// of the run branch FIRST (a refusal answers with its code and leaves the
// decision open), then records the answer and starts the review in the
// background; accept-as-is records it and lifts the review-incomplete hold. Both
// append `- **D-n** (review) — … → …` to the phase doc (phaserun.AnswerReviewDecision).
//
// Answers a guard decision (a phase's open decision, shown on the phase): appends
// `- **D-n** (stop) — … → …` to the phase doc's `## Decisions` and, for
// allow-add-to-scope, the decision's paths to the guard block's `allow:` list so
// the next run may edit them; then stamps the row decided (phaserun.AnswerGuardDecision).
//
// Answers an agent-declared stop (verify-not-trust phase 10, the item's
// `trigger` is set) with {option: <one of the stop's option ids>, note?} or
// {option: "other", note: <the operator's text>}: appends
// `- **D-n** (stop: <trigger>) — <reason> → <option id | other: text>` and, for a
// protected-path stop answered allow-add-to-scope, the paths to `allow:`. A
// criterion-impossible stop also takes the daemon's {option: "hand-over"} (its
// criteria become [MANUAL] in place) and {option: "split-off"} (they move into a
// new phase at the end of the plan that depends on this one).
//
// Answers a test-first decision (a stop-source row marked `"tdd":true`) with
// {option: "relaunch"|"accept"|"tdd-off"} — see answerTDDDecision.
//
// Answers a doc-conflict decision (a stop-source row marked `"docConflict":true`:
// the run's copy-back and an edit made to the workspace doc during the run
// changed the same section) with {option: "take-run"|"keep-workspace", note?}:
// take-run writes the run's returned text over the workspace doc, keep-workspace
// keeps the doc and applies the returned copy's ticks where labels match; both
// append `- **D-n** (stop: doc-conflict) — … → … — answered by the operator`
// (phaserun.AnswerDocConflictDecision).
//
// 200 the decided row; 400 a bad body, an unknown option, or a hand-over /
// split-off with nothing left to act on; 404 an unknown phase or decision; 409 a
// decision already answered (or not a guard decision), or — code phase-running —
// a phase whose executor is still running: it edits its own doc. A run that is
// past its executor (settled; review/verify still in flight) accepts answers.
func (h *Handler) answerPhaseDecision(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	taskID, _ := strconv.ParseInt(r.PathValue("taskId"), 10, 64) // validated by parsePhaseRunParams
	decisionID := strings.TrimSpace(r.PathValue("decisionId"))
	var body decisionAnswerBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "body must be {option, note?, rerun?, paths?}")
		return
	}
	h.answerDecision(w, taskID, phaseID, decisionID, body, nil)
}

// decisionAnswerBody is an answer to a phase decision, as POSTed.
type decisionAnswerBody struct {
	Option string   `json:"option"`
	Note   string   `json:"note"`
	Rerun  bool     `json:"rerun"`
	Paths  []string `json:"paths"`
}

// answerDecision records body as the answer to one phase decision and writes the
// response — answerPhaseDecision's whole contract past its parsing. decided,
// when set, is called once with the row as decided, before any rerun starts;
// it is not called for an answer that was refused.
func (h *Handler) answerDecision(w http.ResponseWriter, taskID, phaseID int64, decisionID string, body decisionAnswerBody, decided func(store.Decision)) {
	if len(body.Paths) > maxAllowPaths {
		writeClientErr(w, http.StatusBadRequest, "too many paths")
		return
	}
	if len(body.Note) > maxDecisionNoteLen {
		writeClientErr(w, http.StatusBadRequest, "note is too long")
		return
	}
	// Only the EXECUTOR blocks an answer: it edits its lent copy of the doc, and
	// its copy-back would overwrite the D-n line. Once it has handed the doc back,
	// the review/verify stages still hold the run slot for minutes, and refusing
	// then locked the operator out of the very decision the run raised
	// (2026-12-04); the daemon's own doc writes are serialized by the doc lock.
	// Coded phase-running so a client tells it apart from an already-answered
	// decision — it matters most for hand-over and split-off, which rewrite the
	// very doc (and plan) the executor holds.
	if phaserunSvc != nil && phaserunSvc.ExecutorInFlight(phaseID) {
		writeConflict(w, codePhaseRunning, "the phase is running — answer once its run has finished")
		return
	}
	ans := phaserun.GuardAnswer{Option: body.Option, Note: body.Note, Paths: body.Paths}
	var (
		d   store.Decision
		err error
	)
	existing, gerr := store.GetTaskDecision(h.DB, taskID, decisionID)
	if gerr == nil && strings.TrimSpace(body.Option) == phaserun.QualityOptionRaise &&
		(existing.Source == store.DecisionSourceReview || store.IsTDDDecision(existing)) {
		var written bool
		d, written, err = h.answerRaiseQuality(w, taskID, phaseID, existing, ans)
		if written {
			return // refused before anything was recorded
		}
	} else if gerr == nil && existing.Source == store.DecisionSourceReview {
		var written bool
		d, written, err = h.answerReviewDecision(w, taskID, phaseID, decisionID, ans)
		if written {
			return // a refused repeat review, already answered
		}
	} else if gerr == nil && store.IsTDDDecision(existing) {
		var written bool
		d, written, err = h.answerTDDDecision(w, taskID, phaseID, decisionID, ans)
		if written {
			return // a relaunch with no phase runner to carry it out
		}
	} else if gerr == nil && store.IsDocConflictDecision(existing) {
		d, err = phaserun.AnswerDocConflictDecision(h.DB, taskID, phaseID, decisionID, ans, time.Now())
	} else {
		d, err = phaserun.AnswerGuardDecision(h.DB, taskID, phaseID, decisionID, ans, time.Now())
	}
	switch {
	case errors.Is(err, phaserun.ErrAllowNeedsPaths):
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": codeAllowNeedsPaths})
		return
	case errors.Is(err, phaserun.ErrDecisionBadOption):
		writeClientErr(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, phaserun.ErrDecisionNotFound):
		writeClientErr(w, http.StatusNotFound, "decision not found")
		return
	case errors.Is(err, phaserun.ErrDecisionNotOpen):
		writeClientErr(w, http.StatusConflict, "the decision is already answered")
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	if decided != nil {
		decided(d)
	}
	publishPlanUpdated(taskID)
	if !body.Rerun {
		writeJSON(w, d, nil)
		return
	}
	rerun := h.rerunAfterAnswer(phaseID)
	if rerun.Started {
		publishPlanUpdated(taskID)
	}
	writeJSON(w, decisionAnswerWithRerun{Decision: d, Rerun: rerun}, nil)
}

// Rerun codes the answer itself produces; a refused start carries the run
// endpoint's own code instead (phaseStartRefusal: no-free-run-slot, low_quota, …).
const (
	// codeRerunNotNeeded: the phase's next action after the answer is not a run —
	// a hand-over leaves it to be pushed, a split-off may leave it done.
	codeRerunNotNeeded = "not-needed"
	// codeRerunNotAttached: no phase-run service, so nothing can be started.
	codeRerunNotAttached = "not-attached"
	// codeRerunStateUnreadable: the phase's state could not be derived, so the
	// daemon cannot tell whether a run is the next step.
	codeRerunStateUnreadable = "state-unreadable"
)

// decisionAnswerWithRerun is the answer's body when the operator asked to rerun
// (D-1 "Відповісти й перезапустити"): the decided row plus what the rerun did.
// Without rerun the body stays the bare decided row it always was.
type decisionAnswerWithRerun struct {
	Decision store.Decision `json:"decision"`
	Rerun    rerunResult    `json:"rerun"`
}

// rerunResult is what an answer's rerun did: started with the run's session, or
// not, with a code and a sentence saying why. A refusal never undoes the answer.
type rerunResult struct {
	Started     bool   `json:"started"`
	SessionUUID string `json:"sessionUuid,omitempty"`
	Code        string `json:"code,omitempty"`
	Message     string `json:"message,omitempty"`
}

// rerunAfterAnswer starts the phase's run once its decision is answered — only
// when the state the answer left names a run or a retry as the next step, and
// through the same gates as the Run button (StartWith, force false: the answer
// rewrote the doc, so blocked-unchanged lifts on its own).
func (h *Handler) rerunAfterAnswer(phaseID int64) rerunResult {
	svc := phaserunSvc
	if svc == nil {
		return rerunResult{Code: codeRerunNotAttached, Message: "phase runs are not attached — the answer is recorded, run the phase by hand"}
	}
	f, _, err := h.phaseFacts(phaseID)
	if err != nil {
		return rerunResult{Code: codeRerunStateUnreadable, Message: "the answer is recorded, but the phase's state could not be read: " + err.Error()}
	}
	// The answer rewrote the doc a moment ago (a hand-over marks criteria
	// [MANUAL], a split-off moves them out) and the row's counts are re-ingested
	// only later: count them from the doc itself, as the start gates do.
	if b, rerr := os.ReadFile(f.DocPath); rerr == nil {
		c := wsingest.CountCriteria(string(b))
		f.CriteriaTotal, f.CriteriaDone, f.LandOpen, f.ManualOpen = c.Total, c.Done, c.LandOpen, c.ManualOpen
	}
	st := phasestate.Derive(f)
	if st.Next == nil || (st.Next.ID != phasestate.ActionRun && st.Next.ID != phasestate.ActionRetry) {
		msg := "the answer leaves nothing to run"
		if st.Next != nil {
			msg = "the answer leaves the phase at " + st.Blocker.Code + " — its next step is " + st.Next.ID + ", not a run"
		}
		return rerunResult{Code: codeRerunNotNeeded, Message: msg}
	}
	uuid, err := svc.StartWith(phaseID, phaserun.StartOptions{})
	if err != nil {
		code, msg := phaseStartRefusal(err)
		return rerunResult{Code: code, Message: msg}
	}
	return rerunResult{Started: true, SessionUUID: uuid}
}

// answerTDDDecision answers one test-first decision ({option:
// "relaunch"|"accept"|"tdd-off"|"rerun-check"}). rerun-check (an `error`
// decision's) re-runs the check alone — no executor session. accept and tdd-off are the answer and nothing
// else. relaunch is the answer and then the reset it authorises
// (phaserun.RelaunchTDD: the run branch is discarded and the phase started
// fresh) — so without a phase runner it is refused BEFORE anything is recorded
// (503, written=true), leaving the decision open: an answered relaunch nobody
// carries out would hold the phase with no question left to answer.
//
// While the run's review or verify stage still holds the branch a relaunch is
// refused the same way (409 phase-running).
//
// A relaunch whose start is refused after the answer (no free slot, a quota
// gate) is logged and the answer stands; the reset has happened, and the next
// start of the phase is the clean run.
func (h *Handler) answerTDDDecision(w http.ResponseWriter, taskID, phaseID int64, decisionID string, ans phaserun.GuardAnswer) (d store.Decision, written bool, err error) {
	if !phaserun.ValidTDDOption(ans.Option) {
		return store.Decision{}, false, phaserun.ErrDecisionBadOption
	}
	relaunch := strings.TrimSpace(ans.Option) == phaserun.TDDOptionRelaunch
	svc := phaserunSvc
	if relaunch && svc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs are not attached — the phase cannot be relaunched")
		return store.Decision{}, true, nil
	}
	// The run's later stages (review, verify) still hold its slot and its
	// branch: a relaunch answered now could not discard the branch, and the
	// answer would stand with nothing carried out.
	if relaunch && svc.InFlight(phaseID) {
		writeConflict(w, codePhaseRunning, "the phase's run is still finishing — answer relaunch once it has")
		return store.Decision{}, true, nil
	}
	// rerun-check: the check alone, once more, on the run branch as it stands.
	// Admitted BEFORE the answer is recorded, as repeat-review is: a refusal
	// (no run branch, a run in flight, no runner) leaves the decision open.
	var start, abort func()
	if strings.TrimSpace(ans.Option) == phaserun.TDDOptionRerun {
		if svc == nil {
			writeClientErr(w, http.StatusServiceUnavailable, "phase runs are not attached — the test-first check cannot be re-run")
			return store.Decision{}, true, nil
		}
		var aerr error
		start, abort, aerr = svc.AdmitTDDRecheck(phaseID)
		if aerr != nil {
			writeReverifyRefusal(w, aerr)
			return store.Decision{}, true, nil
		}
	}
	d, err = phaserun.AnswerTDDDecision(h.DB, taskID, phaseID, decisionID, ans, time.Now())
	if err != nil {
		if abort != nil {
			abort()
		}
		return store.Decision{}, false, err
	}
	if start != nil {
		go start()
	}
	if relaunch {
		if _, rerr := svc.RelaunchTDD(phaseID); rerr != nil {
			log.Printf("warning: epics: phase=%d relaunch after %s did not start: %v", phaseID, d.DecisionID, rerr)
		}
	}
	return d, false, nil
}

// answerRaiseQuality answers a review or test-first decision with
// {option: "raise-quality"} (proportional quality gates, phase 6): the doc's
// `**Quality:**` row becomes `strict — operator, D-n` with the D-n line
// (phaserun.AnswerRaiseQuality), then the phase is relaunched from a clean branch
// (phaserun.RelaunchRaised — the test-first relaunch's reset). Like relaunch, it
// discards the run's commits, so it is refused BEFORE anything is recorded —
// written=true, the decision left open — without a phase runner (503) or while
// the run's review or verify stage still holds the branch (409 phase-running).
// A decision that does not offer it answers 400 (ErrDecisionBadOption).
//
// A relaunch whose start is refused after the answer is logged and the answer
// stands: the reset has happened, and the next start of the phase is the clean
// strict run.
func (h *Handler) answerRaiseQuality(w http.ResponseWriter, taskID, phaseID int64, existing store.Decision, ans phaserun.GuardAnswer) (d store.Decision, written bool, err error) {
	if existing.PhaseID == nil || *existing.PhaseID != phaseID {
		return store.Decision{}, false, phaserun.ErrDecisionNotFound
	}
	if existing.Status != store.DecisionUndecided {
		return store.Decision{}, false, phaserun.ErrDecisionNotOpen
	}
	if !phaserun.DecisionOffersRaise(existing) {
		return store.Decision{}, false, fmt.Errorf("%w %q: this decision does not offer it", phaserun.ErrDecisionBadOption, ans.Option)
	}
	svc := phaserunSvc
	if svc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs are not attached — the phase cannot be relaunched")
		return store.Decision{}, true, nil
	}
	if svc.InFlight(phaseID) {
		writeConflict(w, codePhaseRunning, "the phase's run is still finishing — answer raise-quality once it has")
		return store.Decision{}, true, nil
	}
	d, err = phaserun.AnswerRaiseQuality(h.DB, taskID, phaseID, existing.DecisionID, ans, time.Now())
	if err != nil {
		return store.Decision{}, false, err
	}
	if _, rerr := svc.RelaunchRaised(phaseID); rerr != nil {
		log.Printf("warning: epics: phase=%d strict relaunch after %s did not start: %v", phaseID, d.DecisionID, rerr)
	}
	return d, false, nil
}

// answerReviewDecision answers one review decision. For repeat-review the review
// is admitted before the answer is recorded: a refusal (no run branch, a run in
// flight, the reviewer not attached, …) is written here as the refusal it is —
// written=true — leaving the decision open to be answered again.
func (h *Handler) answerReviewDecision(w http.ResponseWriter, taskID, phaseID int64, decisionID string, ans phaserun.GuardAnswer) (d store.Decision, written bool, err error) {
	if !phaserun.ValidReviewOption(ans.Option) {
		return store.Decision{}, false, phaserun.ErrDecisionBadOption
	}
	var start, abort func()
	if strings.TrimSpace(ans.Option) == phaserun.ReviewOptionRepeat {
		if phaserunSvc == nil {
			writeClientErr(w, http.StatusServiceUnavailable, "phase runs are not attached — the review cannot be repeated")
			return store.Decision{}, true, nil
		}
		var err error
		start, abort, err = phaserunSvc.AdmitRepeatReviewAbortable(phaseID)
		if err != nil {
			writeReverifyRefusal(w, err)
			return store.Decision{}, true, nil
		}
	}
	d, err = phaserun.AnswerReviewDecision(h.DB, taskID, phaseID, decisionID, ans, time.Now())
	if err != nil {
		if abort != nil {
			abort()
		}
		return store.Decision{}, false, err
	}
	if start != nil {
		go start()
	}
	return d, false, nil
}
