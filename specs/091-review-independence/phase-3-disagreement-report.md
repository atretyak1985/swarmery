# Phase 3 — Сигнали незгоди у звіті фазових запусків
Status: Done
**Covers:** SC-10, SC-11, SC-12, SC-13
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/phasereport-disagreement` · **Depends on:** — · **Estimate:** 1 день (M)
**Verify:** normal
**Review:** off
**Effort:** high
**Depends on decisions:** D-1, D-3

## In plain words

Щоб зрозуміти, чи перевірки справді незалежні, потрібна цифра, а її зараз немає. Ця фаза додає у наявний звіт про фазові запуски три речі. Перша: як часто перше рев'ю щось знаходить, а як часто пропускає роботу без жодного зауваження. Друга: як часто рев'ювер і верифікатор дивляться на той самий код і кажуть протилежне. Третя: скільки фаз, які пройшли обидві перевірки, потім усе одно довелося повертати на доробку — це прямий доказ, що згода була хибною. Звіт уже вміє порівнювати два періоди, тож цифри «до» і «після» сліпих входів можна буде покласти поруч. Порогу тривоги поки немає: спершу треба побачити реальні числа.

## Goal

`phasereport.Build` повертає нові рядки трьох сигналів, пораховані читанням `phase_reviews`, `verification_runs` і `phase_reopens`; вкладка «Phase runs» підсвічує розбіжності; `swarmery phase-report` друкує ті самі рядки.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/phasereport/report.go` — константи ключів (`:44`), список кроків у `Build` (`:188`), три нові методи `builder` після `reopens` (`:724`)
- Modify `tools/swarmery/internal/phasereport/report_test.go`
- Modify `tools/swarmery/web/src/pages/health/PhaseRunsTab.tsx` (`:12`, `:62`, `:138`), `PhaseRunsTab.test.tsx`
- Modify `tools/swarmery/web/src/api/phasereport.ts` — `MOCK_PHASE_RUNS_REPORT` (`:31`), коментар до `key` (`:11`)
- Modify `tools/swarmery/web/src/locales/uk/*.po` (той каталог, куди `i18n:extract` покладе рядок вкладки)

## Implementation Details

Варіант за D-3 — рекомендований «Три сигнали в таблиці звіту». Кожен крок спершу перевіряє таблицю й колонки через `hasTable` / `hasColumns` (CLI відкриває живу базу без міграції) і за їх відсутності дає нулі плюс `note`. Сховище має одне з'єднання: запити не вкладати — спершу прочитати рядки в зріз, закрити `rows`, тоді питати далі.

**Сигнал 1 — перші рев'ю запусків** (`firstReviews`). Перше рев'ю запуску — рядок `scope = 'phase'` з найменшим `id` для пари (`phase_id`, `run_session_uuid`), чий `started_at` у вікні. Ручний повтор і другий раунд — пізніші рядки тієї ж пари, тож відпадають.

| Ключ | Label | Як рахується |
|---|---|---|
| `review_first` | `first reviews of a run` | усі перші рев'ю |
| `review_first_fail` | `first reviews · fail` | `verdict = 'fail'` |
| `review_first_pass` | `first reviews · pass` | `verdict = 'pass'` |
| `review_first_pass_clean` | `first reviews · pass with no findings` | pass, чий блок у `findings` розбирається `mdfence.ParseReviews` і в останньому блоці нуль знахідок і нуль записів `drift` |
| `review_first_inconclusive` | `first reviews · inconclusive` | `verdict = 'inconclusive'` |

Pass без читабельного блоку в «clean» не йде; їх кількість — у `note`.

**Сигнал 2 — пари на тому самому дереві** (`gatePairs`). Пара: останній рядок `phase_reviews` (`scope = 'phase'`, `verdict IN ('pass','fail')`) і останній рядок `verification_runs` (`status IN ('pass','fail')`, `COALESCE(detail,'') <> 'cache'`) з `target_key = 'phase:' || phase_id` і `tree_hash = tree_after`. У вікно пара потрапляє за `started_at` верифікації.

