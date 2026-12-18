# Phase 1 — runcore spawn core

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `refactor/runcore-spawn`
**Depends on:** —
**Estimate:** 1.5 days

## Objective

Create `internal/runcore` and move the process-spawning machinery into it: one `Spec`/`Result`/`Spawner`, one exit-classification ladder, one procgroup/drain path, one uuid/tail helper set. All five engines (`dispatch`, `phaserun`, `planrun`, `planning`, `verify`) become thin adapters. **Zero behavior change** — pinned by per-engine argv table tests and the existing suites.

## Design

### 1.1 `internal/runcore/spec.go`

```go
// Spec is the superset of the five engines' RunSpecs. A zero field means "omit
// the flag" — the canonical argv builder emits only what is set.
type Spec struct {
    Prompt      string
    SessionUUID string
    Cwd         string

    Model          string // --model
    Agent          string // @agent prompt routing is the CALLER's job; this is --agent
    PermissionMode string // --permission-mode
    SettingsFile   string // --settings
    SettingSources string // --setting-sources (dispatch/verify pass "project,local")
    Account        string // claudeacct key, resolved by the CALLER (per-playbook in dispatch)
    ExtraArgs      []string

    CaptureStdout bool          // only verify reads output
    Timeout       time.Duration // 0 ⇒ caller owns ctx cancellation (dispatch's shape)
    Bin           func() (string, error) // nil ⇒ "claude" from PATH; planning.ClaudeBin for phase/plan/planning
}

type Result struct {
    SessionUUID string
    ExitCode    int
    TimedOut    bool
    Stderr      string // last stderrTailBytes
    Output      string // full stdout, only when CaptureStdout
    Duration    time.Duration
}
```

### 1.2 `internal/runcore/spawner.go`

`ClaudeRunner.Start(ctx, Spec) (*Result, error)` consolidating, in order:
- binary resolution (`Spec.Bin`, default `"claude"`),
- canonical argv: `-p <prompt> --session-id <uuid> [--setting-sources S] [--permission-mode P] [--agent A] [--model M] [--settings F] [extra…]`,
- `claudeacct.EnvForAccount(spec.Account)` env merge (the caller resolves; matches `dispatch/runner.go:171`, `verify/runner.go:110`; `phaserun`/`planrun`'s duplicated `accountEnvFor` at `phaserun/runner.go:209` ≡ `planrun/runner.go:227` dies — their callers now resolve via `claudeacct.Binding(projectPath)` once, like dispatch does at `service.go:814`),
- `procgroup.Isolate(cmd, 0)` before start; `procgroup.Drain(pid, drainGrace)` after exit (five copies today),
- the exit ladder `TimedOut → ExitCode=-1 / ExitError → code / start error` (byte-identical today at `dispatch/runner.go:190-212`, `phaserun/runner.go:178-198`, `planrun/runner.go:196-216`, `planning/runner.go:117-137`),
- `stderrTailBytes = 4096`, `drainGrace = 5s`, `tail()` — one copy each.

### 1.3 Adapters — one commit per engine, mechanical

- `dispatch/runner.go` → builds `runcore.Spec{…, Timeout: 0, SettingSources: "project,local"}`; its `RunSpec` stays as the package-public type, mapped in one function. Caller-owned ctx/timeout preserved (`runStage`, `service.go:929`).
- `phaserun/runner.go`, `planrun/runner.go`, `planning/runner.go` → `Bin: planning.ClaudeBin`, runner-owned `Timeout` values unchanged.
- `verify/runner.go` → `CaptureStdout: true`; keeps its public `Run(...)` method name so existing test stubs don't churn.
- `newUUID()` (4 copies: `dispatch/helpers.go:15`, `phaserun/helpers.go:12`, `planrun/helpers.go:12`, `planning/helpers.go:12`) → `runcore.NewUUID()`.
- Do NOT touch: `ts()`/`clock()` formats (divergent on purpose — see README invariant), `spawn(fn)`/`notify()` (move in Phase 2 with Slots), sentinel/prompt code.

### 1.4 The argv pin — `internal/runcore/spawner_test.go`

A table test per engine: construct the Spec each adapter builds for a representative input and assert the exact argv slice. Before the switch, capture today's argv per engine (from the current runner code paths) into the table — the test is written against CURRENT behavior first, then the adapters land against it. Order normalization (e.g. planrun's trailing `--settings`, comment at `planrun/runner.go:161`) is explicit in the table, not accidental.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch refactor/runcore-spawn cut from origin/main. Do NOT place the worktree under /Volumes/Work/swarmery-worktrees (the daemon janitor sweeps it) — use a scratchpad path. Stage explicit paths only.

