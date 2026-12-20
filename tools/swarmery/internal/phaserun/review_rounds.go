package phaserun

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The bound on automatic review rounds (D42) and the hand-over to the operator.
//
// A review cycle is: round 1 after the run; on FAIL, ONE fix re-run and round 2
// after it. That is all the daemon does on its own. A review that is incomplete
// (D20) at any round, or still failing after round 2, ends the cycle: the
// daemon opens a decision (source `review`, options repeat-review /
// accept-as-is) and review_fix_round is parked at maxAutoReviewRounds, so
// nothing automatic follows. A third review is only ever the operator's — the
// repeat-review answer, AdmitRepeatReview.

// maxAutoReviewRounds is how many reviews the daemon runs on its own per cycle.
const maxAutoReviewRounds = 2

// Review decision vocabulary — the decision row's source and its two options.
const (
	ReviewDecisionSource = "review"
	ReviewOptionRepeat   = "repeat-review"
	ReviewOptionAccept   = "accept-as-is"
)

// ReviewDecision is the operator decision a review cycle hands over.
type ReviewDecision struct {
	PhaseID         int64
	WorkspaceTaskID int64
	DocPath         string
	// Round is the review round that ended the cycle.
	Round int
	// Reason is why: an incomplete review's reason (incompleteReason) or "the
	// review still fails after round N".
	Reason string
	// Cause is HandoverSpec, HandoverExecutor or HandoverIncomplete.
	Cause   string
	Source  string   // ReviewDecisionSource
	Options []string // ReviewOptionRepeat, ReviewOptionAccept
}

// ReviewDecider records a ReviewDecision as an open operator decision. The
// daemon's own is raiseReviewDecision (a source='review' phase_decisions row the
// needs-you queue lists as kind phase_decision); the interface is the seam a
// test replaces it through.
type ReviewDecider interface {
	OpenReviewDecision(ReviewDecision) error
}

// reviewQuestion is the review decision's question.
func reviewQuestion(d ReviewDecision) string {
	q := fmt.Sprintf("Review round %d did not settle: %s. Repeat the review or accept it as is?", d.Round, d.Reason)
	if containsString(d.Options, QualityOptionRaise) {
		q += " " + raiseQualityQuestion
	}
	return q
}

// raiseReviewDecision writes (or refreshes) the phase's open review decision —
// one per phase, continuing the plan's D-n sequence (store.UpsertReviewDecision).
func (s *Service) raiseReviewDecision(d ReviewDecision) error {
	row, created, err := store.UpsertReviewDecision(s.DB, d.WorkspaceTaskID, d.PhaseID, reviewQuestion(d), d.Options, s.ts())
	if err != nil {
		return err
	}
	verb := "refreshed"
	if created {
		verb = "raised"
	}
	log.Printf("phaserun: phase=%d review decision %s %s: %s", d.PhaseID, row.DecisionID, verb, row.Question)
	s.notify(d.WorkspaceTaskID)
	// Under autopilot the daemon may answer it (repeat-review) without a tick.
	s.autopilotAnswerSoon(d.WorkspaceTaskID, d.PhaseID)
	return nil
}

// Why a review cycle was handed over (review_handovers.cause, migration 0145).
const (
	// HandoverSpec: every finding of the FAIL is type spec — the phase doc itself
	// is wrong, and a fix round cannot repair a doc.
	HandoverSpec = "spec"
	// HandoverExecutor: the FAIL still stands after the automatic rounds (or a
	// repeat review the operator asked for), with at least one code finding.
	HandoverExecutor = "executor"
	// HandoverIncomplete: the review itself was incomplete (D20).
	HandoverIncomplete = "incomplete"
)

// HandoverSpecReason is the decision reason of an all-spec FAIL handed over
// before any fix round.
const HandoverSpecReason = "the review says the phase doc itself is wrong (spec)"

