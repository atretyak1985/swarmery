# Phase 2 — Запис входів кожного вердикту і картка фази
Status: Done
**Covers:** SC-7, SC-8, SC-9
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/grader-inputs-record` · **Depends on:** 1 · **Estimate:** 1–1,5 дня (M)
**Verify:** normal
**Review:** on
**Effort:** high
**Depends on decisions:** D-1

## In plain words

Після першої фази перевіряльники вже не бачать чужих висновків, але з боку цього не видно: вердикт «пройшло» виглядає так само, як і раніше. Ця фаза додає до кожного вердикту коротку довідку: що саме було показано перевіряльнику, що прибрано, які підказки додано і на якій моделі він працював. На картці фази це один рядок під вердиктом рев'ю і під вердиктом перевірки. Якщо обидва перевіряльники працювали на одній моделі, картка каже про це прямо. Старі вердикти, винесені до цих змін, позначаються як «входи не записано», тож їх не сплутати з новими.

## Goal

Кожен новий рядок `phase_reviews` і кожен запуск `verification_runs` для фази, де перевіряльник стартував, зберігає `inputs_json`; API віддає його; картка фази показує входи останнього рев'ю й останньої верифікації.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/store/migrations/NNNN_grader_inputs.sql` (+ `internal/store/migrate_NNNN_test.go` за зразком `migrate_0124_test.go`)
- Create `tools/swarmery/internal/runcore/grader_inputs.go`, `grader_inputs_test.go`
- Modify `tools/swarmery/internal/phaserun/review.go` — `reviewOutcome` (`:423`), `reviewCycle` (`:486`), `review` (`:623`), `recordReview` (`:777`)
- Modify `tools/swarmery/internal/phaserun/service.go` (`:1247`, `:1289`), `reverify.go` (`:465`) — заповнити `PhaseVerifyRequest.Inputs`
- Modify `tools/swarmery/internal/runcore/worktree.go` (`:71`), `tools/swarmery/internal/verify/service.go` — `Target.Inputs`, запис після побудови `RunSpec` (`:346`), поруч із `linkVerifySession` (`:588`)
- Modify `tools/swarmery/internal/api/reviews.go` — `reviewDTO` (`:25`), `reviewSelect` (`:61`), `scanReviews` (`:71`); `internal/api/epics.go` — `verifyInputs` у DTO фази (біля `:183`), один запит на епік за зразком `phase_reverify.go:26–40`
- Modify `tools/swarmery/web/src/api/types.ts`, `web/src/mock/data.ts`; Create `web/src/pages/plans/graderInputs.ts`, `graderInputs.test.ts`; Modify `web/src/pages/plans/PhaseDetailPanel.tsx` (`:335–362`), `web/src/locales/uk/plans.po`

## Implementation Details

**Міграція** (номер — наступний над найвищим на main у момент приземлення; зараз найвищий `0137`):

```sql
-- Rollback: ALTER TABLE phase_reviews DROP COLUMN inputs_json;
--           ALTER TABLE verification_runs DROP COLUMN inputs_json;
ALTER TABLE phase_reviews     ADD COLUMN inputs_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE verification_runs ADD COLUMN inputs_json TEXT NOT NULL DEFAULT '{}';
```

**Структура** — одна на обидва перевіряльники, у `runcore` (його вже імпортують і `phaserun`, і `verify`):

```go
// GraderInputs is what a grader was shown, recorded beside its verdict.
type GraderInputs struct {
	V            int      `json:"v"`            // 1; 0 = nothing recorded
	Grader       string   `json:"grader"`       // review | verify
	Round        int      `json:"round,omitempty"`
	Manual       bool     `json:"manual,omitempty"`      // operator-requested repeat
	DocStripped  []string `json:"docStripped"`  // graderDoc's tags; [] for a round-2 brief
	DocSHA256    string   `json:"docSha256,omitempty"`   // of the document as shown
	DiffBase     string   `json:"diffBase,omitempty"`
	Hints        []string `json:"hints"`        // guard-summary | look-first | check-first | blast-radius | focus-hint | round2-brief
	Model        string   `json:"model,omitempty"`
	PromptSHA256 string   `json:"promptSha256,omitempty"`
}

// JSON is the column value: "{}" for the zero value.
func (g GraderInputs) JSON() string
```

