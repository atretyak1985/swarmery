# Хвости після плану phaserun-outcomes-review

**Started:** 2026-10-10 · **Status:** active

Task-id: `2026-10-10-phaserun-followups` · Repo: `/Volumes/Work/swarmery` (module `tools/swarmery`) · Branch: `feat/phaserun-followups-<n>` на фазу · Size: M · Spec: `spec.md`

## Objective

Закрити три дефекти, які `2026-10-09-phaserun-outcomes-review/NEXT.md` лишив поза фазами, і водночас дати
роутеру й верифікатору перші рани тиру M після деплою (SC-5 та SC-11 того плану). Кожна фаза — окремий
headless-ран з дашборду, з `**Verify:** normal`; фази 1 і 2 ще й з `**Review:** on`.

## Decisions

| # | Decision | Consequence in code |
|---|----------|---------------------|
| D1 | **Один хук рев'ю плану для всіх шляхів закриття** | `phaserun.Service` експортує `MaybePlanReview(phaseID int64, docPath string)` (обгортка над наявним `maybePlanReview`, `internal/phaserun/plan_review.go:100`); API (`internal/api/epics.go:1272 patchPlanDoc`) і `landpoll` (`internal/repoprovider/landpoll/landpoll.go:339 tickLand`) викликають його через інтерфейс `PlanReviewHook` з одним методом, щоб пакети не залежали від `phaserun` напряму. |
| D2 | **Заборона API демона — патерни інструментів, не мережевий sandbox** | `internal/verify/runner.go ToolDenyArgs` отримує `DaemonDenyPatterns(port int)` → `Bash(curl:*127.0.0.1:7777*)`, `Bash(curl:*localhost:7777*)`, те саме для `wget` і `http`; застосовується і до reviewer (`internal/phaserun/review.go` спавнить через той самий runner). Порт — з конфігурації демона (`SWARMERY_PORT`, типово 7777). |
| D3 | **Інсталятор: kickstart як останній крок, ніколи не «тихо вимкнено»** | `installer.System.bootstrapWithRetry` після невдачі перевіряє `registered()`; якщо так — `launchctl kickstart -k <target>` і успіх, якщо служба відповідає на `launchctl print`; інакше — помилка з рядком `launchctl bootstrap gui/<uid> <plist>` для ручного відновлення. |

## Architecture (real paths)

- `tools/swarmery/internal/phaserun/plan_review.go` (експорт), `internal/api/epics.go` (`patchPlanDoc`: після успішного запису — чи закрився останній відкритий критерій документа; `wsingest.CountCheckboxes`), `internal/api/server.go` (інжекція хука), `internal/repoprovider/landpoll/landpoll.go` (`tickLand`), тести поруч.
- `tools/swarmery/internal/verify/runner.go` (+ `runner_test.go`), `internal/phaserun/review.go` (спільний deny-list), промпти в `internal/verify/prompt*.go` (знайти за `ToolDenyArgs`).
- `tools/swarmery/internal/installer/installer.go` (+ `installer_test.go` з фейковим `Runner`).

## Phase sequencing

| # | Phase | Doc | Depends on | Parallel |
|---|-------|-----|------------|----------|
| 1 | Рев'ю плану після ручного та landpoll-тику | `phase-1-plan-review-hook.md` | — | with 2, 3 |
| 2 | Verifier і reviewer без доступу до API демона | `phase-2-verifier-daemon-deny.md` | — | with 1, 3 |
| 3 | Інсталятор: kickstart після невдалого bootstrap | `phase-3-installer-kickstart.md` | — | with 1, 2 |

**Critical path:** немає — три незалежні фази, кожна у власному worktree і гілці.

## Cross-cutting risks

- **Подвійне рев'ю плану.** Ручний тик і `stamp` можуть збігтися; `claimPlanReview`/single-flight у `plan_review.go` уже знімає це, хук лише додає тригер.
- **Патерни `--disallowedTools`.** Синтаксис `Bash(curl:*…*)` треба підтвердити в документації Claude Code перед реалізацією; тест пінить argv, а не поведінку CLI.
- **Coverage floor 70 %** — кожна зміна з тестом.

## Definition of Done

- SC-1…SC-6 відмічені; `make build && make test` зелені; PR на фазу або один спільний PR; після злиття `make install`.
