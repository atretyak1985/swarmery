package api

// Pending sessions: the answer GET /api/sessions/{uuid} gives BEFORE the
// transcript exists.
//
// Every run the daemon spawns (phase, plan, dispatch, verify, planning) mints its
// session uuid up front and parks it on its own row, and the dashboard links to
// /sessions/<uuid> the moment the run is admitted. The sessions row, however, is
// created by ingest when `claude -p` writes its first transcript line — several
// seconds later. In that window the detail page used to get a bare 404 ("session
// not found") that looked exactly like a pruned or hidden session, with nothing to
// wait for. A uuid the daemon itself minted is not "not found": it is a session that
// has not started writing yet, and this file says so (202) with enough context for
// the page to wait, and to stop waiting when the run ended without ever producing a
// transcript.
//
// pendingSessionSources is the registry of every column that parks a minted uuid.
// TestPendingSessionSources_CoverEverySessionUUIDColumn scans the live schema and
// fails when a new `*session_uuid` column is added without either a source here or
// an explicit exemption with its reason — the only way this list stays complete.

import (
	"database/sql"
	"errors"
)

// pendingSessionSource maps one uuid-bearing column to the query that describes the
// run parked on it.
type pendingSessionSource struct {
	Table, Column string // schema identity, for the coverage test
	Kind          string // wire value: what kind of run minted the uuid
	// query takes the uuid and yields exactly:
	//   running (0/1), started_at, label, task_id (nullable), ref_id, project_slug
	query string
}

var pendingSessionSources = []pendingSessionSource{
	{Table: "epic_phases", Column: "run_session_uuid", Kind: "phase", query: `
		SELECT e.run_state = 'running', COALESCE(e.run_started_at, ''), e.name,
		       e.workspace_task_id, e.id, COALESCE(p.slug, '')
		  FROM epic_phases e
		  LEFT JOIN tasks t ON t.id = e.workspace_task_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE e.run_session_uuid = ?`},
	// The reviewer of a phase run (migration 0128): parked at spawn, running until
	// the phase_reviews row recording its verdict lands.
	{Table: "epic_phases", Column: "review_session_uuid", Kind: "review", query: `
		SELECT NOT EXISTS (SELECT 1 FROM phase_reviews r WHERE r.session_uuid = e.review_session_uuid),
		       COALESCE(e.review_started_at, ''), 'review of ' || e.name,
		       e.workspace_task_id, e.id, COALESCE(p.slug, '')
		  FROM epic_phases e
		  LEFT JOIN tasks t ON t.id = e.workspace_task_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE e.review_session_uuid = ?`},
	// The strict test-writer stage of a phase run (migration 0148): parked at
	// spawn, running until the stage stamps done or failed.
	{Table: "epic_phases", Column: "testwriter_session_uuid", Kind: "test-writer", query: `
		SELECT e.testwriter_state = 'running', COALESCE(e.testwriter_started_at, ''), 'test-writer of ' || e.name,
		       e.workspace_task_id, e.id, COALESCE(p.slug, '')
		  FROM epic_phases e
		  LEFT JOIN tasks t ON t.id = e.workspace_task_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE e.testwriter_session_uuid = ?`},
	{Table: "plan_runs", Column: "run_session_uuid", Kind: "plan", query: `
		SELECT r.run_state = 'running', COALESCE(r.run_started_at, ''), COALESCE(t.title, ''),
		       r.workspace_task_id, r.workspace_task_id, COALESCE(p.slug, '')
		  FROM plan_runs r
		  LEFT JOIN tasks t ON t.id = r.workspace_task_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE r.run_session_uuid = ?`},
	{Table: "tasks", Column: "dispatch_session_uuid", Kind: "dispatch", query: `
		SELECT t.board_column = 'in_progress', COALESCE(t.started_at, ''), COALESCE(t.title, ''),
		       t.id, t.id, COALESCE(p.slug, '')
		  FROM tasks t
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE t.dispatch_session_uuid = ?`},
	{Table: "verification_runs", Column: "verify_session_uuid", Kind: "verify", query: `
		SELECT v.status = 'running', COALESCE(v.started_at, ''), 'verification of ' || v.target_key,
		       v.task_id, v.id, COALESCE(p.slug, '')
		  FROM verification_runs v
		  LEFT JOIN tasks t ON t.id = v.task_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE v.verify_session_uuid = ?`},
	{Table: "planning_sessions", Column: "session_uuid", Kind: "planning", query: `
		SELECT s.status IN ('generating', 'awaiting_answer', 'proceeding', 'awaiting_review'), COALESCE(s.created_at, ''),
		       COALESCE(s.idea, ''), NULL, s.id, COALESCE(p.slug, '')
		  FROM planning_sessions s
		  LEFT JOIN projects p ON p.id = s.project_id
		 WHERE s.session_uuid = ?`},
	// The plan critic (plan 101, migration 0159): parked at start, running until
	// the critique settles done, failed or cancelled.
	{Table: "planning_critiques", Column: "session_uuid", Kind: "plan-critic", query: `
		SELECT c.status = 'running', COALESCE(c.created_at, ''), 'critique of ' || c.plan_dir,
		       NULL, c.id, COALESCE(p.slug, '')
		  FROM planning_critiques c
		  LEFT JOIN planning_sessions w ON w.id = c.wizard_id
		  LEFT JOIN projects p ON p.id = w.project_id
		 WHERE c.session_uuid = ?`},
	// A revision row is written once its generating session has finished, so it is
	// never "running" — but its uuid is still one the daemon minted, and a missing
	// transcript is worth naming rather than reporting as "not found".
	{Table: "plan_revisions", Column: "session_uuid", Kind: "revision", query: `
		SELECT 0, COALESCE(r.created_at, ''), COALESCE(r.reason, ''),
		       r.workspace_task_id, r.id, COALESCE(p.slug, '')
		  FROM plan_revisions r
		  LEFT JOIN tasks t ON t.id = r.workspace_task_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE r.session_uuid = ?`},
}

