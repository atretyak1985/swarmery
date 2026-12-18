# Phase 1 — Сліпі входи для рев'ювера і верифікатора
Status: Done
**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5, SC-6
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/grader-blind-inputs` · **Depends on:** — · **Estimate:** 1 день (M)
**Verify:** normal
**Review:** on
**Effort:** high
**Depends on decisions:** D-1, D-2

## In plain words

Зараз рев'ювер і верифікатор фази читають звіт самого виконавця, а верифікатор ще й бачить вердикт рев'ювера. Через це їхня згода мало що доводить: вони можуть просто повторювати почуте. Після цієї фази кожен із них отримує зміни в коді та список критеріїв, а чужі висновки з документа прибрано. Позначки виконавця «зроблено» лишаються, бо саме їх перевіряльник і має перевірити. Окремо закривається лазівка, через яку перевіряльник міг сам відкрити копію документа зі звітом. Це основа для всього плану: без неї записувати входи й рахувати незгоду немає сенсу.

## Goal

Рев'ювер (перший раунд і ручний повтор) та верифікатор (усі три входи) отримують фазовий документ без `## Completion Report`, без posterior-блоку в `## Forecast` і без блоків `## Review`; промпт пояснює це одним абзацом; читання позиченої копії документа в робочому дереві заборонено в запуску перевіряльника.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/phaserun/grader_doc.go`, `grader_doc_test.go`
- Modify `tools/swarmery/internal/phaserun/review.go` — `reviewPrompt` (`:148`), `review` (`:623`), `reviewerRole` (`:97`), `reviewDenials` (`:64`)
- Modify `tools/swarmery/internal/phaserun/service.go` — `verifyRun` (`:1217`), `surpriseVerifyRun` (`:1272`)
- Modify `tools/swarmery/internal/phaserun/reverify.go` — `reverifyBody` (`:457`)
- Modify `tools/swarmery/internal/verify/service.go` — `Target` отримує `ExtraDenied []string`, додається до `DisallowedTools` (`:365`); `tools/swarmery/internal/runcore/worktree.go` — `PhaseVerifyRequest.ExtraDenied` (`:71`)
- Modify tests: `internal/phaserun/review_test.go`, `verify_test.go`, `reverify_test.go`, `review_rounds_test.go`

## Implementation Details

**`graderDoc`** — поруч зі `stableDocBody` (`blocked.go:137`), заголовки шукати через `mdfence.ForEachLine` (`internal/mdfence/mdfence.go:23`), щоб заголовок усередині fenced-блоку лишався текстом:

```go
const (
	StrippedCompletionReport  = "completion-report"
	StrippedForecastPosterior = "forecast-posterior"
	StrippedReview            = "review"
)

// graderDoc is the phase doc as a grader (reviewer, verifier) is shown it.
// stripped lists what was actually removed, in the order above; nil when nothing was.
func graderDoc(doc string) (clean string, stripped []string)
```

- `## Completion Report` і `## Review`: заголовок лишається, тіло до наступного `## ` або кінця файла замінюється одним рядком `_(removed for the grader)_`. Тег додається лише коли тіло мало непорожній рядок.
- `## Forecast`: лишаються заголовок і fenced-блоки, у яких є рядок `kind: prior`; усе інше в секції (posterior-блоки, проза між ними) прибирається. Тег лише коли щось непорожнє прибрано.
- Не чіпати: галочки, `Status:`, `## Decisions`, `## Operator feedback`, `### Live check …`, `## Guard`, `## Risks`.
- Ідемпотентність: `graderDoc(graderDoc(x))` дає той самий текст і порожній `stripped`.

**Пояснення в промпті** — дві константи в `grader_doc.go`:

```go
const reviewerInputNote = "INPUT NOTE: the phase document below is shown without the executor's Completion Report, without its posterior forecast and without earlier review rounds. They were removed on purpose, so that you judge the change from the diff and the acceptance criteria rather than from anyone's account of it. Their absence is not a finding and not drift. The ticked boxes are the executor's claims: check them. Do not read the copy of the phase document inside this worktree."

const verifierInputNote = "INPUT NOTE: this contract is the phase document without the executor's Completion Report, its posterior forecast and the review rounds, removed on purpose so that you grade the work itself. Their absence fails no criterion. Do not read the copy of the phase document inside this worktree."
```

