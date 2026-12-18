# Phase 8 — Підсумкова перевірка
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4` · **Depends on:** 2, 3, 4, 5, 6, 7 · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** medium

## In plain words

Перед завершенням усі екрани порівнюються з дизайном, а всі перевірки проєкту проганяються одним заходом. Перевіряється і те, що не видно на скріншоті: темна тема, українська локаль, старі URL, вузький екран. Без цього «новий дизайн» лишився б враженням.

## Goal

Виміряти всі місця, прогнати збірку й тести, закрити план.

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/`.

- Лише виправлення дефектів, знайдених перевіркою; звіти в `.design-verify/report/`

## Implementation Details

Спершу закрити перенесені дефекти: (1) System: розділ Overview згорнутий за замовчуванням; (2) `body` 13px (D-12); (3) `Plans` і `Knowledge` у режимі All projects не ведуть у NOT FOUND: додати fleet-маршрут `/knowledge`, перевірити `/plans`; (4) `?item=` у Needs you, рядки Today відкривають точне рішення; (5) банер `/p/` не зсуває рамку, коли не несе попередження; (6) `redirect` не показується, коли композер вимкнений і немає link-каналу; (7) `/approvals/manage` у рамці; (8) Proof не показує `no effect` для незавершеного виміру, а показує `gathering`.

Для кожного місця `side-by-side.png` і `diffPercent`, причини розбіжностей названі окремо. Обхід браузером у dark, uk, 800px; старі URL з `main.tsx`; прогін `make build`, `make test`, `npm run lint`, `npx tsc --noEmit`, `npm test` у копії поза `.claude/`.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, your own isolated git worktree. First: git merge --ff-only feat/swarmery-v4 (the integration branch holds all earlier phases).
Design (measurement reference, never paste it in): /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/Swarmery v4.dc.html — render it headless, drive it by clicks; state ids: control = Needs you, queue = Sessions, review = Inbox.
Written spec: /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/handoff.md. Tokens: /Volumes/Work/swarmery/.design-verify/tokens/swarmery-v4/tokens.json. Plan decisions: plan/README.md in this task dir.
The design is re-expressed in this project's stack; the exported design HTML is never pasted in as a component.
Rules: re-express with tokens from web/src/index.css; reuse the components/place primitives; every user string through lingui in English with a uk translation, run npm run i18n:extract and put the translation in the catalog lingui chose; never run npx prettier in web/; no feature the current screen has may vanish unless the plan decisions say so; old URLs keep working; keep the data shape from web/src/api.ts and do not invent fields, omit a design element with no data source and list it.
Commit after every completed step (a daemon janitor can delete uncommitted worktrees). Stop at turn 40 at the latest: commit, then report what is left.
Known noise: under .claude/worktrees `npm test` fails 9 files on `Unknown variable dynamic import: ../locales/...`; any other failure is real.

Task: implement the Implementation Details and Goal of plan/phase-8-quality-gate.md in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/30/swarmery-v4-redesign/; read that file first. Screens to measure: усі місця.

Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test.
Measure per design-pack design-verify at 1440x900, light theme, VITE_MOCK=1: side-by-side.png and diffPercent for the screens named in this phase, written to /Volumes/Work/swarmery/.design-verify/report/<slug>/. Also render the same screen in dark and look at it.
TICK CONTRACT: this platform blocks subagents from editing workspace phase docs, so report each satisfied criterion by its text; the orchestrator re-verifies and ticks it, and fills ## Completion Report from your report.
Report back: commits, files, command output, diffPercent per screen, deviations from the design, what is left.
```

## Dependencies

Фази: 2, 3, 4, 5, 6, 7.

## Acceptance Criteria

- [x] Для кожного місця є `side-by-side.png` і `diffPercent` з поясненням розбіжностей
- [x] `make build` і `make test` зелені
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test` зелені поза `.claude/`
- [x] Обхід у dark, uk і 800px виконано, старі URL працюють
- [x] [LAND] PR злито в main
- [x] [MANUAL] оператор переглянув порівняння і прийняв результат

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

**Shipped:** вісім перенесених виправлень, три дефекти з перевірки, ліниве завантаження місць, захист клавіш Needs you від подвійної відповіді, множини через lingui. Коміти `83b97772`…`f7e2b9f6`, `1eb5b00a`, `419ffaf4`, `de5a29c1`.
**Verification на `de5a29c1`:** `make build` 0; `make test` 0, 120 пакетів; lint 0; tsc 0; `npm test` 1577/1577; `npm run build` 0; scan-flavor чистий; scripts/tests 52/52.
**Diff:** 18 станів у двох темах, таблиця в `plan/SUMMARY.md`. 4 стани нижче 0.5 % у light, 5 у dark, решта за D-14. `SUMMARY.md` описує причини.
**Bundle:** перше завантаження JS 262.5 → 188.2 KB gz, CSS 17.7 KB, каталоги близько 80 KB не враховані.
**Deviations:** `/plans` і `/knowledge` у режимі All projects редиректять на проєкт; `Approvals` шукає лише в заголовку й описі.
**Blocked calls:** 1 хибна відмова guard-pack.
**Delegation cost:** один виконавець на перевірку, один на фінальні правки, кілька відновлень через ліміт ходів.
**What would have made this cheaper:** Розвести виправлення й вимірювання на два запуски, бо один не вмістив обидва.
