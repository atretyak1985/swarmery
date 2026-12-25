# Spec — a critic with fresh eyes in the planning wizard

## Why

One planner session holds the interview, writes the spec, the decisions and the phases. It argues from its own reasons, so it is a poor judge of them. Code already gets a reviewer that did not write it; a plan gets only the operator. The operator approved adding a critic on 2026-12-24, after a probe on five existing plans.

## What

When the wizard stops with the solution written and the phases not yet, a new session reads the plan and the code and says what is weakest. The operator sees up to five points on the review page, picks some, and returns the plan with them.

## Out of scope

- Criticism of the `spec` and `phases` stages, and of plans being revised.
- Blocking an approval, changing a plan file, or starting a fix by itself.
- The code reviewer: its findings start fix runs, so "what is weakest" does not belong there.
- A second critic, votes between critics, or a choice of model.

## Acceptance criteria

- [ ] **SC-1** — When the `plan` stage closes for the first time in a wizard, one critic session starts without the operator; the `spec` and `phases` stages and a rewritten `plan` stage start none.
- [ ] **SC-2** — The critic is a new session with read tools only, and its prompt holds no question, answer or running summary of the interview.
- [ ] **SC-3** — The operator sees at most five points, each with what is wrong, evidence as file and line, the cost of leaving it, the change and a confidence, plus what the critic did not check.
- [ ] **SC-4** — Approving, returning and editing a file work the same while the critic runs, after it failed, and with it switched off.
- [ ] **SC-5** — The operator can return the stage with chosen points alone, with a remark alone, or with both, and the planner receives exactly the chosen points.
- [ ] **SC-6** — A point about a file of the `spec` stage cannot be chosen, and the page says where to fix it.
- [ ] **SC-7** — A critique whose plan files changed after it started is marked as being about an older text.
- [ ] **SC-8** — The daemon records which points were sent back, and one setting turns the automatic start off without a restart.
