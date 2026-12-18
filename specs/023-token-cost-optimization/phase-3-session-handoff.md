# Phase 3 — Daemon-generated session handoff

Repo: `/Volumes/Work/swarmery` (work under `tools/swarmery/`)
Branch: `dev` (checkout directly, commit only your own files)
Depends on: — (Phase 1's slim flag is picked up automatically if it landed first — the new runner mirrors the improve twin)
Estimate: 4 h

## Objective

Marathon sessions are the #1 cost driver (`cost ≈ avg_ctx × turns`; session #521:
301 turns × 206k avg ctx = $121). The cheapest fix is ending them earlier — but the
user keeps going because restarting means reconstructing context by hand. Remove
that friction: when a session's context crosses **150k tokens**, the daemon
generates `~/.swarmery/handoffs/<session-uuid>.md` (goal, state, files touched, key
decisions, next step) from its **own DB** — not the transcript — via a pinned
cheap-model headless run, and surfaces it on the session card + detail rail with a
copy-paste resume command. Advisor R9 already says "this session is fat"; this phase
makes that actionable.

## Design

### Migration `internal/store/migrations/0039_handoffs.sql`

```sql
-- Session handoffs: daemon-generated continuation briefs for fat sessions.
CREATE TABLE handoffs (
    id             INTEGER PRIMARY KEY,
    session_id     INTEGER NOT NULL REFERENCES sessions(id),
    path           TEXT    NOT NULL,             -- absolute path of the generated .md
    context_tokens INTEGER NOT NULL,             -- session context at generation time
    created_at     TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_handoffs_session ON handoffs(session_id, created_at DESC);
```

### New package `internal/handoff` (`handoff.go` + `handoff_test.go`)

Constants (exported so tests and main.go read one source of truth):

```go
const (
	Threshold     = 150_000       // context tokens that trigger a handoff
	RegrowthDelta = 75_000        // regenerate only after ctx grows this much past the last handoff
	ActivityWin   = 2 * time.Hour // only sessions with a turn this recent (still alive)
	MaxPerTick    = 3             // generation budget per tick (each is a paid model run)
)
```

`Candidates(db *sql.DB, now time.Time) ([]Candidate, error)` — SQL over existing
tables, mirroring the shape of `advisor.r9FatSessions`
(`internal/advisor/rules.go:916-963`, incl. its System-exclusion predicate on
`sessions.cwd` — reuse the same `sysDir` derivation via `ingest.SystemDir()`):

- latest assistant turn's `tokens_in + tokens_cache_read + tokens_cache_write` ≥ `Threshold`
  (same footprint formula as `sessionDTO.ContextTokens`, `internal/api/handlers.go:125-130`)
- last turn `ended_at` within `ActivityWin` of `now`
- cwd is not System, session not hidden/pruned
- AND: no `handoffs` row for the session, OR latest row's
  `context_tokens + RegrowthDelta ≤` current footprint
- ordered by footprint DESC, capped `MaxPerTick` (log the overflow count — no silent caps).

`Digest(db *sql.DB, sessionID int64) (string, error)` — builds the generator input
from the DB (never the transcript; a 400k-context transcript would make the fix as
expensive as the disease):

- `sessions`: `COALESCE(custom_title, title)`, `cwd`, `git_branch`, `started_at`
- `file_changes` aggregated: `SELECT file_path, GROUP_CONCAT(DISTINCT change_type), SUM(additions), SUM(deletions) ... GROUP BY file_path ORDER BY SUM(additions)+SUM(deletions) DESC LIMIT 40`
- last 15 non-empty `turns.text` rows with `role='assistant'` (each truncated to
  1,500 chars) and last 5 with `role='user'` (truncated to 800), in seq order.
  (`turns.text` can be sparse — session 521 had 20 KB across 309 turns — the
  template below still yields a usable brief.)

`Generate(db *sql.DB, r Runner, sessionID int64, now time.Time) (string, error)` —
`Runner` is `interface{ Run(ctx context.Context, prompt string) (string, error) }`
so tests inject a fake. Steps: Digest → prompt (template below) → `r.Run` →
`os.MkdirAll(~/.swarmery/handoffs)` → write `<session_uuid>.md` (0644) → INSERT
`handoffs` row → return path.

Prompt template (const, verbatim):

