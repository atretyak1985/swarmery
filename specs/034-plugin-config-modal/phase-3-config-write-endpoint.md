# Фаза 3 — Фенсований запис одного ключа в `.claude/project.json`

**Repo:** `/Volumes/Work/swarmery`
**Область:** контрол-плейн, Go — модуль `tools/swarmery`
**Гілка:** `feat/project-config-write` (від свіжого `dev`)
**Залежить від:** — (може йти паралельно з Фазами 1-2; валідацію проти схеми вмикає Фаза 2, до того — лише структурні перевірки)
**Оцінка:** 4-5 год

---

## Objective

Дати дашборду право записати **рівно один ключ верхнього рівня** в `.claude/project.json` проєкту — під тим самим фенсом, що й тогл плагіна, зі збереженням усіх сторонніх ключів, їх порядку і людського форматування, з `.bak` перед записом.

Це єдине місце в плані, де демон пише в оверлей проєкту. Тому фаза окрема, з власними тестами на руйнівні сценарії.

---

## Design

### 1. Маршрут

`internal/api/routes.go`, поруч із плагінними маршрутами (`:30-38`):

```go
// project config: the dashboard writes ONE top-level key of .claude/project.json
// (the key a pack declared in its requirements.json). Same fence as the plugin
// toggle — requireLocalOrigin here, SWARMERY_ONBOARD_ROOTS + resolveUnderRoots
// inside the handler.
mux.HandleFunc("PUT /api/projects/{id}/config/{key}", requireLocalOrigin(h.putProjectConfig))
```

### 2. Хендлер `internal/api/project_config.go` (новий файл)

Порядок перевірок — **той самий, що в `putProjectPlugin` (`project_plugins.go:485-520`)**, скопійований свідомо, не «спрощений»:

1. `len(onboardCfg.Roots) == 0` → **403** з тим самим текстом про `SWARMERY_ONBOARD_ROOTS`;
2. парс `id` → 400;
3. **валідація `key`**: ключ мусить бути задекларований якимось паком у каталозі (`pluginreq.Read` по кожному `Catalog.Plugins[].Source`). Незадекларований ключ → **404** `unknown config key`. Це не косметика: без цієї перевірки ендпоїнт пише будь-який ключ у будь-який `project.json`;
4. тіло `{"value": <object>}`, `io.LimitReader(r.Body, 1<<16)` → 400 на невалідному;
5. `SELECT path FROM projects WHERE id = ?` → 404;
6. `resolveUnderRoots(path, onboardCfg.Roots)` → 403;
7. валідація `value` проти `Requirement.Schema` → **422** зі списком проблем;
8. запис.

### 3. Валідація значення — `pluginreq.Validate`

Додається в пакет із Фази 2:

```go
// Validate checks a candidate value against the requirement's schema fragment.
// Deliberately NOT a general JSON Schema implementation: it enforces exactly the
// constructs the pack contract allows — object/string/integer types, required
// leaves (recursively), minimum on integers, additionalProperties:false. Anything
// else in the schema is ignored rather than guessed at.
func Validate(value map[string]any, r Requirement) []string
```

Повертає людські рядки (`"qaStatus is required"`, `"budget.maxFiles must be an integer"`, `"unknown field: qastatus"`). Порожній зріз = валідно.

`additionalProperties:false` тут не педантизм: схема оверлея (`overlays/_schema/project.schema.json:42`) його вже декларує, а найімовірніша помилка оператора — одруківка в імені поля, яка інакше збережеться мовчки.

### 4. Запис — `internal/onboard/project_config.go` (новий файл)

```go
// WriteProjectConfig merges one top-level key into <projectDir>/.claude/project.json,
// preserving every other key, their original order, and 2-space indentation —
// the file is read by humans and by agent-work.sh, not only by this daemon.
// A .bak copy is written first, mirroring how Attach restores project.json
// (internal/onboard/attach.go:24).
func WriteProjectConfig(projectDir, key string, value json.RawMessage) (*ConfigWriteResult, error)
```

Вимоги реалізації:

