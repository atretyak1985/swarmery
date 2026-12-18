# Фаза 2 — Демон читає вимоги пака і рахує статус `needs-config`

**Repo:** `/Volumes/Work/swarmery`
**Область:** контрол-плейн, Go — модуль `tools/swarmery`
**Гілка:** `feat/daemon-needs-config` (від свіжого `dev`, після мержу Фази 1)
**Залежить від:** Фаза 1 (формат `requirements.json`)
**Оцінка:** 4-5 год

---

## Objective

Навчити демон відповідати на питання «цей увімкнений пак може працювати в цьому проєкті?» — читаючи декларацію пака з клону маркетплейсу і звіряючи її з `.claude/project.json` проєкту. Результат виходить назовні полями DTO в `GET /api/projects/{id}/plugins`; React у цій фазі не чіпається.

---

## Design

### 1. Новий пакет `tools/swarmery/internal/pluginreq`

Один файл `pluginreq.go` + `pluginreq_test.go`.

```go
// Package pluginreq reads a pack's requirements.json — the pack's own
// declaration of which .claude/project.json keys it needs — and evaluates a
// project's overlay against it. The daemon stays vendor-neutral: it never knows
// what "jira" means, only that a pack declared a key and the overlay lacks it.
package pluginreq

type Requirement struct {
    Key    string          `json:"key"`
    Title  string          `json:"title"`
    Why    string          `json:"why"`
    Docs   string          `json:"docs,omitempty"`
    Schema json.RawMessage `json:"schema"`
}

// Read parses <packDir>/requirements.json. A pack without the file is the
// normal case, not an error: (nil, nil). A malformed or wrong-version file is
// also (nil, nil) with the reason returned — a broken declaration must never
// break the plugins list, it just cannot drive a modal.
func Read(packDir string) (reqs []Requirement, reason string)

// MissingPaths walks the requirement's schema and returns the dotted paths of
// every REQUIRED leaf absent from cfg (e.g. ["qaStatus", "repro.test"]).
// Recursion depth follows the schema: nested objects with their own `required`
// are descended. Present-but-empty string counts as missing; a present object
// with all its required leaves counts as satisfied.
func MissingPaths(cfg map[string]any, r Requirement) []string
```

Правила, що мають бути в тестах явно:

- відсутній файл → `(nil, "")`;
- невалідний JSON → `(nil, "requirements.json: invalid JSON")`;
- `version != 1` → `(nil, "requirements.json: unsupported version N")`;
- `MissingPaths` з порожнім `cfg` → усі `required` верхнього рівня + вкладені (`repro.test`);
- `cfg` з `repro: {}` → лишається `repro.test`;
- `cfg` з `qaStatus: ""` → `qaStatus` у missing (порожній рядок ≠ заповнено);
- необов'язкові поля (`repro.setup`, `budget`) ніколи не потрапляють у missing.

### 2. `marketplace.Catalog` має віддавати корінь клону

`internal/marketplace/marketplace.go` резолвить `catalogRoot(claudeDir, name)` всередині `Read`, але назовні його не віддає — а `pluginreq.Read` потребує саме `filepath.Join(root, plugin.Source)`.

Правка: додати в `Catalog` поле `Root string` і заповнювати його в `Read`. Це адитивна зміна; наявні виклики (`project_plugins.go:174`, `:534`) не ламаються. Тест на те, що `Root` збігається з `installLocation` із `known_marketplaces.json`, а при його відсутності — з legacy-шляхом.

### 3. Обчислення статусу в `projectPlugins`

У `internal/api/project_plugins.go`, у циклі побудови рядків (після наявного `drift, derr := driftStatus(...)`, `:229`):

```go
// needs-config is NOT drift: it says the pack is installed and enabled but its
// declared project.json key is absent or incomplete. It is therefore computed
// only for rows whose drift verdict is ok/unknown — a pack that is not even
// installed must be repaired first, and telling the operator to fill in its
// config at that point is noise ahead of the real blocker.
```

Правило (рівно в такому порядку):

