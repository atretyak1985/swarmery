# Spec — Proportional quality gates

## Problem

The TDD verdict (`internal/tddcheck`) proves order: tests were written first, failed, and then passed. It does not prove the tests mean anything.

Five gaps remain:
- An executor can add a skip marker, write a test with no assertion, or loosen the runner config, and still get `pass`.
- An executor can reword an acceptance criterion in its lent doc until it is true.
- A review FAIL caused by a vague or contradictory phase doc burns a fix round on the executor instead of reaching the operator.
- Nothing ties a spec criterion to a test, so "SC-3 covered" means only "some phase claims it".
- The same agent writes the code and the tests that check it.

All of this must stay opt-in and proportional. A small project or a docs phase pays nothing.

## User stories

- As the operator, I set one quality level per project and override it per phase, so heavy checks run only where the risk is.
- As the operator, when a phase is handed to me, I can see whether the doc was wrong or the executor was.
- As the operator, I see each spec criterion as Verified, Partial or No coverage, with the test that backs it.
- As the operator, for risky phases I want the tests written by an agent that never saw the implementation plan.

## Acceptance criteria

- [ ] **SC-1** — `quality.level` (`off|standard|strict|auto`) in `.claude/project.json` and a `**Quality:**` header row decide each phase's effective level. That level is stamped on the phase row and visible in the API. An explicit project `standard`/`strict` is a floor that a row may only raise, except a hand-written `off — operator` (D-7). The source of the level (`disabled|header|project|auto|default`) is stamped and exposed with it, and `SWARMERY_QUALITY_GATES=off` forces `off` everywhere. With no `quality` block and no `**Quality:**` rows every gate below is inactive (byte-for-byte unchanged behaviour on existing projects, proven by goldens captured before the first gate).
- [ ] **SC-2** — When the effective level is ≥ standard, the TDD verdict fails with check `hollow` in three cases:
  - a red-commit test file adds no assertion;
  - a red-commit or later commit adds a skip/focus marker;
  - a suite's runner config changes after the red commit without `**TDD allow:**`;
  - the head runs fewer test cases than the red commit added, or a later commit adds a filter that narrows what runs.

  The verdict names the file, line and pattern.
- [ ] **SC-3** — Every TDD failure verdict carries a non-empty remedy (`Fix`) that reaches both the executor's fix-round prompt and the phase API. An `error` verdict opens an operator decision (with `rerun-check`) instead of leaving the phase held with nothing in Needs you.
- [ ] **SC-4** — At effective level ≥ standard, an executor's change to an acceptance criterion's text in its lent doc is reverted at copy-back, keeping the tick state. The event is recorded on the run.
- [ ] **SC-5** — A review FAIL whose findings are all `type: spec` skips the automatic fix round and is handed to the operator with cause `spec`. Handover counts by cause (`spec`, `executor`) are exposed by the API. The reviewer brief carries the plan's `## Decisions` block, so decided D-n are not raised as findings.
- [ ] **SC-6** — At effective level ≥ standard, the phase lints flag:
  - criteria with no falsifiable check (`criterion_vague`);
  - a phase doc without `## Out of scope` (`out_of_scope_missing`).

  The phase-run prompt carries the Out-of-scope block verbatim, with an instruction to re-read it before each commit.
- [ ] **SC-7** — Tests tagged `SC-n` in a phase's red commit make that spec criterion Verified when the phase's TDD verdict is `pass`. They make it Partial when the verdict is anything else. An untagged criterion shows No coverage. The Spec tab shows the state and the backing test paths.
- [ ] **SC-8** — At effective level `strict` (or `auto` resolving to strict), a test-writer stage commits the red commit before the executor starts. It sees only the doc's plain-words, goal, criteria and out-of-scope sections, and can write only files matching the suites' test globs. The TDD check then judges the run as usual.
- [ ] **SC-10** — The planner proposes a quality level for each plan: one interview question with a recommendation, asked only when a risk signal is present and the project level is `auto` or unset. It writes a reasoned `**Quality:**` row per phase and treats an explicit project level as a floor. A phase below strict that fails after its fix round, or whose TDD verdict fails with class `history`, gets a `raise-quality` decision option that rewrites its row to strict and relaunches it.
- [ ] **SC-11** — The dashboard shows the quality state where the operator already looks:
  - Project settings has a Quality tab with the level (select), the suites read-only (D-8), the kill-switch state and handover counts by cause;
  - the phase Checks block has a Quality row with level and source, linking to the D-n it cites;
  - the TDD block names `hollow`/`count` failures and shows the verdict's `Fix`; an `error` points to its Needs-you decision;
  - a criterion restored at copy-back carries a "restored" marker with the executor's text in its tooltip;
  - `spec` findings and the handover cause (doc / executor / test-writer) are visible in Review and on the Needs-you card;
  - the plan header summarises phase levels, and a banner shows when `SWARMERY_QUALITY_GATES` is `off`.
- [ ] **SC-12** — At effective level ≥ standard, the executor's Completion Report lists `**Decisions not in the doc**` (lint `report_decisions_missing` when absent). The reviewer, who sees no Completion Report, independently lists `implicit_decisions` in its review block. The phase API exposes declared and undeclared decisions (matched by file and line), and the Review tab marks the undeclared ones. Nothing blocks; at `off` prompts and verdicts are unchanged.
- [ ] **SC-13** — At effective level ≥ standard, the TDD check `churn` fails (class `fixable`, with a `Fix`) when a phase deletes a test function or removes asserts in a test file that existed before the run, unless the file is in `**TDD allow:**`. Other edits to pre-existing tests are listed on the verdict and in the reviewer brief, where each needs a cited criterion/D-n or a finding. At `off` the verdict is unchanged.
- [ ] **SC-14** — A relaunch of a phase (`relaunch` after a TDD failure, `raise-quality`) never erases the failed attempt: the run branch tip is kept as `refs/swarmery/attempts/phase-<id>/<n>` before the branch is deleted (no ref ⇒ no relaunch), the doc gains an append-only `## Attempts` entry with outcome, decision, ref and the previous Completion Report, the `**Quality:**` rewrite records `(was <old>)`, criteria parsing ignores the section, and the phase API lists the attempts.
- [ ] **SC-15** — Copying an executor's doc back never silently drops a workspace edit made during the run: one-sided section edits are kept, criteria keep workspace labels with executor ticks, a two-sided edit of one section writes nothing and opens a `doc-conflict` decision, and when the workspace doc did not change the copy-back is byte-for-byte unchanged.
- [ ] **SC-16** — A `**TDD:** on` phase whose run is over and whose executable criteria are all ticked never sits on "carries no verdict" with no way forward: a daemon sweep (at boot and every 10 minutes) re-runs the check for such a phase — including one interrupted by a restart, one that ended in a stop the operator resolved, and one already landed — and the dashboard offers a direct "Check test-first" action; a sweep-started fail on a merged phase opens the TDD decision and never starts a fix round.
- [ ] **SC-9** — Workspace-plans docs, the project schema, `requirements.json` and the core plugin semver describe and ship all of the above. Full Go and web suites and the marketplace gates pass.
