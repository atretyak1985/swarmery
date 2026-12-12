-- 0151: index the two per-phase lookups GET /api/epics ran as full scans.
--
-- The Plans page polls /api/epics every 5 s while a phase run is live, and
-- epicPhases runs these once PER PHASE of every plan (431 phases on the live
-- store, 2026-12-11). In the N = 8 loadsim profile (daemon-cpu-under-load
-- phase 2) both planned as SCAN:
--
--   1. runcore.(*Ledger).ByKeyLatest(key, kind) — the resource grant behind
--      phaseResources: `WHERE slot_key = ? AND kind = ? ORDER BY id DESC
--      LIMIT 1` scanned session_reservations (the only index on slot_key is
--      partial, open rows only). ≈ 22 % of the daemon's sqlite samples.
--   2. phasegate.ReviewDecisionSQL / TDDDecisionSQL — the latest review and
--      test-first decision of a phase, correlated subqueries of epicPhases'
--      main SELECT: `WHERE d.phase_id = e.id AND d.source = ? ORDER BY d.seq
--      DESC LIMIT 1` scanned phase_decisions and sorted, twice per phase row.
--
-- Both indexes end in the ORDER BY column, so the LIMIT 1 is the first index
-- entry rather than a temp b-tree sort. Small tables, rare writes: the insert
-- cost is negligible.
CREATE INDEX IF NOT EXISTS idx_session_reservations_key_kind
  ON session_reservations(slot_key, kind, id);

CREATE INDEX IF NOT EXISTS idx_phase_decisions_phase_source
  ON phase_decisions(phase_id, source, seq);
