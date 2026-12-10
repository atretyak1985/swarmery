package phaserun

// The missing-grade sweep: the net under phase verification, beside the TDD
// sweep (tdd_sweep.go) and for the same reason.
//
// A phase that asked to be verified (`**Verify:** normal|strict`) holds its
// dependents until it carries a verdict (phasegate: "carries no verdict"). The
// grade normally runs in the settle defer of runAndHandle, AFTER the test-first
// check — so a daemon restart while that check (or anything before the grade)
// runs leaves a `done` run with no verification row at all. The startup heal
// (verify.HealStale + AdmitReverifyRequeued) re-queues only a verification that
// had STARTED; one that never started had nothing to heal, and once the phase
// landed and its run branch was deleted no path could grade it.
//
// The invariant this file keeps: a finished, verify-on phase whose executor work
// is done and whose settle never graded it gets graded by the daemon itself —
// ONCE per run (any verification_runs row since the run started, whatever its
// outcome, ends the sweep's interest; a further grade is the operator's "Verify
// again"), and only for runs that ended within VerifySweepMaxAge, so an old,
// forgotten phase is never graded on the daemon's own initiative. Every grade
// goes through AdmitReverify, the gate "Verify again" uses.

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// VerifySweepMaxAge bounds how far back the sweep looks: a run that ended
// earlier than this is left to the operator.
const VerifySweepMaxAge = 7 * 24 * time.Hour

// verifySweepCandidatesSQL is the cheap pre-filter: verify on, no verdict, not
// accepted, run done on a recorded branch and ended recently, the test-first
// check off or passed (the settle grades only after it), no verification of any
// outcome since the run started, no open decision and no whole-plan run active
// on its plan. The doc facts (executable criteria) and the live facts (a held
// slot, the branch) are checked per row afterwards.
const verifySweepCandidatesSQL = `
SELECT e.id, e.doc_path
  FROM epic_phases e
 WHERE COALESCE(e.verify_mode, '') IN ('normal', 'strict')
   AND COALESCE(e.verify_verdict, '') = ''
   AND COALESCE(e.verify_accepted_at, '') = ''
   AND e.run_state = 'done'
   AND COALESCE(e.run_branch, '') <> ''
   AND COALESCE(e.run_ended_at, '') >= ?
   AND (COALESCE(e.tdd_mode, 'off') <> 'on' OR COALESCE(e.tdd_verdict, '') = 'pass')
   AND NOT EXISTS (SELECT 1 FROM verification_runs v
                    WHERE v.target_key = 'phase:' || e.id
                      AND v.started_at >= COALESCE(e.run_started_at, ''))
   AND NOT EXISTS (SELECT 1 FROM phase_decisions d
                    WHERE d.phase_id = e.id AND d.status <> 'decided')
   AND NOT EXISTS (SELECT 1 FROM plan_runs r
                    WHERE r.workspace_task_id = e.workspace_task_id
                      AND r.run_state = 'running' AND r.mode <> 'orchestrate')
 ORDER BY e.id`

// VerifySweep grades the first finished, never-graded phase AdmitReverify
// admits — at most one per call, so a backlog never holds the verifier pool;
// the next tick takes the next. The grade runs through s.Go. A refusal is
// logged once per phase and code. started lists the phase ids a grade was
// started for; err is only a failure to read the candidates.
func (s *Service) VerifySweep(now time.Time) (started []int64, err error) {
	type cand struct {
		id      int64
		docPath string
	}
	since := now.Add(-VerifySweepMaxAge).UTC().Format(time.RFC3339)
	rows, err := s.DB.Query(verifySweepCandidatesSQL, since)
	if err != nil {
		return nil, fmt.Errorf("verify sweep: candidates: %w", err)
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.docPath); err != nil {
			rows.Close()
			return nil, fmt.Errorf("verify sweep: candidate row: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("verify sweep: candidates: %w", err)
	}

	for _, c := range cands {
		if s.Slots.IsActive(s.slotKey(c.id)) {
			continue
		}
		// The same "executor work finished" read the TDD sweep makes: every
		// executable criterion ticked in the doc ([LAND] / [MANUAL] are not the
		// executor's).
		cr, ok := criteriaInDoc(c.docPath)
		if !ok || cr.Total == 0 || len(cr.Unticked) > 0 {
			continue
		}
		start, err := s.AdmitReverify(c.id)
		if err != nil {
			var noSlot *runcore.NoSlotError
			if errors.As(err, &noSlot) {
				return started, nil
			}
			s.logSweepRefusal("verify", c.id, err)
			continue
		}
		log.Printf("phaserun: verify sweep: phase=%d was never graded — grading it now", c.id)
		s.spawn(start) // never s.Go directly: nil in production means a real `go`
		started = append(started, c.id)
		return started, nil
	}
	return started, nil
}
