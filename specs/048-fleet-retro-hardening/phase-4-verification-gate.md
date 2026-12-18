# Phase 4 — Repair the verification layer, then let it gate

**Covers:** SC-6, SC-7
**Depends on:** —
**Blocks:** Phase 7
**Order within the phase is mandatory: diagnose (SC-7) before you gate (SC-6).**

## Why

The retro's numbers for this layer describe a verifier that is not running:

- `verification-agent` — p95 47s
- `test-writer` — p95 **1s at $0.00**

A p95 of one second at *zero cost* cannot be a fast test run. Zero cost means no
tokens were billed, which means the model was never invoked. That is a spawn,
resolution, or start-up failure — and the retro's own hypothesis is that it is
the same infrastructural start-up problem as item 2. Whatever it is, the fleet
has been recording verification outcomes from a verifier that never ran.

The parsing side is already sound and should not be rewritten.
`verify.ParseVerdict` distinguishes `PASS` / `FAIL` / `INCONCLUSIVE` and
documents a deliberate bias-to-reject: an ambiguous parse must not be read as
`FAIL`. `verify.Service` degrades *every* infra failure to `INCONCLUSIVE` via
`stampInconclusive` — never to `FAIL` — including a verifier that did not run, a
verifier that timed out, and a zombie verifier that was killed. So the signal
the fleet needs already exists and is trustworthy.

The defect is on the **consuming** side: an `INCONCLUSIVE` verdict does not stop
a phase from presenting as complete. A verifier that dies in one second stamps
`INCONCLUSIVE`, and the phase reads as done anyway. That is why the retro sees
`quality-reviewer` re-dispatch at 67% — work is being passed forward unverified
and bouncing back.

**Why diagnosis must come first.** If the seconds-fast failure is widespread and
the gate lands without the diagnosis, every phase in the fleet becomes blocked
at once — converting an invisible failure into a total outage. Diagnose, learn
the blast radius, then gate.

## Copy-paste agent prompt

> You are working in the swarmery repo at `/Volumes/Work/swarmery`, in
> `tools/swarmery`. Do the two parts **in order** — the diagnosis gates the
> change.
>
> **Part A — diagnose the seconds-fast verifier (do this first).**
>
> Read, in this order: `internal/verify/service.go` (particularly
> `stampInconclusive` and every call site that reaches it),
> `internal/verify/runner.go`, `internal/verify/verdict.go`,
> `internal/verify/target.go`, and `internal/verify/config.go`. Then read
> `internal/phaserun/service.go` and `internal/phaserun/runner.go` for how a
> phase consumes a verdict.
>
> Establish from the local SQLite store what actually happened on the fast runs:
> find `verification-agent` and `test-writer` runs in the 2026-08-11 →
> 2026-08-24 window, get their durations, costs, exit statuses and stamped
> verdicts, and find the earliest point in the pipeline where they diverge from
> a healthy run. Candidate causes worth checking explicitly, since the retro
> suspects shared infrastructure with the dispatch brief: the binary or command
> not being found on `PATH`, the worktree being reclaimed before the verifier
> started (`stampInconclusive` has a branch for exactly this), a missing
> `--permission-mode` on the spawn (this repo has a history of that class of bug
> — see commits `aaf3af2`, `b51e7b7`, `c265942`, and the scanner test that was
> added to catch it), an account or config-dir mismatch
> (`runner_account_test.go`), or lent dependencies being absent.
>
> Write the diagnosis down: the failing step, named precisely, with the evidence
> that identifies it and the number of affected runs in the window. Then make
> that failure **visible at the point it happens** — right now it is absorbed
> into a generic `INCONCLUSIVE` stamp whose detail string may not distinguish
> "verifier never started" from "verifier ran and could not conclude". Those are
> different operational events and the operator needs to tell them apart. Fix
> the root cause if it is in scope and small; if it is large, fix the visibility
> and record the root cause as a follow-up with what you found.
>
> **Part B — gate on the absence of a verdict.**
>
> Change what *consumes* the verdict, not how it is produced. A phase whose
> latest verdict is `INCONCLUSIVE`, or which has no verdict at all, must not be
> recorded or displayed as complete — it must read as **unverified**, a state
> distinct from both "done" and "failed". Find every consumer: start from
> `internal/phaserun/service.go` and `internal/api/epics.go`, and search for
> everything that reads a verdict or decides completion, including the SPA under
> `web/` if it renders completion state.
>
> Do not touch `ParseVerdict`'s bias-to-reject and do not make anything stamp
> `FAIL` where it currently stamps `INCONCLUSIVE`. Unverified is not failed; the
> distinction is deliberate and documented, and collapsing it would make an
> infra hiccup look like a real test failure.
>
> Follow the repo's own rule for this class of change: after fixing the reported
> instance, sweep every sibling consumer for the same omission and add a test
> that fails if a future consumer treats a missing or inconclusive verdict as
> complete. Where a consumer legitimately does not need the gate, list it
> explicitly with the reason so the exemption is a recorded decision, and make
> the test fail on a stale exemption too.
>
> Constraints:
> - `cd tools/swarmery && make test` must pass. CI enforces a **70% Go coverage
>   floor** (excluding `cmd/swarmery`, `web`, `internal/docsfs`) — new branches
>   need tests.
> - If you touch `web/`, `cd tools/swarmery/web && npm run build` must pass
>   (it includes `tsc --noEmit`).
> - Do not create git branches.

