# Phase 1 — Модель зрізу: чиста функція + модульні тести

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/plan-sessions-phase-filter` (створює виконавець; base — `main`)
**Depends on:** —
**Estimate:** ~1.5 год
**Covers:** SC-1, SC-2, SC-6

## Objective

Винести в чисту, тестовану функцію все рішення про те, ЯКІ сесії показує колонка плану:
впорядкування, дедуплікацію двох джерел, фазовий зріз і авто-fallback на повний список.
Жоден рендер у цій фазі не змінюється — `Plans.tsx` після неї виглядає так само, як зараз.

## Контекст у коді (прочитати перед роботою)

- `tools/swarmery/web/src/pages/Plans.tsx:1400-1475` — `planSessionOrder` і тіло
  `PlanSessions`: саме звідти переїжджають упорядкування (`ordered`, рядки 1455-1459) і
  дедуплікація linked-джерела (`linkedOnly`, рядки 1461-1472).
- `tools/swarmery/web/src/api/types.ts:169-180` — `SessionPlanGroup` (`role`, `phaseId`,
  `phaseSeq`, `phaseName`); `types.ts:278` — поле `planGroup?: SessionPlanGroup | null` на `Session`.
- `tools/swarmery/web/src/api/types.ts` — інтерфейс `LinkedSession` (`sessionUuid`,
  `linkSource`, `startedAt`, `endedAt`, `costUsd`), знайти пошуком `interface LinkedSession`.
- `tools/swarmery/internal/api/session_plan_group.go:30-88` — звідки взагалі береться
  `planGroup` (контекст, змінювати не треба).
- `tools/swarmery/web/src/lib/sessionsView.ts` + `sessionsView.test.ts` — зразок того, як у
  цьому проєкті виглядає пара «чистий модуль + його тест».

## Design

Новий файл `tools/swarmery/web/src/lib/planSessionScope.ts`:

```ts
import type { LinkedSession, Session } from '../api/types';

/** Який зріз колонки сесій плану показано. */
export type PlanSessionScope = 'phase' | 'all';

export interface PlanSessionScopeInput {
  /** Сесії, які сервер атрибутував цьому плану (?planTask=). */
  sessions: Session[];
  /** task_sessions-лінки плану. Фазової координати в них немає за побудовою. */
  linked: LinkedSession[];
  /** Фаза, чиї деталі відкриті; null, коли показано таймлайн. */
  activePhaseId: number | null;
  /** Зріз, обраний оператором вручну; null — діє автоматичне правило. */
  picked: PlanSessionScope | null;
}

export interface PlanSessionScopeResult {
  /** Сесії до рендера, у порядку плану. */
  sessions: Session[];
  /** Рядки лише-linked; у фазовому зрізі завжди порожньо. */
  linked: LinkedSession[];
  /** Зріз, що фактично діє. */
  scope: PlanSessionScope;
  /** Скільки сесій належить активній фазі; null, коли фазу не відкрито. */
  phaseCount: number | null;
  /** Усього рядків у плані (обидва джерела, після дедуплікації). */
  totalCount: number;
  /** true, коли фазовий зріз був доступний, але порожній, і UI відкотився на «всі». */
  fellBack: boolean;
}

/** Контролер сортується над фазами; фаза — за своїм seq. */
export function planSessionOrder(s: Session): number { … }

