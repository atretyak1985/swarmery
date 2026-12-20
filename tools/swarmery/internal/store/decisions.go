package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Decision vocabulary — the closed sets migration 0122 CHECKs.
const (
	DecisionSourceInterview = "interview"
	DecisionSourceStop      = "stop"
	DecisionSourceReview    = "review"

	DecisionCostCheap     = "cheap"
	DecisionCostExpensive = "expensive"

	DecisionDecided     = "decided"
	DecisionUndecided   = "undecided"
	DecisionRecommended = "recommended"
)

// Decision is one phase_decisions row (migration 0122): an interview question,
// a stop trigger or a review outcome, named `D-n` within its plan.
type Decision struct {
	ID                int64    `json:"id"`
	WorkspaceTaskID   *int64   `json:"workspaceTaskId"`
	PlanningSessionID *int64   `json:"planningSessionId"`
	DecisionID        string   `json:"decisionId"` // "D-3"
	Seq               int      `json:"seq"`        // 3
	Source            string   `json:"source"`
	QuestionID        string   `json:"questionId"`
	Question          string   `json:"question"`
	Cost              string   `json:"cost"`
	CostReason        string   `json:"costReason"`
	Status            string   `json:"status"`
	Answer            string   `json:"answer"`
	OptionIDs         []string `json:"optionIds"`
	PhaseID           *int64   `json:"phaseId"`
	CreatedAt         string   `json:"createdAt"`
	DecidedAt         *string  `json:"decidedAt"`
	// GuardJSON is the guard check a stop decision is about (migration 0124,
	// phaserun.GuardResult); "{}" for every other decision.
	GuardJSON string `json:"-"`
}

// DecisionID renders the `D-n` id of a sequence number.
func DecisionID(seq int) string { return fmt.Sprintf("D-%d", seq) }

// HoldsWork reports whether this decision blocks a phase that depends on it:
// undecided AND expensive to change. A cheap undecided decision never holds —
// guessing it wrong costs less than waiting.
func (d Decision) HoldsWork() bool {
	return d.Status == DecisionUndecided && d.Cost == DecisionCostExpensive
}

// UndecidedStatus is the status an UNANSWERED question gets from its cost: a
// cheap one is taken at the planner's recommended option, an expensive one waits.
func UndecidedStatus(cost string) string {
	if cost == DecisionCostExpensive {
		return DecisionUndecided
	}
	return DecisionRecommended
}

const decisionCols = `id, workspace_task_id, planning_session_id, decision_id, seq, source,
	question_id, question, cost, cost_reason, status, answer, option_ids_json, phase_id,
	created_at, decided_at, guard_json`

func scanDecision(scan func(...any) error) (Decision, error) {
	var (
		d                 Decision
		task, sess, phase sql.NullInt64
		optJSON           string
		decidedAt         sql.NullString
	)
	if err := scan(&d.ID, &task, &sess, &d.DecisionID, &d.Seq, &d.Source,
		&d.QuestionID, &d.Question, &d.Cost, &d.CostReason, &d.Status, &d.Answer,
		&optJSON, &phase, &d.CreatedAt, &decidedAt, &d.GuardJSON); err != nil {
		return Decision{}, err
	}
	if task.Valid {
		d.WorkspaceTaskID = &task.Int64
	}
	if sess.Valid {
		d.PlanningSessionID = &sess.Int64
	}
	if phase.Valid {
		d.PhaseID = &phase.Int64
	}
	if decidedAt.Valid {
		d.DecidedAt = &decidedAt.String
	}
	if json.Unmarshal([]byte(optJSON), &d.OptionIDs) != nil || d.OptionIDs == nil {
		d.OptionIDs = []string{}
	}
	return d, nil
}

