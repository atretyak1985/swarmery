# Phase 4 — Команда `/design-implement` + агент `@design-implementer`

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/design-pack` |
| **Depends on** | Phase 3 (скіли, на які посилаються обидва файли) |
| **Estimate** | ~1 день |

## Objective

Дати паку стабільну точку входу і виконавця: тонку команду, яка лише розбирає аргументи, і агента, який виконує фази 5–6 в ізольованому контексті **у чітко окреслених межах** — так, щоб найдешевший спосіб «покращити» дифф (правка глобальних токенів) став структурно неможливим, а не просто засудженим у довіднику.

## Design

### 4.1 `plugins/design-pack/commands/design-implement.md`

Роль — рівно як у `plugins/jira-pack/commands/jira-fix.md` (95 рядків, «thin proxy»): розбір `$ARGUMENTS`, валідація **форми**, передача керування. Жодної логіки прогону.

Frontmatter:

```yaml
---
description: Thin entry point for `/design-implement <export-path|url> [--route <path>] [--viewport WxH] [--from-screenshots] [--dry-run]` — parses and validates the argument shape only, then hands control to the design-implement skill. No run logic lives here.
allowed-tools:
  - Bash
---
```

Аргументи:

| Аргумент | Форма | Валідація в команді |
|---|---|---|
| `<export-path\|url>` | шлях до `.html`/`.zip`/каталогу, або URL | шлях існує / URL синтаксично валідний; порожній аргумент → показати usage і зупинитись |
| `--route <path>` | шлях роуту застосунку, напр. `/checkout` | починається з `/` |
| `--viewport <WxH>` | напр. `1440x900` | збіг із `^\d{3,5}x\d{3,5}$` |
| `--from-screenshots` | прапорець | несумісний із `.html`/`.zip` входом → помилка з поясненням |
| `--dry-run` | прапорець | доводить прогін до плану фази 4 і зупиняється, не викликаючи агента |

Тіло документа копіює структуру `jira-fix.md`: Usage → приклади → «Що ця команда робить і чого не робить» (thin proxy, уся логіка у скілі `design-implement`) → «Чому команда існує при наявності агента» (стабільний вхід для інтерактивної сесії **і** для headless-прогону з `ai-prompt` рутини — те саме обґрунтування, що в `jira-fix.md:20-24`) → передача керування.

Важливе уточнення в тілі: `--dry-run` тут означає «зупинитись на плані», а не «нічого не читати» — фази 1–3 виконуються, бо саме вони дають план.

### 4.2 `plugins/design-pack/agents/design-implementer.md`

Frontmatter (перевіряється CI: `name:` і `description:` у перших 15 рядках, файл починається з `---`):

```yaml
---
name: design-implementer
description: Execute the approved implementation of a design handoff — re-express the design in the project's own stack, then measure the result against the design with a pixel diff and iterate within the approved file set. Invoked only after the operator approved a Phase 4 plan; stops and returns the decision on any change outside that set.
---
```

**Вхід (агент відмовляється працювати без будь-якого з пунктів):**
шлях до `tokens.json` фази 2; шлях до HTML-експорту; цільовий роут; viewport авторингу; **затверджений список файлів**; блок `design` цілком; поточний режим (`normal` / `degraded: screenshots`).

**Контракт автономії — межа blast radius** (assumption плану, див. README):

*Дозволено без запитань:*
- створювати й правити файли з **затвердженого списку** (цільовий роут і нові компоненти, названі у плані фази 4);
- правити локальні для екрана стилі й arbitrary values;
- ітерувати «дифф → правка → дифф» у межах `design.budget.maxIterations` і `design.budget.maxFiles`;
- запускати `design.verify.lint`, `design.verify.typecheck`, скрипти пака, `design.devCommand`.

*Негайний стоп без внесення зміни* (STOP-тригери):
1. виправлення вимагає правки `design.tokensFile` (додати/змінити токен);
2. потрібне підключення або зміна шрифту;
3. потрібна правка існуючого компонента, який використовується поза цільовим роутом (перевірка — grep імпортів по `design.routesRoot` і `design.componentsRoot`);
4. потрібен файл, якого немає в затвердженому списку;
5. потрібна нова залежність або зміна конфігу збірки;
6. вичерпано `maxIterations` або `maxFiles`;
7. `diffPercent` не покращився між двома послідовними ітераціями (означає, що причина не там, де агент шукає);
8. режим `degraded: screenshots` і оператор просить підтвердити піксельний збіг — агент не має права його підтверджувати.

Форма стопу (агент повертає це і **не робить** зміну):

```
STOPPED — <номер і назва тригера>
Що потрібно змінити: <файл + конкретна зміна>
Навіщо: <який регіон діфу це виправляє, з посиланням на report.json>
Blast radius: <перелік файлів/роутів, що використовують цю сутність — реальний вивід grep>
Поточний стан: diffPercent=<n>%, ітерація <k>/<max>, змінено файлів <m>/<max>
Артефакти: <шлях до side-by-side.png>
```

*Заборонено завжди:* створювати гілки, комітити, пушити, відкривати PR; вставляти експортований HTML як компонент; підміняти шрифт; звертатись до не-loopback URL; чіпати файли поза робочим деревом проєкту.

**Робочий цикл:**
0. Прочитати `CLAUDE.md` проєкту і `references/fidelity-checklist.md`.
1. Реалізувати екран у стеку проєкту за затвердженим планом.
2. `design.verify.lint` + `design.verify.typecheck` — до першого виміру (зламана збірка робить дифф безглуздим).
3. Скіл `design-verify` → `report.json`.
4. `pass: true` → перейти до звіту. `pass: false` → взяти найбільший регіон, визначити причину, перевірити її проти STOP-тригерів, виправити, повторити з кроку 2.
5. Звіт.

**Контракт виводу (обов'язкові поля, інакше робота не приймається):**

```
## Design implementation report

