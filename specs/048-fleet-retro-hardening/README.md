# Fleet hardening from the 2026-08-11 → 2026-08-24 retrospective

**Started:** 2026-08-24 · **Status:** archived

**Task id:** `2026-08-24-fleet-retro-hardening`
**Scope:** all seven retrospective items, with items 1–3 reframed from "build" to
"measure, bind, extend" because they shipped inside the measurement window.
**Planner:** implementation-planner scale (7 phases, multi-week).
**Spec:** [`spec.md`](spec.md) — SC-1 … SC-12.

## Objective

Make the fleet's existing detection **bind**. The retrospective asked for seven
improvements; research into the repo found that six of the seven already have a
working detector or contract, and that none of them changes an outcome:

- `advisor.r9FatSessions` names fat sessions and even recommends the fix in its
  own detail string — and nothing acts on it.
- `advisor.r7StaleArchitectureMap` computes map age against HEAD — and nothing
  gates on it.
- `verify.ParseVerdict` distinguishes `INCONCLUSIVE` from `FAIL` with a
  deliberate bias-to-reject — and an inconclusive phase still reads as done.
- `wsingest.parseCompletionReport` reads the report section — and an empty one
  closes a phase anyway.
- `plugins/core/hooks/bash-shape-guard.sh` refuses three malformed command
  shapes — with `BLOCK_EXIT=0`, so it refuses nothing.

So the work is mostly *wiring and gating*, not new machinery. That is why the
plan front-loads measurement (Phase 1) and gating (Phases 4, 7) over new rules.

### A note on baselines

Items 1, 2 and 3 shipped in commits `24faf05`, `190f4ce` and `22d9e18` — inside
the retro window. Every count the retro quotes for those items (multi-op ×20 and
×19, 77 classifier refusals, deny-directory ×19, read-before-write ×20) measures
the fleet *before* the fix existed. **Do not treat those numbers as this plan's
baseline.** Phase 1 establishes a real one; Phase 3 re-measures the delegation
groups. Where a phase's acceptance criterion needs a before/after, it names the
measurement it must take rather than inheriting a stale figure.

## Architecture decisions

**AD-1 — The guard's burn-in gets a counter, not a longer comment.**
`bash-shape-guard.sh` currently prints its decision to stderr and exits 0. stderr
reaches the model but is not durably queryable, so nobody can answer "how many
`multi-mutation` hits, and how many were false positives?" — which is exactly the
question the flip depends on. Phase 1 appends a structured line per decision to a
counter file and adds a reader. Chosen over parsing transcripts after the fact
because the hook already holds the rule id at decision time.

**AD-2 — The flip is per-rule, not global.**
`BLOCK_EXIT` is one variable for three rules. One noisy rule therefore holds back
the two clean ones, or drags them into blocking with it. Phase 2 makes
enforcement per-rule so `heredoc` can block while `multi-mutation` stays in warn.
This directly addresses the guard's own recorded fear: "treating a pipe chain as
many is exactly the false positive that gets a guard switched off."

**AD-3 — Keep `cd X && make test` legal.**
The retro asked to forbid `&&`, `;` and `cd` outright. The shipped guard
deliberately does not, because `cd tools/swarmery && make test` is canonical in
this repo's own `CLAUDE.md`, and the guard segments on sequencing operators while
counting only *mutating* segments. **This plan keeps that decision** and reads
the retro's intent as the narrower SC-3: forbid the shapes that actually failed
(worktree escape, ambiguous relative-path `git`), not the operator syntax that
works. A blanket `cd`/`&&` ban would break documented commands and get the guard
switched off — the failure mode the guard's own header warns about.

**AD-4 — Verification gates by absence of a verdict, not by a bad verdict.**
`stampInconclusive` is already the fail-safe for every infra failure, so the
signal exists and is trustworthy. Phase 4 changes what *consumes* it: a phase
whose latest verdict is `INCONCLUSIVE` (or missing) must not present as complete.
This is a read-side change in `phaserun`/`api`, not a rewrite of `verify`.

**AD-5 — Fix the verifier before widening it.**
Retro item 5 suspects `verification-agent` (p95 47s) and `test-writer`
(p95 1s, $0.00) share one infrastructural start-up failure with item 2. A
`test-writer` p95 of 1 second at **zero cost** means the model was never
invoked — that is a spawn or resolution failure, not a fast test. Phase 4
diagnoses before it gates, so the gate does not simply convert an invisible
failure into a universally blocked fleet.

