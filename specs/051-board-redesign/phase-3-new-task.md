# Phase 3 — New task: два поля + dispatched prompt

**Depends on:** 0
**Covers:** DoD 7

## Goal

Створення задачі — два видимі поля (title, «що треба»); решта 8 полів (`NewTaskModal.tsx:222-291`) — під `advanced`. Диспетчер збирає промпт для агента з title, prompt, цитати і файлів джерела і зберігає його як `dispatched_prompt`.

## Files to modify

- `web/src/workspace/NewTaskModal.tsx` — title + «що треба» + кнопка «Створити в Inbox» (`triage`); `advanced` (згорнуто): agent, priority, model, playbook, file scope, dependencies, labels, колонка (`triage`/`todo`). Поведінка «порожній prompt = title» (`:140-142`) зберігається.
- `internal/dispatch/service.go` — `buildDispatchPrompt(card) string`: title, prompt, `origin_quote` як блок «Контекст із сесії», `origin_files` як підказка scope; результат зберігається у `tasks.dispatched_prompt` при admission і передається в стейджі замість сирого `prompt`.
- `internal/dispatch/service_test.go` — golden-тест на фікстурах: ручна картка, сесійна з цитатою, `verify-fix`.
- Quick entry (compose у `Board.tsx:88`) — той самий POST, ті самі два поля.

## Copy-paste agent prompt

```
Context: NewTaskModal.tsx показує 10 полів при створенні картки, хоча обов'язковий лише title (порожній prompt = title). Диспетчер (internal/dispatch/service.go) передає у стейджі playbook сирий prompt; після фази 0 цитата ходу і файли лежать в окремих колонках origin_quote / origin_files, а prompt більше їх не містить, тому без цього кроку агент втратить контекст сесії.

Objective: (1) NewTaskModal — видимі лише title і "що треба"; решта під згорнутим advanced; створення в Inbox за замовчуванням. (2) buildDispatchPrompt збирає title + prompt + "Контекст із сесії: <quote>" + "Файли з ходу: <files>" і зберігає у tasks.dispatched_prompt при admission; стейджі отримують його замість prompt. (3) Compose quick-entry на борді використовує той самий POST з двома полями.

Boundaries: Формат playbook-файлів не міняти. Явний prompt користувача — завжди першим у зібраному тексті, без перефразування. Не чіпати TaskModal (фаза 2). Окремий worktree, git add лише явних шляхів.

Validation: go test ./internal/dispatch/... має golden-тест buildDispatchPrompt на 3 фікстурах; після диспетчу картки dispatched_prompt непорожній і видимий через DTO; регресія: ручна картка без джерела диспетчиться з промптом == title + prompt; npm run build зелений; тест NewTaskModal: без розкриття advanced у DOM рівно два input/textarea.
```

## Acceptance criteria (Steps)

- [x] `NewTaskModal` без розкриття `advanced` містить рівно два поля і одну кнопку (тест).
- [x] `advanced` містить усі 8 колишніх полів; POST омитає незадані значення, як зараз.
- [x] `buildDispatchPrompt` покритий golden-тестом на 3 фікстурах; для сесійної картки містить цитату і файли.
- [x] `tasks.dispatched_prompt` заповнюється при admission і потрапляє в DTO.
- [x] Регресія: картка без джерела отримує промпт, тотожний старому.

## Completion Report

**Status:** done — 5/5 criteria ticked. Branch `feat/board-phase-3-new-task` (from `origin/main` @ `dfbd3c4`), 2 local commits, not pushed.

- `b73e758 refactor(swarmery): name the dispatched-prompt assembly and pin it with a golden test`
- `8e40fd1 feat(swarmery): new-task intake is two fields and one button, the rest under advanced`

### Reconciliation with phase 0 (the doc's item 2)

Phase 0 already shipped the mechanism: `candidate.body()` = prompt + `provenanceBlock(quote, files)`, fed to both the `{task_prompt}` var and the implicit stage, recorded to `tasks.dispatched_prompt` on the first stage. I did **not** build a second one. Chosen option (b): `body()` was renamed to the plan's named `buildDispatchPrompt(c candidate) string` (two call sites, `service.go:813,963`), no behaviour change, and the missing golden test was added.

Three deliberate departures from the doc's literal wording, all forced by the doc's own Boundaries and criteria:

1. **Title is not prepended.** The doc's objective says "title + prompt", but its Boundaries say the user's prompt is always first and unparaphrased, and criterion 5 requires a sourceless card's prompt to stay byte-identical. Both are unsatisfiable with a title prefix — and it would be redundant anyway: a captured card's title is `clip(prompt)` (`ingest/capture.go:163`), a title-only manual card already has prompt == title ("empty prompt = title"), and the title *does* reach the run as the heading of the micro-plan doc the contract points at (`mintMicroPlan` → `taskdir.Card.Title`). Reasoning is recorded in `buildDispatchPrompt`'s doc comment so a future reader does not re-litigate it.
2. **Wording kept as phase 0 shipped it** — `--- PROVENANCE (captured card) ---` / `The session this card was captured from was asked:` / `Files that session touched:`, not the doc's «Контекст із сесії» / «Файли з ходу». One wording, already merged and tested, deliberately distinct from the pre-0066 marker; the rest of the agent-facing contract is English. No phase-0 test expectations changed.
3. **Recording stays at first-stage build, not literally "at admission".** The text does not exist before then (it needs the acquired branch and the lent doc path), and every admitted card reaches it. Verified, not assumed — `TestDispatchedPromptCarriesBackfilledQuoteOnce` asserts `dispatched_prompt` == the runner's prompt verbatim; `api/tasks_board_provenance_test.go` asserts the DTO carries it.

### What shipped

- **`web/src/workspace/NewTaskModal.tsx`** — visible: title + «what needs doing» (was `prompt`) + one action. The other eight controls (agent, priority, model, playbook, file scope, dependencies, labels, column) moved under an `advanced` disclosure that is **not rendered** when closed, so they leave the tab order too. Behaviour kept: "empty prompt = title", and the POST body byte-for-byte as before (`priority`/`boardColumn`/`fileScope`/`dependencies`/`labels` always sent; `model`/`playbook`/`agent` omitted when unset). Two additions guard the new hidden state: the disclosure **names** every advanced value that is off its default while closed, and a `?compose=@agent:` deep link auto-opens the section so the resolved agent is never a silent setting. The action button reads `create in {lane}` and tracks the column select (`create in Inbox` → `create in Working`), so it cannot promise Inbox and deliver a dispatch. `cancel` is gone — × / Escape / backdrop are three ways out already, and criterion 1 asks for one button.
- **`internal/dispatch/service.go`** — `body()` → `buildDispatchPrompt(c)`, doc comment carrying the title reasoning above.
- **`internal/dispatch/service_test.go`** — `TestBuildDispatchPromptGolden`: 3 fixtures (manual / session-with-quote+files / `verify-fix`) driven **through `candidates()`**, so the golden covers the `origin_quote`/`origin_files` read path, not just the concatenation. `taskOpts` gained `prompt`, `originQuote`, `originFiles`.
- **`web/src/workspace/NewTaskModal.test.tsx`** (new, 8 cases, dev-only runner per `TaskCard.test.tsx`'s convention) — the field-count fence (`querySelectorAll('input, textarea').length === 2` with advanced closed, 5 with it open), all 8 labels present under advanced, POST-body omission contract, title-as-prompt, compose deep link, action-label tracking, override summary.

### Verification (as run, in `tools/swarmery`)

```
go vet ./...                                                            → clean (exit 0)
go test ./internal/dispatch/... ./internal/api/... ./internal/store/...  → ok dispatch / api 49.5s / store
go test ./...                                                           → all packages ok (no flakes this run)
web: npm ci → npx tsc --noEmit (exit 0) → npm run lint (191 files, no fixes)
     npx vitest run → 12 files, 203 tests passed (NewTaskModal: 8/8)
     npm run build → ✓ built in 656ms
```

### Deviations / notes

- **Board.tsx untouched — the plan's premise was stale.** The inline quick-entry at `Board.tsx:88` no longer exists: `composing` renders `NewTaskModal` with `initialText={compose}` (`Board.tsx:547`), and `grep '<input|<textarea>' Board.tsx` returns nothing. The compose quick-entry therefore inherits the two-field form and the identical POST for free. No same-file collision risk with phase 2.
- **Criterion 1, "one button", as counted:** exactly two fields and exactly **one action** button. The collapsed DOM still holds the × close affordance and the `advanced` disclosure — neither acts on the task, and removing the close button is not what the criterion is asking for. The test pins the action (`create in Inbox` present; `cancel` and `create task` absent).
- The disclosure's label is one text node on purpose: an accessible name concatenates each child's *trimmed* text, so a summary split across spans is announced as "advanced· priority" no matter how wide the flex gap renders. The +/− glyph is `aria-hidden`.
- Not done, deliberately out of scope: (a) the card **title** still never reaches the agent through the prompt — if that is wanted it belongs as a `{task_title}` playbook var (`internal/playbooks`), additive and outside this phase's file list; (b) `verify-fix` cards do **not** inherit the root's `origin_quote`/`origin_files` (`verify.createFixTask` copies neither), so a fix for a captured card dispatches without the session context — pinned by the golden test as current behaviour, worth a follow-up decision.
- `web/node_modules` was installed (`npm ci`, then `npm i --no-save vitest jsdom @testing-library/react @testing-library/dom`); `package.json` and `package-lock.json` are unmodified. `web/dist/` rebuilt, untracked as before.

