# Phase 4 — Виявлення PR для run_branch
Status: Pending
**Covers:** SC-11, SC-12, SC-13
**Repo:** `/Volumes/Work/swarmery` · **Branch:** призначає демон (`swarm/phase-<id>`); PR-гілка — на розсуд оператора · **Depends on:** — · **Estimate:** L (1 день)
**Verify:** normal
**Review:** on

## Goal

PR/MR, відкритий поза дашбордом для `swarm/phase-<id>`, знаходиться сам (фоновий `landpoll`) або за
кліком («Знайти PR»), записується у фазу, переводить її в `pr_open` — і далі звичайний шлях до
`merged` + авто-тік `[LAND]`.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/repoprovider/provider.go` — метод `FindChangeRequest` в інтерфейсі `Provider` (`:169-180`).
- Modify `tools/swarmery/internal/repoprovider/github/github.go` (+ `github_test.go`) — `gh pr list`.
- Modify `tools/swarmery/internal/repoprovider/gitlab/gitlab.go` (+ тест у пакеті) — `glab mr list`.
- Modify `tools/swarmery/internal/repoprovider/landpoll/landpoll.go` — поле `DiscoverMax`, константи `DefaultDiscoverMax = 5`, `DiscoverMinAge = time.Hour`; прохід `discover` у `RunOnce` (`:161`); `RefreshOne` (`:215`) для ready/pushed; новий sentinel `ErrNoChangeRequestFound`.
- Create `tools/swarmery/internal/repoprovider/landpoll/landpoll_discover_test.go`.
- Modify `tools/swarmery/internal/api/phase_landing_refresh.go` (`:75-120`) — 409 з текстом про гілку, коли нічого не знайдено.
- Modify `tools/swarmery/web/src/pages/plans/PhaseReview.tsx` (+ тест) — кнопка «Знайти PR» для ready/pushed (виклик `refreshPhaseLanding`, `web/src/api.ts:3023`).
- Каталоги `web/src/locales/{en,uk}/plans.po`.

## Implementation Details

```go
// FindChangeRequest returns the change request whose source branch is head: an open
// one first, else the most recently merged; closed-unmerged ones are ignored.
// found=false with a nil error when the host has none.
FindChangeRequest(ctx context.Context, t Target, head string) (ref ChangeRef, found bool, err error)
```

- GitHub: `gh pr list --head <head> --state all --json number,url,state,mergedAt --limit 20` + `--repo` через `repoArg(t.Remote)`, `netCtx`, `p.callEnv(host)`, `Classify(stderr, err)` — як `Status` (`github.go:231-265`).
- GitLab: `glab mr list --source-branch <head> --all --output json` + `-R`, `repoprovider.NetCtx`, `p.glabEnv(host)` — як `Status` (`gitlab.go:268-300`). Перед кодом перевір прапорці у `glab mr list --help` встановленої версії; якщо `--all` відсутній — `--state all` (зафіксуй у звіті).

`landpoll.discover` (після читання pr_open-батчу, той самий «спершу прочитати всі рядки, потім писати»):

```sql
SELECT <selectColumns>, e.run_branch FROM … WHERE COALESCE(e.run_branch,'') <> ''
  AND COALESCE(e.pr_url,'') = '' AND COALESCE(e.pr_number,0) = 0
  AND (e.landing_state = 'pushed' OR (COALESCE(e.landing_state,'none')='none' AND e.run_state='done'))
  AND (e.criteria_land_open > 0 OR e.landing_state = 'pushed')
  AND t.archived_at IS NULL
  AND (e.pr_checked_at IS NULL OR e.pr_checked_at < ?)      -- now - DiscoverMinAge
