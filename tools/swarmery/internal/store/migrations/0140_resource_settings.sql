-- 0140: resource_settings + resource_settings_log — the live home of the
-- session-pool limits (shared-resource-pool plan, Phase 2; internal/poolcfg).
--
--   resource_settings      one row per STORED key of poolcfg's closed key set
--                          (sessions.max, pool.workers, pool.mem_mb, cmd.timeout,
--                          override.max_workers|max_mem_mb,
--                          profile.<kind>.workers|mem_mb). A key with no row is
--                          unset: the resolver falls back to the daemon env, then
--                          to the built-in default. value is the canonical text
--                          form ("6", "8960", "45m0s", "off").
--   resource_settings_log  one row per change that moved a stored value:
--                          old_value / new_value NULL = unset; old_effective /
--                          new_effective = the value in force before / after,
--                          whatever its source; origin = api | preset. A write
--                          equal to the stored value writes nothing here.
--
-- WHY 0140: migrate.go applies unapplied files in FILENAME order;
-- 0139_grader_inputs.sql is the highest existing one. Renumber at landing if
-- main moved.
--
-- Rollback: DROP INDEX idx_resource_settings_log_changed_at;
--           DROP TABLE resource_settings_log;
--           DROP TABLE resource_settings;
CREATE TABLE resource_settings (
  key        TEXT PRIMARY KEY,
  value      TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE resource_settings_log (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  key           TEXT NOT NULL,
  old_value     TEXT,
  new_value     TEXT,
  old_effective TEXT NOT NULL,
  new_effective TEXT NOT NULL,
  origin        TEXT NOT NULL,
  changed_at    TEXT NOT NULL
);

CREATE INDEX idx_resource_settings_log_changed_at ON resource_settings_log(changed_at);