## Acceptance criteria

- [x] The cause of the seconds-fast `verification-agent` / `test-writer` runs is named precisely in writing, with supporting evidence and the count of affected runs in the 2026-08-11 → 2026-08-24 window.
- [x] "Verifier never started" is distinguishable from "verifier ran and could not conclude" in what the operator sees, not merged into one generic detail string.
- [x] The root cause is either fixed, or recorded as a follow-up with the finding attached — and the visibility fix ships either way.
- [x] A phase with no verdict, or an `INCONCLUSIVE` verdict, is not recorded as complete anywhere.
- [x] Such a phase presents as **unverified**, a state distinct from both complete and failed.
- [x] `ParseVerdict`'s bias-to-reject is unchanged, and nothing newly stamps `FAIL` where it previously stamped `INCONCLUSIVE`.
- [x] Every verdict consumer is swept, not just the first one found; legitimate exemptions are listed with reasons.
- [x] A test fails if a consumer treats a missing or inconclusive verdict as complete, and also fails on a stale exemption entry.
- [x] `make test` and `go vet ./...` pass; Go coverage stays at or above the 70% gate.
- [x] If `web/` was touched, `npm run build` passes including `tsc --noEmit`.

## Completion Report

### Part A — the diagnosis

**The retro's reading was half right, and the half it got wrong matters.** There
are two distinct failures behind "p95 47s / p95 1s at $0.00", plus a third that is
pure telemetry.

**A1 — A verifier that genuinely never ran (2 occurrences, both recorded).**
`verification_runs` in the live store holds the evidence directly:

| id | target | status | duration | detail |
|---|---|---|---|---|
| 3 | task:56 | inconclusive | 6.5s | `verifier did not run: fork/exec /opt/homebrew/bin/claude: no such file or directory` |
| 2 | task:360 | inconclusive | **1.1s** | *(empty)* |

Row 3 is exactly the candidate the phase named first: the binary was not on
`PATH` at the spawn site. Row 2 is the same class with no evidence attached — 1.1
seconds is far too fast for a model run, and the detail column is **the empty
string**, so nothing distinguishes it from a verifier that ran and could not
decide. That empty cell is the visibility defect, found as a fact rather than as
a hypothesis.

**A2 — Two `core:test-writer` spawns that were rejected before the model was
reached (2026-08-13T16:20:57Z and 2026-08-14T06:29:45Z).** Both
`subagent_start` rows carry `status=error`, `duration_ms` ≈ 1830, and a
`subagent_stop` payload of `{"agentId":"","agentType":"","status":"","totalTokens":0}`.
`totalTokens: 0` with an immediate error is a resolution failure, not a fast test
run. The transcript shows what happened next, 32 seconds later: the SAME
description was re-issued with the role inlined into the prompt
("You are acting as a test-writer…") and that one succeeded. So the caller worked
around an unresolvable `subagent_type` by hand.

**A3 — The `1s at $0.00` figure is mostly a MEASUREMENT artifact, and the retro's
inference "the model was never invoked" does not hold for `verification-agent`.**
Six of its seven runs in the window show `duration_ms` 1780–2192 with
`status=ok` and a `subagent_stop` payload whose `agentId`, `agentType` and
`status` are all empty. Reading `internal/ingest/ingest.go`: when the Agent
tool_result carries no parseable `toolUseResult`, `ar.TotalDurationMs` is 0, so
the row keeps the **launch round-trip** as its duration; `async` is false so
`reconcileAsyncSubagent` (which exists precisely to grow a background agent's
duration from its sidechain rows) is never called; and `ar.AgentID` is empty so
`adoptOrphanSidechainEvents` returns early and the sidechain work is never
parented to the run. The seventh run — the one that *did* report
`async_launched` — measures 47011 ms, which is where the p95 of 47s comes from.
In other words: **one p95 was computed over launch round-trips.**

A3 is recorded as a follow-up rather than fixed here, deliberately: it is an
ingest-attribution bug about per-agent cost/duration reporting, it is upstream of
everything this phase gates, and fixing it inside a verification-gate phase would
mean rewriting the async-reconciliation path with no verdict semantics involved.
What it changes for the retro is the conclusion, not the priority: `p95 1s at
$0.00` is **not** proof that the fleet's verifiers are dead, and the next
retrospective must not treat that figure as a health signal until A3 is fixed.

**The visibility fix (shipped).** `verify.stampInconclusive` now takes a
mandatory *class* and refuses to stamp an empty detail:

