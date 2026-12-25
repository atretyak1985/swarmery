# A critic with fresh eyes reads the plan before its phases are written
**Started:** 2026-12-24 · **Status:** active

## In plain words

Зараз план пише одна сесія від першого запитання до останньої фази, і критикує його лише оператор. Після цього плану, щойно майстер напише рішення і зупиниться на перевірку, окрема чиста сесія прочитає план і код та скаже, що в ньому найслабше. Вона не бачить розмови, з якої план виріс, тому не захищає його. Оператор отримує не більше п'яти пунктів, позначає ті, з якими згоден, і повертає план на доопрацювання одним натиском. Критик нічого не блокує і нічого не змінює сам. Головний ризик у тому, що його пункти забиратимуть час і не приноситимуть користі, тому свормері рахує, скільки з них оператор узяв, і це число вирішує, чи критик лишається.

## Objective

At the review stop of the wizard's `plan` stage the operator sees the answer of a fresh, read-only session to one question: what is weakest in this plan. The operator sends chosen points back through the existing "Return with remark".

Why here: before the phase docs exist, a changed decision costs one rewrite of `README.md`. After them it costs every phase doc that relied on it.

## Architecture decisions

- **AD-1 — One new package, `internal/plancritic`.** It owns the prompt, the reply parser, the store and the run. It spawns through `verify.Runner` (`internal/verify/runner.go:112`) exactly as the plan branch review does (`internal/phaserun/plan_review.go:496`): `verify.ReadOnlyTools()`, `verify.ReviewPermEnv`, `Bash` plus `verify.DaemonDenyPatterns` denied, account from `claudeacct.Resolve(projectPath)`, settings from `runsettings.Compose("review", …)`. Rejected: putting it into `internal/planning`, which owns the wizard's state machine and must stay ignorant of what a critic says.
- **AD-2 — The critic runs once, after the `plan` stage only.** `onStageTurn` (`internal/planning/gates.go:251`) calls a new seam `Service.StageClosed` after its compare-and-set succeeds. The first closing of `plan` in a wizard starts a critic on its own. A returned and rewritten plan does not start another; the operator has a "Run again" button. Rejected: a critic after every stage and every rewrite, because a loop of critic and rewrite has no natural end and each run cost 152–198k tokens in the probe.
- **AD-3 — It is told nothing about the interview.** The prompt names the plan dir and the project root, and nothing from `planning_sessions.current_question`, `running_plan` or the answers. The session is new, never a resume of the planner's.
- **AD-4 — Cwd is the project's primary checkout.** The plan is an uncommitted draft there, so a worktree of the default branch would not hold it. The tool list has no write tool and no Bash. The checkout's whole-tree fingerprint used by the phase review is not used: other sessions edit the primary checkout, and it would report their edits as the critic's. Only the plan dir's files are hashed before and after; a difference marks the critique `stale`, which also covers the operator fixing a file by hand meanwhile.
- **AD-5 — The reply ends with one fenced `json` block.** `{"points":[{"what","evidence":[],"cost","change","confidence","file"}],"not_checked":""}`. The parser keeps the first five points and drops one without `what` or `evidence`. A reply with no readable block is stored as `failed` with its text, and the page shows that text. No second model call repairs it.
- **AD-6 — It blocks nothing.** Approve and return work while the critic runs; either one cancels it, because its answer would be about text the operator has already decided on. A failed, cancelled or timed-out critic is one line on the card, never an error of the wizard and never a "Needs you" item.
- **AD-7 — The server adds the chosen points to the remark.** `POST …/planning/stage/return` accepts `critiquePoints: [n]` beside `remark`; one of the two must be non-empty. The server appends the points' text after the operator's remark, neutralising code fences, because `BuildStageReturnMessage` (`internal/planning/prompt.go:574`) wraps the remark in one. The 4,000-byte limit (`maxRefineLen`, `internal/api/planning.go:296`) stays for the operator's own text only. Rejected: pasting points into the text box in the browser. Ukrainian text takes two bytes a letter, so five points could exceed the limit, and the record of what was taken would be a guess.
- **AD-8 — A point about `spec.md` cannot be sent back at this stage, and the card says so.** The return message forbids changing an earlier stage's file. A point whose `file` is `spec.md`, `research.md` or `checklists/requirements.md` has no checkbox; it links to that file, which the operator can fix in the Edit view.
- **AD-9 — Taken points are recorded.** `planning_critiques.taken` keeps the numbers sent back. This is the only measure of usefulness, and the "Next waves" rule reads it.
- **AD-10 — One switch.** `SWARMERY_PLANNING_CRITIC` (bool, live, default on) turns off the automatic start; "Run again" works either way. The model is `verify.DefaultModel` and the effort that runner's default, like the reviewers. No model knob until somebody needs one.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | The critic: prompt, parser, store, run | `phase-1-critic-package.md` | — |
| 2 | Start it at the plan stage and send points back | `phase-2-wizard-wiring.md` | 1 |
| 3 | The critique on the review page | `phase-3-review-card.md` | 2 |
| 4 | Quality gate: whole suites, guide, a real plan | `phase-4-quality-gate.md` | 3 |

Critical path: 1 → 2 → 3 → 4. Nothing runs in parallel.

## Risks

- **The points are true but not worth the time.** The probe confirmed 19 of 25 points, and nobody has measured whether an operator acts on them. AD-9 measures it.
- **It gives false calm.** In the probe the critic named 3 of 15 defects recorded beforehand. The card always shows "Not checked" and never says a plan is good.
- **The probe ran on another model.** It used Opus 5.6; AD-10 uses the reviewers' model, now Opus 5.5. Phase 4 repeats the probe plan 098 on the real path before the plan closes.
- **A daemon restart loses a running critic.** Startup marks its row failed with that reason; the button runs it again.
- **Reading outside the project.** `Read` is not limited to the project root, so the interview's transcript is technically readable. The prompt limits the critic to the root. A critic that goes looking would only weaken its own fresh view.

## Definition of Done

- All four phases done; `make build && make test` in `tools/swarmery` and `npm test` in `web/` pass.
- [MANUAL] One real plan on the operator's machine got a critique, and one chosen point came back in the rewritten plan.

## Next waves

- After 10 critiqued plans: if fewer than one point in five was taken, turn the critic off and remove it.
- The `researcher` agent's answer gets a "Not checked" line and a length limit. It is a plugin change with its own version bump, unrelated to the wizard.
- A critic for the `spec` stage: only if points about `spec.md` turn out common.

## Constitution check

- C-1 Vendor neutrality — complies: nothing under `plugins/**` changes.
- C-2 Graduation rule — complies: no plugin component is added or moved.
- C-3 Template resolution — complies: no templates involved.
- C-4 Plugin semver — complies: no plugin changes, so no bump.
- C-5 Operator gates — complies: the critic changes nothing and approves nothing; each phase lands through a PR the operator merges.
- C-6 Plans in specs/ — complies: this plan lives in `specs/101-plan-critic/`.

## Artifacts

- `spec.md` (SC-1 to SC-8), `research.md`, `checklists/requirements.md`, `manifest.json`.