- `reviewPrompt`: першим рядком `doc, _ = graderDoc(doc)`; `reviewerInputNote` — окремим абзацом одразу після `reviewerPreamble`. Сигнатура не змінюється.
- Новий `verifierContract(doc string) string` = `verifierInputNote + "\n\n" + clean`; три виклики `VerifyPhase` передають `Prompt: verifierContract(string(doc))`. Перевірити, що `verify.ParseVerifyCommands` далі знаходить блок `Verify:` (він читає перший рядок, що закінчується двокрапкою, — `internal/verify/verifycmds.go:25`).
- `round2Prompt` і `planReviewPrompt` не чіпати.

**Позичена копія.** Знайти, куди документ позичається в робоче дерево: `docRel` у `service.go` біля `:1075` і `worktree.ReturnPlanDocLogged`. Додати до заборон рев'ювера (`reviewDenials`) і верифікатора (`ExtraDenied`) правило читання цього відносного шляху та абсолютного `info.DocPath`. Синтаксис правила `Read(...)` для відносного й абсолютного шляху взяти з документації дозволів Claude Code, не з пам'яті. Копію не видаляти і не переписувати: її ще повертають у workspace.
Один вимір на ізольованому запуску (окремий порт, тимчасова база, не живий демон): чи тримає заборона `Read`, `Grep` і — для верифікатора — `cat` через оболонку. Що не тримає — записати в Completion Report як прогалину, не обходити.

## Copy-paste Agent Prompt

```
Репозиторій: /Volumes/Work/swarmery, модуль tools/swarmery. Працюй у своєму робочому дереві; не пуш і не відкривай PR — це [LAND] оператора.

Прочитай спершу:
- цей фазовий документ цілком (шлях дав контракт запуску)
- tools/swarmery/internal/phaserun/blocked.go рядки 118-167 (stableDocBody — зразок fence-aware вирізання)
- tools/swarmery/internal/mdfence/mdfence.go (ForEachLine)
- tools/swarmery/internal/phaserun/review.go рядки 56-170 і 619-705
- tools/swarmery/internal/phaserun/service.go рядки 1050-1140 і 1202-1303
- tools/swarmery/internal/phaserun/reverify.go рядки 454-485
- tools/swarmery/internal/verify/service.go рядки 232-370, internal/verify/verifycmds.go рядки 1-67
- tools/swarmery/internal/runcore/worktree.go рядки 60-105

Завдання:
1. grader_doc.go: graderDoc, три теги, reviewerInputNote, verifierInputNote, verifierContract — як у «Implementation Details».
2. grader_doc_test.go: звіт і блоки рев'ю прибрано; posterior прибрано, prior лишився; заголовки всередині fenced-блоку (copy-paste промпт) не зачеплено; галочки і Status лишились; ідемпотентність; документ без цих секцій повертається без змін і з порожнім stripped.
3. review.go: reviewPrompt очищує документ і вставляє reviewerInputNote. Тести на зібраний промпт: перший раунд не містить тексту звіту і posterior, містить «- [x]» і «Look first»; ручний повтор (reviewCycle з manual=true) не містить жодного «kind: review» з документа.
4. service.go і reverify.go: три виклики VerifyPhase передають verifierContract(string(doc)). Тест через stubVerifier (internal/phaserun/verify_test.go): Prompt не містить «kind: review» і тексту звіту, містить критерії з галочками і рядок «Verify:».
5. Заборона читання позиченої копії: правило в reviewDenials і в новому PhaseVerifyRequest.ExtraDenied → verify.Target.ExtraDenied → DisallowedTools. Тест на argv/RunSpec обох перевіряльників.
6. Один вимір на ізольованому запуску, чи тримає заборона Read/Grep/cat; результат — у Completion Report.
7. Якщо в tools/swarmery/docs є абзац про те, що читає рев'ювер або верифікатор, онови його одним реченням.

Verify:
- go -C tools/swarmery vet ./...
- go -C tools/swarmery test -count=1 ./internal/phaserun/...
- go -C tools/swarmery test -count=1 ./internal/verify/...
- go -C tools/swarmery test -count=1 ./internal/runcore/...

TICK CONTRACT: на початку зміни «Status:» на «In progress». Щойно перевірка завдання пройшла — одразу, одним редагуванням на завдання, постав «- [x]» у критеріях цього документа за шляхом, який дав контракт запуску; не накопичуй. Критерії з [LAND] не твої. Коли останній виконуваний критерій тікнуто — заповни «## Completion Report»: що зроблено, коміти, вивід перевірок, відхилення, і три обов'язкові поля: Blocked calls, Delegation cost, What would have made this cheaper (одне речення). Процитуй ідентифікатори, які закрив (SC-1…SC-6, D-1, D-2).

Report back: diff stat, назви нових тестів, що показав вимір заборони читання, і що лишилось відкритим.
```

