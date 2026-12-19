-- 0155: plan PRs — a specs/ plan sent for review on its own branch.
--
-- With SWARMERY_PLAN_BRANCH_MODE on (internal/planstate), approving the
-- planning wizard's third stage can send the new plan for review: a branch
-- plan/<id> cut from the default branch with one commit holding specs/<id>/,
-- pushed, and a PR/MR opened for it. Until that PR merges the plan is pr-open
-- and its phases do not start (409 plan-unmerged). One row per attempt; the
-- newest row of a plan is its current one.
--
--   task_id     the plan's task (tasks.id); its external id follows a renumber
--   repo_root   the repository that holds specs/ (planhome.Home.RepoRoot)
--   plan_id     the plan's id now — the dir name under specs/, which a
--               renumber changes
--   branch      plan/<id> as it was opened; never changes, so a renumber does
--               not close the PR
--   state       opening (being created) | open | merged | closed (closed
--               without merging) | failed (the push or the PR failed; error
--               says why, the plan stays local)
--   pr_number / pr_url / provider   the change request once the host opened it
--   worktree    the plan branch's working copy (<data>/mirrors/<hash>-plan-<id>)
--               while the PR is open; NULL once it is gone
--   attic       where the draft left the operator's checkout to
--               (.swarmery/workspace/attic/plan-drafts/<id>-<time>/); NULL when
--               it stayed (tracked, edited, or the push failed)
--   error       the last failure, redacted; NULL after a success
--   checked_at  the poller's last read of the PR
--
-- Rollback: DROP INDEX idx_plan_prs_state; DROP INDEX idx_plan_prs_plan;
--           DROP INDEX idx_plan_prs_task; DROP TABLE plan_prs;
CREATE TABLE plan_prs (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id     INTEGER REFERENCES tasks(id) ON DELETE CASCADE,
  repo_root   TEXT    NOT NULL,
  plan_id     TEXT    NOT NULL,
  branch      TEXT    NOT NULL,
  state       TEXT    NOT NULL CHECK (state IN ('opening', 'open', 'merged', 'closed', 'failed')),
  pr_number   INTEGER,
  pr_url      TEXT,
  provider    TEXT,
  worktree    TEXT,
  attic       TEXT,
  error       TEXT,
  created_at  TEXT    NOT NULL,
  updated_at  TEXT    NOT NULL,
  checked_at  TEXT
);

CREATE INDEX idx_plan_prs_task ON plan_prs(task_id);
CREATE INDEX idx_plan_prs_plan ON plan_prs(repo_root, plan_id);
CREATE INDEX idx_plan_prs_state ON plan_prs(state);