// pendingSessionExempt lists `*session_uuid` columns that deliberately have no
// source above, each with the reason. The coverage test fails on a column that is
// neither a source nor listed here, and on an entry here that no longer exists.
var pendingSessionExempt = map[string]string{
	"sessions.session_uuid":                "the ingested session row itself — a hit here is a 200, not a pending answer",
	"retro_analyses.planning_session_uuid": "a copy of planning_sessions.session_uuid stamped on the analysis it planned; the planning row is the source",
	"run_events.session_uuid":              "a copy of the RUN's uuid (epic_phases.run_session_uuid / plan_runs.run_session_uuid) stamped on each completion-loop decision so an event can be cross-linked to the transcript; those two run rows are the sources, and an event never exists without one",
	"phase_actuals.session_uuid":           "a copy of epic_phases.run_session_uuid stamped on the measured-run row as its natural key; written only AFTER the run ended, so the phase row is the source and was already answering for the uuid while the run was live",
	"decisions.session_uuid":               "a copy of a finished run's or session's uuid on a call of the removed classifier (plan 100); old rows only",
	"session_labels.session_uuid":          "labels the removed classifier wrote for sessions that had already ended; old rows only",
	"deferred_plan_ticks.run_session_uuid": "a copy of epic_phases.run_session_uuid naming the run whose work the operator checked, stored after that run's executor exited (deferred_ticks.go); the phase row is the source",
	"phase_surprise.session_uuid":          "a copy of phase_actuals.session_uuid (itself epic_phases.run_session_uuid) keying the run's forecast-vs-actual score; written only after the run's actuals exist, so the phase row is the source",
	"route_decisions.session_uuid":         "a copy of the run's uuid (tasks.dispatch_session_uuid for a card, epic_phases.run_session_uuid for a phase) stamped on the complexity-routing decision at spawn (internal/route); those run rows are the sources and answer for the uuid while the run is live",
	"lesson_uses.session_uuid":             "a copy of the run's uuid (epic_phases.run_session_uuid / plan_runs.run_session_uuid) stamped on each lesson a run's prompt carried (internal/lessons, phase 15); written in the same Start that stamps the run row, so those two run rows are the sources",
	"account_limit_hits.session_uuid":      "an observation about an ALREADY-INGESTED transcript (or '' for a run verdict), never a daemon-minted uuid awaiting its first record",
	"phase_reviews.session_uuid":           "the reviewer session of the phase review stage (internal/phaserun/review.go, migration 0106); the row is inserted only AFTER the reviewer's `claude -p` exited, and epic_phases.review_session_uuid (migration 0128) is the source that answers for the uuid while the review is live",
	"phase_reviews.run_session_uuid":       "scope=phase: a copy of epic_phases.run_session_uuid naming the run a review graded, written after that run ended, so the phase row is the source; scope=plan: not a session at all but the plan branch review's dedupe key, `branchset:<sha256>` (internal/phaserun/plan_review.go)",
	"triage_runs.session_uuids":            "uuids of headless judge calls (internal/triage), read from the CLI's JSON envelope only AFTER each `claude -p` exited, so the uuid is never daemon-minted ahead of its transcript; the ingested sessions row answers for it",
	"session_cache_cold.session_uuid":      "the cache-cold prediction (internal/cachecold, migration 0127) is upserted only for a session that already has ingested turns — it is computed FROM them — so the sessions row answers for the uuid",
	"stall_notices.session_uuid":           "a copy of the stalled stage's session (epic_phases.run_session_uuid / review_session_uuid, verification_runs.verify_session_uuid) on a derived stall notice (internal/stall, migration 0128); those rows are the sources and answer for the uuid while the stage is live",
	"session_runtime.session_uuid":         "the toolchain record a runcore spawn writes right after its child started (migration 0138); every runcore spawn is started for a run row that is already stamped with the uuid (tasks.dispatch_session_uuid, epic_phases.run_session_uuid, plan_runs.run_session_uuid, …), so that row is the source while the run is live — this row carries no run context of its own",
	"workaround_hits.session_uuid":         "a copy of an INGESTED session's uuid (internal/workaround, migration 0120): a hit is written only from a turn the tail already stored, so the sessions row answers for the uuid",
	"session_reservations.session_uuid":    "the pool's reservation ledger (internal/runcore, migration 0141) keys on slot_key and only copies the run's uuid via BindUUID once the run row is stamped (tasks.dispatch_session_uuid, epic_phases.run_session_uuid, plan_runs.run_session_uuid, …); those run rows are the sources while the run is live",
}

