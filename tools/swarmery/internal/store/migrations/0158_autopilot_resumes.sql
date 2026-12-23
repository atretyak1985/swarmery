-- 0158: autopilot resumes — the orchestrations the daemon started itself because
-- a phase decision an autopilot may answer was open with no orchestrator running
-- (phaserun/autoresume.go).
--
-- One row per decision: the primary key is what makes it one restart per
-- decision, across daemon restarts too. The row is claimed before the start and
-- deleted again when the start is refused, so a refusal costs nothing.
--
-- Rollback: DROP TABLE autopilot_resumes;
CREATE TABLE autopilot_resumes (
  decision_row_id   INTEGER PRIMARY KEY REFERENCES phase_decisions(id) ON DELETE CASCADE,
  workspace_task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  phase_id          INTEGER NOT NULL,
  created_at        TEXT NOT NULL
);
