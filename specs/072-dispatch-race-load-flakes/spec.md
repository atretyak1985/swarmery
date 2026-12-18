# Spec — dispatch admission race and the remaining load-only flakes

## Problem

The archived flaky-tests plan (2026-10-14) fixed everything on its own list, but it left two
things open.

First, a real dispatch bug. When a board run finishes, it pokes the scheduler while it still
holds its slot. A poke that arrives during another pass is dropped. Together these leave a
waiting Todo card idle until the next poll tick. PR #563 hid this in the test.

Second, its final gate (SC-9) was waived. Under load, the full suites still fail on sysscan,
on five web test files and on one shell case, and the `internal/api` package runs past go
test's 10-minute default.

## User stories

- As an operator, when a board run finishes, the next waiting card starts immediately, not one
  poll interval later.
- As a contributor, `make test`, `npm test` and the shell suites pass on a loaded dev Mac, and
  a failure means a real defect.

## Acceptance criteria

- [x] **SC-1** — A dispatch test with `MaxConcurrent=1` shows that one run's completion alone, with no further `Schedule` call, admits the waiting Todo task; the test is red on origin/main 437ac9a1 and green after the fix
- [x] **SC-2** — A dispatch test shows that a `Poke` arriving while another `Schedule` pass holds the guard causes a follow-up pass, not a drop; red on 437ac9a1, green after the fix
- [x] **SC-3** — `TestDisjointScopesRunConcurrentlyToLimit` no longer calls `s.Schedule()` inside its wait loop and passes `-race -count=200`
- [x] **SC-4** — sysscan `TestRunSkipsModsPassWhileRescanRuns` passes `-count=30` under `under-load.sh`, and still fails when `Run` takes the mods lock blocking (red-first evidence)
- [x] **SC-5** — The four Plans test files pass 30× under `under-load.sh` via `repeat-vitest.sh`, with the root cause measured and stated
- [x] **SC-6** — `LanguageToggle.test.tsx` has no fixed-duration sleep and passes 30× under load; a delayed `activate` makes the old test fail (red-first)
- [x] **SC-7** — `accounts-preflight.test.sh` (i5) passes 20× under load and still fails when the hook's watchdog is disabled
- [x] **SC-8** — `internal/api`'s per-test durations are measured, `make test` and CI pass an explicit `-timeout`, and any sleep/poll-bound outlier over 5 s is fixed or justified
- [x] **SC-9** — On landed main: `make -C tools/swarmery test` exits 0 three times in a row, web `repeat-vitest: 10/10 green` under load, and all shell suites pass
- [x] **SC-10** — Gated Go coverage on landed main is ≥ 84.7% (the floor stays 70%)
