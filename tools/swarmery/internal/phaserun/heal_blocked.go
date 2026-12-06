package phaserun

import (
	"database/sql"
	"log"
	"strings"
)

// Healing a stale `blocked` (decision D-7, SC-7). run_state is stamped once, when
// the run ends; what resolves a block usually happens AFTER that — the operator
// ticks the [LAND] criteria the land action closes, merges the branch, or ticks
// the last criterion by hand. Nothing ever moved the phase off `blocked` again,
// so the board kept 72 phases "blocked" whose every criterion was ticked or whose
// branch was merged. The scanner heals them: no migration, one UPDATE.
//
// Only the CURRENT state moves. phase_actuals keeps the run's own `blocked`, so
// the history the learning loop measures stays honest.

// healResolvedSuffix is appended to the run_error of a healed phase, so the card
// still says why the run stopped AND that it no longer matters.
const healResolvedSuffix = "resolved after the run"

// resolvedBlockedWhere selects a stale block: the run ended blocked, and since
// then either its branch was merged or every criterion of its doc was ticked.
// checkboxes_* are the doc-derived counts wsingest re-scans.
const resolvedBlockedWhere = `run_state = 'blocked'
	AND (landing_state = 'merged'
	     OR (checkboxes_total > 0 AND checkboxes_done >= checkboxes_total))`

// HealResolvedBlocked moves every resolved `blocked` phase (resolvedBlockedWhere)
// to `done`, scoped to one plan when taskID > 0. A phase whose run still holds
// its slot (inFlight; nil ⇒ none) is left alone: its teardown — guard, stop
// decision, review, verify — is still deciding about that `blocked`. The healed
// row's run_error keeps its reason with healResolvedSuffix appended, and its
// run_blocked_fingerprint is cleared (a non-blocked row never carries one, the
// same invariant stamp keeps). Returns how many rows moved.
func HealResolvedBlocked(db *sql.DB, taskID int64, inFlight func(phaseID int64) bool) (int64, error) {
	q := `SELECT id FROM epic_phases WHERE ` + resolvedBlockedWhere
	var args []any
	if taskID > 0 {
		q += ` AND workspace_task_id = ?`
		args = append(args, taskID)
	}
	rows, err := db.Query(q, args...)
	if err != nil {
		return 0, err
	}
	var ids []any
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		if inFlight != nil && inFlight(id) {
			continue
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	// The WHERE is re-checked in the UPDATE: a run started between the SELECT and
	// here has moved its row to `running`, and must not be stamped `done`.
	res, err := db.Exec(`UPDATE epic_phases
		   SET run_state = 'done',
		       run_error = CASE WHEN run_error IS NULL OR run_error = ''
		                        THEN '`+healResolvedSuffix+`'
		                        ELSE run_error || ' · `+healResolvedSuffix+`' END,
		       run_blocked_fingerprint = NULL
		 WHERE `+resolvedBlockedWhere+`
		   AND id IN (?`+strings.Repeat(",?", len(ids)-1)+`)`, ids...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return n, err
}

// HealResolvedBlocked is the service's heal: HealResolvedBlocked with this
// service's run slots as the in-flight test. taskID 0 heals every plan. Logs the
// count it moved; best-effort — a failure is logged, never returned, because
// both callers (the boot heal and the plan scan) must carry on regardless.
func (s *Service) HealResolvedBlocked(taskID int64) int64 {
	var inFlight func(int64) bool
	if s.Slots != nil {
		inFlight = s.InFlight
	}
	n, err := HealResolvedBlocked(s.DB, taskID, inFlight)
	if err != nil {
		log.Printf("warning: phaserun: heal resolved blocked phases (task %d): %v", taskID, err)
		return 0
	}
	if n > 0 {
		log.Printf("swarmery phaserun: healed %d resolved blocked phase(s) to done (task %d; 0 = all)", n, taskID)
	}
	return n
}
