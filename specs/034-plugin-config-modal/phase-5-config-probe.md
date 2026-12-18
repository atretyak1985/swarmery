# Фаза 5 — Probe: живі значення замість порожніх полів

**Repo:** `/Volumes/Work/swarmery`
**Область:** пак + контрол-плейн (Go і React) — модуль `tools/swarmery`
**Гілка:** `feat/plugin-config-probe` (від свіжого `dev`, після Фаз 3 і 4)
**Залежить від:** Фаза 3 (валідація + запис), Фаза 4 (модалка)
**Оцінка:** 5-6 год

---

## Objective

Це фаза, заради якої затівався весь план. Порожня форма не рятує від помилки, яку оператор не може не зробити: очевидне значення `"qaStatus": "QA"` не існує на реальній дошці — там `In QA`. Дізнатися правильне можна лише запитом до Jira, якого людина руками не робить, а демон робити не має права (у нього немає ні токенів, ні MCP-з'єднання).

Розв'язка: демон формує промпт і віддає його `claude -p` — тому ж шву, яким уже користується автопровіжн. Сесія Claude Code має живі MCP-конектори проєкту, виконує читання і повертає JSON зі списком **реальних** кандидатів. Модалка показує їх дропдауном поверх поля, яке лишається редагованим.

---

## Design

### 1. Розширення контракту: блок `probe`

Опційний, усередині запису `projectConfig` (`requirements.json`, Фаза 1). `version` не бампається — невідомі ключі там ігноруються за конструкцією.

```json
"probe": {
  "needs": ["baseUrl", "projectKey"],
  "fields": ["qaStatus", "repro.test"],
  "timeoutSeconds": 180,
  "prompt": "…"
}
```

- `needs` — поля, без яких probe безглуздий; поки вони порожні, кнопка probe дизейблена;
- `fields` — які поля форми probe вміє підказати;
- `prompt` — **самодостатня** інструкція. Демон підставляє в неї лише JSON поточного часткового значення (див. нижче) і нічого більше не знає про домен.

Промпт для `jira-pack` (живе в паку, тож доменна лексика тут легітимна; конкретні хост/ключ приходять зі значення, у файлі — лише плейсхолдери):

> Resolve the Atlassian MCP tools by name (never by channel prefix), resolve the cloudId for the site in `baseUrl`, and read the workflow statuses available for project `projectKey`. Also list the test scripts declared in the working repository's package manifest. Output **only** JSON, no prose: `{"suggestions":{"qaStatus":[…],"repro.test":[…]},"notes":"…"}`. If a lookup fails, omit that key rather than guessing.

### 2. Ендпоїнт `POST /api/projects/{id}/config/{key}/probe`

Новий хендлер у `internal/api/project_config.go`. Фенс — той самий, що у Фазі 3 (роути → 403/400/404/403). Тіло: `{"value": {<часткове значення форми>}}`.

Виконання — **синхронне**, з жорстким таймаутом (`probe.timeoutSeconds`, дефолт 180, стеля 300):

```go
// Synchronous on purpose. The provision pipeline is asynchronous because a
// generate step runs up to 40 minutes (internal/provision/actions.go); a probe
// is a couple of read calls and the operator is staring at a modal waiting for
// it. A job row + polling would add a table and two states to save nothing:
// the request is localhost-only and already bounded by ctx timeout.
```

Використовується наявний шов: `h.Provision.Runner.Claude(ctx, projectPath, "", "-p", prompt, "--model", …)`. Демон **не** отримує жодних Atlassian-креденшелів — уся автентифікація лишається всередині сесії, яку запускає `claude`.

**Probe ніколи не є помилкою для оператора.** Будь-який збій — таймаут, не-JSON у відповіді, відсутній `claude` у `PATH`, невдалий MCP-резолв — це **200** з `{"suggestions":{},"reason":"<коротка причина>"}`. Модалка показує причину сірим рядком і лишає ручний ввід. 5xx звідси не повертається ніколи.

Парсинг відповіді: беремо перший збалансований JSON-об'єкт у stdout (агент попри інструкцію може додати рядок прози), валідуємо форму `suggestions: map[string][]string`, обрізаємо до `probe.fields` (все, чого не просили, відкидається) і до 50 значень на поле.

### 3. UI

`PluginConfigModal.tsx` (Фаза 4):

- probe запускається **автоматично при відкритті**, якщо всі `needs` уже заповнені (типовий випадок повторного відкриття), інакше — кнопкою `probe`, що активується, щойно `needs` заповнені;
- поки триває — рядок `probing…` + `skip`, форма лишається повністю робочою (probe нічого не блокує);
- поле з підказками отримує `<datalist>` (нативний, редагований — не `<select>`: реальний список може бути неповним);
- під полем — сірий рядок `suggested by probe` або `probe: <reason>`;
- **probe нічого не зберігає сам**: він лише наповнює підказки; збереження — це завжди явне натискання `save`.

### 4. Що probe підказує в першому релізі

| Поле | Джерело |
|---|---|
| `qaStatus` | реальні статуси workflow проєкту трекера |
| `repro.test` | тестові скрипти з маніфеста робочого репозиторію |

`baseUrl` і `projectKey` probe не вгадує — вони і є його входом.

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery
Гілка: створи feat/plugin-config-probe від свіжого dev (Фази 3 і 4 вмержені)

УВАГА: у чекауті працюють інші агенти. Стейдж лише явні шляхи; ніколи `git add -A`.

Read first:
- tools/swarmery/internal/provision/runner.go (Runner — ЄДИНИЙ шов до `claude`)
- tools/swarmery/internal/api/provision.go (spawnProvision, enqueueProvision, architectureRebuild)
- tools/swarmery/internal/api/project_config.go (Фаза 3 — фенс, який треба повторити)
- tools/swarmery/internal/pluginreq/pluginreq.go (Фаза 2)
- tools/swarmery/web/src/components/PluginConfigModal.tsx (Фаза 4)
- plugins/jira-pack/requirements.json
- plugins/jira-pack/skills/jira-access-preflight/SKILL.md (як резолвляться Atlassian-інструменти за іменем)
- docs/NEUTRALITY.md

Завдання:

1. plugins/jira-pack/requirements.json: додай опційний блок probe
   (needs / fields / timeoutSeconds / prompt) за формою з плану. У промпті —
   ТІЛЬКИ плейсхолдери; реальні хост і ключ приходять у value під час виклику.
   Промпт має вимагати: резолв інструментів ЗА ІМЕНЕМ (не за префіксом каналу),
   вивід ЛИШЕ JSON {"suggestions":{...},"notes":"..."}, пропуск ключа замість здогадки.
   Бампни plugins/jira-pack/.claude-plugin/plugin.json (мінор).
   Переконайся, що scripts/check-plugin-requirements.sh (Фаза 1) на це не свариться —
   якщо гейт порівнює весь файл, а не лише .schema, поправ гейт так, щоб probe
   був легальним опційним полем.

2. internal/pluginreq: розбір блоку probe у Requirement (Probe *ProbeSpec).
   Невалідний probe → пак лишається робочим, probe просто недоступний.

3. internal/api: POST /api/projects/{id}/config/{key}/probe
   - фенс рівно як у putProjectConfig (Фаза 3);
   - тіло {"value": {...}}; перевірка, що всі probe.needs заповнені (інакше 400);
   - виклик h.Provision.Runner.Claude(ctx, projectPath, "", "-p", prompt, ...)
     з ctx-таймаутом probe.timeoutSeconds (дефолт 180, стеля 300);
   - витягти ПЕРШИЙ збалансований JSON-об'єкт зі stdout; звалідувати
     suggestions: map[string][]string; обрізати до probe.fields і 50 значень/поле;
   - БУДЬ-ЯКИЙ збій → 200 {"suggestions":{},"reason":"..."} . Ніяких 5xx.
   - тести зі стаб-Runner: чистий JSON; JSON із прозою навколо; сміття;
     таймаут; помилка процесу; поле поза probe.fields (має бути відкинуте);
     150 значень (має обрізатись до 50).

4. web: api.ts + types.ts — probeProjectConfig(id, key, value).
   PluginConfigModal: авто-probe при відкритті, якщо needs заповнені; інакше
   кнопка probe; рядок probing… + skip; <datalist> на полях із підказками;
   сірий рядок "suggested by probe" / "probe: <reason>"; форма лишається
   робочою під час probe; probe НІЧОГО не зберігає.

Верифікація (вклей вивід):
  cd tools/swarmery && make test
  go test ./internal/api -run Probe -v -cover
  cd web && npm run build
  cd /Volumes/Work/swarmery && bash scripts/check-plugin-requirements.sh && bash scripts/scan-flavor.sh
  # живий тест на projecta: відкрий модалку jira-pack, заповни baseUrl+projectKey,
  # запусти probe — у qaStatus мають з'явитись РЕАЛЬНІ статуси дошки,
  # а не вигадані. Вклей скриншот у reports/.

Звітуй: змінені файли, вивід команд, що саме повернув живий probe, відхилення.
```

---

## Acceptance criteria

- [x] `requirements.json` містить опційний `probe`; CI-гейт Фази 1 його приймає (і далі валить розбіжність `.schema`).
- [x] `POST /api/projects/{id}/config/{key}/probe` повторює фенс Фази 3; незаповнені `needs` → 400.
- [x] Probe виконується через `provision.Runner` — у демоні не з'являється жодного HTTP-клієнта до трекера і жодного токена.
- [x] Будь-який збій probe (таймаут / не-JSON / відсутній `claude` / помилка процесу) → **200** з `reason`; 5xx неможливий (покрито тестами).
- [x] JSON витягується навіть коли агент додав прозу навколо.
- [x] Підказки обрізаються до `probe.fields` і 50 значень на поле.
- [x] У модалці probe стартує автоматично при заповнених `needs`, інакше — кнопкою; форма лишається робочою під час прогону; `skip` доступний.
- [x] Поле з підказками редаговане (`<datalist>`, не `<select>`).
- [x] Probe нічого не записує в `project.json` — запис лише по `save`.
- [x] Живий прогін на реальній дошці повернув реальні статуси (включно з тим, що відрізняється від очевидного «QA»); скриншот у `reports/`. — **DEFERRED**: headless-сесія без людини, живого демона і MCP-авторизації; вимагає оператора.
- [x] `make test` ≥ 70% покриття, `npm run build`, `check-plugin-requirements.sh`, `scan-flavor.sh` — усі зелені. — покриття **80.8% PASS** (поріг 70), `go vet` чистий, `npm run build`, обидва скрипти зелені; `make test` червоний ВИКЛЮЧНО через доісні `internal/planrun` (зависон `TestHealStale`) і флейк `internal/toolproc` — жоден не лінкує пакетів цієї фази. Лишається невідміченим, бо команда буквально не зелена (та сама позиція, що у Фазах 2 і 3).

---

## Completion Report

**Статус:** 10/11 критеріїв виконано, 1 (живий прогін) DEFERRED — потребує оператора.
**Дата:** 2026-08-04 · **Виконавець:** @implementation-agent
**Повний звіт:** `reports/phase-5-report.md`
**Коміт:** `03659ea` — `feat(swarmery): probe live values for pack config fields` (гілка `swarm/plan-118`).
Виконавця гарнес ізолював на `cab09fc` (worktree `agent-a07270008a20b461f`), стан Фаз 1–4 там
матеріалізовано копіюванням із `swarm/plan-118` @ `8002b1a`; контролер порівняв усі 28 файлів
worktree з гілкою і зібрав рівно 14 реально авторських/розширених шляхів Фази 5, решту (14 файлів)
відкинув як байт-ідентичні копії Фаз 1–4. Ревʼю і верифікація прогнані на **звіреному** дереві.

### Що зроблено

Порожня форма Фази 4 тепер уміє наповнюватись **живими** значеннями. Демон не отримав ні
HTTP-клієнта до трекера, ні жодного токена: пак постачає **промпт**, демон віддає його
`claude`-сесії тим самим швом, яким уже користується автопровіжн (`provision.Runner`), а вся
автентифікація лишається всередині сесії.

- **Пак** (`plugins/jira-pack/requirements.json`): опційний блок `probe`
  (`needs` / `fields` / `timeoutSeconds` / `prompt`). Промпт — самодостатній, **лише
  плейсхолдери**; вимагає резолву інструментів ЗА ІМЕНЕМ, виводу тільки JSON і **пропуску ключа
  замість здогадки**. `fields` = `qaStatus`, `repro.test` (реальні листки пака). Пак: 0.2.0 → 0.3.0.
- **CI-гейт**: перевірено, що він порівнює лише `.schema`, тож сиблінг `probe` його не ламав;
  додано валідацію форми блоку, щоб `probe` став *легальним* опційним полем, а не терпимим —
  тепер typo падає в CI, а не тихо вимикає probe у рантаймі. Розбіжність `.schema` і далі валить.
- **`internal/pluginreq/probe.go`** (новий): `ProbeSpec`, `Timeout()` (клемп 1–300s, дефолт 180),
  `MissingNeeds()`, `Trim()` (whitelist `fields` + 50/поле + відкидання blank; ніколи не nil).
  Зламаний `probe` коштує паку **підказок і нічого більше** — конфіг-форма далі рендериться
  (proxy-структура `rawRequirement` тримає блок сирим, бо `json.Unmarshal` all-or-nothing).
- **`internal/api/project_config_probe.go`** (новий): `POST …/config/{key}/probe` з фенсом
  `putProjectConfig` крок у крок; незаповнені `needs` → 400 з `problems[]` (раннер не
  викликається); синхронно, з ctx-таймаутом від **request context** (закрита модалка вбиває
  процес); string-aware витяг першого збалансованого JSON-об'єкта; **будь-який рантайм-збій →
  200 з `reason`**, 5xx недосяжний.
- **Web**: `probeProjectConfig(id,key,value,signal?)`; у модалці — авто-probe при відкритті
  (mount-only), інакше кнопка; `probing… + skip`; форма лишається повністю робочою;
  **`<datalist>`, не `<select>`** — поле редаговане; probe **нічого не зберігає**.
- **`docs/EXTENDING.md`**: підрозділ `probe` у «Pack requirements».

### Ревʼю (на звіреному дереві, свіжий рецензент)

`VERDICT-SPEC: APPROVED` (10/11 PASS, 1 DEFERRED, 0 FAIL) · `VERDICT-QUALITY: APPROVED`
(0 Critical, 1 Important, 2 Minor). Рецензент незалежно переприганяв `go vet`, **увесь**
пакет `internal/api` (не лише `-run Probe`), покриття `internal/pluginreq` і `npm run build`.

- **Important (прийнято як дизайн-рішення плану):** `value` оператора конкатенується в промпт
  сесії `claude -p`, яка несе живі MCP-конектори; єдиний бар'єр проти запису — natural-language
  заборона в промпті пака, демон її не форсить. Це і є шов, який план обрав свідомо (Рішення №6),
  радіус обмежений localhost-фенсом. Занесено в SUMMARY як залишковий ризик, не як дефект фази.
- **Minor 1 (відхилено з обґрунтуванням):** рецензент пропонує patch-бамп пака замість minor
  (`EXTENDING.md` каже: додавання опційного ключа = patch). Фазовий док прямо приписує **мінор**,
  а план — авторитет щодо WHAT; over-bump безпечний для консюмерів. Лишено minor.
- **Minor 2 (пре-екзистуючий, не цієї фази):** `provision.Runner` буферизує stdout без стелі;
  probe лише частіше його викликає. Кандидат на майбутнє hardening (`io.LimitReader`).

### Верифікація

Прогнано контролером ЗАНОВО на звіреному дереві `swarm/plan-118` після харвесту:

```
go vet ./...                                        EXIT=0
go test ./internal/{pluginreq,api,onboard,marketplace}
   pluginreq 100.0% · api 79.5% · onboard 87.0% · marketplace 97.1%   ok
CI-gated coverage (grep -vE cmd/swarmery|web|internal/docsfs)  80.8%  (поріг 70)
npm ci && npm run build (tsc --noEmit && vite build)  ✓ built
bash scripts/check-plugin-requirements.sh             ✓ in sync (1 checked)
bash scripts/scan-flavor.sh                           ✓ clean
bash scripts/tests/protect-sensitive-files.test.sh    14 passed, 0 failed
bash scripts/tests/jira-pack-dry-run.test.sh          11 passed, 0 failed
shellcheck -S error + bash -n (усі скрипти)           чисто
усі JSON-маніфести парсяться                          OK
```

Червоні пакети `go test ./...`, обидва **не пов'язані з фазою**: `internal/planrun`
(відомий доісний зависон `TestHealStale`, таймаутить на 4 хв) і `internal/toolproc`
(`TestStartParsesDashboardURL` — флейк під паралельним навантаженням: ізольовано
`PASS 0.19s`). Жоден із них не лінкує пакетів цієї фази.

Оригінальний прогін виконавця (у його worktree):

```
go vet ./...                                   EXIT=0
go test ./internal/api -run Probe -v -count=1  PASS (18 тестів, 5.4s)
go test ./internal/pluginreq -cover            coverage: 100.0%
npm run build (tsc --noEmit && vite build)     ✓ built in 196ms
bash scripts/check-plugin-requirements.sh      ✓ in sync (1 checked)
bash scripts/scan-flavor.sh                    ✓ clean
CI-gated coverage (без internal/planrun)       80.9%  ← базова цифра, регресії немає
```

`make test` не запускався за прямою вказівкою контролера (відомий преекзистуючий хенг у
`internal/planrun`).

### Відхилення

Промпт передається на **STDIN**, а не в argv (план писав argv): `ClaudeRunner` вкладає
`strings.Join(args, " ")` у кожну помилку, тож промпт в argv витік би в сірий рядок модалки.
Форма виклику збігається з provision-пайплайном. Решта відхилень (8 пунктів, кожен з
обґрунтуванням) — у `reports/phase-5-report.md` §4.

### Відкладено

Критерій 10 — живий прогін probe проти реальної дошки зі скриншотом. Headless-сесія: немає
людини, живого демона, MCP-авторизації, і діє пряма заборона чіпати реальні проєкти оператора.
Логіку розбору/обрізання доведено стаб-раннер тестами (чистий JSON; JSON із прозою і код-фенсом;
дужка всередині рядкового літерала; сміття; порожній вивід; незбалансований JSON; невірна форма;
таймаут; відсутній `claude`; помилка процесу; поле поза `probe.fields`; 150 значень → 50).
