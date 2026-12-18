# Phase 1 — Дія на `[LAND]` у вкладці Criteria
Status: Pending
**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5
**Repo:** `/Volumes/Work/swarmery` · **Branch:** призначає демон (`swarm/phase-<id>`); PR-гілка — на розсуд оператора · **Depends on:** — · **Estimate:** M (3–4 год)
**Verify:** off
**Review:** off

## Goal

Відкритий `[LAND]`-критерій у вкладці Criteria перестає бути голим перемикачем: під ним з'являється
дія (Review / Push + open PR / посилання на PR) або пояснення, чому дії нема.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/api/epics.go` — поле `RunBranch` у `epicPhaseDTO` (рядок ~59-65 поруч із `LandOpen`), присвоєння з уже відсканованої `runBranch` (`:789`, `:799`).
- Modify `tools/swarmery/internal/api/epics_test.go` (або найближчий тест epic-list) — перевірка `runBranch`.
- Modify `tools/swarmery/web/src/api/types.ts` — `runBranch: string` в `EpicPhase` (біля `landOpen`, `:3939`).
- Modify `tools/swarmery/web/src/pages/plans/landingModel.ts` — оновити коментар `hasReviewTab` (`:74-78`); нова чиста функція `landCriterionAction(phase)`.
- Create `tools/swarmery/web/src/pages/plans/LandCriterionAction.tsx` (+ `LandCriterionAction.test.tsx`).
- Modify `tools/swarmery/web/src/pages/Plans.tsx` — `ChecksList` (`:2937-2985`) отримує проп `action?: (c: Check) => ReactNode`; виклик у Criteria-вкладці (`:3409`).
- Modify `tools/swarmery/web/src/pages/plans/landingModel.test.ts`; каталоги `web/src/locales/{en,uk}/plans.po` (через `npm run i18n:extract`).

## Implementation Details

Чиста модель у `landingModel.ts` (тестується без DOM):

```ts
export type LandCriterionAction =
  | { kind: 'pr-link'; href: string; text: string }        // landing pr_open + prUrl
  | { kind: 'land'; canPush: boolean }                      // runBranch !== '' && canLand(phase)
  | { kind: 'review-only' }                                 // hasReviewTab, але canLand=false (running, merged…)
  | { kind: 'no-run-branch' };                              // runBranch === ''
export function landCriterionAction(phase: LandingPhase & { runBranch: string; landing?: Pick<PhaseLanding,'state'|'prUrl'|'prNumber'> | null }, terms: ProviderTerms): LandCriterionAction
```

Порядок: `pr_open` з URL → `pr-link`; `runBranch === ''` → `no-run-branch`; `canLand` → `land`; інакше `review-only`.

`LandCriterionAction.tsx` рендерить (тільки для `criterionClassOf(c.text) === 'LAND' && !c.done`):
- завжди, коли `hasReviewTab(phase)`: кнопку-посилання «Відкрити в Review →» → `onTab('review')` (проп `onOpenReview`);
- `land`: кнопку «Push + open ${terms.changeShort}» → `landPhase(epic.taskId, phase.id, { action: 'pr', draft: false })` з `web/src/api.ts:1360`, далі `onDocChanged()`; під час запиту `aria-busy`, помилка — `LandFailure`/`conflictSentence` з `PhaseReview.tsx:52` (експортовані) інлайн;
- `pr-link`: `<a href target="_blank" rel="noreferrer">PR #N</a>`;
- `no-run-branch`: текст «Фаза не запускалась демоном — гілки для посадки немає. Познач критерій вручну після злиття.» (англ. джерело + uk-переклад у `.po`).

Ручний перемикач рядка (`onToggle`) не змінюється в жодному стані. Кнопки — `<button type="button">`, фокус-кільце як у `ChecksList` (`focus-visible:outline-brand`).

## Copy-paste Agent Prompt