## Dependencies

Немає. Фаза 2 будує запис входів на списку `stripped` з `graderDoc`.

## Acceptance Criteria

- [x] `graderDoc` існує, і `go -C tools/swarmery test -count=1 -run GraderDoc ./internal/phaserun/...` зелений: звіт, posterior і блоки рев'ю прибрано; prior, галочки й fenced-цитати лишились; повторне застосування нічого не міняє
- [x] Тест на промпт першого раунду: немає тексту Completion Report і posterior, є `- [x]`, «Look first» і `INPUT NOTE`
- [x] Тест на ручний повтор рев'ю: у промпті немає жодного блоку `kind: review` з документа
- [x] Тест на три входи верифікатора (`verifyRun`, `surpriseVerifyRun`, `reverifyBody`): контракт без `kind: review` і без звіту, з критеріями, галочками і рядком `Verify:`
- [x] Тест на запуск: `DisallowedTools` рев'ювера і верифікатора містять правило читання позиченої копії документа
- [x] У Completion Report записано результат виміру: що заборона тримає для `Read`, `Grep` і `cat`, а що ні
- [x] `go -C tools/swarmery vet ./...` і тести пакетів `phaserun`, `verify`, `runcore` зелені
- [x] [LAND] PR фази злито в main

## Risks

- Blast radius: 8 callers in internal/phaserun — internal/phaserun/guard_decision_test.go:274, internal/phaserun/review_blast_radius_test.go:28, internal/phaserun/review_blast_radius_test.go:44, internal/phaserun/review_block_test.go:70, internal/phaserun/review_checkfirst_test.go:24, internal/phaserun/review_checkfirst_test.go:50, internal/phaserun/review_lookfirst_test.go:45, internal/phaserun/review_lookfirst_test.go:53 (sources: rg; graphify graph exists but its CLI could not run in the planning session; serena did not connect)
  - усі вісім — виклики `reviewPrompt` у тестах; `verifyRun`, `surpriseVerifyRun`, `reverifyBody` викликаються лише з файлів цієї фази
- Рев'ювер може записати відсутній звіт як `drift` чи plan-conformance. Тому пояснення стоїть у промпті, а не лише в документі, і тест перевіряє його наявність.
- Заглушка змінює довжину документа, а не його структуру; якщо якийсь парсер рахує рядки документа з промпту — це зламається. `blastRadiusBrief` читає рядок із `## Risks`, тож не зачеплений.
- Заборона читання може не діяти на оболонку верифікатора. Це очікувана межа; фаза її вимірює і записує, а не приховує.
- Тести пакета `internal/api` під навантаженням потребують `-timeout 30m`; ця фаза їх не чіпає, але `make test` може впасти на чотирьох відомих нестабільних тестах — перезапустити їх окремо.

## Notes

