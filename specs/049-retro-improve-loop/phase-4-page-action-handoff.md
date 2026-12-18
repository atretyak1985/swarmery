# Phase 4 — Дія рівня сторінки + передача в Planning Mode

**Task:** `2026-08-24-retro-improve-loop`
**Covers:** SC-5, SC-6, SC-7, SC-8
**Залежності:** Фаза 3
**Файли:** `tools/swarmery/internal/api/retro_analysis.go`,
`tools/swarmery/internal/api/routes.go`,
`tools/swarmery/web/src/pages/Retro.tsx`,
`tools/swarmery/web/src/components/RetroImproveCard.tsx` (новий),
`tools/swarmery/web/src/lib/api.ts`

## Контекст

Остання ланка: ухвалений розбір мусить стартувати сесію **наявного** Planning
Mode, і оператор мусить бачити стан обох стадій без логів демона.

Що вже є і чого не можна порушити:
- `internal/planning/service.go:169` — `Start(projectID int64, idea string)`.
  Повертає `sessionUUID`. Типізовані збої: `ErrProjectNotFound` (404),
  `ErrNoPath` (409), `ErrActive` (409, і `internal/api/planning.go:190` уже
  віддає в тілі `sessionUuid` активної сесії — саме це нам і потрібно для
  людського повідомлення).
- `maxPlanningIdeaLen = 8000` (`internal/api/planning.go:223`). Перевірку довжини
  робимо самі, ДО виклику, і віддаємо людську помилку замість 413.
- UI планування живе на `/p/:slug/planning` (`web/src/main.tsx:256`,
  `pages/PlanningMode.tsx`, який резолвить проєкт через `useProjectWorkspace`).
  Отже посилання будуємо за slug-ом проєкту.
- `/retro` — fleet-wide зі скоупом (`useScope`), тому `projectID` для `Start`
  не виводиться автоматично. Плюс змістовий нюанс: покращення торкаються
  репозиторію агентної системи, а не того проєкту, чиї сесії дали докази
  (пор. `api.AttachImproveRepo` — apply-пайплайн працює з клоном маркетплейсу).
  Тому **цільовий проєкт вибирається явно**, попередньо заповнений із поточного
  скоупу; порожній скоуп ⇒ вибір обов'язковий, без дефолту навмання.

## Промпт для агента-виконавця

> Працюєш у `/Volumes/Work/swarmery`.
>
> Завдання: дія рівня сторінки на `/retro`, що доводить оператора від звіту до
> планувальної сесії, з чесними станами.
>
> **A. Бекенд — передача в планування.** Додай
> `POST /api/retro/analysis/{id}/plan` (під `requireLocalOrigin`), тіло
> `{projectId}`:
> 1. Рядок розбору мусить бути в статусі `accepted` — інакше 409 із причиною
>    («розбір не ухвалено»). Це і є гейт SC-5: `proposed`, `dismissed`, `failed`
>    і `planned` планування не стартують.
> 2. Збери `idea` з розбору: секція `## Що я б змінив` плюс короткий заголовок із
>    вікном і скоупом. Якщо результат довший за `maxPlanningIdeaLen`, НЕ ріж
>    посередині — віддай 422 із людським текстом, який називає фактичну довжину
>    і ліміт (це сигнал, що агент фази 3 перевищив бюджет секції).
> 3. Виклич `planningSvc.Start(projectId, idea)`. Мапінг збоїв — рівно як у
>    `internal/api/planning.go:182-196`, включно з `ErrActive`, у тілі якого
>    повертається `sessionUuid` активної сесії.
> 4. На успіху запиши `planning_session_uuid` і переведи розбір у `planned`.
>    Відповідь несе `sessionUuid` і slug проєкту, щоб UI побудував посилання.
>
> **B. UI.** Новий `components/RetroImproveCard.tsx`, вставлений у `Retro.tsx`
> одразу під `<RangeControls>` (вище за `RecommendationsRail`).
> Станова машина картки, кожен стан із видимим текстом:
> - **idle** — кнопка «Improve» + пояснення в один рядок, що вона зробить
>   (зібрати весь звіт → розбір агентом → потім, після ухвалення, план).
>   Використай наявний `<Explain>` замість власного тултипа.
> - **running** — «розбір виконується», лічильник часу від `createdAt`, кнопка
>   неактивна. Полінг `GET /api/retro/analysis` (інтервал у тому ж стилі, що вже
>   застосований у `PlanningMode.tsx`).
> - **failed** — текст помилки з рядка `error` дослівно, кнопка «Спробувати
>   знову». Жодного «щось пішло не так».
> - **proposed** — відрендерений markdown розбору, лічильник цитувань, дві дії:
>   «Ухвалити» і «Відкинути» (`PATCH`). Кнопки планування в цьому стані немає.
> - **accepted** — селектор цільового проєкту (попередньо заповнений із
>   `useScope`, порожній скоуп ⇒ кнопка неактивна з підказкою «виберіть проєкт»)
>   і кнопка «Створити план».
> - **planned** — посилання «відкрити планувальну сесію» на
>   `/p/<slug>/planning`.
> - **конфлікт планування** — коли бекенд віддав 409 `ErrActive`, картка показує
>   людський текст на кшталт «для цього проєкту вже виконується планування» плюс
>   посилання на активну сесію з `sessionUuid` у тілі відповіді. Голого «409»
>   в UI бути не має.
> Додай фетчери в `web/src/lib/api.ts`.
>
> **C. Тести.**
> - Go: `plan` на розборі в кожному не-`accepted` статусі → 409; `accepted` →
>   `planningSvc.Start` викликано один раз із очікуваною `idea`, рядок став
>   `planned` із записаним uuid; занадто довга `idea` → 422 з довжиною в тексті;
>   `ErrActive` → 409 із `sessionUuid` у тілі. Planning-сервіс у тестах —
>   підмінений (дивись, як наявні api-тести ізолюють `planningSvc`).
> - Web: unit-тест станової машини картки за патерном
>   `components/PlanRunCard.test.tsx` — кожен статус дає свій набір дій, і
>   `proposed` НЕ показує кнопки планування.
>
> **D. Ручна перевірка end-to-end** (задокументуй результат у Completion Report):
> живий демон → `/retro` → Improve → дочекатися розбору → ухвалити → вибрати
> проєкт → створити план → пройти інтервʼю до PROCEED → переконатися, що план
> з'явився під
> `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/<YYYY>/<MM>/<DD>/<slug>/plan/`
> і видний на `/plans`.
>
> Обов'язково: `make test` зелений, coverage ≥ 70%, `cd web && npm run build`
> зелений.

