# Proportional quality gates (SDD where it pays)

**Started:** 2026-12-09 · **Status:** archived

## In plain words

Swarmery вже перевіряє, що тести написано раніше за код. Але агент досі може обійти перевірки. Він може пропустити тест, переписати сам критерій або позначити роботу виконаною, коли документ фази був розмитий. Цей план додає кілька дешевих детермінованих запобіжників і один дорожчий режим, у якому тести пише окремий агент ще до коду. Усе це вмикається одним налаштуванням проєкту: вимкнено, стандарт, суворо або авто. Тож малі задачі не платять за перевірки, які їм не потрібні. Головний ризик: пороги перевірок можуть виявитися занадто жорсткими або занадто м'якими. Тому вони дають читабельне пояснення і вимикаються на рівні фази.

## Objective

Make the spec → test → code chain hard to game, and only as heavy as each phase needs.

- **One project setting** turns the gates on: `quality.level` = `off | standard | strict | auto`.
- **One phase-doc header row** overrides it per phase: `**Quality:**`.
- **Standard** costs zero extra agent sessions:
  - anti-gaming checks in the TDD verdict;
  - frozen criteria;
  - a `spec` finding class that sends a bad doc back to the operator instead of into a fix loop;
  - criteria lint and an out-of-scope block;
  - SC ↔ test traceability.
- **Strict** adds one independent test-writer session that writes the red commit before the executor starts.
- **Auto** chooses Strict only for risky phases.

Sources for every gate: the reading notes of 2026-12-08/09, which cover:
- Anthropic long-running harness (`passes`-only feature list, smoke test first);
- OpenAI harness engineering (lint messages that carry the fix);
- Managed Agents outcomes (separate-context grader, `failed` when the rubric does not fit);
- Code Sa (independent test source, per-requirement Verified/Partial/No coverage);
- the operator's own Substack threads (vague doc vs executor error, scope lines lost after compaction);
- Addy Osmani, "Comprehension debt" (2026-03-14): specs miss implicit decisions, mass test edits nobody can justify, "reviewed code is no longer assumed to be understood code" (phases 12, 13).

## Architecture decisions

- **AD-1 Config lives where `tdd` lives.**
  - The `quality` block goes into the consumer `.claude/project.json` (`overlays/_schema/project.schema.json`).
  - It is mirrored in `plugins/core/requirements.json` `projectConfig`, so the existing Project settings config form (`tools/swarmery/internal/api/project_config.go` `putProjectConfig`) renders and writes it with no new UI route.
  - `scripts/check-plugin-requirements.sh` keeps the two in sync.
- **AD-2 Per-phase override is a header row**, parsed like `**TDD:**`: within the header, before the first `## ` (`tools/swarmery/internal/wsingest/tdd.go` `headerLines`). The effective level is stamped on `epic_phases` (new column `quality_level`, migration `NNNN_phase_quality.sql`, numbered at landing).
- **AD-3 Anti-gaming extends `tddcheck`**: a fifth check, `hollow`, in `tools/swarmery/internal/tddcheck/run.go` `Check`. It is a pure git read, so it adds no suite runs. It runs between `frozen` and `green`. Class is `history` when the red commit itself is hollow; `fixable` when a later commit adds a skip or changes runner config.
- **AD-4 Every gate message carries its remedy.** `Verdict.Reason` keeps saying what failed; a new `Verdict.Fix` says what to do. Both reach the executor's fix-round prompt (`phaserun/tdd_rounds.go`) and the phase UI.
- **AD-5 Frozen criteria are enforced at copy-back, not in the prompt.** The executor's lent doc is compared with the doc it was lent (`worktree.ReturnPlanDoc`, `tools/swarmery/internal/worktree/plandoc.go`).
  - A criterion whose label changed has its label restored; the executor may change only the tick.
  - The event is recorded on the run and surfaced to the reviewer.
- **AD-6 `spec` is a review finding type, not a fourth verdict word.**
  - The reviewer contract (`phaserun/review.go` `reviewerRole`) and the parser (`mdfence/review.go`) gain `type: spec`.
  - A FAIL whose every finding is `spec` skips the automatic fix round and goes to `handOverReview`.
  - The daemon counts handovers by cause (spec vs executor).
