package phaserun

// The daemon's own autopilot answers (plan 099, AD-9 and AD-10).
//
// An orchestrated plan run answers its phases' decisions through the autopilot
// endpoint (internal/api/autopilot.go), and only while it runs. A decision whose
// one sensible answer is "run the same judge again" does not need an
// orchestrator to see that, so on a plan whose autopilot switch is on the daemon
// answers it itself — the same pieces the operator's answer goes through
// (admission first, the answer second, then the start), the same audit row, and
// the same per-phase budget (AutopilotMaxAnswersPerPhase) the orchestrator's
// answers count against.
//
// What the daemon answers is narrower than what the policy lets the orchestrator
// answer: a test-first decision's rerun-check and a review decision's
// repeat-review, nothing else (daemonAnswerFor). Every answer that discards
// commits, waives a gate, widens a guard or picks among an agent's own options
// stays with the orchestrator, where the policy allows it, or with the operator.
// When no orchestrator is running for such a decision, the pass starts one for
// that phase, once per decision (autoresume.go).
//
// A phase that has used its answers gets no more from anyone: its open decision
// says so in its question, once (markBudgetSpent), and nothing else is opened.
//
// When the pass runs: on the daemon's sweep tick (cmd/swarmery, for decisions
// raised while the daemon was down or refused while their phase was busy), and
// right after a hand-over raises a decision (autopilotAnswerSoon). A hand-over
// happens inside the phase's slot — the run, the re-check or the repeated review
// that judged it still holds it — so that pass is deferred to the end of the
// flow holding the slot (fireAutopilotDue), after the flow's own follow-up has
// started: an answer admitted inside the slot would be refused as already
// running, and one admitted at the release would take the slot a queued re-check
// or fix round was about to take.

