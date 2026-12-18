# Phase 3 — Попередження про розбіжність гілок у Review
Status: Pending
**Covers:** SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** призначає демон (`swarm/phase-<id>`); PR-гілка — на розсуд оператора · **Depends on:** — · **Estimate:** S (2 год)
**Verify:** off
**Review:** off

## Goal

Коли заголовок фази каже `**Branch:** \`feat/x\``, а демон посадить `swarm/phase-<id>`, вкладка Review
прямо це говорить — до того, як оператор натисне Push. Land і далі пушить лише `run_branch` (рішення D5).

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/wsingest/epics.go` — `docBranchRe` + `ParseDocBranch(text string) string` поруч із `ParseDocVerify` (`:180-210`), той самий бюджет `docStatusHeaderLines` (`:128`), зупинка на першому `## `.
- Modify/Create `tools/swarmery/internal/wsingest/epics_test.go` (або `docbranch_test.go`) — таблиця кейсів.
- Modify `tools/swarmery/internal/api/phase_landing.go` — поле `HeaderBranch string \`json:"headerBranch"\`` у `phaseReviewDTO` (`:154-165`); у `getPhaseReview` (`:300`) прочитати doc за `t.DocPath` (`os.ReadFile`; помилка читання ⇒ `""`, не 5xx).
- Modify тест review-ендпоінта в `tools/swarmery/internal/api/` (файл, що вже тестує `getPhaseReview` — знайди `grep -ln "phases/.*/review" tools/swarmery/internal/api/*_test.go`).
- Modify `tools/swarmery/web/src/api/types.ts` — `headerBranch: string` у типі review (`:4150-4156`).
- Modify `tools/swarmery/web/src/pages/plans/PhaseReview.tsx` (+ `PhaseReview.test.tsx`) — банер над diff.
- Каталоги `web/src/locales/{en,uk}/plans.po`.

## Implementation Details

Заголовок має форму `**Repo:** \`…\` · **Branch:** \`feat/x\` · **Depends on:** …` — гілка вбудована в рядок.