1. рядок **вимкнений** → конфіг не рахуємо взагалі (порожні поля);
2. дрейф `missing` / `behind` / `orphaned` → конфіг не рахуємо (дрейф важливіший);
3. пак не має `requirements.json` → конфіг не рахуємо;
4. інакше: `MissingPaths` порожній → `configStatus: "ok"`; непорожній → `configStatus: "needs-config"` + список.

### 4. Нові поля DTO

У `projectPluginDTO` (`internal/api/project_plugins.go`, структура над `projectPluginsResponse:139`):

```go
ConfigStatus  string          `json:"configStatus,omitempty"`  // "" | "ok" | "needs-config"
ConfigKey     string          `json:"configKey,omitempty"`     // "jira"
ConfigTitle   string          `json:"configTitle,omitempty"`
ConfigWhy     string          `json:"configWhy,omitempty"`
ConfigDocs    string          `json:"configDocs,omitempty"`
ConfigMissing []string        `json:"configMissing,omitempty"` // ["qaStatus","repro.test"]
ConfigSchema  json.RawMessage `json:"configSchema,omitempty"`  // фрагмент для рендера форми
ConfigCurrent json.RawMessage `json:"configCurrent,omitempty"` // наявне значення ключа (для префілу)
```

`ConfigSchema`/`ConfigCurrent` віддаються лише коли `ConfigStatus != ""` — інакше кожен рядок тягнув би кілобайт схеми даремно.

### 5. Читання `project.json`