func queryDecisions(q Querier, where string, args ...any) ([]Decision, error) {
	rows, err := q.Query(`SELECT `+decisionCols+` FROM phase_decisions WHERE `+where+` ORDER BY seq, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Decision{}
	for rows.Next() {
		d, err := scanDecision(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListTaskDecisions returns a plan's decisions in D-n order.
func ListTaskDecisions(q Querier, workspaceTaskID int64) ([]Decision, error) {
	return queryDecisions(q, `workspace_task_id = ?`, workspaceTaskID)
}

// ListSessionDecisions returns the decisions PROCEED recorded for one planning
// session, adopted onto a task or not.
func ListSessionDecisions(q Querier, planningSessionID int64) ([]Decision, error) {
	return queryDecisions(q, `planning_session_id = ?`, planningSessionID)
}

// UpsertSessionDecision writes one interview decision keyed by
// (planning_session_id, decision_id) — PROCEED's write, and idempotent so a
// second PROCEED (a retried PHASE B) rewrites the same rows instead of adding.
func UpsertSessionDecision(q Querier, d Decision) error {
	if d.PlanningSessionID == nil {
		return errors.New("store: session decision without a planning session id")
	}
	opt, err := json.Marshal(nonNilStrings(d.OptionIDs))
	if err != nil {
		return err
	}
	_, err = q.Exec(`
		INSERT INTO phase_decisions
			(planning_session_id, decision_id, seq, source, question_id, question,
			 cost, cost_reason, status, answer, option_ids_json, created_at, decided_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(planning_session_id, decision_id) DO UPDATE SET
			seq = excluded.seq, source = excluded.source,
			question_id = excluded.question_id, question = excluded.question,
			cost = excluded.cost, cost_reason = excluded.cost_reason,
			status = excluded.status, answer = excluded.answer,
			option_ids_json = excluded.option_ids_json, decided_at = excluded.decided_at`,
		*d.PlanningSessionID, d.DecisionID, d.Seq, orDefault(d.Source, DecisionSourceInterview),
		d.QuestionID, d.Question, orDefault(d.Cost, DecisionCostCheap), d.CostReason,
		d.Status, d.Answer, string(opt), d.CreatedAt, d.DecidedAt)
	return err
}

// SetSessionDecisionCost flips the cost of one recorded interview decision and
// re-derives the status of an unanswered one (cheap → recommended, expensive →
// undecided; an answered decision stays decided). Returns the updated row, or
// (nil, nil) when PROCEED has not recorded that decision yet.
func SetSessionDecisionCost(q Querier, planningSessionID int64, decisionID, cost, reason string) (*Decision, error) {
	cost = strings.TrimSpace(cost)
	if cost != DecisionCostCheap && cost != DecisionCostExpensive {
		return nil, fmt.Errorf("store: unknown decision cost %q", cost)
	}
	if _, err := q.Exec(`
		UPDATE phase_decisions
		   SET cost = ?,
		       cost_reason = CASE WHEN ? <> '' THEN ? ELSE cost_reason END,
		       status = CASE WHEN status = 'decided' THEN 'decided'
		                     WHEN ? = 'expensive' THEN 'undecided' ELSE 'recommended' END
		 WHERE planning_session_id = ? AND decision_id = ?`,
		cost, reason, reason, cost, planningSessionID, decisionID); err != nil {
		return nil, err
	}
	d, err := scanDecision(q.QueryRow(`SELECT `+decisionCols+` FROM phase_decisions
		WHERE planning_session_id = ? AND decision_id = ?`, planningSessionID, decisionID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

// UpsertStopDecision records the open stop decision of one phase: while the
// phase already has an UNDECIDED stop decision, that row is refreshed (question,
// options, guard_json) instead of a second one being minted — a re-run that hits
// the same guard asks the same question once. Otherwise a new row continues the
// task's D-n sequence (MAX(seq)+1), undecided and expensive. Returns the row and
// whether it was created.
func UpsertStopDecision(q Querier, taskID, phaseID int64, question string, optionIDs []string, guardJSON, now string) (Decision, bool, error) {
	return upsertPhaseDecision(q, DecisionSourceStop, notTDDDecision, taskID, phaseID, question, optionIDs, guardJSON, now)
}

// DecisionTDDMarker is what tells a test-first decision apart from every other
// stop-source decision: the key at the head of its guard_json, exactly as
// encoding/json writes it. A source of its own would be the obvious shape, but
// phase_decisions.source carries a CHECK over a closed set (migration 0122) and
// SQLite cannot widen a CHECK without rebuilding the table — the skip decision
// (`"skip":true`) set the precedent of a marker instead.
const DecisionTDDMarker = `"tdd":true`

// DecisionDocConflictMarker tells a doc-conflict decision (phaserun/doc_conflict.go:
// a copy-back that could not merge the executor's doc with edits made to the
// workspace doc during the run) apart from the other stop-source decisions, on
// the same reasoning as DecisionTDDMarker.
const DecisionDocConflictMarker = `"docConflict":true`

// The kinds of the stop source, as SQL predicates over guard_json: a test-first
// decision, a doc-conflict decision, and the rest (guard decisions and
// agent-declared stops), which refresh only each other.
const (
	isTDDDecision         = ` AND guard_json LIKE '%"tdd":true%'`
	isDocConflictDecision = ` AND guard_json LIKE '%"docConflict":true%'`
	notTDDDecision        = ` AND COALESCE(guard_json, '') NOT LIKE '%"tdd":true%' AND COALESCE(guard_json, '') NOT LIKE '%"docConflict":true%'`
)

// IsDocConflictDecision reports whether d is a doc-conflict decision.
func IsDocConflictDecision(d Decision) bool {
	return d.Source == DecisionSourceStop && strings.Contains(d.GuardJSON, DecisionDocConflictMarker)
}

// UpsertDocConflictDecision records the open doc-conflict decision of one phase:
// the run's copy-back found the workspace doc and the executor's copy changed in
// the same section, wrote nothing, and asks the operator to take the run's text
// or keep the workspace's. guardJSON must carry DecisionDocConflictMarker. Same
// refresh-or-mint rule as UpsertStopDecision, over its own kind: a later
// conflicting copy-back of the run refreshes it; a guard or stop decision never
// does.
func UpsertDocConflictDecision(q Querier, taskID, phaseID int64, question string, optionIDs []string, guardJSON, now string) (Decision, bool, error) {
	if !strings.Contains(guardJSON, DecisionDocConflictMarker) {
		return Decision{}, false, fmt.Errorf("store: a doc-conflict decision's guard_json must carry %s", DecisionDocConflictMarker)
	}
	return upsertPhaseDecision(q, DecisionSourceStop, isDocConflictDecision, taskID, phaseID, question, optionIDs, guardJSON, now)
}

// IsTDDDecision reports whether d is a test-first decision.
func IsTDDDecision(d Decision) bool {
	return d.Source == DecisionSourceStop && strings.Contains(d.GuardJSON, DecisionTDDMarker)
}

// UpsertTDDDecision records the open test-first decision of one phase
// (phaserun/tdd_rounds.go): the deterministic check failed in a way no further
// commit can change, or its automatic fix rounds are spent, and the operator
// decides between relaunch, accept and tdd-off. guardJSON must carry
// DecisionTDDMarker.
//
// Same refresh-or-mint rule as UpsertStopDecision, but over its OWN half of the
// stop source: a guard decision and a test-first decision on one phase are two
// questions, and neither refreshes the other.
func UpsertTDDDecision(q Querier, taskID, phaseID int64, question string, optionIDs []string, guardJSON, now string) (Decision, bool, error) {
	if !strings.Contains(guardJSON, DecisionTDDMarker) {
		return Decision{}, false, fmt.Errorf("store: a test-first decision's guard_json must carry %s", DecisionTDDMarker)
	}
	return upsertPhaseDecision(q, DecisionSourceStop, isTDDDecision, taskID, phaseID, question, optionIDs, guardJSON, now)
}

// LatestTDDDecision returns the newest test-first decision of a phase, open or
// answered; ok is false when the phase never had one.
func LatestTDDDecision(q Querier, taskID, phaseID int64) (d Decision, ok bool, err error) {
	ds, err := queryDecisions(q, `workspace_task_id = ? AND phase_id = ? AND source = ?`+isTDDDecision,
		taskID, phaseID, DecisionSourceStop)
	if err != nil || len(ds) == 0 {
		return Decision{}, false, err
	}
	return ds[len(ds)-1], true, nil
}

// UpsertReviewDecision records the open review decision of one phase (source
// 'review', verify-not-trust phase 9): a review cycle that could not settle on its
// own — an incomplete review, or one still failing after its automatic rounds —
// asks the operator to repeat the review or accept it as is. Same refresh-or-mint
// rule as UpsertStopDecision: one open review decision per phase.
func UpsertReviewDecision(q Querier, taskID, phaseID int64, question string, optionIDs []string, now string) (Decision, bool, error) {
	return upsertPhaseDecision(q, DecisionSourceReview, "", taskID, phaseID, question, optionIDs, "{}", now)
}

// upsertPhaseDecision is the shared body of the per-phase decisions (stop,
// review): refresh the phase's open decision of that source, else mint the next
// D-n, undecided and expensive.
//
// half narrows which open decision counts as "this one" — "" for a source with
// a single kind, or one of the stop source's two predicates.
func upsertPhaseDecision(q Querier, source, half string, taskID, phaseID int64, question string, optionIDs []string, guardJSON, now string) (Decision, bool, error) {
	opt, err := json.Marshal(nonNilStrings(optionIDs))
	if err != nil {
		return Decision{}, false, err
	}
	if strings.TrimSpace(guardJSON) == "" {
		guardJSON = "{}"
	}
	open, err := queryDecisions(q, `workspace_task_id = ? AND phase_id = ? AND source = ? AND status = ?`+half,
		taskID, phaseID, source, DecisionUndecided)
	if err != nil {
		return Decision{}, false, err
	}
	if len(open) > 0 {
		d := open[len(open)-1]
		if _, err := q.Exec(`UPDATE phase_decisions SET question = ?, option_ids_json = ?, guard_json = ? WHERE id = ?`,
			question, string(opt), guardJSON, d.ID); err != nil {
			return Decision{}, false, err
		}
		got, err := GetDecision(q, d.ID)
		return got, false, err
	}
	var seq int
	if err := q.QueryRow(`SELECT COALESCE(MAX(seq), 0) + 1 FROM phase_decisions WHERE workspace_task_id = ?`,
		taskID).Scan(&seq); err != nil {
		return Decision{}, false, err
	}
	res, err := q.Exec(`
		INSERT INTO phase_decisions
			(workspace_task_id, decision_id, seq, source, question, cost, status,
			 option_ids_json, phase_id, created_at, guard_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		taskID, DecisionID(seq), seq, source, question, DecisionCostExpensive,
		DecisionUndecided, string(opt), phaseID, now, guardJSON)
	if err != nil {
		return Decision{}, false, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Decision{}, false, err
	}
	got, err := GetDecision(q, id)
	return got, true, err
}

// InsertAutoDecision records a decision the DAEMON took on its own for one
// phase — the run's auto-[LAND] pass (phaserun/autoland.go, decision D-4): a new
// row continuing the task's D-n sequence (MAX(seq)+1), source 'stop' (the
// closed set migration 0122 CHECKs has no 'auto'; the doc line says `(auto:
// land)`), cheap to change and ALREADY decided with answer — it never holds a
// phase and never waits for the operator, who reverts it from the Criteria tab.
func InsertAutoDecision(q Querier, taskID, phaseID int64, question, answer, now string) (Decision, error) {
	return InsertDecidedDecision(q, taskID, phaseID, question, answer, "{}", now)
}

// InsertDecidedDecision is InsertAutoDecision with the row's guard_json: an
// operator action recorded as an already-decided D-n of the phase (source
// 'stop', cheap) — the skip of a phase and its reopen (phaserun/skip.go) mark
// themselves `{"skip":true,…}` so phasegate.SkipReleasedSQL can find them.
func InsertDecidedDecision(q Querier, taskID, phaseID int64, question, answer, guardJSON, now string) (Decision, error) {
	if strings.TrimSpace(guardJSON) == "" {
		guardJSON = "{}"
	}
	var seq int
	if err := q.QueryRow(`SELECT COALESCE(MAX(seq), 0) + 1 FROM phase_decisions WHERE workspace_task_id = ?`,
		taskID).Scan(&seq); err != nil {
		return Decision{}, err
	}
	res, err := q.Exec(`
		INSERT INTO phase_decisions
			(workspace_task_id, decision_id, seq, source, question, cost, status,
			 answer, option_ids_json, phase_id, created_at, decided_at, guard_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, '[]', ?, ?, ?, ?)`,
		taskID, DecisionID(seq), seq, DecisionSourceStop, question, DecisionCostCheap,
		DecisionDecided, answer, phaseID, now, now, guardJSON)
	if err != nil {
		return Decision{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Decision{}, err
	}
	return GetDecision(q, id)
}

// DeleteDecision removes one phase_decisions row by its primary key: the undo
// of InsertAutoDecision when the doc write it was minted for failed, so no D-n
// exists that the doc never names.
func DeleteDecision(q Querier, id int64) error {
	_, err := q.Exec(`DELETE FROM phase_decisions WHERE id = ?`, id)
	return err
}

// GetDecision reads one phase_decisions row by its primary key.
func GetDecision(q Querier, id int64) (Decision, error) {
	return scanDecision(q.QueryRow(`SELECT `+decisionCols+` FROM phase_decisions WHERE id = ?`, id).Scan)
}

// GetTaskDecision reads a plan's decision by its `D-n`; sql.ErrNoRows when the
// plan has none of that id.
func GetTaskDecision(q Querier, taskID int64, decisionID string) (Decision, error) {
	return scanDecision(q.QueryRow(`SELECT `+decisionCols+` FROM phase_decisions
		WHERE workspace_task_id = ? AND decision_id = ?`, taskID, decisionID).Scan)
}

// UpdateDecisionQuestion rewrites the question of an undecided decision. It
// reports false when the row was no longer undecided: an answered decision's
// question is what its D-n line recorded, and stays.
func UpdateDecisionQuestion(q Querier, id int64, question string) (bool, error) {
	res, err := q.Exec(`UPDATE phase_decisions SET question = ? WHERE id = ? AND status = ?`,
		question, id, DecisionUndecided)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// DecideDecision stamps an undecided decision decided with answer. It reports
// false when the row was no longer undecided (someone answered first).
func DecideDecision(q Querier, id int64, answer, now string) (bool, error) {
	res, err := q.Exec(`UPDATE phase_decisions SET status = ?, answer = ?, decided_at = ?
		WHERE id = ? AND status = ?`, DecisionDecided, answer, now, id, DecisionUndecided)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