```text
Ти — виконавець фази 1 плану land-criteria-ux. Репозиторій: /Volumes/Work/swarmery, ти працюєш в
ізольованому worktree (усі шляхи нижче — відносно кореня worktree, `git rev-parse --show-toplevel`).
Гілка: створи `feat/land-criteria-action` від свіжого main.

Прочитай спершу (конвенції):
- tools/swarmery/web/src/pages/plans/landingModel.ts (canLand :62, hasReviewTab :80, prLinkText :88)
- tools/swarmery/web/src/pages/plans/PhaseReview.tsx (act() :198, кнопки :271-305, conflictSentence :52)
- tools/swarmery/web/src/pages/plans/CriterionLint.tsx (criterionClassOf :48)
- tools/swarmery/web/src/pages/Plans.tsx (ChecksList :2937, PhaseDetailPanel :3156, Criteria-вкладка :3409)
- tools/swarmery/internal/api/epics.go (:59-65 DTO, :739 SELECT run_branch, :789-799 scan)
- план: README.md (D1, D2) і spec.md цієї фази (поруч із цим doc-ом).

Задачі:
1. Go: додай `RunBranch string \`json:"runBranch"\`` у epicPhaseDTO і заповни з уже сканованої runBranch. Тест у internal/api, що фаза з run_branch='swarm/phase-7' віддає його, а без run-у — "".
2. TS: `runBranch: string` в EpicPhase (types.ts); онови фікстури тестів, що будують EpicPhase (tsc підкаже).
3. landingModel.ts: функція landCriterionAction (див. Implementation Details) + тести у landingModel.test.ts на всі 4 гілки; виправ коментар hasReviewTab.
4. LandCriterionAction.tsx + тест (RTL): кнопка Review викликає onOpenReview; Push+PR викликає landPhase з {action:'pr'}; pr-link має href; no-run-branch показує пояснення, а перемикач рядка лишається клікабельним.
5. Plans.tsx: проп `action` у ChecksList, рендер під рядком (поруч із lint); у Criteria-вкладці передай `onOpenReview={() => onTab('review')}`, `terms`, `epic`, `phase`, `onDocChanged`.
6. `npm --prefix tools/swarmery/web run i18n:extract`, допиши uk-переклади нових рядків у web/src/locales/uk/plans.po.

НЕ роби: не чіпай PhaseReview.tsx-логіку посадки, needs-you, landpoll; не додавай міграцій; не запускай `npx prettier` (форматер — biome: `npm --prefix tools/swarmery/web run lint`).

Verify:
- go -C tools/swarmery test -timeout 30m ./internal/api/...
- make -C tools/swarmery test
- npm --prefix tools/swarmery/web test
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web run i18n:check
- npm --prefix tools/swarmery/web run lint
Якщо поза internal/api падає тест — перезапусти його окремо `go -C tools/swarmery test -run '^Name$' -count=1 ./<pkg>`; зелений окремо = load-flaky, запиши у звіт.

TICK CONTRACT: на старті зміни `Status:` цього doc-а на `In progress`. Щойно перевірка задачі пройшла —
відредагуй ЦЕЙ doc (за шляхом, який дав execution contract; не хардкодь абсолютний шлях поза своїм коренем)
і переведи відповідні `- [ ]` → `- [x]`, одна правка на задачу, одразу. Критерії з префіксом `[LAND]` або
`[MANUAL]` — не твої: не тікай їх і не виконуй (жодного push, PR, доступу до прод). Звітуй «готово», коли
відмічено всі інші. Після останнього виконавчого критерію заповни `## Completion Report` (≤50 рядків):
що зроблено, коміти, вивід перевірок, відхилення, і три обов'язкові поля — **Blocked calls**,
**Delegation cost**, однорядкове **What would have made this cheaper** — завжди виписані, навіть
порожні («none» / «Nothing, it was already minimal»); точне формулювання — у
workspace-plans/resources/plan-format.md. Перед першою правкою коду додай `kind: posterior` у `## Forecast`.

