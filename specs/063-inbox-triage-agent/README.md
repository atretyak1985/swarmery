# Inbox triage agent

**Started:** 2026-10-06 · **Status:** active

**Task-id:** `2026-10-06-inbox-triage-agent` · **Repo:** `/Volumes/Work/swarmery` (`tools/swarmery` only) · **Spec:** [spec.md](spec.md)

## Objective

Hand the Inbox backlog to an agent without giving up the operator's gates. A triage run labels the classifier queue, closes informational findings, and leaves a verdict with its reasoning on everything it may not decide. A banner offers the run when decisions have waited a day; a nightly routine keeps the classifier queue drained. Health's friction groups and failing agents feed the same run, so a signal is either muted as noise or becomes an Inbox decision.

## Architecture decisions (verified in code)

1. **The agent proposes, the daemon applies.** A new package `internal/triage` owns runs, verdicts and a policy table. The model sits behind one interface (`Judge`) and returns values only; every write goes through `Service.record`, which checks the policy first. Kinds `approval`, `proposal` and `alert` are on a deny list: a verdict naming them is stored as `rejected` and nothing else is written. This follows the `internal/routines` idiom (interfaces at every process boundary, `now`/`Go` seams, `HealStale`, per-service single-flight: `internal/routines/scheduler.go:18-81`, `store.go:374`).
2. **One `Source` per kind**, implemented next to the data it owns: classifier, lesson and retirement sources in `internal/triage`; advisor, friction and agent sources in `internal/api` because they need `Handler` helpers (`buildRetroRecommendations` attribution at `internal/api/retro.go:1245`, `errorGroups` at `internal/api/errors.go:139`, `buildRetroAgents` at `retro.go:459`). The service reaches the API package the same way routines do: `api.AttachTriage(svc)` beside `api.AttachRoutines` (`internal/api/routines.go:31-34`, wired at `cmd/swarmery/main.go:2131-2137`).
3. **A label has a source.** `decisions.ground_truth_source` (`operator` | `agent` | `observed`), written by `decide.RecordGroundTruth` (`internal/decide/decide.go:388`). The only writers today are the API handler (`internal/api/decisions.go:100`, operator) and D1's run-end truth (`internal/decide/d1.go:177`, observed). An agent label never overwrites an existing label; an operator label always wins. Every reader that feeds a threshold skips agent rows: `evalTruthSet` (`eval.go:252`), `Summary` (`d2.go:490`), `newCausesInUseSince` (`d2.go:91`).
4. **System sessions leave the queue at the query.** The System project is the `projects` row whose `path` equals `ingest.systemBase()` (`internal/ingest/ingest.go:1399`; no flag column). `decide.LabelQueue` (`internal/decide/queue.go:59`) takes that path and drops its sessions unless asked. The D2 labeler keeps classifying them; only the operator-facing queue changes. Triage judge calls are themselves System sessions (`systemspawn.Attach` sets their cwd), so this decision is also what stops triage from feeding its own queue.
5. **The judge is a headless `claude -p`** spawned exactly like `internal/decide/claude.go:73-82` (`claudebin.Resolve` + `systemspawn.Attach` + `systemspawn.Run`, `--setting-sources project,local`), with `--output-format json` so the run can record session id and cost. Model defaults to `routines.DefaultModel` (`internal/routines/runner.go:41`), override `SWARMERY_TRIAGE_MODEL`. One call per item; a failed or unparsable call writes nothing for that item.
6. **Deterministic where no judgment is needed.** Dismissing an informational recommendation (R9) and flagging a failing agent are rule decisions and spend no tokens (`Decider` interface on the source).
7. **Classifier evidence is richer than D2's.** The judge gets what the local model saw (`d2Digest`, `internal/decide/d2.go:215`, 1,500-byte tail) plus the opening user turn and the last four turns from `turns.text`; `decide` exports one function for the first half.
8. **Audit sample = unapplied agent labels.** Up to 5 sessions per run are judged but not written to `ground_truth`; their verdicts sit in state `sample`, so the questions stay in the queue and the Inbox shows the agent's answer. Agreement is a join between those verdicts and operator-source labels; nothing is copied.
9. **Suggestions are applied by the daemon through the manual code path.** `POST /api/triage/verdicts/{id}/accept` calls the functions the buttons already use: `lessons.Accept` / `Dismiss` (`internal/lessons/review.go:320,328`), `lessons.ConfirmRetirement` / `KeepLesson` (`retire.go:553,569`), and helpers extracted from `patchRecommendation` (`internal/api/retro.go:1440`) and `improveRecommendation` (`internal/api/improve.go:116`). A fix card is created with `RoutinesTaskCreator.CreateTask` (`internal/api/routines_taskcreator.go`) in column `todo` — the only column the dispatcher claims (`internal/dispatch/service.go:442`); the click is the operator's acceptance.
10. **Advisor rule classes are a closed table in code**: informational `R9`; fixable by a task `R3, R7, R10, T1`; about an agent or skill `R2, R4, R8, R11, T2` (only when the target is in the improve registry, `internal/improve/preview.go:18`); everything else plain. `T1` (fixable friction group) and `T2` (failing agent) are filed by triage into `recommendations`; the advisor's sweep ignores rules it did not evaluate (`internal/advisor/advisor.go:270`), so it never closes them.
11. **Friction state is derived, only mutes are stored.** `untriaged | muted | tracked | fix_proposed` is computed in `buildRetroFriction` (`internal/api/retro.go:644`) from a new `friction_mutes` table and open `error_group` recommendations. Key = `normalizeErrKey` (`internal/api/errors.go:57`), the same normalisation R3 uses.
12. **No new WS event type.** The banner polls `GET /api/triage/runs/active` while a run is live, as the Routines page polls runs (`internal/routines/doc.go:19-22`).
13. **The nightly run is a seeded routine with one `command` step** calling a new CLI subcommand over HTTP (`swarmery triage run`, same shape as `cmdStatus`, `cmd/swarmery/console.go:34`). Seed files are applied by `swarmery routine seed --from` (`cmd/swarmery/main.go:704-730`), not at daemon start, so seeding is an operator step in phase 9.

