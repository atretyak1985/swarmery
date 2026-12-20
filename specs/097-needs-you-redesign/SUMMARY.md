# «Потребує вас» redesign — Summary

**Status: shipped, pending the last PR and the operator's look.** 6/6 phases done, 2026-12-20. Phases 1–4 merged (#1028, #1030, #1029, #1037); phases 5–6 are in one PR from the cloud thread. SC-1…SC-5 met; SC-6 waits on the operator's check on real items.

## What shipped

- **Mockup in the repo (phase 1).** `mockup/` holds the clickable export and five PNGs; mock mode serves items for every mockup state; `tools/swarmery/web/scripts/needs-you-shots.mjs` screenshots them (now in `uk`, with `CHROME_PATH` for a box without Chrome).
- **The list (phases 2 and 5).** «Блокують роботу» first, each row an outlined kind pill (рішення / злиття / питання / дозвіл / збій …), its short title, `plan › фаза N` and what it blocks («фазу зупинено · блокує 3 фази», red); «Можуть зачекати» and «Закрито агентом» folded with their notes; repeated advisor findings merged into one row with per-item counts; a merge-only row carries its send-and-PR button. Header «N блокують роботу · M можуть зачекати», footer «j/k вибір · 1–3 варіант · ⏎ відповісти», and those keys work.
- **Decision facts from the daemon (phase 3).** `internal/phasestate` gives an open decision a short headline, evidence chips (PR, commits, merge, file, check) and a recommended option, by rule, no model call.
- **The decision card (phase 4).** Headline, explanation, evidence chips, the phase pipeline with what the answer unblocks, option cards with consequence and «рекомендовано» preselected, own-answer field on demand, «Відповісти» + «відкласти на 1 год», the agent's text folded.
- **Merge-only and question cards (phase 5).** The same lead look: «Робота готова, лишилося тільки злиття» with one sentence of facts and one button; the question as `h1` with option cards, or one link into the session.
- **Design gate (phase 6).** `mockup/compare/` has five side-by-side images and a README of what is left.

## Per-phase

| # | Phase | Landed | Notes |
|---|-------|--------|-------|
| 1 | Mockup in the repo and comparable mock items | #1028 | — |
| 2 | Grouped list | #1030 | merged with its verify failing on the list column; finished in phase 5 |
| 3 | Decision facts | #1029 | gofmt left red on the PR, fixed in phase 4 |
| 4 | Decision card | #1037 | D-3 answered `match-mockup-drop-note`: no note on a regular option from this page |
| 5 | Merge-only and question cards | PR from `claude/project-thread-e1xhhr` | + phase 2 carry-over, pipeline without the nested card, locale-aware unblock sentence |
| 6 | Design gate | same PR | `make test` red only on the cloud container's known failures |

## Left open

- `[MANUAL]` (phase 6): open «Потребує вас» on the dashboard with a real decision, a merge-only phase and a question, and confirm it matches the mockup; then tick SC-6.
- `[LAND]` boxes of phases 5 and 6 tick when their PR merges; the daemon's phase rows 118194/118195 never ran and need closing from the dashboard.
- Remaining visual differences are listed in `mockup/compare/README.md`; the largest are the generic explanation paragraph on the decision card (the daemon has no decision-specific explanation) and the pipeline's step notes.
- Phase 4's review never ran (merged while stopped), and its card was not split into `NeedsYouPhaseDecision.tsx`; `NeedsYou.tsx` is now about 2100 lines.
