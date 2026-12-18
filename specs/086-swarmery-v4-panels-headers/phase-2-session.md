# Phase 2 — Хідер сесії, рейл, Chat першим
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** worktree-гілка виконавця · **Depends on:** 1 · **Estimate:** L
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

Деталі сесії були розкидані по згортках під стрічкою, а стан, числа і таби не читались як одна шапка. Після цієї фази хідер сесії стає цілісною смугою з табами, а поруч із розмовою стоїть рейл: хто працює, з чим пов'язано, який акаунт, що зачеплено. Сесія відкривається на Chat.

## Goal

Реалізувати хідер сесії (`background:bg`, нижня лінія, `padding:18px 28px 0`, таби всередині, `margin-top:18px`), тіло `padding:4px 28px 0`, `max-width:1240px`, рейл (`railFlex`, `railGap`, `padding-top:10px`, sticky), порядок табів Chat · Steps · Diff.

## Files to Create / Files to Modify

Відносно `tools/swarmery/web/src`: нові `lib/sessionRail.ts`, `lib/sessionRail.test.ts`, `pages/detail/SessionRail.tsx`, `pages/detail/SessionRail.test.tsx`; `index.css`, `pages/detail/SessionPane.tsx`, `pages/detail/DetailRail.tsx`, `pages/detail/HandoffCard.tsx`, `pages/detail/HandoffCard.test.tsx`, `pages/detail/SessionPane.conflict.test.tsx`, `pages/Sessions.test.tsx`, клієнт lessons у `api/`, `locales/{en,uk}/*.po`.

## Implementation Details

1. `lib/sessionRail.ts`, чисті функції: `swarmRows` (головна модель, `subagent_start/stop`), `linkedRows` (`planGroup`, `taskExternalId`, без PR), `touchedAreas` (`fileChanges`, відрізати `cwd`, перші два сегменти, до 4 рядків).
2. `SessionRail`: handoff, swarm, linked, account, touches, lessons; порожні стани `no plan`, `nothing touched yet`, `none matched`; кнопка згортання, згорнутий вигляд з `⇢` і вертикальним `context`.
3. `--color-violet`: темний `#C58BE0`, світлий `#7B4FA3`, для крапки lessons.
4. `account`: `accountLabel`, вікно з `useUsage`, `heavy` при вартості понад $20.
5. `HandoffCard` переїжджає в рейл, `#handoff` розгортає згорнутий рейл.
6. `parseTab`: типово `chat`; `setTab('chat')` очищає параметр; `?tab=timeline|steps` → Steps.
7. Композер лишається sticky в основній колонці.

## Copy-paste Agent Prompt

```text
Реалізуй цю фазу в своєму worktree поверх фази 1. Прочитай README плану і цей документ. Джерело .design-verify/source/swarmery-v4-4/ у /Volumes/Work/swarmery, токени .design-verify/tokens/swarmery-v4-4/tokens.json.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build.
Форматер biome, ніколи npx prettier. Після зміни рядків: npm run i18n:extract.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Dependencies

Фаза 1.

## Acceptance Criteria

- [x] Хідер сесії є однією смугою з табами і лінією на всю ширину, блоки в порядку дизайну
- [x] Сесія без `?tab` відкривається на Chat, старі посилання `?tab=timeline|diffs|swarm` працюють
- [x] Рейл показує шість блоків лише з реальних даних, згортається кнопкою і `\`, на вузькому екрані стає під розмовою
- [x] Перехід на `#handoff` при згорнутому рейлі відкриває brief
- [x] Sticky-композер і автоскрол Chat працюють поруч із рейлом
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build` зелені

## Risks

- `panelRef` лишається єдиним скролером: `scrollToDiffGroup` і автоскрол Chat залежать від нього.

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

**Shipped:** хідер сесії однією смугою з табами, рейл із шести блоків, згортання рейлу, Chat першим і типовим, handoff у рейлі. Без коміту, у worktree виконавця.
**Verification:** tsc 0, lint 494 файли без зауважень, `npm test` 1646/1646, build зелений, повторено оркестратором. Поведінка 34/34 на mock. Геометрія смуги збігається з дизайном у working і done; у needs смуга нижча на 48.3px, бо гейт не має абзацу why. Diff кадру 0.58–2.55 %, вище порога 0.5 % у всіх станах; причини названі в звіті виконавця (дані, D-13, `CommandInput`), прийнято за v4 D-14.
**Deviations:** `--color-violet` не додано: наявний `--color-purple` має ті самі значення. Рядок account показує `accountKey`. Обмеження: 5 субагентів і 3 уроки. Кінець Chat рахується за підвалом розмови.
**Blocked calls:** none
**Deferred:** живий демон, реальний збіг уроків за областю, клік `CacheColdBadge` end to end, таби Steps і Diff без діфа.
