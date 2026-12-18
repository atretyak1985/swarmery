# Phase 3 — Run completion loop

**Covers:** SC-5, SC-6

## Context

- `phaserun/service.go:626-629` and `planrun/service.go:479-482` stamp `done` on exit 0. stdout is discarded; the `PHASE DONE` / `PHASE BLOCKED` / `PLAN DONE` endings the prompts request are never read. Checkbox before/after counts exist but only feed a phasediag chip.
- `verify/service.go:351-354`: missing `VERDICT:` → INCONCLUSIVE, no retry.
- Opus 5.5 behaviour (Anthropic prompting guide): on unattended runs it may end a turn with a summary that names the next step, an offer to continue, a list of non-blocking decisions, or a milestone report. Recommended harness response: treat a text-only end of turn as a report, check the checklist, send a continuation message, cap at 2–3. Recommended standing instruction and time signal (`elapsed Xs / Ys`) make runs finish sooner.
- Dispatch already reads its ending line from the stored transcript text — reuse that code path.

## Steps

- [x] **3.1** Extract the "last assistant text from stored transcript" helper used by dispatch into runcore; use it in phaserun, planrun, verify.
- [x] **3.2** Phaserun/planrun end-state machine after exit 0: `BLOCKED:` line → `blocked` (reason saved); all criteria ticked or `DONE` line with all ticked → `done`; otherwise resume the same session (`claude -r <uuid> -p …`, same model/effort/flags) with: "N acceptance criteria are still unticked: <list>. Continue with them. If one is blocked, end with PHASE BLOCKED: <reason>." Max 2 continuations, then `partial`. Record each continuation as a run event visible in the UI.
- [x] **3.3** Verify: when `VERDICT:` is missing, one resume asking only for the reason bullets and the final `VERDICT:` line; then INCONCLUSIVE.
- [x] **3.4** Append to phaserun/planrun/dispatch prompts (end of prompt, once) the standing instruction on how turns end — adapted from Anthropic's 5.5 guide: keep going when a step doesn't need the operator, put status notes in the same message as the next tool call, stop only when blocked or before destructive actions; keep existing confirmation rules.
- [x] **3.5** Add `Budget: <timeout>; started <RFC3339>` to the same prompts; on continuation messages include `elapsed <s> / <timeout s>`.
- [x] **3.6** Update golden prompt testdata; tests for each end-state branch with fake transcripts.
- ➜ **3.7** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-1 (1.1))* Measure: run 5 real phases before/after; record early-stop count (exit 0 with unticked criteria) in the Completion Report.

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, make phaserun, planrun and verify
> decide completion from evidence, not exit code. Read internal/phaserun,
> internal/planrun, internal/verify, internal/dispatch (for the ending-line
> reader) and internal/runcore. Implement steps 3.1–3.6. Done means: every
> branch of the new end-state machine has a test using a fixture transcript,
> continuations are capped at 2 and logged as run events, golden prompts updated,
> `make test` green. Stop and ask only if resuming a session would require
> changing how runs are linked to transcripts (runcore/link.go).

## Acceptance criteria

- Unit tests: done / blocked / continued-then-done / continued-twice-then-partial / verify-retry.
- Prompts contain the standing instruction and budget line exactly once.
- Before/after early-stop numbers recorded.

## Completion Report

**Status:** steps 3.1–3.6 shipped. Step 3.7 DEFERRED — it needs 5 real phase
runs against a live daemon, and this was a headless run in an isolated worktree.
No numbers were invented for it.

**What shipped**

- `internal/runcore/endstate.go` — the end-state machine. A `BLOCKED:` line wins
  over everything, including a full tick count; all criteria ticked (read from
  the doc AFTER the run wrote to it) or a DONE line with all ticked → `done`;
  a doc with no checkboxes → `done` (nothing to hand a continuation); otherwise
  resume the same session with the unticked criteria named.
- The resume reuses the engine's own live `runcore.Spec` via a new `Resume bool`
  rather than reconstructing flags from SQL, so `--model`, `--effort`, `--agent`,
  `--settings`, `--setting-sources` and the permission mode are byte-identical to
  the original spawn. `Args` swaps only the head to `-r <uuid> -p <prompt>`.
- Capped at **2** continuations, checked before every spawn, and bounded a second
  time by a deadline at `started+timeout` so a 4h phase cannot span 12h. A third
  bound was added in review: a continuation needs `MinContinuationWindow` (5 min)
  of clock left, because a turn the deadline kills mid-sentence is pure spend.
