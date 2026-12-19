# Phase 15 — Design gate: side-by-side with the mockup
Status: Pending
**Covers:** SC-16
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 11, 12, 13, 14 · **Estimate:** S
**Verify:** normal
**Review:** off
**TDD:** off — gate commands, screenshots and docs only
**Effort:** medium

## In plain words

Фінальна перевірка другого кола: зібрати все, прогнати тести і для кожної з п'яти вкладок зробити пару картинок «як у застосунку» і «як у макеті» поруч. Пари лягають у план, щоб ви могли переглянути їх за хвилину. Наприкінці ви самі відкриваєте справжні фази на дашборді й підтверджуєте, що сторінка така, як у макеті.

## Goal

Close the design round (`kind: quality-gate`): every gate green, one side-by-side image per tab in the plan, and a list of any difference left.

## Out of scope

- No code change except what a failing gate requires, inside files phases 8–14 touched.

## Files to Create / Files to Modify

- Create `specs/001-phase-page-redesign/mockup/compare/<tab>.png` — app screenshot (left) and `mockup/tab-<tab>.png` (right) on one 2900 px wide canvas, for overview, criteria, runs, forecast, doc.
- Create `specs/001-phase-page-redesign/mockup/compare/README.md` — per tab: "matches" or the list of differences left and why.
- Modify `specs/001-phase-page-redesign/SUMMARY.md` — append a "Design round (phases 8–15)" section.

## Implementation Details

Run `VITE_MOCK=1 npx vite --port 5173` in `tools/swarmery/web`, then `node scripts/phase-page-shots.mjs`, then join each pair with Playwright (an HTML page with two `<img>` side by side, screenshotted) — no new dependency.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main`.
Read first: CLAUDE.md (Commands, PR template Gates), this plan's README.md, spec.md (SC-16) and mockup/README.md.
Tasks: run every command below; fix only what fails, inside files phases 8-14 touched; make the five side-by-side images and mockup/compare/README.md; append the design-round section to SUMMARY.md.
Verify:
  cd tools/swarmery && make build
  cd tools/swarmery && make test
  cd tools/swarmery/web && npm test && npm run i18n:check
  bash scripts/scan-flavor.sh
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phases 11, 12, 13, 14.

## Acceptance Criteria

- [ ] `cd tools/swarmery && make build && make test` exit 0
- [ ] `cd tools/swarmery/web && npm test && npm run i18n:check` exit 0
- [ ] `bash scripts/scan-flavor.sh` reports `✓ clean`
- [ ] `ls specs/001-phase-page-redesign/mockup/compare/*.png | wc -l` prints 5
- [ ] `mockup/compare/README.md` names every tab with "matches" or its remaining differences
- [ ] [MANUAL] the operator opens a running, a blocked and a done phase on the local dashboard and confirms each tab matches the mockup
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: docs and images under `specs/001-phase-page-redesign/` only.
- Fonts differ between the mockup (IBM Plex Sans, JetBrains Mono from Google Fonts) and the app's bundled fonts: a font-only difference is noted, not fixed.

## Notes

Added 2026-12-19 with phases 8–14.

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
