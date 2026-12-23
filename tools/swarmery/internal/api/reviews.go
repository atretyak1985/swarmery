package api

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
)

// The review stage's read and acknowledge surface (phase_reviews, migration 0106).
// The phase review stage (internal/phaserun/review.go) writes scope='phase' rows,
// and the plan branch review (internal/phaserun/plan_review.go) writes
// scope='plan' rows, and the plan's live check (internal/phaserun/live_check.go)
// scope='live' rows with screenshots. These endpoints only read them and stamp
// acked_at.
//
//	GET  /api/reviews?scope=plan&unacked=1[&taskId=N][&limit=N]   newest first
//	POST /api/reviews/{id}/ack                                    requireLocalOrigin
//	GET  /api/reviews/{id}/shots/{name}                           one PNG of a live check
//	GET  /api/epics/{taskId}/phases/{phaseId}/reviews             phase scope, newest first

// reviewDTO is one phase_reviews row. Plan-scope rows have phaseId null and a
// branchSetKey. Phase-scope rows have a runSessionUuid. finishedAt, ackedAt and
// costUsd are null until known; the cost is the sum of the reviewer session's
// turns, so it appears once the transcript is indexed.
type reviewDTO struct {
	ID        int64  `json:"id"`
	Scope     string `json:"scope"` // phase | plan | live
	TaskID    int64  `json:"taskId"`
	PlanTitle string `json:"planTitle"`
	// ProjectSlug is the plan's project ("" once the task is gone): the Inbox
	// builds the link to the plan from it and narrows a project scope by it.
	ProjectSlug string `json:"projectSlug"`
	PhaseID     *int64 `json:"phaseId"`
	PhaseName   string `json:"phaseName"`
	// SessionUUID is the reviewer's own session.
	SessionUUID string `json:"sessionUuid"`
	// RunSessionUUID is the run the review graded (scope=phase), "" for a plan.
	RunSessionUUID string `json:"runSessionUuid"`
	// BranchSetKey identifies the set of run-branch tips a plan review read
	// (scope=plan), "" for a phase.
	BranchSetKey string   `json:"branchSetKey"`
	Verdict      string   `json:"verdict"` // pass | fail | inconclusive
	Detail       string   `json:"detail"`
	Findings     string   `json:"findings"`
	FixRound     int      `json:"fixRound"`
	CostUSD      *float64 `json:"costUsd"`
	TreeBefore   string   `json:"treeBefore"`
	TreeAfter    string   `json:"treeAfter"`
	StartedAt    string   `json:"startedAt"`
	FinishedAt   *string  `json:"finishedAt"`
	AckedAt      *string  `json:"ackedAt"`
	// Guard is the run's guard check (migration 0124, phaserun.GuardResult);
	// {} for a review written before it, or for a plan review.
	Guard json.RawMessage `json:"guard"`
	// Inputs is what the reviewer was shown (migration 0139,
	// runcore.GraderInputs); {} for a review written before it, one that never
	// started, or a plan review.
	Inputs json.RawMessage `json:"inputs"`
	// Shots are the screenshot file names of a live check, in order; [] otherwise.
	Shots []string `json:"shots"`
}

// liveShotsDir is where live checks keep their screenshots; "" serves none.
var liveShotsDir string

// AttachLiveShots tells the API where the live checks' screenshots are.
func AttachLiveShots(dir string) { liveShotsDir = dir }

// branchSetPrefix mirrors phaserun.planReviewKeyPrefix: the plan review stores
// its dedupe key in run_session_uuid under this prefix.
const branchSetPrefix = "branchset:"

