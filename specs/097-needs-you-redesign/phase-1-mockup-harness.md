# Phase 1 — Mockup in the repo and comparable mock items
Status: Pending
**Covers:** SC-1
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** S
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation, pixel-level match to the mockup

## In plain words

Кладе макет «Потребує вас» у план, щоб агенти бачили його без claude.ai, і готує в режимі демо ті самі елементи, що в макеті: рішення фази, злиття, питання, шість повторюваних помилок і 200 закритих агентом. Тоді кожна наступна фаза може зробити скріншот і покласти його поруч із макетом.

## Goal

Mock mode serves the mockup's items, and one script screenshots the page in each mockup state.

## Out of scope

- No visible change to the real page.

## Files to Create / Files to Modify

- `specs/097-needs-you-redesign/mockup/` — committed with this plan.
- Modify `tools/swarmery/web/src/mock/data.ts` (and `src/mock/approvals.ts` if needs-you lives there) — a `phase` item (plan "Phase page redesign", phase 4, decision code `test-first` churn on `Plans.deepLink.test.tsx`, PR #1013, commits 8e10c54a / 088ee6ab, three options, blocking 24 min, phases 5, 6, 7 depend on it), a `phase` item whose only step is landing (sdd-repo-specs phase 12, branch not pushed), an autopilot `question` item, six advisor findings of kind recurring tool error (counts 71, 52, 38, 24, 17, 12) and 200 handled verdicts.
- Create `tools/swarmery/web/scripts/needs-you-shots.mjs` — expects `VITE_MOCK=1 npx vite --port 5173`; writes `tools/swarmery/web/.shots/needs-you-{decision,decision-own-answer,merge,question,can-wait-open}.png` at 1440×940 dark and prints the matching mockup PNG for each.
- Modify `tools/swarmery/web/.gitignore` — `.shots/` (if plan 001 phase 8 has not added it yet).

## Implementation Details

Fixture strings are the mockup's Ukrainian text, used as data, so the screenshots read the same.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-1), this doc, and specs/097-needs-you-redesign/mockup/README.md.
DESIGN SOURCE: specs/097-needs-you-redesign/mockup/ — open needs-you.html (file://, no network) and read mockup/decision.png. Match block order, headings, card shape, typography and colours exactly; take data from the real item. Colour map is in mockup/README.md. Before you finish, run `node tools/swarmery/web/scripts/needs-you-shots.mjs` (phase 1) and put the app screenshot next to the mockup one; list every visible difference you did not fix in the Completion Report.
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

None.

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/mock` fails on it (a test asserting the new fixture items exist)
- [ ] `npm test -- src/mock` passes: the needs-you mock returns the five fixture groups with the counts above
- [ ] With the mock server running, `node scripts/needs-you-shots.mjs` writes five PNGs under `.shots/`
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: mock data and a dev script.

## Notes

Mockup: `mockup/needs-you.html`.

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
