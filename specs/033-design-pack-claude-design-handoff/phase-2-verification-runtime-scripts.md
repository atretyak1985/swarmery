# Phase 2 — Самодостатній рантайм верифікації (скрипти)

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/design-pack` (worktree фази 1 або новий від тієї ж гілки) |
| **Depends on** | Phase 1 (ключі блоку `design`) |
| **Estimate** | ~1.5 дня |

## Objective

Дати паку власний, ні від чого в репо-споживачі не залежний вимірювальний інструмент: три Node-скрипти, які встановлюють свій рантайм у власний кеш, знімають **ground truth** з експортованого дизайну через `getComputedStyle` і рахують піксельний дифф між реалізованим роутом і дизайном із переліком регіонів розбіжності.

Це та частина, заради якої існує весь пак: без числа і картинки решта — просто інструкції.

## Design

### 2.1 Розташування і рантайм

```
plugins/design-pack/scripts/
├── runtime.mjs                  # спільний модуль: кеш, піни версій, резолв залежностей
├── ensure-runtime.mjs           # ідемпотентна підготовка кешу (CLI-обгортка над runtime.mjs)
├── extract-computed-styles.mjs  # інвентар токенів із реального рендеру
├── screenshot-diff.mjs          # скріншоти + піксельний дифф + регіони
├── test.sh                      # локальний smoke на фікстурі (чистий skip без браузера)
└── fixtures/
    ├── design-fixture.html      # маленький самодостатній дизайн (inline CSS, без мережі)
    └── design-fixture-mutated.html  # той самий файл із єдиною зміною на 2px
```

Скрипти живуть на рівні **пака**, а не окремого скіла: ними користуються і `design-implement` (фаза 2 воркфлоу), і `design-verify` (фаза 6), і агент. Резолв шляху — через `${CLAUDE_PLUGIN_ROOT}/scripts/…`.

**Кеш:** `${SWARMERY_DESIGN_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/swarmery-design-pack}`
Всередині: `node_modules/` (playwright, pixelmatch, pngjs), `browsers/` (значення `PLAYWRIGHT_BROWSERS_PATH`), `runtime.json` (записані піни й дата підготовки).

**Піни версій.** У `runtime.mjs` — константи:

```js
export const PINS = {
  playwright: '<X.Y.Z>',   // ЗАПОВНИТИ реальною стабільною версією на момент реалізації
  pixelmatch: '<X.Y.Z>',
  pngjs: '<X.Y.Z>',
};
```

Виконавець **не вигадує** версії: резолвить фактичні (`npm view playwright version` тощо), фіксує їх і перевіряє реальним запуском. Пін потрібен, щоб дифф був відтворюваним між машинами й проєктами (рішення №3 інтерв'ю: Chromium належить паку, а не репо).

### 2.2 `runtime.mjs` — контракт

```js
// ensureRuntime({ quiet }) -> { cacheDir, browsersPath, require: <createRequire для кешу> }
// Кроки, кожен ідемпотентний:
// 1. mkdir -p cacheDir/{node_modules,browsers}
// 2. якщо cacheDir/runtime.json відповідає PINS і всі три пакети резолвляться — повернути одразу
// 3. інакше: попередити оператора ОДНИМ явним рядком, що зараз піде завантаження ~100+ МБ
//    (Chromium) і що це разова операція, потім:
//      npm install --prefix <cacheDir> --no-save --no-audit --no-fund \
//        playwright@<pin> pixelmatch@<pin> pngjs@<pin>
//      PLAYWRIGHT_BROWSERS_PATH=<cacheDir>/browsers <cacheDir>/node_modules/.bin/playwright install chromium
// 4. записати runtime.json { pins, preparedAt, node: process.version }
```

Діагностика замість стектрейсу: якщо `npm install` падає без мережі, а кеш неповний — вивести
`design-pack runtime is not prepared and the network is unavailable. Run: node <шлях>/ensure-runtime.mjs once while online.` і вийти з кодом 3.

Коди виходу для всіх скриптів: `0` успіх, `1` помилка аргументів/входу, `2` помилка виконання (рендер, недоступний URL), `3` рантайм не підготовлений.

### 2.3 `extract-computed-styles.mjs` — CLI-контракт

```
node extract-computed-styles.mjs --input <file.html|dir|file.zip> [--viewport 1440x900]
                                 [--out .design-verify/tokens] [--json-only]
