# Inbox triage fixes (2026-09-30)

**Started:** 2026-09-30 · **Status:** active

## Objective

Fix the systemic defects the 2026-09-30 manual Inbox triage exposed — a D2
classifier that is confidently wrong, run engines blind to account failures,
phases that start on stale trees, a guardrail with false positives, an invisible
auto mode outage and under-counted plugin drift — and re-measure the classifier
on the labels that triage produced. WHAT/WHY and the SC ids live in `spec.md`.

Repo: `/Volumes/Work/swarmery` (control plane `tools/swarmery`, hook in
`plugins/core`). Live DB: `~/.swarmery/swarmery.db` (read-only for every phase).

## Decisions taken in the interview

1. **Failure taxonomy** — add `auth`, `quota`, `api-error` to `FailureCauses`
   (`tools/swarmery/internal/decide/d2.go`) with a parent map onto `other`;
   agreement is `truth == answer || truth == parent(answer)`. *Amended
   2026-10-01:* parents are a list — `auth` also agrees with a legacy
   `blocked-on-operator`, `api-error` with `tool-error` (phase 2, `c35049bf`).
2. **Outcome rule** — purely structural, on columns that exist
   (`turns.stop_reason`, `file_changes`, git tally in `d2_evidence.go`): last
   assistant turn `end_turn`, no edits, no commits, no API error → `shipped` /
   `none` through the existing `RuleAnswer` path (`backend=rules`). No origin tag.
3. **Account breaker** — per-account state in the DB, one gate in
   `internal/runcore` beside `CheckQuotaWith` (`dispatch/service.go:760`,
   `phaserun/service.go:554`, `planrun/service.go:368`), plus a single-flight
   pre-flight probe when the account verdict is older than a TTL.
4. **Worktree base** — stack a phase on its dependency's `run_branch` when every
   unmerged dependency is contained in one tip; otherwise refuse with the
   branches to merge. The daemon never merges.
5. **Auto mode outage** — detect, expose in `/api/health`, alert in the Inbox,
   label as `api-error`. Run behaviour is unchanged.
6. **Eval** — `swarmery decide eval`, an offline replay over the latest label per
   (subject, question); it never writes to `decisions`.
7. **Hook** — two narrow exemptions only: `.env*` skips `.example|.sample|.template`
   basenames; lock files are allowed under the OS temp dir.
8. **Plugin drift (decided 2026-10-01, phase 7 option 1)** — the audit showed
   Claude Code loads the first applicable record in `installed_plugins.json`,
   with no scope ranking, and `resolveFor`
   (`tools/swarmery/internal/plugindrift/plugindrift.go`) already does the same.
   The detector stays; a test pins the loader rule; SC-16 is reworded; the
   repair covers the five live findings only.

## Assumptions made without the operator (challenge before phase 1 starts)

- **A1 — plugin drift.** The last interview question was not answered; the plan
  adopts the recommended option: audit the detector, then an operator-gated repair.
  *Resolved 2026-10-01:* the audit disproved the under-count; see decision 8.
- **A2 — which labels gate SC-7.** 626–697 labels per question were bulk-written
  on 2026-09-26 by an unidentified client; the operator's own triage labels are
  the ~340 written on 2026-09-29/30. The gate runs with
  `--truth-since 2026-09-29T00:00:00Z`; the full set is reported, not gated.
- **A3 — task_type "from the phase doc".** No new plan-format header: a
  phase/plan run drops `planning` from the option set and the digest carries the
  phase name and Goal. A `feature` fallback rule is allowed only if the eval
  shows it beats the model.
- **A4 — Inbox noise.** Rule-answered decisions (`backend=rules`) are left out
  of the Inbox labelling queue by default (still listed on the Decisions page).
- **A5 — blocked re-run guard.** Unchanged state is a fingerprint (base tip,
  ticked count, doc body without Forecast/Completion Report, dependency tips);
  the refusal lapses 24 h after the block and can be forced per request.
- **A6 — pre-flight has two stages.** `claude auth status` (free) cannot see a
  quota or an org-disabled subscription, so a ready status is followed by a
  minimal `claude -p` ping whose output is matched against the failure markers.
- **A7 — auto mode matcher.** It runs over already-ingested `events.payload`
  rows; the transcript parser does not change.

## Phase sequencing

| # | Phase | Doc | Depends on | Parallel with |
|---|-------|-----|------------|---------------|
| 1 | Classifier foundations | `phase-1-classifier-foundations.md` | — | 6, 7 |
| 2 | D2 deterministic rules | `phase-2-d2-deterministic-rules.md` | 1 | 3 |
| 3 | Account circuit breaker | `phase-3-account-circuit-breaker.md` | 1 | 2 |
| 4 | Phase worktree stacking | `phase-4-phase-worktree-stacking.md` | 3 | 2, 5 |
| 5 | Auto mode outage signal | `phase-5-auto-mode-outage-signal.md` | 1, 3 | 4 |
| 6 | Hook exemptions | `phase-6-hook-template-and-tmp-exemptions.md` | — | any |
| 7 | Plugin drift audit and repair | `phase-7-plugin-drift-audit-and-repair.md` | — | any |
| 8 | Quality gate and shadow agreement | `phase-8-quality-gate-and-shadow-agreement.md` | 2, 4, 5, 6, 7 | — |

**Critical path:** 1 → 3 → 4 → 8. Phase 3 precedes 4 and 5 because 3 and 4 both
edit `phaserun/service.go` admission and both add a migration, and 5 reuses the
alert endpoint and Inbox kind that 3 introduces.

## Cross-cutting risks

- **This plan suffers the defect phase 4 fixes.** Until phase 4 ships, a
  dependent phase branches from `main`. Merge each phase's PR before starting
  its dependents.
- **Live DB.** `store.Open` migrates. A worktree binary must never open
  `~/.swarmery/swarmery.db` through it; `swarmery backup` also migrates its
  source. Eval opens with `store.OpenNoMigrate`; ad-hoc reads use
  `sqlite3 -readonly`.
- **Migration slots.** `main` tops out at `0089`; open PRs have claimed `0090`
  before. Phases 3 and 4 take the next free number at branch time and renumber
  on a rebase collision.
- **Unreproducible failure.** The org-disabled state cannot be provoked; it is
  tested with a stub `claude` binary that prints the verbatim text.
- **Local model.** The `--llm` leg needs LM Studio on `localhost:1234`
  (`qwen/qwen3-14b`, `schema=off`, suffix `/no_think`). Without it a phase
  reports rules-only numbers and leaves the gate criterion unticked.
- **Known local test hang.** `make test` stalls in `planrun` `TestHealStale` on
  this machine (pre-existing). Report it; do not fix it here. PRs target `main`:
  `swarmery-ci.yml` does not run on PRs into `dev`. Coverage floor is 70%.
- **Plugin cache.** Hook edits are not live until the cache is synced
  (`scripts/sync-cache.sh`) and consumers run `/plugin update`.
- **Stacked PRs.** A squash-merge of the lower branch forces a rebase of the
  upper one; phase 4 tells the executor which base its worktree has.

## Definition of Done

- Every SC in `spec.md` is covered by a ticked phase criterion.
- `swarmery decide eval --truth-since 2026-09-29T00:00:00Z --llm` meets
  85 / 90 / 90 and the count and values of `decisions.ground_truth` are unchanged.
- `make build && make test` (modulo the known hang) and the marketplace gates
  pass on `main`; the daemon is reinstalled by the operator and `/api/health`
  shows `autoModeClassifier` and `pluginDrift` 0/0.
- `plan/SUMMARY.md` is written by phase 8.
