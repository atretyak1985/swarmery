# Complexity routing — pick model, effort and recipe by how hard the work is

**Started:** 2026-09-27 · **Status:** archived

## Objective

Before a board card or a plan phase runs, score how complex it is from facts the
daemon already has, map the score to a tier (S / M / L / XL), and pick the
**model**, **effort** and (for cards) **playbook** from a per-tier policy. Every
pick is recorded with its signals and reason. The router ships in **shadow**
(record, do not act), is measured against real outcomes, and only then is
switched to **active** per spawn surface. An explicit operator choice — on the
card, in the phase doc, or in the run request — always wins.

Today this decision is close to arbitrary:

- Board cards: `autoProfile` (`tools/swarmery/internal/dispatch/service.go:990`)
  picks `plan-first` vs `standard` from prompt length (> 1500 bytes) and
  dependencies only. Model = card → playbook `model:` → `DefaultModel`
  (`claude-sonnet-5`, `internal/dispatch/runner.go:74`). Effort is one global
  env knob (`SWARMERY_DISPATCH_EFFORT`, default `medium`, `runner.go:85-88,200`)
  — `dispatch.RunSpec` (`runner.go:14`) has no per-run `Effort` field at all.
- Phase runs: model ladder request → doc `**Model:**` → env → default
  (`internal/phaserun/service.go:359`), effort ladder request → doc
  `**Effort:**` → env → `DefaultEffort=high` (`service.go:423`, `runner.go:139`).
  The planner's `## Forecast` prior (`size_band`, `areas`, `risks`, stored in
  `phase_forecasts`, migration 0079) is never used to choose anything.
- `internal/decide` explicitly refuses to pick a model or effort
  (`internal/decide/decide.go` package doc; migration 0083 header).

## Architecture decisions

- **D1 — new pure package `internal/route`.** `Signals` in, `Decision` out;
  no I/O, no LLM, no clock. Same input ⇒ same output, table-tested. Signal
  *extraction* (DB/git reads) lives beside each caller, not in the package.
- **D2 — own table `route_decisions` (migration 0088), NOT `decisions`.** The
  0083 contract says no model/effort choice consults `decisions`; reusing it
  would silently break that documented rule. No FK to hot tables (0073 lesson),
  indexed on `(subject, id)` and `(created_at)`.
- **D3 — the router takes the slot just above the env/default rung, never above
  an explicit choice.** Dispatch model: card → playbook `model:` → **route** →
  `DefaultModel`. Dispatch effort: **route** → env → `DefaultEffort`. Phase:
  request → doc → **route** → env → default. Dispatch playbook: card → **route**
  (replaces `autoProfile`) — `review-heavy` stays never-auto-selected, exactly as
  `autoProfile`'s comment requires.
- **D4 — modes per surface via env**, `SWARMERY_ROUTE_DISPATCH` and
  `SWARMERY_ROUTE_PHASERUN` ∈ `off | shadow | active`, default `shadow`
  (mirrors `decide`'s shadow-first default). Weights/tier cut-offs/policy
  overridable by a JSON file at `SWARMERY_ROUTE_POLICY`; defaults in code.
- **D5 — history signal is gated by sample size.** A project/area failure-rate
  signal only contributes with ≥ 5 samples; the calibration report reuses
  `calibration.MinSamples` (20) before it shows any per-tier rate
  (`internal/calibration/calibration.go`).
- **D6 — out of scope:** account choice by remaining quota; auto-selecting
  `verify: strict`; multi-runtime. Listed as follow-ups in the Definition of Done.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Pure router package | `phase-1-route-package.md` | — |
| 2 | Signals + shadow recording | `phase-2-signals-shadow.md` | 1 |
| 3 | Outcome join, API and UI | `phase-3-outcomes-ui.md` | 2 |
| 4 | Active mode on both surfaces | `phase-4-active-mode.md` | 2 |
| 5 | Quality gate | `phase-5-quality-gate.md` | 3, 4 |

Critical path: 1 → 2 → 4 → 5. Phase 3 and 4 can run in parallel after 2 (they
touch different files: 3 = api/web/outcome writer, 4 = spawn wiring).

**Operator gate between 3 and switching to active in production:** phase 4 ships
the code with the default still `shadow`. Flipping the env to `active` on the
live daemon is the operator's call after ≥ 2 weeks of shadow data in the phase 3
report.

## Risks

- **Cheap tier under-powers real work** (haiku on a task that needed sonnet) →
  shadow period + per-tier failure rate in the report; `S` default is
  conservative (haiku only below score 20, no deps, no risk paths).
- **Two ladders drift** (dispatch vs phaserun) → both call the same
  `route.Decide`; a test pins that equal signals give equal picks.
- **Migration slot collision** (happened before: 0052/0053) → phase 2 takes the
  next free number at execution time (0088 as of 2026-09-27) and says so.
- **Resume inherits the wrong effort** — phaserun continuations must keep the
  routed effort (`service.go:1081` inherits the whole spec; dispatch must do the
  same once `RunSpec.Effort` exists).
- **Local `make test` hangs on planrun `TestHealStale`** (known, pre-existing) —
  verification runs targeted packages; CI is the full gate.

## Definition of Done

- `internal/route` exists, pure, ≥ 90% statement coverage.
- Every dispatched card and phase run writes one `route_decisions` row
  (shadow or active) with signals, score, tier, pick, applied flag and the rung
  that actually won.
- Outcomes (verify verdict, run state, cost) are joined to those rows and the
  dashboard shows per-tier outcome and cost, hidden below 20 samples.
- `active` mode applies the pick on both surfaces without ever overriding an
  explicit choice; `off` restores today's behaviour byte-for-byte.
- `make build` and targeted `go test` green; CI green on the PR.
- Follow-ups filed (not built): quota-aware account choice, auto `verify:
  strict`, weight tuning from shadow data.