| Ключ | Label |
|---|---|
| `gates_paired` | `review + verifier on the same tree` |
| `gates_agree_pass` | `same tree · both pass` |
| `gates_agree_fail` | `same tree · both fail` |
| `gates_review_pass_verify_fail` | `same tree · review pass, verifier fail` |
| `gates_review_fail_verify_pass` | `same tree · review fail, verifier pass` |

Рев'ю у вікні, чий `tree_after` містить `+dirty:` (`internal/phaserun/review.go:382`), у пару не йдуть: `note` «N review(s) ran on a dirty tree and cannot be paired».

**Сигнал 3 — повернення після згоди** (`reopensAfterGates`). Для кожного рядка `phase_reopens` у вікні: останній вердикт рев'ю цієї `phase_id` до `created_at` і останній статус верифікації `phase:<id>` до `created_at`. Часові мітки порівнювати після `time.Parse` (у таблицях RFC3339 і з мілісекундами, і без).

| Ключ | Label |
|---|---|
| `reopens_after_both_pass` | `reopened · after review and verifier both passed` |
| `reopens_after_one_pass` | `reopened · after the only gate that ran passed` |

Повернення без жодного запису перевірок — у `note` (ідентифікатор фази міг змінитися після перейменування документа).

**Порядок і стабільність.** Нові кроки — у кінці списку `Build`, після `b.reopens`; наявні ключі й порядок не змінюються. Ключі оголосити константами поруч із `KeyReopens`.

**Web.** `isDisagreementRow(row)` — `true` для `gates_review_pass_verify_fail`, `gates_review_fail_verify_pass`, `reopens_after_both_pass`; такі рядки отримують ті самі класи, що й рядки повернень (`bg-amber/10 text-amber` при `n > 0`). До вступного абзацу вкладки (`:138`) додати половину речення про те, де перевірки розійшлися, і перекласти її. До `MOCK_PHASE_RUNS_REPORT` додати по одному рядку кожного сигналу. Форматер — biome, `npx prettier` не запускати.

**CLI.** `Render` друкує рядки загально — змін не потрібно; тест перевіряє, що текстовий вивід містить нові labels.

## Copy-paste Agent Prompt

```
Репозиторій: /Volumes/Work/swarmery, модуль tools/swarmery. Не пуш і не відкривай PR — це [LAND] оператора.

Прочитай спершу:
- цей фазовий документ цілком
- tools/swarmery/internal/phasereport/report.go рядки 1-245 і 630-808
- tools/swarmery/internal/phasereport/report_test.go (як будуються фікстури й вікна)
- tools/swarmery/internal/mdfence/review.go (ParseReviews, поля Review: Findings, Drift)
- tools/swarmery/internal/store/migrations/0058_verify_targets.sql, 0104_phase_reopens.sql, 0106_phase_reviews.sql
- tools/swarmery/web/src/pages/health/PhaseRunsTab.tsx і PhaseRunsTab.test.tsx, web/src/api/phasereport.ts рядки 1-60

Завдання:
1. report.go: константи ключів і три кроки builder — firstReviews, gatePairs, reopensAfterGates — точно за таблицями в «Implementation Details». Кожен читає таблиці через hasTable/hasColumns і не вкладає запити.
2. report_test.go: фікстури на кожен рядок кожної таблиці; ручний повтор не рахується як перше рев'ю; кеш-рядок верифікації не дає пари; рев'ю на брудному дереві дає примітку, а не пару; повернення після обох pass, після одного pass і без історії; порожнє вікно дає нулі; база без phase_reviews дає нулі й примітки без помилки; текстовий Render містить нові labels.
3. PhaseRunsTab.tsx: isDisagreementRow, підсвічення, доповнений вступний абзац; тест на isDisagreementRow і на клас рядка при n > 0 та n = 0.
4. phasereport.ts: mock-рядки і коментар до key.
5. i18n: npm run i18n:extract, uk-переклад нового тексту, npm run i18n:compile (з tools/swarmery/web).
6. Якщо tools/swarmery/docs або docs/ перелічують рядки звіту («reopened · caught by»), додай нові рядки туди.

Verify:
- go -C tools/swarmery vet ./...
- go -C tools/swarmery test -count=1 ./internal/phasereport/...
- go -C tools/swarmery test -count=1 -timeout 30m ./internal/api/...
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web test

TICK CONTRACT: на початку зміни «Status:» на «In progress». Щойно перевірка завдання пройшла — одразу, одним редагуванням на завдання, постав «- [x]» у критеріях цього документа за шляхом, який дав контракт запуску. Критерії з [LAND] не твої. Коли останній виконуваний критерій тікнуто — заповни «## Completion Report»: що зроблено, коміти, вивід перевірок, відхилення, і три обов'язкові поля: Blocked calls, Delegation cost, What would have made this cheaper (одне речення). Процитуй SC-10…SC-13, D-1, D-3 (рекомендований, без відповіді оператора).

Report back: список нових ключів, приклад текстового виводу Render з новими рядками, diff stat, тести.
```

