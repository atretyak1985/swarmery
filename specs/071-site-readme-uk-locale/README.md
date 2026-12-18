# Українська локалізація лендингу та README

**Started:** 2026-10-10 · **Status:** active

Task-id: `2026-10-10-site-readme-uk-locale` · Repo: `/Volumes/Work/swarmery` · Branch: `feat/site-uk-locale` (від `main`) · Size: M · Spec: `spec.md`

## Objective

Дати сайту `https://atretyak1985.github.io/swarmery/` повну українську версію під `/uk/` і додати
`README.uk.md`, не чіпаючи дашборд, відео й скриншоти. Генератор `scripts/site/build.py` отримує
шар локалізації, англійський вихід лишається незмінним за змістом, обидві мови збираються однією
командою і перевіряються одним тестом.

## Decisions (locked)

| # | Decision | Consequence in code |
|---|----------|---------------------|
| D1 | **Один `data.py`, український overlay** | `scripts/site/locales/uk.py` експортує `UI` (рядки шаблонів) і `CONTENT` (тексти фіч по `slug`, beats і chapters по індексу, `promo`, `shot_captions`, `principles`, `cp_pages`, теги постів). `build.py` зливає overlay поверх `data.py`; структура (slugs, shots, ep, dur, URL) живе тільки в `data.py`. |
| D2 | **Fallback + `--strict`** | Без прапорця відсутній ключ падає в англійську і друкує попередження; `--strict` завершується з кодом 1 і списком ключів. Коміт завжди збирається у strict. |
| D3 | **URL-схема `site/uk/<path>`** | Той самий дерево шляхів на один рівень глибше; `rel` у кожній сторінці отримує префікс `../`. `404.html` один, у корені, з рядком-посиланням на `uk/`. Відео і асети не дублюються (`pages.yml` і далі копіює `docs/video/*` у `site/video/`). |
| D4 | **`hreflang` + перемикач, без авторедиректу** | `head()` пише `<link rel="alternate" hreflang="en\|uk\|x-default">` і `og:locale`; у `nav-r` перед темою з'являється `<a class="lang" hreflang=…>`. Жодного `navigator.language`: SEO-прозоро і без сюрпризів для відвідувача. |
| D5 | **Шрифт для кирилиці** | Fraunces на Google Fonts має підмножини latin/latin-ext/vietnamese, кирилиці немає (виконавець фази 1 підтверджує за CSS Google Fonts). Для `html[lang="uk"]` `--serif` стає `"Literata","Fraunces",Georgia,serif`; Literata підвантажується лише на uk-сторінках. Inter і JetBrains Mono кирилицю мають. |
| D6 | **Назви сторінок дашборду і заголовки статей не перекладаються** | Today, Inbox, Sessions, Needs you, Plans, Health, Learning, Knowledge, System — власні назви англомовного UI: у тексті лишаються англійською, на першій згадці на сторінці з українським поясненням у дужках. Назви фіч у навігації перекладені (Планування, Вхідні, Здоров'я, Сесії, Навчання, Знання). Картки блогу ведуть на англійські статті, тому заголовки лишаються, перекладаються теги і підписи. |
| D7 | **`apply-counts.sh` отримує підписи по мові** | `targets` розширюються на `site/uk/index.html` і `README.uk.md`; `tile()`/`packsTable()` приймають словник підписів. Описи пакетів у таблиці README беруться з `plugin.json` і лишаються англійськими (маніфести не локалізуються). |
| D8 | **README як окремий файл** | `README.uk.md` поруч із `README.md`, перемикач мови під заголовком в обох. Жодних шаблонів для README: це проза, яку оператор вичитує. |

## Architecture (real paths)

- `scripts/site/build.py` — додаються `LANGS`, `set_lang()`, `CTX`, `T(key)`, злиття overlay, `--strict`; `head()`/`nav()`/`footer()`/`cta()`/`post_card()`/`ep_attrs()` читають тексти через `T`; головний цикл пише обидві мови.
- `scripts/site/locales/en.py`, `scripts/site/locales/uk.py` — `UI: dict[str, str]`, `MONTHS: list[str]`; uk додатково `CONTENT`.
- `scripts/site/data.py` — не змінюється, крім коментаря про overlay.
- `site/assets/site.css` — правило `html[lang="uk"]{--serif:…}`; `site/assets/site.js` — рядки `Copied`/`Chapters` читаються з `document.documentElement.dataset`.
- `scripts/docgen/apply-counts.sh` — два нові targets, підписи по мові.
- `scripts/tests/site-locale.test.sh` — новий тест (CI підхоплює через glob `scripts/tests/*.test.sh` у `.github/workflows/ci.yml`).
- `README.uk.md` — новий; `README.md` — лише рядок-перемикач мови.
- `site/uk/**` — згенерований вихід, комітиться разом із `site/**` (так само, як зараз).

## Glossary (обов'язковий для фаз 2 і 3)

control plane → центр керування · fleet → флот · session → сесія · run → запуск · phase → фаза · plan → план · acceptance criteria → критерії приймання · forecast → прогноз · lesson → урок · approval → погодження · permission prompt → запит дозволу · headless agent → фоновий агент (headless) · worktree → worktree (без перекладу) · verifier → перевіряльник · advisor → радник (Advisor) · friction → тертя · scorecard → табель · quota window → вікно квоти · plugin pack → пакет плагінів · skill → скіл (скіли, скілів; не «навичка») · marketplace → маркетплейс · local-first → усе локально · retro → ретро · classifier → класифікатор · Needs you → Needs you (черга «потребує вас»).
Типографіка: апостроф `’` (U+2019), лапки `«»`, тире `—`, нерозривний пробіл перед коротким словом у кінці заголовка не ставиться. Продукти без перекладу: Claude Code, Swarmery, GitHub, Substack, Serena, Graphify, Go, React, SQLite.

## Phase sequencing

| # | Phase | Doc | Depends on | Parallel |
|---|-------|-----|------------|----------|
| 1 | Шар локалізації в генераторі | `phase-1-builder-i18n.md` | — | with 3 |
| 2 | Український контент сайту | `phase-2-uk-site-content.md` | 1 | — |
| 3 | README.uk.md | `phase-3-readme-uk.md` | — | with 1, 2 |
| 4 | Quality gate, вичитка, PR | `phase-4-quality-gate.md` | 2, 3 | — |

**Critical path:** 1 → 2 → 4. Фаза 3 йде паралельно і залежить лише від глосарія в цьому README.

## Cross-cutting risks

- **Гілка `site-light-theme-media` / PR #515 ще відкриті** і чіпають `build.py`, `data.py`, `site.css`. Фаза 1 гілкується від `main`; перед PR фаза 4 робить `git rebase origin/main` і перезбирає сайт.
- **Згенерований `site/` у коміті.** Будь-яка зміна шаблону міняє десятки файлів. Мітигація: тест детермінізму (свіжа збірка == коміт) і окремий коміт «chore(site): rebuild» у кожній фазі.
- **Довжина української.** Рядки на 20–40% довші; nav, CTA-кнопки і `stat .l` підписи можуть ламатися. Фаза 4 дивиться на 390 px.
- **Fraunces без кирилиці.** Якщо D5 не спрацює (Literata не підхопилася), заголовки впадуть у Georgia; тест SC-5 ловить це через перевірку `@font-face`-запиту в Network, не через скриншот.
- **Витік англійської у uk-сторінки.** `--strict` ловить лише ключі; речення, перекладені наполовину, ловить евристика `uk-no-english-leak` з allowlist власних назв.
- **`apply-counts.sh --check` у PR-шаблоні.** Два нові targets без оновлених лічильників ламають гейт; фаза 2 і 3 запускають `apply-counts.sh` перед `--check`.

## Definition of Done

- SC-1…SC-10 у `spec.md` відмічені фазами, що їх покривають; `bash scripts/tests/site-locale.test.sh` і всі інші `scripts/tests/*.test.sh` зелені; `apply-counts.sh --check` чистий; `scan-flavor.sh` → `✓ clean`.
- PR у `main` з повністю заповненим `.github/PULL_REQUEST_TEMPLATE.md` (вивід гейтів вставлений, не «should pass»); злиття лишається за оператором.
- Після злиття `https://atretyak1985.github.io/swarmery/uk/` і `…/uk/features/planning/` віддають 200, перемикач мови на головній веде на `/`, а з `/` на `/uk/` (`[MANUAL]`, фаза 4).