- Each continuation is a `run_event` (migration **0077**) visible in the UI.
- `verify`: a missing `VERDICT:` line gets exactly one resume asking only for the
  reason bullets and the verdict, then INCONCLUSIVE as before.
- Every unattended prompt carries the turn contract exactly once: how a turn
  ends, plus `Budget: <timeout>; started <RFC3339>`, and an elapsed line on each
  continuation. It restates the push/PR/merge/install fences rather than leaving
  "keep going" to be reconciled with them.

**Commits:** `4aaed7f` (steps 3.1–3.6, 39 files, +2492/−71), `32d2e39` (review
fix rounds 1–2, 13 files), `7e16c11` (the P1 and its tests, 12 files).

**Verification (run by the controller in its own tree, after every round)**

- `go build ./...` exit 0; `go vet ./...` clean; `go test ./...` every package `ok`.
- `npm run build` green.
- Acceptance criterion 1 — all five branches pass: `TestSettle_Blocked`,
  `TestSettle_ContinuedThenDone`, `TestSettle_ContinuedTwiceThenPartial`,
  `TestSettle_ContinuationFailureIsPartialNotDone`, the planrun twins, and
  `TestVerdictRetry_{RecoversAPass,RecoversAFail,HappensOnlyOnce,NotAttemptedWhenNothingWasWritten,NotAttemptedWhenTheVerdictIsPresent}`.
- Acceptance criterion 2 — `TestPrompt_CarriesTheStandingInstructionAndBudgetExactlyOnce`
  on both engines, asserting `strings.Count(...) == 1`.
- Acceptance criterion 3 (before/after early-stop numbers) — DEFERRED with 3.7.

**Review — three rounds, and the findings mattered**

Round 1 (8 findings, quality PASS): an unreadable phase doc returned `done`
before the transcript was read; the adoption path still stamped `done` on exit
code — the one place the old rule survived; a vacuous test named after a branch
it never exercised; migration 0077's comment described a retention sweeper that
does not exist; the blocked matcher was fence-blind while its sibling in wsingest
was not; `HasDoneLine` was dead exported API; the budget guard allowed a
zero-value spawn.