**AD-6 — Freshness gates the *research* run, not every run.**
Gating all work on map freshness would stall the fleet whenever a map ages.
Phase 6 scopes the precondition to research/exploration-shaped runs, which is
where the 255 search-loop firings and the `general-purpose` cost share
($836.77) actually accrue.

**AD-7 — Phase 7 is last in sequence but first in value.**
The Completion Report gate is what lets the *next* window judge Phases 1–6. It
is sequenced last only because it should gate the finished shape of phase
closure. If schedule pressure appears, Phase 7 is the one to pull forward, not
drop — the retro is explicit that churn was measurable for only two tasks, so
without it the next window verifies nothing.

## Real file paths

| Concern | Path |
|---|---|
| Bash shape guard | `plugins/core/hooks/bash-shape-guard.sh` |
| Read-before-write hook | `plugins/core/hooks/read-before-write.sh` |
| Hook registration | `plugins/core/hooks/hooks.json` |
| Hook behavioural tests | `scripts/tests/protect-sensitive-files.test.sh` (pattern to follow) |
| Editing role docs | `plugins/core/agents/{implementation-agent,tech-lead}.md`, `plugins/design-pack/agents/design-implementer.md` |
| Dispatch prompt contract | `tools/swarmery/internal/dispatch/prompt.go` |
| Plan-doc lending | `tools/swarmery/internal/worktree/plandoc.go` |
| Verdict parsing | `tools/swarmery/internal/verify/verdict.go` |
| Verify service / fail-safe stamp | `tools/swarmery/internal/verify/service.go` |
| Phase run service | `tools/swarmery/internal/phaserun/service.go` |
| Retro rules (R7, R9) | `tools/swarmery/internal/advisor/rules.go` |
| Routines scheduler | `tools/swarmery/internal/routines/{scheduler.go,executor.go,config.go}` |
| Completion Report ingest | `tools/swarmery/internal/wsingest/epics.go` |
| Epic lifecycle API | `tools/swarmery/internal/api/epics.go` |
| Architecture map skill | `plugins/architecture-pack/skills/architecture-map/` |

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Burn-in telemetry for the shape guard | [`phase-1-guard-telemetry.md`](phase-1-guard-telemetry.md) | — |
| 2 | Per-rule enforcement + two new shape rules | [`phase-2-guard-enforce-extend.md`](phase-2-guard-enforce-extend.md) | 1 |
| 3 | Read-before-write protocol + delegation brief gaps | [`phase-3-protocol-and-brief.md`](phase-3-protocol-and-brief.md) | — |
| 4 | Repair and gate the verification layer | [`phase-4-verification-gate.md`](phase-4-verification-gate.md) | — |
| 5 | Session budget + monitoring as a routine | [`phase-5-session-budget.md`](phase-5-session-budget.md) | — |
| 6 | Architecture-map freshness as a precondition | [`phase-6-map-freshness.md`](phase-6-map-freshness.md) | — |
| 7 | Mandatory Completion Report and lesson at phase close | [`phase-7-closure-gate.md`](phase-7-closure-gate.md) | 4 |

**Critical path:** 1 → 2 (the flip decision needs counted hits) and 4 → 7 (the
closure gate should compose with the verification gate rather than duplicate it).
Phases 3, 5 and 6 are independent of everything and of each other — they can run
in parallel with the 1→2 chain by three separate executors.

Longest chain is 1 → 2 (guard) and 4 → 7 (gating), both two phases deep, so with
parallel execution the plan is roughly two phase-widths of wall-clock, not seven.

## Risks