ORDER BY e.pr_checked_at IS NOT NULL, e.pr_checked_at, e.id LIMIT ?   -- DiscoverMax
```

Провайдер: `Detect` на repo dir (кеш `dets`, як у `read`, `landpoll.go:267-300`), `Factory(d.det.Kind)`.
Результат: не знайдено → `UPDATE … SET pr_checked_at=?` (тротлінг); знайдено →
`UPDATE epic_phases SET landing_state='pr_open', pr_url=?, pr_number=?, pr_provider=?, pr_checked_at=?, landing_error=NULL WHERE id=? AND COALESCE(landing_state,'none') IN ('none','pushed') AND COALESCE(pr_url,'')=''`;
`RowsAffected()==0` ⇒ хтось випередив, нічого не робимо. Після запису — одразу `p.poll(ctx, rowWithRef, dets)`,
щоб злитий PR перейшов у `merged` і `tickLand` (`:354`) спрацював у тому ж тіку. Помилка провайдера —
`stampFailure` (`:404`) як для статусу. Лог: `landpoll: phase %d discovered %s for %s`.
`checked` у `RunOnce` рахує і звернення discover.

`RefreshOne`: стан `pushed` або `none`+`run_state='done'` з `run_branch` ⇒ discover одного рядка (без
тротлінгу `DiscoverMinAge`); не знайдено ⇒ `ErrNoChangeRequestFound` → 409 `no-change-request`, повідомлення
«no open or merged change request for <run_branch> — push and open one from the Review tab».
Інші стани — як зараз (`ErrNoChangeRequest`).

## Copy-paste Agent Prompt

```text
Ти — виконавець фази 4 плану land-criteria-ux. Репозиторій /Volumes/Work/swarmery, ізольований worktree
(шляхи — від кореня worktree). Гілка: `feat/landpoll-pr-discovery` від свіжого main.

Прочитай спершу:
- tools/swarmery/internal/repoprovider/provider.go (:95-180), exec.go (:29-36)
- tools/swarmery/internal/repoprovider/github/github.go (:150-300) + github_test.go (як фейкується Exec)
- tools/swarmery/internal/repoprovider/gitlab/gitlab.go (:160-300) + його тест
- tools/swarmery/internal/repoprovider/landpoll/landpoll.go (весь) + landpoll_test.go, landpoll_land_test.go
- tools/swarmery/internal/api/phase_landing_refresh.go (весь), cmd/swarmery/landpoll.go
- tools/swarmery/web/src/pages/plans/PhaseReview.tsx, LandingStatus.tsx (:90-130)
- README.md (D7, D8) і spec.md цього плану.

Задачі:
1. FindChangeRequest в інтерфейсі + GitHub + GitLab реалізації; тести на фейковому Exec: відкритий з кількох; лише злитий; лише закритий → found=false; порожній список → found=false, err=nil; помилка gh → класифікована; аргументи містять --head/--source-branch і --repo/-R.
2. landpoll discover + тести: ready-фаза з відкритим PR → pr_open з url/number/provider; злитий → merged + [LAND] тікнуто в doc (шаблон landpoll_land_test.go); нічого → лише pr_checked_at; ліміт DiscoverMax; пропуск < DiscoverMinAge; архівований план і фаза без run_branch не опитуються; гонка: рядок, що вже має pr_url, не перезаписується (охоронний UPDATE).
3. RefreshOne + handler: ready/pushed → discover; тест API: знайдено → 200 з landing.state "pr_open"; не знайдено → 409 code no-change-request з назвою гілки.
4. Web: у PhaseReview для landing.state ∈ {ready, pushed} кнопка «Find ${changeShort}» → refreshPhaseLanding → onLanded(); 409 показати conflictSentence/повідомлення; тест.
5. i18n:extract + uk-переклад.

НЕ роби: не відкривай PR сам (discover лише читає); не міняй інтервал landpoll; без міграцій (pr_checked_at перевикористовується, D8);
жодних реальних викликів gh/glab у тестах; без `npx prettier`.

Verify:
- go -C tools/swarmery test -timeout 30m ./internal/repoprovider/...
- go -C tools/swarmery test -timeout 30m ./internal/api/
- go -C tools/swarmery test -timeout 30m -cover ./internal/repoprovider/landpoll/
- make -C tools/swarmery test
- npm --prefix tools/swarmery/web test
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web run i18n:check
- npm --prefix tools/swarmery/web run lint
Падіння поза зачепленими пакетами — перезапусти окремо (`-run '^Name$' -count=1`), у звіт.