- **AD-7 Strict reuses the phase-run machinery.**
  - A `test-writer` stage runs headless in the run worktree before the executor, with write access only to the suites' test globs (guard) and no access to the doc's implementation sections.
  - Its commit is the red commit the TDD check already understands.
- **AD-8 Gates never apply at `off`.** An existing project with no `quality` block and no `**Quality:**` rows behaves exactly as today (D-1). Phase 1 captures golden outcomes of today's behaviour (`internal/quality/nochange_test.go`) before any gate exists; every later phase keeps them green unchanged.
- **AD-11 The dashboard shows every gate where the operator already looks (D-8).** Backend phases expose data; phase 9 renders it: a Quality tab in Project settings, a Quality row in the phase Checks block, `hollow`/`count` and the `Fix` line in the TDD block, a "restored" marker on frozen criteria, `spec` findings and causes in Review and Needs you, and a plan-header summary plus a banner when the kill switch is off. Phase 7 owns the Spec tab chip.
- **AD-10 One resolution, with its source.** `quality.Effective` returns the level and where it came from (`disabled | header | project | auto | default`); both are stamped on the phase and shown in the UI, using the same "where does this value come from" idea as the settings registry's source chip. A daemon kill switch `SWARMERY_QUALITY_GATES=off` forces `off` everywhere without editing any `project.json`, for a burst of false positives.
- **AD-12 Implicit decisions are made visible, not blocked (comprehension debt).** At ≥ standard the executor declares `**Decisions not in the doc**` in its Completion Report; the reviewer, which already sees no Completion Report (`phaserun/review.go`), lists `implicit_decisions` in its `kind: review` block (`mdfence/review.go` `Review`). The daemon matches the two by file + line and shows the undeclared ones in the Review tab and on the land card. A mismatch is a signal for the operator's reading, never a FAIL.
- **AD-13 Pre-existing tests are protected too.** `frozen` guards the red commit's tests and `hollow` the new ones; `churn` (a sixth `tddcheck` check, git-only) fails a deleted test function or net-removed asserts in a test file that existed at the run base, and hands every other edit of an old test to the reviewer brief to justify.
- **AD-14 A relaunch archives the attempt, it does not erase it (2026-12-10).** Before a relaunch deletes the run branch, its tip is kept as `refs/swarmery/attempts/phase-<id>/<n>`, and the doc gains an append-only `## Attempts` entry (outcome, decision, ref, the old Completion Report). The `**Quality:**` rewrite keeps `(was <old>)`. A plan may change; the record of how it was executed does not (phase 14).
- **AD-15 Copy-back merges, it does not overwrite (2026-12-10).** The executor's returned copy is merged section by section against the doc as last lent or returned: one-sided edits are kept, criteria take labels from the workspace and ticks from the executor, and a two-sided edit of one section opens a `doc-conflict` decision instead of being written (phase 15).
- **AD-9 The planner proposes, the operator decides (D-6).** The project level is a default and a floor. The planner asks one interview question per plan only on risk signals, using the existing interview format in `tools/swarmery/internal/planning/prompt.go` `phaseAProtocol`. It writes a reasoned `**Quality:**` row per phase. A phase that fails after its automatic fix round gets a `raise-quality` option in Needs you, which relaunches it at strict.

## Decisions

