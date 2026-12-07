-- 0142: the DETERMINISTIC test-first check of a phase run (internal/tddcheck).
--
-- A phase doc carrying `**TDD:** on` is checked against its own git history
-- after its run settles `done`, before the review and the verifier: the run's
-- first commit must hold only test files, those tests must FAIL at it, they must
-- PASS at the branch tip, and they must be untouched in between (unless the doc
-- released a path with `**TDD allow:**`). No agent is involved — it is four
-- questions about a history and two exit codes — and phasegate.Check holds the
-- phase until the verdict is `pass`.
--
-- Which columns are DOC-owned and which are DAEMON-owned matters here, because
-- wsingest.PhaseUpsertSQL re-derives the doc-owned ones on every scan and must
-- never touch the others (the review_mode / review_fix_round pairing in 0106 is
-- the precedent):
--
--   * tdd_mode, tdd_allow — DOC-owned (ParseTDD / ParseTDDAllow). Re-derived on
--     every scan, including back to 'off' / '[]' when the lines are deleted, so
--     removing the header actually retracts the opt-in.
--   * tdd_verdict, tdd_detail, tdd_head — DAEMON-owned, written only by the
--     phase run's TDD stage. They must stay out of PhaseUpsertSQL's DO UPDATE
--     SET list, or a rescan triggered by the executor's own checkbox tick would
--     wipe the verdict the run just stamped.
--
-- tdd_verdict is '' (never checked) | pass | fail | not-applicable.
-- `not-applicable` means the project declares no `tdd.suites`, and the gate
-- reads it as MET — a project that has not configured its suites behaves exactly
-- as it did before this migration (SC-7). A run that made no commits is `fail`,
-- not `not-applicable`: "nothing to prove" and "nothing was proven" must not
-- reach the gate as the same word.
--
-- tdd_detail is the JSON the dashboard renders: {class, check, files, commit,
-- output, suite, reason}. tdd_head is the branch tip the verdict was computed
-- at, so an operator can tell a verdict about this run's work from one about an
-- older tip.
--
-- Rollback is five `ALTER TABLE epic_phases DROP COLUMN …`; a daemon without
-- this migration simply never reads them.
ALTER TABLE epic_phases ADD COLUMN tdd_mode TEXT NOT NULL DEFAULT 'off';
ALTER TABLE epic_phases ADD COLUMN tdd_allow TEXT NOT NULL DEFAULT '[]';
ALTER TABLE epic_phases ADD COLUMN tdd_verdict TEXT NOT NULL DEFAULT '';
ALTER TABLE epic_phases ADD COLUMN tdd_detail TEXT NOT NULL DEFAULT '';
ALTER TABLE epic_phases ADD COLUMN tdd_head TEXT NOT NULL DEFAULT '';