TICK CONTRACT: на старті `Status:` → `In progress`. Щойно перевірка задачі пройшла — відредагуй ЦЕЙ doc
(шлях з execution contract) і переведи відповідні `- [ ]` → `- [x]`, одразу, по одній правці. `[LAND]`/`[MANUAL]` —
не твої: не тікай і не виконуй (жодного push/PR/прод). «Готово» — коли відмічено решту. Тоді `## Completion Report`
(≤50 рядків) з обов'язковими **Blocked calls**, **Delegation cost**, однорядковим **What would have made this cheaper**,
виписаними навіть порожніми (формулювання — workspace-plans/resources/plan-format.md). Перед першою правкою — `kind: posterior` у `## Forecast`.

Звіт: гілка, коміти, вивід Verify (включно з % покриття landpoll), відхилення, версія glab і використаний прапорець стану.
```

## Dependencies

Немає. Фаза 5 описує її поведінку в контракті — тому 5 залежить від 4.

## Acceptance Criteria

- [x] `go -C tools/swarmery test -timeout 30m ./internal/repoprovider/github/ ./internal/repoprovider/gitlab/` exit 0 з тестами FindChangeRequest (open > merged, closed ігнор, порожньо = not found без помилки)
- [x] `go -C tools/swarmery test -timeout 30m ./internal/repoprovider/landpoll/` exit 0 з тестами: discover→pr_open, discover злитого→merged+[LAND] тік, ліміт, тротлінг, архів/без run_branch пропущені, охоронний UPDATE
- [x] `go -C tools/swarmery test -timeout 30m -cover ./internal/repoprovider/landpoll/` показує покриття ≥ 70 %
- [x] `go -C tools/swarmery test -timeout 30m ./internal/api/` exit 0 з тестами refresh: знайдено → 200 pr_open; не знайдено → 409 `no-change-request` з назвою гілки
- [x] `PhaseReview.test.tsx` перевіряє кнопку «Find PR» для ready/pushed і її відсутність для pr_open/merged
- [x] `npm --prefix tools/swarmery/web test` exit 0
- [x] `npm --prefix tools/swarmery/web run build` exit 0 і `npm --prefix tools/swarmery/web run i18n:check` exit 0
- [x] `make -C tools/swarmery test` exit 0
- [x] `ls tools/swarmery/internal/store/migrations | sort | tail -1` на гілці = той самий файл, що на main (міграцію не додано)
- [x] [LAND] PR фази злито в main
- [x] [MANUAL] після встановлення демона: PR, відкритий руками для `swarm/phase-<id>` готової фази, з'явився в її Review протягом 10 хв або одразу після «Find PR»

## Notes

Стеля навантаження: ≤ 5 викликів хоста на 10-хв тік від discover + ≤ 20 від статусного проходу (`DefaultMax`, `landpoll.go:57`).

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T19:30:00Z
areas: [internal/repoprovider, internal/repoprovider/landpoll, internal/api, web/src/pages/plans]
files: [tools/swarmery/internal/repoprovider/provider.go, tools/swarmery/internal/repoprovider/github/github.go, tools/swarmery/internal/repoprovider/gitlab/gitlab.go, tools/swarmery/internal/repoprovider/landpoll/landpoll.go, tools/swarmery/internal/api/phase_landing_refresh.go, tools/swarmery/web/src/pages/plans/PhaseReview.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["glab mr list flags differ by version", "single-connection store: writing while the discover cursor is open deadlocks", "merged-discovery ticks [LAND] in old docs"]
confidence: 0.65
```

## Completion Report

