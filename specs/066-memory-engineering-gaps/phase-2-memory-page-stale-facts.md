# Phase 2 — Memory page: Stale facts panel
Status: Done
**Covers:** SC-4
Repo: `/Volumes/Work/swarmery` · Branch: `feat/memory-stale-ui` (branched from `feat/memory-stale-lint`) · Depends on: 1 · Estimate: S (30-90m)

## Goal

Show the phase-1 lint report on the project Memory page so the operator sees stale facts where they edit them.

## Files to Create
- `tools/swarmery/web/src/pages/memory/StaleFactsPanel.tsx` — presentational component.
- `tools/swarmery/web/src/pages/memory/StaleFactsPanel.test.tsx` — vitest + RTL.

## Files to Modify
- `tools/swarmery/web/src/api/types.ts` — `MemoryLintFinding`, `MemoryLintReport` beside `MemoryConsolidatePlan` (line ~1455).
- `tools/swarmery/web/src/api/index.ts` — `fetchMemoryLint(slugOrId)` beside `consolidateMemory`.
- `tools/swarmery/web/src/pages/Memory.tsx` — load the report with the file list; render the panel above the file groups; clicking a finding selects that file (`setSelected(path)`).

## Implementation Details

```ts
export interface MemoryLintFinding { file: string; lineNo: number; pr: number; claim: string; mergeSha: string; mergedAt: string }
export interface MemoryLintReport { dir: string; project: string; files: number; claims: number; findings: MemoryLintFinding[] }
```

Panel contract: header "Stale facts" + count chip; one row per finding: `basename(file):lineNo`, `PR #n`,
`merged <fmtAgo(mergedAt)>`, the claim text in mono truncated to one line; row is a `<button>` calling
`onOpen(file)`. Empty state text: "No stale facts found". Loading/error states reuse `Loading`/`ErrorBox`
from `../components/ui`. Keyboard: rows are buttons, so focus/enter work by default. No new colours:
reuse the existing warning token the Memory page uses for the consolidate banner.

`Memory.tsx`: `fetchMemoryLint` is called in the same effect as `fetchMemoryList`; a lint failure must not
block the file list (independent error state). `onOpen(file)` sets `selected` to the finding's absolute
`file` path (the list's `path` handle is the same absolute path, see `memoryFileDTO.Path`).

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — work ONLY in a fresh worktree branched from phase 1's branch:
  git worktree add /Volumes/Work/swarmery-wt/memory-stale-ui -b feat/memory-stale-ui feat/memory-stale-lint
Phase doc (tick it as you go): /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/07/memory-engineering-gaps/plan/phase-2-memory-page-stale-facts.md
Read first for conventions: tools/swarmery/web/src/pages/Memory.tsx, tools/swarmery/web/src/pages/inbox/HandledList.tsx (+ .test.tsx)
for the list/button pattern and test style, tools/swarmery/web/src/api/types.ts (lines 1400-1500), tools/swarmery/web/src/api/index.ts
(search consolidateMemory), tools/swarmery/internal/api/memory_lint.go for the JSON shape. The formatter is biome — never run prettier.
Tasks:
1. Write the posterior forecast block into the phase doc before your first edit.
2. Add the two types and fetchMemoryLint.
3. Create StaleFactsPanel (+ test: renders N rows, empty state text, clicking a row calls onOpen with the file path).
4. Wire it into Memory.tsx above the file groups; a lint error shows inside the panel only.
Verify (file-backed):
  npm --prefix /Volumes/Work/swarmery-wt/memory-stale-ui/tools/swarmery/web run build
  npm --prefix /Volumes/Work/swarmery-wt/memory-stale-ui/tools/swarmery/web test -- --run StaleFactsPanel
  npm --prefix /Volumes/Work/swarmery-wt/memory-stale-ui/tools/swarmery/web test -- --run
TICK CONTRACT: flip Status: to In progress at start; tick each checkbox in the phase doc the moment its
verification passes (one edit per task); when the last is ticked fill ## Completion Report (≤50 lines, with
Blocked calls, Delegation cost, What would have made this cheaper).
Report back: commit on the branch (no push, no PR), list files changed and the test/build output tails.
```

## Dependencies
Phase 1 (the route and JSON shape).

## Acceptance Criteria
- [x] `StaleFactsPanel.test.tsx` passes: rows rendered from 2 findings, empty state "No stale facts found", `onOpen` called with the file path — `npm --prefix /Volumes/Work/swarmery-wt/memory-stale-ui/tools/swarmery/web test -- --run StaleFactsPanel`.
- [x] `npm run build` (includes `tsc --noEmit`) is green and the whole vitest suite passes — `npm --prefix /Volumes/Work/swarmery-wt/memory-stale-ui/tools/swarmery/web test -- --run`.
- [x] Memory page loads the file list even when the lint request fails (test or screenshot evidence in the report).

## Notes
Keep the panel under 120 lines; no new dependency.

## Forecast

```yaml
kind: prior
written_at: 2026-10-07T10:30:00Z
areas: [tools/swarmery/web/src/pages, tools/swarmery/web/src/api]
files: [tools/swarmery/web/src/pages/memory/StaleFactsPanel.tsx, tools/swarmery/web/src/pages/Memory.tsx, tools/swarmery/web/src/api/types.ts, tools/swarmery/web/src/api/index.ts]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["Memory.tsx effect ordering with the workspace scope hook"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-07T13:10:00Z
areas: [tools/swarmery/web/src/pages, tools/swarmery/web/src/pages/memory, tools/swarmery/web/src/api, tools/swarmery/web/src]
files: [tools/swarmery/web/src/pages/memory/StaleFactsPanel.tsx, tools/swarmery/web/src/pages/memory/StaleFactsPanel.test.tsx, tools/swarmery/web/src/pages/Memory.tsx, tools/swarmery/web/src/pages/Memory.test.tsx, tools/swarmery/web/src/api/types.ts, tools/swarmery/web/src/api.ts, tools/swarmery/web/src/mock/data.ts]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["the API module is src/api.ts, not src/api/index.ts — the doc's path is wrong but the import '../api' resolves the same", "fetchMemoryLint needs a VITE_MOCK branch like every sibling, so mock/data.ts is touched too", "a Memory page test has to mock useProjectWorkspace and '../api' — no precedent test exists for this page, so the first one costs the harness"]
confidence: 0.85
```

## Completion Report

**What shipped.** The phase-1 lint report is on the project Memory page: a `StaleFactsPanel` sits between the
Consolidate panel and the file list, one `<button>` row per finding (`basename:line`, `PR #n`, `merged <ago>`,
the claim in mono on one line), a count chip in the page's existing amber token, and "No stale facts found"
when the report is empty. Clicking a row selects that file in the editor (the finding's `file` IS the list's
`path` handle). The lint request rides in the same effect as the list fetch with its own error state, so a
lint failure renders inside the panel only; saves and consolidate re-run the lint alongside the list reload.