const reviewSelect = `
	SELECT r.id, r.scope, CAST(r.workspace_task_id AS INTEGER), COALESCE(t.title, ''), COALESCE(p.slug, ''),
	       r.phase_id, COALESCE(e.name, ''), r.session_uuid, r.run_session_uuid,
	       r.verdict, r.detail, r.findings, r.fix_round,
	       COALESCE(r.cost_usd, (SELECT SUM(tu.cost_usd) FROM turns tu JOIN sessions s ON s.id = tu.session_id
	                              WHERE s.session_uuid = r.session_uuid)),
	       r.tree_before, r.tree_after, r.started_at, r.finished_at, r.acked_at, r.guard_json, r.inputs_json
	  FROM phase_reviews r
	  LEFT JOIN tasks t ON t.id = CAST(r.workspace_task_id AS INTEGER)
	  LEFT JOIN projects p ON p.id = t.project_id
	  LEFT JOIN epic_phases e ON e.id = r.phase_id`

// jsonObjectOrEmpty passes a stored JSON cell through, or "{}" when it is not
// valid JSON — a hand-edited cell must not break the whole response.
func jsonObjectOrEmpty(s string) json.RawMessage {
	if s == "" || !json.Valid([]byte(s)) {
		return json.RawMessage("{}")
	}
	return json.RawMessage(s)
}

func scanReviews(rows *sql.Rows) ([]reviewDTO, error) {
	defer rows.Close()
	out := make([]reviewDTO, 0)
	for rows.Next() {
		var (
			d        reviewDTO
			phaseID  sql.NullInt64
			cost     sql.NullFloat64
			finished sql.NullString
			acked    sql.NullString
			runUUID  string
			guard    string
			inputs   string
		)
		if err := rows.Scan(&d.ID, &d.Scope, &d.TaskID, &d.PlanTitle, &d.ProjectSlug, &phaseID, &d.PhaseName,
			&d.SessionUUID, &runUUID, &d.Verdict, &d.Detail, &d.Findings, &d.FixRound, &cost,
			&d.TreeBefore, &d.TreeAfter, &d.StartedAt, &finished, &acked, &guard, &inputs); err != nil {
			return nil, err
		}
		if phaseID.Valid {
			v := phaseID.Int64
			d.PhaseID = &v
		}
		if cost.Valid {
			v := cost.Float64
			d.CostUSD = &v
		}
		if finished.Valid {
			v := finished.String
			d.FinishedAt = &v
		}
		if acked.Valid {
			v := acked.String
			d.AckedAt = &v
		}
		d.Guard, d.Inputs = jsonObjectOrEmpty(guard), jsonObjectOrEmpty(inputs)
		d.Shots = []string{}
		if d.Scope == "live" {
			d.Shots = append(d.Shots, phaserun.LiveShots(liveShotsDir, d.SessionUUID)...)
		}
		if d.Scope != "phase" {
			d.BranchSetKey = strings.TrimPrefix(runUUID, branchSetPrefix)
		} else {
			d.RunSessionUUID = runUUID
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

const (
	reviewListDefault = 100
	reviewListMax     = 500
)

// listReviews — GET /api/reviews?scope=phase|plan&unacked=1&taskId=N&limit=N.
// 200 []reviewDTO, newest first, never null; 400 on an unknown scope, a bad
// unacked flag, a bad taskId or a bad limit.
func (h *Handler) listReviews(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var (
		where []string
		args  []any
	)
	switch scope := q.Get("scope"); scope {
	case "":
	case "phase":
		where = append(where, "r.scope = 'phase'")
	case "plan":
		// Everything judged over a whole plan: the branch review and the live check.
		where = append(where, "r.scope IN ('plan','live')")
	default:
		writeClientErr(w, http.StatusBadRequest, "scope must be phase or plan")
		return
	}
	switch q.Get("unacked") {
	case "", "0", "false":
	case "1", "true":
		where = append(where, "r.acked_at IS NULL")
	default:
		writeClientErr(w, http.StatusBadRequest, "unacked must be 1 or 0")
		return
	}
	if v := q.Get("taskId"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			writeClientErr(w, http.StatusBadRequest, "invalid taskId")
			return
		}
		where = append(where, "r.workspace_task_id = ?")
		args = append(args, strconv.FormatInt(id, 10))
	}
	limit := reviewListDefault
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			writeClientErr(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = min(n, reviewListMax)
	}
	query := reviewSelect
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY r.id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeErr(w, err)
		return
	}
	out, err := scanReviews(rows)
	writeJSON(w, out, err)
}

// liveShot — GET /api/reviews/{id}/shots/{name}. 200 the PNG; 404 for a review
// that is not a live check, a name that is not a screenshot's, or a file that is
// gone (they are kept for a month).
func (h *Handler) liveShot(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var session string
	err := h.DB.QueryRow(`SELECT session_uuid FROM phase_reviews WHERE id = ? AND scope = 'live'`, r.PathValue("id")).Scan(&session)
	if err != nil || !slices.Contains(phaserun.LiveShots(liveShotsDir, session), name) {
		writeClientErr(w, http.StatusNotFound, "screenshot not found")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, filepath.Join(liveShotsDir, session, name))
}

// ackReview — POST /api/reviews/{id}/ack. requireLocalOrigin. 200 the acked
// reviewDTO; 400 bad id; 404 unknown. Idempotent: a second ack keeps the first
// acked_at.
func (h *Handler) ackReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeClientErr(w, http.StatusBadRequest, "invalid review id")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := h.DB.Exec(`UPDATE phase_reviews SET acked_at = COALESCE(acked_at, ?) WHERE id = ?`, now, id); err != nil {
		writeErr(w, err)
		return
	}
	rows, err := h.DB.Query(reviewSelect+" WHERE r.id = ?", id)
	if err != nil {
		writeErr(w, err)
		return
	}
	out, err := scanReviews(rows)
	switch {
	case err != nil:
		writeErr(w, err)
	case len(out) == 0:
		writeClientErr(w, http.StatusNotFound, "review not found")
	default:
		writeJSON(w, out[0], nil)
	}
}