Round 2 (re-review): making the matcher fence-aware **opened a new hole** — a
truncated log that opens ``` and never closes it made the walker skip everything
after it, including a real `PHASE BLOCKED:` written underneath. `mdfence.EndsOpen`
now detects that and `blockedLine` falls back to a raw scan; missing a real
blocked line is far worse than one wasted continuation. Confirmed red without the
fix.

Round 3 (P1, data loss): `settleAdopted` graded the run from the WORKSPACE copy
of the doc while the executor ticks the copy LENT into its worktree. A finished
phase was stamped `partial` with "0 of N criteria ticked" — measured from a
document the run never saw — and the next `Start` then overwrote the worktree
copy with that stale doc, destroying the orphan's ticks and its Completion
Report. Fixed by bringing the doc home before grading, through the same helper
the normal path uses. The existing adopt tests were structurally blind to this
because they ticked the workspace doc, a state production cannot reach; the new
test ticks the lent copy. Final verdict: SHIP YES.

**Deviations**

- Continuations reuse the in-memory `RunSpec` rather than `api/resume_origin.go`.
  `resumeOrigin` reconstructs flags from SQL because the composer resumes sessions
  it never spawned; the engines still hold the exact spec, and a second copy of
  phase 2's ladder is what we were avoiding.
- Two new `run_state` values (`blocked`, `partial`) fold into `phasediag.Outcome`'s
  `done` arm — all three are exit-0 endings, so the checkbox interval still decides
  the outcome. Falling through to `default` would have shown a blocked run as idle.
- `run_events` has no foreign key: wsingest deletes and re-inserts `epic_phases` on
  rescan, so a cascade would erase run history, and an unindexed FK child is what
  wedged this repo's retention prune for 11.5 hours. Growth is bounded by
  `ClearRunEvents` at each run start, and the migration comment now says so
  honestly instead of naming a sweeper that does not exist.
- The fence walker moved to a new leaf package `internal/mdfence`; `runcore` cannot
  import `wsingest` (that edge already points the other way), and a second copy
  would be a second answer to "is this line the document's own text".
- `verify` does not use the extracted transcript reader: it is the only engine with
  `CaptureStdout`, so it reads `run.Output` directly. The plan said "use it in …
  verify"; the reviewer judged the deviation better than the plan.

**Follow-up recorded (out of scope, verified by the controller):**
`internal/dispatch` also lends a plan doc (`service.go:918`) and returns it via a
`defer` that never runs when the daemon restarts, so an orphaned dispatch loses
its doc the same way phaserun did. Dispatch has no equivalent *grading* gap — its
adopt hook only calls `Poke()` — so this is data loss without a false verdict.
Pre-existing and outside phase 3's steps.

**Unverified**

- **No live `claude -r` run.** Whether `claude -r <uuid>` appends to the SAME
  session uuid is assumed, not measured; if it forks a new uuid, the loop reads a
  stale transcript and can spend a continuation on a run that already asked for a
  human. Bounded at one extra billed turn by the cap. One live phase run settles
  it, and it should be the first thing checked after deploy. `[LOW-CONFIDENCE]`
- Migration 0077 was applied only by `store.Open` in tests, never to the live DB.
- The real-model shapes of the blocked line: tested against the shapes the prompts
  request plus markdown-wrapped and fenced variants, not against observed output.
- `ContinuationChip` was never rendered in a browser.
- Real-`Manager` behaviour if the worktree root or the project slug changes between
  Start and adoption — the path would silently resolve elsewhere.
- Gated Go coverage (70% floor) not measured.

**Blocked calls:** none refused. Three executors hit their turn limits mid-task
and were resumed; one bug the executor introduced itself (a `run_events` read
inside an open `rows.Next()` loop) deadlocked the single SQLite connection and
was found and fixed by that executor before hand-off.

**Delegation cost:** implementer 305,475 tokens / 121 tool calls / ~28 min (two
legs). Reviewer round 1 144,169 / 39 / ~5.5 min. Fix round 1–2 138,935 / 12 /
~3.8 min (two legs, 120,507 more in the first leg). Re-reviewer 97,788 / 24 /
~3.4 min. P1 fixer 174,335 / 34 / ~6.3 min (two legs, 144,943 in the first).
Final reviewer 85,229 / 17 / ~2.8 min. The fence-regression fix and the two stub
fixes were made by the controller inline. Dollar cost not reported by the platform.

**What would have made this cheaper:** step 3.2 saying out loud that the phase doc
is LENT into the worktree and must be copied back before it can be counted. Every
one of the three fix rounds circled that single fact from a different direction.

**Measurement (3.7), 2026-09-24. 4 of the 5 runs, so 3.7 stays unticked.**

*Early stop* = a run the engine stamped `done` (exit 0) while its phase doc
still had unticked criteria. Source: `epic_phases` on the live DB. Each phase
row keeps only its latest run, so "before" is one run per phase, not every run.

| | Runs | Early stops | Early stops with zero progress |
|---|---|---|---|
| Before the loop, all time (2026-07-30 → 2026-09-22) | 85 `done` | **48 (56%)** | 35 |
| Before the loop, last 30 days | 34 `done` | **29 (85%)** | — |
| After the loop (daemon with 0077 live from 2026-09-24 08:11Z) | 4 | **0** | — |

The four runs after the loop, all real open phases:

| Phase | Effort | Criteria before → after | End | Continuations | Reason given |
|---|---|---|---|---|---|
| project-e analytics 6 (18765) | medium | 7 → 10 of 12 | blocked | 0 | step 5 needs `DATABASE_URL`, which isn't set in the worktree |
| ProjectA preflight 2 (19151) | medium | 10 → 10 of 11 | blocked | 0 | criterion 11 needs a localdev build plus a sudo `minikube tunnel` |
| ProjectA preflight 5 (19154) | medium | 8 → 8 of 9 | blocked | 0 | criterion 7 needs a real SITL flight through a localdev deploy |
| ProjectA friction 3 (19242) | high | 7 → 7 of 8 | blocked | 1 | the `.env` refusal text is fixed inside Claude Code, so no settings change can meet criterion 5 |

Reading: every run that ended with criteria unticked says why, as a blocker,
instead of ending silently. Before the loop, each of these would have been
stamped `done`, and three of them already had been (19151, 19154, 19242). The one
continuation made the run re-examine the last criterion and name its blocker
rather than stop quietly.

The fifth run: the two phases that were also approved (ProjectA preflight 6,
friction 6) depend on phases that are now `blocked`, so they cannot start.
Tick 3.7 after the next real phase run on this daemon, adding its row here.
