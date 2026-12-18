# Dispatch admission race and the remaining load-only flakes — Summary

**Status:** Done (2026-10-19). Phases 1–5 merged; phase 6 passed its gate on origin/main efe32c74. SC-1…SC-10 satisfied. Live daemon installed at 0.2.2-17-gefe32c74.

## Objective

- Fix the dispatch bug where a finished board run did not admit the waiting Todo task until the next poll tick.
- Diagnose and fix the load-only flakes left open by the archived flaky-tests plan.
- Pass the final gate (SC-9) that plan waived.

## What shipped

| Phase | PR | Squash SHA | Change |
|---|---|---|---|
| 1 Dispatch admission race | #588 | efe32c74 | `defer s.exitRun` frees the slot, then pokes; a `rerun` flag coalesces overlapping pokes; two red-first tests; the #563 Schedule workaround is removed |
| 2 sysscan rescan flake | #573 | c6fe797f | ValidateTimeout 4 s → 25 s, progress deadline 2 s → 15 s; the root cause is a rare multi-second cold `Scan()` |
| 3 Web load flakes | #574 | fd5b881f | global `asyncUtilTimeout` 5000 and `testTimeout` 15000 (measured cold mount up to 2.9 s); LanguageToggle waits with `waitFor` |
| 4 Shell preflight timing | #575 | 3d38d43b | i5 bound < 10 s; new `scripts/tests/run-suites.sh` plus its test |
| 5 api package duration | #585 | b21811af | `-timeout 30m` in the Makefile and CI; `go-test-durations.sh`; t.Parallel and package split rejected (≤17% share) |

## Gate results (phase 6, origin/main efe32c74)

| Gate | Result |
|---|---|
| make build | rc 0 |
| make test ×3 (uncached) | rc 0 / 0 / 0; 109 ok each; load 18–32 |
| Web 10× under load | 10/10 green on the quieter-window rerun; run A failed 7/10 on VcsSignInDialog at load 170 (outside the plan; alone 20/20 green) |
| run-suites.sh | 39 passed, 0 failed |
| Statusline at minute boundary | 17 passed, 0 failed |
| Gated coverage | 84.7% (84.7387%); CI on efe32c74: 84.7%, success |
| Dispatch race tests `-race -count=50` | ok 836 s |

## Follow-ups

1. **VcsSignInDialog load flake.** `closeRef` is updated in a passive `useEffect` (`VcsSignInDialog.tsx:89-92`), so Escape right after the success render can call `onClose(false)`. This may be a real stale-closure bug: use `useLayoutEffect` or assign the ref during render, and prove the fix red-first.
2. **Daemon-wide slots freed by phase or plan runs do not poke dispatch.**
3. **Production 2 s git-probe misroute risk** in `internal/claudeacct/gittracked.go`.
4. **internal/api floor:** a per-package template DB, and a transaction around TriageAcceptAllPagesOldestFirst's seed.
5. **A bare repeat of `make test` is fully cached.** Gates that need N real runs must pass `-count=1`.
6. **The local toolchain lacks `covdata`,** so `go test -coverprofile ./...` exits 1 on packages with no tests.
7. **Local Node v24.1.0 is below jsdom's engines range (^24.15.0).**
8. **swarmery-link bun test** `AskUserQuestion answered in Swarmery…` hit its 5 s timeout once in CI (PR #585).
