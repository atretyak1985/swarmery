-- 0140: resource_settings + resource_settings_log — the live settings of the
-- shared resource pool (internal/poolcfg). A stored value beats the daemon's
-- env, which beats the built-in default; poolcfg owns the closed key set, the
-- bounds and the resolution. No row = nothing stored = today's behaviour.
--
--   resource_settings      one row per stored key; value is the canonical form
--                          poolcfg.Validate returned ("3", "9216", "30m0s", "off").
--   resource_settings_log  one row per change that altered a stored value:
--                          old_value / new_value NULL = unset; old_effective /
--                          new_effective = the value in force before and after
--                          (whatever its source); origin = api | preset.
--                          A write equal to the stored value writes no row.
--
-- WHY 0140: migrate.go applies unapplied files in FILENAME order;
-- 0139_grader_inputs.sql is the highest existing one.
--
-- Rollback: DROP TABLE resource_settings_log; DROP TABLE resource_settings;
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
