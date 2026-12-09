-- 0146: daemon_settings + daemon_settings_log — the stored layer of the
-- settings registry (settings resolver plan, Phase 2; internal/settings).
--
--   daemon_settings      one row per STORED key: a registered, Editable
--                        `Kind: daemon` SWARMERY_* variable. A key with no row
--                        is unset: the resolver falls back to the daemon env,
--                        then to the registry default (stored → env → default).
--                        value is the canonical text form; origin names the
--                        writer (api, …). A row for any other key is ignored
--                        and logged by settings.NewResolver. poolcfg-owned keys
--                        never land here: their home is resource_settings.
--   daemon_settings_log  one row per change that moved a stored value:
--                        old_value / new_value NULL = unset; old_effective /
--                        new_effective = the value in force before / after,
--                        whatever its source. A write equal to the stored value
--                        writes nothing here.
--
-- WHY 0145: migrate.go applies unapplied files in FILENAME order;
-- 0144_phase_quality.sql is the highest existing one. Renumber at landing if
-- main moved.
--
-- Rollback: DROP INDEX idx_daemon_settings_log_changed_at;
--           DROP TABLE daemon_settings_log;
--           DROP TABLE daemon_settings;
CREATE TABLE daemon_settings (
  key        TEXT PRIMARY KEY,
  value      TEXT NOT NULL,
  origin     TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE daemon_settings_log (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  key           TEXT NOT NULL,
  old_value     TEXT,
  new_value     TEXT,
  old_effective TEXT NOT NULL,
  new_effective TEXT NOT NULL,
  origin        TEXT NOT NULL,
  changed_at    TEXT NOT NULL
);

CREATE INDEX idx_daemon_settings_log_changed_at ON daemon_settings_log(changed_at);