| Risk | Mitigation |
|---|---|
| The 2026-08-31 date fires before Phase 1 lands, flipping all three rules to blocking with zero counted evidence. | **Highest-urgency item in the plan.** Phase 1 must either land before 2026-08-31 or explicitly push `ENFORCE_FROM`. Phase 1's acceptance criteria include leaving the guard non-blocking if the counter is not yet reviewed. |
| A new guard rule (SC-3) produces false positives on legitimate commands, and the operator disables the whole guard. | Land new rules in warn mode with the same counter (AD-1), and make enforcement per-rule (AD-2) so one bad rule cannot poison the others. |
| The verification gate (SC-6) blocks the whole fleet because the seconds-fast failure is widespread. | Phase 4 diagnoses (SC-7) before it gates (SC-6), in that order, in one phase. The gate ships only with the diagnosis in hand. |
| Retro counts are pre-fix and get used as a baseline, making Phases 1–3 look effective when nothing changed. | Stated explicitly under "A note on baselines"; Phase 1 establishes a real baseline, Phase 3 re-measures. |
| The closure gate (SC-11/SC-12) becomes friction agents route around by writing an empty-but-present report. | Gate on substance, not presence — a report must name files or commits. Accept that this is imperfect and record it as a known limit rather than over-engineering a prose detector. |
| Scope is seven items; an executor tries to do all of it in one session and reproduces the fat-session problem the plan is trying to fix. | Each phase doc is self-contained with its own copy-paste prompt; the sequencing table's parallelism is explicit so phases are dispatched separately. |

## Definition of Done

- All twelve SC items in [`spec.md`](spec.md) are ticked, each by the phase that declares it under **Covers:**.
- `bash-shape-guard.sh` is either enforcing per-rule with counted evidence written down, or explicitly and deliberately still in warn mode with `ENFORCE_FROM` pushed and the reason recorded — never enforcing by default date with no review.
- A phase that could not be verified does not read as complete anywhere in the dashboard.
- Closing a phase without a Completion Report and a lesson is refused.
- The two stale-map projects have current maps.
- `make test` and `go vet ./...` pass in `tools/swarmery`; `bash -n` and `shellcheck -S error` pass on every touched script; `scripts/scan-flavor.sh` reports `✓ clean`.
- Every touched plugin's `plugin.json` has a semver bump, with the marketplace `metadata.version` tracking core.
- Each phase doc's `## Completion Report` is filled — this plan is the first test of its own SC-11.

## Execution record (2026-08-24)

All seven phases shipped in one session, on branch `feat/fleet-retro-hardening`
(PR #262). Each phase doc carries a filled `## Completion Report` — this plan is
the first thing SC-11 was tested against.

| # | Phase | Commit |
|---|---|---|
| 1 | Burn-in telemetry | `ab28125` |
| 2 | Per-rule enforcement + 2 rules | `24a8945` |
| 3 | Protocol + delegation brief | `b455cf0` |
| 4 | Verification repair + gate | `2fe83c2` |
| 5 | Session budget + routine | `d8cbac7` |
| 6 | Map freshness | `7f30e6e` |
| 7 | Closure gate | `7e4e15f` |
| — | Linux portability (found by phase 1's CI change) | `925f39f`, `191e8ac` |

### Three numbers in the retro that were wrong, corrected here

1. **`test-writer` p95 1s at $0.00 is mostly a MEASUREMENT artifact.** Six of the
   seven `verification-agent` runs in the window kept the Agent tool's *launch
   round-trip* as their duration, because the tool result carried no parseable
   `toolUseResult` — so `ingest.reconcileAsyncSubagent` never ran and the
   sidechain was never parented. Two `test-writer` spawns were genuinely rejected
   before the model (retried 32s later with the role inlined into the prompt).
   One verification did die on `fork/exec …/claude: no such file or directory`.
   The ingest attribution bug is a follow-up; until it is fixed, that p95 is not
   a health signal.
2. **The deny-directory group is a credential rule catching credential
   TEMPLATES.** All 68 occurrences: 57 `.env*`, 10 `node_modules`/`dist` (all
   pre-window), 1 secrets dir. 18 of the 19 in-window are `.env*.example`. The
   plan-doc lending commit was never going to close it.
3. **The search-loop "255" is an all-time count.** Under the corrected detector:
   251 all-time, **49 in the window across 494 sessions (9.9%)**, all `main`.
   Quote it as a rate next time.

### The unplanned finding

Phase 1 put every `scripts/tests/*.test.sh` into CI (five had been listed by
hand; four suites had never run there). The first CI run then failed — on a
Linux `stat` incompatibility that had been breaking `statusline.sh` outright,
`session-start.sh` silently, and the brand-new Phase 6 hook completely. GNU's
`stat -f` is not an error, so the usual `stat -f || stat -c` fallback never runs
off macOS. Closed as a class by `scripts/tests/portable-shell.test.sh`, which
fails the build on the BSD-only shapes and additionally proves the invariant by
executing it on whichever form the current machine has.

That is the plan's own thesis arriving twice: the detection existed, and nothing
made it bind. The test existed, and nothing ran it.