**Files** — branch `feat/memory-stale-ui` @ `aa115fac` (on top of `feat/memory-stale-lint` @ `64b4b389`):
- `tools/swarmery/web/src/pages/memory/StaleFactsPanel.tsx` (new, 88 lines) + `StaleFactsPanel.test.tsx` (new, 5 tests)
- `tools/swarmery/web/src/pages/Memory.tsx` — lint state, `loadLint`, shared `onSaved`, panel above the grid
- `tools/swarmery/web/src/pages/Memory.test.tsx` (new, 2 tests: list survives a rejected lint; row click opens the file)
- `tools/swarmery/web/src/api/types.ts` — `MemoryLintFinding`, `MemoryLintReport`
- `tools/swarmery/web/src/api.ts` — `fetchMemoryLint(project)` (the API module is `api.ts`, not `api/index.ts`)
- `tools/swarmery/web/src/mock/data.ts` — `memoryLint` mock so VITE_MOCK mode keeps working

**Verification** (worktree `/Volumes/Work/swarmery/.claude/worktrees/agent-a09e5fd77073d677b`):
- `npm test -- --run StaleFactsPanel` → `Test Files 1 passed (1) · Tests 5 passed (5)`
- `npm test -- --run src/pages/Memory.test.tsx` → `Test Files 1 passed (1) · Tests 2 passed (2)`
- `npm run build` → `tsc --noEmit` clean, `✓ built in 862ms`
- `npm test -- --run` → `Test Files 64 passed (64) · Tests 798 passed (798)`
- `npx biome lint` on the touched files → `Checked 7 files. No fixes applied.`

**Deviations.** The doc names `src/api/index.ts`; the real module is `src/api.ts` (same `'../api'` import).
`mock/data.ts` was touched (not in the doc) because every sibling fetch has a `MOCK` branch and `mockApi` is
a typed object. The executor worked in the daemon-provided worktree, not `/Volumes/Work/swarmery-wt/…`.
AC 3 evidence is a test, not a screenshot. One `exactOptionalPropertyTypes` miss (`onRetry={undefined}`)
was caught by the first build and fixed with a conditional spread.

**Blocked calls.** Three Bash heredoc writes were refused by the worktree guard because their text contained
the word "git"; redone with the Edit tool (no content change). `node_modules` was absent in the worktree —
`npm ci` (2s) before the first test run.

**Delegation cost.** Single executor, no sub-delegation; ~30 tool calls, one build retry.

**What would have made this cheaper.** A phase doc that cites `src/api.ts` and lists `mock/data.ts`, and a
Memory page test harness already in the tree (the `useProjectWorkspace` + partial `'../api'` mock pattern was
assembled from `Board.test.tsx` and `NeedsYou.test.tsx`).