export function scopePlanSessions(input: PlanSessionScopeInput): PlanSessionScopeResult { … }
```

Правила, які реалізує `scopePlanSessions`:

1. **Порядок і дедуплікація — завжди, незалежно від зрізу.** `sessions` сортуються за
   `planSessionOrder(a) - planSessionOrder(b)` з тай-брейком `a.startedAt.localeCompare(b.startedAt)`;
   `linked` фільтруються від усього, що вже є в `sessions` за `sessionUuid`, і сортуються
   `b.startedAt.localeCompare(a.startedAt)` — дослівно як зараз у `Plans.tsx:1455-1472`.
2. **`phaseCount`** = кількість сесій, у яких `planGroup?.role === 'phase'` І
   `planGroup.phaseId === activePhaseId`. Коли `activePhaseId === null` → `phaseCount = null`.
3. **Чинний зріз:** `activePhaseId === null` → `'all'`; інакше `picked !== null` → `picked`;
   інакше `phaseCount > 0 ? 'phase' : 'all'`.
4. **У зрізі `'phase'`** повертаються лише сесії з пункту 2, `linked: []`. Контролер
   (`role === 'controller'`) і будь-який linked-рядок у фазовий зріз не потрапляють ніколи.
5. **`totalCount`** = `sessions.length + linkedOnly.length` — завжди по повному плану, а не
   по поточному зрізу (це число UI показує як «скільки сховано»).
6. **`fellBack`** = `activePhaseId !== null && picked === null && phaseCount === 0`.

Функція не має побічних ефектів, не читає час і не звертається до мережі.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: створи feat/plan-sessions-phase-filter від свіжого main (git fetch origin && git checkout -b feat/plan-sessions-phase-filter origin/main).

Прочитай спершу:
- tools/swarmery/web/src/pages/Plans.tsx рядки 1395-1475 (функція planSessionOrder і компонент PlanSessions)
- tools/swarmery/web/src/api/types.ts рядки 160-290 (SessionPlanGroup, Session.planGroup) і інтерфейс LinkedSession
- tools/swarmery/web/src/lib/sessionsView.ts та sessionsView.test.ts (зразок стилю «чистий модуль + тест»)

Завдання:
1. Створи tools/swarmery/web/src/lib/planSessionScope.ts з експортами PlanSessionScope,
   PlanSessionScopeInput, PlanSessionScopeResult, planSessionOrder, scopePlanSessions —
   рівно за контрактом і правилами 1-6 з секції Design цього документа (phase-1-scope-model.md).
   Функція чиста: без побічних ефектів, без Date.now(), без мережі.
2. Перенеси planSessionOrder з Plans.tsx у новий модуль: видали визначення з Plans.tsx і
   імпортуй його звідти з '../lib/planSessionScope'. Поведінку не змінюй — це лише переїзд.
   ВАЖЛИВО: у цій фазі PlanSessions і далі рендерить повний список; жодного фільтрування в
   рендері поки не вмикай.
3. Напиши tools/swarmery/web/src/lib/planSessionScope.test.ts (vitest, БЕЗ jsdom — це чистий
   модуль). Покрий щонайменше:
   - activePhaseId === null → scope 'all', phaseCount === null, повертаються всі сесії і всі
     дедупліковані linked-рядки;
   - фаза з двома власними сесіями (phase-run + його субагент) → scope 'phase', у результаті
     рівно ці дві сесії, linked порожній, totalCount і далі дорівнює повній кількості плану;
   - фаза з нулем власних сесій → scope 'all', fellBack === true, повний список;
   - picked === 'all' на фазі, яка МАЄ сесії → scope 'all', fellBack === false;
   - picked === 'phase' на фазі з нулем сесій → scope 'phase', порожній список (ручний вибір
     сильніший за авто-fallback);
   - сесія-контролер (planGroup.role === 'controller') і linked-рядок не потрапляють у
     фазовий зріз;
   - linked-рядок, чий sessionUuid збігається з уже наявною сесією, не дублюється у зрізі 'all';
   - порядок: контролер вище фаз, фази за seq, тай-брейк за startedAt за зростанням.

Перевірка (запусти і додай вивід у звіт):
  cd tools/swarmery/web
  npm i --no-save vitest              # якщо раннера ще немає в node_modules
  npx vitest run src/lib/planSessionScope.test.ts
  npm run build                       # включає tsc --noEmit

Зверни увагу: web/tsconfig.json виключає *.test.ts(x), тож типи в тесті перевіряє саме раннер,
а не build. Це очікувано — див. коментар у шапці src/pages/Plans.phaseRunModel.test.tsx.

Комітити ТІЛЬКИ явно перелічені шляхи (у цьому репозиторії паралельно працюють інші агенти —
ніколи git add -A):
  git add tools/swarmery/web/src/lib/planSessionScope.ts tools/swarmery/web/src/lib/planSessionScope.test.ts tools/swarmery/web/src/pages/Plans.tsx
Коміт: refactor(swarmery): extract the plan-sessions scope model into a pure module

Звіт: перелік змінених файлів, повний вивід vitest і останні рядки npm run build, а також
будь-яке місце, де реальність розійшлася з описом у цьому документі.
```

## Acceptance criteria

- [x] `tools/swarmery/web/src/lib/planSessionScope.ts` існує і експортує `PlanSessionScope`, `PlanSessionScopeInput`, `PlanSessionScopeResult`, `planSessionOrder`, `scopePlanSessions`.
- [x] `planSessionOrder` більше не визначена в `Plans.tsx`, а імпортується з нового модуля; рендер колонки поведінково не змінився.
- [x] `scopePlanSessions` повертає лише сесії з `planGroup.phaseId === activePhaseId` у зрізі `'phase'` — контролер і linked-рядки туди не потрапляють (SC-1, SC-6).
- [x] Фаза з нулем власних сесій дає `scope === 'all'` і `fellBack === true` (SC-2).
- [x] `totalCount` дорівнює повній кількості рядків плану в обох зрізах.
- [x] `npx vitest run src/lib/planSessionScope.test.ts` — усі кейси зі списку завдання зелені.
- [x] `npm run build` у `tools/swarmery/web` зелений.