// phaseReviews loads every scope='phase' review of taskID's phases in ONE query,
// newest first per phase, for the epic payload (epicPhaseDTO.Reviews): a review
// row lands minutes after the run's own state settles, and recordReview's notify
// refetches the epic, so the Runs tab sees it without polling. Findings are
// dropped — up to 64 KB each, on every epic refetch; the Runs tab fetches them for
// the latest review only (listPhaseReviews). Best-effort, like phaseReopens: a read
// error yields an empty map and the phases render without a review.
func (h *epicsReq) phaseReviews(taskID int64) map[int64][]reviewDTO {
	out := map[int64][]reviewDTO{}
	rows, err := h.rq().Query(reviewSelect+`
		 WHERE r.scope = 'phase' AND r.workspace_task_id = ?
		 ORDER BY r.id DESC LIMIT ?`, strconv.FormatInt(taskID, 10), reviewListMax)
	if err != nil {
		log.Printf("warning: epics: phase reviews unreadable (task %d): %v", taskID, err)
		return out
	}
	list, err := scanReviews(rows)
	if err != nil {
		log.Printf("warning: epics: phase review row unreadable (task %d): %v", taskID, err)
		return out
	}
	for _, d := range list {
		if d.PhaseID == nil {
			continue
		}
		d.Findings = ""
		out[*d.PhaseID] = append(out[*d.PhaseID], d)
	}
	return out
}

// listPhaseReviews — GET /api/epics/{taskId}/phases/{phaseId}/reviews. 200
// []reviewDTO, the phase's scope='phase' reviews newest first, never null; 404
// for an unknown phase or one outside that epic.
func (h *Handler) listPhaseReviews(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(reviewSelect+`
		 WHERE r.scope = 'phase' AND r.phase_id = ?
		 ORDER BY r.id DESC LIMIT ?`, phaseID, reviewListMax)
	if err != nil {
		writeErr(w, err)
		return
	}
	out, err := scanReviews(rows)
	writeJSON(w, out, err)
}