- **D-1** (cheap, decided) — Default level for existing projects? → `off`; `onboard` writes `auto` for new projects (operator 2026-12-09: "зроби як краще")
- **D-6** (cheap, decided) — Who picks the level for a plan? → the planner proposes it in the interview (one question, only on risk signals, with a recommendation); the operator decides; the project setting is a default and a floor; a phase failing after its fix round can be raised to strict from Needs you (operator 2026-12-09 asked; phase 6)
- **D-7** (cheap, decided) — Can a phase row go below an explicit project level? → no: an explicit project `standard`/`strict` is a floor, a row may only raise it; the one exception is a hand-written `**Quality:** off — operator` (operator 2026-12-09: "ок" to the review)
- **D-8** (cheap, decided) — Is `tdd.suites` (and its `hollow` overrides) editable in the dashboard? → no, file-only: the Quality tab shows the suites read-only with the path to `.claude/project.json`. The generated config form handles leaves, enums and objects, not arrays; a JSON editor is a later wave (operator 2026-12-09: "ок поправ", choice delegated)
- **D-10** (cheap, decided) — Is a failed attempt's history kept when a phase is relaunched, and are workspace edits made during a run kept at copy-back? → yes to both, as new phases 14 and 15; phase 6's doc (in progress) is not edited (operator 2026-12-10: "ок заплануй свою пропозицію")
- **D-2** (cheap, decided) — Is the settings registry (all `SWARMERY_*` keys in Settings) part of this plan? → no, separate plan (`working/2026/12/09/settings-registry/plan`)
- **D-3** (cheap, decided) — What happens when an executor edits a criterion's text? → label restored at copy-back and the event recorded; the run is not failed (operator 2026-12-09)
- **D-4** (cheap, decided) — Does a spec-only review FAIL consume a fix round? → no, it goes straight to the operator (operator 2026-12-09)
- **D-5** (expensive, decided) — Does Strict's test-writer see the doc's Implementation Details? → no: it gets only the In plain words, Goal, Acceptance Criteria, Out of scope sections and the spec criteria the phase covers (operator 2026-12-09)

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Quality level setting + header row | `phase-1-quality-level-setting.md` | — |
| 2 | Anti-gaming `hollow` check + remedy text | `phase-2-tdd-hollow-check.md` | 1 |
| 3 | Frozen criteria at copy-back | `phase-3-frozen-criteria.md` | 1 |
| 4 | `spec` finding class → operator, not fix loop | `phase-4-spec-finding-class.md` | 1 |
| 5 | Planning-time lint: falsifiable criteria + out-of-scope | `phase-5-criteria-lint-out-of-scope.md` | 1 |
| 6 | Planner proposes the level; failing phases can be raised | `phase-6-planner-proposes-quality.md` | 1, 4, 5 |
| 7 | SC ↔ test traceability (Verified/Partial/No coverage) | `phase-7-sc-test-traceability.md` | 2, 5, 6 |
| 8 | Strict: independent test-writer stage | `phase-8-strict-test-writer.md` | 3, 7 |
| 9 | Quality in the dashboard | `phase-9-quality-dashboard.md` | 1, 2, 3, 4, 6, 7, 8, 12, 13 |
| 10 | Quality gate: docs, semver, full suite | `phase-10-quality-gate.md` | 2, 3, 4, 5, 6, 7, 8, 9, 12, 13, 14, 15, 16 |
| 11 | Frozen criteria at copy-back (follow-up) | `phase-11-frozen-criteria-followup.md` | 3 |
| 12 | Implicit decisions: declared vs found | `phase-12-implicit-decisions.md` | 4, 5, 6 |
| 13 | Pre-existing test churn check | `phase-13-preexisting-test-churn.md` | 7, 12 |
| 14 | Attempt history: relaunch archives, not erases | `phase-14-attempt-history.md` | 6 |
| 15 | Copy-back merges instead of overwriting | `phase-15-copyback-merge-guard.md` | 3, 11 |
| 16 | A missing test-first verdict is never a dead end | `phase-16-tdd-verdict-never-orphaned.md` | 14, 15 |

**Critical path:** 1 → 5 → 6 → 7 → 13 → 9 → 10 (6 and 7 both edit `internal/planning/prompt.go`, so 7 waits for 6).
- Phase 12 runs alongside 7 once 6 lands; 13 waits for 12 because both edit `phaserun/review.go`, and for 7 because both edit the TDD `Verdict`.
- Phase 8 runs alongside 13 after 7 (8 edits `phaserun/service.go`, 13 edits `tddcheck` and `review.go`).
- Phases 14 and 15 were added on 2026-12-10 (D-10) while phase 6 was running; neither edits an earlier phase's doc. 15 can start now; 14 waits for 6. Both edit `internal/phaserun`, as do 8 and 13: run them one at a time with 8 and 13 and rebase onto whichever lands first.
- Phase 16 was added on 2026-12-10 after phases 12 and 15 landed with no test-first verdict and blocked their dependants (phase 12: daemon restart killed the check mid-settle; phase 15: the run ended in a stop the operator resolved, then landed). Five phases of this plan (2, 7, 12, 14, 15) had `**TDD:**` turned off by hand after the fact. 16 can start now; run it one at a time with 13 (both edit `phaserun`) and with `verify-inconclusive-lifecycle` phase 4 (both edit the boot sequence in `main.go`).
- 9 waits for 12 and 13 because all three edit the Review tab, `TddVerdict.tsx` and `NeedsYou.tsx`. Phases 2, 3, 4 and 5 can run in parallel after 1. 2, 3 and 4 each touch `phaserun`, but in different files: `tdd_rounds.go`, `service.go` copy-back and `review.go`.