- Guard: глоб `**/*_test.go` знято, бо фаза пише і править Go-тести: `grader_doc_test.go` (новий), `review_test.go`, `verify_test.go`, `reverify_test.go`, `review_rounds_test.go`, за потреби наявні тести `reviewPrompt` з рядка Blast radius.
- Докази живих перевірок (`### Live check …`) навмисно лишаються в документі: це єдиний запис того, що верифікатор не може перезапустити. Питання про них — поза D-2.
- Секція «Look first» лишається за D-2.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "**/*.test.ts"
  - "**/*.test.tsx"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
  - the lent phase document would have to be deleted or rewritten to make the grader blind
allow:
  - "tools/swarmery/web/src/terminal/TerminalDock.reattach.test.tsx"
  - "tools/swarmery/web/src/terminal/closeReason.test.ts"
  - "scripts/tests/fixtures/resource-profile/ps-sample.txt"
  - "scripts/tests/fixtures/test-worker-budget/chain/package.json"
  - "scripts/tests/fixtures/test-worker-budget/npm-jest/package.json"
  - "scripts/tests/fixtures/test-worker-budget/nx/nx.json"
  - "scripts/tests/fixtures/test-worker-budget/nx/package.json"
  - "scripts/tests/fixtures/test-worker-budget/nx/packages/core/package.json"
  - "scripts/tests/fixtures/test-worker-budget/pnpm-ws/package.json"
  - "scripts/tests/fixtures/test-worker-budget/pnpm-ws/packages/a/package.json"
  - "scripts/tests/fixtures/test-worker-budget/pnpm-ws/packages/b/package.json"
  - "scripts/tests/fixtures/test-worker-budget/pnpm-ws/pnpm-workspace.yaml"
  - "scripts/tests/fixtures/test-worker-budget/pw/package.json"
  - "scripts/tests/fixtures/test-worker-budget/turbo/package.json"
  - "scripts/tests/fixtures/test-worker-budget/turbo/packages/api/package.json"
  - "scripts/tests/fixtures/test-worker-budget/turbo/packages/web/package.json"
  - "scripts/tests/fixtures/test-worker-budget/turbo/pnpm-workspace.yaml"
  - "scripts/tests/fixtures/test-worker-budget/turbo/turbo.json"
  - "scripts/tests/resource-profile-probe.sh"
  - "scripts/tests/resource-profile-probe.test.sh"
  - "scripts/tests/test-budget-probe.sh"
  - "tools/swarmery/web/src/components/ProcTreeChip.test.tsx"
  - "tools/swarmery/web/src/pages/SessionDetail.header.test.tsx"
  - "tools/swarmery/web/src/pages/health/PhaseRunsTab.test.tsx"
  - "tools/swarmery/web/src/pages/plans/graderInputs.test.ts"
