-- 0160: deferred plan ticks — a criterion the operator ticked while a finished
-- run's review and verification still held the phase document. The tick is kept
-- here and written into the document once the run lets go of it
-- (internal/api/deferred_ticks.go).
--
--   run_session_uuid  the run whose work was checked; a phase that has moved on
--                     to another run (a fix round) drops the tick, because the
--                     code it was made against has changed
--   doc_path          the document, relative to the plan's dir
--   criterion, nth    the criterion's text after its box, and which of the
--                     document's lines with that same text it is (0-based): the
--                     daemon appends to the document meanwhile, so a line number
--                     would not hold
--   done              1 = tick, 0 = un-tick
--   error             why the last attempt to write it failed, '' for none
--
-- Rollback: DROP TABLE deferred_plan_ticks;
CREATE TABLE deferred_plan_ticks (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  workspace_task_id INTEGER NOT NULL,
  run_session_uuid  TEXT    NOT NULL,
  doc_path          TEXT    NOT NULL,
  criterion         TEXT    NOT NULL,
  nth               INTEGER NOT NULL DEFAULT 0,
  done              INTEGER NOT NULL CHECK (done IN (0, 1)),
  error             TEXT    NOT NULL DEFAULT '',
  created_at        TEXT    NOT NULL,
  UNIQUE (workspace_task_id, run_session_uuid, doc_path, criterion, nth)
);
