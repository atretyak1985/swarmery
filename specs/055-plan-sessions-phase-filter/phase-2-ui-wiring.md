# Phase 2 — Вмикання в UI: перемикач у шапці, позначка нуля, тест компонента

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/plan-sessions-phase-filter` (та сама, що у фазі 1)
**Depends on:** Phase 1
**Estimate:** ~2.5 год
**Covers:** SC-3, SC-4, SC-5, SC-7

## Objective

Підключити `scopePlanSessions` до рендера колонки: відкриття фази звужує список, шапка
колонки стає перемикачем «`#N (k)` / `all (n)`», а ручний вибір оператора переживає перехід
між фазами і не збивається живими оновленнями.

## Контекст у коді (прочитати перед роботою)

- `tools/swarmery/web/src/lib/planSessionScope.ts` — контракт із фази 1 (`scopePlanSessions`,
  `PlanSessionScopeResult`).
- `tools/swarmery/web/src/pages/Plans.tsx:1416-1570` — `PlanSessions`: шапка колонки
  (рядки 1477-1481), гілки станів (1483-1488), рендер `ordered` (1489-1528) і `linkedOnly`
  (1529-1556).
- `tools/swarmery/web/src/pages/Plans.tsx:1368-1371` — місце виклику `PlanSessions` з
  `activePhaseId`.
- `tools/swarmery/web/src/pages/Plans.tsx:1429-1447` — `runFingerprint` і рефетч сесій: зріз,
  обраний вручну, не має скидатися, коли завершений ран підмінить масив (ризик R4).
- `tools/swarmery/web/src/pages/Plans.tsx:770-775` — ідіома «стан, прив'язаний до taskId»
  (`runMsg`), яку тут повторюємо для вибору зрізу.
- `tools/swarmery/web/src/pages/Plans.tsx:1620-1626` — рядок фази має
  `role="button"` і `aria-label="open Phase <seq> — <name> details"`; `Plans.tsx:1869-1880` —
  кнопка «← all phases». Це точки входу для тесту компонента.
- `tools/swarmery/web/src/pages/Plans.phaseRunModel.test.tsx:1-160` — зразок тесту сторінки:
  моки `ProjectContext`/`ws`/`markdown`, stub `fetch`, фабрики `phase()`/`epic()`.

## Design

### 1. Стан вибору, прив'язаний до плану

Усередині `PlanSessions`:

```ts
// Ручний вибір зрізу живе разом із планом, якому належить: [taskId, scope].
// Прив'язка до taskId (та сама ідіома, що в runMsg, Plans.tsx:772) означає, що
// вибір не може протекти на інший план і не потребує ефекту-скидання — тож
// рефетч на runFingerprint його не збиває.
const [picked, setPicked] = useState<{ taskId: number; scope: PlanSessionScope } | null>(null);
const pickedScope = picked !== null && picked.taskId === epic.taskId ? picked.scope : null;
```

### 2. Виклик моделі

```ts
const view = useMemo(
  () =>
    scopePlanSessions({
      sessions: sessions ?? [],
      linked: epic.linkedSessions,
      activePhaseId,
      picked: pickedScope,
    }),
  [sessions, epic.linkedSessions, activePhaseId, pickedScope],
);
```

Далі рендер ітерує `view.sessions` і `view.linked` замість наявних `ordered` / `linkedOnly`
(обидва `useMemo` з `Plans.tsx:1455-1472` видаляються — їхню роботу тепер робить модель).

### 3. Шапка колонки

Замість голого числа (`Plans.tsx:1479-1480`):

```tsx
<div className="mb-2 flex items-baseline justify-between gap-2">
  <span className="font-mono text-[10.5px] uppercase tracking-wide text-ink-dim">sessions</span>
  {sessions !== null &&
    (view.phaseCount === null ? (
      <span className="font-mono text-[10px] text-ink-faint">{view.totalCount}</span>
    ) : (
      <button
        type="button"
        aria-label="session scope"
        data-tip={
          view.scope === 'phase'
            ? 'showing this phase only — click for every session of the plan'
            : view.fellBack
              ? 'this phase has no sessions of its own — showing the whole plan'
              : 'showing every session of the plan — click to narrow to this phase'
        }
        onClick={() =>
          setPicked({
            taskId: epic.taskId,
            scope: view.scope === 'phase' ? 'all' : 'phase',
          })
        }
        className="font-mono text-[10px] text-ink-faint transition-colors hover:text-ink"
      >
        <span className={view.scope === 'phase' ? 'text-ink' : undefined}>
          #{activePhaseSeq} ({view.phaseCount})
        </span>
        <span className="px-1">/</span>
        <span className={view.scope === 'all' ? 'text-ink' : undefined}>
          all ({view.totalCount})
        </span>
      </button>
    ))}
</div>
```