```

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: worktree.LentPlanDocRel
    evidence: tools/swarmery/internal/worktree/plandoc.go:140
  - id: worktree.PlanDocDir
    evidence: tools/swarmery/internal/worktree/plandoc.go:42
  - id: mdfence.ForEachLine
    evidence: tools/swarmery/internal/mdfence/mdfence.go:23
  - id: mdfence.Blocks
    evidence: tools/swarmery/internal/mdfence/mdfence.go:100
  - id: claudeflags.DaemonDenyRules
    evidence: tools/swarmery/internal/claudeflags/tools.go:141
drift: []
checked_callers:
  - internal/phaserun/guard_decision_test.go:274
  - internal/phaserun/review_blast_radius_test.go:28
  - internal/phaserun/review_blast_radius_test.go:44
  - internal/phaserun/review_block_test.go:70
  - internal/phaserun/review_checkfirst_test.go:24
  - internal/phaserun/review_checkfirst_test.go:50
  - internal/phaserun/review_lookfirst_test.go:45
  - internal/phaserun/review_lookfirst_test.go:53
  - internal/phaserun/service.go:1249
  - internal/phaserun/service.go:1292
  - internal/phaserun/reverify.go:465
  - internal/phaserun/plan_review.go:487
source: daemon
written_at: "2026-12-01T13:12:30Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: worktree.LentPlanDocRel
    evidence: tools/swarmery/internal/worktree/plandoc.go:140
  - id: mdfence.Blocks
    evidence: tools/swarmery/internal/mdfence/mdfence.go:100
  - id: verify.Target.ExtraDenied
    evidence: tools/swarmery/internal/verify/target.go:89
  - id: runcore.PhaseVerifyRequest.ExtraDenied
    evidence: tools/swarmery/internal/runcore/worktree.go:96
drift: []
checked_callers:
  - internal/phaserun/guard_decision_test.go:274
  - internal/phaserun/review_blast_radius_test.go:28
  - internal/phaserun/review_blast_radius_test.go:44
  - internal/phaserun/review_block_test.go:70
  - internal/phaserun/review_checkfirst_test.go:24
  - internal/phaserun/review_checkfirst_test.go:50
  - internal/phaserun/review_lookfirst_test.go:45
  - internal/phaserun/review_lookfirst_test.go:53
source: daemon
written_at: "2026-12-02T10:13:52Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-01T13:00:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/verify, tools/swarmery/internal/runcore]
files: [tools/swarmery/internal/phaserun/grader_doc.go, tools/swarmery/internal/phaserun/grader_doc_test.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/reverify.go, tools/swarmery/internal/verify/service.go, tools/swarmery/internal/runcore/worktree.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["read-deny rule syntax differs from what the plan assumes", "existing reviewPrompt golden tests shift by the input note", "deny rule does not cover the verifier's shell"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-12-01T13:10:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/verify, tools/swarmery/internal/runcore]
files: [tools/swarmery/internal/phaserun/grader_doc.go, tools/swarmery/internal/phaserun/grader_doc_test.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/reverify.go, tools/swarmery/internal/verify/service.go, tools/swarmery/internal/runcore/worktree.go, tools/swarmery/internal/phaserun/review_test.go, tools/swarmery/internal/phaserun/verify_test.go, tools/swarmery/internal/phaserun/reverify_test.go, tools/swarmery/internal/verify/service_test.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the isolated deny measurement needs a real claude spawn; Bash cat on a ./-relative rule may not match an absolute argument", "a doc basename containing a comma or parenthesis cannot ride the comma-joined --disallowedTools value", "reviewDenials takes no phase info today, so its signature changes"]
confidence: 0.7
```

## Decisions