- `verifier-did-not-start` — the process never ran (A1). Nothing was measured.
- `verifier-timed-out` — killed by the hard timeout, with the timeout named.
- `verifier-produced-no-verdict` — it exited and wrote nothing, or wrote a
  transcript with no `VERDICT:` line, with byte count and exit code.
- `not-verifiable` — the tree could not be read, or the diff was out of scope.
- `could-not-conclude` — it ran, reported, and declined to call it. The only
  class that is a statement about the WORK rather than the machinery.

Telling the last two apart needed one new primitive: `verify.HasVerdictLine`,
the same fence-aware scan `ParseVerdict` already performs, exported so a caller
can ask "did it say anything at all?" without changing `ParseVerdict`'s
fail-safe. **`ParseVerdict`'s bias-to-reject is untouched, and nothing newly
stamps `FAIL` where it stamped `INCONCLUSIVE`** — asserted by test.

### Part B — the gate

`internal/phasegate` is one pure derivation — `Check(Input) Result` — returning
`complete` | `unverified` | `incomplete` plus the reasons it refused. One gate
citing several reasons, not several half-gates: Phase 7's Completion Report and
lesson conditions extend `Input`/`Reasons` rather than adding a second gate.

`unverified` is a first-class state, distinct from complete AND from failed: the
criteria are all ticked and the grade the doc asked for never arrived. The work
may be perfectly fine, and nobody knows.

**Two deliberate boundaries.**

1. **`fail` is not this gate's business.** Decision D5 (recorded in
   `phasediag/outcome.go`) settled that a phase graded FAIL is completed work
   with a verify-failed blocker beside it, and a `completed-unverified` *outcome*
   was considered and rejected there because it forks "did work land?" in two.
   The gate answers a different question — "may we call it done?" — and travels
   beside the outcome instead of inside it. So `phasediag.Outcome` keeps its
   closed vocabulary, and the plan's four-value `status` enum is unchanged: a
   plan with an unverified phase reads `active`, not a fifth value.
2. **A phase that never opted into verification is never gated.** `verify_mode`
   defaults to `off`, and the gate only bites on `normal`/`strict`. Without this
   the change would stall every plan in the fleet instead of protecting it — the
   blast-radius concern the phase raised, closed by construction and asserted by
   a test.

**The sweep.** `phasegate.Consumers` is the recorded list of every path that
decides a phase is complete, and `consumers_test.go` enforces it:

| Path | Symbol | Gated |
|---|---|---|
| `internal/api/epics.go` | `epicPhases` | yes |
| `internal/api/epics.go` | `planStatus` | yes, via `allPhasesComplete` |
| `internal/phasediag/phasediag.go` | `Diagnose` | yes (new `unverified` blocker) |
| `internal/phaserun/service.go` | `depSatisfied` | yes |
| `internal/planning/revise_seed.go` | `BuildEvidence` | **exempt** — classifies which docs are immutable HISTORY; gating it would make an ungraded phase editable again, the opposite of what the immutability is for |
| `internal/phasediag/outcome.go` | `Outcome` | **exempt** — answers "did work land?" over the closed D5 vocabulary |

The test fails three ways: a listed path that no longer calls `Check`, an
"exempt" path that does call it, and an exemption with no reason. A `Via` field
covers a forwarding consumer (`planStatus` takes the verdict as a parameter), and
the test then requires something in the same file to actually compute it — so a
consumer cannot claim compliance by neither calling nor receiving. A second test,
`TestNoUnlistedCompletionDecision`, greps `internal/` for the shape of the old
derivation (`done >= total`, `phasediag.CriteriaMet`) and fails on any file that
decides completion without a row in the list.

**A fifth consumer was found in the SPA.** `web/src/pages/Plans.tsx` re-derived
completion client-side (`computeResolvedSeqs`, `phaseStatus`), so it could — and
would — disagree with the daemon: it offered a Run button for a phase whose
dependency the daemon then refused. Both now read the server's
`completionState`, and an unverified phase renders an amber `unverified` chip
(amber, the app's needs-a-human colour: not green because nobody confirmed it,
not red because nothing says it is wrong). The mock fixtures carry a clearly
labelled fixtures-only twin of the rule; the app itself never re-derives it.

### Verification

`make test` (`go vet ./...` + every package) passes. Gated Go coverage **81.6%**
against the 70% floor (`internal/phasegate` at 100%). `npx tsc --noEmit` clean,
`npm run build` succeeds, `npx vitest run` 127/127 (its 3 module-resolution
errors are pre-existing — confirmed by stashing this change and re-running).

New tests: 6 inconclusive classes × class-and-wording assertions, a
never-empty-detail test, a dead-vs-undecided distinguishability test, 10 gate
cases, an unverified-is-its-own-state test, 4 dependency-gate cases (unverified
dep blocks, inconclusive dep blocks, `verify: off` is invisible, graded
pass/fail both satisfy), the `planStatus` gate cases, and an API-level test
walking the wire: two fully-ticked phases where the graded-but-ungraded one
reads `unverified`, the plan reads `active`, and grading it flips both.
