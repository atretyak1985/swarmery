# Phase 6 — Health, Learning, Knowledge
Status: Done
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4` · **Depends on:** 1 · **Estimate:** L
**Verify:** normal
**Review:** on
**Effort:** medium

## In plain words

Вкладки цих трьох місць стають групами-акордеоном у списку, а вміст збирається в одну сторінку-деталь із блоками. Колір лишається лише для стану й тривоги. Старі посилання на вкладки продовжують працювати.

## Goal

Реалізувати §3 і §9 для трьох місць і спільну сторінку блоків.

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/`.

- Create: web/src/components/place/PageDetail.tsx
- Modify: web/src/pages/health/*, pages/learning/*, pages/knowledge/*, тести, локалі

## Implementation Details

`PageDetail` вмикає блоки за даними: eyebrow, заголовок-речення, lead, смуга чисел, горизонтальні бари, тренд, key-value, абзаци, pre, рядки, перемикачі, дії. Health: Overview, Friction, Estimates, Phase runs, Advisor, Cost & tokens, Agents; `?tab=` мапиться на групу. Learning: Lessons, Proof, The classifier (honesty всередині). Knowledge: Memory, Architecture, Tooling (Serena, Graphify); Docs винесено окремо. Наявні графіки лишаються, якщо блок дизайну не передає їхніх даних.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, your own isolated git worktree. First: git merge --ff-only feat/swarmery-v4 (the integration branch holds all earlier phases).
Design (measurement reference, never paste it in): /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/Swarmery v4.dc.html — render it headless, drive it by clicks; state ids: control = Needs you, queue = Sessions, review = Inbox.
Written spec: /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/handoff.md. Tokens: /Volumes/Work/swarmery/.design-verify/tokens/swarmery-v4/tokens.json. Plan decisions: plan/README.md in this task dir.
The design is re-expressed in this project's stack; the exported design HTML is never pasted in as a component.
Rules: re-express with tokens from web/src/index.css; reuse the components/place primitives; every user string through lingui in English with a uk translation, run npm run i18n:extract and put the translation in the catalog lingui chose; never run npx prettier in web/; no feature the current screen has may vanish unless the plan decisions say so; old URLs keep working; keep the data shape from web/src/api.ts and do not invent fields, omit a design element with no data source and list it.
Commit after every completed step (a daemon janitor can delete uncommitted worktrees). Stop at turn 40 at the latest: commit, then report what is left.
Known noise: under .claude/worktrees `npm test` fails 9 files on `Unknown variable dynamic import: ../locales/...`; any other failure is real.

Task: implement the Implementation Details and Goal of plan/phase-6-improve.md in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/30/swarmery-v4-redesign/; read that file first. Screens to measure: Health Overview, Learning Lessons, Knowledge Memory.

Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test.
Measure per design-pack design-verify at 1440x900, light theme, VITE_MOCK=1: side-by-side.png and diffPercent for the screens named in this phase, written to /Volumes/Work/swarmery/.design-verify/report/<slug>/. Also render the same screen in dark and look at it.
TICK CONTRACT: this platform blocks subagents from editing workspace phase docs, so report each satisfied criterion by its text; the orchestrator re-verifies and ticks it, and fills ## Completion Report from your report.
Report back: commits, files, command output, diffPercent per screen, deviations from the design, what is left.
```

## Dependencies

Фази: 1.

## Acceptance Criteria

- [x] Акордеон відкриває одну групу, першу за замовчуванням
- [x] Усі наявні вкладки мають групу, `?tab=` працює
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
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["implementer turn cap", "fixture differs from design data"]
confidence: 0.55
```

## Completion Report

**Shipped:** `components/place/PageDetail.tsx`, Health із сімома групами, Learning із трьома, Knowledge із трьома. Коміти `ac8baa2e`…`e5711b5c`, злито в `cc2eb0be`.
**Verification:** light Health 0.783 %, Learning 0.751 %, Knowledge 2.45 % (1.44 % без банера й статус-бару `/p/`); dark 0.612, 0.609, 1.679. Прийнято за D-14. 41/41 маршрутів `?tab=` і редиректів. tsc зелений.
**Deviations:** контрол періоду, рядки decisions, Review queue і редактор пам'яті лишились; `memory delete` немає в API; рядки пам'яті — файли, а не факти.
**Carried:** маршрут `/knowledge` без проєкту, банер `/p/`, вердикт `no effect` у Proof для незавершених вимірів.
**Blocked calls:** none
**Delegation cost:** один виконавець, один запуск.
**What would have made this cheaper:** Nothing, it was already minimal.