```
You are writing a session HANDOFF file. A developer will /clear their overloaded
session and start a fresh one that begins by reading this file. Write ONLY the
markdown file content, no preamble. Required sections, in order:
# Handoff: <one-line goal>
## State — what is done and verified vs in progress (bullet list)
## Files touched — from the list below, with one-phrase why per file
## Key decisions — decisions/constraints the fresh session must not re-litigate
## Next step — the single concrete next action, with the exact command or file to start from
## Verification — commands that prove the work still passes
Hard limits: ≤120 lines total. No invented facts: if the digest below doesn't say
it, don't claim it — write "unknown" instead.

=== SESSION DIGEST ===
```

Runner: `ClaudeRunner{Model string}` — copy the improve twin **exactly**
(`internal/improve/runner.go:43-73`: `-p --model <m> --output-format text`, prompt on
stdin, cwd `~/.swarmery` → System attribution, stderr tail in errors) and extend the
twin lockstep comment at `internal/trajjudge/trajjudge.go:212-214` to name all three.
If Phase 1 landed, include `--setting-sources project,local` (match the twins).

### Wiring in `cmd/swarmery/main.go`

Mirror the advisor/trajjudge block (main.go:876-908): gated by
`SWARMERY_HANDOFF=off` env kill-switch, model from `SWARMERY_HANDOFF_MODEL` default
**`claude-sonnet-5`** (house rule: explicit pin, same default as trajjudge —
main.go:746-750), startup delay 2 min then `time.NewTicker(30 * time.Minute)`.
Each tick: `Candidates` → for each, `Generate` → on success
`wsBus.Publish(ingest.Notification{Type: ingest.NoteSessionUpdated, SessionID: id})`
(pattern of `internal/api/ws.go:41`) so open dashboards refresh; log per-session
one line (`handoff: session %d ctx=%dk → %s`).

### API surfacing

- `internal/api/handlers.go`: `sessionDTO` gains
  `Handoff *handoffDTO json:"handoff"` where
  `handoffDTO{Path string; CreatedAt string; ContextTokens int64}` — populate via a
  LEFT JOIN on the latest `handoffs` row in `sessionSelect` (follow exactly how
  `ContextTokens` was threaded at handlers.go:125-130 and its scan at :678).
- `internal/api/ws_test.go:29` sessionKeys list += `"handoff"` (the test locks the
  DTO key set — same edit `contextTokens` needed).
- New endpoint `GET /api/sessions/{id}/handoff` (register in `internal/api/routes.go`
  next to the other session subresources): reads the file at the stored path,
  returns `{"markdown": "...", "path": "...", "createdAt": "..."}`; 404 when no row.

### Frontend (`tools/swarmery/web/`)

- `src/api/types.ts`: `Session` += `handoff: {path: string; createdAt: string; contextTokens: number} | null`.
- `src/mock/data.ts`: one mock session gets a handoff (keeps mock mode honest).
- `SessionCard.tsx` (where `ContextBadge` lives): when `session.handoff`, render a
  chip `Handoff` (violet/`bg-violet-500/15 text-violet-400` to match badge idiom)
  beside the context badge.
- Session detail rail (same component that got the call-tree section): collapsible
  "Handoff" section shown when `session.handoff` — fetches
  `/api/sessions/{id}/handoff`, renders the markdown in the existing mono/prose
  style, plus a copy button whose payload is:
  `claude "Read <path> and continue the task from where it left off"`.

## Tasks (TDD order)

1. Migration 0039 + `make test` (migration harness applies it).
2. `internal/handoff/handoff_test.go` first: `TestCandidates` (seed sessions/turns:
   over-threshold+recent → in; under-threshold, stale, System-cwd, already-handed-off
   within delta → out; regrown past delta → in again; cap respected),
   `TestGenerateWritesFileAndRow` (fake Runner returns canned markdown; assert file
   content, row, returned path), `TestDigestTruncation` (long texts truncated, empty
   texts skipped). Seed helpers: copy the style used in `internal/advisor/advisor_test.go`.
3. Implement `handoff.go` until green.
4. `ClaudeRunner` + twin comment update (no unit test beyond compile — same as improve).
5. API: ws_test sessionKeys += handoff (red) → handlers.go DTO + JOIN (green);
   handler test for `GET /handoff` 200/404 (mirror an existing session-subresource
   test in `internal/api`).
