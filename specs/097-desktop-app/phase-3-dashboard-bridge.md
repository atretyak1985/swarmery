# Phase 3 — Міст у дашборді: сповіщення, розблокування, мова
Status: Done
**Covers:** SC-5, SC-6, SC-7, SC-8, SC-18, SC-19, SC-20
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

Дашборд отримує один модуль `desktopBridge.ts`, який знає про застосунок. У браузері він нічого не робить, тож дашборд там поводиться як раніше. У застосунку три події сповіщень ідуть системними сповіщеннями через оболонку, замкнена сесія не показує банер, а просить оболонку розблокувати вікно, а мова дашборду передається в меню трею. Демон оголошує версію мосту полем `desktopBridge` у `/api/health`.

## Goal

`web/src/lib/desktopBridge.ts` (the one file naming the shell global), its callers, the bridge checks in `core`, and `desktopBridge: 1` in `/api/health` (AD-4, AD-6, contracts/desktop-bridge.md).

## Out of scope

- No page content or layout changes.
- No new npm dependency in `web/`.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/lib/desktopBridge.ts`, `desktopBridge.test.ts`, `desktopWiring.test.tsx`.
- Modify `tools/swarmery/web/src/lib/notifications.ts` (desktop route for the three events, `close_notification` on `permission_resolved`, `navigate` listener), `lib/dashboardSession.ts` (`emitLocked` → `dashboard_locked` in the app), `i18n/locale.ts` (`setLocale` → `set_locale`), `main.tsx` (boot-time `set_locale`).
- Modify `tools/swarmery/internal/api/health.go` (`DesktopBridgeVersion = 1`, field `desktopBridge`); create `internal/api/health_desktop_test.go`.
- Create `tools/desktop/core/src/{bridge.rs,settings.rs,locale.rs}`; create `core/tests/bridge_settings_locale.rs`.

## Implementation Details

- Tags and routes follow contracts/desktop-bridge.md: `approval:<id>` → `/needs-you?tab=approvals`, `session:<id>` → `/sessions/<id>`. The page clips title/body to 200/500 characters and drops a message the shell would refuse; the shell checks again (`NotifyRequest::valid`).
- `DashboardLockedBanner` is untouched: in the app `emitLocked` never raises the notice, so the banner never renders.
- The shell shows a notification only when its window is not visible-and-focused (FR-17) and keeps a tag→route map for clicks.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: tools/swarmery/web/src/lib/notifications.ts, lib/dashboardSession.ts, components/DashboardLockedBanner.tsx, i18n/locale.ts, lib/fetchRouting.test.ts (scanner pattern), internal/api/health.go.
Tasks: the Files and Implementation sections of this doc.
Do NOT: add an npm dependency; send a ticket, session or token over the bridge; change the browser behaviour.
Verify:
  cd tools/swarmery/web && npm test -- src/lib/desktopBridge.test.ts src/lib/desktopWiring.test.tsx src/lib/fetchRouting.test.ts
  cd tools/swarmery && go test -count=1 ./internal/api -run "TestHealth|TestDesktopBridge"
  cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test bridge_settings_locale
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

2

## Acceptance Criteria

- [x] `cd tools/swarmery/web && npm test -- src/lib/desktopBridge.test.ts src/lib/desktopWiring.test.tsx src/lib/fetchRouting.test.ts` passes (bridge no-op in a browser, checked messages, no secret in any payload, scanner: only `lib/desktopBridge.ts` names `__TAURI`)
- [x] `desktopWiring.test.tsx` passes: in the app an approval goes to `notify` and not to `Notification`, a resolved approval sends `close_notification`, a refused session sends `dashboard_locked` with no banner, `setLocale` sends `set_locale`; in a browser the banner and Web Notification behave as before
- [x] `cd tools/swarmery && go test ./internal/api -run "TestHealthAnnouncesDesktopBridge|TestDesktopBridgeVersionMatchesSPA"` passes
- [x] `cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test bridge_settings_locale` passes (13 tests: tag/title/body/route/locale rules, settings rules, strings parity)
- [x] `cd tools/swarmery/web && npm test` (whole suite) and `npm run lint` and `npx tsc --noEmit` exit 0
- [ ] [MANUAL] quickstart A1.5, A1.6, A2.5, A2.6 (first half), A2.7 on a Mac (SC-6, SC-8, SC-18, SC-19, SC-20)
- [ ] [LAND] phase PR merged into main

## Risks

- `tauri-plugin-notification` cannot take a shown notification down on macOS or Windows (`remove_active` is a no-op there): SC-19's second half holds on Linux only. See the Completion Report.

## Guard

```yaml
kind: guard
protected_paths:
  - "plugins/**"
  - "tools/swarmery/internal/store/migrations/*.sql"
  - "tools/swarmery/internal/linksig/**"
  - "tools/swarmery/internal/api/origin.go"
  - "tools/swarmery/cmd/swarmery/open_cli.go"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report

**Shipped (SC-5, SC-6, SC-7, SC-8, SC-18, SC-19 first half, SC-20).** The bridge module and its four callers, the `/api/health` field with a Go test that keeps it equal to the SPA constant, the shell's checks (`core/src/bridge.rs`), the settings file (`core/src/settings.rs`, atomic write, unknown fields dropped, newer schema ignored) and the strings (`core/src/locale.rs`, `strings/{en,uk}.json`).

**Verification:** `npm test` → 275 files, 2834 tests passed; `npm run lint` clean; `tsc --noEmit` clean; `go test ./internal/api/...` ok (88 s); `cargo test --test bridge_settings_locale` → 13 passed.

**Deviations:** SC-19 "a request resolved elsewhere removes the notification" — the page sends `close_notification` and the shell calls `remove_active`, which closes the notification on Linux only; on macOS and Windows the plugin (notify-rust underneath) cannot remove a delivered notification. A native removal (UNUserNotificationCenter / ToastNotificationHistory) is a follow-up, not done here. The click half of SC-19 works on both (`on_action`, `tap`).

**Decisions not in the doc**
- In the app `permissionState()` is `granted` and `requestPermission()` resolves true, so the dashboard's notification toggles work without the Web Notifications prompt — tools/swarmery/web/src/lib/notifications.ts
- The page sends its current language at boot, not only on a switch, so the tray follows the dashboard from the first render — tools/swarmery/web/src/main.tsx
- The `navigate` listener lives in `useBrowserNotifications` (mounted once in the app shell) — tools/swarmery/web/src/lib/notifications.ts

not implemented: none (SC-19 removal on macOS/Windows: platform limit above).

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