## Completion Report

**Статус:** ✅ виконано (7/7 критеріїв). Гілка `swarm/plan-536`, коміти `a888017`, `86e8db9`.

### Що зроблено

- **Новий чистий модуль** `tools/swarmery/web/src/lib/planSessionScope.ts` (+105 рядків):
  `PlanSessionScope`, `PlanSessionScopeInput`, `PlanSessionScopeResult`, `planSessionOrder`,
  `scopePlanSessions` — рівно за контрактом і правилами 1–6 секції Design. Порядок і
  дедуплікація перенесені дослівно з `Plans.tsx`; фазовий зріз — строго
  `planGroup.role === 'phase' && planGroup.phaseId === activePhaseId`, тож контролер
  (`phaseId: null` за типом) і `LinkedSession` (фазового поля не має взагалі) у нього
  структурно недосяжні (SC-6 тримається конструкцією, а не домовленістю).
- **Переїзд** `planSessionOrder` з `Plans.tsx` у модуль: у `Plans.tsx` рівно `-6` рядків тіла
  функції і `+1` рядок імпорту. Рендер не змінено — `PlanSessions` і далі ітерує `ordered` /
  `linkedOnly`, як і вимагала фаза.
- **Тести** `tools/swarmery/web/src/lib/planSessionScope.test.ts` — 17 кейсів, покривають усі
  шість правил плюс вироджені входи (порожній план; план лише з linked-рядків).

### Файли й коміти

| Коміт | Що |
|---|---|
| `a888017` | `refactor(swarmery): extract the plan-sessions scope model into a pure module` — `planSessionScope.ts` (new), `planSessionScope.test.ts` (new), `Plans.tsx` (−6/+1) |
| `86e8db9` | `test(swarmery): pin plan-sessions order by relation, not sentinel; fence linked-array purity` — правки за трьома NIT-ами рев'ю |

### Перевірка

- `npx vitest run src/lib/planSessionScope.test.ts` → **17 passed (17)**, 1 file passed.
- `npm run build` (включає `tsc --noEmit`) → **зелено**, `✓ built in 319ms`.
- Регресія: `npx vitest run src/pages/Plans.phaseRunModel.test.tsx` → **13 passed (13)**.
- `npx biome check` по трьох файлах → `Checked 3 files. No fixes applied.`
- Незалежне рев'ю (`@code-reviewer`, свіжий агент, читав коміт, а не мій переказ):
  `SPEC VERDICT: PASS`, `QUALITY VERDICT: PASS_WITH_NITS`, `UNTICKABLE CRITERIA: none`.
  Три NIT-и виправлені в `86e8db9`: (1) хибний коментар у шапці тесту про `tsc --noEmit`
  (tsconfig виключає `*.test.ts`) — переписано за зразком `Plans.phaseRunModel.test.tsx`;
  (2) `planSessionOrder` перевірявся за значеннями-сентинелами — переведено на відношення
  (`toBeLessThan`), тож зміна сентинела більше не дає хибного падіння; (3) додано фенс
  немутування вхідного масиву `linked`.

### Відхилення від плану

1. **Гілка.** Док називає `feat/plan-sessions-phase-filter` від свіжого `main`; робота
   виконана в ізольованому worktree на вже створеній гілці `swarm/plan-536` — headless-ран
   не має права тягнути базову гілку чи створювати нові. Впливу на код немає.
2. **Раннер тестів.** `npm i --no-save vitest` із prompt-а заборонений умовами цього рану:
   `web/node_modules` позичений із головного чекауту симлінком, тож установка мутувала б
   спільне дерево. Натомість `node_modules` у worktree перебрано як дерево симлінків у
   головний чекаут, а `vitest`/`jsdom`/`@testing-library` встановлено в `/tmp/swm-testrunner`
   і залінковано всередину (`@testing-library` скопійовано, не залінковано — інакше React
   резолвиться у два різні realpath і рендер падає на `useRef of null`). Перевірено на
   наявному наборі: 13/13.

### DEFERRED

Немає.

### Blocked calls

none

**Постскриптум (фінальне рев'ю гілки, `1227399`).** Рев'юер усієї гілки помітив, що шапка
цього тесту й шапка тесту фази 2 стверджували протилежне про той самий раннер. Виправлено
на користь правильного: `vitest` транспілює через esbuild і типів не перевіряє взагалі, тож
типи в `*.test.ts` не перевіряє ніщо. Коду фази правка не торкається.