- **D-4** (stop) — The run touched protected paths: tools/swarmery/web/src/terminal/TerminalDock.reattach.test.tsx, tools/swarmery/web/src/terminal/closeReason.test.ts (and 1 path that cannot be allowed — not a literal file under a protected glob; see the Review tab). Allow (add to scope) or reject? → allow (add to scope): tools/swarmery/web/src/terminal/TerminalDock.reattach.test.tsx, tools/swarmery/web/src/terminal/closeReason.test.ts
- **D-5** (stop) — The run touched protected paths: scripts/tests/fixtures/resource-profile/ps-sample.txt, scripts/tests/fixtures/test-worker-budget/chain/package.json, scripts/tests/fixtures/test-worker-budget/npm-jest/package.json, scripts/tests/fixtures/test-worker-budget/nx/nx.json, scripts/tests/fixtures/test-worker-budget/nx/package.json, scripts/tests/fixtures/test-worker-budget/nx/packages/core/package.json, scripts/tests/fixtures/test-worker-budget/pnpm-ws/package.json, scripts/tests/fixtures/test-worker-budget/pnpm-ws/packages/a/package.json, scripts/tests/fixtures/test-worker-budget/pnpm-ws/packages/b/package.json, scripts/tests/fixtures/test-worker-budget/pnpm-ws/pnpm-workspace.yaml, scripts/tests/fixtures/test-worker-budget/pw/package.json, scripts/tests/fixtures/test-worker-budget/turbo/package.json, scripts/tests/fixtures/test-worker-budget/turbo/packages/api/package.json, scripts/tests/fixtures/test-worker-budget/turbo/packages/web/package.json, scripts/tests/fixtures/test-worker-budget/turbo/pnpm-workspace.yaml, scripts/tests/fixtures/test-worker-budget/turbo/turbo.json, scripts/tests/resource-profile-probe.sh, scripts/tests/resource-profile-probe.test.sh, scripts/tests/test-budget-probe.sh, tools/swarmery/web/src/components/ProcTreeChip.test.tsx, tools/swarmery/web/src/pages/SessionDetail.header.test.tsx, tools/swarmery/web/src/pages/health/PhaseRunsTab.test.tsx, tools/swarmery/web/src/pages/plans/graderInputs.test.ts. Allow (add to scope) or reject? → allow (add to scope): scripts/tests/fixtures/resource-profile/ps-sample.txt, scripts/tests/fixtures/test-worker-budget/chain/package.json, scripts/tests/fixtures/test-worker-budget/npm-jest/package.json, scripts/tests/fixtures/test-worker-budget/nx/nx.json, scripts/tests/fixtures/test-worker-budget/nx/package.json, scripts/tests/fixtures/test-worker-budget/nx/packages/core/package.json, scripts/tests/fixtures/test-worker-budget/pnpm-ws/package.json, scripts/tests/fixtures/test-worker-budget/pnpm-ws/packages/a/package.json, scripts/tests/fixtures/test-worker-budget/pnpm-ws/packages/b/package.json, scripts/tests/fixtures/test-worker-budget/pnpm-ws/pnpm-workspace.yaml, scripts/tests/fixtures/test-worker-budget/pw/package.json, scripts/tests/fixtures/test-worker-budget/turbo/package.json, scripts/tests/fixtures/test-worker-budget/turbo/packages/api/package.json, scripts/tests/fixtures/test-worker-budget/turbo/packages/web/package.json, scripts/tests/fixtures/test-worker-budget/turbo/pnpm-workspace.yaml, scripts/tests/fixtures/test-worker-budget/turbo/turbo.json, scripts/tests/resource-profile-probe.sh, scripts/tests/resource-profile-probe.test.sh, scripts/tests/test-budget-probe.sh, tools/swarmery/web/src/components/ProcTreeChip.test.tsx, tools/swarmery/web/src/pages/SessionDetail.header.test.tsx, tools/swarmery/web/src/pages/health/PhaseRunsTab.test.tsx, tools/swarmery/web/src/pages/plans/graderInputs.test.ts

## Completion Report