**Що зроблено.** `Provider.FindChangeRequest` для GitHub (`gh pr list --head <branch> --state all`) і GitLab (`glab mr list --source-branch <branch> --all`; glab 1.99.0 має `--all`) плюс чиста `repoprovider.PickChangeRequest` (відкритий → найсвіжіший злитий; закриті без злиття ігноруються). landpoll `RunOnce` отримав discover-прохід: ≤ `DiscoverMax`=5 фаз за тік, кожна ≤ 1 раз на `DiscoverMinAge`=1 год (через `pr_checked_at`), запис охоронним UPDATE, одразу читання статусу — злитий PR доходить до `merged` і тікає `[LAND]` у тому ж тіку. `RefreshOne` теж шукає PR; не знайдено → `ErrNoChangeRequestFound` → 409 `no-change-request` з назвою гілки. У Review — кнопка «Find PR/MR». Після рецензії: фонова помилка пошуку лише тротлить і логує (не пише `landing_error`); `ChangeStatus.MergedAt` (`json:"-"`) з gh/glab → `landed_at` = час злиття; підпис кнопки з нейтральним відкатом; оновлено коментар `runconflict.go`.

**Файли / коміти.** `41acda6d` (фаза) + `92f6ec6f` (fix round 1) → злито в `feat/land-ux`, **PR #622** (https://github.com/atretyak1985/swarmery/pull/622). Зачеплено `repoprovider/provider.go`, `github/github.go`, `gitlab/gitlab.go` (+ тести, фікстура), `landpoll/landpoll.go` (+ `landpoll_discover_test.go`), `api/phase_landing_refresh.go` (+ тест), `api/runconflict.go`, `plans/PhaseReview.tsx` (+ тест), `locales/{en,uk}/plans.po`. Міграцій немає.

**Перевірка.** Fix round: `go test -cover ./internal/repoprovider/... ./internal/api/` ok, landpoll **91.0%**; `make test` exit 0; web 1132/1132; build / i18n:check / lint exit 0. Гілка інтеграції `feat/land-ux` (фази 1–4 + свіжий main): `make build` exit 0, `make test` 111 пакетів ok exit 0, web 108 файлів / 1152 тести, i18n:extract без diff, i18n:check ok, найновіша міграція `0119_plain_summaries.sql` (з main). Рецензія: перша — FAIL (Important: фонова помилка лишала «липкий» `landing_error` і могла тримати банер авторизації); повторна після фіксу — PASS.

**Відхилення.** Тести провайдерів — у нових `find_test.go`; додано `PickChangeRequest`/`FoundChange`; refresh повертає 200 `pr_open` з `landing.error`, якщо перше читання статусу після знаходження впало; переписано `TestLandingRefreshNoChangeRequestIs409`; «нічого не знайдено» у вебі — через `findMissSentence` (без зміни `PhaseLandErrorCode`); тіло 409 несе `branch`; виправлення `MergedAt` зачепило провайдери поза переліком плану.

**Відкладено.** `[LAND]` — злиття #622. `[MANUAL]` — після встановлення демона з цієї гілки: PR, відкритий руками для `swarm/phase-<id>`, з'являється в Review за ≤ 10 хв або після «Find PR». Неблокуюче: ручний Find з `not-authenticated` усе ще пише `landing_error` до наступної посадки; парсинг GitLab `merged_at` не звірено з реальним виводом glab.

**Blocked calls.** У виконавців guard ізоляції відхилив `git -C <path>`, `git -C .` і heredoc-правки — переписано plain-формою чи Edit. У контролера guard-pack заборонив `cd` у `/Volumes/Work/swarmery-wt/land-ux` (поза коренями проєкту) — гейти запущено за абсолютними шляхами. Паралельний `npm test` упав, бо `make build` робив `npm ci` у тому ж дереві, — перезапущено після збірки.

**Delegation cost.** Виконавець фази ≈ 42 хв, 233k токенів; рецензент ≈ 2.5 хв, 113k; fix-виконавець ≈ 15 хв, 151k; повторна рецензія ≈ 1 хв, 54k.

**What would have made this cheaper.** Фазовий doc, що одразу казав би: наявний `TestLandingRefreshNoChangeRequestIs409` стверджує, що none/pushed не йдуть на хост, а фонова помилка не повинна писати `landing_error`.
