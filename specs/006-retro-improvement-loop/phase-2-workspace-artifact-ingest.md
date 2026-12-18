# Phase 2 — Workspace Artifact Ingest + Evals Import

- **Repo**: /Volumes/Work/swarmery (module `tools/swarmery`)
- **Branch**: `feat/retro-artifact-ingest` (from `main` after phase 1 merges)
- **Depends on**: phase-1 (Retro page + `internal/api/retro.go` exist)
- **Estimate**: ~2 days

## Objective

Close the gap between SQLite telemetry and workspace artifacts: parse `phases/09-retrospective.md`, `ORCHESTRATION.md` and `logs/agents.md` from every task dir during the existing `wsingest` scan into new tables; import promptfoo eval results into the empty `eval_runs`/`eval_results` tables; surface lessons feed, estimation accuracy, and per-agent re-dispatch rate on the Retro page.

## Design

### Migration — `internal/store/migrations/0017_retro.sql`

(Renumber to next free if another branch takes 0017 first.)

```sql
-- Artifact parse bookkeeping: skip unchanged files on rescan.
CREATE TABLE task_artifacts (
  task_id      INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  kind         TEXT    NOT NULL CHECK (kind IN ('retro','orchestration','agents_log')),
  path         TEXT    NOT NULL,
  content_hash TEXT    NOT NULL,          -- SHA-256 of raw file bytes
  parsed_at    TEXT    NOT NULL,
  PRIMARY KEY (task_id, kind)
);

-- One row per parsed phases/09-retrospective.md.
CREATE TABLE task_retros (
  id              INTEGER PRIMARY KEY,
  task_id         INTEGER NOT NULL UNIQUE REFERENCES tasks(id) ON DELETE CASCADE,
  estimated_hours REAL,                   -- Metrics table "Duration" row, NULL if unparsable
  actual_hours    REAL,
  variance_pct    REAL,
  ingested_at     TEXT NOT NULL
);

CREATE TABLE retro_lessons (
  id       INTEGER PRIMARY KEY,
  retro_id INTEGER NOT NULL REFERENCES task_retros(id) ON DELETE CASCADE,
  seq      INTEGER NOT NULL,
  title    TEXT    NOT NULL,
  body     TEXT,
  action   TEXT
);

-- "Process Improvements" table rows from the retro doc.
CREATE TABLE retro_improvements (
  id       INTEGER PRIMARY KEY,
  retro_id INTEGER NOT NULL REFERENCES task_retros(id) ON DELETE CASCADE,
  text     TEXT NOT NULL,
  priority TEXT, owner TEXT, status TEXT
);

-- "## Loop {N} — corrected instructions" sections from ORCHESTRATION.md.
CREATE TABLE task_loops (
  id          INTEGER PRIMARY KEY,
  task_id     INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  loop_n      INTEGER NOT NULL,
  failed      TEXT,        -- "- Failed:" line value
  brief_delta TEXT,        -- "- Brief delta:" line value
  UNIQUE (task_id, loop_n)
);

-- Rows of the logs/agents.md delegation ledger.
CREATE TABLE task_delegations (
  id       INTEGER PRIMARY KEY,
  task_id  INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  seq      INTEGER NOT NULL,
  agent    TEXT    NOT NULL,   -- normalized: strip leading '@', strip 'core:' prefix
  phase    TEXT, verdict TEXT, artifact TEXT,
  UNIQUE (task_id, seq)
);
CREATE INDEX idx_task_delegations_agent ON task_delegations(agent);
```

### Ingest — new file `internal/wsingest/artifacts.go` (+ `artifacts_test.go`)

Called from `Scanner.upsertTask`'s caller for every card dir (both `working/` and `archive/`), after the task row upsert (`wsingest.go:617`). Contract identical to the card parser: **tolerant, never fails the scan** — a malformed file logs one warn and is skipped; `content_hash` gate makes rescans cheap (read file, hash, compare to `task_artifacts`, parse only on change; delete+reinsert child rows inside one tx).

Parsers (source formats are produced by `plugins/core` templates/agents — anchors below):

1. **`phases/09-retrospective.md`** (template: `plugins/core/templates/working/phases/09-retrospective.template.md`)
   - Metrics: find the row matching `(?i)^\|\s*\*{0,2}duration\*{0,2}\s*\|` in the first markdown table; cells 2–4 parsed with `([0-9.]+)\s*h` and `(-?[0-9.]+)\s*%`.
   - Lessons: section heading matched by `(?i)^#{2,3}.*lessons learned`; each `### Lesson N: <title>` starts an entry; body = lines until next `###`/`##`/`---`; `action` = value of a `**Action**:` line if present.
   - Improvements: section heading `(?i)^#{2,3}.*process improvements`; parse subsequent table rows `| text | priority | owner | status |`, skipping the header/divider and rows whose text is empty or a `{{...}}` placeholder.
2. **`ORCHESTRATION.md`** (spec: `plugins/core/agents/tech-lead.md:100–118`)
   - Sections matched by `(?i)^##\s*loop\s+(\d+)`; within a section capture `- Failed:` and `- Brief delta:` line remainders (trim, cap at 2000 chars).
3. **`logs/agents.md`** (created by `plugins/core/bin/agent-work.sh:137` with header `| Агент | Фаза | Вердикт | Артефакт |`; tolerate the English `| Agent | Phase | Verdict | Artifact |` too)
   - Parse all 4-column table rows after the divider; normalize agent: strip `@`, strip `core:` prefix, lowercase.

Add parsed counts to `wsingest.Stats` (`Retros, Loops, Delegations int`) and include them in `Stats.String()` (`wsingest.go:83`).

