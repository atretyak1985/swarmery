# Phase 1 — Діагноз: де класи збирають fail-рядки
Status: Done
**Repo:** `/Volumes/Work/swarmery` · **Branch:** — (лише читання) · **Depends on:** — · **Estimate:** XS
**Verify:** off
**Review:** off

## Goal

Знайти місце, де `phase-report` групує вердикти верифікатора в класи, і підтвердити на живій базі, що туди потрапляють не-inconclusive рядки.

## Agent prompt

```
Read-only. Repo /Volumes/Work/swarmery, tools/swarmery.
1. Find where phasereport builds the "verifier on phases · class" rows.
2. On the live DB (open read-only: sqlite3 'file:$HOME/.swarmery/swarmery.db?mode=ro') list phase-target verification_runs with status not in (pass, running) since 2026-10-10.
3. Report the condition that admits them and which rows are not inconclusive.
```

## Acceptance Criteria

- [x] Місце знайдено: `tools/swarmery/internal/phasereport/report.go`, `builder.verifier()`, умова `if status != "pass" && status != "running"` перед `classes[verdictClass(detail)]++`.
- [x] Жива база (з 2026-10-10): 8 рядків не-pass на фазах — 7 `inconclusive` (ids 16, 22, 23, 25, 35, 37, 38) і 1 `fail` (id 27, detail «- **Nothing new on the branch:** …» без префікса класу) — fail потрапляє в класи.

## Completion Report

- **What shipped:** діагноз, без змін коду.
- **Evidence:** `SELECT id,status,substr(detail,1,70) FROM verification_runs WHERE target_key LIKE 'phase:%' AND status NOT IN ('pass','running') AND started_at>='2026-10-10'` → ids 16/22/23/25/35/37/38 inconclusive, 27 fail.
- **Deviations:** немає.
- **Blocked calls:** none.
- **Delegation cost:** none (виконано в сесії оператора).
- **What would have made this cheaper:** nothing.