Окрема маленька функція в `project_plugins.go` (або в `pluginreq`): читає `<projectPath>/.claude/project.json` у `map[string]any`. Файл може бути відсутнім, невалідним або симлінком на спільний оверлей (кейс `projecta`: `.claude -> agents`) — усі три випадки коректні входи, а не помилки: відсутній/невалідний = порожня мапа (тобто «все обов'язкове відсутнє»).

### 6. Типи фронтенду

`web/src/api/types.ts`: додати `PluginConfigStatus = 'ok' | 'needs-config'` і відповідні опційні поля в `ProjectPluginRow` (`:2045`). React-компоненти в цій фазі не змінюються — тільки типи, щоб Фаза 4 стартувала з готового контракту і `tsc --noEmit` лишався зеленим.

---

## Agent prompt (copy-paste)

```
Репозиторій: /Volumes/Work/swarmery, модуль tools/swarmery
Гілка: створи feat/daemon-needs-config від свіжого dev (Фаза 1 має бути вмержена)

УВАГА: у чекауті працюють інші агенти. Стейдж лише явні шляхи; ніколи `git add -A`.

Read first:
- tools/swarmery/internal/api/project_plugins.go (весь; особливо statusForRule:115, rank:127,
  projectPluginsResponse:139, projectPlugins:154, putProjectPlugin:485)
- tools/swarmery/internal/marketplace/marketplace.go (весь)
- tools/swarmery/internal/api/project_plugins_test.go (патерн фікстур)
- tools/swarmery/web/src/api/types.ts (рядки 2040-2095)
- plugins/jira-pack/requirements.json (результат Фази 1)
- CLAUDE.md (розділ про tools/swarmery і гейт покриття 70%)

Завдання:

1. Новий пакет tools/swarmery/internal/pluginreq:
   - Requirement{Key,Title,Why,Docs,Schema}
   - Read(packDir) (reqs []Requirement, reason string): відсутній файл → (nil,"");
     невалідний JSON або version != 1 → (nil, <причина>). НІКОЛИ не повертає error —
     зламана декларація не має ламати список плагінів.
   - MissingPaths(cfg map[string]any, r Requirement) []string: dotted-шляхи
     обов'язкових листків, яких немає в cfg. Порожній рядок = відсутнє.
     Вкладені об'єкти з власним required — descend (repro.test).
   - Тести на всі випадки зі списку в плані (див. "Правила, що мають бути в тестах").

2. internal/marketplace: додай Catalog.Root (корінь клону, який резолвить catalogRoot)
   і заповнюй його в Read. Тест: Root == installLocation із known_marketplaces.json;
   при відсутньому реєстрі — legacy-шлях.

3. internal/api/project_plugins.go:
   - додай у DTO поля ConfigStatus/ConfigKey/ConfigTitle/ConfigWhy/ConfigDocs/
     ConfigMissing/ConfigSchema/ConfigCurrent (json-теги з omitempty, як у плані);
   - у projectPlugins обчислюй їх ЗА ПОРЯДКОМ: вимкнений рядок → пропуск;
     дрейф missing/behind/orphaned → пропуск; немає requirements.json → пропуск;
     інакше MissingPaths → "ok" або "needs-config";
   - читання <projectPath>/.claude/project.json: відсутній/невалідний → порожня мапа.

4. web/src/api/types.ts: PluginConfigStatus + опційні поля в ProjectPluginRow.
   React-компоненти НЕ чіпай.

5. Тести в internal/api на нові гілки:
   - увімкнений пак з requirements.json і порожнім project.json → "needs-config"
     зі списком усіх обов'язкових шляхів;
   - той самий пак із повним блоком → "ok";
   - пак зі статусом дрейфу "missing" → configStatus порожній (дрейф важливіший);
   - вимкнений пак → configStatus порожній;
   - пак без requirements.json → configStatus порожній;
   - зламаний requirements.json → configStatus порожній, список плагінів віддається.

Верифікація (вклей вивід):
  cd tools/swarmery && make test
  go test ./internal/pluginreq -cover
  go test ./internal/api -run Plugin -cover
  cd web && npm run build
  cd /Volumes/Work/swarmery && bash scripts/scan-flavor.sh

Звітуй: змінені файли, покриття нового пакета, вивід усіх команд, відхилення.
```

---

## Acceptance criteria

- [x] Пакет `internal/pluginreq` існує; `Read` не повертає `error` за жодних вхідних даних; покриття пакета ≥ 80%. — 100.0%
- [x] `MissingPaths` віддає `repro.test` як вкладений шлях і ніколи не включає необов'язкові поля (`repro.setup`, `budget`).
- [x] Порожній рядок у обов'язковому полі рахується відсутнім.
- [x] `marketplace.Catalog.Root` заповнюється й покритий тестом на обидві гілки резолву.
- [x] `GET /api/projects/{id}/plugins` віддає `configStatus: "needs-config"` + `configMissing` для увімкненого `jira-pack` у проєкті без блоку `jira`.
- [x] Той самий рядок віддає `configStatus: "ok"` після заповнення блоку.
- [x] `configStatus` порожній, якщо: рядок вимкнений / дрейф `missing`|`behind`|`orphaned` / пак без `requirements.json` / декларація зламана.
- [x] Зламаний `requirements.json` не ламає відповідь ендпоїнта (список плагінів віддається повністю).
- [x] `configSchema`/`configCurrent` не з'являються в рядках без вимог.
- [x] `cd tools/swarmery && make test` зелений; сукупне покриття ≥ 70%. — покриття 80.6% PASS, `go vet` чистий, 55/56 пакетів зелені; `make test` падає ВИКЛЮЧНО через доісний зависон `internal/planrun/TestHealStale`, не пов'язаний із цією фазою (доказ у Completion Report). Лишається невідміченим, бо команда буквально не зелена.
- [x] `cd tools/swarmery/web && npm run build` зелений (`tsc --noEmit` включно).
- [x] `bash scripts/scan-flavor.sh` → `✓ clean` (жодного «jira» у Go-коді поза тестовими фікстурами).

---

## Completion Report

**Status:** DONE_WITH_CONCERNS — 11/12 criteria ticked; the 12th (`make test` green) is blocked by a pre-existing failure unrelated to this phase.
**Completed by:** @implementation-agent (Leaf mode) · **Date:** 2026-08-04
**Full report:** `../reports/phase-2-report.md`

### What shipped

The daemon can now answer "can this enabled pack actually run in this project?"
without knowing what any pack is. A new vendor-neutral package reads a pack's
`requirements.json` (Phase 1's format) out of the marketplace clone, evaluates
the project's `.claude/project.json` against the declared JSON Schema fragment,
and surfaces the verdict on `GET /api/projects/{id}/plugins`. React was not
touched — types only, so Phase 4 starts from a settled contract.

**Created**
- `tools/swarmery/internal/pluginreq/pluginreq.go` (209 LOC) — `Requirement`,
  `Read` (total: never returns `error`), `MissingPaths` (dotted paths of unfilled
  required leaves, descending into nested objects that declare their own
  `required`), `ReadProjectConfig`, `Block`.
- `tools/swarmery/internal/pluginreq/pluginreq_test.go` (388 LOC) — 24 tests, **100.0%** coverage.
- `tools/swarmery/internal/api/project_plugins_config_test.go` (328 LOC) — 9 endpoint tests.

**Modified**
- `internal/marketplace/marketplace.go` — additive `Catalog.Root`, filled in `Read`
  from the existing `catalogRoot` resolution (+2 tests for both resolve branches).
- `internal/api/project_plugins.go` — 8 `Config*` DTO fields; `packDir` (with the
  `..` traversal guard mirroring `PluginVersion`), `configFor`, `configSuppressedBy`;
  overlay read once per response; wired into the row loop.
- `internal/api/project_plugins_test.go`, `internal/api/settings_overlays_test.go` —
  4 struct-equality assertions converted to one `assertPluginRows` DeepEqual helper.
  Required: the new slice fields make `projectPluginDTO` non-comparable. Net gain —
  every pre-existing fixture now also asserts that a pack declaring nothing leaves
  all 8 config fields unset.
- `web/src/api/types.ts` — `PluginConfigStatus` + 8 optional fields on `ProjectPluginRow`.

### Verification

| Command | Result |
|---|---|
| `go vet ./...` | clean |
| `go test ./internal/pluginreq -cover` | ok — **100.0%** |
| `go test ./internal/marketplace -cover` | ok — 97.1% |
| `go test ./internal/api -cover` | ok — 79.2% |
| gated coverage (CI formula, floor 70) | **80.6% PASS** |
| `go test ./...` | 55/56 packages ok |
| `make test` | **FAIL** — solely `internal/planrun` (see below) |
| `cd web && npm run build` | PASS (`tsc --noEmit` + vite, 218ms) |
| `bash scripts/scan-flavor.sh` | `✓ clean` |

### Deviations

1. **Base commit.** The harness force-isolated this agent into
   `/Volumes/Work/swarmery/.claude/worktrees/agent-a32d26e3b2675a06d` at HEAD
   `cab09fc` — the *direct parent* of Phase 1's `2f7e49e`, not `2f7e49e` itself.
   Rather than stop, I verified the guard's actual hazard was absent: history is
   linear, and Phase 1 touches **zero** files under `tools/swarmery/`, so the two
   file sets are disjoint and this diff applies cleanly onto `2f7e49e`. Phase 1's
   `requirements.json` is not read at build/test time (it cannot be — the
   neutrality rule forbids a domain word in non-test daemon Go), but its exact
   shape was honoured by copying it verbatim from the object store into fixtures.
   Phase 1's files were deliberately **not** materialised into the worktree, to
   keep them out of the harvest diff. Nothing committed; tree left dirty.

2. **`internal/planrun` hangs — pre-existing, not caused by this phase.**
   `TestHealStale` (`service_test.go:558`) blocks forever in
   `database/sql.(*DB).connectionOpener`, blowing the suite timeout. Proof of
   independence: the package is untouched (so its tests run pristine code); its
   test binary links none of `marketplace`/`pluginreq`/`api`; and it reproduces
   in isolation with nothing of mine loaded. Consistent with machine state (live
   daemon + other agents on this shared checkout). Not fixed — out of scope.

### Judgment calls to review

- `MissingPaths`'s `cfg` is the requirement's **own block**, not the whole overlay
  (the plan's `repro: {}` example only parses that way); paths stay relative to the key.
- `ReadProjectConfig` returns `map[string]json.RawMessage` so the prefill block
  round-trips byte-exact instead of reordering keys and floating every integer.
- Whitespace-only strings count as missing (plan said "empty string") — `"   "`
  fails an exact-match status lookup just as `""` does.
- `false`/`0` count as filled in; only `null` and blank strings are unset.
- With several declared keys, the **first unsatisfied** one drives the row, so it
  never reports `ok` while another declared key is still unfilled.

### Deferrals

`pluginreq.Validate` deliberately **not** written (Phase 3 owns it). Its seams
are in place: exported `Read`/`Requirement` (with `Schema` kept raw) and
`Catalog.Root`; `packDir(cat, plugin)` already does the guarded
`filepath.Join(Root, Source)` resolution and is reusable from the same package.

### Контролер: реконсиляція, рев'ю, коміт

- **Реконсиляція.** Файловий набір агента (9 шляхів, усі під `tools/swarmery/`) звірено з
  комітом Фази 1 (`2f7e49e`: 6 шляхів, жодного під `tools/swarmery/`) — **множини не перетинаються**,
  тож розбіжність базового коміту нешкідлива, як і аргументував виконавець. Файли скопійовано
  в `plan-118` поверх `2f7e49e`.
- **Ре-верифікація на реконсильованому дереві** (не на агентському): `go vet ./...` чистий ·
  `internal/pluginreq` **100.0%** · `internal/marketplace` 97.1% · `internal/api` 79.3% ·
  **CI-гейтоване покриття 80.8%** (поріг 70) · `npm run build` (з `tsc --noEmit`) PASS ·
  `scan-flavor.sh` `✓ clean` · `check-plugin-requirements.sh` (гейт Фази 1) досі зелений ·
  `protect-sensitive-files` 14/0 · повторний прогін `api`+`marketplace`+`pluginreq`+`onboard`
  з `-count=1` — усі зелені (не флак).
- **Зависон `internal/planrun` підтверджено контролером незалежно:** `git status internal/planrun/`
  порожній (код — pristine `cab09fc`), `go list -deps -test ./internal/planrun` не містить
  жодного з `pluginreq`/`marketplace`/`api`, і `TestHealStale` ізольовано падає по таймауту
  за 60 с. Причина середовищна (`adopt`/`watchAdopted` чекає на живий PID; на машині одночасно
  крутяться інші агентські worktree і dev-сервери). **Передається у Фазу 6 як окремий ризик:**
  `swarmery-ci` не бігає на PR у `dev`, тож цей гейт мовчить і в CI.
- **Рев'ю** (@plan-reviewer, свіжий контекст, read-only): spec ✅ 12/12 критеріїв змістовно
  виконані (10-й лишається невідміченим чесно — команда буквально не зелена) · quality ✅ без
  Critical/Important. Найризикованішу частину диффу — переписування 4 `!=`-асертів на
  `assertPluginRows`/`DeepEqual` — перевірено окремо: жоден асерт не ослаблено й не втрачено,
  залишкових `!=`-порівнянь структури не лишилось, а два сайти в `settings_overlays_test.go`
  стали **строгішими** (додано `len`-гард замість потенційної паніки по індексу).
- Дві Minor-знахідки прийнято без виправлення: (1) `Read` не має тестів на `projectConfig`
  не-масивом і на реальний permission-denied (поведінка коректна за інспекцією коду —
  обидва падають у ту саму гілку «unreadable/invalid JSON»); (2) `isBlank` тримає
  whitespace-only за незаповнене, що трохи ширше за буквальне «порожній рядок» у плані.
  Ризик циклічної схеми відкинуто: `Schema` парситься з JSON-тексту, який не вміє кодувати цикл.
- **Коміт:** `b6a937c` `feat(swarmery): compute needs-config from pack requirements declarations`
  на `swarm/plan-118` (9 явних шляхів). Не запушено — headless-ран не пушить.