## Dependencies

Немає: усі три сигнали читають таблиці, які вже є на main. Колонку `inputs_json` з фази 2 ця фаза не читає.

## Acceptance Criteria

- [x] Рядки `review_first`, `review_first_fail`, `review_first_pass`, `review_first_pass_clean`, `review_first_inconclusive` рахуються за фікстурами, і ручний повтор у перші рев'ю не потрапляє — `go -C tools/swarmery test -count=1 ./internal/phasereport/...`
- [x] Рядки `gates_paired` і чотири рядки згоди/розбіжності рахуються за хешем дерева; кеш-рядок пари не дає; рев'ю на брудному дереві — у примітці — той самий тест-пакет
- [x] Рядки `reopens_after_both_pass` і `reopens_after_one_pass` рахуються; повернення без історії перевірок — у примітці
- [x] Порожнє вікно і база без `phase_reviews` дають нулі й примітки, `Build` не повертає помилку
- [x] Текстовий `Render` і JSON містять нові рядки; наявні ключі та їх порядок не змінились (тест порівнює префікс списку ключів)
- [x] Вкладка «Phase runs» підсвічує три рядки розбіжностей при `n > 0`; `npm --prefix tools/swarmery/web test` зелений
- [x] `npm --prefix tools/swarmery/web run build` зелений, uk-переклад нового тексту заповнено
- [x] [LAND] PR фази злито в main

## Risks

- Blast radius: 4 callers in cmd/swarmery, internal/api, web/src/pages/health — cmd/swarmery/main.go:962, internal/api/phasereport.go:30, internal/api/phasereport_test.go:49, web/src/pages/health/Health.test.tsx:21 (sources: rg; graphify graph exists but its CLI could not run in the planning session; serena did not connect)
  - три виклики `phasereport.Build` і один тест, що підміняє клієнт звіту; сигнатура `Build` і форма `Report` не змінюються
- Наявні тести можуть порівнювати повний список рядків звіту — додані рядки їх зламають. Нові рядки йдуть у кінець, щоб правка тестів була дописуванням.
- Ідентифікатор фази змінюється після перейменування документа, тож частина пар і повернень не складеться. Це недооблік, а не помилка; він іде в примітки.
- Майже кожен pass за контрактом рев'ю не має блокуючих знахідок, тож `review_first_pass_clean` буде близьким до `review_first_pass`. Різниця між ними і є сигналом: pass, де рев'ювер таки щось записав.
- У робочих деревах фаз демона відомі падіння близько 40 locale-тестів web; якщо падають лише вони — записати у звіт, перевірити у свіжому дереві з `npm ci`.

## Notes