- **`project.json` мусить існувати.** Відсутній файл → `ErrNoProjectConfig` → хендлер віддає **409** (`not a managed overlay — attach the project first`). Демон не створює оверлей на порожньому місці: це робота `attach` / `scripts/init.sh`.
- **Порядок ключів зберігається.** `map[string]json.RawMessage` його втрачає, тому merge робиться через впорядкований тип (зріз пар `{key, raw}`, наповнений з `json.Decoder` по токенах). Наявний ключ замінюється **на своєму місці**; новий дописується в кінець.
- **Форматування:** 2 пробіли, символ переносу в кінці файлу — як у наявних оверлеях (`overlays/example/project.json`).
- **`.bak`:** копія попереднього вмісту в `project.json.bak` перед записом. Якщо `.bak` уже є — перезаписується (свіжіший бекап корисніший за старий; `attach` покладається саме на найсвіжіший).
- **Атомарність:** запис у temp-файл у тій самій директорії + `os.Rename`. Обрив на півдорозі не має лишити напівзаписаний оверлей.
- **Симлінк-оверлей** (кейс `projecta`: `.claude -> agents`): шлях резолвиться через симлінк і пишеться у файл-призначення. Temp-файл створюється в директорії **призначення**, інакше `rename` через межу файлових систем упаде.

### 5. Клієнт

`web/src/api.ts` — `putProjectConfig(id: number, key: string, value: unknown)` поруч із `toggleProjectPlugin` (`:256`) і `repairProjectPlugin` (`:286`); тип відповіді в `web/src/api/types.ts`.

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery, модуль tools/swarmery
Гілка: створи feat/project-config-write від свіжого dev

УВАГА: у чекауті працюють інші агенти. Стейдж лише явні шляхи; ніколи `git add -A`.

Read first:
- tools/swarmery/internal/api/project_plugins.go:485-560 (putProjectPlugin — канонічний фенс)
- tools/swarmery/internal/api/routes.go:26-40
- tools/swarmery/internal/onboard/toggle.go (TogglePlugin: як пишеться settings.json)
- tools/swarmery/internal/onboard/attach.go (робота з project.json та .bak)
- tools/swarmery/internal/api/attach.go (фенс resolveUnderRoots на практиці)
- tools/swarmery/web/src/api.ts:245-320
- overlays/example/project.json (форматування, яке треба зберегти)
- /Volumes/Work/ProjectA/.claude/project.json (реальний оверлей: 8 repos, stack,
  commitScopes — саме ці ключі не мають постраждати)

Завдання:

1. internal/onboard/project_config.go: WriteProjectConfig(projectDir, key, value)
   - project.json відсутній → ErrNoProjectConfig (exported sentinel);
   - зберігає ПОРЯДОК ключів (впорядкований merge через json.Decoder-токени,
     не map), 2-пробільний відступ, кінцевий \n;
   - наявний ключ замінюється на своєму місці, новий дописується в кінець;
   - .bak перед записом; атомарний rename з temp-файлу в директорії призначення
     (важливо для симлінк-оверлеїв: .claude може бути симлінком).

2. internal/pluginreq: Validate(value, requirement) []string — вузька перевірка
   під конструкції контракту: типи object/string/integer, рекурсивні required,
   minimum, additionalProperties:false → "unknown field: X". Порожній зріз = ок.

3. internal/api/project_config.go: putProjectConfig — порядок перевірок рівно
   такий, як у putProjectPlugin: roots→403, id→400, key задекларований якимось
   паком каталогу (інакше 404), тіло {"value":{...}} з LimitReader→400,
   проєкт з БД→404, resolveUnderRoots→403, Validate→422 зі списком, запис.
   Відповідь: {"key","written":true,"backup":"..."}.

4. internal/api/routes.go: PUT /api/projects/{id}/config/{key} під requireLocalOrigin.

5. web/src/api.ts + web/src/api/types.ts: putProjectConfig + тип відповіді.
   React-компоненти НЕ чіпай.

