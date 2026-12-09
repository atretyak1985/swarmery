-- 0145 (renumbered at landing to the next free number): the `spec` finding class
-- and the review handover's cause (proportional quality gates, phase 4).
--
-- 1. review_findings.type admits 'spec' — the review says the phase doc itself is
--    wrong (a criterion is unfalsifiable, contradicts another criterion or the
--    Goal, or cannot be met inside the phase's scope). SQLite cannot ALTER a CHECK
--    constraint, so the table is rebuilt with the same columns, keys and indexes
--    (0123 + 0129's idx_review_findings_type). Nothing REFERENCES review_findings
--    and it references nothing (0123: no foreign keys), so the rebuild fires no FK
--    action and rewrites no other table. 0123's own schema_migrations row — D21's
--    legacy-review cutoff — is untouched.
--
-- 2. review_handovers: one row per review handover (phaserun.handOverReview), with
--    its cause — spec (every finding of the FAIL is type spec), executor (the FAIL
--    still stands after the automatic rounds) or incomplete (D20). The open
--    decision a handover raises is one row per phase, refreshed in place
--    (store.UpsertReviewDecision), so it cannot carry a count; this table can.
--    Keyed like phase_reviews (no foreign keys: a renamed doc mints a new phase id).
--
-- Rollback: DROP TABLE IF EXISTS review_handovers; then rebuild review_findings
-- with 0123's CHECK after `DELETE FROM review_findings WHERE type = 'spec'` (the
-- next scan re-projects those findings with the type in their note).
CREATE TABLE review_findings_new (
  id                INTEGER PRIMARY KEY,
  workspace_task_id INTEGER NOT NULL,
  phase_id          INTEGER,
  doc_path          TEXT NOT NULL,
  round             TEXT NOT NULL,
  finding_id        TEXT NOT NULL,
  type              TEXT CHECK (type IN ('correctness','silent-failure','contract','plan-conformance','quality','spec')),
  file              TEXT NOT NULL DEFAULT '',
  line              INTEGER,
  criterion         TEXT NOT NULL DEFAULT '',
  test_caught       INTEGER NOT NULL DEFAULT 0,
  evidence          TEXT NOT NULL DEFAULT '',
  note              TEXT NOT NULL DEFAULT '',
  resolved_by       TEXT,
  source            TEXT NOT NULL DEFAULT 'interactive'
                    CHECK (source IN ('daemon','interactive','backfill')),
  created_at        TEXT NOT NULL,
  UNIQUE (doc_path, round, finding_id)
);
INSERT INTO review_findings_new
  (id, workspace_task_id, phase_id, doc_path, round, finding_id, type, file, line,
   criterion, test_caught, evidence, note, resolved_by, source, created_at)
SELECT id, workspace_task_id, phase_id, doc_path, round, finding_id, type, file, line,
       criterion, test_caught, evidence, note, resolved_by, source, created_at
  FROM review_findings;
DROP TABLE review_findings;
ALTER TABLE review_findings_new RENAME TO review_findings;
CREATE INDEX IF NOT EXISTS idx_review_findings_task ON review_findings(workspace_task_id, phase_id);
CREATE INDEX IF NOT EXISTS idx_review_findings_type ON review_findings(type);

CREATE TABLE IF NOT EXISTS review_handovers (
  id                INTEGER PRIMARY KEY,
  workspace_task_id INTEGER NOT NULL,
  phase_id          INTEGER NOT NULL,
  round             INTEGER NOT NULL,
  cause             TEXT NOT NULL CHECK (cause IN ('spec','executor','incomplete')),
  reason            TEXT NOT NULL DEFAULT '',
  created_at        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_review_handovers_task ON review_handovers(workspace_task_id);
