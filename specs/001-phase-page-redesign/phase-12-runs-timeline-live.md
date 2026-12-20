# Phase 12 — Runs tab: timeline card, coloured table and the live run card
Status: Done
**Covers:** SC-13
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 10 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup

## In plain words

Зараз хронологія запусків — одна тонка смужка без шкали часу, а картки поточного запуску немає взагалі. Після цієї фази зверху буде картка «Хронологія запусків» з окремим рядком на кожен запуск, підписами часу і підсумком (хвилини, гроші, токени). Під нею таблиця з кольоровою позначкою запуску і зрозумілою назвою («тести спершу», «реалізація»), а коли запуск іде, картка «Запуск #N зараз» з графіком активності, останньою реплікою агента і зміненими файлами.

## Goal

Make `PhaseRunsTab.tsx` match `mockup/tab-runs.png`.

## Out of scope

- Review ledger, findings and decisions stay under their run row (D-4).

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/plans/PhaseRunsTab.tsx` — (1) `PhaseSection` «Хронологія запусків», right note «X хв · $Y · Nk токенів»: grid `160px 1fr`, one row per run (`#n role` mono), a 22px track with the run bar placed by `runRows` (phase 10), bar label inside («6 хв», «25 хв · іде»), colours: tests-first blue, implement continued grey, live/finished-ok green, failed red; time ticks under the track (5 evenly spaced HH:MM). (2) the table inside a `rounded-xl border bg-surface` wrapper using the mockup's `.t` look: uppercase mono headers, rows 13.5px, first cell = colour square + `#n role`, outcome coloured (green ✓ / ● live, ink-2 otherwise). (3) when a run is live, `PhaseSection` «Запуск #N зараз» with right link «відкрити запуск наживо →»: two columns — activity histogram (tool calls per 2-minute bucket since the run started, last bar brighter, axis «HH:MM … зараз») + the last assistant message in italic; changed files «змінені файли · N» with `+add -del` from `GET …/files` (live).
- Create `tools/swarmery/web/src/pages/plans/runActivity.ts` + test — buckets tool calls of the live session into 2-minute counts. Source: the session detail the dashboard already loads (`GET /api/sessions/{id}`); if it carries no per-call timestamps, add `GET /api/sessions/{id}/activity?bucket=120` in `tools/swarmery/internal/api/session_activity.go` (+ `_test.go`) that counts tool_use events from the indexed turns, no schema change.
- Modify `PhaseRunsTab.test.tsx`, locales.

## Implementation Details

Role labels come from `runRole` (phase 10). Timeline span = first run start → max(last run end, now).

