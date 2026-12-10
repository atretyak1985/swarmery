-- 0147: spec_trace — SC ↔ test traceability (internal/sctrace, SC-7).
--
-- One row per (plan, spec criterion): whether a test PROVES the criterion, not
-- merely whether a phase claims it (epic_phases.covers stays the claim).
--
--   task_id     the plan's workspace task id (spec_criteria.workspace_task_id).
--   sc_id       the criterion id, "SC-3".
--   state       verified | partial | none — sctrace.State: verified = a test in
--               the run's red commit is tagged with the id and the test-first
--               verdict is pass; partial = tagged but the verdict is not pass,
--               or **TDD:** off and a tagged test file changed in the run;
--               none = the phase covers the id and no test is tagged with it.
--   tests_json  JSON array of the backing test paths — the UNION across every
--               phase that traced this criterion.
--   phase_id    the epic_phases.id that set the current (best) state.
--
-- DAEMON-owned, written by phaserun after the test-first check, merged by
-- sctrace.Merge: a later phase upgrades a state and never downgrades one.
-- Written only at effective quality >= standard; at off no row is written.
--
-- WHY 0147: 0146_daemon_settings.sql is the highest existing file; renumber at
-- landing if main moved.
CREATE TABLE IF NOT EXISTS spec_trace (
    task_id    INTEGER NOT NULL,
    sc_id      TEXT NOT NULL,
    state      TEXT NOT NULL CHECK (state IN ('verified', 'partial', 'none')),
    tests_json TEXT NOT NULL DEFAULT '[]',
    phase_id   INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (task_id, sc_id)
);