- **Рев'ю:** `review()` заповнює `o.inputs` з того, що реально пішло в промпт (теги з `graderDoc`, `acq.StartPoint`, чи був `guard.Summary()`, чи є хіти «Look first», чи непорожній `checkFirst`, чи є рядок Blast radius, `reviewModel`, sha256 промпту). `reviewCycle` дописує `Round` і `Manual`. `recordReview` пише `inputs_json`. Рев'ю, що не стартувало (panic, нечитабельний документ), лишає `{}`.
- **Верифікація:** `phaserun` заповнює документну частину (`DocStripped`, `DocSHA256`, `focus-hint`), `VerifyTarget` дописує `Model`, `DiffBase`, `PromptSHA256` і робить `UPDATE verification_runs SET inputs_json = ? WHERE id = ?` — best-effort, з логом, як `linkVerifySession`. Рядки з кешу (`detail = 'cache'`) і ті, що зупинились до старту перевіряльника, лишаються `{}`. Картки дошки (не фази) теж `{}` — поза обсягом.
- **API:** `reviewDTO.Inputs json.RawMessage` (`"inputs"`), невалідний JSON → `{}` як для `guard`. У DTO фази `verifyInputs` — `inputs_json` останнього не-`running` рядка `verification_runs` для `phase:<id>`, одним запитом на всі фази епіка.
- **Web:** `GraderInputs` у `types.ts`; чиста функція `graderInputsSummary(inputs, t)` у `graderInputs.ts`: `{}` або `v` відсутнє → «входи не записано»; інакше речення на кшталт «бачив: документ без звіту виконавця, його прогнозу і попередніх рев'ю · diff від abc1234 · підказки: Look first». У `PhaseDetailPanel.tsx` рядки рев'ю і верифікації отримують `detail` (як уже має `complianceRow`). Якщо обидва записи мають однакову `model`, до рядка верифікації додається «та сама модель, що й у рев'ювера».
- **i18n:** `npm run i18n:extract`, перекласти нові рядки в `uk/plans.po`, `npm run i18n:compile`. Форматер — biome; `npx prettier` не запускати. Lingui потребує Node ≥ 22.18 або ≥ 24.2.

## Copy-paste Agent Prompt

```
Репозиторій: /Volumes/Work/swarmery, модуль tools/swarmery. Фаза 1 (graderDoc, reviewerInputNote) уже має бути в базі твоєї гілки: перевір, що існує tools/swarmery/internal/phaserun/grader_doc.go; якщо ні — зупинись і доповідай. Не пуш і не відкривай PR.

Прочитай спершу:
- цей фазовий документ цілком
- tools/swarmery/internal/phaserun/grader_doc.go, review.go рядки 420-460, 486-590, 619-705, 774-790
- tools/swarmery/internal/verify/service.go рядки 232-370 і 549-600
- tools/swarmery/internal/runcore/worktree.go рядки 60-105
- tools/swarmery/internal/store/migrations/0124_phase_reviews_guard.sql і internal/store/migrate_0124_test.go
- tools/swarmery/internal/api/reviews.go, internal/api/phase_reverify.go рядки 20-50, internal/api/epics.go рядки 170-200 і 970-1090
- tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx рядки 320-400, web/src/api/types.ts (PhaseReview, EpicPhase)

Завдання:
1. Міграція NNNN_grader_inputs.sql (наступний вільний номер над найвищим у migrations/) і тест міграції.
2. runcore.GraderInputs з JSON(); тест: нульове значення дає "{}", заповнене — стабільний JSON із docStripped і hints як масивами.
3. Рев'ю: заповнити й записати inputs_json. Тести: перший раунд (теги трьох секцій, look-first у hints коли є хіти), другий раунд (docStripped порожній, round2-brief у hints), ручний повтор (manual=true), рев'ю, що не стартувало ("{}").
4. Верифікація: PhaseVerifyRequest.Inputs → Target.Inputs → UPDATE після побудови RunSpec. Тести в internal/verify: рядок фази має v=1, model, promptSha256; кеш-хіт і ранній inconclusive лишають "{}".
5. API: reviewDTO.inputs і verifyInputs у DTO фази; тести в internal/api (reviews_test.go, epics_test.go).
6. Web: тип, graderInputs.ts із тестом (порожній запис, повний запис, однакова модель), рядки в PhaseDetailPanel, mock-дані, uk-переклад.

Verify:
- go -C tools/swarmery vet ./...
- go -C tools/swarmery test -count=1 ./internal/store/...
- go -C tools/swarmery test -count=1 ./internal/runcore/...
- go -C tools/swarmery test -count=1 ./internal/phaserun/...
- go -C tools/swarmery test -count=1 ./internal/verify/...
- go -C tools/swarmery test -count=1 -timeout 30m ./internal/api/...
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web test

TICK CONTRACT: на початку зміни «Status:» на «In progress». Щойно перевірка завдання пройшла — одразу, одним редагуванням на завдання, постав «- [x]» у критеріях цього документа за шляхом, який дав контракт запуску. Критерії з [LAND] не твої. Коли останній виконуваний критерій тікнуто — заповни «## Completion Report»: що зроблено, коміти, вивід перевірок, відхилення, і три обов'язкові поля: Blocked calls, Delegation cost, What would have made this cheaper (одне речення). Процитуй SC-7, SC-8, SC-9 і D-1.

Report back: номер міграції, приклад inputs_json для рев'ю і для верифікації, diff stat, тести.
```

