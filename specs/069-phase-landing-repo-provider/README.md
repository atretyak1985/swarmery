# Push і PR/MR з екрану перевірки фази через спільний RepoProvider

**Started:** 2026-10-09 · **Status:** archived

Task-id: `2026-10-09-phase-landing-repo-provider` · Repo: `/Volumes/Work/swarmery` (module `tools/swarmery`) · Size: L

## Objective

Фаза плану, яка завершилась на гілці `swarm/phase-<id>`, сьогодні не має жодного виходу з дашборду, крім видалення гілки; залежна фаза падає 409 `deps-unmerged`, доки оператор не змерджить руками. Board-картки навпаки вже вміють «land» (`internal/api/tasks_review.go`: `git push` + `gh pr create`), але тільки для GitHub і без перевірки авторизації. План додає один пакет `internal/repoprovider` (GitHub через `gh`, GitLab через `glab`, визначення self-hosted), переводить на нього board land без зміни контракту, дає фазі екран перевірки (коміти, diff, вердикт) з кнопками **Push**, **Push + PR/MR (Draft)**, **Повернути агенту з коментарем**, зберігає URL/статус PR на фазі і підтягує CI/review/merged назад.

## Decisions (from the interview — all locked)

| # | Decision | Consequence in code |
|---|----------|---------------------|
| D1 | **Спільний RepoProvider для карток і фаз** | `landBoardTask` (`internal/api/tasks_review.go:260-380`) делегує в `internal/repoprovider`; exec-шар `reviewExec` (`internal/api/tasks_diff.go:60-100`) переїжджає туди як `repoprovider.Exec`. `tasks_review_test.go` (fakeReview, `TestLand*`) — регресійний контракт. |
| D2 | **Окремий landing-lifecycle поруч із done; phasegate не чіпаємо** | Нові daemon-owned колонки на `epic_phases` (`landing_state` none→ready→pushed→pr_open→merged / returned, `pr_url`, `pr_provider`, `pr_number`, `pr_status`, `pr_checked_at`, `landed_at`, `landing_error`). Вони НЕ входять у `ON CONFLICT … DO UPDATE SET` у `internal/wsingest/epics.go:1071-1095`, тому переживають re-ingest так само, як `run_branch`. `internal/phasegate` не змінюється (тест пінить `Input`). Merged прибирає `deps-unmerged` природно: `phaserun/base.go` бачить гілку в базі. |
| D3 | **Демон має власне сховище токена з MVP; скраб агентів — opt-in** | `internal/repoprovider/credstore`: `gh auth token --hostname <host>` → `<claudeacct.SecretsDir()>/vcs-<host>.env` (0600, той самий `secretEnvFromFile` контракт режиму); виклики `gh`/`glab` отримують `GH_TOKEN`/`GITLAB_TOKEN` з файлу і власний `GH_CONFIG_DIR`/`GLAB_CONFIG_DIR`. `SWARMERY_AGENT_SCRUB_VCS_TOKENS=1` вирізає `GH_TOKEN`, `GITHUB_TOKEN`, `GLAB_TOKEN`, `GITLAB_TOKEN`, `GH_CONFIG_DIR` зі spawn-env у `internal/runcore/spawner.go:152` (після `claudeacct.SpawnEnvResolved`). Без прапорця — байт-у-байт як зараз. |
| D4 | **«Повернути агенту» дописує секцію в phase-doc і перезапускає на тій самій гілці** | `wsingest.AppendOperatorFeedback(docPath, text, now)` вставляє `## Operator feedback (YYYY-MM-DD HH:MM)` перед `## Completion Report` (md = truth, як `TickPhaseChecklist` у `internal/wsingest/tick.go`). `phaserun.StartOptions.Returned` обходить лише blocked re-run guard і тепло перевикористовує leftover worktree/гілку (`service.go:656-680` уже вміє). Тики критеріїв не знімаються автоматично; секція фідбеку наказує виконавцю перевірити й зняти ті, що більше не тримаються. |
| D5 | **Блок `vcs` у `.claude/project.json` + локальний override** (взято рекомендований варіант — оператор натиснув PROCEED без відповіді) | `overlays/_schema/project.schema.json` + `overlays/example/` отримують `vcs: {provider: auto\|github\|gitlab, baseBranch, forkRemote, allowPushToBase}`; читається через `pluginreq.ReadProjectConfig` (`internal/pluginreq/pluginreq.go:125`). `allowPushToBase` і відповідь «self-hosted → gitlab» зберігаються в `.claude/settings.local.json` під `swarmery.vcs` (існуючий implicit overlay, `internal/api/settings_overlays.go:44`). Правило злиття: local > project.json > auto-detect. |

## Architecture (real paths)

