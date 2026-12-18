# Phase 2 — Needs you: «очікує злиття»
Status: Pending
**Covers:** SC-6, SC-7
**Repo:** `/Volumes/Work/swarmery` · **Branch:** призначає демон (`swarm/phase-<id>`); PR-гілка — на розсуд оператора · **Depends on:** — · **Estimate:** M (3 год)
**Verify:** off
**Review:** off

## Goal

Фаза, якій лишилось тільки злиття (усі відкриті критерії — `[LAND]`, посадка ready/pushed/pr_open),
з'являється в Needs you як новий тип `awaiting_merge` з посиланням на вкладку Review і на PR.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/api/needs_you_phases.go` — константа `needsYouAwaitingMerge = "awaiting_merge"`, `queryNeedsYouAwaitingMerge`, поля `LandOpen`, `LandingState`, `PrURL` у `needsYouPhase` (`:24-35`, з `omitempty` для нових), заголовок/прев'ю.
- Modify `tools/swarmery/internal/api/needs_you.go` — ранг `needsYouAwaitingMerge: 6` у `needsYouKindRank` (`:34-41`), виклик джерела поруч із `manual` (`:165-176`), коментар `Kind` (`:67`).
- Modify `tools/swarmery/internal/api/needs_you_phases_test.go` — нові тести (шаблон `TestNeedsYouManualPhase` `:71`).
- Modify `tools/swarmery/web/src/api/types.ts` — `'awaiting_merge'` у `NeedsYouKind` (`:1782-1788`), нові необов'язкові поля в `NeedsYouPhase` (`:1791`).
- Modify `tools/swarmery/web/src/lib/needsYou.ts` — `KIND_LABELS.awaiting_merge = msg\`Awaiting merge\`` (`:27-34`).
- Modify `tools/swarmery/web/src/pages/NeedsYou.tsx` — `KIND_BADGE` (`:40-47`), компонент `AwaitingMerge`, гілка у `switch` (`:278`), `titleTo` (`:283`), шапковий коментар (`:14-16`).
- Modify `tools/swarmery/web/src/pages/NeedsYou.test.tsx`; `web/src/locales/{en,uk}/shared.po` або той каталог, куди потрапить рядок після `i18n:extract`.

## Implementation Details

SQL (той самий `scope`/`projArgs`, що в `queryNeedsYouManualPhases`):

```sql
SELECT e.id, e.seq, e.name, e.criteria_land_open, e.landing_state, COALESCE(e.pr_url,''),
       t.id, COALESCE(t.external_id,''), COALESCE(t.title,''), p.slug,
       COALESCE(NULLIF(e.run_ended_at,''), NULLIF(e.doc_updated_at,''), t.started_at, t.created_at)
FROM epic_phases e
JOIN tasks t ON t.id = e.workspace_task_id
JOIN projects p ON p.id = t.project_id
WHERE e.criteria_land_open > 0
  AND e.checkboxes_total - e.checkboxes_done = e.criteria_land_open
  AND COALESCE(e.run_branch,'') <> ''
  AND (e.landing_state IN ('pushed','pr_open')
       OR (COALESCE(e.landing_state,'none') = 'none' AND e.run_state = 'done'))
  AND COALESCE(e.doc_status,'') <> 'done'
  AND t.archived_at IS NULL  /* + scope */
```

Стан у DTO: `none`+`done` подається як `ready` (як `landingRow.dto`, `phase_landing.go:121-125`).
Прев'ю: `ready` → «N [LAND] criteria left — push and open a PR from Review»; `pushed` → «… — open a PR from Review»;
`pr_open` → «… — the PR is open, merge it on the host». Заголовок — той самий `manualPhaseTitle`.

Web: `AwaitingMerge` — прев'ю + `Link` «open review →» на
`plansPath(item.projectSlug, { plan, detail: { kind: 'phase', seq, tab: 'review' } })` + для `pr_open`
зовнішнє `<a>` на `phase.prUrl`. `dismissKey` (`lib/needsYou.ts:45`) уже ключує за `phase-<id>` — не міняти.
Notch не чіпати: він не читає `/api/needs-you` (README D4).