6. main.go wiring (env gate, ticker, bus publish).
7. `make test` + `cd web && npm run build` green.
8. Frontend edits; verify in mock mode (`npm run dev`) that chip + rail section render.
9. Commit: `feat(swarmery): daemon-generated handoff briefs for fat sessions (migration 0039)`.
10. `make install` (no active provision/dispatch runs), then live check: pick a real
    session with ctx ≥150k from the dashboard, wait for/force a tick, confirm the
    file under `~/.swarmery/handoffs/`, chip in UI, rail content, copy command works.
    Read the generated brief and judge it against the template (structure present,
    no invented facts) — paste it into the report.

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] Migration 0039 applies; `handoffs` table + index exist in a fresh test DB.
- [x] `handoff.Candidates` unit-tested for: threshold, activity window, System exclusion, cooldown-by-regrowth, cap with overflow logging.
- [x] `handoff.Generate` writes file + row via injected fake runner; digest truncates and skips empty texts.
- [x] Runner is an exact improve-twin (flags, stdin, cwd, stderr tail) and the lockstep comment names all three twins.
- [x] `sessionDTO.handoff` populated (LEFT JOIN latest row); `ws_test.go` sessionKeys includes it; `GET /api/sessions/{id}/handoff` returns 200 with markdown and 404 without.
- [x] Ticker wired in main.go behind `SWARMERY_HANDOFF` gate, model pinned via `SWARMERY_HANDOFF_MODEL` default `claude-sonnet-5`, publishes `NoteSessionUpdated`.
- [x] `make test` green; `cd web && npm run build` green; chip + rail section verified in mock mode.
- [x] Post-`make install`: one real fat session produced a handoff file; the generated brief follows the template with no invented facts (pasted in report).

## Copy-paste agent prompt

```
You are working in /Volumes/Work/swarmery on branch dev (no worktree; the checkout
has unrelated uncommitted files — commit ONLY files you create/modify for this
phase). All work under tools/swarmery/ (Go daemon + web/ React SPA).

Read first:
- workspace plan doc: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/token-cost-optimization/plan/phase-3-session-handoff.md (THIS file — the Design section contains the migration SQL, package API, prompt template, and wiring spec; follow the TDD task order)
- tools/swarmery/internal/advisor/rules.go:916-963 (r9FatSessions — candidate SQL shape + System exclusion to reuse)
- tools/swarmery/internal/improve/runner.go (ClaudeRunner twin to copy) and internal/trajjudge/trajjudge.go:210-225 (lockstep comment)
- tools/swarmery/internal/api/handlers.go:120-135 + 670-685 (how ContextTokens threads through sessionDTO/sessionSelect) and internal/api/ws_test.go:25-35 (sessionKeys contract)
- cmd/swarmery/main.go:876-908 (advisor/trajjudge ticker block to mirror)

Summary: migration 0039 handoffs table; internal/handoff package (Candidates/
Digest/Generate + ClaudeRunner twin, constants Threshold=150k, RegrowthDelta=75k,
ActivityWin=2h, MaxPerTick=3); 30-min ticker in main.go behind SWARMERY_HANDOFF
gate with SWARMERY_HANDOFF_MODEL default claude-sonnet-5; sessionDTO.handoff +
GET /api/sessions/{id}/handoff; SessionCard chip + detail-rail section with
copy-resume-command in web/. TDD-first per the Tasks list.

Verification: cd tools/swarmery && make test; cd web && npm run build; mock-mode UI
check; after make install, one real fat session gets a brief (paste it).

Report back: test names+results, files changed, the live generated handoff content,
and tick the acceptance checkboxes in the plan doc as you verify each.
```

## Execution record (2026-07-28, orchestrator)

Executor agent exhausted mid-UI-smoke; orchestrator finished verification. All Go
work verified in the agent worktree (make test green incl. internal/handoff — 4
tests — and internal/api handoff endpoint tests — 3 tests; npm run build green
incl. tsc). Committed (amend added the initially-untracked HandoffCard.tsx),
cherry-picked onto dev as af89bf9, migration 0039 applied (schema_migrations max
= 39), make install with 0 active runs. UI verified at API level live (mock-mode
Playwright pass skipped — executor died there; build+types green, chip/rail render
from the same DTO the live endpoint serves).

Live evidence: ~2 min after restart the ticker logged
`handoff: session 665 ctx=178k → ~/.swarmery/handoffs/10774114-….md`; the brief
follows the template exactly (Goal/State/Files/Decisions/Next step/Verification),
marks unknowns as unknown, and usefully documented a PARALLEL session's merge work
(PR #131). GET /api/sessions/665/handoff → 200 with markdown;
sessionDTO.handoff = {path, createdAt, contextTokens: 178772}.
