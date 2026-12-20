# Spec — «Потребує вас» redesign

## Why

The Needs you page lists everything blocked on the operator, but it reads poorly: a flat list where 214 repeats of tool errors sit level with the one decision that stopped a phase, a decision card that opens with the agent's long English text, options without a recommendation or a clear consequence, the answer button far below, and nothing that says what the answer unblocks.

## What

The page as in the approved mockup (`mockup/`): blocking items first with what they block, the rest folded with repeats merged, and a decision card that leads with a short Ukrainian question, evidence, the phase pipeline and options with consequences.

## Acceptance criteria

- [x] **SC-1** — The mockup is in the plan (`mockup/`), and mock mode serves its items so the page can be screenshotted in each mockup state.
- [x] **SC-2** — The list shows «Блокують роботу · N» first, each row with kind, age, plan › phase and what it blocks; «Можуть зачекати» and «Закрито агентом» are folded by default; same-kind recurring findings merge into one entry with per-item counts; a merge-only phase row carries its send-and-open-PR button.
- [x] **SC-3** — A phase decision in `PhaseState` carries a short headline, an evidence list (PR, commits, merge, file, check) and a recommended flag on options where a rule decides it, all derived without a model call.
- [x] **SC-4** — The phase decision card shows the headline, the explanation, evidence chips, the phase pipeline with what the answer unblocks, options as cards with consequence and the recommended badge, the own-answer field only on demand, «Відповісти» directly under the options with «відкласти на 1 год», and the agent's full text folded.
- [x] **SC-5** — The merge-only phase card and the question card follow the same layout as in the mockup.
- [x] **SC-6** — Every gate is green, a side-by-side app vs mockup image exists for each of the five states, every remaining difference is written down, and the operator confirms on real items.
