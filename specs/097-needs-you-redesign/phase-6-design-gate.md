# Phase 6 — Design gate: side-by-side with the mockup
Status: Done
**Covers:** SC-6
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 5 · **Estimate:** S
**Verify:** normal
**Review:** off
**TDD:** off — gate commands, screenshots and docs only
**Effort:** medium

## In plain words

Фінальна перевірка: зібрати все, прогнати тести і для кожного стану макета зробити пару картинок «застосунок» і «макет» поруч. Пари лягають у план. Наприкінці ви самі відкриваєте «Потребує вас» на дашборді з реальними елементами й підтверджуєте, що сторінка така, як у макеті.

## Goal

Close the plan (`kind: quality-gate`): every gate green, one side-by-side image per mockup state, and a written list of any difference left.

## Out of scope

- No code change except what a failing gate requires, inside files phases 1–5 touched.

## Files to Create / Files to Modify

- Create `specs/097-needs-you-redesign/mockup/compare/<state>.png` for decision, decision-own-answer, merge, question, can-wait-open (app left, mockup right).
- Create `specs/097-needs-you-redesign/mockup/compare/README.md` — per state: "matches" or the differences left and why.
- Create `specs/097-needs-you-redesign/SUMMARY.md`.

## Implementation Details

Run `VITE_MOCK=1 npx vite --port 5173` in `tools/swarmery/web`, then `node scripts/needs-you-shots.mjs`, then join each pair with Playwright (an HTML page with two images side by side, screenshotted).

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main`.
Read first: CLAUDE.md (Commands, PR template Gates), this plan's README.md, spec.md (SC-6) and mockup/README.md.
Tasks: run every command below; fix only what fails, inside files phases 1-5 touched; make the five side-by-side images, mockup/compare/README.md and SUMMARY.md.
Verify:
  cd tools/swarmery && make build
  cd tools/swarmery && make test
  cd tools/swarmery/web && npm test && npm run i18n:check
  bash scripts/scan-flavor.sh
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 5.

## Acceptance Criteria

- [x] `cd tools/swarmery && make build && make test` exit 0
- [x] `cd tools/swarmery/web && npm test && npm run i18n:check` exit 0
- [x] `bash scripts/scan-flavor.sh` reports `✓ clean`
- [x] `ls specs/097-needs-you-redesign/mockup/compare/*.png | wc -l` prints 5
- [x] `mockup/compare/README.md` names every state with "matches" or its remaining differences
- [x] [MANUAL] the operator opens «Потребує вас» with a real phase decision, a merge-only phase and a question and confirms it matches the mockup
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: docs and images under `specs/097-needs-you-redesign/` only.
- Fonts differ between the mockup (Google Fonts) and the app's bundled fonts: a font-only difference is noted, not fixed.

## Notes

Mockup: all five states in `mockup/`.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report

**What shipped:** the five side-by-side images (`mockup/compare/{decision,decision-own-answer,merge,question,can-wait-open}.png`, app left, mockup right, from `node tools/swarmery/web/scripts/needs-you-shots.mjs` in mock mode and `uk` locale), `mockup/compare/README.md` with every state's verdict and remaining differences, and the plan's `SUMMARY.md`. No code change was needed by a gate.

**Outcome:** done except two boxes: `make test` is not green in the cloud container (below) and the `[MANUAL]` check is the operator's. Lands in the same PR as phase 5.

**Verification output:**
- `cd tools/swarmery && make build` → exit 0.
- `cd tools/swarmery && make test` → exit 2: 138 packages `ok`; 24 tests fail in `internal/phaserun` (19: TestSettle_*, TestSettleD1_*, TestAdopt_*, TestStart_*, TestStamp_*, TestRouteOffGolden, TestBlockedFingerprintFailsOpen), `cmd/swarmery` TestAccountPruneMidRunFailurePrintsPartial, `internal/accountprune` TestMidRunFailureReportsChanged and `internal/ingest` TestCorruptFileDoesNotStopScanner. This plan's last two phases change no Go file; these are the container's known root/`/wt` failures, green in CI. The box stays unticked until the PR's `swarmery-ci` run is green.
- `cd tools/swarmery/web && npm test` → `Test Files 271 passed (271)`, `Tests 2795 passed (2795)`; `npm run i18n:check` → uk Missing 0 in all four catalogs.
- `bash scripts/scan-flavor.sh` → `✓ clean — no project/domain tokens remain`.
- `ls specs/097-needs-you-redesign/mockup/compare/*.png | wc -l` → 5.

**Deviations:** the side-by-side images were joined by a throwaway Playwright script (an HTML page with the two PNGs, screenshotted at 2920×1000), not committed.

**Blocked calls:** none.

**Delegation cost:** none.

**What would have made this cheaper:** a known-failures list for the cloud container next to `make test`, so a gate run there could tell environment failures from real ones without a memory note.

**Decisions not in the doc:**
- `can-wait-open` is shot with the decision still selected, as the mockup draws it (the script used to select the first Can-wait row) — `tools/swarmery/web/scripts/needs-you-shots.mjs`.

**After the merge (2026-12-20):** PR #1059 merged into main as `ee3bdb7`. On its head `d28b39a` the PR's `build` check (swarmery-ci: `make build`, `go test` with the coverage floor, web tests) passed, which ticks the `make build && make test` box the cloud container could not. `mods` was red on that head: `AskUserQuestion + a POST that never answers` hit its 5 s timeout in the mods test suite, which this PR does not touch; `mods` is green on the base. The operator merged the PR and confirmed «Потребує вас» on real items ([MANUAL], SC-6).