`activePhaseSeq` — `seq` активної фази для людського лейбла; беремо з
`epic.phases.find((p) => p.id === activePhaseId)?.seq`. Обидва числа присутні завжди, поки
фазу відкрито (SC-7), а `#N (0)` із приглушеним боком — і є видимою позначкою авто-fallback
(SC-2).

### 4. Порожні стани

Гілка `total === 0` (`Plans.tsx:1487`) розпадається на дві:

- `view.scope === 'phase' && view.sessions.length === 0` → `<Empty>no sessions for this phase</Empty>`
  (досяжне лише при ручному виборі `phase`, бо авто-правило в цьому випадку віддає `'all'`);
- `view.totalCount === 0` → наявний текст `no sessions ran this plan`.

### 5. Підсвічування рядка

`selected` (`Plans.tsx:1493`) лишається як є: у зрізі `'all'` воно й далі позначає сесії
відкритої фази, і це саме та поведінка, заради якої проп додавали.

### 6. Закриття деталей

Окремого коду не потребує: `onCloseDetail` знімає `detail`, тож `activePhaseId` стає `null`,
`phaseCount === null`, і модель віддає `'all'` (SC-5). Ручний `picked` при цьому лишається
записаним, але не впливає — правило 3 з фази 1 перевіряє `activePhaseId` першим.

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: feat/plan-sessions-phase-filter (вона вже існує після фази 1; git checkout feat/plan-sessions-phase-filter)

Прочитай спершу:
- tools/swarmery/web/src/lib/planSessionScope.ts (контракт scopePlanSessions із фази 1)
- tools/swarmery/web/src/pages/Plans.tsx рядки 1360-1570 (виклик PlanSessions і весь компонент)
- tools/swarmery/web/src/pages/Plans.tsx рядки 1600-1640 (рядок фази: role="button",
  aria-label "open Phase <seq> — <name> details") і рядки 1869-1880 (кнопка «← all phases»)
- tools/swarmery/web/src/pages/Plans.phaseRunModel.test.tsx повністю (зразок тесту сторінки)

Завдання (секція Design у phase-2-ui-wiring.md містить готові фрагменти — тримайся їх):
1. У PlanSessions додай стан ручного вибору зрізу, прив'язаний до epic.taskId
   ({ taskId, scope } | null), і похідний pickedScope. Ефекту-скидання НЕ додавай — прив'язка
   до taskId робить його непотрібним.
2. Заміни useMemo-и ordered і linkedOnly на один виклик scopePlanSessions у useMemo; рендер
   ітеруй по view.sessions і view.linked. Видали осиротілі ordered/linkedOnly/total.
3. Переклади шапку колонки на перемикач за фрагментом із Design: aria-label="session scope",
   два числа «#<seq> (k) / all (n)», активний бік — text-ink, неактивний — text-ink-faint,
   плюс data-tip за трьома випадками (phase / fellBack / all). Коли фазу не відкрито
   (view.phaseCount === null) — лишається голе число, як зараз.
4. Розділи порожній стан на два: «no sessions for this phase» у фазовому зрізі і наявне
   «no sessions ran this plan», коли план не має сесій узагалі.
5. Напиши tools/swarmery/web/src/pages/Plans.sessionScope.test.tsx у стилі
   Plans.phaseRunModel.test.tsx (@vitest-environment jsdom; моки ../workspace/ProjectContext,
   ../lib/ws, ../lib/markdown; stub fetch для /api/epics? і /api/sessions?). Стаб /api/sessions
   має повертати { sessions: [...], nextCursor: null } з сесіями, що мають planGroup: дві для
   фази #1, одну role:'controller', плюс linkedSessions в епіку. Покрий:
   - на таймлайні (деталі не відкриті) видно всі рядки плану і голе число без перемикача;
   - клік по рядку фази #1 (getByRole('button', { name: /open Phase 1/ })) лишає лише дві її
     сесії, а перемикач показує «#1 (2)» і «all (N)»;
   - клік по перемикачу (getByLabelText('session scope')) повертає повний список;
   - вибір «all» переживає перехід на іншу фазу: після «← all phases» + відкриття фази #2
     список і далі повний (SC-4);
   - відкриття фази #2, яка не має власних сесій, само показує повний список і «#2 (0)» (SC-2);
   - контролер і linked-рядки відсутні у фазовому зрізі (SC-6).
   Якщо якийсь селектор виявиться крихким — виправ розмітку продукту (додай стабільний
   aria-label), а не підганяй тест під випадковий текст.

Перевірка (запусти і додай вивід у звіт):
  cd tools/swarmery/web
  npm i --no-save vitest jsdom @testing-library/react @testing-library/dom   # якщо ще немає
  npx vitest run src/lib/planSessionScope.test.ts src/pages/Plans.sessionScope.test.tsx
  npm run build
  cd .. && make build     # перевіряє, що go:embed із новим бандлом збирається