// handOverReview ends the phase's review cycle: no more automatic rounds, the
// cause recorded (recordHandover), and the decision opened for the operator.
func (s *Service) handOverReview(phaseID int64, info phaseInfo, round int, reason, cause string) {
	s.setReviewFixRound(phaseID, maxAutoReviewRounds)
	s.recordHandover(phaseID, info.WorkspaceTaskID, round, cause, reason)
	d := ReviewDecision{
		PhaseID: phaseID, WorkspaceTaskID: info.WorkspaceTaskID, DocPath: info.DocPath,
		Round: round, Reason: reason, Cause: cause, Source: ReviewDecisionSource,
		Options: []string{ReviewOptionRepeat, ReviewOptionAccept},
	}
	// The code still fails after the automatic round, below strict: the operator
	// may also raise the phase (raise_quality.go). Not for a spec or an
	// incomplete hand-over — a stricter run repairs neither a doc nor a reviewer.
	if cause == HandoverExecutor && s.offersRaiseQuality(phaseID) {
		d.Options = append(d.Options, QualityOptionRaise)
	}
	open := s.raiseReviewDecision
	if s.ReviewDecisions != nil {
		open = s.ReviewDecisions.OpenReviewDecision
	}
	if err := open(d); err != nil {
		log.Printf("error: phaserun: phase=%d review decision (round %d) could not be opened: %v", phaseID, round, err)
	}
}

