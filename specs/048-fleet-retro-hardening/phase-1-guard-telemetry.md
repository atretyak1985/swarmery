# Phase 1 — Burn-in telemetry for the Bash shape guard

**Covers:** SC-1, SC-2
**Depends on:** —
**Blocks:** Phase 2
**Urgency:** highest in the plan — `ENFORCE_FROM="2026-08-31"` fires on its own.

## Why

`plugins/core/hooks/bash-shape-guard.sh` shipped in commit `24faf05` with three
rules (`heredoc`, `multi-mutation`, `sleep-before-read`) and `BLOCK_EXIT=0`. Its
own header states the intent: warn for about a week, then "flip `BLOCK_EXIT` to 2
on/after 2026-08-31 if the burn-in shows no false positives."

That flip cannot be justified as written. The hook prints its decision to stderr
and exits 0; stderr reaches the model but is not recorded anywhere the operator
can count. So on 2026-08-31 the guard becomes blocking based on a date, with no
way to answer "how many times did each rule fire, and how many of those were
wrong?" — the exact question the header says the flip depends on.

The guard's header also records the failure mode this protects against:
*"treating a pipe chain as many is exactly the false positive that gets a guard
switched off."* A guard that starts blocking on a schedule, with an uncounted
false-positive rate, is that failure mode waiting to happen.

## Copy-paste agent prompt

> You are hardening a shipped PreToolUse hook in the swarmery repo at
> `/Volumes/Work/swarmery`. Do not change any rule's *decision logic* in this
> phase — only how decisions are recorded.
>
> Read `plugins/core/hooks/bash-shape-guard.sh` in full first, including its
> header comment, which explains the warn-mode burn-in and the per-rule ids.
> Then read `plugins/core/hooks/protect-sensitive-files.sh` and
> `scripts/tests/protect-sensitive-files.test.sh` to pick up the house style for
> hooks and for behavioural hook tests.
>
> Deliver:
>
> 1. **A durable per-rule decision log.** In `refuse()`, alongside the existing
>    stderr output, append one structured record per decision to a log file.
>    Requirements:
>    - Path must be project-relative and derived at runtime, never hard-coded to
>      a machine or a project name — read `${CLAUDE_PROJECT_DIR}` the way the
>      other hooks do, and fall back to `${TMPDIR:-/tmp}` if it is unset.
>    - One record per line, machine-readable, containing at minimum: an ISO-8601
>      timestamp, the rule id (`heredoc` / `multi-mutation` / `sleep-before-read`),
>      the effective decision (`warn` or `block`), the session id if the payload
>      carries one, and a truncated, single-line rendering of the offending
>      command (cap it — a full command can be large, and this file is appended
>      to on every hit).
>    - Appending must never break the hook. A log write that fails must not
>      change the exit code or the stderr message. The hook's contract is to
>      allow-or-block; telemetry is strictly secondary. Guard the write so a
>      read-only or missing directory is survivable.
>    - The command text may contain anything, including newlines and quotes.
>      Ensure one decision produces exactly one line.
>
> 2. **A reader.** A small script that summarises the log: per rule, the number
>    of hits and the distinct sessions, over an optional date range. Put it where
>    the repo's other operator scripts live (`scripts/`), make it executable,
>    and make it work with no arguments. This is what the operator will actually
>    read before deciding the flip, so its default output should be the summary
>    table, not raw records.
>
> 3. **A recorded flip decision.** Create a short markdown note in the repo (a
>    path consistent with where the repo keeps this kind of operational record —
>    check `docs/` and follow local convention) that is the *decision document*
>    for the flip. It must have a row per rule with: hits counted, sessions
>    affected, false positives reviewed, and the decision (`enforce` / `stay in
>    warn`). Leave the counts empty with an explicit `not yet counted` marker —
>    you are creating the instrument, not filling it in, because the burn-in
>    window has not been read yet.
>
> 4. **Push `ENFORCE_FROM` out.** The current value flips the guard on a date
>    with no review. Move it far enough out that the decision document can
>    actually be filled from counted data, and update the header comment so it
>    points at the decision document as the gate rather than at a bare date.
>    Leave `BLOCK_EXIT=0`.
>
> 5. **Tests.** Extend the hook's behavioural tests (create the test file
>    following `scripts/tests/protect-sensitive-files.test.sh`'s style if the
>    guard has none): each rule's hit writes exactly one well-formed log line;
>    a command with a newline in it still writes one line; an unwritable log
>    directory leaves the exit code and stderr unchanged. Assert the *decision*,
>    not the exit code, so the tests survive the eventual flip — the existing
>    header already commits to that convention.
>
> Constraints:
> - Vendor neutrality is enforced by CI over `plugins/**`. No company, product,
>   or project names, no hard-coded paths. Run `bash scripts/scan-flavor.sh` and
>   confirm it reports `✓ clean`.
> - Run `bash -n` and `shellcheck -S error` on every script you touch.
> - Bump `plugins/core/.claude-plugin/plugin.json` semver and track it in
>   `.claude-plugin/marketplace.json` `metadata.version`.
> - Do not create git branches. Commit in logical increments.