Візуальна перевірка (якщо демон доступний): make dev, відкрий http://localhost:7777/p/swarmery/plans,
візьми план із кількома сесіями, відкрий фазу з ранами і фазу без них, перемкни зріз в обидва боки.
Опиши, що побачив, у звіті.

Комітити ТІЛЬКИ явно перелічені шляхи (у репозиторії паралельно працюють інші агенти —
ніколи git add -A):
  git add tools/swarmery/web/src/pages/Plans.tsx tools/swarmery/web/src/pages/Plans.sessionScope.test.tsx
Коміт: feat(swarmery): scope the plan sessions column to the open phase

Звіт: змінені файли, повний вивід vitest, останні рядки npm run build і make build, результат
візуальної перевірки, будь-які розбіжності з цим документом.
```

## Acceptance criteria

- [x] Відкриття деталей фази, яка має власні сесії, лишає в колонці лише їх; підтверджено тестом (SC-1 у рендері).
- [x] Шапка колонки показує `#<seq> (k) / all (n)` і кліком перемикає зріз; обидва числа видно завжди, поки фазу відкрито (SC-3, SC-7).
- [x] Фаза без власних сесій сама показує повний список із приглушеним `#<seq> (0)` (SC-2).
- [x] Вибір «all» переживає перехід на іншу фазу того самого плану і не скидається рефетчем на `runFingerprint` (SC-4).
- [x] Кнопка «← all phases» повертає повний список (SC-5).
- [x] Контролер plan-run і рядки `linked`/`inferred` не з'являються у фазовому зрізі (SC-6).
- [x] `npx vitest run src/lib/planSessionScope.test.ts src/pages/Plans.sessionScope.test.tsx` — зелено.
- [x] `npm run build` у `web/` і `make build` у `tools/swarmery` — зелені.
- [x] `git diff --stat origin/main` не містить файлів поза `tools/swarmery/web/src/`.

## Completion Report

**Статус:** ✅ виконано (9/9 критеріїв). Гілка `swarm/plan-536`, коміти `b1d7326`, `93f3e51`.

### Що зроблено

- **`PlanSessions` став рендером.** Обидва `useMemo` (`ordered`, `linkedOnly`) і похідне
  `total` видалені; замість них один виклик `scopePlanSessions` із фази 1. Рендер ітерує
  `view.sessions` / `view.linked`; підсвічування рядка (`selected`) не змінено.
- **Вибір зрізу прив'язаний до плану:** `useState<{ taskId; scope } | null>` + похідне
  `pickedScope` з перевіркою `picked.taskId === epic.taskId`. Ефекту-скидання немає й не
  потрібно: `PlanSessions` не перемонтовується (жодного `key`), а єдиний ефект компонента
  чіпає лише `sessions`/`err` — тому рефетч на `runFingerprint` вибір не збиває (R4).
- **Шапка — перемикач** `#<seq> (k) / all (n)`: обидва числа на екрані, поки фазу відкрито
  (SC-7); `#N (0)` — видима позначка авто-fallback (SC-2); три різні `data-tip`.
- **Порожні стани розділені:** `no sessions ran this plan` (план без сесій узагалі) і
  `no sessions for this phase` (досяжне лише через свідомий вибір `phase`).
- **Тест компонента** `Plans.sessionScope.test.tsx` — 11 кейсів на трьох планах-фікстурах
  (план із сесіями, другий план зі своєю фазовою сесією, план, який ніколи не запускався).

### Файли й коміти

| Коміт | Що |
|---|---|
| `b1d7326` | `feat(swarmery): scope the plan sessions column to the open phase` — `Plans.tsx` (перемикач, зріз, порожні стани), `Plans.sessionScope.test.tsx` (new) |
| `93f3e51` | `a11y(swarmery): announce the plan-sessions scope toggle state; cover the cross-plan pick` — правки за рев'ю |

### Перевірка

- `npx vitest run src/lib/planSessionScope.test.ts src/pages/Plans.sessionScope.test.tsx src/pages/Plans.phaseRunModel.test.tsx`
  → **41 passed (41)**, 3 files passed (17 модульних + 11 нових компонентних + 13 наявних).
- `npm run build` у `web/` (включає `tsc --noEmit`) → **зелено**.
- `make build` у `tools/swarmery` → **зелено**: `go build … -o swarmery ./cmd/swarmery`,
  версія `swarmery-v0.2.0-544-gb1d7326`. go:embed із новим бандлом збирається.
- `npx biome check` по обох файлах → `No fixes applied`.
- `git diff --name-only 00c372f` → рівно 4 файли, усі в `tools/swarmery/web/src/`.
- **Мутаційна перевірка** (двічі, з відкотом): `pickedScope → null` валить 3 тести;
  `pickedScope → picked?.scope ?? null` (без ключа taskId) валить тест переходу між планами.
  Тобто центральне твердження фази не проходить вакуумно.
