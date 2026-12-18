# Phase 1 — Експорт повного retro-звіту + детермінований дайджест

**Task:** `2026-08-24-retro-improve-loop`
**Covers:** SC-1, SC-2
**Залежності:** —
**Файли:** `tools/swarmery/internal/api/retro_report.go` (новий),
`tools/swarmery/internal/api/routes.go`,
`tools/swarmery/internal/retrodigest/` (новий пакет),
`tools/swarmery/web/src/lib/api.ts` (типи + фетчер)

## Контекст

Дані звіту вже є, але розкидані по чотирьох ендпоінтах плюс рекомендації:
`GET /api/retro/agents`, `/friction`, `/lessons`, `/tasks`, `/recommendations`
(усі в `internal/api/retro.go`, роути — `internal/api/routes.go:102-108`).
Агенту-імпруверу і майбутньому UI потрібен один виклик, а планувальнику —
компактний текст.

Два різні артефакти, які не можна плутати:
- **звіт** (JSON) — повний, для UI та для побудови промпту;
- **дайджест** (markdown) — детермінований, для промпту імпрувера (до 30 КБ, як
  `bundleCap` в `internal/improve/bundle.go`) і для `idea` планувальника (до
  8000 символів, `maxPlanningIdeaLen` в `internal/api/planning.go:223`).

## Промпт для агента-виконавця

> Працюєш у `/Volumes/Work/swarmery`, модуль `tools/swarmery`.
>
> Завдання: додати один ендпоінт, який віддає повний retro-звіт за вікно й скоуп,
> і детермінований markdown-дайджест цього звіту.
>
> 1. Прочитай `internal/api/retro.go` — зрозумій, як `retroAgents`,
>    `retroFriction`, `retroLessons`, `retroTasks`, `retroRecommendations`
>    парсять вікно (`parseRange`) і скоуп (`scopeFilter`), і які DTO вони
>    віддають. Прочитай `internal/improve/bundle.go` — це зразок того, як у цьому
>    репозиторії роблять обмежений за розміром дайджест доказів.
> 2. Створи `internal/api/retro_report.go` з методом `Handler.retroReport`, який
>    за тими самими `parseRange`/`scopeFilter` збирає **одну** структуру
>    `retroReportDTO` з п'ятьма секціями: `agents`, `friction`, `lessons`,
>    `tasks`, `recommendations`. Перевикористовуй наявні хелпери — НЕ дублюй SQL.
>    Секція, чий запит упав, не має валити весь звіт: логуй і віддавай її як
>    порожню з полем `partial: true` у відповіді.
> 3. Створи новий пакет `internal/retrodigest`. Він НЕ знає про `database/sql`:
>    приймає plain-структури (визнач їх у пакеті й конвертуй у них на боці
>    `api`), віддає markdown. Публічний контракт:
>    `func Build(r Report, limit int) (md string, truncated bool)`.
>    Вимоги:
>    - детермінізм: стабільне сортування всього (агенти — за впливом, далі за
>      іменем; рекомендації — за правилом, далі за `dedup_key`); жодних мап в
>      ітерації без сортування ключів; жодного часу «зараз» усередині —
>      вікно передається як поле.
>    - кожен рядок доказу несе стабільний ідентифікатор цитування у формі
>      `[E:<kind>:<id>]`, де `kind ∈ {agent, rec, error_group, session, task,
>      lesson}` — саме на нього посилатимуться твердження розбору у фазі 3.
>    - обрізання: при перевищенні `limit` секції відкидаються з найменш
>      пріоритетної, і в кінець дописується явний маркер
>      `_(digest truncated: N sections omitted)_`; повернений `truncated` — true.
>      Обрізаний дайджест НІКОЛИ не перевищує `limit`.
> 4. Зареєструй роут `mux.HandleFunc("GET /api/retro/report", h.retroReport)`
>    поруч із рештою retro-роутів у `internal/api/routes.go` (це читання —
>    `requireLocalOrigin` не потрібен, як і в сусідніх GET-ах). Відповідь містить
>    `report`, `digest` (побудований із лімітом 30720) і `digestTruncated`.
> 5. Тести:
>    - `internal/retrodigest/digest_test.go` — детермінізм (двічі поспіль
>      байт-ідентично), наявність маркерів цитування, обрізання під ліміт 8000 і
>      під штучно малий ліміт, порожній звіт не панікує.
>    - `internal/api/retro_report_test.go` — на засіяній тестовій БД (патерн
>      наявних тестів у `internal/api`) звіт містить усі п'ять секцій, а падіння
>      однієї секції дає `partial: true`, а не 500.
> 6. Додай типи й фетчер у `web/src/lib/api.ts` (`fetchRetroReport`) — без змін
>    UI, вони знадобляться у фазах 2 і 4.
>
> Обов'язково: `make test` зелений, gated coverage ≥ 70%, `cd web && npm run build`
> зелений. Не торкайся `internal/improve` і `internal/planning` у цій фазі.

## Acceptance criteria

- [x] `GET /api/retro/report?from=&to=&project=` віддає JSON із секціями
      `agents`, `friction`, `lessons`, `tasks`, `recommendations` за те саме
      вікно й скоуп, що й наявні окремі ендпоінти.
