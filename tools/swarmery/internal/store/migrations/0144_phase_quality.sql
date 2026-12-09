-- 0144 (renumbered at landing to the next free number): a phase's QUALITY LEVEL
-- (proportional quality gates, phase 1; internal/quality).
--
-- Ownership, as for 0142's TDD columns:
--
--   * quality_header — DOC-owned: the phase doc's `**Quality:**` header row as
--     written (wsingest.ParseQuality), '' when absent. Written by the scan's own
--     statement (wsingest.applyQualityHeader), NOT by PhaseUpsertSQL, whose
--     parameter list the store's migration tests pin.
--   * quality_level, quality_source — DAEMON-owned: the effective level the run
--     resolved at start (quality.Effective) and where it came from
--     (disabled | header | project | auto | default). Never in PhaseUpsertSQL's
--     DO UPDATE SET list: a re-scan fires on the executor's own checkbox tick and
--     would wipe the stamp.
--
-- The defaults are the no-change contract: every existing phase reads as "no
-- header, effective level off, never resolved", which is exactly how it behaved
-- before this migration. No gate reads these columns yet.
--
-- Rollback is three `ALTER TABLE epic_phases DROP COLUMN …`; a daemon without
-- this migration never reads them.
ALTER TABLE epic_phases ADD COLUMN quality_header TEXT NOT NULL DEFAULT '';
ALTER TABLE epic_phases ADD COLUMN quality_level TEXT NOT NULL DEFAULT 'off';
ALTER TABLE epic_phases ADD COLUMN quality_source TEXT NOT NULL DEFAULT '';
