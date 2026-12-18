# Phase 1 — Pure router package
Status: Done

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/complexity-routing` · **Depends on:** — · **Estimate:** 2–3 h

## Goal

A pure Go package `internal/route` that turns a `Signals` value into a
`Decision` (score, tier, model, effort, playbook, reasons). No I/O besides
loading an optional policy file; no LLM; deterministic.

## Files to Create / Files to Modify

Create:
- `tools/swarmery/internal/route/route.go` — types, `Score`, `Decide`
- `tools/swarmery/internal/route/policy.go` — `Policy`, `DefaultPolicy()`, `LoadPolicy(path)`, `Mode`, `ModeFromEnv(name)`
- `tools/swarmery/internal/route/route_test.go`, `policy_test.go`

Modify: none.

## Implementation Details

```go
type Surface string // "dispatch" | "phaserun"

type Signals struct {
	Surface      Surface
	PromptBytes  int      // card prompt length; 0 for phases
	FileScope    int      // declared files/globs; -1 = unknown
	Areas        int      // distinct dirs at depth 2; -1 = unknown
	RiskPaths    []string // matched risky paths (migrations, auth, api contract, lockfiles)
	Deps         int
	ForecastSize string   // phase prior size_band XS|S|M|L|XL; "" = none
	HistFailRate float64  // recent failure rate for the same project/areas
	HistSamples  int
}