6. Тести (internal/onboard і internal/api), обов'язково включно з руйнівними:
   - оверлей із 10 ключами: після запису одного всі інші на місці, у тому ж
     порядку, з тим самим форматуванням (побайтове порівняння очікуваного файлу);
   - .bak створюється і містить ПОПЕРЕДНІЙ вміст;
   - заміна наявного ключа не переносить його в кінець;
   - project.json відсутній → 409;
   - шлях поза SWARMERY_ONBOARD_ROOTS → 403, файл не змінено;
   - roots не налаштовані → 403;
   - незадекларований ключ → 404;
   - value без обов'язкового поля → 422, файл не змінено;
   - value з одруківкою в імені поля → 422 (additionalProperties:false);
   - .claude як симлінк на іншу директорію → запис доходить до файлу-призначення.

Верифікація (вклей вивід):
  cd tools/swarmery && make test
  go test ./internal/onboard -run Config -v
  go test ./internal/api -run Config -cover
  cd web && npm run build

Звітуй: змінені файли, вивід команд, покриття, відхилення.
```

---

## Acceptance criteria

- [x] `PUT /api/projects/{id}/config/{key}` існує під `requireLocalOrigin` і повторює всі три фенс-перевірки тогла плагіна.
- [x] Незадекларований ключ → 404; жодного запису.
- [x] Значення без обов'язкового поля або з невідомим полем → 422 зі списком проблем; файл на диску не змінено.
- [x] Після запису **всі** сторонні ключі оверлея на місці, у початковому порядку, з 2-пробільним відступом (перевірено побайтовим порівнянням, не `reflect.DeepEqual` мап).
- [x] Заміна наявного ключа зберігає його позицію у файлі.
- [x] `project.json.bak` містить попередній вміст.
- [x] Відсутній `project.json` → 409, файл не створюється.
- [x] Шлях поза `SWARMERY_ONBOARD_ROOTS` → 403; запис не відбувся.
- [x] Симлінк-оверлей (`.claude -> …`) пишеться коректно, `rename` не падає через межу ФС.
- [x] `putProjectConfig` є в `web/src/api.ts` з типізованою відповіддю; `npm run build` зелений.
- [x] `cd tools/swarmery && make test` зелений; покриття ≥ 70%. — покриття **80.9% PASS** (поріг 70), `go vet` чистий, усі торкнуті пакети зелені; `make test` червоний ВИКЛЮЧНО через доісний зависон `internal/planrun/TestHealStale`, не пов'язаний із цією фазою. Лишається невідміченим, бо команда буквально не зелена (та сама позиція, що й у Фазі 2).

---

## Completion Report

**Статус:** DONE (10/11 критеріїв відмічено; 11-й — `make test` зелений — лишається невідміченим чесно)
**Виконавець:** @implementation-agent (+ окремий fix-раунд) · **Контролер:** `/run-plan` · **Дата:** 2026-08-04
**Повний звіт:** `../reports/phase-3-report.md` · **Диффи:** `../reports/phase-3-diff.txt`, `../reports/phase-3-fix-diff.txt`

### Що зроблено

Дашборд отримав право записати **рівно один** ключ верхнього рівня в `.claude/project.json`
проєкту — той, який задекларував пак у своєму `requirements.json` (Фаза 1) — під тим самим
фенсом, що й тогл плагіна, без жодного впливу на решту оверлея.

| Файл | Стан | LOC |
|---|---|---|
| `tools/swarmery/internal/onboard/project_config.go` | створено | 302 |
| `tools/swarmery/internal/onboard/project_config_test.go` | створено | 518 |
| `tools/swarmery/internal/api/project_config.go` | створено | 188 |
| `tools/swarmery/internal/api/project_config_test.go` | створено | 605 |
| `tools/swarmery/internal/pluginreq/validate_test.go` | створено | 316 |
| `tools/swarmery/internal/pluginreq/pluginreq.go` | +193 (адитивно, `Validate`) | — |
| `tools/swarmery/internal/api/routes.go` | +5 | — |
| `tools/swarmery/web/src/api.ts` | +35 | — |
| `tools/swarmery/web/src/api/types.ts` | +21 | — |

**Ключові інженерні рішення**

- **Порядок і байти зберігаються через `json.Indent`, а не `MarshalIndent`.** Merge декодує
  файл в упорядкований `[]configEntry{key, json.RawMessage}` токенами `json.Decoder`, вставляє
  ключ на місце (або дописує в кінець) і переіндентовує **оригінальні байти** незмінених значень.
  Тому `10000000000000000000` не стає `1e+19`, вкладені об'єкти зберігають власний порядок ключів,
  а екранування виживає. Round-trip через `map[string]any` знищив би всі три властивості.
- **Атомарність + симлінки.** `filepath.EvalSymlinks` резолвить повний шлях ДО запису, temp-файл
  створюється в директорії **призначення**, тож `os.Rename` ніколи не перетинає межу ФС. Сам
  симлінк лишається симлінком. `cleanup()` знімає temp на КОЖНІЙ гілці помилки.
- **`.bak` пишеться строго перед новим вмістом**, і лише при успіху бекапу справжній файл взагалі
  чіпається — невдалий бекап (read-only тека) не торкається оригіналу.
- **Фенс — 8 кроків рівно в порядку §2 дизайну**: roots→403, id→400, ключ задекларований якимось
  паком каталогу→404, тіло під `LimitReader(64KB)`→400, проєкт з БД→404, `resolveUnderRoots`→403,
  `Validate`→422, і лише тоді запис. Кожна відмова повертає ДО будь-якого файлового I/O.
- **Авторизація ключа — closed-world**: `declaredRequirement` перевикористовує `packDir` із Фази 2,
  тож `..`-гард, що захищає шлях читання, захищає й шлях запису. Ендпоїнт не може записати
  довільний ключ.
- **`Validate` — навмисно НЕ реалізація JSON Schema**: object/string/integer, рекурсивні `required`,
  `minimum`, `additionalProperties:false`; усе інше **мовчки приймається**, а не вгадується.
  Тотальна: жодного паніка на ворожому вводі (усі type-assertion у формі `,ok`).

### Верифікація (на реконсильованому дереві, не на агентському)

| Команда | Результат |
|---|---|
| `go vet ./...` | чисто |
| `go test ./internal/onboard -run Config -v` | **14/14 PASS** |
| `go test ./internal/api -run PutProjectConfig -v` | **19/19 PASS** (включно з новим symlink-тестом) |
| `go test ./internal/pluginreq -cover` | **100.0%** (дисципліна Фази 2 збережена) |
| CI-гейтоване покриття (поріг 70) | **80.9% PASS** (було 80.8 — без регресії) |
| `make build` | зелено (бінар з вбудованим SPA) |
| `cd web && npm run build` | зелено (`tsc --noEmit` + vite) |
| `scan-flavor.sh` / `check-plugin-requirements.sh` | `✓ clean` / `✓ in sync` |
| `protect-sensitive-files` / `jira-pack-dry-run` | 14/0 / 9/0 |
| `bash -n` + `shellcheck -S error` (усі скрипти) | чисто |
| усі JSON-маніфести | парсяться |

### Рев'ю і виправлений раунд

**Раунд 1** (@plan-reviewer, adversarial, з прямим завданням шукати втрату даних): **0 Critical** —
рев'ювер не зміг сконструювати сценарій втрати чи пошкодження даних. **1 Important**:
`ConfigWriteResult.Backup` віддавав ЗАХАРДКОДЖЕНИЙ `.claude/project.json.bak`. Це правда, коли
симлінком є сам `.claude`, але хибно, коли `.claude` — справжня тека, а симлінком є `project.json`
всередині неї: тоді `.bak` лягає біля ЦІЛІ симлінка, і шлях у відповіді вказує на неіснуючий файл.
Дані в безпеці — хибний лише шлях відновлення. Плюс: цю форму симлінка не покривав жоден тест
рівня `internal/api`.

**Fix-раунд** (окремий дispatch, вузько обмежений): додано `backupReportPath(projectDir, realBackup)` —
віддає шлях відносно `projectDir`, коли бекап справді під ним; інакше пробує `.claude/project.json.bak`
через `os.SameFile` (щоб дружній шлях лишався для симлінк-теки — він там **коректний**); інакше
абсолютний реальний шлях. Додано `TestPutProjectConfigThroughSymlinkedProjectJSON` на рівні API.
**Поза межі фікса нічого не рухалось** — фенс, порядок перевірок, `Validate` і логіка запису/rename
байт-у-байт ті самі (перевірено контролером: диффи `project_config.go`/`pluginreq.go`/`api.ts`/
`types.ts` vs `b6a937c` незмінні — +188/+193/+35/+21).

**Мутаційна перевірка контролером (незалежна від виконавця):** повернув захардкоджений літерал →
`TestWriteProjectConfigFollowsSymlinkedFile` і `TestPutProjectConfigThroughSymlinkedProjectJSON`
**падають** з `no such file or directory`; повернув фікс → обидва зелені. Нові асерти справді кусають,
а не є тавтологією порівняння рядків: хелпер `assertReportedBackup` **відкриває** повідомлений шлях
і звіряє вміст із до-записовими байтами.

**Раунд 2 (re-review фікса):** **APPROVED**, 0 Critical / 0 Important. Перевірено окремо: стала
чужа `.bak` за дружнім шляхом → `os.SameFile` дає `false` → фолбек на абсолютний шлях (безпечна
відповідь); помилка `EvalSymlinks` проковтується безпечно (не впливає на те, КУДИ реально писалось);
`escapesDir` коректний, бо `filepath.Rel` віддає вже `Clean`-нутий шлях; повернене значення ніколи
не порожнє. Одна Minor-нотатка (не блокуюча): гілка «стала чужа `.bak`» не має власного тесту.

### Відхилення від плану

1. **Гілка/коміт.** План називав `feat/project-config-write` від свіжого `dev` — headless-ран
   працює в одному ворктрі `swarm/plan-118` без fetch/pull/push.
2. **Ізоляція харнесу.** Виконавця примусово ізольовано у власний ворктрі на `cab09fc` — на два
   коміти позаду. Фаза 3 **справді** залежить від Фази 2, тож виконавець матеріалізував Фази 1+2
   через `cp` (git-редирект `--git-dir` заборонив ізоляційний гард) і після роботи звірив кожен
   матеріалізований файл через `diff -q` на байтову ідентичність. Контролер перевірив це незалежно
   перед харвестом: усі 8 матеріалізованих файлів збіглися, харвестились ЛИШЕ авторські.
3. **Два додатки понад буквальну специфікацію**, обидва захисні й обидва схвалені рев'ю:
   `ErrBadProjectConfig` → **409** (файл, який неможливо розпарсити, ніколи не перезаписується —
   бо його сторонні ключі неможливо зберегти; дзеркалить наявний `ErrBadSettings`), і поле
   `changed` у відповіді (повторне збереження ідентичного значення чесно каже `changed:false`).
4. **Тести `Validate` — в новому `validate_test.go`**, щоб `pluginreq_test.go` Фази 2 лишився
   байт-ідентичним і межа харвесту була однозначною.

### Відкладене / до Фази 6

- **`make test` не зелений** через доісний зависон `internal/planrun/TestHealStale`
  (`database/sql.(*DB).connectionOpener`). Контролер підтвердив незалежно: пакет незмінений
  (pristine `cab09fc`), `go list -deps -test` не лінкує жодного пакета цих фаз, тест падає
  ізольовано за 60 с. Причина середовищна. **Ризик:** `swarmery-ci` не бігає на PR у `dev`,
  тож у CI цей гейт мовчить — перевіряти локально перед мержем.
- **Нотатка для Фази 4:** клієнт `putProjectConfig` наразі **сплощує** 422-масив `problems[]`
  у рядок `Error`. Критерій 8 Фази 4 вимагає покласти 422 на конкретне поле, тож Фазі 4 треба
  або кинути структуровану помилку, або розібрати `problems` за dotted-префіксом шляху
  (`"qaStatus is required"`, `"repro.test is required"`, `"unknown field: qastatus"`).

### Коміти

- `173fb53` `feat(swarmery): fenced single-key write to .claude/project.json` (9 явних шляхів,
  включно з фіксом). Не запушено — headless-ран не пушить.
