-- 0138: session_runtime — the toolchain a daemon-spawned session actually got.
--
-- The daemon resolves `node` ONCE at boot (spawnpath.ResolveNode: the
-- SWARMERY_NODE_DIR override, else the first `node` on its widened PATH) and
-- moves that dir to the head of every session's PATH (runcore.spawnEnv). Each
-- spawn writes one row here right after its child started, so "which node did
-- this session's tests run on" is answerable later.
--
--   session_uuid  the uuid the spawner minted (--session-id / -r). A resume
--                 re-spawns the same uuid and REPLACES the row: the latest
--                 spawn's toolchain is the one the session is running on.
--   node_path     the pinned node binary; '' when no node was found at boot.
--   node_version  `node --version` at boot; '' when it did not answer.
--   path_source   override (SWARMERY_NODE_DIR) | spawnpath (daemon PATH).
--   path_head     the first entries of the PATH the child received.
--   recorded_at   RFC3339 UTC of the spawn.
--
-- A separate table, not columns on sessions: ingest creates sessions rows from
-- the transcript independently (and usually AFTER the spawn), so writing there
-- from the spawner would race it. No FK for the same reason — the row exists
-- before its session does. Only daemon-spawned runs get a row; a session the
-- operator started from a terminal has none.
--
-- WHY 0138: migrate.go applies unapplied files in FILENAME order;
-- 0137_agent_plan_executor.sql is the highest existing one.
--
-- Rollback: DROP TABLE session_runtime;
CREATE TABLE session_runtime (
  session_uuid TEXT PRIMARY KEY,
  node_path    TEXT NOT NULL DEFAULT '',
  node_version TEXT NOT NULL DEFAULT '',
  path_source  TEXT NOT NULL DEFAULT '',
  path_head    TEXT NOT NULL DEFAULT '',
  recorded_at  TEXT NOT NULL
);
