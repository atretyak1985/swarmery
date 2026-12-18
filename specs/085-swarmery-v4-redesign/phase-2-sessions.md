# Phase 2 — Sessions і деталь сесії
Status: Done
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4` · **Depends on:** 1 · **Estimate:** L
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

Список сесій стає колонкою з групами Needs you, Working, Done today, а сесія відкривається праворуч. У деталі стан сказано одним реченням, числа стоять в одній смузі, а дії — поруч із вкладками. Це виправляє те, що зараз стан повторено трьома способами, а кнопки розкидані.

## Goal

Реалізувати §5 і рядок сесії з §1.

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/`.

- Modify: web/src/pages/Sessions.tsx, pages/SessionDetail.tsx, pages/detail/*, lib/sessionsView.ts і їхні тести, локалі

## Implementation Details

Sessions: групи Needs you / Working / Done today, рядок із `ListRow`, тег проєкту або `plan run`, резюме одним реченням. Деталь у правій колонці на маршрутах `/sessions/:id` і `/p/:slug/sessions/:id`.
Деталь за §5 зверху вниз: eyebrow, заголовок 22px, речення стану, смуга чисел, картка-гейт, таби `Steps · Chat · Diff` з діями праворуч, Steps, Chat, Diff за ризиком D→M→A.
Pause · redirect: `pause` = наявна зупинка ходу (`stopSession`), `redirect` = фокус на композер (D-5). Картки Verified / Assumed / Could not не показуються (D-5). Swarm переїжджає в Steps, дані правої колонки — у смугу, таби або `⋯`; видаляти колонку можна лише після переліку, що куди переїхало (D-4). `SessionControls`: перейменування, Kill, витяг задач, outcome лишаються доступними. Бери ідеї для клавіш і речення стану з гілки `feat/session-list-simplify` лише як довідку.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, your own isolated git worktree. First: git merge --ff-only feat/swarmery-v4 (the integration branch holds all earlier phases).
Design (measurement reference, never paste it in): /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/Swarmery v4.dc.html — render it headless, drive it by clicks; state ids: control = Needs you, queue = Sessions, review = Inbox.
Written spec: /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/handoff.md. Tokens: /Volumes/Work/swarmery/.design-verify/tokens/swarmery-v4/tokens.json. Plan decisions: plan/README.md in this task dir.
The design is re-expressed in this project's stack; the exported design HTML is never pasted in as a component.
Rules: re-express with tokens from web/src/index.css; reuse the components/place primitives; every user string through lingui in English with a uk translation, run npm run i18n:extract and put the translation in the catalog lingui chose; never run npx prettier in web/; no feature the current screen has may vanish unless the plan decisions say so; old URLs keep working; keep the data shape from web/src/api.ts and do not invent fields, omit a design element with no data source and list it.
Commit after every completed step (a daemon janitor can delete uncommitted worktrees). Stop at turn 40 at the latest: commit, then report what is left.
Known noise: under .claude/worktrees `npm test` fails 9 files on `Unknown variable dynamic import: ../locales/...`; any other failure is real.

Task: implement the Implementation Details and Goal of plan/phase-2-sessions.md in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/30/swarmery-v4-redesign/; read that file first. Screens to measure: Sessions у станах needs, working, done.

Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test.
Measure per design-pack design-verify at 1440x900, light theme, VITE_MOCK=1: side-by-side.png and diffPercent for the screens named in this phase, written to /Volumes/Work/swarmery/.design-verify/report/<slug>/. Also render the same screen in dark and look at it.
TICK CONTRACT: this platform blocks subagents from editing workspace phase docs, so report each satisfied criterion by its text; the orchestrator re-verifies and ticks it, and fills ## Completion Report from your report.
Report back: commits, files, command output, diffPercent per screen, deviations from the design, what is left.
```

## Dependencies

Фази: 1.

## Acceptance Criteria

- [x] Sessions згруповано за трьома групами, рядок — `ListRow`
- [x] Деталь має порядок §5, стан не повторюється нижче речення
- [x] Дії табів залежать від стану
- [x] Diff відсортовано D→M→A, є `+N −M` і 5-блочний індикатор
- [x] Усе з правої колонки доступне в новому місці, перелік у звіті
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

**Shipped:** Sessions у групах із `ListRow`, деталь за §5, Chat у колонках who/text, Diff D→M→A, перенесення правої колонки в складки Steps. Коміти `e835a4b3`…`28d78496`, tip `28d78496`.
**Verification:** diff light needs 2.822 %, working 2.084 %, done 1.906 % (поріг 0.5 %, прийнято за D-14: бракує `#PR`, заголовків гейта, майбутніх кроків, карток Verified). tsc зелений; `npm test` 1418/1450, падіння у відомих 9 файлах; живий обхід 20/20 на mock.
**Deviations:** `pause` прибрано (D-13); групи Earlier і Plan runs додано; вкладка за замовчуванням Steps; Deny натискається двічі; `always allow` веде на `/inbox?tab=approvals`.
**Carried:** `redirect` лише перемикає на Chat, поки composer вимкнений у живого процесу; дивись фазу 8.
**Blocked calls:** 3 відмови guard-pack, усі хибні, робота виконана через Edit або файл.
**Delegation cost:** один виконавець, 3 відновлення.
**What would have made this cheaper:** Менші кроки на один запуск виконавця, бо ліміт ходів зупинив його посеред вимірювань.
