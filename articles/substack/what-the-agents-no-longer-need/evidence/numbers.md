# Where every number comes from

Measured on the author's machine from Swarmery's own database and session
records, read only. Dollar figures are API list-price equivalents.

## Removed parts (24 October to 23 December 2026)

Source: `specs/100-daemon-diet/research.md`, `SUMMARY.md`; PRs #1124 to #1127.

- Classifier: 18,353 answers, all in shadow mode, none acted on.
- Nightly triage: 62 runs, 3,361 verdicts, 3,360 of them on the classifier, $75.65.
- Improve: no new proposal since 7 October, 3 accepted in all, 0 trial runs.
- Removed: 17,912 lines of non-test Go.
- Lessons: 13 of 130 effects measurable (5 helped, 4 hurt, 4 neutral).

## Agents

- 42 agents before core 3.0, 13 after: `docs/MIGRATION-core-3.md`, `docs/MIGRATION-core-4.md`.
- 7 since core 4.0.0, merged 20 December (#1040).
- 20 of 34 registered agents never ran, 17 October to 16 December: `specs/096-agents-to-skills/README.md`.
- The delegation rule before and after: `plugins/core/agents/tech-lead.md` in #1107.

## Guards (60 days to 22 December)

- `phase-guard`: 1,122 Bash refusals, 12 of 15 reviewed ones only read files (#1111).
- `bash-shape-guard`: 52,694 warnings on stderr with exit 0, counted from the session records on 22 December. Removed in #1111.

## Start context

- 62,348 tokens in the first request of a real phase after #1115, 47,375 after #1120 and #1121, both on 23 December. Two different phases, one measurement each.
- First attempt, 22 December. Expected 29%: 62,758 to 44,429 tokens in the first prompt, with the flags passed by hand on a real checkout (#1095). Got 13%: 73,240 to about 63,700 through the real runner with one operator's settings, because the change was skipped when `guard-pack` had options. The fix brought the same run to 57,747 (#1097). All on Haiku 5.5.
- What was cut before that: personal plugins and connectors (#1095, #1097); in #1120 the workflow tool, a second copy of the user's `CLAUDE.md` and four unused tools.

## Effort

- 727 priced phase runs in two months; Opus 5.5 per run that did work: medium $1.97, high $4.76. Medium passed verification 13 of 13 and review 9 of 9 (#1109).
- `evals/bench`, five tasks, two rounds each, average cost of a round: 5.5 high $2.92, 5.5 medium $2.13, 5.6 medium $2.65, 10 of 10 in every case.
- 10 of 727 runs went over $30 (#1109).

## Small calls

- 30 days: $150, of it $123 for cache writes no later request read (#1101).
- Haiku 5.5 against Sonnet 5 on stored prompts: invented facts in 15 handoff notes, 9 against 33; trajectory scores r ≈ 0, Sonnet with itself 0.63. The readers were Claude agents, not people (#1104).

## Reviewer and verifier (60 days)

279 pairs on the same phase: only the reviewer failed it 39, only the verifier
20, both 16, neither 204 (the rest). Median cost $0.93 and $0.56.

## Browser check and total

- First live check: 5 min 43 s, $1.00, on a throwaway test plan, 23 December. The `npm ci` fault from the same run: #1115.
- About $6,900 for 30 days, after repricing on 22 December (`swarmery recost`).
