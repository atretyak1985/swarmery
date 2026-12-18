# Фаза 1 — Контракт вимог пака (`requirements.json`) + CI-гейт синхронності

**Repo:** `/Volumes/Work/swarmery`
**Область:** маркетплейс (`plugins/**`, `scripts/**`)
**Гілка:** `feat/plugin-requirements-contract` (від свіжого `dev`)
**Залежить від:** —
**Оцінка:** 2-3 год

---

## Objective

Дати паку машинно читаний спосіб сказати: «мені для роботи потрібен блок `X` у `.claude/project.json`, ось його схема, ось чому». Без цього дашборд мусив би знати про Jira — тобто доменне знання протекло б у вендор-нейтральний контрол-плейн.

Фаза не змінює жодного рядка Go чи React. Її результат — файл у паку, формат, задокументований у `docs/EXTENDING.md`, і CI-гейт, який не дає цьому файлу розійтися з `overlays/_schema/project.schema.json`.

---

## Design

### 1. Формат `plugins/<pack>/requirements.json`

Новий файл у **корені пака** (не під `.claude-plugin/` — там за конвенцією репозиторію живе лише `plugin.json`; див. `CLAUDE.md` → «Layout»).

```json
{
  "version": 1,
  "projectConfig": [
    {
      "key": "jira",
      "title": "Jira tracker",
      "why": "/jira-fix runs with autonomy: auto — there is nobody to ask mid-run, so everything it cannot read off the ticket itself must be declared here.",
      "docs": "skills/jira-config/SKILL.md",
      "schema": { "...": "точна копія гілки properties.jira зі схеми оверлея" }
    }
  ]
}
```

Поля:

| Поле | Обов'язкове | Призначення |
|---|---|---|
| `version` | так | ціле, наразі рівно `1`. Читач, що бачить інше число, ігнорує файл (forward-compat) |
| `projectConfig[]` | так | список ключів верхнього рівня `project.json`, які потрібні паку |
| `.key` | так | ім'я ключа в `project.json` (`"jira"`) |
| `.title` | так | людський заголовок для модалки |
| `.why` | так | одне речення, чому без цього не працює — рендериться в модалці над формою |
| `.docs` | ні | шлях усередині пака на доку (рендериться посиланням) |
| `.schema` | так | самодостатній фрагмент JSON Schema (`type: object` + `properties` + `required`) |

Невідомі ключі ігноруються читачами — це дозволить Фазі 5 додати `.probe` без бампу `version`.

### 2. Наповнення для `jira-pack`

`.schema` — **точна копія** гілки `properties.jira` з `overlays/_schema/project.schema.json:40-69`, разом із `description` кожного поля, `required: ["baseUrl","projectKey","qaStatus","repro"]`, вкладеним `repro` (`required: ["test"]`) і `budget` з `default: 5` / `default: 3`. Описи — саме те, що побачить оператор у модалці, тож вони мають лишитись однаковими в обох файлах.

**Нейтральність:** у файлі лише плейсхолдери. `baseUrl.description` — `"Site host, e.g. yourteam.atlassian.net"` (рівно як у схемі), `projectKey.description` — `"Ticket key prefix, e.g. ABC"`. Жодного реального сайту, ключа проєкту чи назви статусу.

### 3. CI-гейт `scripts/check-plugin-requirements.sh`

Новий скрипт, що для кожного `plugins/*/requirements.json`:

1. парсить JSON (падає з іменем файлу при синтаксичній помилці);
2. валідує обов'язкові поля (`version == 1`, непорожній `projectConfig`, у кожного запису є `key`/`title`/`why`/`schema`);
3. **порівнює `schema` з `overlays/_schema/project.schema.json` → `properties[key]`** за канонізованим JSON (рекурсивне сортування ключів, `JSON.stringify`) і валить збірку з диф-повідомленням при розбіжності;
4. валить збірку, якщо ключ узагалі відсутній у схемі оверлея.

