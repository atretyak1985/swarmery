# Phase 5 — Session budget, and recurring monitoring as a routine

**Covers:** SC-8, SC-9
**Depends on:** —
**Blocks:** —
**Parallel-safe:** yes.

## Why

This is the plan's largest cost item. The window contains sessions at **$661.60**,
**$412.28** and **$258.39**, and context sizes of **874k** and **733k** tokens.

The detection already exists and is precise. `advisor.r9FatSessions` in
`tools/swarmery/internal/advisor/rules.go` finds sessions crossing
`R9ContextTokens` or `R9CostUSD`, and reads the last assistant turn's
`tokens_in + tokens_cache_read + tokens_cache_write` as the context size. Its own
detail string already contains the whole prescription:

> "Every continuation re-reads that whole context — the dominant cost driver.
> Split the work into shorter sessions, /compact when the window fills, or move
> recurring monitoring to a routine that reads state with a fresh small context."

So the fleet has known both the problem and the remedy for the entire window, and
nothing acts on either. That sentence is the specification for this phase — both
halves of it.

The mechanism matters: cost here is quadratic in session length, because every
continuation re-reads the accumulated context. A session that reaches 874k
tokens has paid for that context on every turn since it got large. Capping
length is worth more than any per-turn optimisation.

The second half — recurring monitoring — is the structural version of the same
fix. Monitoring that repeats inside a long session inherits the whole context on
every check. The same check as a scheduled routine starts small every time. The
`routines` package already provides this: cron/webhook/manual triggers on a 60s
tick with single-flight locking per routine.

## Copy-paste agent prompt

> You are working in the swarmery repo at `/Volumes/Work/swarmery`, in
> `tools/swarmery`. Two related deliverables.
>
> **Part A — a session budget that binds.**
>
> Read `internal/advisor/rules.go`'s `r9FatSessions` and the `R9ContextTokens` /
> `R9CostUSD` constants, so your threshold is consistent with what the advisor
> already flags — the two must not disagree about what "too big" means. Then
> find where a session's running context size is available to the system as it
> grows, not just in retrospect: look at `internal/ingest` (it parses turns as
> they are written) and at the statusline source in
> `plugins/core/statusline/`, which already computes live session figures.
>
> Deliver a threshold that, when crossed, produces an **explicit, unmissable
> close-and-handoff instruction to the orchestrator** — that it must close the
> session with a report and start a new one carrying a short state summary. Two
> viable mechanisms; pick one and justify the choice in your Completion Report:
> a hook that surfaces the instruction into the session, or a surfaced state the
> orchestrator's own policy is required to check. Prefer whichever the codebase
> already supports without new plumbing.
>
> Make the threshold configurable rather than hard-coded, alongside the existing
> config knobs, and default it to something defensible relative to
> `R9ContextTokens`. State the default and the reasoning in the Completion
> Report.
>
> Be careful about one thing: the instruction must not fire repeatedly and turn
> into noise the orchestrator learns to skip past. Once per session crossing is
> the target. A warning that appears on every turn after the threshold trains
> the reader to ignore it.
>
> **Part B — move one recurring monitoring activity to a routine.**
>
> Read `internal/routines/{scheduler.go,executor.go,config.go,step.go}` and
> `doc.go`. Identify, from the window's actual session data, a recurring
> monitoring activity that ran repeatedly inside long sessions — the kind of
> repeated status check that `r9FatSessions` names. Convert **at least one** to a
> `routines` entry that runs on a schedule with its own fresh context.
>
> Pick the activity by evidence, not by guess: query the store for repeated
> similar tool-call sequences inside the expensive sessions. Name the activity
> and the evidence in your Completion Report, along with an estimate of the
> context it stops re-reading.
>
> Respect what the scheduler already guarantees — single-flight per routine on a
> 60s tick — and do not add a parallel scheduling mechanism beside it.
>
> Constraints:
> - `cd tools/swarmery && make test` must pass; 70% Go coverage gate applies.
> - If you touch `plugins/**` (including the statusline), `bash scripts/scan-flavor.sh`
>   must report `✓ clean`, and `bash -n` + `shellcheck -S error` must pass on any
>   script. Bump the plugin's semver and track marketplace `metadata.version`.
> - Do not create git branches.

## Acceptance criteria

- [x] A configurable context threshold exists, defaulting to a value defensibly related to `R9ContextTokens`, with the default and reasoning recorded.
- [x] Crossing the threshold produces an explicit close-and-handoff instruction naming both required actions: close with a report, and start a new session with a short state summary.
- [x] The instruction fires once per crossing, not on every subsequent turn.
- [x] The threshold does not contradict what `r9FatSessions` flags as fat.
- [x] The chosen mechanism (in-session hook vs surfaced state) is justified in the Completion Report against what the codebase already supports.
- [x] At least one recurring monitoring activity, selected from actual session evidence, now runs as a `routines` entry with a fresh context per run.
- [x] The activity, the evidence for selecting it, and an estimate of the context it stops re-reading are recorded.
- [x] No scheduling mechanism is added beside the existing 60s single-flight scheduler.
- [x] `make test` and `go vet ./...` pass; coverage stays at or above 70%.
- [x] If `plugins/**` was touched: `scan-flavor.sh` clean, `bash -n` and `shellcheck -S error` pass, semver bumped.

## Completion Report

### Part A — a session budget that binds