**Fixture**: extend the existing wsingest test workspace fixture with one task dir containing all three artifacts (realistic content, including one `{{PLACEHOLDER}}` row that must be skipped and one malformed table row). Tests assert row counts, duration parse (`6h/8h/+33%`), hash-gate no-op on second scan, and re-parse after file change.

### Evals import — `cmd/swarmery` subcommand `evals-import`

`swarmery evals-import --agent <name> <path/to/promptfoo-results.json>`:

- Map: one promptfoo run file → one `eval_suites` row per (agent, suite name = results file's config description or `"promptfoo"`), one `eval_runs` row (passed/failed counts, started/finished from file timestamps), one `eval_results` row per test case (`status` pass|fail|error, `notes` = assertion failure reason truncated to 500 chars). `agent_version_id` = the agent's `current_version_id` at import time (NULL if agent unknown — warn, still import with `agent_id` NULL is NOT allowed by schema, so unknown agent = hard error listing known agent names).
- Idempotency: skip if an `eval_runs` row with identical (suite_id, started_at) exists.
- Test with a checked-in fixture `internal/store/testdata/promptfoo-results.json` trimmed from a real `evals/` run (redact prompts to a few lines).

### API — extend `internal/api/retro.go`

```go
mux.HandleFunc("GET /api/retro/lessons", h.retroLessons) // ?from&to&project → lessons joined to tasks (title, action, task external_id, date), newest first, limit 100
mux.HandleFunc("GET /api/retro/tasks", h.retroTasks)     // ?from&to&project → per-task: external_id, title, estimated/actual/variance, loops count, delegations count, verdict split
```

Extend `retroAgents` response rows with:

- `re_dispatch_rate`: from `task_delegations` — share of a given agent's ledger rows whose `verdict` matches `(?i)re-?dispatch|fail|reject` (computed in SQL with LIKE variants, refined in Go).
- `eval`: latest `eval_runs` passed/failed for the agent (NULL when none).

### UI — extend `web/src/pages/Retro.tsx`

1. **Lessons feed** — new section: reverse-chron list of lessons (title, action chip, task id link-styled text, date). Filter box (client-side substring).
2. **Estimation accuracy** — small table from `/api/retro/tasks`: task, est/actual hours, variance badge (green ≤±20%, amber ≤±50%, red beyond), loops count.
3. **Scorecards** gain two chips: `re-dispatch {pct}` (red >25%) and `evals {passed}/{total}` when present.

Types: `RetroLessonsResp`, `RetroTaskRow` in `web/src/api/types.ts`.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/retro-artifact-ingest off main (phase 1 merged). Work only inside tools/swarmery.

Read first:
- tools/swarmery/internal/wsingest/wsingest.go (whole file — tolerant-parse contract, Scan loop, upsertTask :617, Stats :83) and wsingest_test.go (fixture layout)
- plugins/core/templates/working/phases/09-retrospective.template.md (retro doc shape)
- plugins/core/agents/tech-lead.md lines 100–122 (ORCHESTRATION.md + Loop section spec)
- plugins/core/bin/agent-work.sh line 137 (agents.md ledger header)
- tools/swarmery/internal/store/migrations/0016_session_custom_title.sql (migration style), internal/store/store.go (migration runner)
- tools/swarmery/internal/api/retro.go + retro_test.go (phase 1 output)
- tools/swarmery/cmd/swarmery (existing subcommand wiring)

Tasks:
1. Add migration internal/store/migrations/0017_retro.sql exactly as specified in plan/phase-2-workspace-artifact-ingest.md (renumber if 0017 is taken).
2. Create internal/wsingest/artifacts.go: hash-gated tolerant parsers for 09-retrospective.md (duration metrics row, Lessons Learned entries, Process Improvements table), ORCHESTRATION.md Loop sections, logs/agents.md ledger rows; wire into the scan for both working/ and archive/ card dirs; extend Stats. Never fail the scan on bad input — warn and skip.
3. Create internal/wsingest/artifacts_test.go with a workspace fixture task dir containing all three artifacts incl. a {{PLACEHOLDER}} row and a malformed row; assert parse results, hash-gate no-op, re-parse on change.
4. Add cmd/swarmery subcommand evals-import per the plan (fixture: internal/store/testdata/promptfoo-results.json); unknown agent name = hard error listing known agents.
5. Extend internal/api/retro.go: GET /api/retro/lessons, GET /api/retro/tasks, and add re_dispatch_rate + eval fields to retroAgents rows. Extend retro_test.go accordingly.
6. Extend web/src/pages/Retro.tsx: Lessons feed section, Estimation accuracy table, re-dispatch + evals chips on scorecards; add RetroLessonsResp/RetroTaskRow types.
7. Verify: cd tools/swarmery && make test && cd web && npm run build. Paste go test ./internal/wsingest ./internal/api output.

Report back: files changed, migration number used, parser edge cases handled, test output excerpt. Do NOT modify plugins/** templates; parsers adapt to them, not vice versa.
```

## Acceptance criteria

- [ ] Rescan of a workspace fixture fills `task_retros`/`retro_lessons`/`retro_improvements`/`task_loops`/`task_delegations`; second scan is a hash-gated no-op (assert in test)
- [ ] Malformed/placeholder artifact content never aborts a scan (test proves warn-and-skip)
- [ ] `swarmery evals-import` populates `eval_suites`/`eval_runs`/`eval_results` from the fixture; re-import is idempotent
- [ ] `/api/retro/lessons` and `/api/retro/tasks` covered by tests; `retroAgents` rows expose `re_dispatch_rate` and `eval`
- [ ] Retro page shows lessons feed + estimation table + new scorecard chips; `make test` and `npm run build` green; coverage ≥ 70%
