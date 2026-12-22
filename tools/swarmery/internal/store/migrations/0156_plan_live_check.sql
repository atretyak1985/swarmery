-- 0156: the live check of a finished plan (internal/phaserun/live_check.go): an
-- agent starts the app with every phase in it and walks the plan's main
-- scenarios in a browser. It is stored as one more review, scope='live', so the
-- Inbox lists and acknowledges it like a plan review.
--
-- SQLite cannot change a CHECK in place, so the table is rebuilt. Nothing
-- references it (0106: no foreign keys), and every column and row is carried over.
-- Rollback: delete the scope='live' rows and rebuild with the old CHECK.
CREATE TABLE phase_reviews_new (
  id            INTEGER PRIMARY KEY,
  scope         TEXT NOT NULL CHECK (scope IN ('phase','plan','live')),
  phase_id      INTEGER,
  workspace_task_id TEXT NOT NULL,
  session_uuid  TEXT NOT NULL DEFAULT '',
  run_session_uuid TEXT NOT NULL DEFAULT '',
  tree_before   TEXT NOT NULL DEFAULT '', tree_after TEXT NOT NULL DEFAULT '',
  verdict       TEXT NOT NULL,
  detail        TEXT NOT NULL DEFAULT '',
  findings      TEXT NOT NULL DEFAULT '',
  fix_round     INTEGER NOT NULL DEFAULT 0,
  cost_usd      REAL,
  started_at    TEXT NOT NULL, finished_at TEXT,
  acked_at      TEXT,
  guard_json    TEXT NOT NULL DEFAULT '{}',
  inputs_json   TEXT NOT NULL DEFAULT '{}'
);
INSERT INTO phase_reviews_new
  (id, scope, phase_id, workspace_task_id, session_uuid, run_session_uuid, tree_before, tree_after,
   verdict, detail, findings, fix_round, cost_usd, started_at, finished_at, acked_at, guard_json, inputs_json)
SELECT id, scope, phase_id, workspace_task_id, session_uuid, run_session_uuid, tree_before, tree_after,
       verdict, detail, findings, fix_round, cost_usd, started_at, finished_at, acked_at, guard_json, inputs_json
  FROM phase_reviews;
DROP TABLE phase_reviews;
ALTER TABLE phase_reviews_new RENAME TO phase_reviews;
CREATE INDEX IF NOT EXISTS idx_phase_reviews_phase ON phase_reviews(phase_id, id);
CREATE INDEX IF NOT EXISTS idx_phase_reviews_plan ON phase_reviews(workspace_task_id, scope, id);