Design source: `specs/001-phase-page-redesign/mockup/` (see its README). The mockup's inline styles are the spec for sizes, gaps and colours; the colour map is in the agent prompt below.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so every earlier phase of this plan is in.
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-13), this doc, and specs/001-phase-page-redesign/mockup/README.md.
DESIGN SOURCE: specs/001-phase-page-redesign/mockup/ — open phase-page.html?tab=runs (file://, no network) and read tab-runs.png. Match block order, headings, card shape, typography and colours exactly; take numbers from the real phase. Colour map: #0e0f12 bg · #131519 surface · #1a1c22 surface2 · #23262e line · #30343d line-strong · #ece7df ink · #c9cdd4 ink-2 · #8b8f99 ink-dim · #5c616b ink-faint · #e8a13a brand · #58c08a green · #e5675f red · #6fa8dc blue. Card = PhaseSection (phase 8). Before you finish, run `node tools/swarmery/web/scripts/phase-page-shots.mjs --tab runs` and put the app screenshot next to mockup/tab-runs.png; list every visible difference you did not fix in the Completion Report.
Tasks: do the Files / Implementation sections of this doc. Tests first, committed alone and failing.
Verify:
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output, the screenshot paths and the Completion Report.
```

## Dependencies

Phase 10.

## Acceptance Criteria

- [x] First commit holds only test files, and `npm test -- src/pages/plans/runActivity.test.ts` fails on it
- [x] `npm test -- src/pages/plans/runActivity.test.ts` passes: 13 tool calls over 26 minutes give 13 buckets with the right counts
- [x] `npm test -- src/pages/plans/PhaseRunsTab.test.tsx` passes: one timeline row per run with its role label, five time ticks, the totals note, the live-run card only while a run is live
- [x] If the activity endpoint was added: `cd tools/swarmery && go test ./internal/api -run TestSessionActivity` passes — not applicable: no endpoint was added, the session detail already carries one timestamped `tool_call` event per call
- [x] `node scripts/phase-page-shots.mjs --tab runs` matches `mockup/tab-runs.png`; remaining differences listed in the Completion Report
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseRunsTab.tsx`, a new model, possibly one read-only endpoint.
- Polling the live card: refresh on the existing WS session event, no new timer.

## Notes

Mockup: `mockup/phase-page.html?tab=runs` and `mockup/tab-runs.png`. Added 2026-12-19 after the operator found the shipped page did not match the mockup (blocks, grouping, tabs).

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report

Done on 2026-12-20 in the cloud close-out of the plan (branch `claude/project-thread-95s618`, one PR with the other remaining phases — cloud sessions can push only to their own branch). [LAND] stays open until that PR merges.

What shipped: `PhaseRunsTab.tsx` rebuilt to `mockup/tab-runs.png`:
- «Хронологія запусків» card: `160px 1fr` grid, one row per run labelled by `runRole` (phase 10), a 22px track with the bar placed by `runsTimelineModel.timeline` and its length inside («6m», «25m · іде»), tones test-first blue / continued grey / live or done green / stopped red, five HH:MM ticks, totals note «40m · $3.10 · 412K токенів».
- The table in a bordered `rounded-xl` card: uppercase mono headers, 13.5px rows, colour square + role in the first cell, coloured result («✓ тести червоні», «продовжено», «● іде»; the owning run keeps its actionable outcome chip when the outcome is unresolved). The review ledger stays under its run (D-4).
- «Запуск #N зараз» while a run is live: tool calls per 2 minutes (`runActivity.ts`, last bar brighter, axis start … «зараз»), the last assistant message in italics, «змінені файли · N» with `+add -del` from `GET …/files`. It refreshes on the session's own `event_appended` WS frames (a `file_change` refetches the files); no timer.
- No activity endpoint: `GET /api/sessions/{id}` already carries one `tool_call` event per call with its timestamp.
- Mock: the live fixture run has a tool-call stream and a last message, phase 13 has test-first on. `phase-page-shots.mjs` now shoots dark / uk / folded side panels / full panel height, and takes `CHROME_PATH` for a machine without a Chrome channel.

Commits: `1ba1189` test-only first commit (failed: `runActivity.test.ts` had no module, 3 new `PhaseRunsTab` cases failed); `46cfab2` the rebuild. The test file got a `beforeEach` with default fetch stubs and a `lib/ws` mock in the second commit, so the three pre-existing cases keep running with the live card mounted.

Verification (`tools/swarmery/web`):
- `npx vitest run src/pages/plans/runActivity.test.ts` — 4/4 (13 calls over 26 minutes → 13 buckets with the given counts).
- `npx vitest run src/pages/plans/PhaseRunsTab.test.tsx` — 7/7.
- `npm test` 273 files / 2809 tests passed; `npm run build` ✓ built; `npm run i18n:check` 0 missing (uk); `npx biome lint src` no findings.
- Screenshot: `mockup/compare/runs.png`; remaining differences in `mockup/compare/README.md` («Runs»): the detail-mode state card above the timeline and the «Стан» ledger are kept on purpose.

Blocked calls: none. Delegation cost: none, no subagents.

Decisions not in the doc:
- Run durations use the shared `compactSpan` («6m», not «6 хв») — `tools/swarmery/web/src/pages/plans/PhaseRunsTab.tsx:115`.
- Live card refresh via `useLiveUpdates` inside the card — `tools/swarmery/web/src/pages/plans/PhaseRunsTab.tsx:210`.

[LAND] ticked 2026-12-20: merged into main in PR #1060.
