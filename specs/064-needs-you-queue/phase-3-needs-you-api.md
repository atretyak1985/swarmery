# Phase 3 — Needs-you API endpoint
Status: Pending
**Covers:** SC-4
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/needs-you-p3-api` off `main` (after phases 1 and 2 merged) · **Depends on:** 1, 2 · **Estimate:** 0.5 day

## Goal

`GET /api/needs-you` returns every thing currently blocked on the operator, one list, oldest blocker first.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/api/needs_you.go`, `tools/swarmery/internal/api/needs_you_test.go`
- Modify the route table where `GET /api/approvals` is registered (find with `grep -n '"GET /api/approvals' /Volumes/Work/swarmery/tools/swarmery/internal/api/*.go`)
- Modify `tools/swarmery/web/src/api/types.ts` (add `NeedsYouItem`, `NeedsYouResponse`) and the web API client file that holds `listApprovals` (find with `grep -rn "api/approvals" /Volumes/Work/swarmery/tools/swarmery/web/src/api`) — add `getNeedsYou(project?)`
- Modify `tools/swarmery/docs/` API reference only if one lists endpoints (grep `api/approvals` under `tools/swarmery/docs`)

## Implementation Details

```go
type replySuggestion struct { // filled by phase 4; always null in this phase
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Recommended string   `json:"recommended"`
}
type needsYouItem struct {
	Kind            string           `json:"kind"` // approval | question | prod_deploy_local | awaiting_reply | failed
	SessionID       int64            `json:"sessionId"`
	SessionUUID     string           `json:"sessionUuid"`
	SessionName     string           `json:"sessionName"` // COALESCE(custom_title, title, session_uuid[:8])
	ProjectSlug     string           `json:"projectSlug"`
	RequestID       *int64           `json:"requestId"`   // approval/question/prod_deploy_local
	ToolName        string           `json:"toolName"`
	Preview         string           `json:"preview"`     // ≤200 chars: tool arg (argOf) or question text
	Question        string           `json:"question"`    // awaiting_reply: last paragraph of last assistant prose, ≤600 chars
	AsksQuestion    bool             `json:"asksQuestion"`// '?' in that paragraph — display hint only
	BlockingSince   string           `json:"blockingSince"`
	BlockingSeconds int64            `json:"blockingSeconds"`
	TermFocusURL    *string          `json:"termFocusUrl"`
	Suggestion      *replySuggestion `json:"suggestion"`
}
// GET /api/needs-you?project=<slug|id|name>  → {"items":[…],"generatedAt":"…"}
```
Sources (each one query, all honour `scopeFilter(r)` from `internal/api/scope.go`; archived projects NOT filtered, same invariant as `listApprovals`):
1. `approval` / `question` — `permission_requests.status='pending'`; `question` when `tool_name='AskUserQuestion'`; `blockingSince = requested_at`.
2. `prod_deploy_local` — `risk_class='prod-deploy' AND resolved_via='local-only'` AND `requested_at >= COALESCE(sessions.ended_at,'')` (no transcript activity since the hand-off) AND requested within 24h; `blockingSince = requested_at`.
3. `awaiting_reply` — `sessions.status='awaiting_reply'`; `blockingSince = ended_at`; question from the newest main-thread assistant turn's `text` (`agent_name IS NULL`, last paragraph = text after the final blank line, trimmed).
4. `failed` — sessions with `ended_at` within 24h AND (`outcome='fail'` OR (`status IN ('active','idle','awaiting_reply') AND proc_state='dead'`)); the second clause mirrors the notch's `erroredSessions` (`tools/notch/Sources/SwarmeryNotch/Core/AttentionModel.swift:100`); `blockingSince = ended_at`.
Sort by `blockingSince` ascending, tie-break kind order approval < question < prod_deploy_local < awaiting_reply < failed, then id. A session appearing as both `awaiting_reply` and `failed` is emitted once, as `failed`. Put the pure helpers (`lastParagraph`, `sortItems`, `dedupe`) in `needs_you.go` and unit-test them directly.

## Copy-paste Agent Prompt

