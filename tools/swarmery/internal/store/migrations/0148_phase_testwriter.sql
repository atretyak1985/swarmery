-- 0148: the strict test-writer stage (proportional quality gates, phase 8; SC-8).
--
-- At an effective quality of strict with `**TDD:** on`, phaserun runs an
-- independent session BEFORE the executor that writes the phase's failing tests
-- and commits them (internal/phaserun/testwriter.go). Two changes:
--
-- 1. epic_phases gains the stage's record, DAEMON-owned like tdd_verdict (0142):
--    written only by the stage, never by wsingest.PhaseUpsertSQL, so a rescan the
--    executor's own tick triggers cannot wipe it.
--      testwriter_state        '' (never ran) | running | done | failed
--      testwriter_commit       the stage's commit (the run's red commit), '' when
--                              it made none
--      testwriter_reason       why it failed, '' otherwise
--      testwriter_session_uuid the stage's claude session — parked at spawn, the
--                              way review_session_uuid (0128) parks the reviewer's
--      testwriter_started_at / testwriter_finished_at  RFC 3339, '' until set: the
--                              stage's duration, beside the session whose turns
--                              carry its cost
--
-- 2. review_handovers.cause admits 'test-writer': a failed stage hands the phase
--    to the operator, and the per-cause counts (GET /api/reviews/handovers) count
--    it. SQLite cannot ALTER a CHECK constraint, so the table is rebuilt with the
--    same columns and index (0145). Nothing references it and it references
--    nothing, so the rebuild fires no FK action.
--
-- Rollback: six `ALTER TABLE epic_phases DROP COLUMN testwriter_…`; then rebuild
-- review_handovers with 0145's CHECK after
-- `DELETE FROM review_handovers WHERE cause = 'test-writer'`.
ALTER TABLE epic_phases ADD COLUMN testwriter_state TEXT NOT NULL DEFAULT '';
ALTER TABLE epic_phases ADD COLUMN testwriter_commit TEXT NOT NULL DEFAULT '';
ALTER TABLE epic_phases ADD COLUMN testwriter_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE epic_phases ADD COLUMN testwriter_session_uuid TEXT NOT NULL DEFAULT '';
ALTER TABLE epic_phases ADD COLUMN testwriter_started_at TEXT NOT NULL DEFAULT '';
ALTER TABLE epic_phases ADD COLUMN testwriter_finished_at TEXT NOT NULL DEFAULT '';

CREATE TABLE review_handovers_new (
  id                INTEGER PRIMARY KEY,
  workspace_task_id INTEGER NOT NULL,
  phase_id          INTEGER NOT NULL,
  round             INTEGER NOT NULL,
  cause             TEXT NOT NULL CHECK (cause IN ('spec','executor','incomplete','test-writer')),
  reason            TEXT NOT NULL DEFAULT '',
  created_at        TEXT NOT NULL
);
INSERT INTO review_handovers_new (id, workspace_task_id, phase_id, round, cause, reason, created_at)
SELECT id, workspace_task_id, phase_id, round, cause, reason, created_at FROM review_handovers;
DROP TABLE review_handovers;
ALTER TABLE review_handovers_new RENAME TO review_handovers;
CREATE INDEX IF NOT EXISTS idx_review_handovers_task ON review_handovers(workspace_task_id);