```

- `--input` приймає `.zip` (розпаковує у тимчасовий каталог), каталог (шукає `index.html`, інакше єдиний `.html`), або файл.
- Рендерить через `file://` у запіненому Chromium, `deviceScaleFactor: 1`, чекає `networkidle` + `document.fonts.ready`.
- Обходить **усі** елементи (`document.querySelectorAll('*')`), для кожного знімає `getComputedStyle` і збирає підмножину властивостей:

```
color, background-color, background-image, border-*-color, border-*-width, border-*-style,
border-radius (усі кути), box-shadow, font-family, font-size, font-weight, font-style,
line-height, letter-spacing, text-transform, text-decoration,
margin-*, padding-*, gap / row-gap / column-gap, width, height, max-width,
display, flex-direction, align-items, justify-content, grid-template-columns, opacity, z-index
```

- Агрегує у **інвентар**: для кожного виміру — унікальні значення, кількість вживань, приклад селектора (шлях від кореня + перші класи). Кольори нормалізує у hex (з альфа-каналом, якщо є) і додає oklch-подання; шрифти — повний стек із позначкою першого доступного сімейства; spacing — відсортовані числові кроки з позначкою, які з них не лежать на 4px-сітці.
- Окремо витягує **breakpoint авторингу**: збирає `@media`-умови з усіх таблиць стилів документа (`document.styleSheets` → `cssRules`), доповнює `window.innerWidth`, і виводить рекомендований viewport (використаний і виявлені альтернативні).
- Пише `tokens.json` (машинний) і `tokens.md` (той самий інвентар як таблиці, придатний для вставки у звіт). `--json-only` пропускає markdown.

`tokens.json` (форма, на неї спираються скіли фази 3):

```json
{
  "source": "…/design.html",
  "viewport": { "width": 1440, "height": 900 },
  "authoredBreakpoints": [1440, 1024, 768],
  "elementsScanned": 312,
  "colors":     [{ "hex": "#0f172a", "oklch": "oklch(…)", "count": 41, "usedFor": ["color", "border-top-color"], "example": "main > section:nth-child(2) .card-title" }],
  "typography": [{ "fontFamily": "\"Lato\", sans-serif", "fontSize": "13px", "fontWeight": "500", "lineHeight": "20px", "letterSpacing": "0.01em", "count": 8, "example": "…" }],
  "spacing":    [{ "value": "18px", "property": "gap", "count": 6, "onFourPxGrid": false, "example": "…" }],
  "radii":      [{ "value": "12px", "count": 14, "example": "…" }],
  "borders":    [{ "value": "1px solid #e2e8f0", "count": 9, "example": "…" }],
  "shadows":    [{ "value": "0 1px 2px 0 rgba(15,23,42,0.06)", "count": 3, "example": "…" }],
  "fontFamiliesRequired": ["Lato"]
}
```

`fontFamiliesRequired` — перше сімейство кожного стеку, з якого фаза 3 будує стоп-перевірку шрифтів.

### 2.4 `screenshot-diff.mjs` — CLI-контракт

```
node screenshot-diff.mjs --design <file.html|dir|zip> --url <http://localhost:3000/route>
                         [--viewport 1440x900] [--out .design-verify/<slug>]
                         [--threshold 0.5] [--pixel-tolerance 0.1] [--full-page]
```