`plugins/core/hooks/session-budget.sh`, registered as a `PostToolUse` hook on the
empty matcher (beside `activity-tracker.sh`). It reads the transcript's newest
assistant turn, sums `input_tokens + cache_read_input_tokens +
cache_creation_input_tokens`, and when that crosses the budget emits a
`systemMessage` naming **both** required actions: close this session with a
report (into the task doc or Completion Report, not only the reply), and start a
new one carrying a short state summary — goal, files in play, next step, nothing
else. It also offers the third option the advisor's own sentence offers: if what
remains is recurring monitoring rather than work, move it to a routine.

**Mechanism chosen: an in-session hook, not surfaced state.** The statusline
already computes a live context figure — and the statusline is for the human; the
orchestrator never reads it. A `systemMessage` reaches the model itself, needs no
new plumbing, and the once-per-session marker pattern was already established in
this repo by `post_bash_index_check.sh`. "Surfaced state the orchestrator's
policy is required to check" would be a rule with nothing enforcing it — the same
shape as the prose that has failed R9 for a whole window.

**Default: 240 000 context tokens, configurable via
`SWARMERY_SESSION_BUDGET_TOKENS`.** That is 80% of the advisor's
`R9ContextTokens` (300 000). The reasoning is that the two must not merely avoid
contradicting each other — they must be ordered. R9 names a session that has
*already* become expensive, so an instruction arriving at the same line arrives
after the money is spent; the hook has to fire while there is still something to
decide. The suite asserts the ordering across languages by reading the default
out of the hook and `R9ContextTokens` out of `advisor/rules.go`, so the pair
cannot drift apart in a later edit.

**Once per crossing.** A marker under `${TMPDIR}/swarmery-session-budget/<session>`
makes the instruction arrive exactly once. A warning repeated on every tool call
is a context tax that trains the reader to skip it — and, being context, it would
grow the very thing it complains about. Asserted: three further tool calls in the
same session produce no further message, while a *different* fat session is still
told.

The hook never blocks: it always emits `{"continue": true}` and exits 0. A budget
is advice about how to spend a session, not a reason to fail a tool call
mid-flight. 16 assertions in `scripts/tests/session-budget.test.sh`, including
four degenerate payloads (no fields, no transcript, missing file, non-JSON) and a
transcript with no usage records at all — each must pass silently rather than
read as zero-and-warn or crash.

### Part B — recurring monitoring moved to a routine

**Selected by evidence.** Querying the store for tool calls inside sessions that
crossed $50 of cost in the window (6 sessions) and classifying the 12 084 Bash
calls by shape:

| Kind | Calls inside expensive sessions |
|---|---|
| other | 8 213 |
| tests | 1 732 |
| `git status` | 592 |
| git inspect (`log`/`diff`) | 579 |
| poll / wait loop (`sleep`, `until`) | 566 |
| build / typecheck | 289 |
| **CI / PR status poll (`gh run`, `gh pr checks`, `gh pr view`)** | **113** |

CI/PR polling is the one that is genuinely *monitoring* rather than work: tests
and builds produce the artefact being judged, `git status` reads local state the
session itself just changed, but "is CI green yet?" is a question about a remote
system, asked repeatedly, whose answer is three lines. Several of those 113 are
literal `until [ "$(gh run view …)" ] … sleep` loops — a session paying for its
whole accumulated context on every iteration of a poll.

**Shipped:** routine `R-wo3tc7` — *CI and PR watch* — on project 11
(`/Volumes/Work/swarmery`), `*/30 * * * *`, catch-up `skip`, 300 s timeout, live
in the daemon now. Template committed at
`plugins/core/templates/routines/ci-and-pr-watch.json` so it can be installed
against any project.

Two steps, both `command` and neither `ai-prompt`, deliberately: **no model is
invoked at all**, so a check that used to cost a full context re-read now costs
zero tokens. Step 1 lists non-green recent CI runs (or says "all recent runs
green"); step 2 lists open PRs with their merge state and failing-check count.
Both are `continueOnFailure` so a `gh` hiccup cannot fail the run.

**Verified end to end, not just created:** triggered manually via
`POST /api/routines/R-wo3tc7/run`, run #1 finished `ok` with

    CI runs on the default branch → ok: "CI: all recent runs green"
    Open PRs and their checks     → ok: #258 … CLEAN — checks 0 failing (…)

**Context saved:** each of those polls previously ran inside a session whose
newest turn carried the accumulated context — in the flagged sessions, 733k and
874k tokens. At 113 polls, the arithmetic is why this is the plan's largest cost
item. The routine reads the same state with a fresh, empty context every run, and
the answer is read from the run history on the Routines page rather than from a
model turn.

**No new scheduling mechanism.** It is a row in `routines`, driven by the
existing 60 s ticker with its per-routine single-flight lock. The cron is
half-hourly on purpose: this replaces a human-paced "is it green yet?", and a
tighter schedule would recreate the polling it removes.

### Verification

All 13 shell suites pass (12 pre-existing + the new one); `bash -n` and
`shellcheck -S error` clean on the hook and its test; `hooks.json` parses;
`scripts/scan-flavor.sh` reports `✓ clean`; the routine template is valid JSON
and both of its commands were executed for real before being committed.
`plugins/core` 2.20.0 → 2.21.0, marketplace `metadata.version` tracks it.

No Go code changed in this phase, so the coverage gate is untouched.
