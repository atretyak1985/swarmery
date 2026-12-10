package phaserun

// The missing-verdict sweep: the net under the test-first check.
//
// A `**TDD:** on` phase holds its dependents until it carries a verdict
// (phasegate: "carries no verdict"). The check normally runs where a run ends
// (tddStage in runAndHandle) or on a rerun-check answer, and there are ways to
// fall between them: a daemon restart while the check runs (the run is already
// stamped `done`, nothing re-queues the check), a run that stopped and was then
// finished by the operator by hand (the check runs only at the end of a run that
// settles `done`), and a landed phase whose only re-check path was a decision
// that was never opened because there was no verdict to decide about.
//
// The invariant this file keeps: a TDD-on phase whose run is over and whose
// executor work is finished never sits without a verdict and without a check
// queued. It does not judge anything itself — every check goes through
// AdmitTDDRecheck, the same admission, check, stamp and follow-up a rerun-check
// answer gets — it only finds the phases nobody else will.

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// TDDSweepInterval is how often the daemon runs TDDSweep after its boot pass.
const TDDSweepInterval = 10 * time.Minute

// landingMerged is epic_phases.landing_state once the phase's change request
// merged (migration 0103).
const landingMerged = "merged"

// tddSweepCandidatesSQL is the cheap pre-filter: TDD on in the doc (the row's
// tdd_mode is what the doc says now, so a doc flipped to off drops out with no
// extra code), no verdict, no run in progress, a recorded run branch, no open
// decision of any kind on the phase, and no whole-plan run active on its plan.
// The live and doc facts (a held slot, the executable criteria) are checked per
// row afterwards; everything AdmitTDDRecheck refuses on its own stays there.
const tddSweepCandidatesSQL = `
SELECT e.id, e.doc_path
  FROM epic_phases e
 WHERE COALESCE(e.tdd_mode, 'off') = 'on'
   AND COALESCE(e.tdd_verdict, '') = ''
   AND COALESCE(e.run_state, '') <> 'running'
   AND COALESCE(e.run_branch, '') <> ''
   AND NOT EXISTS (SELECT 1 FROM phase_decisions d
                    WHERE d.phase_id = e.id AND d.status <> 'decided')
   AND NOT EXISTS (SELECT 1 FROM plan_runs r
                    WHERE r.workspace_task_id = e.workspace_task_id
                      AND r.run_state = 'running' AND r.mode <> 'orchestrate')
 ORDER BY e.id`

// TDDCheckEligible is the row-only answer to "may the test-first check be run
// on this phase now": TDD on, no verdict yet, a recorded run branch, not
// running. The phase JSON's canCheckTDD reads it (plus the live facts the
// endpoint adds: a held slot, a plan run), so the UI never re-derives the rule.
func TDDCheckEligible(tddMode, tddVerdict, runState, runBranch string) bool {
	return tddMode == TDDOn && tddVerdict == "" && runBranch != "" && runState != "running"
}

// TDDSweep finds every TDD-on phase whose run is over, whose executor work is
// finished and which carries no verdict, and starts the check on the first one
// AdmitTDDRecheck admits — at most one per call, so a backlog does not hold the
// daemon's one test slot (tddGate) for an hour; the next tick takes the next.
// The check runs through s.Go. A refusal is logged once per phase and refusal
// code and the phase is skipped; started lists the phase ids a check was
// started for. err is only a failure to read the candidates.
func (s *Service) TDDSweep(_ time.Time) (started []int64, err error) {
	type cand struct {
		id      int64
		docPath string
	}
	rows, err := s.DB.Query(tddSweepCandidatesSQL)
	if err != nil {
		return nil, fmt.Errorf("tdd sweep: candidates: %w", err)
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.docPath); err != nil {
			rows.Close()
			return nil, fmt.Errorf("tdd sweep: candidate row: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tdd sweep: candidates: %w", err)
	}

	for _, c := range cands {
		if s.Slots.IsActive(s.slotKey(c.id)) {
			continue // a run, a re-verification, a review or a check holds it
		}
		// "The executor's work is finished": every executable criterion ticked —
		// an open [LAND] / [MANUAL] is not the executor's. Read from the doc with
		// the same parser a run's settle uses, never a second one. A phase whose
		// doc cannot be read (an archived plan moved it) is left alone.
		cr, ok := criteriaInDoc(c.docPath)
		if !ok || cr.Total == 0 || len(cr.Unticked) > 0 {
			continue
		}
		start, _, err := s.AdmitTDDRecheck(c.id)
		if err != nil {
			var noSlot *runcore.NoSlotError
			if errors.As(err, &noSlot) {
				// The pool is full: nothing else could start this tick either.
				return started, nil
			}
			s.logSweepRefusal("tdd", c.id, err)
			continue
		}
		log.Printf("phaserun: tdd sweep: phase=%d carries no test-first verdict — running the check", c.id)
		s.spawn(start) // never s.Go directly: nil in production means a real `go`
		started = append(started, c.id)
		return started, nil
	}
	return started, nil
}

// logSweepRefusal logs a phase a sweep (kind "tdd" or "verify") could not act
// on, once per sweep, phase and reason: the sweeps run every ten minutes, and the
// same refusal every tick would bury the log.
func (s *Service) logSweepRefusal(kind string, phaseID int64, err error) {
	var ref *ReverifyRefusal
	code := err.Error()
	if errors.As(err, &ref) {
		code = ref.Code
	}
	key := fmt.Sprintf("%s/%d/%s", kind, phaseID, code)
	if _, seen := s.sweepRefused.LoadOrStore(key, struct{}{}); seen {
		return
	}
	if ref != nil {
		log.Printf("warning: phaserun: %s sweep: phase=%d not checked (%s): %s", kind, phaseID, ref.Code, ref.Msg)
		return
	}
	log.Printf("warning: phaserun: %s sweep: phase=%d not checked: %v", kind, phaseID, err)
}
