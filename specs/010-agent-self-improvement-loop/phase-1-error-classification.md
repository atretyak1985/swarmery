# Phase 1 — Error classification (de-noise the R2 metric)

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/retro-error-classes` (worktree from fresh `main`) · **Depends on:** nothing · **Estimate:** 0.5–1 d

## Objective

Split error events into 4 classes so agent-quality metrics stop counting infra noise and harness mechanics as failures. R2 recomputes on `behavior_fixable` only; scorecards expose the per-class breakdown.

## Design

New file `tools/swarmery/internal/advisor/classify.go`:

```go
package advisor

// ErrClass buckets a normalized error-group key (normalizeErrKey output) by
// what it says about agent quality. Unknown keys default to BehaviorFixable —
// conservative: visible in metrics, never silently dropped as noise.
type ErrClass string

const (
	InfraNoise         ErrClass = "infra_noise"         // network/API — not the agent's fault
	HarnessRecoverable ErrClass = "harness_recoverable" // harness rule hit, agent self-recovers
	BehaviorFixable    ErrClass = "behavior_fixable"    // prompt-fixable agent behavior
	OutcomeFailure     ErrClass = "outcome_failure"     // reserved: verdict/re-dispatch signals (R4), not error events
)

// prefix match against normalizeErrKey output (lowercased, digits folded to #).
var classPrefixes = []struct {
	prefix string
	class  ErrClass
}{
	{"connection error", InfraNoise},
	{`# {"type":"error","error":{"type":"overloaded_error"`, InfraNoise},
	{"request timed out", InfraNoise},
	{"error: file has not been read yet", HarnessRecoverable},
	{"error: file has been modified since read", HarnessRecoverable},
	{"error: file does not exist", HarnessRecoverable},
	{"error: permission for this action was denied by the claude code auto mode", HarnessRecoverable},
	{"error: this agent is isolated in the worktree", HarnessRecoverable},
	{"error: exit code #", BehaviorFixable}, // includes normal failing tests; stays visible but see R2 note
	{"error: found # matches of the string to replace", BehaviorFixable},
	{"inputvalidationerror", BehaviorFixable},
	{"error: subagents should return findings as text", BehaviorFixable},
	{"bash error", BehaviorFixable},
}

func Classify(groupKey string) ErrClass { /* linear prefix scan, default BehaviorFixable */ }
```

Wire-up points:

1. **`internal/advisor/rules.go`** — `agentErrStats` (near `rules.go:340`, the struct `agentErrorWindow` fills) gains `byClass map[ErrClass]int64` and `behaviorFailedRunKeys map[int64]struct{}`. In the event loop (`rules.go:423` area) classify `normalizeErrKey(extractErrMsg(...))`; increment `byClass`; add to `behaviorFailedRunKeys` only when class is `BehaviorFixable`. Add method `behaviorFailedRuns()`.
2. **`r2AgentErrorRate` (`rules.go:433`)** — rate becomes `behaviorFailedRuns()/runs`; the `R2MinErrors` floor counts only `byClass[BehaviorFixable]`; detail text says "behavior-fixable" explicitly; evidence gains `errors_by_class`. Find where the R2 baseline metric name is set (`grep -n '"failed_run_share"' internal/advisor`) and rename to `behavior_failed_run_share` — the `baseline.Metric` mismatch (`advisor.go:98`) makes old baselines rebaseline instead of comparing.
3. **`internal/api/retro.go`** — `retroAgentWindow`'s accumulator gets the same `byClass` map (the api package imports `advisor.Classify`; api's own `normalizeErrKey` at `errors.go:57` stays the key producer). `retroAgentDTO` gains `ErrorsByClass map[string]int64 \`json:"errors_by_class"\``; `retroMainDTO` too. `ErrorRate` in the DTO switches to the behavior-failed-run share (same clamp as before) — the scorecard headline must match what R2 fires on.
4. **Web** — `web/src/api/types.ts`: add `errors_by_class?: Record<string, number>` to the retro agent type (append-only — #88/#89 touch this file). Retro scorecard component (find with `grep -rn "error_rate" web/src/pages/Retro.tsx web/src/components`): replace the single error figure with a compact split (behavior / harness / infra) + tooltip; keep the headline rate now-clean.

## Copy-paste agent prompt

```
Repo /Volumes/Work/swarmery, create worktree branch feat/retro-error-classes from fresh main
(git fetch origin && git worktree add ../swarmery-p1 origin/main -b feat/retro-error-classes).
Work only inside the worktree.

Read first:
- tools/swarmery/internal/advisor/rules.go (lines 90-130: normalizeErrKey/extractErrMsg; 340-520: agentErrorWindow + r2AgentErrorRate)
- tools/swarmery/internal/advisor/advisor.go lines 60-110 (baseline struct, Metric field)
- tools/swarmery/internal/api/retro.go lines 50-120 and 389-500 (retroAgentWindow accumulator + retroAgents handler + DTOs)
- tools/swarmery/internal/api/errors.go lines 50-80 (twin normalizeErrKey — do NOT fork the table into api)
- workspace plan: phase-1-error-classification.md (this file) — the classPrefixes table is normative

Tasks (TDD, commit after each green step, conventional commits):
1. Write tools/swarmery/internal/advisor/classify_test.go first: table test pinning EVERY prefix
   in the design table to its class, plus: unknown key → behavior_fixable; empty key → behavior_fixable;
   case variations (Classify must lowercase before matching). Run: cd tools/swarmery && go test ./internal/advisor -run TestClassify — expect FAIL (no classify.go).
2. Implement classify.go per the design sketch. Test green. Commit "feat(swarmery): error-class taxonomy for retro metrics".
3. Extend agentErrStats + agentErrorWindow: byClass counts + behaviorFailedRunKeys. Update existing
   advisor tests that assert failedRuns; add a fixture where an agent has only connection-error events
   and assert R2 does NOT fire. Rename R2 metric to behavior_failed_run_share everywhere it appears
   (grep failed_run_share). Run go test ./internal/advisor. Commit "feat(swarmery): R2 fires on behavior-fixable share only".
4. API: byClass in retroAgentWindow, errors_by_class in retroAgentDTO + retroMainDTO, ErrorRate switched
   to behavior share. Update internal/api tests (fixtures in testdata/fixtures if used). Run go test ./internal/api.
   Commit "feat(swarmery): errors_by_class in retro scorecards API".
5. Web: types.ts addition (append-only) + scorecard split UI in the Retro page. cd tools/swarmery/web && npm run build
   (includes tsc --noEmit) must pass. Commit "feat(swarmery): scorecard error-class split".
6. Full gate: cd tools/swarmery && make test && make build. All green.

Brief hygiene: return findings as text; Read before Edit; never retry a policy-blocked command verbatim;
no heredocs with embedded quotes in Bash — use the Write tool.

Report back: per-task commit SHAs, test output tails, and the new R2 firing set on live-ish data if
`go test` fixtures include one (do NOT touch the live daemon DB).
```

## Acceptance criteria

- [ ] `go test ./internal/advisor -run TestClassify` green; every live top-10 group key from design.md pinned.
- [ ] Fixture proves: agent with only `connection error.` events → R2 silent; same agent with heredoc/replace_all events over threshold → R2 fires with `behavior_failed_run_share`.
- [ ] `/api/retro/agents` response contains `errors_by_class` for agents and `main` (unit test asserts JSON shape).
- [ ] `web` builds; Retro scorecard renders three-way split (visual check in phase 4's smoke is fine).
- [ ] `make test` + `make build` green in the worktree; PR opened against `main`, no edits outside `tools/swarmery`.