Read first:
- tools/swarmery/internal/dispatch/runner.go (whole file), internal/phaserun/runner.go, internal/planrun/runner.go, internal/planning/runner.go, internal/verify/runner.go — the five spawn paths being merged
- tools/swarmery/internal/claudeacct (Binding, EnvForAccount), internal/procgroup (Isolate, Drain)
- tools/swarmery/internal/{dispatch,phaserun,planrun,planning}/helpers.go (newUUID copies)
- The design in this doc (sections 1.1–1.4) — follow it exactly. The README's "what stays per-engine" invariants are hard boundaries.

Tasks, in order:
1. Write the argv table test FIRST against current behavior: for each engine, a case listing the argv its runner emits today for a fully-populated spec and a minimal one (10 cases total). Encode planrun's trailing --settings and dispatch's --setting-sources placement faithfully. This test initially exercises small extracted helpers, then becomes the pin for the shared builder.
2. Create internal/runcore (spec.go, spawner.go, helpers.go) per sections 1.1–1.2. Unit-test the exit ladder (TimedOut / ExitError / start-error) with a fake exec seam, and NewUUID/tail.
3. Adapt one engine per commit, in this order: planning (simplest), phaserun, planrun (kills the duplicated accountEnvFor — its callers resolve the account via claudeacct.Binding once, mirroring dispatch/service.go:814), verify (CaptureStdout, keep Run method name), dispatch last (largest test suite = best safety net). After each: go vet ./... && go test ./internal/<engine> -count=1.
4. Delete the five tail()s, four newUUID()s, five drainGrace/stderrTailBytes consts; grep proves no copies remain.
5. Verify: cd tools/swarmery && go vet ./... && go test ./internal/runcore ./internal/dispatch ./internal/phaserun ./internal/planrun ./internal/planning ./internal/verify -count=1. Do NOT run make test (pre-existing planrun TestHealStale hang — Phase 2 fixes it, not you).
6. Commit conventionally (refactor(swarmery): …), push, open PR to main titled "refactor(swarmery): extract runcore spawn core from the five execution engines".