// recordHandover writes the review_handovers row the per-cause counts read
// (GET /api/reviews/handovers). Best-effort: a lost row must not stop the
// handover, so a failure is logged.
func (s *Service) recordHandover(phaseID, taskID int64, round int, cause, reason string) {
	if _, err := s.DB.Exec(`INSERT INTO review_handovers (workspace_task_id, phase_id, round, cause, reason, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, taskID, phaseID, round, cause, reason, s.ts()); err != nil {
		log.Printf("error: phaserun: phase=%d record review handover (%s): %v", phaseID, cause, err)
	}
}

// qualityAtLeast reports whether the phase's stamped effective quality level
// (epic_phases.quality_level, resolved at run start) is at least min. An
// unreadable stamp reads as off: no gate tightens on a value it cannot see.
func (s *Service) qualityAtLeast(phaseID int64, min quality.Level) bool {
	var level string
	if err := s.DB.QueryRow(`SELECT quality_level FROM epic_phases WHERE id = ?`, phaseID).Scan(&level); err != nil {
		log.Printf("warning: phaserun: phase=%d quality level unreadable: %v — read as off", phaseID, err)
		return false
	}
	return quality.AtLeast(quality.Level(level), min)
}

// Repeat-review refusal codes, beside the reverify ones the shared admission
// (admitOnRunBranch) answers with.
const (
	ReviewCodeOff      = "review-off"
	ReviewCodeNotWired = "reviewer-not-attached"
)

var opRepeatReview = runBranchOp{gerund: "repeating the review", participle: "reviewed again", noun: "review", again: "repeat the review"}

// AdmitRepeatReview is the repeat-review answer: one more review of the phase's
// run branch as it stands, outside any run. It counts as manual — it never
// starts a fix re-run and never uses the round-2 brief — and its outcome is
// handled like any round's: a PASS closes the cycle (and, being a complete
// round, lifts the doc's hold), a FAIL or an incomplete review hands over again.
//
// Admission mirrors AdmitReverify: refusals are *ReverifyRefusal; on success the
// phase's run slot is held and start runs the review on a checkout of the run
// branch, then releases both.
func (s *Service) AdmitRepeatReview(phaseID int64) (start func(), err error) {
	start, _, err = s.AdmitRepeatReviewAbortable(phaseID)
	return start, err
}

// AdmitRepeatReviewAbortable is AdmitRepeatReview with the way back: abort
// releases what admission holds (the slot, the branch claim, a checkout it cut)
// without reviewing — for a caller that admits first and may then fail to record
// the answer that asked for the review. Call exactly one of start and abort.
func (s *Service) AdmitRepeatReviewAbortable(phaseID int64) (start, abort func(), err error) {
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case info.ReviewMode != wsingest.ReviewOn:
		return nil, nil, refuseReverify(http.StatusUnprocessableEntity, ReviewCodeOff,
			"this phase does not ask to be reviewed (its doc has no **Review:** on line)")
	case info.RunBranch == "":
		return nil, nil, refuseReverify(http.StatusUnprocessableEntity, ReverifyCodeNoRunBranch,
			"the phase has no recorded run branch to review")
	case info.RunState == "running":
		return nil, nil, refuseReverify(http.StatusConflict, ReverifyCodeAlreadyRunning,
			"a run is already active for this phase")
	case s.Review == nil:
		return nil, nil, refuseReverify(http.StatusServiceUnavailable, ReviewCodeNotWired,
			"the phase reviewer is not attached")
	}
	if busy, err := s.planRunActive(info.WorkspaceTaskID); err != nil {
		return nil, nil, err
	} else if busy {
		return nil, nil, refuseReverify(http.StatusConflict, ReverifyCodePlanRunning,
			"a plan run is active for this plan — wait for it or cancel it before repeating the review")
	}
	review, abortReview, err := s.admitOnRunBranchAbortable(phaseID, info, opRepeatReview, func(acq worktree.Acquired) {
		// AcquireExisting reports the branch TIP as the start point; the review's
		// diff needs the run's recorded one (as reverifyBody's does).
		acq.StartPoint = info.RunStartPoint
		fixRound, runUUID := s.reviewState(phaseID)
		s.reviewCycle(phaseID, s.branchDocOf(info, acq.Path), acq, fixRound, runUUID, true, GuardResult{})
		s.notify(info.WorkspaceTaskID)
	})
	if err != nil {
		return nil, nil, err
	}
	// A hand-over this review raised under autopilot is answered once the slot
	// is released.
	return func() {
		review()
		s.fireAutopilotDue(phaseID)
	}, abortReview, nil
}

// Review decision answers, as recorded on the row and in the doc's `## Decisions`.
const (
	ReviewAnswerRepeat = "repeat the review"
	ReviewAnswerAccept = "accept as is"
)

// ValidReviewOption reports whether option is one a review decision offers.
func ValidReviewOption(option string) bool {
	option = strings.TrimSpace(option)
	return option == ReviewOptionRepeat || option == ReviewOptionAccept
}

// AnswerReviewDecision records the operator's answer to a review decision of
// phase phaseID: the `- **D-n** (review) — … → …` line under the phase doc's
// `## Decisions`, then the row stamped decided. accept-as-is is what lifts the
// review-incomplete hold (phasegate reads the latest review decision);
// repeat-review only records the answer — the caller runs the review it asked
// for (AdmitRepeatReviewAbortable), admitted BEFORE this call so a refused
// review leaves the decision open. The doc is written before the row, as in
// AnswerGuardDecision. Errors: ErrDecisionNotFound, ErrDecisionNotOpen,
// ErrDecisionBadOption.
func AnswerReviewDecision(db *sql.DB, taskID, phaseID int64, decisionID string, ans GuardAnswer, now time.Time) (store.Decision, error) {
	answerMu.Lock()
	defer answerMu.Unlock()
	d, err := store.GetTaskDecision(db, taskID, decisionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (d.PhaseID == nil || *d.PhaseID != phaseID)) {
		return store.Decision{}, ErrDecisionNotFound
	}
	if err != nil {
		return store.Decision{}, err
	}
	if d.Source != store.DecisionSourceReview || d.Status != store.DecisionUndecided {
		return store.Decision{}, ErrDecisionNotOpen
	}
	ans.Option = strings.TrimSpace(ans.Option)
	if !ValidReviewOption(ans.Option) {
		return store.Decision{}, fmt.Errorf("%w %q (want %s or %s)", ErrDecisionBadOption, ans.Option, ReviewOptionRepeat, ReviewOptionAccept)
	}
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ? AND workspace_task_id = ?`, phaseID, taskID).
		Scan(&docPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Decision{}, ErrDecisionNotFound
		}
		return store.Decision{}, err
	}
	answer := ReviewAnswerRepeat
	if ans.Option == ReviewOptionAccept {
		answer = ReviewAnswerAccept
	}
	if note := strings.Join(strings.Fields(ans.Note), " "); note != "" {
		answer += " — " + note
	}
	if err := rewriteDecisionDoc(db, phaseID, docPath, func(body string) (string, error) {
		return wsingest.AppendPhaseDecision(body,
			wsingest.FormatPhaseDecisionLine(d.Seq, store.DecisionSourceReview, d.Question, answer)), nil
	}); err != nil {
		return store.Decision{}, err
	}
	ok, err := store.DecideDecision(db, d.ID, answer, now.UTC().Format(time.RFC3339))
	if err != nil {
		return store.Decision{}, err
	}
	if !ok {
		return store.Decision{}, ErrDecisionNotOpen
	}
	return store.GetDecision(db, d.ID)
}