Кроки:
1. Перевірити доступність `--url` (HEAD/GET з таймаутом 10 с). Недоступний → код 2 і повідомлення «підніми застосунок командою з `design.devCommand`». Скрипт **не** запускає dev-сервер сам і **не** приймає URL, що не резолвиться в loopback, якщо не передано `--allow-remote` (захист від прод-оріджина).
2. Один і той самий браузер, той самий viewport, `deviceScaleFactor: 1`, вимкнені анімації (`prefers-reduced-motion`, `animation-duration: 0`), очікування `document.fonts.ready`.
3. Два скріншоти → `design.png`, `impl.png`. Якщо розміри різняться — обидва доповнюються прозорим до спільного розміру, і різниця розмірів окремо повідомляється в звіті (це сама по собі помилка макета, а не привід нормалізувати).
4. `pixelmatch` із `threshold = --pixel-tolerance`, `includeAA: false` → `diff.png`.
5. **Кластеризація регіонів:** сітка 16×16 px; клітинки з ненульовою кількістю різних пікселів позначаються; суміжні (4-зв'язність) об'єднуються; для кожного кластера — bounding box, кількість різних пікселів, частка від загальної розбіжності. У звіт іде топ-10 за спаданням.
6. `side-by-side.png` — горизонтальна склейка `design | impl | diff` із підписами.
7. `report.json` + читабельний вивід у stdout.

```json
{
  "url": "http://localhost:3000/checkout",
  "design": "…/design.html",
  "viewport": { "width": 1440, "height": 900 },
  "sizeMismatch": null,
  "diffPixels": 4821,
  "totalPixels": 1296000,
  "diffPercent": 0.37,
  "threshold": 0.5,
  "pass": true,
  "regions": [
    { "x": 320, "y": 144, "width": 208, "height": 48, "diffPixels": 2611, "shareOfDiff": 0.54 }
  ],
  "artifacts": { "design": "…/design.png", "impl": "…/impl.png", "diff": "…/diff.png", "sideBySide": "…/side-by-side.png" }
}
```

Код виходу лишається `0` і при `pass: false` — вердикт виносить скіл/агент, а не процес; ненульовий код означає технічний збій.

### 2.5 Фікстури і `test.sh`

`design-fixture.html` — самодостатній файл без мережевих ресурсів: 2–3 картки, нестандартні значення (`13px` кегль, `18px` gap, `oklch`-колір, тінь, радіус 12px, letter-spacing), один `@media (max-width: 768px)`.
`design-fixture-mutated.html` — його копія, у якій рівно один відступ змінено на 2px.

`test.sh` (bash, `set -euo pipefail`, стиль `scripts/tests/protect-sensitive-files.test.sh` — лічильники pass/fail, один рядок на перевірку):

1. Якщо `runtime.json` у кеші відсутній і задано `DESIGN_PACK_TEST_OFFLINE=1` — надрукувати `SKIP: runtime not prepared` і вийти `0` (чистий skip, як в eval-гейті).
2. `extract-computed-styles.mjs --input fixtures/design-fixture.html --json-only` → `tokens.json` містить `13px`, `18px`, радіус `12px`, `authoredBreakpoints` включає `768`, `fontFamiliesRequired` непорожній.
3. `screenshot-diff.mjs` дизайн проти самого себе (через `file://` як `--url`, з `--allow-remote` не потрібен) → `diffPercent == 0`, `pass: true`.
4. Те саме проти `design-fixture-mutated.html` → `diffPercent > 0`, рівно один регіон у топі, його bounding box накриває зміщений елемент.
5. Перевірка захисту: `--url https://example.com` без `--allow-remote` → ненульовий код і повідомлення про loopback.

Цей тест **не** додається у CI (потребує браузера); у CI фази 5 піде статичний контрактний тест.

## Copy-paste agent prompt

```
Працюєш у репозиторії /Volumes/Work/swarmery, гілка feat/design-pack (створи worktree, якщо ще нема:
  git -C /Volumes/Work/swarmery worktree add /tmp/design-pack-p2 feat/design-pack).
Стейдж лише явні шляхи, ніколи `git add -A`.

Read first:
- <шлях-до-plan>/phase-2-verification-runtime-scripts.md (цей документ — CLI-контракти в ньому нормативні)
- plugins/design-pack/requirements.json (ключі блоку design, створені у фазі 1)
- plugins/architecture-pack/skills/architecture-map/scripts/validate.mjs — стиль .mjs-скриптів пака
- scripts/tests/protect-sensitive-files.test.sh — стиль bash-тесту з лічильниками
- CLAUDE.md → Hard rules (нейтральність)

Завдання:
1. Створи plugins/design-pack/scripts/runtime.mjs за п.2.1–2.2. Реальні версії пінів визнач сам
   (`npm view playwright version` тощо), впиши константами і ЗАФІКСУЙ у звіті які саме.
2. ensure-runtime.mjs — CLI-обгортка: готує кеш, друкує підсумок, ідемпотентна.
3. extract-computed-styles.mjs строго за CLI-контрактом п.2.3, включно з формою tokens.json
   і генерацією tokens.md.
4. screenshot-diff.mjs строго за п.2.4, включно з кластеризацією регіонів (сітка 16px,
   4-зв'язне об'єднання), side-by-side склейкою і захистом від не-loopback URL.
5. Фікстури п.2.5 (самодостатні, без мережевих ресурсів) і scripts/test.sh з п'ятьма перевірками.

Обмеження:
- жодних записів у node_modules репозиторію-споживача і жодних правок його package.json;
- увесь рантайм — тільки у власному кеші (${SWARMERY_DESIGN_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/swarmery-design-pack});
- жодної назви конкретного репозиторію/компанії в коментарях і повідомленнях;
- ESM (.mjs), Node 22, без TypeScript і без білд-кроку.

Verification (виконай і встав вивід):
  node plugins/design-pack/scripts/ensure-runtime.mjs
  bash plugins/design-pack/scripts/test.sh
  bash -n plugins/design-pack/scripts/test.sh
  shellcheck -S error plugins/design-pack/scripts/test.sh
  bash scripts/scan-flavor.sh
  # додатково — реальний прогін на будь-якому HTML під рукою:
  node plugins/design-pack/scripts/extract-computed-styles.mjs \
    --input plugins/design-pack/scripts/fixtures/design-fixture.html --out /tmp/tok && cat /tmp/tok/tokens.md | head -40

Report back:
- зафіксовані версії пінів;
- повний вивід test.sh (усі 5 перевірок);
- фактичний розмір завантаження браузера і час першої підготовки кешу;
- будь-які відступи від CLI-контракту (якщо довелось — поясни, бо на нього спирається фаза 3).
Гілку не пушити.
```

## Acceptance criteria

- [x] `plugins/design-pack/scripts/{runtime.mjs,ensure-runtime.mjs,extract-computed-styles.mjs,screenshot-diff.mjs,test.sh}` існують; версії пінів проставлені реальними значеннями, не плейсхолдерами.
- [x] `node ensure-runtime.mjs` на чистій машині готує кеш і друкує явне попередження про разове завантаження браузера; повторний запуск завершується без мережі.
- [x] Жоден скрипт не читає і не змінює `node_modules` чи `package.json` проєкту-споживача (перевірити grep-ом по вихідниках).
- [x] `extract-computed-styles.mjs` на фікстурі повертає `tokens.json` у формі п.2.3 з непорожніми `colors`, `typography`, `spacing`, `radii`, `authoredBreakpoints`, `fontFamiliesRequired`, і `tokens.md` із тими самими даними.
- [x] Нестандартні значення фікстури (`13px`, `18px`) присутні в інвентарі дослівно, `onFourPxGrid: false` проставлено де належить.
- [x] `screenshot-diff.mjs` дизайн-проти-себе дає `diffPercent == 0`; проти мутованої фікстури — `> 0` з одним домінантним регіоном, bounding box якого накриває зміну.
- [x] `report.json` містить усі поля п.2.4, включно з `regions` і `artifacts`; `side-by-side.png` створюється.
- [x] Не-loopback URL без `--allow-remote` відхиляється з ненульовим кодом.
- [x] `bash plugins/design-pack/scripts/test.sh` — усі перевірки pass; `shellcheck -S error` чистий; `scan-flavor.sh` → `✓ clean`.

## Completion Report

**Status:** DONE — 9/9 acceptance criteria met, кожен перевірений контролером
повторно у worktree прогону. Commit `9cb790e` на `swarm/plan-147` (не пушено).

**Що зроблено** — усе нове, усе під `plugins/design-pack/scripts/` (1870 рядків):

| Файл | Рядків | Роль |
|---|---|---|
| `runtime.mjs` | 483 | кеш, піни, резолв залежностей, коди виходу |
| `extract-computed-styles.mjs` | 548 | інвентар токенів із реального рендеру |
| `screenshot-diff.mjs` | 365 | скріншоти, pixelmatch, кластери регіонів, side-by-side |
| `test.sh` | 159 | 5 перевірок + чистий skip без рантайму |
| `ensure-runtime.mjs` | 70 | ідемпотентна підготовка кешу, `--check` |
| `fixtures/design-fixture{,-mutated}.html` | 245 | самодостатні фікстури, різниця рівно 2px |

**Піни (реальні, перевірені інсталяцією):** `playwright@1.62.1`, `pixelmatch@7.2.0`,
`pngjs@7.0.0` → Chrome for Testing 151.0.7922.34.
**Холодна підготовка кешу:** ~274 MiB завантаження, 27.5 с; тепла — `checked in 0.00s
without network access` (553 MB браузери + 18 MB пакети на диску).

**Верифікація (перезапущена контролером у дереві прогону, не зі слів виконавця)**

```
node ensure-runtime.mjs --check → prepared: yes
bash plugins/design-pack/scripts/test.sh
  ✓ runtime cache is prepared
  ✓ extract-computed-styles inventories the fixture verbatim
  ✓ screenshot-diff reports zero difference for design against itself
  ✓ screenshot-diff localises the 2px mutation in one dominant region
  ✓ screenshot-diff refuses a non-loopback URL without --allow-remote
  design-pack scripts: 5 passed, 0 failed
bash -n + shellcheck -S error → чисто;  scripts/scan-flavor.sh → ✓ clean
```

Незалежні прогони контролера: `tokens.json` має всі ключі §2.3 (+`layout`),
`13px` у typography, `18px` у spacing з `onFourPxGrid:false`, `12px` радіус (count 16),
`authoredBreakpoints [1440, 768]`, `fontFamiliesRequired ["Helvetica Neue"]`;
дифф проти мутованої фікстури — `diffPixels 296`, `diffPercent 0.02`, рівно один регіон
`3×154 @ (40,43)`, `shareOfDiff 1`, усі чотири артефакти на диску (`side-by-side.png` 49 KB);
`--url https://example.com` без `--allow-remote` → exit 1 з поясненням про loopback.
Grep по вихідниках: усі згадки `node_modules`/`package.json` вказують на кеш пака.

**Інтерфейсний факт для фази 3 (важливий, не пропустити).** Зсув на 2px дає
`diffPercent 0.02` при порозі 0.5 → `pass: true`. Це не дефект скрипта, це семантика
глобального відсотка. **Сигналом дрібних геометричних зсувів є `regions`, а не
`diffPercent`** — скіл фази 3, що читає лише `pass`, пропустить саме той клас помилок,
заради якого пак існує.

**Deviations (усі адитивні; нічого з задокументованого не прибрано й не перейменовано)**

1. `tokens.json.layout[]` — §2.3 велить збирати `display`/`flex-direction`/`opacity`/
   `z-index`, але не дає їм кошика. `width`/`height` свідомо не агрегуються (це
   поелементні виміри, а не токени).
2. `typography[].fontStyle` і `.textTransform` — у списку §2.3 є, слота в записі не було.
3. `runtime.load()` поряд із контрактним `require`; `ensure-runtime --check` для гейтів
   без завантаження.
4. `pass` додатково вимагає `sizeMismatch === null` (§2.4 сама називає різницю розмірів
   помилкою макета).
5. Типографіка агрегується лише по елементах із текстом; кольори рамок — лише при
   ненульовій товщині; `html` пропускається (інакше інвентар — шум успадкованих дефолтів).
6. Попередження про завантаження виправлено з приблизного на виміряне (~275 MB).
7. Worktree: виконавця гарнес ізолював (`agent-aa6c3149acff910ee`, база `3ebe4d5`);
   `plugins/design-pack/scripts/` перенесено копіюванням у дерево прогону, гейти
   перезапущені там. `/tmp/design-pack-p2` не створювався.

**DEFERRED:** нічого. Застереження: «повторний запуск без мережі» підтверджено кодовим
шляхом і часом 0.00 с, а не фізично від'єднаним каналом.
