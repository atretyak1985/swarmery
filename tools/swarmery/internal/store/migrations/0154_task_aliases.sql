-- 0154: task aliases — the ids a plan was known by before it moved.
--
-- `swarmery migrate-plans` (internal/planmigrate) moves a plan from the private
-- workspace (working/YYYY/MM/DD/<slug>/plan/, id yyyy-mm-dd-slug) into its
-- project's specs/NNN-slug/ and renames the task row's external_id in place, so
-- its phases, runs, decisions and revisions keep their task id. Every link minted
-- before the move still carries the old id: this table maps it to the task, and
-- the API resolves an unknown id through it (internal/api/task_alias.go).
--
--   workspace_id  the workspaces row the task was filed under when it moved
--   alias         the old external id (yyyy-mm-dd-slug)
--   task_id       the task it names now (tasks.id; the canonical id is that
--                 row's external_id)
--   created_at    when the migration wrote it
--
-- Rollback: DROP INDEX idx_task_aliases_alias; DROP TABLE task_aliases;
CREATE TABLE task_aliases (
  workspace_id INTEGER NOT NULL,
  alias        TEXT    NOT NULL,
  task_id      INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  created_at   TEXT    NOT NULL,
  UNIQUE (workspace_id, alias)
);

-- The API looks an alias up without a workspace (a bare /api/tasks/<old id>).
CREATE INDEX idx_task_aliases_alias ON task_aliases(alias);