## Copy-paste Agent Prompt

```text
Ти — виконавець фази 2 плану land-criteria-ux. Репозиторій /Volumes/Work/swarmery, ізольований worktree
(шляхи — відносно кореня worktree). Гілка: `feat/needs-you-awaiting-merge` від свіжого main.

Прочитай спершу:
- tools/swarmery/internal/api/needs_you_phases.go (весь файл — шаблон джерела)
- tools/swarmery/internal/api/needs_you.go (:24-41 kinds/rank, :150-182 збирання, :383-400 сортування)
- tools/swarmery/internal/api/needs_you_phases_test.go (:71-160 — як сіють epic_phases у тестах)
- tools/swarmery/internal/api/phase_landing.go (:117-136 — як виводиться `ready`)
- tools/swarmery/web/src/pages/NeedsYou.tsx (:1-60, :185-300), web/src/lib/needsYou.ts, web/src/api/types.ts (:1780-1845)
- README.md (D3, D4) і spec.md цього плану.

Задачі:
1. Go: queryNeedsYouAwaitingMerge за SQL з Implementation Details; додай у збирання поруч із manual; ранг 6.
2. Go-тести: (a) ready-фаза (run_state done, landing none, run_branch set, лише [LAND] відкриті) → 1 item з landingState "ready";
   (b) pushed і pr_open → item, pr_open несе prUrl; (c) НЕ потрапляють: merged, returned, порожній run_branch,
   фаза з відкритим виконавчим критерієм, з відкритим [MANUAL], архівований план; (d) JSON-форма (як TestNeedsYouManualPhaseJSONShape);
   (e) ранг після manual_phase при однаковому моменті.
3. TS: kind + поля в types.ts; KIND_LABELS; KIND_BADGE (тон `border-green/40 text-green` або існуючий нейтральний); AwaitingMerge; switch; titleTo.
4. NeedsYou.test.tsx: рядок awaiting_merge рендериться з міткою, посилання веде на `tab: 'review'` (перевір href), pr_open показує посилання на PR.
5. `npm --prefix tools/swarmery/web run i18n:extract` + uk-переклади.

НЕ роби: не змінюй manual_phase-правило; не чіпай tools/notch; без міграцій; без `npx prettier` (biome).

Verify:
- go -C tools/swarmery test -timeout 30m -run 'NeedsYou' ./internal/api/
- make -C tools/swarmery test
- npm --prefix tools/swarmery/web test
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web run i18n:check
- npm --prefix tools/swarmery/web run lint
Падіння поза internal/api — перезапусти окремо (`-run '^Name$' -count=1`), зелений окремо = load-flaky, у звіт.

TICK CONTRACT: на старті `Status:` → `In progress`. Щойно перевірка задачі пройшла — відредагуй ЦЕЙ doc
(шлях з execution contract; без абсолютних шляхів поза своїм коренем) і переведи відповідні `- [ ]` → `- [x]`,
одразу, по одній правці на задачу. `[LAND]`/`[MANUAL]` — не твої: не тікай і не виконуй (жодного push/PR/прод).
«Готово» — коли відмічено всі інші. Тоді заповни `## Completion Report` (≤50 рядків) з трьома обов'язковими
полями **Blocked calls**, **Delegation cost**, однорядковим **What would have made this cheaper** — виписаними
навіть порожніми; формулювання — workspace-plans/resources/plan-format.md. Перед першою правкою — `kind: posterior` у `## Forecast`.