## Phase sequencing

| # | Phase | Doc | Depends on | Parallel |
|---|-------|-----|------------|----------|
| 1 | Label source + System sessions out of the queue | `phase-1-label-source.md` | — | with 2 |
| 2 | Triage core: runs, verdicts, policy, judge | `phase-2-triage-core.md` | — | with 1 |
| 3 | Classifier source: agent labels, audit sample, undo | `phase-3-classifier-source.md` | 1, 2 | with 4 |
| 4 | Advisor, lesson and retirement sources + accept | `phase-4-decision-sources.md` | 2 | with 3 |
| 5 | Web Inbox: banner, suggestions, handled-by-agent | `phase-5-web-inbox.md` | 3, 4 | with 6, 7 |
| 6 | Nightly routine + `swarmery triage run` | `phase-6-nightly-routine.md` | 3 | with 5, 7 |
| 7 | Health sources: friction groups, failing agents | `phase-7-health-sources.md` | 4 | with 5, 6 |
| 8 | Web Health: friction states and count | `phase-8-web-health.md` | 5, 7 | — |
| 9 | Quality gate + first live run | `phase-9-quality-gate.md` | 6, 8 | — |

**Critical path:** 2 → 4 → 7 → 8 → 9. Phase 1 is the cheapest win (the queue drops from 1,071 to about 215 sessions) and can ship alone.

**Branches:** one branch per phase off `main`, `feat/inbox-triage-p<N>-<slug>`, each its own PR; a later phase starts after its dependencies are merged. Worktree per phase: `/Volumes/Work/swarmery-triage-p<N>`.

