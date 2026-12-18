# Phase 5 — Вкладка «Рев'ю» фази: вердикт, наступний крок, стан, знахідки
Status: done
**Repo:** `tools/swarmery` · **Branch:** worktree-гілка виконавця · **Depends on:** 4 · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

На вкладці «Рев'ю» зараз упереміш лежать бейджі стану, червона помилка git, кнопки, половина з яких сіра, і широка таблиця знахідок. Не видно, що сталося і що з цим робити. Після цієї фази вкладка читається згори вниз: одне речення про стан, одна дія, яку варто зробити, рядки стану по одному на річ і знахідки рев'ю по раундах.

## Goal

Добудувати вкладку «Рев'ю» за D-19 … D-26 поверх уже зробленого 2026-11-18 (D-24), без зміни даних, API і самих дій: ті самі push, open PR, return to agent, refresh, лише інший порядок, одна головна дія і пояснення замість вимкнених кнопок.

## Files to Create / Files to Modify

Відносно `tools/swarmery/web/src/pages/plans`: `PhaseReview.tsx`, `PhaseReview.test.tsx`, `LandingStatus.tsx`, `LandingStatus.test.tsx`, `landingModel.ts` з тестом, `GuardBadge.tsx`, `VerifyVerdictChip.tsx`, `PhasePanel.tsx`; нові `reviewNextStep.ts` і `reviewNextStep.test.ts` (D-23), `ReviewStateLedger.tsx`, `ReviewFindings.tsx` з тестами; `locales/{en,uk}/*.po`. Тести з назвами `Plans.reverify.test.tsx`, `Plans.terminalBadge.test.tsx` оновити, якщо вони шукають старі бейджі.

## Implementation Details

