# Phase 11 — Frozen criteria at copy-back (follow-up)
Status: Done — closed by #890 (8293b89b) on main
**Repo:** `swarmery` · **Depends on:** 3
**Covers:** SC-4
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

TestCopyBackAtStandardRestoresARewordedCriterion and TestCopyBackAtOffReturnsTheLentCopyUntouched in the red commit's internal/phaserun/criteria_freeze_test.go compare the doc after the review stage adds its

## Goal

Close the acceptance criteria phase 3 could not close: they were split off it by its stop decision D-9 (split-off).

## Acceptance Criteria

- [x] a phaserun test shows that at quality `standard` a reworded criterion is restored at copy-back with its tick kept, and at `off` the returned doc is byte-identical to the lent copy
- [x] `go test ./internal/phaserun/... -count=1 -timeout 30m` passes

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report

**Outcome:** done, closed without its own run: the fix landed on main in #890 (`8293b89b`, "turn main's CI green again").

- **Cause (D-9):** phase 3's red-commit tests compared the workspace doc after the whole run. With `**Review:** on`, the review stage then writes a `## Review` block into it, so the byte comparison failed even though the copy-back freeze was right.
- **Fix (#890):** `internal/phaserun/criteria_freeze_test.go` compares the doc without the daemon's `## Review` block. The implementation was not changed.
- **Verification on origin/main `a03fb71a`** (route env unset):
  - `go test ./internal/phaserun/ -run 'TestCopyBack|TestTamper|TestFreeze' -count=1 -v` → PASS `TestCopyBackAtStandardRestoresARewordedCriterion`, `TestCopyBackAtOffReturnsTheLentCopyUntouched`, `TestTamperEventsArePersistedAndBriefed`, `TestFreezeBaselineFollowsAnOperatorRevision`.
  - `go test ./internal/phaserun/... -count=1 -timeout 30m` → `ok internal/phaserun 192.387s`.
- **Deviations:** the phase was not run by the daemon. Its two criteria were ticked from the verification above.
