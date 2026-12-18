# Phase 5 — Today
Status: Done
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4` · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** medium

## In plain words

Today стає стрічкою подій ліворуч і контуром, чергою та витратами праворуч. Клік по події веде одразу до сесії, плану чи рішення. Так зранку видно, що сталось і що чекає, без перемикання між сторінками.

## Goal

Реалізувати рядок Today з §3.

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/`.

- Modify: web/src/pages/today/*, pages/Overview.tsx лише за потреби, тести, локалі

## Implementation Details

Стрічка подій групами Today і Yesterday з наявних даних; клік веде до сутності. Праворуч: контур 1–5 (`LoopMap`), Waiting on you, Live now, спенд за 7 днів. `SessionLinkChips` у `LiveNow.tsx` замінити на рядок без чипів за §4.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, your own isolated git worktree. First: git merge --ff-only feat/swarmery-v4 (the integration branch holds all earlier phases).
Design (measurement reference, never paste it in): /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/Swarmery v4.dc.html — render it headless, drive it by clicks; state ids: control = Needs you, queue = Sessions, review = Inbox.
Written spec: /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/handoff.md. Tokens: /Volumes/Work/swarmery/.design-verify/tokens/swarmery-v4/tokens.json. Plan decisions: plan/README.md in this task dir.
The design is re-expressed in this project's stack; the exported design HTML is never pasted in as a component.
Rules: re-express with tokens from web/src/index.css; reuse the components/place primitives; every user string through lingui in English with a uk translation, run npm run i18n:extract and put the translation in the catalog lingui chose; never run npx prettier in web/; no feature the current screen has may vanish unless the plan decisions say so; old URLs keep working; keep the data shape from web/src/api.ts and do not invent fields, omit a design element with no data source and list it.
Commit after every completed step (a daemon janitor can delete uncommitted worktrees). Stop at turn 40 at the latest: commit, then report what is left.
Known noise: under .claude/worktrees `npm test` fails 9 files on `Unknown variable dynamic import: ../locales/...`; any other failure is real.

Task: implement the Implementation Details and Goal of plan/phase-5-today.md in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/30/swarmery-v4-redesign/; read that file first. Screens to measure: Today.

Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test.
Measure per design-pack design-verify at 1440x900, light theme, VITE_MOCK=1: side-by-side.png and diffPercent for the screens named in this phase, written to /Volumes/Work/swarmery/.design-verify/report/<slug>/. Also render the same screen in dark and look at it.
TICK CONTRACT: this platform blocks subagents from editing workspace phase docs, so report each satisfied criterion by its text; the orchestrator re-verifies and ticks it, and fills ## Completion Report from your report.
Report back: commits, files, command output, diffPercent per screen, deviations from the design, what is left.
```

## Dependencies

Фази: 1.

## Acceptance Criteria

- [x] Стрічка подій згрупована, клік веде до сутності
- [x] Праворуч контур, Waiting on you, Live now, спенд 7 днів
- [x] `npx tsc --noEmit` зелений, `npm test` без нових падінь

## Risks

- Blast radius: етап міняє спільні екрани дашборду; споживачі перевіряються `rg` перед зміною експорту.
- Пороговий diff 0.5 % може бути недосяжним через інші дані у фікстурі.

## Notes

Фаза редагує тести, бо змінює розмітку, яку вони закріплюють.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-30T15:00:00Z
areas: [tools/swarmery/web/src]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["implementer turn cap", "fixture differs from design data"]
confidence: 0.55
```

## Completion Report

**Shipped:** Today як стрічка подій і панель із контуром, Waiting on you, Live now, спендом 7 днів; стара сторінка за рядком `Today in detail`. Коміти `f25cfd59`, `081b1468`, `c6e1c3b2`.
**Verification:** diff 1.21 % light, 1.09 % dark, прийнято за D-14: геометрія збіглась 25/25 елементів, різниця від тексту й порядку даних. `npm test` 1464/1464, tsc зелений, обхід 13/13 на mock.
**Deviations:** рядок `Today in detail` додано; стрічка показує ще й manual-блокери; Approve лише на hover або focus.
**Carried:** `?item=` у Needs you для точного переходу (фаза 8).
**Blocked calls:** none
**Delegation cost:** один виконавець, один запуск.
**What would have made this cheaper:** Nothing, it was already minimal.