Реалізація — `bash` + `node -e` (той самий інструмент, яким `ci.yml:19` уже валідує маніфести; іншого рантайму в цій джобі немає). Скрипт має проходити `shellcheck -S error` і `bash -n`, бо потрапляє під наявний свіп `ci.yml:39-42`.

### 4. Правки `.github/workflows/ci.yml`

- у список файлів на JSON-валідацію (`ci.yml:19-20`) додати `plugins/*/requirements.json` — з `nullglob`-безпечним патерном, бо файл є не в кожного пака;
- новим кроком (одразу після JSON-валідації) — `bash scripts/check-plugin-requirements.sh`.

### 5. `docs/EXTENDING.md`

Секція «Pack requirements» — формат, таблиця полів, правило синхронності зі схемою оверлея, і явна вимога: **новий обов'язковий ключ у `requirements.json` — це зміна контракту пака, отже мінор-бамп його `plugin.json`.**

### 6. Semver

`plugins/jira-pack/.claude-plugin/plugin.json`: `0.1.0` → `0.2.0` (новий декларований контракт).

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: створи feat/plugin-requirements-contract від свіжого dev (git fetch && git switch -c ... origin/dev)

УВАГА: у цьому чекауті паралельно працюють інші агенти. Стейдж ЛИШЕ явні шляхи,
які ти змінив (git add <path> ...), ніколи `git add -A` / `git commit -a`.

Read first:
- CLAUDE.md (розділи "Layout", "Hard rules", "Conventions")
- docs/NEUTRALITY.md
- docs/EXTENDING.md
- overlays/_schema/project.schema.json (рядки 40-69: блок jira)
- plugins/jira-pack/README.md (секція "Required config")
- plugins/jira-pack/skills/jira-config/SKILL.md
- .github/workflows/ci.yml (рядки 14-50)
- scripts/scan-flavor.sh

Завдання:

1. Створи plugins/jira-pack/requirements.json за форматом:
   { "version": 1, "projectConfig": [ { "key", "title", "why", "docs", "schema" } ] }
   - key = "jira"
   - title = "Jira tracker"
   - why = одне речення про autonomy: auto (візьми формулювання з plugins/jira-pack/README.md)
   - docs = "skills/jira-config/SKILL.md"
   - schema = ТОЧНА копія гілки properties.jira з overlays/_schema/project.schema.json,
     включно з усіма description, required, вкладеним repro і default-ами budget.
   Тільки нейтральні плейсхолдери — жодного реального хоста, ключа проєкту чи назви статусу.

2. Створи scripts/check-plugin-requirements.sh:
   - для кожного plugins/*/requirements.json (файл опційний — відсутність не помилка):
     парсить JSON; перевіряє version == 1, непорожній projectConfig, наявність
     key/title/why/schema у кожному записі;
   - канонізує (рекурсивно сортує ключі) і порівнює schema з
     overlays/_schema/project.schema.json → properties[key];
   - друкує зрозумілий діагноз і виходить з кодом 1 на будь-якій розбіжності
     або відсутності ключа в схемі оверлея;
   - на успіху друкує "✓ plugin requirements in sync (<n> checked)".
   Реалізація: bash + `node -e` (інших рантаймів у цій CI-джобі немає).
   Скрипт має проходити `bash -n` і `shellcheck -S error`.

3. Онови .github/workflows/ci.yml:
   - додай plugins/*/requirements.json до списку JSON-валідації (безпечно до відсутніх файлів);
   - додай крок `bash scripts/check-plugin-requirements.sh` одразу після JSON-валідації.

4. Онови docs/EXTENDING.md: секція "Pack requirements" — формат, таблиця полів,
   правило синхронності зі схемою оверлея, вимога semver-бампу при зміні контракту.

5. Бампни plugins/jira-pack/.claude-plugin/plugin.json: 0.1.0 → 0.2.0.