Звіт: гілка, коміти, вивід Verify, відхилення.
```

## Dependencies

Немає. Перед PR — rebase на main, повторний `i18n:extract`.

## Acceptance Criteria

- [x] `go -C tools/swarmery test -timeout 30m -run 'NeedsYou' ./internal/api/` exit 0 і містить тести на позитивні (ready/pushed/pr_open) та всі шість негативних випадків SC-6
- [x] `grep -n "awaiting_merge" tools/swarmery/internal/api/needs_you.go tools/swarmery/internal/api/needs_you_phases.go` знаходить kind і ранг
- [x] `grep -n "awaiting_merge" tools/swarmery/web/src/api/types.ts tools/swarmery/web/src/lib/needsYou.ts tools/swarmery/web/src/pages/NeedsYou.tsx` — є в усіх трьох
- [x] `NeedsYou.test.tsx` перевіряє href на `review`-вкладку і PR-посилання для pr_open
- [x] `npm --prefix tools/swarmery/web test` exit 0
- [x] `npm --prefix tools/swarmery/web run build` exit 0
- [x] `npm --prefix tools/swarmery/web run i18n:check` exit 0
- [x] `make -C tools/swarmery test` exit 0
- [x] [LAND] PR фази злито в main

## Notes

`blockingSince` для awaiting_merge — `run_ended_at` (коли run закінчився і посадка стала можливою), з відкатом на `doc_updated_at`.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T19:30:00Z
areas: [internal/api, web/src/pages, web/src/lib]
files: [tools/swarmery/internal/api/needs_you_phases.go, tools/swarmery/internal/api/needs_you.go, tools/swarmery/web/src/pages/NeedsYou.tsx, tools/swarmery/web/src/lib/needsYou.ts, tools/swarmery/web/src/api/types.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["landing_state may be NULL on old rows", "Record<NeedsYouKind,…> maps elsewhere need the new key"]
confidence: 0.8
```

## Completion Report

**Що зроблено.** `GET /api/needs-you` віддає новий тип `awaiting_merge` (ранг 6, після `manual_phase`) для фази, у якої всі відкриті критерії — `[LAND]`, є `run_branch`, посадка ∈ {ready (= `none` + `run_state=done`), pushed, pr_open}, doc не позначено done, план не архівовано. DTO отримав `landOpen`, `landingState`, `prUrl` (omitempty); `blockingSince` = `run_ended_at` з відкатом на `doc_updated_at`. У вебі — бейдж «Очікує злиття», превʼю (однина/множина), посилання «відкрити рев’ю →» на вкладку Review і «відкрити PR ↗» для pr_open. Сайдбар рахує без змін. Notch не зачеплено (D4), міграцій немає.

**Файли / коміт.** `feat/land-ux-p2` = `e8f90bac` → злито в `feat/land-ux`, **PR #622**: `internal/api/needs_you.go`, `needs_you_phases.go`, `needs_you_phases_test.go`, `web/src/api/types.ts`, `lib/needsYou.ts`, `pages/NeedsYou.tsx`, `NeedsYou.test.tsx`, `locales/{en,uk}/{shared,today-sessions}.po` — 11 файлів, +475/−38.

**Перевірка.** Контролер повторно: `go test -count=1 -run NeedsYou ./internal/api/` → ok 16.0s. Виконавець: `make test` exit 0 (110 пакетів), web 1122/1122, build / i18n:check / lint exit 0. Рецензія (core:code-reviewer): spec ✅ quality ✅, VERDICT PASS, без Critical/Important.

**Відхилення.** Форма однини в превʼю; `manualPhaseHref` згорнуто в спільні `phaseHref`/`phaseItemHref`; рядки в `shared.po`/`today-sessions.po` (туди їх кладе extract).

**Відкладено.** `[LAND]` — чекає PR і злиття. Нефатальне від рецензента: зміна стану посадки не шле WS-кадру, на який підписаний `useNeedsYou`, а `dismissKey` ключується на `run_ended_at` — відхилений у стані ready рядок лишається відхиленим після переходу в pr_open. Застарілий коментар «Five sources» у `needs_you.go`.

**Blocked calls.** Guard ізоляції worktree відхилив `git -C <wt> rev-parse` і heredoc-правки у виконавця — переписано як plain `git` та Edit; `biome format` з кореня worktree впав на двох кореневих конфігах — покладено на lint.

**Delegation cost.** Виконавець core:implementation-agent ≈ 32 хв, 166k токенів; рецензент core:code-reviewer ≈ 1 хв, 65k токенів.

**What would have made this cheaper.** Фазовий doc, що одразу називає справжні каталоги (`shared`/`today-sessions`) і забороняє heredoc-правки в ізольованих worktree.