- [x] Падіння однієї секції дає `partial: true` і порожню секцію, а не 500 на
      весь звіт (перевірено тестом).
- [x] `retrodigest.Build` двічі поспіль на тому самому вході дає байт-ідентичний
      результат (перевірено тестом).
- [x] Кожен доказовий рядок дайджесту несе ідентифікатор цитування
      `[E:<kind>:<id>]` (перевірено тестом на всіх шести видах).
- [x] `retrodigest.Build(r, 8000)` ніколи не повертає більше за 8000 символів і
      при обрізанні дописує явний маркер та повертає `truncated == true`
      (перевірено тестом).
- [x] Порожній звіт (жодного агента, жодної рекомендації) не панікує і дає
      осмислений markdown (перевірено тестом).
- [x] `cd tools/swarmery && make test` зелений; coverage ≥ 70%.
- [x] `cd tools/swarmery/web && npm run build` зелений.

## Completion Report

**Статус:** виконано. Комміт `8ec3a53` у гілці `feat/retro-improve-loop`.

**Що зроблено**

- `internal/api/retro.go` — п'ять хендлерів (`retroAgents`, `retroFriction`,
  `retroLessons`, `retroTasks`, `retroRecommendations`) розділені на тонкі
  HTTP-обгортки + build-функції (`buildRetroAgents`, `buildRetroFriction`,
  `buildRetroLessons`, `buildRetroTasks`, `buildRetroRecommendations`).
  Жодного дубльованого SQL: звіт викликає ті самі функції. Поведінка не
  змінилась — наявні тести `internal/api` зелені без правок.
- `internal/api/retro_report.go` — `GET /api/retro/report`, `retroReportDTO`
  з п'ятьма секціями, `partial` + `partialSections`, `reportToDigest`
  (явний мапінг DTO → плоскі структури, включно з витягом `session_ids` із
  advisor-evidence), відповідь несе `digest`, `digestTruncated`, `digestSha256`.
- `internal/retrodigest/` — новий пакет без `database/sql`:
  `Build(Report, limit) (string, bool)`, шість видів цитувань, тотальне
  сортування, жодного читання годинника, обрізання цілими секціями від
  найменш пріоритетної (tasks → lessons → friction → agents → recommendations)
  з маркером `_(digest truncated: N sections omitted)_` і rune-safe hard cut
  на випадок, коли навіть хедер не влазить.
- `web/src/api/types.ts` + `web/src/api.ts` + `web/src/mock/data.ts` —
  `RetroReport`/`RetroReportResp`, `fetchRetroReport`, мок. UI не змінено.

**Відхилення від плану**

- Ліміт міряється в **байтах**, не символах: `internal/api/planning.go:173`
  перевіряє `len(body.Idea)`, тож байтовий бюджет — єдиний, що гарантує
  проходження гейта на кирилиці. Записано в докстрингу `Build`.
- Веб-типи лежать у `web/src/api.ts` + `web/src/api/types.ts`, а не в
  `web/src/lib/api.ts` (такого файлу в репозиторії немає).
- Хедер дайджесту містить шаблон маркера `[E:kind:id]` як інструкцію моделі —
  це навмисно не цитований id, і тест грамоти сканує лише секції.

**Верифікація**

```
go vet ./...                                    → чисто
go test ./internal/retrodigest/                 → ok
go test ./internal/api/ -run 'RetroReport|...'  → ok
go test ./...                                   → зелено, окрім flaky
    internal/usage TestReadKeychainCreds (5s timeout під паралельним
    навантаженням; поодинці зелений і тут, і на чистому main — не наша зміна)
gated coverage (excl. cmd/swarmery, web, internal/docsfs) → 81.7% (floor 70%)
cd web && npm run build                         → ✓ built
```

---

### Доповнення після перевірки на реальних даних (комміт `df4fb67`)

Прогін ендпоінта проти знімка бойової БД (не фікстури) виявив справжній дефект
початкової схеми обрізання: при 41 відкритій рекомендації секція
`recommendations` з'їдала весь 30-КБ бюджет, і friction, lessons та estimation
відкидалися **цілком, у кожному вікні, мовчки**. Імпрувер структурно ніколи не
побачив би дошку тертя, заради якої його й роблять.

Виправлено: секції отримують **справедливі частки** бюджету — секція, що влазить
у свою частку, віддає надлишок іншим, тож короткі секції лишаються цілими, а
довгі ріжуться **по елементах**, і кожна урізана секція закінчується явним
`_(N more X omitted)_`. Відкидання цілої секції лишилося останнім засобом — на
випадок, коли не влазить навіть заголовок.

На тому самому знімку: 30 165 байт, усі п'ять секцій, усі 25 агентів, усі 10
груп помилок, обидві задачі, і одна чесна примітка про 6 рекомендацій, що не
влізли (35 відрендерено + 6 пропущено = 41, сходиться точно).

Тести оновлено під новий контракт: додано `TestNoSectionStarvesTheOthers`
(регресія, що це спричинила), `TestASlightOverflowTrimsItemsRatherThanSections`
і `TestATightLimitDropsSectionsLeastImportantFirst`.