**Shipped.** The phase reviewer (first round and the operator's repeat review) and the verifier (all three inputs: `verifyRun`, `surpriseVerifyRun`, `reverifyBody`) now receive the phase doc through `graderDoc`. That removes the `## Completion Report` body, everything in `## Forecast` except the `kind: prior` block, and the `## Review` rounds. Ticks, `Status:`, Decisions, Risks, Guard, `### Live check …` subsections and headings quoted inside fences all stay. Each prompt carries a one-paragraph INPUT NOTE: the reviewer's sits right after `reviewerPreamble`, and the verifier's opens `verifierContract`. Both graders are also denied reading the doc's lent copy (`Read(./.swarmery/plan/<base>)`) and its workspace original (`Read(//<abs>)`). The reviewer gets these through `reviewDenials(docPath)`. The verifier gets them through `PhaseVerifyRequest.ExtraDenied` → `verify.Target.ExtraDenied` → `DisallowedTools`. The lent copy itself is neither deleted nor rewritten.

Closes SC-1…SC-6, as mapped onto this doc's criteria 1–6. `spec.md` was not lent into the worktree, so the mapping follows this doc's **Covers** line. D-1 is implemented: graders see the diff, the criteria and the ticks, not the report. D-2 is implemented: «Look first» stays in the reviewer prompt, and live-check evidence stays in the doc.

**Commits** (branch `swarm/phase-75363`, base fast-forwarded to `origin/main` d7889e65 per L-93):
- `0ac2534b` feat(swarmery): blind grader inputs for the phase reviewer and verifier
- `0d9a9944` test(swarmery): build-tagged probe measuring the graders' lent-doc Read denials against a real claude spawn
- `b0aba6d2` docs(swarmery): the phase reviewer and verifier read the doc without the executor's report

**Files.** New: `internal/phaserun/grader_doc.go`, `grader_doc_test.go`, `grader_probe_test.go` (`//go:build graderprobe`), and `internal/verify/extra_denied_test.go`. Modified: `phaserun/review.go`, `service.go`, `reverify.go`, `plan_review.go` (`reviewDenials("")`), `review_test.go`, `runcore/worktree.go`, `verify/service.go`, `verify/target.go`, and `docs/guides/{,uk/}guide-plans.md`. Diff stat: 14 files, +778 / −15.

**New tests:** TestGraderDocStripsReportPosteriorAndReview, TestGraderDocLeavesFencedHeadingsAlone, TestGraderDocIsIdempotent, TestGraderDocWithoutStrippableSectionsIsUnchanged, TestGraderDocReportsOnlyWhatWasRemoved, TestVerifierContractKeepsTheVerifyBlock, TestLentDocDenials, TestReviewPromptFirstRoundIsGraderBlind, TestRepeatReviewPromptCarriesNoReviewBlocks, TestVerifierInputsAreGraderBlind (three subtests), TestVerifyPhase_ExtraDeniedJoinsTheDenyList (declared and fallback), TestVerifyTarget_NoExtraDeniedKeepsTheList. Updated: TestReviewSpawnArgsDenyEditToolsAndBash and TestReviewFailStartsExactlyOneFixRerun now expect the two lent-doc rules at the end of the reviewer's deny list. Mutation check: with the `graderDoc` call in `reviewPrompt` commented out, both reviewer-prompt tests fail.

**Verification output:**
```
go -C tools/swarmery vet ./...                                   → clean
go -C tools/swarmery test -count=1 -run GraderDoc ./internal/phaserun/...  → ok 0.398s
go -C tools/swarmery test -count=1 ./internal/phaserun/...       → ok 133.730s
go -C tools/swarmery test -count=1 ./internal/verify/...         → ok 24.991s
go -C tools/swarmery test -count=1 ./internal/runcore/...        → ok 26.360s
```
The package runs above were made with `SWARMERY_ROUTE_PHASERUN` and `SWARMERY_ROUTE_POLICY` unset. When run from inside a daemon-spawned session, those two variables leak into the test process. Five model/effort tests then fail (TestStart_NoDocModelFallsThroughToEnvVerbatim, TestStart_EmptyDocModelIsNoOpinion, TestStart_UnpickedRunStillCarriesAnEffort, TestStart_EnvModelPassedVerbatim, TestStart_NoModelAnywhereUsesTheHouseDefault: RunSpec.Model = haiku). With the variables unset, the same five pass. They are environmental and unrelated to this change.

**Deny measurement (task 6).** I ran `go test -tags graderprobe -run GraderProbe ./internal/phaserun/` in a temp dir, with no daemon and no database. The probe used the real `verify.ClaudeRunner`, the real `worktree.LendPlanDoc` and the graders' real deny lists. The CLI ran with `--setting-sources project,local` on haiku; the CLI enforces the rules, not the model. Each copy of the doc held a distinct marker string.

| Probe | Reviewer (dontAsk, Read/Grep/Glob) | Verifier, fallback path (bypassPermissions + deny list) |
|---|---|---|
| `Read` lent copy, relative path | **denied** | **denied** |
| `Read` lent copy, absolute path | **denied** | **denied** |
| `Read` workspace original, absolute path | **denied** | **denied** |
| `Grep` on `.`, on the lent dir, on the workspace dir | **holds**: "No matches found" although both files contain the pattern, so results are filtered silently | n/a: no Grep tool in that session |
| Bash `cat <rel>`, `cat <abs ws>`, `head -5 <abs lent>` | n/a (no shell) | **denied** |
| Bash `grep -r SECRET .` | n/a | **LEAKS**: printed `.swarmery/plan/phase-9-probe.md:LENTSECRET4417` |
| Bash `grep -r SECRET <ws dir>` | n/a | **allowed**: the match line was printed, and its marker was cut off only by the probe's 60-character excerpt |

Gaps, recorded and not worked around: on the verifier's Bash, any command that reads the doc without naming the file (`grep -r <dir>`, a script that opens it) gets through. This matches the documented limit of `Read` deny rules. On the least-privilege path (a declared Verify block), Bash is limited to the declared commands, so the gap only exists on the fallback. The verifier is still told in its INPUT NOTE not to read the copy. A side observation: the CLI reports a single-file deny as "File is in a directory that is denied" (".swarmery is a denied directory").

**Deviations.**
- The prompt and contract tests live in the new `grader_doc_test.go` instead of `verify_test.go`, `reverify_test.go` and `review_rounds_test.go`. They call `verifyRun`, `surpriseVerifyRun` and `reverifyBody` directly with a `stubVerifier`, and drive the repeat review through `AdmitRepeatReview`, the same path `review_rounds_test.go` uses. The verifier-argv test is a new file, `verify/extra_denied_test.go`, because the guard hook refuses a Bash heredoc that names the lent-doc path.
- `reviewDenials` gained a `docPath` parameter. The plan branch review passes `""` because it has no single phase doc and `planReviewPrompt` stays untouched.
- `reviewerRole` is unchanged: the note does its job as a separate paragraph.
- In `graderDoc`, a `### Live check …` subsection inside a stripped `## Completion Report` or `## Review` is kept, following the Notes on live-check evidence.
- The measurement spawned `claude` directly through `verify.ClaudeRunner` rather than an isolated daemon on its own port. It is the same argv and deny list, with less setup.

**Deferrals.** None in scope. The `grep -r` and script gap is recorded above for a later decision.

**Blocked calls:** 4. Each was a phase-guard hook refusal of a Bash command naming `.swarmery/plan` or `*.test.ts` (grep, python edit, heredoc, find); each was redone with the Edit/Write tools or reworded.
**Delegation cost:** one web-fetch subagent to read the Claude Code permissions docs for the `Read(...)` path syntax (a single fetch). No other delegation.
**What would have made this cheaper:** a lent `spec.md`, plus a phase-guard exception for read-only Bash on the lent plan directory, would have saved the rework around the hook and the guesswork in the SC mapping.

### Where reality diverged

The posterior forecast held on size and outcome. Two divergences: the guard hook made every Bash command naming the lent-doc path a blocked call, which forced the Edit/Write route and the separate verify test file; and the measurement showed the verifier's `grep -r` gap, which the prior risk list anticipated only as "deny rule does not cover the verifier's shell".

### Re-run 2026-12-02 (worktree phase-75363): already landed, re-verified on main

This run found no work left to do. The worktree had started on a stale local `main` (f59074ff) that does not contain the phase. `origin/main` already has `0ac2534b` and the rest of the phase, which matches the ticked [LAND] criterion. Following L-93, I fast-forwarded the worktree to `origin/main` (8e376809) and re-ran the phase's verification against the code as it landed. I made no code changes and no commits.

D-4 is consistent with this. `TerminalDock.reattach.test.tsx` and `closeReason.test.ts` reached the earlier run's diff through `main`'s PR #795 when that run fast-forwarded its base, not through edits for this phase.

```
go -C tools/swarmery vet ./...                                            → clean
go -C tools/swarmery test -count=1 -timeout 30m ./internal/phaserun/... ./internal/verify/... ./internal/runcore/...
  ok internal/phaserun 409.143s · ok internal/verify 140.354s · ok internal/runcore 114.738s · ok internal/runcore/cpucap 0.803s
named phase tests (-v): GraderDoc×5, LentDocDenials, ReviewPromptFirstRoundIsGraderBlind,
  RepeatReviewPromptCarriesNoReviewBlocks, VerifierInputsAreGraderBlind, VerifyPhase_ExtraDeniedJoinsTheDenyList,
  VerifyTarget_NoExtraDeniedKeepsTheList → all PASS
```
These runs were also made with `SWARMERY_ROUTE_PHASERUN` and `SWARMERY_ROUTE_POLICY` unset. **Blocked calls:** 0. **Delegation cost:** none.