## Acceptance criteria

- [x] Every `refuse()` path appends exactly one structured, machine-readable record carrying rule id, decision, timestamp, session id and a truncated command rendering.
- [x] A command containing newlines or quotes produces exactly one log line.
- [x] A failing log write leaves the hook's exit code and stderr output byte-identical to before.
- [x] The log path is resolved at runtime from `${CLAUDE_PROJECT_DIR}` with a `${TMPDIR:-/tmp}` fallback, and no path or name is hard-coded.
- [x] A reader script in `scripts/` prints a per-rule summary (hits, distinct sessions) with no arguments and supports a date range.
- [x] A flip-decision document exists with a row per rule and explicit `not yet counted` markers.
- [x] `ENFORCE_FROM` is pushed out, `BLOCK_EXIT` is still `0`, and the header names the decision document as the gate.
- [x] Behavioural tests cover one-line-per-hit, newline-containing commands, and unwritable-log survival; they assert decisions rather than exit codes.
- [x] `bash -n`, `shellcheck -S error`, and `scripts/scan-flavor.sh` all pass.
- [x] `plugins/core` semver bumped and marketplace `metadata.version` tracks it.

## Completion Report

**Shipped.** The bash shape guard's warn-mode burn-in is now countable, and the
warn→block flip is gated on a reviewed document rather than on a date.

- `plugins/core/hooks/bash-shape-guard.sh` — added `guard_log_file()` (runtime
  resolution: `BASH_SHAPE_GUARD_LOG` override → `AGENT_PROJECT` workspace metrics
  dir, the same resolution `pre-commit-test-gate.sh` already uses →
  `${CLAUDE_PROJECT_DIR}/.claude-workspace/metrics` → `${TMPDIR:-/tmp}`) and
  `log_decision()`, called from both arms of `refuse()`. One `jq -c` record per
  decision carrying `ts`, `hook`, `rule`, `decision`, `session`, `cwd` and the
  command truncated to 200 chars. `jq -c` is what guarantees one decision = one
  line: it escapes the newlines and quotes a command can legitimately contain,
  so no command shape can forge a second record. Every failure path of the write
  (`mkdir` refused, `jq` missing, append refused) returns without touching the
  exit code or stderr.
- `ENFORCE_FROM` pushed `2026-08-31` → `2026-10-01` and reframed in the header as
  the *review deadline*, not a trigger — nothing in the hook reads it to decide
  anything. `BLOCK_EXIT` stays `0`.
- `scripts/guard-hits.sh` — the reader. No arguments prints the per-rule summary
  table (hits, warn/block split, distinct sessions, first/last hit); `--from`,
  `--to` (a bare date bounds the whole day), `--rule`, `--raw`, `--log`.
- `docs/GATE-HARDENING.md` — the decision document, one row per rule, all three
  marked `not yet counted` / `stay in warn`, with the procedure for filling a row
  and the rule that a rule with an unreviewed false positive stays in warn
  independently of the others.
- `scripts/tests/bash-shape-guard.test.sh` — 44 assertions, up from 30. New:
  one-well-formed-line per rule, a newline-containing command still producing one
  line, an unwritable log leaving exit code and stderr byte-identical, hook and
  reader agreeing on the log path (diffed, so drift fails the build), and every
  `refuse()` rule owning a row in the decision document. All assert the decision,
  not the exit code.

**Two things found on the way that were fixed rather than reported.**

1. The suite redirects the burn-in log to a temp file for its whole run. Without
   that, running the tests appended ~40 synthetic hits to the real per-rule
   counter — and that counter is the evidence the flip is argued from, so a
   polluted log is a wrong decision, not just noise.
2. `bash-shape-guard.test.sh` and `read-before-write.test.sh` were **never run by
   CI** — the workflow's "Shell tests" step listed five suites by hand and those
   two were not among them, along with three more. Rather than extend the list
   (the same omission would recur with the next suite), the step now discovers
   and runs every `scripts/tests/*.test.sh`.

**Verification.** All 11 shell suites pass under the new discovery loop;
`bash -n` and `shellcheck -S error` clean on both touched scripts;
`scripts/scan-flavor.sh` reports `✓ clean`; `ci.yml` parses as YAML.
`plugins/core` 2.17.0 → 2.18.0, marketplace `metadata.version` tracks it.

**Known limit.** The counter starts empty and cannot be backfilled: the three
rules shipped with their decisions going only to stderr, which reaches the model
but is not durably queryable. The document says so explicitly so nobody
reconstructs numbers from transcripts and calls them a baseline.
