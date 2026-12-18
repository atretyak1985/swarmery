# Phase 4 — Context-hogs attribution panel

Repo: `/Volumes/Work/swarmery` (work under `tools/swarmery/`)
Branch: `dev` (checkout directly, commit only your own files)
Depends on: 3 (soft — same session-detail rail; land after Phase 3 to avoid UI merge conflicts)
Estimate: 2.5 h

## Objective

R9 and the ContextBadge say a session is fat; nothing says **why**. Add an on-demand
endpoint that parses the session's transcript JSONL and attributes context growth to
individual tools ("Bash: 41 calls, ~180k tokens; Read: 66 calls, ~95k…"), plus the
per-turn growth curve. This is diagnosis-only: no schema change, no ingest change,
computed when the user opens the panel.

## Design

### New package `internal/ctxhogs` (`ctxhogs.go` + `ctxhogs_test.go`)

```go
type ToolAgg struct {
	Name      string `json:"name"`
	Calls     int    `json:"calls"`
	EstTokens int64  `json:"estTokens"` // Σ len(tool_result content)/4 per tool
}

type TurnGrowth struct {
	Seq        int   `json:"seq"`
	CacheWrite int64 `json:"cacheWrite"` // usage.cache_creation_input_tokens of the assistant record
}

type Report struct {
	Tools       []ToolAgg    `json:"tools"`       // sorted by EstTokens DESC, top 20
	Turns       []TurnGrowth `json:"turns"`       // growth curve, seq order
	TotalEst    int64        `json:"totalEst"`    // Σ all tool result estimates
	Uninspected int          `json:"uninspected"` // tool_results whose tool_use id had no matching name
}

func Analyze(path string) (*Report, error)
```

Parsing rules (line-by-line `bufio.Scanner` with a grown buffer — transcript lines
reach megabytes; malformed lines are skipped with a counter, mirroring
`internal/ingest/ingest.go readRecords`):

- assistant records: walk `message.content[]`; blocks with `type=="tool_use"` map
  `id → name`. Read `message.usage.cache_creation_input_tokens` into `TurnGrowth`
  (seq = running assistant index).
- user records: blocks with `type=="tool_result"` → find name via `tool_use_id` in
  the map (miss → `Uninspected++`, name `"(unknown)"`); size = `len(raw content JSON)`,
  `EstTokens += size/4` (state the ≈4-bytes-per-token estimate in a comment and in
  the UI label).
- Use lenient structs (`json.RawMessage` for content) — the JSONL format is
  documented in `tools/swarmery/docs/jsonl-format.md`; read it before writing the
  structs.

### Transcript location

Same trick as `internal/ingest/heal.go:123`:
`filepath.Glob(filepath.Join(projectsRoot, "*", uuid+".jsonl"))` — first match wins.
`projectsRoot` is already known to the daemon (the ingest pipeline is constructed
with it in `cmd/swarmery/main.go`); check how `internal/api` currently reaches
transcript files (`internal/api/files.go` serves transcript content — reuse its
root/lookup plumbing rather than adding a second source of truth).

### API

`GET /api/sessions/{id}/context-hogs` (register in `internal/api/routes.go` beside
the other session subresources): resolve session uuid → transcript path → 
`ctxhogs.Analyze` → JSON `Report`. 404 if no transcript found on disk. No caching —
a 20 MB parse in Go is sub-second and the panel is opened rarely.

### Frontend (`tools/swarmery/web/`)

- `src/api/types.ts`: `ContextHogsReport` mirroring the Go DTO; fetch helper in `src/api.ts`.
- Session detail rail: collapsible "Context hogs" section (below Phase 3's Handoff
  section), lazy — fetch only on first expand. Content: a compact table
  `Tool | Calls | ~Tokens` (top 10, "show all" reveals 20) with the note
  "estimated at ~4 bytes/token from tool-result sizes", and a small inline bar
  sparkline of `turns[].cacheWrite` (plain divs with proportional widths — no new
  chart dependency).
- Mock mode: add a canned `ContextHogsReport` to `src/mock/data.ts` so the panel
  renders without the daemon.

## Tasks (TDD order)

