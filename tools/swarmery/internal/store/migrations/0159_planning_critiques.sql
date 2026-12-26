-- 0159: planning critiques — a fresh, read-only session's answer to "what is
-- weakest in this plan", read at the review stop of the wizard's plan stage
-- (internal/plancritic owns the prompt, the parser and the run).
--
--   status       running | done | failed | cancelled
--   points       JSON array of plancritic.Point (at most five), NULL until done
--   raw_reply    the critic's whole reply, kept also when it was unreadable
--   plan_dir     the absolute plan dir the critic read and plan_hash covers
--   plan_hash    sha256 over the plan dir's files at the start; a different
--                hash now marks the critique stale (about an older text)
--   taken        JSON array of the 1-based point numbers the operator sent back
--
-- One critic at a time per wizard is the unique partial index's rule.
--
-- Rollback: DROP INDEX idx_planning_critiques_running;
--           DROP INDEX idx_planning_critiques_wizard;
--           DROP TABLE planning_critiques;
CREATE TABLE planning_critiques (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  wizard_id    INTEGER NOT NULL REFERENCES planning_sessions(id) ON DELETE CASCADE,
  session_uuid TEXT NOT NULL,
  status       TEXT NOT NULL DEFAULT 'running'
               CHECK (status IN ('running', 'done', 'failed', 'cancelled')),
  points       TEXT,
  not_checked  TEXT NOT NULL DEFAULT '',
  raw_reply    TEXT NOT NULL DEFAULT '',
  detail       TEXT NOT NULL DEFAULT '',
  plan_dir     TEXT NOT NULL DEFAULT '',
  plan_hash    TEXT NOT NULL DEFAULT '',
  taken        TEXT NOT NULL DEFAULT '[]',
  created_at   TEXT NOT NULL,
  finished_at  TEXT
);

CREATE INDEX idx_planning_critiques_wizard ON planning_critiques(wizard_id, id DESC);

CREATE UNIQUE INDEX idx_planning_critiques_running
  ON planning_critiques(wizard_id) WHERE status = 'running';
