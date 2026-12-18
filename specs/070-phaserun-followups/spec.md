# Хвости після плану phaserun-outcomes-review — spec

Task-id: `2026-10-10-phaserun-followups` · Repo: `/Volumes/Work/swarmery` (module `tools/swarmery`) · Size: M

## Problem

`NEXT.md` плану `2026-10-09-phaserun-outcomes-review` лишив три дефекти поза фазами: (1) план, остання фаза
якого закрита ручним тиком або `[LAND]`-тиком landpoll, ніколи не отримує рев'ю всієї гілки, бо хук
`maybePlanReview` викликається лише зі `stamp` після headless-рану; (2) verifier і reviewer запускаються з
`bypassPermissions` і можуть викликати API демона (`curl 127.0.0.1:7777/...`) — читати або мутувати стан,
який вони мають лише оцінювати; (3) `swarmery install` після невдалого `launchctl bootstrap` (exit 5, I/O
error) лишає демон вимкненим без спроби підняти вже зареєстровану службу і без підказки оператору.

## Acceptance criteria

- [x] **SC-1** — Ручний тик, що закриває останній відкритий критерій останньої фази плану (`PATCH /api/epics/{taskId}/docs`), запускає рев'ю гілки плану тим самим шляхом, що й `stamp` (один виклик, single-flight збережено); тест на рівні API з фейковим сервісом.
- [x] **SC-2** — `[LAND]`-тик landpoll, що закриває останній критерій, запускає те саме рев'ю; тест у `landpoll` з фейковим хуком.
- [x] **SC-3** — Verifier і reviewer отримують у `--disallowedTools` патерни, що блокують `curl`/`wget`/`http` до `127.0.0.1:<port>` і `localhost:<port>` демона (порт з конфігурації), і промпт каже про це; `ToolDenyArgs`-тест пінить точний argv.
- [x] **SC-4** — Після вичерпання спроб `launchctl bootstrap` інсталятор, якщо служба все ще зареєстрована, робить `launchctl kickstart -k` і повідомляє результат; якщо ні — друкує точну команду ручного відновлення; тест з фейковим Runner на обидві гілки.
- [x] **SC-5** — `make test` і `cd web && npm test` зелені; покриття Go ≥ 70 % не падає.
- [ ] **SC-6** — Кожна фаза запущена з дашборду як headless-ран тиру M з `**Verify:** normal`; результати ранів (route_decisions.applied, verification_runs) видно у `GET /api/phaseruns/report`.
