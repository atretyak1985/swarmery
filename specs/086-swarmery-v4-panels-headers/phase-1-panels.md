# Phase 1 — Згортання сайдбару і списку
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** worktree-гілка виконавця · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

Сайдбар і список займають місце навіть тоді, коли оператор читає одну сесію. Після цієї фази обидві колонки згортаються кнопкою або клавішею, і стан зберігається між відкриттями. Лічильники лишаються видимими.

## Goal

Реалізувати згортання за `changes-from-v4-2.diff`: сайдбар 196→52px, список до смуги 34px, клавіші `[`, `]`, `\`, збереження в `swarmery.v4.panels`, перехід 0.18s `cubic-bezier(0.22,1,0.36,1)`.

## Files to Create / Files to Modify

Відносно `tools/swarmery/web/src`: новий `lib/panels.ts`, `lib/panels.test.ts`; `lib/useGlobalKeys.ts`, `lib/useGlobalKeys.test.tsx`, `components/Sidebar.tsx`, `components/Sidebar.test.tsx`, `workspace/ProjectSwitcher.tsx`, `components/place/ListPane.tsx`, `components/place/PlaceLayout.tsx`, `components/place/place.test.tsx`, `pages/today/EventFeed.tsx`, `pages/today/Today.tsx`, `locales/{en,uk}/*.po`.

## Implementation Details

1. `lib/panels.ts`: зовнішнє сховище з `useSyncExternalStore`, поля `nav`, `list`, `rail`.
2. `useGlobalKeys`: обробники `onPanelNav`, `onPanelList`, `onPanelRail`; `Sidebar` їх реєструє.
3. `Sidebar`: `52px`, `s`, кнопка `◂/▸` з `aria-label`, приховані підписи, `LanguageToggle`, тема, `Improve`, `HealthFooter`, рядки з `aria-label` і підказкою, бейдж на куті гліфа (D-4).
4. `ProjectSwitcher`: проп `compact`, лише крапка; меню лишається робочим.
5. `ListPane`: кнопка `◂` у рядку заголовка, підрядок окремо з `margin-top:-2px`, смуга з `▸`, вертикальною назвою і бейджем, футер `[ ] \ panels` замість `t theme`.
6. `PlaceLayout`: колонка 34px у згорнутому стані лише від `desk`, перехід з `motion-reduce:transition-none`.

## Copy-paste Agent Prompt

```text
Реалізуй цю фазу в своєму worktree. Прочитай README плану і цей документ. Джерело .design-verify/source/swarmery-v4-4/ у /Volumes/Work/swarmery, токени .design-verify/tokens/swarmery-v4-4/tokens.json.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build.
Форматер biome, ніколи npx prettier. Після зміни рядків: npm run i18n:extract.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Dependencies

Немає.

## Acceptance Criteria

- [x] Сайдбар згортається кнопкою і `[` до 52px, бейдж Needs you видимий, кожен рядок має доступну назву
- [x] Список згортається кнопкою і `]` до 34px, `j/k` працюють, нескінченний скрол Sessions працює після розгортання
- [x] Стан панелей переживає перезавантаження, а заблокований localStorage нічого не ламає
- [x] Нижче 900px згорнутий стан не ховає список
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build` зелені

## Risks

- `ListPane` спільний для всіх місць: перевірити Today, де список обгорнуто в `desk:contents`.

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

## Completion Report

**Shipped:** згортання сайдбару до 52px і списку до 34px, клавіші `[ ] \`, збереження в `swarmery.v4.panels`, футер `[ ] \ panels`. 12 файлів, без коміту, у worktree виконавця.
**Verification:** tsc 0, lint 490 файлів без зауважень, `npm test` 1608/1608, build зелений, повторено оркестратором. Поведінка 45/45 на mock. Diff усього кадру 2.18–3.23 %, сайдбар і список до 1.26 %; надлишок у деталі, це фази 2–3.
**Deviations:** бейдж на куті гліфа (D-4); `lib/panels.ts` також тримає бейдж активного місця для смуги списку; `NewProjectButton` прихована у згорнутому сайдбарі. `EventFeed.tsx` і `Today.tsx` змін не потребували.
**Blocked calls:** none
**Deferred:** живий демон і реальні дані не перевірялись; клавіші `[ ] \` не спрацьовують в українській розкладці, як і наявні `j/k/t/e/x`.