```
You are implementing phase 3 of the needs-you-queue plan in /Volumes/Work/swarmery (tools/swarmery).
Phases 1 (sessions.entrypoint + status 'awaiting_reply') and 2 (permission_requests.risk_class, resolved_via 'local-only')
are merged on main. Fresh worktree: git worktree add ../swarmery-p3 -b feat/needs-you-p3-api main

READ FIRST: tools/swarmery/internal/api/approvals.go (listApprovals: local query + scopeFilter pattern),
tools/swarmery/internal/api/scope.go, tools/swarmery/internal/approvals/toolarg.go (argOf for previews),
tools/swarmery/internal/api/overview_test.go (handler test seeding style), tools/swarmery/internal/ingest/status.go
(lastTurnAwaitsReply from phase 1), tools/notch/Sources/SwarmeryNotch/Core/AttentionModel.swift (erroredSessions).
Design: this phase doc, Implementation Details.

TASKS
1. needs_you.go: DTOs, four source queries, dedupe, sort, handler; register GET /api/needs-you.
2. Tests (needs_you_test.go): seed one of each kind with distinct timestamps → response order is oldest-first and
   kinds are correct; pending AskUserQuestion → kind question; prod-deploy row with later transcript activity → absent;
   failed+awaiting same session → one item kind failed; ?project= scoping excludes other projects; archived project's
   pending approval still listed; suggestion is null; lastParagraph unit cases (no blank line, trailing whitespace, >600 chars).
3. Web types + client function only (no UI). Biome only, NEVER npx prettier.

DO NOT: add a WS event type; add any write endpoint; deliver replies; call claude.

VERIFY:
  go -C /Volumes/Work/swarmery-p3/tools/swarmery test ./internal/api -run NeedsYou
  make -C /Volumes/Work/swarmery-p3/tools/swarmery test
  npm --prefix /Volumes/Work/swarmery-p3/tools/swarmery/web run build

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, an example JSON response from the test, test count. No push/PR unless told.
```

## Dependencies

Phase 1 (status value, entrypoint) and phase 2 (risk_class, local-only via) merged.

## Acceptance Criteria

- [x] `grep -n "/api/needs-you" /Volumes/Work/swarmery/tools/swarmery/internal/api/*.go` shows the route registration.
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api -run NeedsYou` passes, covering ordering, all five kinds, dedupe, scoping and archived-project visibility.
- [x] `grep -n "NeedsYouItem" /Volumes/Work/swarmery/tools/swarmery/web/src/api/types.ts` matches and `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` exits 0.
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0.

## Notes

Read-only endpoint; it adds no polling load beyond what the web view triggers on WS frames.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T12:00:00Z
areas: [internal/api, web/src/api]
files: [internal/api/needs_you.go, internal/api/needs_you_test.go, web/src/api/types.ts]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["route registration file differs from approvals.go", "turns.text last paragraph empty for tool-only turns"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-10-06T00:00:00Z
areas: [internal/api, internal/approvals, web/src/api]
files: [internal/api/needs_you.go, internal/api/needs_you_test.go, internal/api/routes.go, internal/approvals/toolarg.go, web/src/api/types.ts, web/src/api.ts]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["argOf is unexported in internal/approvals — needs a 3-line exported wrapper (file outside the plan's list)", "web client lives in web/src/api.ts, not web/src/api/", "make test flakes under load in dispatch/toolproc/phaserun"]
confidence: 0.8
```

## Completion Report

**Shipped** — `GET /api/needs-you`: one list, oldest first, of everything blocked on the operator — `approval`, `question` (pending `AskUserQuestion`), `prod_deploy_local` (handed to the terminal, still unanswered), `awaiting_reply`, `failed`. 6 files, +796: `internal/api/needs_you.go` (new, 372), `needs_you_test.go` (new, 8 tests), `routes.go` (+4), `approvals/toolarg.go` (exported `ArgOf`), `web/src/api/types.ts` (`NeedsYouItem` etc.), `web/src/api.ts` (`getNeedsYou`). No migration, no new WS event, no write path. Commit and PR: pending operator approval.

**Verification** (reconciled tree `/Volumes/Work/swarmery-wt-needs-you-p3`, base `1804dd3f`)
- `go test -count=1 ./internal/api -run NeedsYou -v` → 8/8 PASS (after the controller's query tweak).
- `make -C tools/swarmery test` → exit 0, 94 packages ok (quiet machine). The executor's loaded run failed only in untouched `claudeprobe`, `toolproc`, `usage`; each passed alone.
- `npm ci && npm run build` (web) → exit 0.
- Review: PASS on spec and quality (no cross-project leak via `?project=`, preview no wider than `/api/approvals`, `items` is `[]` never `null`).

**Deviations**
- Exported `approvals.ArgOf` instead of copying the deny-by-default tool→field list.
- Web client lives in `web/src/api.ts` (where the approvals client is), not `web/src/api/`.
- `awaiting_reply`/`failed` skip hidden sessions; requests are not filtered on `hidden` (matches `listApprovals`).
- Questions over 600 chars keep the tail; ties break on requestId, then sessionId.
- Controller: added `pr.status = 'resolved_elsewhere'` to the prod-deploy query so it uses `idx_pr_pending` instead of a full scan (reviewer finding).

**Deferred / follow-ups**
- `acctops/move.go:201-202` lets an `awaiting_reply` session with unknown or orphaned process be moved to another account without `--force` — small follow-up fix after the plan.
- `sessions` scans on `ended_at` have no index (small table today).

**Blocked calls**
- Executor: one `git -C` refused by the worktree guard (re-run without `-C`); biome from the repo root matched no files (used `npm run lint`).
- Controller: none.

**Delegation cost**
- implementation-agent: ~11.3 min wall-clock.
- code-reviewer: ~1.2 min.

**What would have made this cheaper** — a phase doc naming `web/src/api.ts` and noting that `argOf` is package-private would have saved the executor its discovery turns.