Report back: per-engine adapter diff size, the argv table (paste it), any behavior difference you could not make neutral (that is a STOP-and-report, not a judgment call).
```

## Acceptance criteria

- [x] `internal/runcore` exists with `Spec`/`Result`/`ClaudeRunner.Start`, the exit ladder, procgroup isolate+drain, `NewUUID`, `tail` — each exactly once in the module (grep-proven).
- [x] Per-engine argv table tests pin today's flag emission for all five engines; they were written before the adapters and pass after.
- [x] All five engines spawn through runcore; `accountEnvFor` duplication is gone; `verify` keeps stdout capture and its `Run` name.
- [x] Timestamp formats, `phaserun.stamp` disk-read, dispatch sentinels/playbooks/heal are untouched (empty diffs on those regions).
- [x] `go vet` + all six targeted package suites green; no `make test`.
- [x] PR to `main` opened; one adapter per commit.

## Completion Report

**Shipped 2026-08-17** — PR [#238](https://github.com/atretyak1985/swarmery/pull/238), branch `refactor/runcore-spawn`, six commits off `origin/main@83b6253` (one for runcore, then one adapter per engine in the prescribed order: planning → phaserun → planrun → verify → dispatch).

### What landed

`internal/runcore` (3 files, 350 lines) owns the spawn and nothing else: `Spec` (the superset of the five RunSpecs, zero field = omit the flag), `Result`, `Args` (the one canonical argv builder), `ClaudeRunner.Start` (bin resolution → env merge → procgroup isolate → run → drain → exit ladder), `NewUUID`, `Tail`, and `AccountFor`. All five engines are now thin mappers: RunSpec → `runcore.Spec`, `runcore.Result` → their own Run.

| Engine | Adapter diff | What stayed behind (its own policy) |
|---|---|---|
| planning | −107/+37 | 20m window, pinned model default, account resolved from cwd (correct only here — Cwd *is* the project path) |
| phaserun | −138/+45 | 4h window + 3 env knobs, lent settings file, account from `ProjectPath` |
| planrun | −143/+48 | 8h window + 4 env knobs, orchestrating `--agent`, lent settings file |
| verify | −110/+55 | 15m wall clock, `--setting-sources`, full stdout capture, `Run` method name, account-readiness verdict |
| dispatch | −167/+72 | agent mention (prompt construction), playbook-over-knob permission mode, caller-owned deadline, verdict hook + bounded stdout tail |

**Deleted, grep-proven zero in the five engines:** `func newUUID` (5 copies — the plan's inventory said 4, it missed `verify/helpers.go`), `func tail(` (5), `const stderrTailBytes` (5), `const drainGrace` (5), `tailBuffer` (1), `accountEnvFor` (2, byte-identical comment for comment). Exactly one `NewUUID`/`Tail` remains in the module. Four `helpers.go` files disappeared entirely. Net: **−662 lines removed, +1157 added**, of which 435 are the new pin test.

### The argv pin (the phase's whole point)

`claude` is order-insensitive, so a reordered argv breaks nothing loudly — only a test catches it. Written BEFORE the adapters, from the runner code as it stood:

| Case | argv |
|---|---|
| `planning/minimal` | `-p <prompt> --session-id <u> --model claude-opus-5` |
| `planning/model-override` | `-p <prompt> --session-id <u> --model claude-sonnet-5` |
| `phaserun/minimal` | `-p <prompt> --session-id <u> --permission-mode bypassPermissions` |
| `phaserun/full` | `… --permission-mode acceptEdits --model claude-opus-5 --settings <f>` |
| `planrun/minimal` | `-p <prompt> --session-id <u> --permission-mode bypassPermissions` |
| `planrun/full` | `… --permission-mode bypassPermissions --agent tech-lead --model claude-opus-5 --settings <f>` |
| `dispatch/minimal` | `-p <prompt> --session-id <u> --setting-sources project,local --permission-mode bypassPermissions` |
| `dispatch/agent-mention-and-model` | `-p "@tech-lead: <prompt>" … --setting-sources project,local --permission-mode plan --model claude-sonnet-5` |
| `verify/minimal` | `-p <prompt> --session-id <u> --setting-sources project,local` |
| `verify/model` | `… --setting-sources project,local --model claude-opus-5` |

Canonical order: `-p` → `--session-id` → `--setting-sources` → `--permission-mode` → `--agent` → `--model` → `--settings` → extra. It reproduces all five engines' pre-extraction argv exactly — **no engine needed a normalization** (`planrun`'s trailing `--settings` was already last in the canonical order, so the deviation the design doc anticipated did not exist).

Adapter-side halves (runcore proves Spec→argv; these prove engine→Spec): `planning` and `phaserun` gained full-argv tests — phaserun's is the only assertion anywhere pinning `--settings`' POSITION — `planrun` gained one for `--agent` before `--settings`, and `dispatch`/`verify`'s contains-per-flag checks were tightened to exact argv. `phaserun`/`planrun`'s `runner_account_test.go` A3 pins keep testing the same guard through `runcore.AccountFor`, unweakened.

### Deviations from the design (both reported, neither a judgment call left silent)

1. **Account resolution stays at the runner boundary** for `phaserun`/`planrun` — the adapter calls `runcore.AccountFor(spec.ProjectPath)` instead of the service resolving `claudeacct.Binding` and passing a key (§1.3's sketch). Behaviourally identical (`EnvFor(p) ≡ EnvForAccount(Binding(p))`), but the existing `runner_account_test.go` suites in both packages pin the A3 trap *at that boundary*; moving resolution up would have deleted those pins during the one phase whose contract is zero behaviour change. `RunSpec.ProjectPath` therefore survives. Moving it up is cheap whenever a caller wants the key.
2. **`claudeflags` gained `Mode(siteEnv) string`** — not in the design, but needed: `PermissionModeArgs` returns a flag *pair* and a runcore `Spec` wants the *value*. `PermissionModeArgs` now calls `Mode`, so precedence and validation stay in exactly one place. Three adapters would otherwise have duplicated an `if len(args)==2 { … args[1] }` unwrap.

Nothing else could not be made neutral. One shape needed a Spec field the design didn't list: `StdoutTailBytes`, because dispatch keeps a *bounded* stdout tail only when its `AccountVerdict` hook is set and otherwise leaves stdout discarded at the OS level — attaching a writer unconditionally would have put a pipe between the daemon and output nobody reads. It has its own test.

### Verification

- `go vet ./...` clean (needs `web/dist` present; a placeholder file is enough).
- `go test ./internal/{runcore,dispatch,phaserun,planrun,planning,verify} -count=1` — all six green, ~70s total.
- `internal/runcore` at **97.3%** statement coverage; the 70% gated floor is unthreatened (this phase deletes code and keeps every test).
- `make test` deliberately not run, per the doc. Worth noting for Phase 2: the `planrun` package suite, `TestHealStale` included, **passes on its own here** (3.6s) — the hang the plan attributes to it did not reproduce at package scope, so Phase 2 should reproduce it via `make test` before assuming the fix target.
- Untouched-region check: empty diffs on `dispatch/{sentinels,playbooks,heal,adopt}.go`, `phaserun/{adopt,stamp}.go`, `planrun/adopt.go`, and on every `ts()`/`clock()` definition.
- One unrelated flake under full-module parallel load: `internal/toolproc/TestStartParsesDashboardURL` (3s wait); passes in isolation on this branch and on `main`, and `toolproc` imports nothing from this change.

### Hand-off to Phase 2

The seams Phase 2 needs are in place and untouched: the five `adopt.go` files still hold their own single-flight/heal (`procgroup.Kill` is the only procgroup call left in the engines), `dispatch.WorktreeManager` has not moved yet, and branch minting is still duplicated across `phaserun/service.go:301`, `planrun/service.go`, `phasediag/phasediag.go:129`. `runcore.ClaudeRunner` carries an `Engine` label already, which is the natural key for a shared slot pool's accounting.
