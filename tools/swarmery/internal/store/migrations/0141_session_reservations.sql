-- 0141: session_reservations — the resource pool's durable ledger
-- (shared-resource-pool phase 5, runcore.Ledger).
--
-- Every admission into runcore.Slots writes one row the moment it is granted
-- and closes it (released_at) when the session lets go. Sessions outlive a
-- daemon restart (each runs in its own process group); the pool's in-memory
-- map does not. On start-up Slots.Adopt reads the OPEN row for a surviving
-- run's slot key and re-holds exactly the share it was admitted with; rows no
-- engine adopted are closed by Slots.SweepLedger ('restart-sweep').
--
--   slot_key           "<engine>:<id>" (runcore.SlotKey) — what a rebuild keys on.
--   session_uuid       '' until known: dispatch admits before it has a uuid and
--                      Slots.BindUUID fills it in.
--   kind               the reservation kind ('default' for TryAcquire/Adopt).
--   workers / mem_mb   what is RESERVED from the pool (the Share).
--   budget_workers /   what the session is HELD to (0 = that rule is off) — it
--   budget_mem_mb /    may differ from the reserved share.
--   cmd_timeout_s
--   requested_*        what a phase document asked for; NULL when it asked
--                      for nothing.
--   share_source       where the share came from: default | adopted-default | …
--   counts_cap         1 when the session counts against the session cap.
--   admitted_at        RFC3339 UTC of the admission.
--   released_at        RFC3339 UTC of the release; NULL while held.
--   release_reason     exit | restart-sweep | …
--
-- Closed rows are history and are never deleted. At most one OPEN row per
-- slot key (partial unique index): a key is held by one run at a time.
--
-- WHY 0141: 0139_grader_inputs.sql is the highest on main; 0140 is taken by
-- the resource-settings phase on a parallel branch.
--
-- Rollback: DROP TABLE session_reservations;
CREATE TABLE session_reservations (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  slot_key          TEXT    NOT NULL,
  session_uuid      TEXT    NOT NULL DEFAULT '',
  kind              TEXT    NOT NULL,
  workers           INTEGER NOT NULL,
  mem_mb            INTEGER NOT NULL,
  budget_workers    INTEGER NOT NULL,
  budget_mem_mb     INTEGER NOT NULL,
  cmd_timeout_s     INTEGER NOT NULL,
  requested_workers INTEGER,
  requested_mem_mb  INTEGER,
  share_source      TEXT    NOT NULL,
  counts_cap        INTEGER NOT NULL DEFAULT 1,
  admitted_at       TEXT    NOT NULL,
  released_at       TEXT,
  release_reason    TEXT
);
CREATE UNIQUE INDEX idx_session_reservations_open_key
  ON session_reservations(slot_key) WHERE released_at IS NULL;
CREATE INDEX idx_session_reservations_uuid
  ON session_reservations(session_uuid);