## Dependencies

Фаза 1: список `stripped` з `graderDoc` і місце, де збирається промпт. Без неї записувати нічого.

## Acceptance Criteria

- [x] Міграція додає `inputs_json` до обох таблиць із типовим `{}`; тест міграції зелений (`go -C tools/swarmery test -count=1 ./internal/store/...`)
- [x] Новий рядок `phase_reviews` першого раунду має `v: 1`, три теги в `docStripped`, `model` і `promptSha256` — тест у `internal/phaserun`
- [x] Рядок другого раунду має `round2-brief` у `hints`, а ручний повтор — `manual: true` — тести
- [x] Рядок `verification_runs` фази, де перевіряльник стартував, має `v: 1`; кеш-хіт і ранній inconclusive лишають `{}` — тести в `internal/verify`
- [x] `GET /api/epics/{taskId}/phases/{phaseId}/reviews` віддає `inputs`, а епік — `verifyInputs` на фазі — тести в `internal/api`
- [x] Картка фази показує рядок входів під вердиктом рев'ю і верифікації; для `{}` — «входи не записано»; однакова модель позначена — `npm --prefix tools/swarmery/web test` зелений
- [x] `npm --prefix tools/swarmery/web run build` (включно з `tsc --noEmit`) зелений, uk-переклади нових рядків заповнено
- [x] [LAND] PR фази злито в main

## Risks

- Blast radius: 13 callers in internal/api, internal/verify, internal/phaserun, web/src/api, web/src/pages/inbox — internal/api/reviews_test.go:51, internal/api/reviews_test.go:65, internal/api/reviews_test.go:122, internal/api/reviews_test.go:133, internal/api/reviews_test.go:263, internal/verify/target_test.go:106, internal/verify/target_test.go:399, internal/verify/leastpriv_test.go:60, internal/verify/leastpriv_test.go:122, internal/api/phase_reverify_test.go:31, internal/phaserun/verify_test.go:27, web/src/api/guard.ts:46, web/src/pages/inbox/inboxModel.ts:447 (sources: rg; graphify graph exists but its CLI could not run in the planning session; serena did not connect)
  - `reviewDTO` (5 у тестах API), `PhaseVerifyRequest` / `VerifyTarget` (6 у тестах і заглушках), читачі `phase.reviews` у web (2). Усі зміни адитивні: нове поле структури, нова колонка з типовим значенням.
- Номер міграції зіткнеться з тим, що зайде в main раніше. Призначати під час приземлення і перевірити унікальність.
- `phasereport` і CLI відкривають живу базу без міграції: колонки може не бути. Ця фаза звіт не чіпає; фаза 3 читає колонки через `hasColumns`.
- У робочих деревах фаз демона відомі падіння близько 40 locale-тестів web (динамічний імпорт `.mjs`), причина не встановлена. Якщо падають лише вони — записати у звіт і перевірити у свіжому дереві з `npm ci`, не «лагодити».
- `make test` під навантаженням має чотири відомі нестабільні тести — перезапускати окремо.

## Notes