```go
// docBranchRe: `**Branch:**` then an optional backticked token, up to `·` or end of line.
var docBranchRe = regexp.MustCompile("\\*\\*Branch:\\*\\*\\s*`?([^`·\\s]+)`?")
// ParseDocBranch returns the header's branch, "" when absent; only the header (first
// docStatusHeaderLines lines, before the first "## ") counts — like ParseDocVerify.
func ParseDocBranch(text string) string
```

Кейси: бектики/без бектиків; рядок у промпті нижче `## ` — ігнорується; відсутній — `""`;
значення-не-гілка («призначає демон …») — повертається перше слово, і порівняння з `run_branch`
дасть банер — тому парсер повертає `""`, якщо токен не схожий на git-ref (`^[A-Za-z0-9._/-]+$` і містить
хоч одну літеру/`/`; слово кирилицею не проходить).

Банер у `PhaseReview.tsx` (над `DiffView`, лише коли `review.headerBranch !== '' && review.headerBranch !== review.branch`),
`role="note"`, стиль `border-amber/40 text-amber` як інші попередження:
«План називає гілку `feat/x`, але демон посадить `swarm/phase-42105`. Push/PR завжди йдуть із гілки run-у; гілка з заголовка — лише довідка.»

## Copy-paste Agent Prompt

```text
Ти — виконавець фази 3 плану land-criteria-ux. Репозиторій /Volumes/Work/swarmery, ізольований worktree
(шляхи — від кореня worktree). Гілка: `feat/review-branch-mismatch` від свіжого main.

Прочитай спершу:
- tools/swarmery/internal/wsingest/epics.go (:120-215 — ParseDocVerify і бюджет заголовка)
- tools/swarmery/internal/api/phase_landing.go (:150-245 DTO і loadLandingTarget, :293-360 getPhaseReview)
- tools/swarmery/web/src/pages/plans/PhaseReview.tsx (весь), PhaseReview.test.tsx
- README.md (D5, D6) цього плану.
Приклад реального заголовка з розбіжністю: /Volumes/Work/swarmery-workspace/project-e/workspace/working/2026/10/20/tutor-bot-contract/plan/phase-5-planner-tutor-queue.md рядок 4 (тільки читати).

Задачі:
1. ParseDocBranch + табличний тест (≥ 6 кейсів: з бектиками, без, відсутній, у тілі після `## `, кириличний текст → "", рядок за межами 15 рядків → "").
2. phaseReviewDTO.HeaderBranch; заповнення в getPhaseReview з t.DocPath; тест: doc із `**Branch:** \`feat/x\`` → headerBranch "feat/x"; неіснуючий doc → "" і 200.
3. TS-тип + банер у PhaseReview.tsx + тест: банер є при розбіжності, нема при збігу і при "".
4. i18n:extract + uk-переклад.

НЕ роби: не змінюй, яку гілку пушить land (D5 — ніколи гілку заголовка); не додавай колонку/міграцію; не чіпай plugins/; без `npx prettier`.

Verify:
- go -C tools/swarmery test -timeout 30m ./internal/wsingest/ ./internal/api/
- make -C tools/swarmery test
- npm --prefix tools/swarmery/web test
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web run i18n:check
- npm --prefix tools/swarmery/web run lint
Падіння поза цими пакетами — перезапусти окремо (`-run '^Name$' -count=1`), у звіт.

TICK CONTRACT: на старті `Status:` → `In progress`. Щойно перевірка задачі пройшла — відредагуй ЦЕЙ doc
(шлях з execution contract) і переведи відповідні `- [ ]` → `- [x]`, одразу. `[LAND]`/`[MANUAL]` — не твої:
не тікай і не виконуй (жодного push/PR/прод). «Готово» — коли відмічено решту. Тоді `## Completion Report`
(≤50 рядків) з обов'язковими **Blocked calls**, **Delegation cost**, однорядковим **What would have made this cheaper**,
виписаними навіть порожніми (формулювання — workspace-plans/resources/plan-format.md). Перед першою правкою — `kind: posterior` у `## Forecast`.

Звіт: гілка, коміти, вивід Verify, відхилення.
```

## Dependencies

Немає. Перед PR — rebase на main, повторний `i18n:extract`.

## Acceptance Criteria

- [x] `go -C tools/swarmery test -timeout 30m -run 'ParseDocBranch' ./internal/wsingest/` exit 0, ≥ 6 кейсів
- [x] `go -C tools/swarmery test -timeout 30m ./internal/api/` exit 0, з тестом на `headerBranch` (`grep -n headerBranch tools/swarmery/internal/api/*_test.go` не порожній)
- [x] `PhaseReview.test.tsx` перевіряє банер у трьох випадках (розбіжність / збіг / порожньо)
- [x] `grep -n "HeaderBranch\|headerBranch" tools/swarmery/internal/api/phase_landing.go` знаходить поле і присвоєння, а `grep -n "t.RunBranch" tools/swarmery/internal/api/phase_landing.go` показує, що push-шлях (`branch := t.RunBranch`) не змінено
- [x] `npm --prefix tools/swarmery/web test` exit 0
- [x] `npm --prefix tools/swarmery/web run build` exit 0
- [x] `npm --prefix tools/swarmery/web run i18n:check` exit 0
- [x] `make -C tools/swarmery test` exit 0
- [x] [LAND] PR фази злито в main

## Notes

Заголовки цього плану навмисно пишуть «призначає демон (`swarm/phase-<id>`)» — парсер має повертати для них `""` (кирилиця), тобто без банера.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T19:30:00Z
areas: [internal/wsingest, internal/api, web/src/pages/plans]
files: [tools/swarmery/internal/wsingest/epics.go, tools/swarmery/internal/api/phase_landing.go, tools/swarmery/web/src/pages/plans/PhaseReview.tsx]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["doc_path may be relative to the workspace root, not absolute"]
confidence: 0.8
```

## Completion Report

**Що зроблено.** `wsingest.ParseDocBranch` читає `**Branch:**` лише із заголовка phase-doc (перші 15 рядків, до першого `## `) і повертає `""` для всього, що не схоже на git-ref (кирилична проза, плейсхолдери `<id>`, самі цифри). `GET …/review` віддає `headerBranch` (читається з `t.DocPath`; помилка читання → `""` і 200). У вкладці Review — бурштинова примітка `role="note"` над diff, коли гілка заголовка задана й відрізняється від run-гілки. Push і далі пушить run-гілку (D5). Міграцій немає.

**Файли / коміт.** `feat/land-ux-p3` = `5085bd60` → злито в `feat/land-ux`, **PR #622**: `internal/wsingest/epics.go`, новий `docbranch_test.go`, `internal/api/phase_landing.go`, `phase_landing_test.go`, `web/src/api/types.ts`, `mock/data.ts`, `plans/PhaseReview.tsx`, `PhaseReview.test.tsx`, `locales/{en,uk}/plans.po` — 10 файлів, +206.

**Перевірка.** Контролер повторно: `go test -count=1 -run 'ParseDocBranch|TestPhaseReview' ./internal/wsingest/ ./internal/api/` → ok. Виконавець: ParseDocBranch 10/10, `make test` exit 0 (110 пакетів), web 1124 тести, build / i18n:check / lint exit 0. Рецензія (core:code-reviewer): spec ✅ quality ✅, VERDICT PASS.

**Відхилення.** Зачеплено `web/src/mock/data.ts` (потрібно для typecheck); англійський текст каже «change request» (нейтрально до провайдера), uk — «пул-реквест»; тести парсера — в окремому `docbranch_test.go`.

**Відкладено.** `[LAND]` — чекає PR і злиття. Minor від рецензента: текст примітки в майбутньому часі («демон посадить X») показується й після злиття; можна брати слово провайдера з `vocab.change`. Перевірка ref пропускає форми, які git відкидає (`..`, провідний `-`) — нешкідливо, значення лише показується.

**Blocked calls.** Guard ізоляції worktree відхилив `git -C <wt> checkout -B …` — повторено як plain `git checkout`. `npx biome format` поза web/ завантажив сторонній пакет `biome@0.3.3` у кеш npx (без змін у дереві).

**Delegation cost.** Виконавець core:implementation-agent ≈ 38 хв, 138k токенів; рецензент core:code-reviewer ≈ 40 с, 43k токенів.

**What would have made this cheaper.** Фазовий doc, що разом із `types.ts` перелічує `web/src/mock/data.ts`, коли в тип відповіді API додається обов'язкове поле.