- Guard: глоби тестів знято, бо фаза править `report_test.go` і `PhaseRunsTab.test.tsx`.
- Порогу тривоги й правила в `internal/advisor` тут немає навмисно (D-3): спершу два вікна даних.
- Розділення «до/після сліпих входів» робиться вибором вікна дат, а не новим рядком: дату встановлення демона запише фаза 5.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
  - an existing report row key or its order would have to change
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-01T13:00:00Z
areas: [tools/swarmery/internal/phasereport, tools/swarmery/web/src/pages/health, tools/swarmery/web/src/api]
files: [tools/swarmery/internal/phasereport/report.go, tools/swarmery/internal/phasereport/report_test.go, tools/swarmery/web/src/pages/health/PhaseRunsTab.tsx, tools/swarmery/web/src/pages/health/PhaseRunsTab.test.tsx, tools/swarmery/web/src/api/phasereport.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["existing tests assert the full row list", "timestamp formats differ between phase_reopens and verification_runs", "nested query on the single store connection"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-12-01T13:20:00Z
areas: [tools/swarmery/internal/phasereport, tools/swarmery/web/src/pages/health, tools/swarmery/web/src/api, tools/swarmery/web/src/locales]
files: [tools/swarmery/internal/phasereport/report.go, tools/swarmery/internal/phasereport/report_test.go, tools/swarmery/web/src/pages/health/PhaseRunsTab.tsx, tools/swarmery/web/src/pages/health/PhaseRunsTab.test.tsx, tools/swarmery/web/src/api/phasereport.ts, tools/swarmery/web/src/locales/uk/health.po]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["a review fix re-run mints a new run_session_uuid, so round 2 is not a later row of the same pair — needs a fix_round = 0 filter", "timestamp formats differ between phase_reopens and verification_runs", "the old-schema test table carries only id/started_at, so the new steps must gate on hasColumns", "daemon-worktree locale test failures in web"]
confidence: 0.75
```

## Completion Report

**Shipped** (SC-10, SC-11, SC-12, SC-13; builds on D-1; D-3 taken as recommended — no operator answer — three signals in the report table, no alarm threshold, no advisor rule).

`phasereport.Build` appends three steps after `b.reopens`, so every existing key keeps its place (verified by `TestBuildKeyOrder`, which pins the whole pre-existing key list as the prefix):

- `firstReviews` → `review_first`, `review_first_fail`, `review_first_pass`, `review_first_pass_clean`, `review_first_inconclusive`. A pass counts as clean when the `findings` column parses through `mdfence.ParseReviews` and its last block has zero findings and zero drift. A pass with no readable block, or only the daemon's `unparsable: true` prose fallback, goes into a note.
- `gatePairs` → `gates_paired`, `gates_agree_pass`, `gates_agree_fail`, `gates_review_pass_verify_fail`, `gates_review_fail_verify_pass`. A pair is the last pass/fail review of a (phase, `tree_after`) plus the last pass/fail, non-`cache` verification of (`phase:<id>`, `tree_hash`). The pair falls in the window by the verification's `started_at`. Reviews on a `+dirty:` tree go into the note "N review(s) ran on a dirty tree and cannot be paired".
- `reopensAfterGates` → `reopens_after_both_pass`, `reopens_after_one_pass`. For each reopen, it takes the phase's last review verdict and last finished verifier status before `created_at`. Both sides use `COALESCE(finished_at, started_at)`, parsed with `time.RFC3339Nano`, so stamps with and without milliseconds compare correctly. A reopen with no gate record goes into a note.
- Each step checks `hasTable`/`hasColumns` first; when a table is missing it adds zeros and a note. Every query is read into a slice and its `rows` closed before the next query runs, so the single store connection never has two open queries.
- Web: `isDisagreementRow` + `rowClass` in `PhaseRunsTab.tsx`. The three disagreement rows get the same amber classes as the reopen rows (`bg-amber/10 text-amber` at n > 0, `bg-amber/5 text-ink-2` at 0). The intro paragraph gains "— and where the reviewer and the verifier disagreed", translated in `locales/uk/insights-system.po`. `MOCK_PHASE_RUNS_REPORT` has one row per signal, and the `key` doc comment lists the new families.
- CLI: `Render` is unchanged; `TestRenderDisagreementRows` asserts that the text output carries the new labels and the JSON output carries the new keys.

**Commits:** `f85d80fc` feat(swarmery): disagreement signals in the phase-run report · `bcdc73f8` feat(swarmery): highlight gate disagreements on the Phase runs tab.

**Diff stat:** report.go +348, report_test.go +301, phasereport.ts 8, en/uk insights-system.po 4+4, PhaseRunsTab.test.tsx 49, PhaseRunsTab.tsx 24 — 7 files, 727 insertions, 11 deletions.

**Sample text output** (last 14 rows of a fixture with one review pass + verifier fail on the same tree and a reopen afterwards):

```
  first reviews of a run                                 1
  first reviews · fail                                   0
  first reviews · pass                                   1
  first reviews · pass with no findings                  1
  first reviews · inconclusive                           0
  review + verifier on the same tree                     1
  same tree · both pass                                  0
  same tree · both fail                                  0
  same tree · review pass, verifier fail                 1
  same tree · review fail, verifier pass                 0
  reopened · after review and verifier both passed       0
  reopened · after the only gate that ran passed         0
```

**Verification:**
- `go -C tools/swarmery vet ./...` — clean.
- `go -C tools/swarmery test -count=1 ./internal/phasereport/...` — `ok … 2.001s` (8 new tests: first reviews, gate pairs, reopens after gates, empty window, no/stand-in phase_reviews, old schema, key order, render).
- `go -C tools/swarmery test -count=1 -timeout 30m ./internal/api/... ./cmd/swarmery/...` — `cmd/swarmery` ok (11.6s). `internal/api` first FAILED, only in `TestPhaseRun_OptionalBody_StartsRunAsBefore` (`RunSpec.Model = "claude-haiku-4-5-20251001", want … "claude-opus-5-5"`). The cause is the environment: this executor inherits the daemon's `SWARMERY_ROUTE_PHASERUN=active` + `SWARMERY_ROUTE_POLICY`, so the complexity router picks haiku. Re-run as `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY go … test -count=1 -timeout 30m ./internal/api/...` → `ok … 229.755s`. This phase changes nothing on that path. Found along the way: that test does not isolate itself from the router env knobs.
- `npm --prefix tools/swarmery/web test` — 186 files, 2127 tests passed. The ~40 locale failures this doc's Risks section expects from daemon worktrees did not occur.
- `npm --prefix tools/swarmery/web run build` — `✓ built` (includes `tsc --noEmit`).
- `npx biome check` on the three touched web files — no findings.

**Deviations:**
- Premise mismatch, resolved in place: the doc says the round-2 review is a later row of the same (`phase_id`, `run_session_uuid`) pair. It is not. The fix re-run is a new run with its own session uuid (`StartWith` → `startReviewFix`), so its review would have been the first row of a new pair. `firstReviews` therefore also requires `fix_round = 0`, which the daemon records as 1 for the round-2 review. A manual repeat review is still excluded because it is a later row of the same pair. `TestBuildFirstReviews` covers both cases.
- The dirty-tree note counts pass/fail reviews only. An inconclusive review would never pair anyway, so counting it would overstate "cannot be paired".
- The "last verifier status" for reopens includes `cache` rows and any finished status (`status <> 'running'`). A cache hit is still the gate's verdict on that phase, and an inconclusive or error last verdict means the gate did not pass. Same-tree pairs exclude cache rows, as the doc requires.
- `i18n:extract` also re-sorted two unrelated entries in `plans.po` (en/uk). I reverted that reorder to stay in scope.
- Task 6 (docs listing report rows): `grep` over `tools/swarmery/docs` and `docs/` found no row list, so there was nothing to update.

**Deferrals:** none. `[LAND]` (PR merge) is the operator's.

**Blocked calls:** 1. The phase guard refused a Bash `ls .swarmery/plan/` because Bash may not name a protected path; I used Read/Edit instead.
**Delegation cost:** none; no subagents were dispatched.
**What would have made this cheaper:** the plan could have checked the claim that "the round-2 review is a later row of the same pair" against `startReviewFix` before relying on it.

### Where reality diverged

The posterior forecast named `locales/uk/health.po`; the Phase runs intro actually lives in the `insights-system` catalog. The one real surprise was the round-2 session uuid described above. It cost a `fix_round = 0` filter, not a stop.
