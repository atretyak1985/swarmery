-- 0153: plan autopilot — an orchestrated plan run that may answer its phases'
-- decisions itself (internal/phaserun/autopilot.go is the policy, the api
-- layer's autopilot.go the gate).
--
--   plan_autopilot     one row per plan the switch was ever set for; no row
--                      reads as off. The switch is the operator's: the answer
--                      endpoint re-reads it on every call, so turning it off
--                      stops the answers of a run already in flight.
--   autopilot_answers  one row per answer the autopilot gave: the audit trail,
--                      and the count behind the per-phase answer budget. The
--                      decision's own row and the doc's `D-n` line carry the
--                      answer itself; this says who gave it.
--
-- Rollback: DROP INDEX idx_autopilot_answers_phase;
--           DROP TABLE autopilot_answers;
--           DROP TABLE plan_autopilot;
CREATE TABLE plan_autopilot (
  workspace_task_id INTEGER PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
  enabled           INTEGER NOT NULL DEFAULT 0,
  updated_at        TEXT NOT NULL
);

CREATE TABLE autopilot_answers (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  workspace_task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  phase_id          INTEGER NOT NULL,
  decision_id       TEXT NOT NULL,
  option_id         TEXT NOT NULL,
  note              TEXT NOT NULL DEFAULT '',
  created_at        TEXT NOT NULL
);

CREATE INDEX idx_autopilot_answers_phase ON autopilot_answers(phase_id);