import (
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// autopilotDaemonOption is, per decision kind, the one option the daemon answers
// with on its own. A kind that is not here is never the daemon's.
var autopilotDaemonOption = map[string]string{
	AutopilotKindTDD:    TDDOptionRerun,
	AutopilotKindReview: ReviewOptionRepeat,
}

// daemonAnswerFor is the option the daemon answers decision d with on its own,
// given v, d as the autopilot sees it: rerun-check for a test-first decision that
// offers it, repeat-review for a review decision — each only where v allows it
// and AutopilotMayAnswer agrees, so the policy stays the one judge. ok=false
// leaves d to the orchestrator or the operator.
func daemonAnswerFor(v AutopilotView, d store.Decision) (option string, ok bool) {
	want, mine := autopilotDaemonOption[v.Kind]
	if !mine {
		return "", false
	}
	for _, o := range v.Options {
		if o.ID != want || !o.Allowed {
			continue
		}
		if may, _ := AutopilotMayAnswer(d, want); may {
			return want, true
		}
		return "", false
	}
	return "", false
}

// budgetSpentPrefix opens the question of an open decision on a phase whose
// autopilot answers are spent (AD-10).
func budgetSpentPrefix(used int) string {
	return fmt.Sprintf("Autopilot spent its %d answers on this phase — ", used)
}

// budgetSpentRe matches a budgetSpentPrefix of any count, so a count that moved
// replaces the old prefix instead of stacking a second one.
var budgetSpentRe = regexp.MustCompile(`^Autopilot spent its \d+ answers on this phase — `)

// AutopilotAnswerPass answers, as the daemon, every open phase decision of an
// autopilot-on, non-archived plan that daemonAnswerFor picks an option for —
// no orchestrated run is needed. Per decision: a phase whose answers are spent
// gets markBudgetSpent instead; the answer is admitted first and recorded second
// (the operator's endpoint's order), and a refused admission (a held slot, a
// plan run, a full pool) leaves the decision for a later pass. A decision only an
// orchestrator may answer gets one started (resumeOrchestrator). answered lists
// the D-n ids answered; err is only a failure to read the open decisions.
func (s *Service) AutopilotAnswerPass(now time.Time) (answered []string, err error) {
	ds, err := store.ListAutopilotOpenDecisions(s.DB)
	if err != nil {
		return nil, fmt.Errorf("autopilot answer pass: open decisions: %w", err)
	}
	for _, d := range ds {
		if d.PhaseID == nil || d.WorkspaceTaskID == nil {
			continue
		}
		phaseID := *d.PhaseID
		used, err := store.CountAutopilotAnswers(s.DB, phaseID)
		if err != nil {
			log.Printf("error: phaserun: autopilot: phase=%d answers unreadable: %v — %s left", phaseID, err, d.DecisionID)
			continue
		}
		if used >= AutopilotMaxAnswersPerPhase {
			s.markBudgetSpent(d, used)
			continue
		}
		option, ok := daemonAnswerFor(AutopilotViewOf(d), d)
		if !ok {
			// Not the daemon's to choose, but maybe an orchestrator's.
			s.resumeOrchestrator(d, now)
			continue
		}
		switch s.daemonAnswer(d, option, now) {
		case daemonAnswered:
			answered = append(answered, d.DecisionID)
		case daemonPoolFull:
			// Nothing else could be admitted this pass either.
			return answered, nil
		}
	}
	return answered, nil
}

// daemonOutcome is what one daemon answer came to.
type daemonOutcome int

const (
	// daemonLeft: not answered — refused, raced or failed; a later pass retries.
	daemonLeft daemonOutcome = iota
	daemonAnswered
	// daemonPoolFull: the resource pool had no slot for the judge.
	daemonPoolFull
)

// daemonAnswer answers decision d with option (rerun-check or repeat-review) as
// the daemon: the judge is admitted (the phase's slot taken), the budget counted
// again under that slot — no other answer to this phase can be admitted while it
// is held, so the count is exact — the answer recorded with an `autopilot:
// daemon: …` note (its D-n line in the doc and the row), the autopilot answer
// row written, and the judge started. A failed answer aborts the admission: the
// decision answered meanwhile by the orchestrator or the operator is the usual
// one, and their answer stands.
func (s *Service) daemonAnswer(d store.Decision, option string, now time.Time) daemonOutcome {
	phaseID, taskID := *d.PhaseID, *d.WorkspaceTaskID
	// The switch is re-read per answer, as the orchestrator's endpoint re-reads
	// it per POST: turning it off stops a pass already under way.
	if on, err := store.PlanAutopilotEnabled(s.DB, taskID); err != nil || !on {
		return daemonLeft
	}
	admit, record, what := s.AdmitTDDRecheck, AnswerTDDDecision, "the test-first check runs again on the run branch as it stands"
	if option == ReviewOptionRepeat {
		admit, record, what = s.AdmitRepeatReviewAbortable, AnswerReviewDecision, "the review runs again on the run branch as it stands"
	}
	start, abort, err := admit(phaseID)
	if err != nil {
		var noSlot *runcore.NoSlotError
		if errors.As(err, &noSlot) {
			return daemonPoolFull
		}
		var ref *ReverifyRefusal
		if errors.As(err, &ref) && ref.Code == ReverifyCodeAlreadyRunning {
			// The flow holding the slot runs the next pass when it ends.
			s.autopilotDue.Store(phaseID, struct{}{})
		}
		s.logAnswerRefusal(phaseID, d.DecisionID, option, err)
		return daemonLeft
	}
	used, err := store.CountAutopilotAnswers(s.DB, phaseID)
	if err != nil || used >= AutopilotMaxAnswersPerPhase {
		abort()
		if err != nil {
			log.Printf("error: phaserun: autopilot: phase=%d answers unreadable: %v — %s left", phaseID, err, d.DecisionID)
		} else {
			s.markBudgetSpent(d, used)
		}
		return daemonLeft
	}
	note := fmt.Sprintf("daemon: %s (answer %d of %d on this phase)", what, used+1, AutopilotMaxAnswersPerPhase)
	decided, err := record(s.DB, taskID, phaseID, d.DecisionID, GuardAnswer{Option: option, Note: AutopilotNotePrefix + note}, now)
	if err != nil {
		abort()
		switch {
		case errors.Is(err, ErrDecisionNotOpen):
			log.Printf("phaserun: autopilot: phase=%d %s was answered meanwhile — the daemon's %s is dropped", phaseID, d.DecisionID, option)
			return daemonLeft
		case errors.Is(err, ErrDecisionNotFound):
			log.Printf("phaserun: autopilot: phase=%d %s is no longer this phase's — the daemon's %s is dropped", phaseID, d.DecisionID, option)
			return daemonLeft
		}
		log.Printf("error: phaserun: autopilot: phase=%d %s could not be answered %s: %v", phaseID, d.DecisionID, option, err)
		return daemonLeft
	}
	if err := store.InsertAutopilotAnswer(s.DB, store.AutopilotAnswer{
		TaskID: taskID, PhaseID: phaseID, DecisionID: decided.DecisionID, Option: option, Note: note,
		CreatedAt: now.UTC().Format(time.RFC3339),
	}); err != nil {
		// The answer stands; only its audit row and its count toward the budget
		// are missing — as on the orchestrator's path.
		log.Printf("error: phaserun: autopilot: phase=%d answer to %s not recorded: %v", phaseID, decided.DecisionID, err)
	}
	log.Printf("phaserun: autopilot: phase=%d %s answered %s by the daemon (%d of %d)", phaseID, decided.DecisionID, option, used+1, AutopilotMaxAnswersPerPhase)
	s.notify(taskID)
	s.spawn(start)
	return daemonAnswered
}

// markBudgetSpent opens decision d's question with budgetSpentPrefix(used), once:
// a question that already starts with it is left alone, and a prefix of another
// count is replaced. Nothing else is opened — the decision is the operator's,
// and it says why. A decision answered meanwhile is not touched.
func (s *Service) markBudgetSpent(d store.Decision, used int) {
	prefix := budgetSpentPrefix(used)
	if strings.HasPrefix(d.Question, prefix) {
		return
	}
	ok, err := store.UpdateDecisionQuestion(s.DB, d.ID, prefix+budgetSpentRe.ReplaceAllString(d.Question, ""))
	if err != nil {
		log.Printf("error: phaserun: autopilot: phase=%d %s: the spent budget could not be written on its question: %v",
			phaseIDOf(d.PhaseID), d.DecisionID, err)
		return
	}
	if !ok {
		return
	}
	log.Printf("phaserun: autopilot: phase=%d spent its %d answers — %s is the operator's", phaseIDOf(d.PhaseID), used, d.DecisionID)
	if d.WorkspaceTaskID != nil {
		s.notify(*d.WorkspaceTaskID)
	}
}

// logAnswerRefusal logs an admission that refused a daemon answer, once per
// phase and refusal code (the sweeps' key set): the pass runs every tick.
func (s *Service) logAnswerRefusal(phaseID int64, decisionID, option string, err error) {
	var ref *ReverifyRefusal
	code := err.Error()
	if errors.As(err, &ref) {
		code = ref.Code
	}
	if _, seen := s.sweepRefused.LoadOrStore(fmt.Sprintf("autopilot/%d/%s", phaseID, code), struct{}{}); seen {
		return
	}
	log.Printf("phaserun: autopilot: phase=%d %s not answered %s yet: %v", phaseID, decisionID, option, err)
}

// autopilotAnswerSoon asks for an answer pass for the decision phaseID's
// hand-over just raised on plan taskID: nothing when the plan's autopilot is
// off, the pass at once when the phase's slot is free, and otherwise at the end
// of the flow that holds it (fireAutopilotDue).
func (s *Service) autopilotAnswerSoon(taskID, phaseID int64) {
	on, err := store.PlanAutopilotEnabled(s.DB, taskID)
	if err != nil {
		log.Printf("error: phaserun: autopilot: plan=%d switch unreadable: %v — the sweep answers instead", taskID, err)
		return
	}
	if !on {
		return
	}
	if s.Slots != nil && s.Slots.IsActive(s.slotKey(phaseID)) {
		s.autopilotDue.Store(phaseID, struct{}{})
		return
	}
	s.spawn(s.autopilotPass)
}

// fireAutopilotDue runs the answer pass a decision raised inside phaseID's slot
// asked for. Called where a flow that held the slot ends, after it released the
// slot and started its own follow-up.
func (s *Service) fireAutopilotDue(phaseID int64) {
	if _, due := s.autopilotDue.LoadAndDelete(phaseID); due {
		s.spawn(s.autopilotPass)
	}
}

// autopilotPass is AutopilotAnswerPass for a spawned caller.
func (s *Service) autopilotPass() {
	if _, err := s.AutopilotAnswerPass(s.clock()); err != nil {
		log.Printf("error: phaserun: %v", err)
	}
}