## Relation to the settings registry plan

`working/2026/12/09/settings-registry/plan` is the companion plan. The split:
- `quality.level` stays project-scoped in `.claude/project.json` (edited in Project settings, rendered from `requirements.json`). The registry catalogues it with `Scope: project` and links there; it does not store or edit it.
- The registry owns the daemon keys this plan adds: `SWARMERY_QUALITY_GATES` (phase 1), `SWARMERY_TESTWRITER_PERMISSION_MODE` and `SWARMERY_TESTWRITER_TIMEOUT_MIN` (phase 8). Whichever plan lands second registers them; the registry's ratchet test fails otherwise.
- Ordering: registry phase 1 (catalog only) can run any time. Registry phase 2 moves env reads in about 17 files, `phaserun` among them, so it runs after phases 2, 3, 4 and 8 here have merged, or each of those rebases onto it. Do not run both plans' `phaserun` phases at once.

## Risks

- **False positives in `hollow`.** Language-specific skip and assert patterns can misfire. Mitigation: every pattern is per-suite overridable (`tdd.suites[].hollow`), `**TDD allow:**` releases files, and the verdict names the exact pattern and line.
- **Frozen-criteria restore vs legitimate edits.** An operator revising criteria mid-run edits the workspace doc, not the lent copy. Copy-back compares the lent copy against the doc as lent, and keeps the workspace doc's labels. Phase 3 tests that order.
- **Strict cost.** One more headless session per phase. Auto limits it to phases whose complexity routing or blast radius marks them high. The cost is reported per phase.
- **Shared checkout.** Other sessions commit here. Executors run with `isolation: worktree`, and stage explicit paths.

## Definition of Done

- All 15 phases Done, with `swarmery plan-check` exit 0.
- `cd tools/swarmery && make test` and `cd web && npm test` green.
- `scripts/scan-flavor.sh` reports clean.
- A project with no `quality` block and no `**Quality:**` rows shows zero behaviour change, proven by goldens captured in phase 1 and extended in phase 10.
- On this repo, a `**Quality:** strict` dogfood phase produces a test-writer red commit, a TDD `pass`, and per-SC states on the Spec tab.

## Next waves

- Baseline-green check before a phase starts (Anthropic "smoke test first").
- Production-chain check in verify: `make build` (and the project's strict-mode build) as its own item, since green unit tests did not catch the strict-mode case (point H of the 2026-12-09 discussion).
- Strict: operator approves `spec.md` before phase runs, and the test-writer gets call sites of the changed code as a second input (Code Sa). The second needs a D-5 revision, because file lists live in Implementation Details.
- Per-SC source link in `spec.md` (where the criterion came from: ticket, request line).
- Harness revision: the retro counts how often each gate caught something; gates silent for months become candidates to switch off.
- Comprehension-debt signal (Osmani: no current metric captures it): per project, the share of landed phases whose Review tab, diff or undeclared decisions (phase 12) the operator never opened before land, and the trend of undeclared decisions per landed phase. Needs view events the dashboard does not record today.
- Review budget: a phase whose non-test diff exceeds a per-project line budget gets a reviewer `spec`-style note "too large to understand in one read — split", and Auto counts the forecast size band as a strict signal (diff size predicted defects better than surprise in the 2026-10 learning-loop evaluation).
- Decision policy in the plan README: which phases may land without the operator. Needs-you batching.
- Per-phase dollar budget with pause instead of kill.
- Doc-gardening and cleanup routines.
- "Superseded by" marks on archived plans.
- Retention for `refs/swarmery/attempts/*` (phase 14 keeps them forever) and a list of attempts in the phase UI (phase 9 can read the `attempts` API field).
- Revision bodies (`plan_revisions.proposed` / `pre_image`) are nulled 90 days after the decision (`tools/swarmery/docs/plan-revisions.md`): decide whether that is long enough to reconstruct "what was known when".
- Settings registry for every `SWARMERY_*` key: a separate plan, per D-2.