**Migration numbers:** `main` ends at `0093`. Open work holds `0094` (`perf/overview-series`) and `0095`–`0097` (`../../needs-you-queue/plan/`). Reserved here: phase 1 → `0098`, phase 2 → `0099`, phase 7 → `0100`. *(Updated 2026-10-06: phase 1 landed as `0098`; phase 2 landed as `0100_triage.sql` — renumbered at merge because `0099_reply_extracts.sql` took its slot. Phase 7 therefore takes `0101`, or the next free number at the time.)* Every executor re-checks `ls tools/swarmery/internal/store/migrations` on `main` and `git ls-tree origin/<branch>` for each open branch before committing, and takes the next free number if its own is taken (`internal/store/migrate_collision_test.go` refuses duplicates at startup).

## Defaults this plan sets

| Setting | Default | Override |
|---|---|---|
| Judge model | `routines.DefaultModel` | `SWARMERY_TRIAGE_MODEL` |
| Items per operator run | 300 | `SWARMERY_TRIAGE_CAP`, request `cap` |
| Sessions per nightly run | 60 | `--cap` in the seed file |
| Audit sample per run | 5 sessions | `SWARMERY_TRIAGE_SAMPLE` |
| Banner threshold | oldest agent-eligible item > 24 h | constant in `inboxModel.ts` |
| Friction mute | 30 days | constant in `internal/triage` |
| Failing agent | ≥ 5 runs and behaviour-failed share ≥ 0.5 in 14 days | `SWARMERY_TRIAGE_AGENT_ERROR_RATE` |
| Nightly schedule | `30 3 * * *` | Routines page |

## Cross-cutting risks

- **Agent labels move the accuracy number.** 49% of existing labels differ from the local model. Mitigation is structural: phase 1 lands the source column and the reader filters before any agent label can be written (phase 3 depends on 1).
- **Cost of the first run.** About 215 sessions, one call each, is unmeasured. Phase 9 runs with `cap=20` first and records the cost before the full run.
- **Session content leaves the machine through the judge.** `internal/decide/claude.go:17-20` keeps its Claude backend off for that reason. These are Claude Code transcripts already, and the path is the daemon's standard headless spawn; the nightly routine is still a visible, disable-able routine, and `SWARMERY_ROUTINES=0` stops it.
- **Two paused accounts** (`workco`, `default`) may make every judge call fail. A run then records failures and writes nothing (SC-7); phase 9 needs at least one working account.
- **Shared checkout, live janitor.** Other sessions commit in this repo and the daemon's worktree janitor has removed sibling worktrees before: work in the phase worktree, stage explicit paths, commit early; recreate with `git worktree prune` then `git worktree add`.
- **`make test` duration.** The full Go suite is slow; each phase verifies its own packages first and runs `make test` once at the end. Never pipe it through `tail` (that hides the exit code).
- **Formatter is biome** — never `npx prettier` in `web/`.
- **Coverage floor 70%** — each Go phase ships its tests in the same commit.

## Pre-mortem (three likeliest failures → where the plan answers them)

1. **A run resolves something it must not.** → Phase 2 puts the deny list and policy check in `Service.record`, the only write path, and tests it with a stub judge that returns verdicts for `approval`, `proposal` and `alert`.
2. **Suggestions pile up and repeat every night.** → Phase 2: an item with an open verdict is not judged again; phase 4: a suggestion whose item changed is marked stale on read and on accept.
3. **Triage judges its own sessions forever.** → Decision 4: judge sessions are System sessions and phase 1 removes those from the queue; phase 3 depends on phase 1.

## Definition of Done

- [x] SC-1 … SC-25 in spec.md ticked by their covering phases.
- [x] Eight phase PRs (phases 1–8) merged to `main`, each green on `swarmery-ci`; phase 9 changes no source.
- [x] Phase 9 Completion Report pastes `make test`, `npm run build`, `npm test`, `scripts/scan-flavor.sh` output and the first live run's record.
- [x] `plan/SUMMARY.md` written by the phase 9 executor.