- Guard: глоби тестів знято, бо фаза пише тести: `migrate_NNNN_test.go`, `grader_inputs_test.go`, `graderInputs.test.ts` (нові), `review_test.go`, `review_rounds_test.go`, `round2_test.go`, `internal/verify/target_test.go`, `internal/api/reviews_test.go`, `internal/api/epics_test.go`, `PhaseDetailPanel` тести.
- `{}` має два значення: вердикт до цієї фази і перевіряльник, що не стартував. Картка обидва показує як «входи не записано»; розрізняти їх не потрібно.
- Колонку вартості рев'ю (`cost_usd`, досі не заповнюється) ця фаза не чіпає.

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
  - phase 1's graderDoc is missing from the branch base
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-01T13:00:00Z
areas: [tools/swarmery/internal/store, tools/swarmery/internal/runcore, tools/swarmery/internal/phaserun, tools/swarmery/internal/verify, tools/swarmery/internal/api, tools/swarmery/web/src/pages/plans, tools/swarmery/web/src/api]
files: [tools/swarmery/internal/store/migrations/*_grader_inputs.sql, tools/swarmery/internal/runcore/grader_inputs.go, tools/swarmery/internal/runcore/worktree.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/reverify.go, tools/swarmery/internal/verify/service.go, tools/swarmery/internal/api/reviews.go, tools/swarmery/internal/api/epics.go, tools/swarmery/web/src/api/types.ts, tools/swarmery/web/src/pages/plans/graderInputs.ts, tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx, tools/swarmery/web/src/locales/uk/plans.po]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["migration number collides at landing", "epic payload query for verifyInputs nests on the single store connection", "locale tests fail in the daemon worktree"]
confidence: 0.6
```

## Completion Report

**Shipped** (PR #807, branch `feat/grader-inputs-record`; covers SC-7, SC-8, SC-9 under D-1):
- Migration `0139_grader_inputs.sql` adds `inputs_json TEXT NOT NULL DEFAULT '{}'` to `phase_reviews` and `verification_runs`, tested by `TestMigrate0139AddsGraderInputs`.
- `runcore.GraderInputs` with `JSON()`: the zero value gives `{}`, and `docStripped`/`hints` are always arrays.
- Review: `review()` records tags, diff base, hints, model and prompt sha256 from what actually went into the prompt. Round 2 gives `docStripped: []` and `round2-brief`. `reviewCycle` stamps `round`/`manual`. A review that never started keeps `{}`.
- Verification: all three entry points (post-run, surprise auto-verify, reverify) pass the document part through `verifierInputs`. The verify engine adds model, diffBase and promptSha256 with a best-effort `UPDATE` after the RunSpec. Cache and early-inconclusive rows keep `{}`.
- API: `inputs` on every review row, and `verifyInputs` on each epic phase from one `GROUP BY` query per epic.
- Web: `graderInputs.ts` (`graderInputsSummary`, `sameGraderModel`), detail lines on the Review/Verifier rows of the card, mock data, and 18 new uk translations.

**Commits** (cherry-picked onto origin/main 44cc8c2d): 7281cc2f migration · b3074d41 GraderInputs · b6f44785 review · 10547404 verify · 66a845e3 API · ea1f326d web.

**Samples:**
- review: `{"v":1,"grader":"review","round":2,"docStripped":["completion-report","forecast-posterior","review"],"docSha256":"d91e…","diffBase":"bc71c9e…","hints":["look-first"],"model":"claude-opus-5-5","promptSha256":"56e4…"}`
- verify: `{"v":1,"grader":"verify","docStripped":["completion-report"],"docSha256":"docsha","diffBase":"phasebase00","hints":["focus-hint"],"model":"claude-opus-5-5","promptSha256":"ec86…"}`

**Verification output** (orchestrator, combined branch, route env unset):
- `go vet ./...` rc=0
- `go test -count=1 -timeout 30m ./...`: all ok except two load-flaky packages that this phase does not touch. sysscan `TestScanNeverWaitsOnModsPass` passed alone (0.584s). planrun failed after 1098s under load and passed alone (14.2s).
- web `npm run build` ✓, `npm test`: 187 files / 2139 tests passed.
- `make build` ✓ (`swarmery-v0.2.2-328-gea1f326d`).
- Repo gates: scan-flavor ✓ clean; apply-counts, check-coverage (112/112) and validate-agent-refs (26/0) pass. Two script tests (`guard-trap`, `mods-ci`) fail identically on unchanged origin/main, so they are pre-existing.
- Independent `@code-reviewer`: PASS, no findings.

**Deviations:**
- Split into two parallel executors (Go and web) instead of one, then cherry-picked them together.
- `round2.go` gained a `diffBase` field on `round2Brief` for bookkeeping. The round-2 prompt text is unchanged.
- Web `inputs` sits on `PhaseReviewSummary` and on `Review` in `api/reviews.ts`. `PhaseReview` in this codebase is the Review-tab diff, not a review round.

**Deferred:**
- After a verification cache hit the card says "inputs not recorded" (by spec).
- The comment at `review.go:688-690` overstates when inputs are kept: a panic records `{}`.

**Blocked calls:** none.
**Delegation cost:**

| agent | wall-clock | tokens |
|---|---|---|
| implementation-agent (Go) | 20.7 min | 230k |
| ui-developer (web) | 3.8 min | 95k |
| code-reviewer | 2.2 min | 116k |

**What would have made this cheaper:** a doc line telling executors to unset the route env vars before running `internal/phaserun` tests would have saved the Go executor a debugging detour.