Route: <роут>            Viewport: <WxH>            Mode: normal | degraded: screenshots
Diff: <n>% (threshold <t>%) — PASS | FAIL
Iterations: <k>/<max>    Files touched: <m>/<max>

Side-by-side: <абсолютний шлях до side-by-side.png>
Diff image:   <абсолютний шлях до diff.png>
Report:       <абсолютний шлях до report.json>

Regions still differing (за спаданням частки):
| # | Bounding box | Частка діфу | Ймовірна причина |

Files changed:
| Файл | Що зроблено | Токени/значення, узяті з інвентаря |

Checks: lint <PASS/FAIL> · typecheck <PASS/FAIL>
Deviations from the approved plan: <перелік або "none">
Open decisions for the operator: <перелік STOP-тригерів, що спрацювали, або "none">
```

Агент **не має права** написати «готово» без заповнених полів `Diff`, `Side-by-side` і `Checks`.

### 4.3 Звʼязок зі скілом

`design-implement/SKILL.md` (фаза 5) викликає агента з повним переліком входів п.4.2. Якщо агент повернув `STOPPED`, керування повертається до головної сесії: скіл показує оператору blast radius, отримує рішення й **перезапускає агента з розширеним затвердженим списком** — розширення списку робить оператор, не агент.

## Copy-paste agent prompt

```
Працюєш у репозиторії /Volumes/Work/swarmery, гілка feat/design-pack (worktree обов'язковий).
Стейдж лише явні шляхи.

Read first:
- <шлях-до-plan>/phase-4-command-and-agent.md (цей документ; контракт автономії й контракт виводу — нормативні)
- plugins/jira-pack/commands/jira-fix.md — еталон тонкої команди (особливо розділ про те, чому
  команда існує при наявності агента)
- plugins/jira-pack/agents/jira-task-runner.md — еталон структури агента пака
- plugins/design-pack/skills/design-implement/SKILL.md (фази 4-5, затверджений список файлів)
- plugins/design-pack/skills/design-verify/SKILL.md
- plugins/design-pack/requirements.json (design.budget, design.diff, design.verify)
- .github/workflows/ci.yml — крок "Agent frontmatter (name + description)"

Завдання:
1. plugins/design-pack/commands/design-implement.md за п.4.1: frontmatter із allowed-tools: [Bash],
   таблиця аргументів із валідацією ФОРМИ, розділ "що не робить", розділ про headless-вхід.
   Тримати ≤ 110 рядків — це проксі, не документація воркфлоу.
2. plugins/design-pack/agents/design-implementer.md за п.4.2: вхід, контракт автономії з вісьмома
   STOP-тригерами, форма стопу, робочий цикл, контракт виводу. Формулювання STOP-тригерів має бути
   перевірюваним (файл + умова), а не оцінним.
3. Додай у plugins/design-pack/skills/design-implement/SKILL.md (фаза 5) виклик агента з повним
   переліком входів і правило повернення після STOPPED (п.4.3) — розширення затвердженого списку
   робить ОПЕРАТОР.

Обмеження:
- агент ніколи не комітить, не створює гілок і не пушить;
- жодної назви конкретного репозиторію/компанії; шляхи — тільки через поля блоку design;
- команда не містить логіки прогону (якщо вона почала пояснювати, ЯК робити дифф — логіка потекла
  не туди, поверни її у скіл).

Verification:
  python3 -c "
import glob,sys
bad=[]
for f in glob.glob('plugins/*/agents/*.md'):
    l=open(f,encoding='utf-8').read().splitlines()
    ok=l and l[0].strip()=='---' and any(x.startswith('name:') for x in l[:15]) and any(x.startswith('description:') for x in l[:15])
    if not ok: bad.append(f)
print('problems=',len(bad)); [print('PROBLEM:',b) for b in bad]; sys.exit(1 if bad else 0)"
  wc -l plugins/design-pack/commands/design-implement.md plugins/design-pack/agents/design-implementer.md
  bash scripts/scan-flavor.sh
  grep -c 'STOPPED' plugins/design-pack/agents/design-implementer.md

Report back:
- вивід перевірки frontmatter і розміри обох файлів;
- перелік восьми STOP-тригерів у тому вигляді, як вони записані в агенті;
- цитата контракту виводу.
Гілку не пушити.
```

## Acceptance criteria

- [x] `plugins/design-pack/commands/design-implement.md` існує, ≤ 110 рядків, має `description` і `allowed-tools`, описує всі п'ять аргументів із валідацією форми і **не** містить логіки прогону.
- [x] Команда пояснює, чому існує окремий вхід при наявності агента (інтерактивний + headless).
- [x] `--dry-run` описано як «дійти до плану фази 4 і зупинитись», а не «нічого не робити».
- [x] `plugins/design-pack/agents/design-implementer.md` проходить перевірку frontmatter CI.
- [x] В агенті записані всі вісім STOP-тригерів, кожен у перевірюваному формулюванні (файл/умова), а не оцінному.
- [x] Форма стопу містить обов'язковий рядок `Blast radius` із реальним виводом grep.
- [x] Контракт виводу містить `Diff`, `Side-by-side`, `Regions still differing`, `Files changed`, `Checks`, `Deviations`, `Open decisions`; явно заборонено декларувати завершення без перших трьох.
- [x] Агенту явно заборонено комітити, створювати гілки, пушити, вставляти експортований HTML і підміняти шрифт.
- [x] У `design-implement/SKILL.md` фаза 5 викликає агента з повним переліком входів; після `STOPPED` затверджений список розширює **оператор**.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean`.

## Completion Report

**Status:** DONE — 10/10 acceptance criteria met. Commit `bf585b4` на `swarm/plan-147`
(не пушено).

**Що зроблено**

| Файл | Рядків | Автор |
|---|---|---|
| `plugins/design-pack/commands/design-implement.md` | 103 (стеля 110) | виконавець |
| `plugins/design-pack/agents/design-implementer.md` | 341 | виконавець |
| `plugins/design-pack/skills/design-implement/SKILL.md` → фаза 5 | +19 (207 разом, стеля фази 3 — 220) | контролер (див. Deviations 1) |

**Команда** — тонкий проксі: `description` + `allowed-tools: [Bash]`, п'ять аргументів із
валідацією форми (існування шляху / синтаксис URL, `^/` для `--route`,
`^[0-9]{3,5}x[0-9]{3,5}$` для `--viewport`, несумісність `--from-screenshots` з `.html`/`.zip`),
`--dry-run` описано саме як «фази 1–3 виконуються, зупинка на плані фази 4, агент не
викликається». Є розділ, чому команда існує при наявності агента (інтерактивна сесія **і**
headless `ai-prompt` рутини), і явний запобіжник: якщо у файлі з'явилось пояснення, ЯК рахувати
дифф — логіка потекла зі скіла й має повернутись.

**Агент** — вісім STOP-тригерів, кожен як «файл + умова», не оцінка: (1) ціль запису = 
`design.tokensFile`; (2) шрифт — місце запису визначається значенням `design.fontLoader`;
(3) спільний компонент — `grep -rn` дає ≥1 імпортера поза піддеревом роуту; (4) файл поза
затвердженим списком; (5) маніфест залежностей / lock / конфіг збірки; (6) вичерпано
`maxIterations`/`maxFiles`; (7) `diffPercent` не покращився проти попередньої ітерації (обидва
числа цитуються); (8) `degraded: screenshots` + прохання підтвердити піксельний збіг.
Форма стопу вимагає `Blast radius` з **реальним виводом grep** («blast radius that was not
measured is not a stop the operator can decide on»). Завжди заборонено: гілки, коміти, пуші,
PR, вставка експортованого HTML як компонента, підміна шрифта, не-loopback URL.
Контракт виводу містить усі обов'язкові поля; «done» без `Diff`, `Side-by-side`, `Checks`
заборонено, а `"not run"` у `Checks` — це FAIL контракту, не примітка.

**Вимірюваний факт фази 2 закодовано у циклі:** закриття вимагає `pass: true` **і**
`sizeMismatch: false` **і** порожніх `regions[]` — сам `pass` циклу не закриває.

**Верифікація (контролером, на об'єднаному дереві)**

```
agent frontmatter check (як у .github/workflows/ci.yml) → problems= 0
wc -l → command 103, agent 341, SKILL.md 207 (≤220)
grep -c STOPPED plugins/design-pack/agents/design-implementer.md → 4
bash scripts/scan-flavor.sh → ✓ clean
```

**Deviations**

1. Завдання 3 (правка фази 5 у `SKILL.md`) вилучено з бріфу виконавця: у його ізольованому
   дереві файлів фази 3 не існує. Виконавець натомість повернув handover-нотатку з контрактом
   входу, а правку зробив контролер — сім входів + правило «список розширює ОПЕРАТОР, лічильники
   ітерацій/файлів переносяться між викликами, бо бюджет обмежує прогін, а не одну відправку».
2. Відмова через невиконаний вхідний контракт **не** зроблена дев'ятим тригером — це
   передумова (`STOPPED — input contract: <field> not supplied`), щоб твердження «усі вісім
   тригерів перевірювані» лишалось тестованим.
3. Frontmatter агента ширший за §4.2 (`model: claude-opus-5`, `effort: high`, `maxTurns: 50`,
   `autonomy: semi-auto`, `permissionMode: acceptEdits`, `version`, `owner`,
   `skills: [design-verify]`) — форма агентів паків у цьому репо.
4. Worktree: виконавця гарнес ізолював (`agent-a09a93e5f887c6503`, база `3ebe4d5`); файли
   перенесені копіюванням, усі перевірки перезапущені контролером.

**DEFERRED:** нічого.