// pendingSessionDTO is the 202 body for GET /api/sessions/{uuid}. `pending` is the
// discriminator the client narrows on against the 200 session detail.
type pendingSessionDTO struct {
	Pending     bool    `json:"pending"`
	SessionUUID string  `json:"sessionUuid"`
	Source      string  `json:"source"`
	Running     bool    `json:"running"`
	StartedAt   *string `json:"startedAt"`
	Label       string  `json:"label"`
	TaskID      *int64  `json:"taskId"`
	RefID       int64   `json:"refId"`
	ProjectSlug string  `json:"projectSlug"`
}

// pendingSession looks the uuid up across every source, in registry order. ok is
// false when no run parked this uuid — the plain 404 case.
func pendingSession(db *sql.DB, uuid string) (pendingSessionDTO, bool, error) {
	for _, src := range pendingSessionSources {
		var (
			running   bool
			startedAt string
			label     string
			taskID    sql.NullInt64
			refID     int64
			slug      string
		)
		err := db.QueryRow(src.query, uuid).Scan(&running, &startedAt, &label, &taskID, &refID, &slug)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return pendingSessionDTO{}, false, err
		}
		d := pendingSessionDTO{
			Pending:     true,
			SessionUUID: uuid,
			Source:      src.Kind,
			Running:     running,
			Label:       label,
			RefID:       refID,
			ProjectSlug: slug,
		}
		if startedAt != "" {
			d.StartedAt = &startedAt
		}
		if taskID.Valid {
			d.TaskID = &taskID.Int64
		}
		return d, true, nil
	}
	return pendingSessionDTO{}, false, nil
}