type Decision struct {
	Score    int
	Tier     string   // S | M | L | XL
	Model    string   // alias: haiku | sonnet | opus
	Effort   string   // low | medium | high | xhigh | max
	Playbook string   // standard | plan-first ("" on phaserun)
	Reasons  []string // one line per contributing signal, e.g. "file_scope=7 (+20)"
}
```

Default weights (`DefaultPolicy()`), points summed then clamped to 0..100:

| Signal | Points |
|---|---|
| PromptBytes | <400: 0 · <1500: 10 · <4000: 20 · else 30 (ignored when ForecastSize set) |
| ForecastSize | XS 0 · S 10 · M 25 · L 40 · XL 55 |
| FileScope | -1: 10 · 0–1: 0 · 2–5: 10 · 6–15: 20 · >15: 30 |
| Areas | -1 or ≤1: 0 · 2–3: 10 · >3: 20 |
| RiskPaths non-empty | +15 |
| Deps > 0 | +10 |
| HistFailRate ≥ 0.3 with HistSamples ≥ 5 | +15 (else 0, reason says "history: n<5, ignored") |

Tiers: S < 20 ≤ M < 45 ≤ L < 70 ≤ XL.

Default per-tier pick:

| Tier | Model | Effort | Playbook (dispatch) |
|---|---|---|---|
| S | haiku | low | standard |
| M | sonnet | medium | standard |
| L | opus | high | plan-first |
| XL | opus | xhigh | plan-first |

Rules:
- `Decide` never returns `review-heavy` (the `autoProfile` rule, `internal/dispatch/service.go:983-989`).
- A policy file (`SWARMERY_ROUTE_POLICY`, JSON) may override weights, cut-offs and the tier table; unknown keys → error naming the key; an invalid effort (checked with `claudeflags.NormalizeEffort`) or model alias (checked with `planning.ResolveModel`) → error. A missing file at the env path → error; env unset → defaults.
- `ModeFromEnv(name)` returns `off | shadow | active`, default `shadow`, unknown value → `shadow` + a logged warning (an operator typo must not disable recording or flip to active).
- `Reasons` must let an operator reconstruct the score by hand.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery  Branch: feat/complexity-routing (create from main if absent)
Plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/09/27/complexity-routing/plan/

Read first for conventions:
- tools/swarmery/internal/dispatch/service.go lines 925-1010 (resolvePlaybook, autoProfile)
- tools/swarmery/internal/surprise/config.go (env-knob + default-weights idiom)
- tools/swarmery/internal/claudeflags/effort.go (NormalizeEffort, ValidEfforts)
- tools/swarmery/internal/planning/runner.go:105 (ResolveModel)
- this phase doc's Implementation Details — the tables are the spec

Tasks:
1. Create internal/route with route.go + policy.go exactly per Implementation Details.
2. Table tests: one case per tier boundary (19/20, 44/45, 69/70), every signal row,
   ForecastSize replacing PromptBytes, history ignored below 5 samples, clamp at 100,
   never review-heavy, Reasons sum equals Score.
3. Policy tests: defaults, partial override file, unknown key error, bad effort error,
   bad model error, missing-file error; ModeFromEnv default/valid/unknown.
4. Package doc comment stating: pure, deterministic, never overrides an explicit choice
   (callers own precedence), review-heavy never auto-selected.

Verify (run each, paste output):
- go -C /Volumes/Work/swarmery/tools/swarmery vet ./internal/route/
- go -C /Volumes/Work/swarmery/tools/swarmery test -cover ./internal/route/

TICK CONTRACT: at start flip `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc and flip each Acceptance Criteria box it
satisfies `- [ ]` → `- [x]`, one edit per task, never batched. When the last box is
ticked fill `## Completion Report` (what shipped, commits, verification output,
deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back: files created, coverage %, commit sha. Do not push.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `internal/route` exists with `Signals`, `Decision`, `Decide`, `Policy`, `DefaultPolicy`, `LoadPolicy`, `ModeFromEnv` — `go -C /Volumes/Work/swarmery/tools/swarmery vet ./internal/route/` exits 0
- [x] Tier-boundary, per-signal and never-review-heavy tests pass — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/route/ -run TestDecide` exits 0
- [x] Policy file and mode tests pass — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/route/ -run 'TestPolicy|TestMode'` exits 0
- [x] Statement coverage ≥ 90% — `go -C /Volumes/Work/swarmery/tools/swarmery test -cover ./internal/route/` reports ≥ 90.0%
- [x] Decision code imports no `database/sql`, `os/exec` or `net/http` — `grep -E '"(database/sql|os/exec|net/http)"' /Volumes/Work/swarmery/tools/swarmery/internal/route/route.go /Volumes/Work/swarmery/tools/swarmery/internal/route/policy.go` prints nothing (phase 2 adds `store.go`, the package's only DB file)

## Notes

Default weights are a starting guess; phase 3's report is what tunes them. Keep
the numbers in one table in `policy.go` so a tuning PR is a one-hunk diff.

## Forecast

```yaml
kind: prior
written_at: 2026-09-27T21:00:00Z
areas: [internal/route]
files: [tools/swarmery/internal/route/*.go]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["policy JSON override semantics (partial vs full) ambiguous"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-09-27T21:40:00Z
areas: [internal/route]
files: [tools/swarmery/internal/route/route.go, tools/swarmery/internal/route/policy.go, tools/swarmery/internal/route/route_test.go, tools/swarmery/internal/route/policy_test.go]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["planning.ResolveModel rejects the default tier-S alias 'haiku' (Models = opus|sonnet|fable) — validator must accept haiku explicitly", "encoding/json map values are replaced, not merged — tier table and forecast sizes must be structs for partial overrides to merge", "planning import pulls database/sql + os/exec transitively (acceptance grep is file-literal, so it passes)"]
confidence: 0.8
```

## Completion Report

**Shipped** — commit `8a32fde5` `feat(route): add pure complexity router package` on branch
`feat/complexity-routing` (worktree `/Volumes/Work/swarmery/.claude/worktrees/agent-a1337b48120024ce4`,
branched from `origin/main` ff6c44e5). Not pushed. Files, 918 lines added in total:
- `tools/swarmery/internal/route/route.go` (224): package doc, `Surface`, `Signals`, `Decision`, `Score`, `Decide`, tier/playbook consts
- `tools/swarmery/internal/route/policy.go` (278): `Policy{Weights,Cutoffs,Tiers}`, `DefaultPolicy` (one literal), `LoadPolicy`, `EnvPolicy`, `Mode`, `ModeFromEnv`
- `route_test.go` (222), `policy_test.go` (194)

**Verification** (as run):
- `go -C …/tools/swarmery vet ./internal/route/` → exit 0, no output
- `go -C …/tools/swarmery test ./internal/route/ -run TestDecide` → `ok`
- `go -C …/tools/swarmery test ./internal/route/ -run 'TestPolicy|TestMode'` → `ok`
- `go -C …/tools/swarmery test -cover ./internal/route/` → `ok … coverage: 100.0% of statements`
- forbidden-import grep on route.go and policy.go → prints nothing
- `gofmt -l internal/route` → clean

**Deviations**
- Model validation accepts `haiku` in addition to `planning.ResolveModel`. `planning.Models` is `opus|sonnet|fable`, so the validator the doc names would reject the default tier-S pick. Full IDs that `ResolveModel` accepts (e.g. `claude-sonnet-5`) pass too.
- Playbooks are a closed set, `standard|plan-first`, checked at load. `Decide` also demotes a hand-built `review-heavy` to `plan-first`.
- Semantics of a partial override: the file is decoded on top of `DefaultPolicy`. Objects merge key by key, and the tier table and forecast sizes are structs so they merge too. A ladder's `bands` list is replaced as a whole. An `effort: off` tier is an error, because it would pass no `--effort` flag and the CLI would fall back to xhigh.
- `LoadPolicy("")` returns the defaults. Callers pass `os.Getenv(route.EnvPolicy)`.
- Reasons include zero-point signals, and a clamp adds a line ending in `(-N)`. The signed tails always sum to `Score`, and a test checks this.

**Where reality diverged** — nowhere material. The size, duration and outcome all matched the posterior. The `haiku` risk the posterior named turned out to be real and was handled as above.

**Found (for phase 2)** — `phaserun.resolveModel` validates a request model through `planning.ResolveModel`, so a routed tier-S `haiku` pick would fail there in `active` mode. Phase 2 must either add `haiku` to that path or map it to a full ID. Also, `planning` pulls in `database/sql` and `os/exec` transitively. The acceptance grep only checks direct imports, so it passes, but `route` is not import-free of them.

**Blocked calls** — 2: `git -C <worktree> …` was refused by the worktree-isolation guard. I re-ran both commands without `-C`.
**Delegation cost** — none. It was a leaf run with no subagents.
**What would have made this cheaper** — a phase doc that had checked `planning.Models` against its own default tier table would have caught the missing `haiku` before execution.
