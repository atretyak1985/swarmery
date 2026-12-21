# Phase 2 — Вікно, вхід і межі навігації
Status: Done
**Covers:** SC-1, SC-2, SC-4, SC-5, SC-6
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

Застосунок отримує адресу з квитком від `swarmery open --print` і відкриває дашборд у своєму вікні вже розблокованим. Вікно лишається тільки на сторінках демона: інші сайти відкриваються в системному браузері, а file:, data:, javascript: та інші схеми відхиляються. Якщо сесія у вікні замкнулась, оболонка бере нову адресу і переходить на той самий шлях лише зміною фрагмента, тож сторінка не перезавантажується.

## Goal

The window shows the daemon unlocked (AD-2), only on the daemon origin (AD-3), and re-unlocks by fragment with one attempt at a time (AD-5, data-model.md).

## Out of scope

- No SPA changes (phase 3 sends `dashboard_locked`).
- No first-run screens (phase 4).

## Files to Create / Files to Modify

- Create `tools/desktop/core/src/unlock.rs` — `UnlockUrl::{accept,at}`, `decide_navigation`, `same_origin`, `split_origin`, `is_app_url`, `route_of`, `UnlockGate`.
- Modify `tools/desktop/src-tauri/src/lib.rs` — `unlock()`, `relock()`, `on_navigation`, `on_new_window`, `from_daemon()` origin check on every page command, the run-time dashboard capability.
- Extend `tools/desktop/core/tests/window_and_unlock.rs`.

## Implementation Details

- `UnlockUrl::accept` takes exactly one URL that starts with `<origin>/` and has a non-empty `swarmery-unlock=` fragment; its `Debug` prints `#<redacted>`.
- `decide_navigation`: daemon origin or the app's own pages (`tauri://localhost`, `http(s)://tauri.localhost`) → Allow; other http(s) → OpenExternal (system browser); anything else or userinfo in the authority → Deny. Before the first unlock the daemon origin is empty, so nothing remote stays in the window.
- `UnlockGate`: one attempt runs; signals during it merge into one more; three failures within 60 s → `DaemonDown`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: tools/swarmery/web/src/lib/dashboardSession.ts (consumeUnlockFragment, watchUnlockFragment), tools/swarmery/internal/api/origin.go.
Tasks: the Files and Implementation sections of this doc.
Do NOT: change tools/swarmery/internal/linksig, internal/api/origin.go or cmd/swarmery/open_cli.go; log or store the unlock URL.
Verify:
  cd tools/desktop && cargo test --manifest-path core/Cargo.toml
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

1

## Acceptance Criteria

- [x] `cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test window_and_unlock` passes: `unlock_url_is_accepted_only_on_the_daemon_origin`, `unlock_url_keeps_the_route_and_swaps_the_fragment`, `unlock_url_never_prints_its_ticket`, `navigation_stays_on_the_daemon_origin`, `same_origin_compares_scheme_host_and_port`, `route_of_keeps_path_and_query_but_drops_the_fragment`, `one_unlock_at_a_time_and_signals_merge`, `three_failures_inside_a_minute_give_up`
- [x] Every page command in `src-tauri/src/lib.rs` checks the caller: `notify`, `close_notification`, `dashboard_locked`, `set_locale` answer only the daemon origin (`from_daemon`), `ui_*` only the app's own pages (`from_app`) — `grep -c "from_daemon(&webview" tools/desktop/src-tauri/src/lib.rs` → 4
- [x] `cargo clippy --workspace --all-targets -- -D warnings` clean
- [ ] [MANUAL] quickstart A1.1, A1.2, A1.4, A1.5 on a Mac (SC-1, SC-2, SC-4, SC-6)
- [x] [LAND] phase PR merged into main

## Risks

- WKWebView may treat a same-path fragment change through `navigate()` as a reload; the SPA tolerates both (boot path and `hashchange` path redeem the same fragment).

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

**Shipped (SC-1, SC-2, SC-4, SC-5, SC-6 — logic; real-window checks are [MANUAL]).** `core/src/unlock.rs` and its wiring in the shell. On start-up the shell runs `swarmery open --print --port <p>`, accepts the URL only on `http://127.0.0.1:<p>/`, grants the run-time capability for exactly that origin and navigates. `dashboard_locked` → `relock()` → `route_of(current URL)` → a new URL on the same path with a fresh fragment.

**Verification:** `cargo test --test window_and_unlock` → 12 passed; clippy clean.

**Decisions not in the doc**
- A URL with userinfo (`http://user@127.0.0.1:7777/`) is denied, not opened externally — tools/desktop/core/src/unlock.rs (`split_origin`)
- `window.open` / `target=_blank` never opens a second window; an http(s) target goes to the system browser — tools/desktop/src-tauri/src/lib.rs (`on_new_window`)

not implemented: none.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