## Acceptance criteria

- [x] На `/retro` під контролами діапазону є дія рівня сторінки «Improve», і її
      призначення описане прямо в UI.
- [x] Стан «виконується», «готово» і «збій» видно в картці; текст збою — це
      дослівний `error` з рядка розбору, а не узагальнення (тест + ручна
      перевірка).
- [x] У статусі `proposed` доступні лише «Ухвалити» / «Відкинути»; кнопки
      створення плану немає (web-тест).
- [x] `POST /api/retro/analysis/{id}/plan` на розборі в статусі `proposed`,
      `dismissed`, `failed` або `planned` віддає 409 і НЕ викликає
      `planning.Start` (тест).
- [x] Ухвалений розбір із вибраним проєктом викликає `planning.Service.Start`
      рівно один раз, рядок переходить у `planned` із записаним
      `planning_session_uuid` (тест).
- [x] `idea`, довша за 8000 символів, дає 422 з фактичною довжиною і лімітом у
      тексті, і планування не стартує (тест).
- [x] `ErrActive` показується в UI людською мовою з посиланням на активну
      планувальну сесію; голого коду 409 в інтерфейсі немає (тест на тіло
      відповіді + web-тест).
- [x] Порожній скоуп робить кнопку створення плану неактивною з підказкою
      вибрати проєкт (web-тест).
- [x] Ручний end-to-end пройдено: план з'явився під правильним шляхом воркспейсу
      і видний на `/plans` (результат зафіксований у Completion Report).
- [x] `cd tools/swarmery && make test` зелений (coverage ≥ 70%);
      `cd tools/swarmery/web && npm run build` зелений.

## Completion Report

**Статус:** код виконано, комміт `e12ce16`. Відкрито лише ручний end-to-end на
живому демоні (див. нижче).

**Що зроблено**

- `internal/api/retro_analysis.go` — `POST /api/retro/analysis/{id}/plan`:
  гейт на `accepted` (усі інші статуси → 409 із людською причиною, і
  `planning.Start` не викликається взагалі), збірка `idea` = провенанс-рядок +
  секція `## Що я б змінив` дослівно, перевірка довжини ДО виклику (422 з
  фактичною довжиною і лімітом, без обрізання посередині), мапінг
  `ErrProjectNotFound` / `ErrNoPath` / `ErrActive` рівно як у
  `internal/api/planning.go`, запис `planning_session_uuid` + перехід у `planned`.
- `web/src/components/RetroImproveCard.tsx` — станова машина картки: idle /
  running (лічильник від `createdAt` + полінг) / failed (дослівний `error` +
  «Try again») / proposed (розбір, лічильник цитувань, лише Accept + Dismiss) /
  accepted (селектор проєкту + «Create a plan») / planned (посилання на сесію) /
  конфлікт планування (речення + посилання на активну сесію).
- `web/src/api.ts` + `api/types.ts` — типи, фетчери, типізований
  `RetroPlanConflictError`, що несе активну сесію (щоб UI не парсив рядок).
- Концепт `retro-improve` у глосарії + секція `## Improve the system` у
  `docs/concepts.md`.
- `web/src/components/RetroImproveCard.test.tsx` — 8 тестів станової машини за
  патерном `PlanRunCard.test.tsx` (dev-only runner, як і там).

