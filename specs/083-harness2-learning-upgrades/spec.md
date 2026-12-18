# Spec — harness2-learning-upgrades

## Problem

The learning loop can credit a lesson for a drop in surprise that came from something else changing in the same area at the same time, can rank such a lesson above an honestly measured one, can propose retiring a lesson on that same muddy evidence, can accept lessons without saying how sure it is, and can apply an agent rewrite that was never executed. Each of these makes the loop look smarter than it is.

## User stories

- As the operator, I want every lesson's measured effect to carry a verdict, and to see what else changed when the verdict is `confounded`.
- As the operator, I never want a retirement proposed on evidence the loop cannot attribute.
- As the operator, I want lesson candidates to say how confident they are, and weak ones to need a deliberate second click.
- As the operator, I want improve proposals to put a change in the cheapest form that works, to be allowed to say "keep the base", and to say whether a change is procedure or knowledge.
- As the operator, I want to run an approved proposal against the current agent before I apply it, with an advisory result and a cost cap.
- As the operator, I want a lint finding when a skill references a file that is not in its plugin, and when always-on context grows past a budget.

## Acceptance criteria

- [x] **SC-1** — Every `lesson_effectiveness` row carries a verdict from {helped, hurt, no_effect, confounded, insufficient} and `confounders_json`; the verdict is visible on the Lessons page and lesson detail, and `confounded` names each confounder (lesson, proposal, model_switch).
- [x] **SC-2** — Retirement is never proposed for a `confounded` or `insufficient` lesson (test).
- [x] **SC-3** — A `confounded` or `insufficient` lesson gets no effectiveness score in injection ranking; no lesson is dropped from injection because of its verdict or confidence (tests).
- [x] **SC-4** — Lesson generation returns at most one lesson with `confidence` and `confidence_reason`; an empty answer stores `no_entry_reason`; a low-confidence accept needs a second click; confidence breaks ties in `Rank` (tests).
- [x] **SC-5** — Improve prompts carry the form ladder and the cut-to-pay rule; every stored proposal has a lens per hunk and a proposal-level lens and a chosen form; a missing one is `failed` (retriable); KEEP_BASE is stored as an outcome that does not hold the one-open-proposal slot (tests).
- [x] **SC-6** — `POST /api/improve/proposals/{id}/probe` runs the agent's promptfoo suite on base and proposal, stores results in `proposal_probes`, uses a blind judge only on ties with no base/variant hint in its prompt, stops at `SWARMERY_PROBE_MAX_USD`, and never changes the proposal's status (tests); one real probe with its cost is recorded.
- [x] **SC-7** — The bench step is either shipped (spike documented, tagged tasks, separate cap, `source=bench` rows, one real one-task run with cost) or honestly deferred with the reason.
- [x] **SC-8** — `skill_missing_helper` and `always_on_budget` appear in `config_lint_findings` and resolve when fixed; `always_on_budget` agrees with the first-request card; the improve apply gate warns on a net growth of always-on text.
- **SC-9** — moved 2026-11-04 to `working/2026/11/04/harness2-live-review` as SC-1: On or after 2026-11-06 the live numbers (confounded share, accept rate before/after, failed-proposal share before/after, probe tie share, lint findings on this repo's plugins, one real probe cost) and the decisions taken on them are written down.
- **SC-10** — moved 2026-11-04 to `working/2026/11/04/harness2-live-review` as SC-2: A Substack draft exists that contains only numbers from the phase-7 Completion Report, was read by the operator, and is published.
