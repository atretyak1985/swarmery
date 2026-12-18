# Phase 4 — Plans
Status: Done
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4` · **Depends on:** 1, 2 · **Estimate:** XL
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

Plans стає списком планів ліворуч і леджером фаз праворуч, а не дошкою з деревом. Кожна фаза показує стадію, вартість і рани одним рядком, тому стан плану читається одразу. Це найбільша сторінка застосунку, тож вона розбивається на кроки.

## Goal

Реалізувати §6. Board і Playbooks лишаються на маршрутах поза навігацією (D-3).

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/`.

- Modify: web/src/pages/Plans.tsx, pages/plans/*, його тести, локалі, CommandPalette для переходу в Board і Playbooks

## Implementation Details

Крок 1: винести список планів і шапку плану (eyebrow, goal, амберний блок, смуга чисел, дії, `⋯`). Крок 2: леджер `18px 24px minmax(0,1.7fr) minmax(56px,.4fr) minmax(88px,.7fr) 40px`, розгортка з ранами і criteria, група Archived.
Прогноз: у фази є лише `size_band` і `duration_band`, доларів немає, тому `forecast $` і риска не показуються, а `cost` показується без риски (D-5). `spent` — сума наявних cost фаз, якщо вона є в API. Усі можливості сторінки (`run`, `pause`, `resume`, revise, reverify, land, decision, criteria, doc-перегляд) лишаються; те, чого немає в дизайні, іде в розгортку фази або в `⋯`. Лекальні тести `Plans.*.test.tsx` оновлюються, а не видаляються. Виправ lint-помилку в `Plans.affordances.test.tsx:317`.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, your own isolated git worktree. First: git merge --ff-only feat/swarmery-v4 (the integration branch holds all earlier phases).
Design (measurement reference, never paste it in): /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/Swarmery v4.dc.html — render it headless, drive it by clicks; state ids: control = Needs you, queue = Sessions, review = Inbox.
Written spec: /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/handoff.md. Tokens: /Volumes/Work/swarmery/.design-verify/tokens/swarmery-v4/tokens.json. Plan decisions: plan/README.md in this task dir.
The design is re-expressed in this project's stack; the exported design HTML is never pasted in as a component.
Rules: re-express with tokens from web/src/index.css; reuse the components/place primitives; every user string through lingui in English with a uk translation, run npm run i18n:extract and put the translation in the catalog lingui chose; never run npx prettier in web/; no feature the current screen has may vanish unless the plan decisions say so; old URLs keep working; keep the data shape from web/src/api.ts and do not invent fields, omit a design element with no data source and list it.
Commit after every completed step (a daemon janitor can delete uncommitted worktrees). Stop at turn 40 at the latest: commit, then report what is left.
Known noise: under .claude/worktrees `npm test` fails 9 files on `Unknown variable dynamic import: ../locales/...`; any other failure is real.

Task: implement the Implementation Details and Goal of plan/phase-4-plans.md in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/30/swarmery-v4-redesign/; read that file first. Screens to measure: Plans: план із блокерами, план на паузі, розгортка фази.

Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test.
Measure per design-pack design-verify at 1440x900, light theme, VITE_MOCK=1: side-by-side.png and diffPercent for the screens named in this phase, written to /Volumes/Work/swarmery/.design-verify/report/<slug>/. Also render the same screen in dark and look at it.
TICK CONTRACT: this platform blocks subagents from editing workspace phase docs, so report each satisfied criterion by its text; the orchestrator re-verifies and ticks it, and fills ## Completion Report from your report.
Report back: commits, files, command output, diffPercent per screen, deviations from the design, what is left.
```

## Dependencies

Фази: 1, 2.

## Acceptance Criteria

- [x] Крок 1: список планів і шапка плану за §6
- [x] Крок 2: леджер фаз із заданим grid, розгортка з ранами й criteria
- [x] Архівовані плани в групі Archived
- [x] Board і Playbooks відкриваються через ⌘K, нічого з дій плану не втрачено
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
size_band: XL
duration_band: 90m-4h
outcome: done
risks: ["implementer turn cap", "fixture differs from design data"]
confidence: 0.55
```

## Completion Report

**Shipped:** список планів, шапка, леджер фаз, розгортка з ранами; `Plans.tsx` із 3400 рядків до 602, решта в `pages/plans/`. Коміти `8a2f75d7`, `77bdc359`…`1ebca3ff`, злито в `8f6edc0a`.
**Verification:** light blockers 0.653 %, running 0.739 %, paused 0.796 %, phase 2.454 %; dark 0.477, 0.605, 0.613, 1.564. Прийнято за D-14: зсув 20px у розгортці навмисний. На злитому дереві tsc і `npm test` 1562/1562 зелені, lint чистий.
**Deviations:** `cost` без риски прогнозу (D-5); третє число `criteria`; група Done; `Needs you →` замість `Control →`; клік по рядку розгортає, назва відкриває деталі; складка SESSIONS.
**Blocked calls:** none
**Delegation cost:** один виконавець, два кроки, один обрив мережі.
**What would have made this cheaper:** Nothing, it was already minimal.