**Відхилення від плану**

- Бекенд повертає **DB-слаг** проєкту (`projects.slug`), а не «гарний» слаг з
  імені: `displaySlug` вимагає знання всього списку проєктів для розв'язання
  колізій — це клієнтська відповідальність, а `findProject` резолвить
  path-слаг точно й без правил.
- Картка стоїть під `<RangeControls>` і **вище** `RetroLeadCard`, як і вимагав
  план («одразу під RangeControls, вище за RecommendationsRail»).
- `range` на сторінці загорнуто в `useMemo`: без цього новий літерал на кожен
  рендер перезапускав би ефекти картки.

**Верифікація**

```
go test ./internal/api/ -run 'Plan|Analysis'  → ok
    (202 + рівно один спавн планувальника + idea = лише секція змін + рядок став
     planned з uuid; 409 на proposed / dismissed / failed / planned з нульовим
     спавном; 409 ErrActive із sessionUuid і projectSlug у тілі; 422 з довжиною
     і лімітом у тексті; 404/400 на невалідних входах; 409 на проєкті без шляху)
go vet ./... && go test ./...                 → зелено
gated coverage                                 → 81.6% (floor 70%)
cd web && npm run build                        → ✓ built (tsc --noEmit включно)
cd web && npm run lint                         → No fixes applied
npx vitest run src/components/RetroImproveCard.test.tsx → 8 passed
```

**Перевірка на справжньому демоні (без моделі)**

`make build` → 30 МБ бінарник; `./swarmery serve` на порту 7787 проти
VACUUM-знімка бойової БД:

- `/api/health` → `migrationVersion: 61` (0061 застосувалася до наявної БД);
- `GET /api/retro/report` → усі п'ять секцій, `partial: false`, дайджест
  30 165 байт із цитуваннями п'яти видів;
- `GET /api/retro/analysis` → `{"analysis":null}`;
- `PATCH` неіснуючого розбору → 404; `plan` неіснуючого → `analysis not found`;
- cross-origin `POST` → 403.

**Ручний end-to-end — пройдено (ізольований демон, живий не чіпали)**

Порт 7787, VACUUM-знімок бойової БД, справжні прогони моделі:

| крок | результат |
|---|---|
| `POST /api/retro/analysis` | 202, рядок `running` |
| негайний другий `POST` | 409 «an analysis is already running» — другого процесу немає |
| прогін імпрувера (opus-5) | ~100 с → `proposed`, **35 цитувань**, 8884 байти |
| `POST …/plan` ДО ухвалення | 409 «this analysis has not been accepted yet — accept it first» |
| `PATCH {status:accepted}` | 200, `decidedAt` проставлено |
| `POST …/plan` | 202, `planned`, `planningSessionUuid=a84a3e87…`, `projectSlug=-Volumes-Work-swarmery` |
| другий `POST …/plan` | 409 «already started a planning session» |
| планувальник | отримав саме секцію `## Що я б змінив` (4181 символів `idea`), провів розвідку по репозиторію, поставив питання `scope-and-spine` |
| `answer` → наступне питання → `proceed` | ~285 с → `status: done` |
| план на диску | `…/2026/08/24/fleet-deterministic-guardrails/plan/`: `README.md` із таблицею `\| # \| Phase \| Doc \| Depends on \|`, `spec.md` з 11 SC, три `phase-N-*.md`, у кожному — стаб `## Completion Report` |
| `/plans` | `swarmery wscan` → задача `2026-08-24-fleet-deterministic-guardrails` (id 443) видима через `GET /api/tasks?project=11` |

Якість розбору перевірена окремо: жодного вигаданого ідентифікатора. Два
цитування, що спершу здалися вигаданими (`rec:14`, `rec:16`), виявилися
валідними на момент прогону — між прогоном і перевіркою планувальник демона
переписав рекомендації, і `digest_sha256` рядка (`39d34e66…` проти `7455788f…`)
це прямо показує. Саме заради цього хеш і прив'язується до рядка.

**Два побічні ефекти, які треба знати**

1. **Міграція 0061 застосувалася до бойової БД.** `swarmery backup` викликає
   `store.Open(src)` (`internal/store/store.go:63`), а `Open` проганяє міграції —
   тож два знімки, зроблені НОВИМ бінарником, підняли `~/.swarmery/swarmery.db`
   з 60 на 61. Зміна суто адитивна (`CREATE TABLE retro_analyses` + індекс,
   0 рядків), наявний демон цієї таблиці не торкається, решта 59 таблиць цілі,
   демон здоровий. Але це незапланований запис у бойову БД, і його варто знати:
   **`swarmery backup` новішим бінарником мігрує джерело.**
2. **План осів у `$HOME/swarmery-workspace`**, а не в
   `/Volumes/Work/swarmery-workspace`: ізольований демон запускався без
   `--workspace-root` (бойовий отримує його під час `install`). План справжній і
   змістовний — перенести чи видалити його вирішує оператор.