- Незалежне рев'ю (`@code-reviewer`, свіжий агент): `SPEC VERDICT: PASS`,
  `QUALITY VERDICT: PASS_WITH_NITS`, `UNTICKABLE CRITERIA: none`. Рев'юер окремо перевірив
  R4 за фактичним потоком React-стану (не за коментарем) і підтвердив: перемонтування немає,
  ключ `taskId` є несучим.

### Правки за рев'ю (`93f3e51`)

1. **IMPORTANT, доступність.** Статичний `aria-label="session scope"` підмінював собою
   видимий текст, тож для скрінрідера обидва числа зникали, а клік нічого не оголошував.
   Тепер `aria-pressed={view.scope === 'phase'}` плюс лейбл зі станом
   (`session scope: phase 1 only, 2 of 5 sessions` / `session scope: all 5 sessions of the plan`).
   Префікс `session scope:` стабільний — селектори тестів тримаються за нього.
2. Активний бік перемикача більше не позначається лише кольором — додано пунктирне
   підкреслення (виживає монохром / high contrast).
3. Підказка у стані `fellBack` дістала пропущене «click to narrow anyway».
4. План із нулем сесій більше не показує мертвий перемикач `#N (0) / all (0)` — лишається
   голе число.
5. Закриті три прогалини покриття, які рев'юер знайшов: перехід між планами (ключ `taskId`),
   гілка `totalCount === 0` з відкритою фазою, усі три `data-tip` + `aria-pressed`.
6. Виправлено успадкований хибний коментар у шапці тесту («раннер перевіряє типи» — ні,
   vitest транспілює через esbuild без перевірки типів).

### Відхилення від плану

1. **Гілка** — `swarm/plan-536` замість `feat/plan-sessions-phase-filter` (headless-ран не
   створює гілок від `origin/main`); те саме відхилення, що у фазі 1.
2. **`aria-label` перемикача** — у Design-фрагменті він статичний (`"session scope"`); за
   результатом рев'ю зроблений динамічним зі станом. Це посилення SC-7, а не відступ від нього.
3. **`make build` переписує `package-lock.json`** (рядок 27 Makefile робить `npm install`, і
   локальна версія npm вирізає поля `libc`). Ці 30 рядків відкочені й у коміти не потрапили —
   зміни фази лишаються рівно в `tools/swarmery/web/src/`.

### DEFERRED

- **Візуальна перевірка в `make dev`** (пункт «Візуальна перевірка» з agent prompt). Це ручна
  нога: інтерактивний демон на `localhost:7777` + браузер, чого headless-ран без оператора
  зробити не може. Що перевірити вручну: відкрити `/p/swarmery/plans`, узяти план із кількома
  сесіями, відкрити фазу з ранами (колонка має звузитись, перемикач `#N (k) / all (n)`),
  відкрити фазу без ранів (повний список + приглушене `#N (0)`), перемкнути зріз в обидва
  боки, повернутися кнопкою «← all phases». Поведінкову частину кожного з цих кроків уже
  покрито тестом компонента — ручна перевірка лишається про вигляд і верстку.

### Blocked calls

- `npm i --no-save vitest …` — не виконувалось навмисно (умови рану забороняють package-install:
  `web/node_modules` позичений із головного чекауту). Обхід описано у фазі 1; головний чекаут
  перевірено — не мутований (`git status` там чистий, 136 пакетів + 19 бінарників на місці).
- `make build` двічі знищував залінковані `jsdom`/`@testing-library` (його `npm install`
  перебудовує `node_modules`). Обхід: перелінкувати після кожного `make build` і перезапустити
  набір — зроблено, 41/41 зелено вже після фінального `make build`.

**Постскриптум (фінальне рев'ю гілки, `1227399`).** `SHIP: YES`, `SC COVERAGE`: SC-1…SC-7 усі
HELD із посиланням на код і тест. Один NIT виправлено: перемикач зрізу не мав кільця фокуса
за конвенцією сторінки (`focus-visible:outline-brand`, яку решта кнопок `Plans.tsx` має) —
для контролу 10px це помітно. Свідомо НЕ змінено: (а) `activePhaseSeq ?? '?'` технічно
недосяжне, бо `detail.phase` завжди з `epic.phases`, — лишено як дешевий захист;
(б) ручний вибір «all» не стирається при поверненні на той самий план пізніше в сесії —
це пам'ять, а не витік: SC-4 вимагає лише, щоб вибір не переносився на ІНШИЙ план;
(в) у фазовому зрізі всі рядки підсвічені як `selected` (Design §5) — наслідок звуження,
а не дефект.