Верифікація (виконай і вклей вивід у звіт):
  node -e "JSON.parse(require('fs').readFileSync('plugins/jira-pack/requirements.json'))"
  bash -n scripts/check-plugin-requirements.sh
  shellcheck -S error scripts/check-plugin-requirements.sh
  bash scripts/check-plugin-requirements.sh
  bash scripts/scan-flavor.sh
  # негативний тест: тимчасово зміни одне description у requirements.json,
  # переконайся, що гейт валиться, і поверни назад
  
Звітуй: список створених/змінених файлів, вивід усіх команд вище, вивід
негативного тесту (гейт має впасти), і чи знадобилися відхилення від плану.
```

---

## Acceptance criteria

- [x] `plugins/jira-pack/requirements.json` існує, парситься, має `version: 1` і один запис `projectConfig` з `key: "jira"`.
- [x] `.schema` у цьому файлі канонічно ідентичний `overlays/_schema/project.schema.json` → `properties.jira` (перевірено гейтом, не на око).
- [x] `scripts/check-plugin-requirements.sh` існує, проходить `bash -n` і `shellcheck -S error`, друкує `✓ plugin requirements in sync`.
- [x] Негативний тест: правка одного символу в `description` усередині `requirements.json` валить гейт з ненульовим кодом і зрозумілим повідомленням; після повернення — знову зелено.
- [x] Гейт коректно валиться, якщо `key` відсутній у `properties` схеми оверлея.
- [x] `.github/workflows/ci.yml` валідує `plugins/*/requirements.json` і викликає новий гейт; відсутність файлу в інших паках не ламає джобу.
- [x] `docs/EXTENDING.md` описує формат і правило semver-бампу.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean`. *(увага: `.flavor-tokens` відсутні і `FLAVOR_BRAND` не заданий — скрипт узяв fallback-плейсхолдери, тож це слабка гарантія; див. звіт §2)*
- [x] `plugins/jira-pack/.claude-plugin/plugin.json` = `0.2.0`.
- [x] Закомічено конвенційним комітом (`feat(jira-pack): …`) зі стейджингом лише явних шляхів. *(контролер: `2f7e49e` на `swarm/plan-118`, 6 явних шляхів)*

---

## Completion Report

**Статус:** DONE_WITH_CONCERNS · @implementation-agent · 2026-08-04
**Повний звіт:** `reports/phase-1-report.md`

### Що зроблено

Пак тепер декларує свої вимоги до `.claude/project.json` машинно-читаним файлом, а CI не дає
цій декларації розійтися зі схемою оверлея. Жодного рядка Go/React не змінено, як і планувалось.

| Файл | Стан | LOC |
|---|---|---|
| `plugins/jira-pack/requirements.json` | створено | 41 |
| `scripts/check-plugin-requirements.sh` | створено | 152 |
| `.github/workflows/ci.yml` | змінено | +4 |
| `docs/EXTENDING.md` | змінено | +60 |
| `overlays/_schema/project.schema.json` | змінено | +1/-1 (**відхилення**) |
| `plugins/jira-pack/.claude-plugin/plugin.json` | змінено | 0.1.0 → 0.2.0 |

### Верифікація

- `node -e JSON.parse(...)` → валідний; `bash -n` → 0; `shellcheck -S error` → 0 (і на дефолтній суворості теж).
- `bash scripts/check-plugin-requirements.sh` → `✓ plugin requirements in sync (1 checked)`.
- Негативний тест (один символ у `description`): гейт падає з `exit=1` і друкує точний рядок розбіжності; після ревертy — знову зелено.
- Негативний тест (ключ відсутній у схемі оверлея): `exit=1`. Додатково перевірено гілки `version != 1`, порожній `projectConfig`, відсутній `why`, битий JSON, і зелений кейс `0 checked`.
- Реплікація CI-джоби: JSON-луп 16 файлів ok; `bash -n` 40 скриптів ok; shellcheck-свіп 0; shell-тести — `protect-sensitive-files 14/0`, `jira-pack-dry-run 9/0`, `eval-gate OK`.
- `bash scripts/scan-flavor.sh` → `✓ clean`, але **слабка гарантія**: `.flavor-tokens*` відсутні і `FLAVOR_BRAND` не заданий, тож скрипт порівнював із вбудованими плейсхолдерами, а не з реальними брендовими токенами (CI поводиться так само).

### Відхилення від плану

План вимагав дослівно скопіювати `baseUrl.description` = `"Site host, e.g. yourteam.atlassian.net"`.
Це **несумісно** з наявним гейтом `scripts/tests/jira-pack-dry-run.test.sh` → check9, який забороняє
будь-який `*.atlassian.net` хост усередині `plugins/jira-pack/` (доведено: з моїм файлом — `8 passed, 1 failed`;
з тимчасово прибраним файлом — `9 passed, 0 failed`, тобто регресію вніс саме цей рядок).

Рішення: замінено приклад хоста на `<your-site>.atlassian.net` **в обох файлах одночасно**, чим
збережено справжній інваріант фази (файли канонічно ідентичні, що й перевіряє новий гейт). Це
зачепило `overlays/_schema/project.schema.json` — файл, якого не було в списку плану, тож зміну
винесено на підтвердження контролеру. Після правки обидва гейти зелені одночасно.

### Не зроблено / далі

- **Увага:** харнес ізолював агента в іншому worktree, ніж називав бриф — робота лежала в
  `/Volumes/Work/swarmery/.claude/worktrees/agent-aa34d1937e8be2f95` (гілка
  `worktree-agent-aa34d1937e8be2f95`, той самий базовий коміт `cab09fc`).

### Контролер: реконсиляція, рев'ю, коміт

- **Реконсиляція.** Базовий коміт агентського worktree звірено з `cab09fc` (збігається), усі 6
  файлів скопійовано в `plan-118`, `git status` показав рівно очікуваний набір шляхів.
- **Ре-верифікація на реконсильованому дереві** (не на агентському): JSON-парс ok · `bash -n` ok ·
  `shellcheck -S error` ok · гейт → `✓ plugin requirements in sync (1 checked)` · `scan-flavor.sh` →
  `✓ clean` · `jira-pack-dry-run` → `9 passed, 0 failed`. Обидва негативні тести переграно
  контролером самостійно: мутація `description` → `exit 1` з точним рядком розбіжності;
  `key: "nosuchkey"` → `exit 1`; після ревертy — `exit 0`.
- **Рев'ю** (@plan-reviewer, свіжий контекст, read-only): spec ✅ 8/9 застосовних критеріїв PASS
  (10-й — коміт — N/A для агента) · quality ✅ без Critical/Important. Дві Minor-знахідки, обидві
  свідомо не виправлені в цій фазі:
  1. канонізація сортує ключі об'єктів рекурсивно, але **не** сортує елементи масивів — переставлені
     елементи `required: [...]` (семантично інертні) дадуть хибний дрейф. Ризик латентний,
     `docs/EXTENDING.md:79` не переобіцяє поведінку.
  2. `plugins/core/skills/jira-tasks/SKILL.md:15` досі містить літеральний `yourteam.atlassian.net` —
     передіснуюча неконсистентність поза диффом (check9 грепає лише `plugins/jira-pack/`).
- **Відхилення з `overlays/_schema/project.schema.json` ПРИЙНЯТО.** Рев'ювер підтвердив незалежно:
  поле — лише `description` (нуль валідаційної семантики, жоден наявний `project.json` не зачеплено),
  регекс check9 (`[A-Za-z0-9-]+\.atlassian\.net`) справді не матчить `<your-site>`, а плейсхолдер
  збігається з конвенцією пака.
- **Коміт:** `2f7e49e` `feat(jira-pack): declare project.json requirements + CI sync gate`
  на `swarm/plan-118` (6 явних шляхів, без `git add -A`). Не запушено — headless-ран не пушить.
- **Знахідка для Фази 6:** CI **повністю пропускає** джобу `scan-flavor`, коли `FLAVOR_BRAND` не
  заданий (`.github/workflows/ci.yml:75-76`), тож зелений локальний скан — слабка гарантія.