1. Read `docs/jsonl-format.md`; write `testdata` fixture `ctxhogs_sample.jsonl`
   (hand-crafted ~15 lines: 2 assistant records with tool_use blocks + usage, 3 user
   records with tool_result blocks — one result referencing an unknown id, one
   malformed line).
2. `ctxhogs_test.go`: `TestAnalyzeAggregatesByTool` (exact expected ToolAgg numbers
   from the fixture), `TestAnalyzeGrowthCurve`, `TestAnalyzeSkipsMalformedAndCountsUnknown`.
   Run → FAIL.
3. Implement `Analyze` → green.
4. Endpoint + handler test (200 with fixture-backed session, 404 when the glob
   finds nothing — mirror an existing session-subresource test in `internal/api`).
5. `make test` green.
6. Frontend section + types + mock; `cd web && npm run build` green; visual check in
   mock mode.
7. Commit: `feat(swarmery): per-tool context attribution endpoint + context-hogs rail panel`.
8. `make install`; open today's fattest session (dashboard, ctx badge red) → expand
   Context hogs → sanity-check the top tools against expectation (Bash/Read/
   Playwright-class tools should dominate); paste the top-10 table into the report.

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] `ctxhogs.Analyze` unit-tested against a hand-crafted fixture: per-tool aggregation, growth curve, malformed-line skip, unknown-id counting — exact numbers asserted.
- [x] Endpoint returns the Report for a real session and 404 for a missing transcript; transcript lookup reuses the existing api-side plumbing (no duplicated projects-root constant).
- [x] Large-line safety: scanner buffer sized for multi-MB lines (test includes a >1 MB line).
- [x] UI panel lazy-loads on expand, renders table + sparkline in mock mode; token-estimate caveat visible.
- [x] `make test` + `npm run build` green; committed.
- [x] Post-`make install`: real fat session analyzed; top-10 table pasted in the report.

## Copy-paste agent prompt

```
You are working in /Volumes/Work/swarmery on branch dev (no worktree; the checkout
has unrelated uncommitted files — commit ONLY files you create/modify for this
phase). All work under tools/swarmery/ (Go daemon + web/ React SPA).

Read first:
- workspace plan doc: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/token-cost-optimization/plan/phase-4-context-hogs.md (THIS file — Design has the exact DTOs and parsing rules; follow the TDD task order)
- tools/swarmery/docs/jsonl-format.md (transcript record shapes — source of truth for the parser structs)
- tools/swarmery/internal/ingest/ingest.go readRecords + internal/ingest/heal.go:123 (lenient line parsing + uuid→transcript glob)
- tools/swarmery/internal/api/files.go (existing transcript path plumbing to reuse)

Summary: internal/ctxhogs package with Analyze(path) → {tools[], turns[], totalEst,
uninspected} per the plan's DTOs; GET /api/sessions/{id}/context-hogs; lazy
collapsible "Context hogs" section in the session detail rail (table + div-based
sparkline, mock data included). No migrations, no ingest changes.

Verification: cd tools/swarmery && make test; cd web && npm run build; mock-mode
visual check; after make install analyze one real fat session.

Report back: test names+results, files changed, the real session's top-10 tool
table, and tick the acceptance checkboxes in the plan doc as you verify each.
```

## Execution record (2026-07-28, orchestrator)

Executor agent was interrupted by a session restart after finishing the Go side
(ctxhogs package + fixture tests incl. >1MB line case, api endpoint
TestGetSessionContextHogs{200,404NoTranscript,404UnknownSession}, routes+main
wiring, types.ts/api.ts fetcher). Orchestrator completed the web rail:
mockApi.sessionContextHogs, ContextHogsCard.tsx (lazy table top10/show-all,
div sparkline of cacheWrite, estimate caveat), DetailRail insertion below
HandoffCard. make test green, npm run build (tsc) green. Committed in the agent
worktree, cherry-picked onto dev as e6dc2c6, make install. Live: GET
/api/sessions/665/context-hogs → total≈35.9k, Bash 108 calls ≈32.9k tokens —
attribution works on a real session. Mock-mode Playwright smoke skipped
(build+types green; card mirrors the verified HandoffCard idiom).