- **`internal/repoprovider/`** (new): `provider.go` (interface `Provider`: `Kind`, `Terms`, `AuthStatus`, `Push`, `OpenChangeRequest`, `Status`), `detect.go` (origin URL → kind; unknown host → `/api/v4/version` probe → ask), `exec.go` (`Exec` boundary, stdout/stderr separate, `Look`), `errors.go` (`ErrNoRemote`, `ErrNotAuthenticated`, `ErrNoPushAccess`, `ErrRemoteDiverged`, `ErrBinaryMissing`, `ErrBaseRefused` — classified from stderr), `github/` (`gh`), `gitlab/` (`glab`), `credstore/` (0600 store + redaction), `config.go` (vcs block + local override).
- **API** (`internal/api/`): `vcs.go` (`GET /api/projects/{id}/vcs`, `PUT …/vcs/provider`, `POST …/vcs/login`), `phase_landing.go` (`GET /api/epics/{taskId}/phases/{phaseId}/review`, `POST …/land`, `POST …/landing/refresh`), `tasks_review.go` (refactor only). Route registration in `internal/api/routes.go:401-435`. New 409 codes go to `internal/api/runconflict.go`.
- **Store**: migration `internal/store/migrations/0103_phase_landing.sql`; DTO `epicPhaseDTO` (`internal/api/epics.go:50`) gets `landing` object; TS mirror `web/src/api/types.ts` `EpicPhase`.
- **phaserun**: `StartOptions.Returned` (`internal/phaserun/service.go:316`), prompt line in `internal/phaserun/prompt.go` only when returned, completion resets `landing_state` returned→none.
- **Poller**: `internal/repoprovider/landpoll` + 10-min ticker in `cmd/swarmery/main.go` (pattern of the 15-min decide labeler at `main.go:2585`).
- **Web**: `web/src/pages/plans/PhaseReview.tsx` (new Review tab in `PhasePanel.tsx` `PHASE_TABS`), `web/src/workspace/TaskDiff.tsx` split into presentational `DiffView`, `web/src/components/VcsAuthBanner.tsx` in `ProjectWorkspaceLayout.tsx`, landing chip on `PhaseCard.tsx`, "Open PR" per branch in the `deps-unmerged` refusal (`web/src/api.ts:2249-2300` `PhaseRunBranchError`).

## Phase sequencing

| # | Phase | Doc | Depends on | Parallel |
|---|-------|-----|------------|----------|
| 1 | RepoProvider core, GitHub via gh, credstore | `phase-1-repoprovider-core.md` | — | — |
| 2 | Board land on RepoProvider + agent env scrub flag | `phase-2-board-land-and-scrub.md` | 1 | with 3 |
| 3 | Landing schema, vcs config, phase review + land API | `phase-3-phase-landing-api.md` | 1 | with 2 |
| 4 | Return to agent with feedback | `phase-4-return-to-agent.md` | 3 | with 5, 6 |
| 5 | Plans UI: Review tab, landing chip, auth banner | `phase-5-plans-review-ui.md` | 3 | with 4, 6 |
| 6 | GitLab via glab + self-hosted detection | `phase-6-gitlab-provider.md` | 3 | with 4, 5 |
| 7 | PR/MR status poller and merged lifecycle | `phase-7-status-poller.md` | 5, 6 | with 8 |
| 8 | Device-flow login and PAT without CLI | `phase-8-device-flow-and-pat.md` | 5, 6 | with 7 |
| 9 | Quality gate, docs, dogfood install | `phase-9-quality-gate.md` | 2, 4, 7, 8 | — |

**Critical path:** 1 → 3 → 5 → 7 → 9. Phases 2, 4, 6, 8 are parallel legs. Out of scope (deferred, user's stage 4): fork workflow (push to fork, PR to upstream — `vcs.forkRemote` is reserved in the schema but refused with a clear 409 until then), Bitbucket/Gitea providers.

## Cross-cutting risks

- **Refactoring live board land (D1).** Mitigation: Phase 2 keeps every `TestLand*` in `tasks_review_test.go` byte-identical in intent; only the fake moves (`fakeReview` → `repoprovider.FakeExec`).
- **Re-ingest wiping landing columns.** Mitigation: Phase 3 ships a store test that upserts a phase twice and asserts `landing_state`/`pr_url` survive, mirroring `migrate_0043`-style tests.
- **Token leaking into logs/422 `detail`.** Mitigation: every stderr/stdout that leaves `repoprovider` passes `credstore.Redact`; a test feeds a fake `ghp_…` token through a failing push and asserts the 422 body has `***`.
- **Agent env scrub breaking skills that call `gh` themselves.** Mitigation: opt-in only (D3); README of `tools/swarmery` documents the flag and what breaks.
- **`gh`/`glab` output format drift.** Mitigation: use `--json` everywhere (`gh pr create` has no JSON — keep `firstURL` scan; `gh pr view --json`, `glab mr view --output json`).
- **Push to base.** Refused by default (`push-to-base-refused`); `--force` is never passed anywhere; diverged remote branch → 422 with the exact `git fetch` / `git rebase` hint.
- **Daemon coverage floor 70%** (`swarmery-ci.yml`): new packages ship with fake-exec tests ≥80%.

## Definition of Done

- All SC-1…SC-15 in `spec.md` ticked by the phase that covers them; `make build && make test` green in `tools/swarmery`; `cd web && npm run build && npm test` green; `bash scripts/scan-flavor.sh` reports `✓ clean`.
- Board land behaves exactly as before for an operator (same 422 hints), now through `repoprovider`.
- From a finished phase's Review tab an operator pushes `swarm/phase-<id>` and opens a PR (GitHub) or MR (GitLab, incl. self-hosted) with Draft, sees the URL on the phase card, and the dependent phase starts without `deps-unmerged` after the merge is detected.
- The human token lives only in `~/.swarmery/secrets/vcs-<host>.env` (0600) and never appears unredacted in daemon logs or API bodies.
- Daemon installed via `make install` and dogfooded once on this repo (Phase 9 Completion Report cites the PR URL it opened).