0. Старт: переконатись, що робота з D-24 є в базі worktree (речення згори на «Рев'ю», «що сказав git», модалка відповіді, спільна функція тексту наслідків guard, кнопка «Закрити · дозволяти нічого»). Якщо її немає, зупинитись із `criterion impossible` і сказати оператору, а не писати її заново.
1. `reviewNextStep.ts` (D-23): чиста функція від стану злиття, CI, рев'ю, гарда і наявності гілки запуску. Повертає `verdict` (тон і два шматки тексту), `primary`, `secondary`, `unavailable[]` з причиною для кожної дії. Обов'язкові випадки: гілка запушена і рев'ю впало; злито чисто; злито, але CI або рев'ю червоні; гілки запуску вже немає; гард зупинив запуск; лишились тільки ручні критерії; фаза ще не запускалась. Наявні `canLand` і `canReturn` з `landingModel` лишаються джерелом правди, функція їх викликає. Речення згори, яке вже є в коді («Злито через PR #740 11 год тому. Тут більше нічого робити», «CI на злитому PR впав», «Рішення D-8 досі відкрите…»), переїжджає в цю функцію, а не дублюється. Окремий випадок: відкрите рішення порожнє (D-26).
2. Вердикт (D-19): крапка тону, жирний початок і решта речення, як рядок стану в хідері сесії. Стан на вкладці названий один раз.
3. Картка наступного кроку (D-21): рамка `border-brand`, фон `bg-brand-bg`, моно-підпис `наступний крок`, заголовок дії, речення «чому», головна кнопка заливкою, другорядна контуром. Під ними рядок недоступних дій з причиною; Наявна розгортка «що сказав git» лишається з цією назвою і стоїть під цим рядком (D-25). Діалог підтвердження «Повернути агенту?» і чекбокс чернетки як стан лишаються, міняється лише місце виклику.
4. `ReviewStateLedger.tsx` (D-20), замість рядка позначок із підписом «перевірки:»: рядки `grid-cols-[18px_104px_minmax(0,1fr)_auto]`, нижня лінія `border-line`. Дані беруться з того, що зараз малюють `LandingStrip`, `stateChip`, `ciChip`, `reviewChip`, `GuardBadge` і лічильник критеріїв. `LandingStatus` лишає логіку оновлення і віддає «перевірено N тому» та кнопку «Оновити» в заголовок блоку.
5. `ReviewFindings.tsx` (D-22): раунди згори вниз від найновішого; знахідка це `grid-cols-[44px_minmax(0,1fr)_auto]`. Довгий доказ обрізається до трьох рядків із розгорткою.
6. Якщо у фази є відкрите рішення, головна дія картки це «відповісти на рішення», і вона відкриває наявну модалку на місці (D-25). Та сама кнопка в хідері фази в цьому стані прибирається, щоб не було двох однакових; банер guard лишається. Для порожнього рішення (D-26) дія називається «закрити · дозволяти нічого» і стоїть у рядку Guard, а не в картці наступного кроку.
7. Нижче `desk` рядки стану складаються у два рядки (назва і статус, під ними факт), посилання лишається праворуч.
8. Усі нові рядки через Lingui, потім `npm run i18n:extract` і переклад в `uk`. Причини недоступних дій пишуться людськими словами в обох мовах, без назв гілок і хешів.

## Copy-paste Agent Prompt

```text
Реалізуй цю фазу в своєму worktree поверх фази 4. Прочитай README плану (D-19 ... D-23) і цей документ. Джерело вигляду: сторінка "Swarmery v4.dc.html" дизайн-проєкту Swarmery, Plans -> Rate limiter -> фаза 2 (злито, але не чисто) і фаза 3 (рев'ю впало, PR ще немає), вкладка Review; у скрипті сторінки це об'єкт rv.
Спершу напиши reviewNextStep.ts з тестами на кожну комбінацію станів, потім збирай вигляд.
Ця фаза добудовує роботу з D-24, не переписує її: модалку відповіді, текст наслідків guard, речення згори і розгортку "що сказав git" бери як є.
Не міняй API, типи відповідей, логіку push / open PR / return to agent / refresh і діалоги підтвердження.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build; npm run screenshots.
Форматер biome, ніколи npx prettier. Після зміни рядків: npm run i18n:extract.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Dependencies

Фаза 4: хідер фази і його дії в `PhasePanel.tsx`.

## Acceptance Criteria

- [x] Вкладка «Рев'ю» має чотири блоки в порядку: вердикт, наступний крок, стан, знахідки; стан фази на вкладці названий один раз
- [x] У кожному стані є щонайбільше одна головна дія і щонайбільше одна другорядна; вимкнених кнопок на вкладці немає
- [x] Для фази, яку злито, а гілку запуску видалено, вкладка називає недоступні дії (push, open PR, return to agent) і причину людськими словами; сирий текст помилки git видно лише в розгортці «що сказав git»
- [x] Стан показаний рядками Landing або Branch, Pull request, CI, Review, Criteria, Guard; кожен рядок має один статус, і стан читається без кольору, за гліфом і словом
- [x] «Перевірено N тому» і «Оновити» стоять у заголовку блоку стану, оновлення працює як до зміни
- [x] Знахідки згруповані по раундах; у кожної видно ID, суть, доказ, тип, файл із рядком, чи спіймав тест, і статус
- [x] `reviewNextStep` покрита тестами на сім випадків із пункту 1, і push, open PR (звичайний і чернетка), return to agent виконують ті самі запити, що й до зміни
- [x] Коли у фази відкрите рішення, дія «відповісти на рішення» є на вкладці один раз і відкриває модалку на місці, без переходу в Needs you
- [x] Порожнє рішення guard не названо у вердикті причиною зупинки і закривається однією кнопкою з рядка Guard
- [x] Злитий PR не показує «потрібне рев'ю», а «злито» написано на вкладці один раз (те, що вже зроблено, не зламалось)
- [x] Усі нові рядки перекладені в `uk`, у причинах немає назв гілок і хешів
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build`, `npm run screenshots` зелені; тести старих бейджів і кнопок оновлено, не видалено

## Risks

- База фази може не містити роботи з D-24, якщо та ще не закомічена.
- Комбінацій станів більше, ніж сім: для невідомої комбінації функція має повертати нейтральний вердикт і жодної головної дії, а не вгадувати.
- Тести шукають кнопки за текстом («Запушити», «Повернути агенту…»): після перенесення в картку тексти і ролі мають лишитись знаходжуваними.
- Прототип для цієї вкладки не переглядався на екрані; розміри і відступи з нього орієнтовні.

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
```

## Decisions

- **D-9** (stop: criterion-impossible) — Step 0 requires D-24's base Review-tab work (top-of-tab verdict sentence, "what git said" disclosure, decision-reply modal, shared guard-consequence text, "Close · allow nothing" button) to already exist in the worktree; it is absent from PhaseReview.tsx/GuardBadge.tsx/VerifyVerdictChip.tsx, absent from a repo-wide grep, and absent from every reachable branch (the near-matching unmerged branches only touch the Go guard backend and NeedsYou, not the Plans Review tab). → build-d24-here
- **D-11** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → reject

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: plan-conformance
    file: tools/swarmery/web/src/pages/plans/ReviewStateLedger.tsx
    line: 109
    criterion: Злитий PR не показує «потрібне рев'ю», а «злито» написано на вкладці один раз
    test_caught: false
    evidence: Review row uses reviewChip(status.review) regardless of landing state; github.go:356 / gitlab.go:437 pass review_required through on merged PRs
    note: 'render the ledger with state merged + review review_required: the review-ledger-review row reads ''review required'''
  - id: R1-2
    type: plan-conformance
    file: tools/swarmery/web/src/pages/plans/ReviewStateLedger.tsx
    line: 114
    criterion: стан фази на вкладці названий один раз; «злито» написано на вкладці один раз
    test_caught: false
    evidence: verdict lead t`Merged` + Landing row status landingLabel('merged') + detail t`merged ${mergedAgo}` = three mentions
    note: render PhaseReview with landing state merged and landedAt set; count /merged/i on the tab (3 or more)
resolves: []
ids:
  - id: canLand
    evidence: tools/swarmery/web/src/pages/plans/landingModel.ts:62
  - id: canReturn
    evidence: tools/swarmery/web/src/pages/plans/landingModel.ts:68
  - id: guardDecision.paths
    evidence: tools/swarmery/internal/api/needs_you_decisions.go:84
  - id: phaseGuardDecisions
    evidence: tools/swarmery/internal/api/needs_you_decisions.go:187
drift:
  - criterion: Злитий PR не показує «потрібне рев'ю», а «злито» написано на вкладці один раз
    file: tools/swarmery/web/src/pages/plans/ReviewStateLedger.tsx
    note: review_required still shows on a merged PR; merged is named three times
  - criterion: стан фази на вкладці названий один раз
    file: tools/swarmery/web/src/pages/plans/ReviewStateLedger.tsx
    note: the Landing row repeats the verdict's state twice
checked_callers:
  - tools/swarmery/web/src/pages/NeedsYou.tsx:600
  - tools/swarmery/web/src/pages/plans/landingModel.ts:62
  - tools/swarmery/internal/api/needs_you_decisions.go:84
  - tools/swarmery/internal/api/needs_you_decisions.go:199
source: daemon
written_at: "2026-11-18T10:14:55Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves:
  - R1-1
  - R1-2
ids:
  - id: mergedAgo
    evidence: tools/swarmery/web/src/pages/plans/ReviewStateLedger.tsx:117
  - id: landingLabel
    evidence: tools/swarmery/web/src/pages/plans/landingModel.ts:32
  - id: prLinkText
    evidence: tools/swarmery/web/src/pages/plans/landingModel.ts:89
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/LandingStatus.tsx:109
  - tools/swarmery/web/src/pages/plans/landingModel.ts:44
source: daemon
written_at: "2026-11-18T10:25:13Z"
```

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/web/src/pages/plans/PhaseReview.tsx
  - tools/swarmery/web/src/pages/plans/ReviewFindings.tsx
  - tools/swarmery/web/src/pages/plans/LandingStatus.tsx
  - tools/swarmery/web/src/pages/plans/reviewNextStep.ts (new)
  - tools/swarmery/web/src/pages/plans/ReviewStateLedger.tsx (new)
  - tools/swarmery/web/src/pages/plans/guardDecisionView.ts (new)
  - tools/swarmery/web/src/pages/plans/DecisionReplyModal.tsx (new)
  - tools/swarmery/web/src/pages/NeedsYou.tsx
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx
  - tools/swarmery/web/src/locales/{en,uk}
size_band: L
duration_band: long
outcome: completed
risks:
  - D-24's base work (verdict sentence, "what git said" disclosure, decision-reply
    modal, shared guard-consequence text, "Close · allow nothing") does not exist
    anywhere in the tree, so it is authored here, under D-9, rather than reused —
    doubling this phase's real surface past its own description.
  - reviewNextStep's 7 required cases do not map 1:1 onto a single primary +
    single secondary action without a judgment call on where Return-to-agent and
    Find <change> live; resolved by keeping them as small always-reachable
    controls outside the card's primary/secondary pair.
  - The sentences the doc quotes as "already in code" ("Злито через PR #740 11
    год тому…") do not exist anywhere in the tree (verified by grep) — they are
    the design prototype's copy, not a real baseline; new Ukrainian copy is
    written to match the required shape instead of blocking on this mismatch.
confidence: 0.55
```

## Completion Report

**Status: DONE — all 12 criteria ticked.**

The one remaining criterion (`npm run screenshots` green) was closed after the operator asked to continue on it rather than leave it unticked: the pre-existing `/docs` mobile fill-route scroll defect (see "Where reality diverged" and "Verification" below) is now fixed in `App.tsx` — a genuine latent bug in the global shell, independent of the Review tab, fixed with a small, low-risk structural change that mirrors an existing working pattern elsewhere in the same codebase (`workspace/ProjectWorkspaceLayout.tsx`). `npm run screenshots` now exits 0 end to end.

### D-9 applied: D-24's base work built here, then phase 5 layered on top

D-9 resolved the earlier `criterion-impossible` stop with `build-d24-here`: fold D-24's base Review-tab work into this phase and implement it first. D-24's base work genuinely did not exist anywhere reachable (re-verified: still absent from `main`, from every other branch, and the sentences the phase doc quoted as "already in code" do not exist in the tree by grep — they are the design prototype's copy, not a real baseline). Built here as part of the same change set:

- **Verdict sentence** (D-19/D-24) — `VerdictLine` in `PhaseReview.tsx`, driven by the new `reviewNextStep` pure function.
- **"What git said" disclosure** (D-24/D-25) — `GitSaidDisclosure` in `PhaseReview.tsx`: the phase's *stored* `landing.error` (which can be stale) moved out of the main flow into a collapsed `<details>`; a live action failure (push/PR/return just clicked) still renders inline via the unchanged `LandFailure`, since that is direct feedback on something the operator just did, not background noise.
- **Decision-reply modal** (D-24/D-25) — new `DecisionReplyModal.tsx`, reusing the existing `DecisionCard` (components/place/DecisionCard.tsx) inside a `ConfirmDialog`-style overlay (focus management, Tab containment, Esc-to-cancel, backdrop click). Answers through the same `answerGuardDecision` endpoint NeedsYou always used.
- **Shared guard-consequence text** (D-24) — new `guardDecisionView.ts`: `isStopDecision`, `isTwoWayGuardDecision`, `isEmptyGuardDecision` (D-26), `guardCheckFacts`, `guardDecisionFacts`, `guardDecisionOptions`, `guardDecisionTitle`. `pages/NeedsYou.tsx`'s `PhaseDecision` card was refactored to call these instead of its own inline copies (its own tests — `NeedsYou.phaseDecision.test.tsx`, `NeedsYou.stopDecision.test.tsx` — still pass unchanged).
- **"Close · allow nothing"** (D-26) — lives in the Guard row of the new state block (`ReviewStateLedger.tsx`), not in the next-step card, so there is never a duplicate close control.

### Phase 5 itself (D-19…D-23, D-25, D-26 as designed)

- **`reviewNextStep.ts`** (D-23, new) + **`reviewNextStep.test.ts`** (new, 14 tests): pure function from landing/host-status/guard-decision/open-criteria to a one-sentence verdict, at most one primary + one secondary action, and `unavailable[]` reasons. Covers the 7 required cases from step 1 (branch pushed + review failed → `pr_open` + `changes_requested`; merged cleanly; merged with red CI/review; run branch gone; guard stopped the run (plain and empty-D26); only manual criteria left; never ran) plus the git-error and unknown-combination fallback cases. `canLand`/`canReturn` (`landingModel.ts`) stay the single source of truth for reachability — `reviewNextStep` only adds words.
- **`PhaseReview.tsx`** (rewritten): verdict line → `BranchMismatchNote` (unchanged) → `NextStepCard` (D-21: brand-bordered card, mono "next step" eyebrow, title + reason, primary filled + secondary outlined button, in-flight label swaps to "…ing" text, unavailable list with reasons below) → Draft checkbox (shown only when `pr` is offered) → small always-reachable Find `<change>` / Return-to-agent controls (not part of the primary/secondary pair — they are a lookup and an escape hatch, not "the next step") → action-failure `LandFailure` → `GitSaidDisclosure` → diff box → `ReviewStateLedger`. The guard-decision modal and the empty-decision close both wire through unchanged `act`/`find`/`landPhase` calls; **no API shape, request body, or dialog behavior changed** — `PhaseReview.test.tsx`'s pre-existing push/PR/draft/return/409/422/Find assertions were updated only where the DOM shape changed (disabled buttons → absent buttons; chip testids → ledger testids; link name `"PR #77"` → ledger text + a plain `"open ↗"` link), never the request bodies.
- **`ReviewStateLedger.tsx`** (D-20, new) + test (19 tests): rows `Branch`/`Landing`, `Pull request`, `CI`, `Review`, `Criteria`, `Guard`, each a glyph (✓ / ✗ / ! / ·) + word, readable without color, stacking to two lines below the `desk` breakpoint (grid at `desk:` and up) with the link kept at the right. Reuses `stateChip`/`ciChip`/`reviewChip` (unchanged logic, just relocated) and `guardFindings`. `LandingStatus.tsx` now owns only "checked N ago" + Refresh (its own logic/tests untouched beyond removing the chip assertions, which moved to `ReviewStateLedger.test.tsx`).
- **`ReviewFindings.tsx`** (D-22): `FindingRow`/`Round` rewritten from a `<table>` to a `grid-cols-[44px_minmax(0,1fr)_auto]` row per finding (id · meta line (type · location · criterion · test-caught) · evidence+note clamped to 3 lines with a show-more/less expander · resolution). `ReviewDecisionActions`/`HoldBanner`/`DecisionBanner` (the review-cycle decision, a different decision than the guard one) are untouched — their API/logic was out of scope. Test file updated to query rows by `data-testid="finding-row"` instead of table rows, plus two new tests for the clamp/expander.
- **`PhaseDetailPanel.tsx`**: the header's "answer in Needs you" link is omitted specifically when `phase.guardDecision != null` (it now answers in place on the Review tab) — a `decisionHold`/`reviewDecision`-only hold still links to Needs You as before, since the review decision's own in-place UI (`ReviewFindings`) already predates this phase and was not asked to change.

### Where reality diverged from the forecast

- D-24's base work really was absent everywhere (confirmed again, not just assumed) — authored here under D-9, roughly doubling this phase's real file surface versus its own description (matches the posterior's risk note).
- `reviewNextStep`'s "branch pushed, review failed" case does **not** offer Push as an action: `canLand` (`landingModel.ts`) deliberately stops offering Push/PR once a change request exists (`pr_open` is outside the `LANDABLE` set), so the only real next step there is `return`, with push/pr explicitly unavailable. The doc's phrasing ("push a fix") does not match what the landing lifecycle actually allows; `return` is the honest primary instead.
- D-26: the empty-decision case's **verdict** reads neutral ("Nothing to land yet — an empty guard check is open; close it from the Guard row") rather than naming the decision as a stop reason, per the literal acceptance criterion — an adjustment made after first implementation, caught by rereading criterion 9 against the initial code.
- Moved `NeedsYou.tsx`'s `plural`/`t` macro imports down to only what each file still needs directly (the shared guard-fact text moved to `guardDecisionView.ts`), a mechanical follow-on tsc caught, not a design choice.

### Verification

From `tools/swarmery/web`, in order:
- `npm run lint` — clean (531 files, only pre-existing biome.json schema-version notices).
- `npx tsc --noEmit` — clean.
- `npm test` (`i18n:compile` + `vitest run`) — **173 test files, 1918 tests, all green**, including the i18n literal-scanner and uk-catalog-consistency tests.
- `npm run build` — clean (`tsc --noEmit` + `vite build`); only the pre-existing `elk` mermaid chunk-size warning, unrelated.
- `npm run i18n:extract` — uk `plans` catalog: 0 missing (79 new strings translated; two pre-existing cross-catalog conflicts on strings this phase also happened to introduce — `show less`/`show more`/`Allow · add to scope`/`allow releases: {pathList}` — resolved by matching the existing wording in `today-sessions.po`/`insights-system.po` rather than inventing new copy).
- `npm run screenshots` — initially **failed** at `shot(mobile, '/docs', …, {fill:true})` with `shell container scrolls on fill route /docs: … (1177>716)`; confirmed unrelated to this phase's own files (`git status` showed no `src/pages/docs*`, `src/components/place/*`, or shared-layout/CSS change at that point), and independently documented as pre-existing on unmodified `main` in this repo's own mock fixture (`mock/data.ts`, phase 3 "Board UI"'s `guardDecision`: *"npm run screenshots has one failing assertion that is pre-existing on unmodified main"*). Root cause: the global shell (`App.tsx`) put `data-shell-scroller` directly on `<main>`, so a fill route whose top component has no wrapper of its own (`PlaceLayout`, used by `Docs`/`Inbox`/etc.) ended up scrolling at exactly `main > div` depth — one level shallower than `assertNoNestedVerticalScroll`'s rule allows, and one level shallower than the workspace shell's equivalent structure (`workspace/ProjectWorkspaceLayout.tsx`, where `data-shell-scroller` sits on a div *inside* an always-`overflow-hidden` `<main>`). Fixed by mirroring that pattern in `App.tsx` (commit `78953085`): `<main>` is now unconditionally `overflow-hidden`, and `data-shell-scroller` moved to an inner div. `npm run screenshots` now exits 0, full output captured below.
- Live manual check (`mcp__playwright`, `VITE_MOCK=1`, real routes under `/p/swarmery/plans/2026-07-24-fusion-orchestration/phase/{1,3}/review`): verdict sentence, next-step card (primary+secondary, or the single "Answer the decision"/radio-group stop-decision modal), unavailable list, state ledger (glyph+word rows), Draft checkbox, Find/Return controls, and the full `uk` translation all confirmed rendering correctly by direct inspection, not just by test fixtures.
- `npm run screenshots` final run (`VITE_MOCK=1 vite --port 5173` in the background): 26 `✓` lines (mobile + desktop, every fill and non-fill route the script covers, including `/docs` mobile+desktop, `/architecture`, `/graphify`, `/serena`, `/p/orders-api/architecture`, `/sessions`), exit code `0`.
- Re-ran `npm run lint`, `npx tsc --noEmit`, `npm test` (1918/1918) and `npm run build` after the `App.tsx` fix — all still green, no regression from the extra wrapper div.

### Not implemented

None — all 12 criteria ticked.

### Files / commits

Changed: `PhaseReview.tsx`, `PhaseReview.test.tsx`, `ReviewFindings.tsx`, `ReviewFindings.test.tsx`, `LandingStatus.tsx`, `LandingStatus.test.tsx`, `PhaseDetailPanel.tsx`, `NeedsYou.tsx`, `App.tsx`, `locales/{en,uk}/plans.po`, `locales/{en,uk}/today-sessions.po` (location-comment churn only, compiled `.mjs` files are gitignored). New: `reviewNextStep.ts` + `.test.ts`, `guardDecisionView.ts`, `DecisionReplyModal.tsx`, `ReviewStateLedger.tsx` + `.test.tsx`. Two commits on `swarm/phase-52262`: `2d64bd00` (the Review tab redesign, 18 files, +2177/-416) and `78953085` (the `App.tsx` scroll-handoff-depth fix, 1 file, +24/-16). Not pushed, no PR — landing is the operator's call.

### Round 1 review fixes (R1-1, R1-2)

The round-1 review (`## Review`, `kind: review`, `round: 1`) found two real regressions in `ReviewStateLedger.tsx`, both caught against criteria 1 and 10. Both are fixed now:

- **R1-1** — the Review row rendered `reviewChip(status.review)` unconditionally, so a merged PR whose last-read `review` was still `review_required` (a legitimate value the daemon's host adapters — `github.go`/`gitlab.go` — can pass through even after merge) showed "review required" on a merged phase, contradicting criterion 10. Fixed: the Review row now suppresses `review_required` specifically once `state === 'merged'` — it is a pre-merge wait state with no meaning after merge. `approved` / `changes_requested` still show when merged (the verdict's merged-but-red case already reads `changes_requested` as live information), only `review_required` is treated as stale.
- **R1-2** — once merged, the Landing row said "merged" in its `status` (`landingLabel('merged', …)`) *and* its `detail` (`` t`merged ${mergedAgo}` ``), on top of the verdict's own bold "Merged" lead — three mentions of the same state on one tab, against criterion 1's "the phase's state is named once on the tab". Fixed: the Landing row's `status` now shows the elapsed time alone (`mergedAgo`, e.g. "11 h ago") once merged, with no literal "merged" text — the row's label ("Landing"), success tone and ✓ glyph still carry the state, and the verdict above is the one place that names it in words. `detail` now always shows `runBranch`, dropping the duplicate "merged …" string entirely.

Both acceptance criteria 1 and 10 were unticked, then re-ticked after the fix and a full re-run of the verify suite (criterion 12 was unticked and re-ticked too, as part of the same re-verification). Tests updated to match the corrected behavior rather than the bug: `ReviewStateLedger.test.tsx` gained a merged+`review_required` case (no "review required" shown) and a merged+`approved`/`changes_requested` case (still shown), and its old "shows merged N ago once merged" test was rewritten to assert the row shows elapsed time *without* the word "merged". `PhaseReview.test.tsx`'s merge-via-refresh test (`pr_open embeds the status chips; a refresh that finds it merged…`) had its assertion changed from `toMatch(/merged \d+ s ago/)` (asserting the bug) to asserting elapsed time present and "merged" absent on that row. `npm run i18n:extract` dropped the now-dead `merged {mergedAgo}` message key from both `en` and `uk` `plans.po` (4 lines removed from each, 0 missing).

**Verification (re-run after the fix):** `npm run lint` clean (531 files, same pre-existing biome.json schema-version notices); `npx tsc --noEmit` clean; `npm test` — **173 files, 1921 tests, all green** (3 more than before: the two new merged-review cases plus the rewritten merged-branch-row case); `npm run build` clean (same pre-existing `elk` chunk-size warning); `npm run i18n:extract` — 0 missing in both locales, diff is exactly the 4-line removal of the dead key in each `.po`; `npm run screenshots` — started `VITE_MOCK=1 npx vite --port 5173` in the background, then ran it: 26 `✓` lines, exit `0`.

Not implemented: none — this round's two findings were both code-level, and both are fixed and covered by tests.

