# Phase 2 — Класи лише з inconclusive + тест
Status: Done
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/phasereport-verifier-classes` (from `origin/main`) · **Depends on:** 1 · **Estimate:** S
**Verify:** normal
**Review:** off

## Goal

У `builder.verifier()` рахувати класи (`verifier_class:<c>`) лише для рядків зі `status = 'inconclusive'`. Лічильники за вердиктом (`verifier_phase_<status>`, `verifier_all_<status>`) не змінюються.

## Files to Modify

- `tools/swarmery/internal/phasereport/report.go` — у `builder.verifier()` замінити

  ```go
  if status != "pass" && status != "running" {
  	classes[verdictClass(detail)]++
  }
  ```

  на

  ```go
  if status == "inconclusive" {
  	classes[verdictClass(detail)]++
  }
  ```

  і оновити коментар над функцією: «plus the inconclusive phase verdicts' classes — the detail up to its first ": "».
- `tools/swarmery/internal/phasereport/report_test.go` — оновити очікування фікстури (рядок ~217: `verifier_class:tests`, `verifier_class:env`, `verifier_class:unspecified`) під нове правило: перевір, які з фікстурних рядків мають `status = 'inconclusive'`, і залиш лише їхні класи. Додай регресійний тест `TestVerifierClassesInconclusiveOnly`: фаза-рядки `fail` з detail «- **Nothing new on the branch:** x», `error` з detail «boom: y», `inconclusive` з detail «could-not-conclude: z» → у звіті є лише `verifier_class:could-not-conclude` = 1, а `verifier_phase_fail` = 1 і `verifier_phase_error` = 1.

## Agent prompt

```
Repo: /Volumes/Work/swarmery, branch fix/phasereport-verifier-classes from origin/main. Work in tools/swarmery.

Read first:
- tools/swarmery/internal/phasereport/report.go (builder.verifier, verdictClass)
- tools/swarmery/internal/phasereport/report_test.go (the fixture around line 217 and the verdictClass tests)

Tasks:
1. In builder.verifier(), count classes only for status == "inconclusive"; update the function comment. Do not change any row key.
2. Update the existing fixture expectations in report_test.go to the new rule (keep only classes of inconclusive fixture rows), and add TestVerifierClassesInconclusiveOnly as described in the phase doc.
3. Commit with a conventional message: fix(swarmery): phase-report verifier classes count inconclusive verdicts only

Verify (run from tools/swarmery, with SWARMERY_ROUTE_* unset: env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY):
- go test ./internal/phasereport/... -run 'Verifier|Class' -count=1
- go test ./internal/phasereport/... -count=1
- go vet ./internal/phasereport/...

TICK CONTRACT: the platform renders this doc's status and checkboxes live. At phase start flip `Status:` to `In progress`. The moment a task's verification passes, edit THIS phase doc at the path the execution contract gave you (the lent copy inside your root when isolated) and flip the matching `- [ ]` → `- [x]` — one edit per completed task, immediately, never batched. The [LAND] criterion is not yours. When the LAST executable checkbox is ticked, fill `## Completion Report` (what shipped, commits, verification output, deviations, and the three mandatory fields Blocked calls / Delegation cost / What would have made this cheaper, written out even when empty; <= 30 lines). Write the kind: posterior forecast block under ## Forecast after reading the code and before your first edit.

Report back: the diff summary, test output, commit sha.
```

## Dependencies

Phase 1 (місце і жива перевірка).

## Forecast

```yaml
kind: posterior
areas: [tools/swarmery/internal/phasereport]
size_band: S
duration_band: "<30m"
outcome: single targeted edit + fixture/test update, no schema change
risks: [fixture expectation drift if other inconclusive rows exist]
confidence: high
```

## Acceptance Criteria

- [x] `builder.verifier()` рахує класи лише для `inconclusive`; коментар оновлено; ключі рядків не змінились.
- [x] `TestVerifierClassesInconclusiveOnly` додано, фікстура оновлена; `go test ./internal/phasereport/... -count=1` зелений, `go vet ./internal/phasereport/...` чистий.
- [x] Зміна закомічена в `fix/phasereport-verifier-classes` з повідомленням `fix(swarmery): phase-report verifier classes count inconclusive verdicts only`.
- [x] [LAND] PR `fix/phasereport-verifier-classes` → `main` змерджено.

## Completion Report

**Shipped:** `builder.verifier()` in `tools/swarmery/internal/phasereport/report.go` now tallies `verifier_class:<c>` only for rows with `status == "inconclusive"` (was: any status except `pass`/`running`). Function comment updated accordingly. No row keys changed, no schema change.

**Tests:** `report_test.go` fixture expectations (TestBuild, line ~217) trimmed to `"verifier_class:env": 1` only, since of the three non-pass/running fixture rows only `phase:2` (`inconclusive`, detail `env: no docker`) survives the new rule. Added `TestVerifierClassesInconclusiveOnly`: fail/`- **Nothing new on the branch:** x`, error/`boom: y`, inconclusive/`could-not-conclude: z` → only `verifier_class:could-not-conclude` = 1 exists; `verifier_phase_fail` = 1, `verifier_phase_error` = 1.

**Commit:** `7648c502` — `fix(swarmery): phase-report verifier classes count inconclusive verdicts only` (2 files changed, 38 insertions, 4 deletions).

**Verification output:**
- `go test ./internal/phasereport/... -run 'Verifier|Class' -count=1` → PASS (TestClassify, TestVerdictClass, TestVerifierClassesInconclusiveOnly)
- `go test ./internal/phasereport/... -count=1` → ok
- `go vet ./internal/phasereport/...` → clean (no output)

**Deviations:** none — implementation matched the phase doc exactly.

**Blocked calls:** none.
**Delegation cost:** none — no subagents dispatched, single-file edit done directly.
**What would have made this cheaper:** nothing notable; the phase doc's exact before/after snippet and test plan matched the code 1:1.