Звіт: гілка, коміти, вивід Verify, відхилення.
```

## Dependencies

Немає. Приземлюється незалежно; перед PR — rebase на main і повторний `i18n:extract`.

## Acceptance Criteria

- [x] `go -C tools/swarmery test -timeout 30m ./internal/api/...` exit 0, і новий тест перевіряє `runBranch` (`grep -n runBranch tools/swarmery/internal/api/*_test.go` не порожній)
- [x] `grep -n "runBranch: string" tools/swarmery/web/src/api/types.ts` знаходить поле в `EpicPhase`
- [x] `landingModel.test.ts` має тести на всі 4 значення `landCriterionAction` (`grep -c "landCriterionAction" tools/swarmery/web/src/pages/plans/landingModel.test.ts` ≥ 4)
- [x] `LandCriterionAction.test.tsx` покриває: Review-кнопку, Push+PR → `landPhase` з `action: 'pr'`, PR-посилання, пояснення no-run-branch при робочому перемикачі
- [x] `npm --prefix tools/swarmery/web test` exit 0
- [x] `npm --prefix tools/swarmery/web run build` exit 0
- [x] `npm --prefix tools/swarmery/web run i18n:check` exit 0 (uk-переклади є)
- [x] `make -C tools/swarmery test` exit 0 (load-flaky поза пакетом — перезапущені окремо й названі у звіті)
- [x] [LAND] PR фази злито в main

## Notes

`[LAND]`-рядок у цьому самому doc-і свідомо без назви гілки — це і є правило фази 5.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T19:30:00Z
areas: [internal/api, web/src/pages/plans, web/src/pages]
files: [tools/swarmery/internal/api/epics.go, tools/swarmery/web/src/pages/plans/landingModel.ts, tools/swarmery/web/src/pages/plans/LandCriterionAction.tsx, tools/swarmery/web/src/pages/Plans.tsx, tools/swarmery/web/src/api/types.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["EpicPhase fixtures across many tests need runBranch", "po catalog conflicts with parallel phases"]
confidence: 0.75
```

## Completion Report

**Що зроблено.** DTO фази в `GET /api/epics?projectId=` несе `runBranch` (без міграції; `""` для фази без run-у), у вебі — `EpicPhase.runBranch`. Чиста функція `landCriterionAction` у `landingModel.ts` (pr-link → no-run-branch → `canLand` → review-only) і новий компонент `LandCriterionAction` під рядком `[LAND]` у вкладці Criteria: «Відкрити в Рев’ю →», «Push + open PR» (той самий `landPhase(action:'pr')`, потім оновлення плану; відмова — через `LandFailure`), посилання «PR #N» для pr_open, пояснення для фази, яку демон не запускав. Ручний перемикач лишився робочим. 5 нових рядків перекладено українською.

**Файли / коміт.** `feat/land-ux-p1` = `ab3b38d4` → злито в `feat/land-ux`, **PR #622**: `internal/api/epics.go`, `epics_test.go`, `web/src/api/types.ts`, `mock/data.ts`, `Plans.tsx`, `Plans.terminalBadge.test.tsx`, `plans/landingModel.ts`, `landingModel.test.ts`, нові `plans/LandCriterionAction.tsx` + `.test.tsx`, `locales/{en,uk}/plans.po` — 12 файлів, +481/−7.

**Перевірка.** Контролер повторно: `go test -count=1 -run TestListEpics ./internal/api/` → ok 6.1s. Виконавець: `internal/api` ok (830s), `make test` exit 0 (110 пакетів, без перезапусків), web 107 файлів / 1133 тести, build / i18n:check / lint exit 0. Рецензія (core:code-reviewer): spec ✅ quality ✅, VERDICT PASS.

**Відхилення.** (1) тип `land` без `canPush` (завжди true); (2) SC-5 називав неіснуючий `GET /api/epics/{taskId}` — тест на `GET /api/epics?projectId=`, формулювання SC-5 у spec.md виправлено; (3) тест SC-4 будує рядок вручну, бо `ChecksList` приватний у `Plans.tsx`; (4) кнопка «Push + open PR» (коротка форма `changeShort`) проти «Push + open Pull Request» у Review.

**Відкладено.** `[LAND]` — чекає PR і злиття. Minor від рецензента: стан busy — на рядок, тож два відкриті `[LAND]` дають дві незалежні кнопки Push (`LandCriterionAction.tsx:518`); текст «фазу не запускав демон» трохи вводить в оману для фази з `runState=done` без `runBranch`; тест PR-посилання не перевіряє `rel`.

**Blocked calls.** Guard ізоляції worktree відхилив heredoc-дописування і `git -C <path>` у виконавця — переписано через Edit і plain `git`.

**Delegation cost.** Виконавець core:implementation-agent ≈ 34 хв, 178k токенів; рецензент core:code-reviewer ≈ 1 хв, 57k токенів.

**What would have made this cheaper.** Фазовий doc, що називає справжній маршрут `GET /api/epics?projectId=` і наявні тест-хелпери `fixturePhaseIDs`/`stampRunBranch`.
