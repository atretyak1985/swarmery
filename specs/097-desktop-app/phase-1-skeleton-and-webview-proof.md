# Phase 1 — Каркас застосунку і перевірка припущень на macOS
Status: Done
**Covers:** SC-1, SC-3
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

Ця фаза закладає дерево `tools/desktop/`: Rust-ядро без графічних залежностей, тонку оболонку на Tauri 2, статичні екрани і таблиці рядків. Вона ж перевіряє припущення про Tauri, які сесія планування не могла перевірити: чи можна дати нативні команди сторінці з http-адреси, чи перехоплюється навігація і нові вікна, чи клікабельні сповіщення на десктопі, чи міняється іконка трею. Результат записано у звіті нижче, а наступні фази спираються на нього.

## Goal

A Cargo workspace `tools/desktop/{core,src-tauri}` that builds; `core` holds the daemon target and command runner seam with tests; the Tauri facts the later phases rely on are confirmed from the crate sources and written down here.

## Out of scope

- No dashboard changes, no tray logic, no install flow (phases 2–5).
- No release workflow (phase 6).

## Files to Create / Files to Modify

- Create `tools/desktop/Cargo.toml` (workspace), `tools/desktop/.gitignore`, `tools/desktop/package.json` (+ lock; only `@tauri-apps/cli` 2.13.1), `tools/desktop/Makefile`.
- Create `tools/desktop/core/{Cargo.toml,src/lib.rs,src/target.rs,src/http.rs,src/time.rs}` — `DaemonTarget`, `Cmd`, `Runner`/`SystemRunner`, `Http`/`UreqHttp`, `port_from_env`.
- Create `tools/desktop/src-tauri/{Cargo.toml,build.rs,tauri.conf.json,src/main.rs,src/lib.rs,capabilities/ui.json,icons/*}`.
- Create `tools/desktop/ui/{index.html,screens.css,screens.js}`, `tools/desktop/strings/{en,uk}.json`.
- Create `tools/desktop/core/tests/common/mod.rs` (fake runner and HTTP), `tools/desktop/core/tests/window_and_unlock.rs` (target part).

## Implementation Details

- `core` depends only on `serde`, `serde_json`, `ureq` (rustls). `RunOutput` and `Cmd` have hand-written `Debug` that never prints stdout or stdin bytes (the unlock URL travels in stdout, AD-2).
- `SystemRunner` sets `WSL_UTF8=1` and, on Windows, `CREATE_NO_WINDOW`; `run_streaming` reports every stdout/stderr line as it arrives (install progress).
- Tauri facts confirmed from `tauri 2.13.1` / `tauri-plugin-notification 2.8.1` sources: `WebviewWindowBuilder::on_navigation(Fn(&Url) -> bool)`; `on_new_window(...) -> NewWindowResponse::Deny`; `Manager::add_capability(CapabilityBuilder::new(..).remote(url).window(..))` adds a remote-origin capability at run time; `app.withGlobalTauri` exposes `window.__TAURI__.core.invoke` / `.event.listen`; desktop notifications report a click (`actionId = tap`) to `Notification::on_action`; `remove_active` closes a shown notification only on Linux/BSD (no-op on macOS and Windows); `TrayIcon::set_icon(Image::new_owned(rgba, w, h))` swaps the icon at run time.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: tools/swarmery/cmd/swarmery/open_cli.go (the `--print` contract), tools/swarmery/internal/linksig/session.go (UnlockOrigin), tools/notch/ (how a sibling native tool is laid out).
Tasks: the Files and Implementation sections of this doc.
Do NOT: touch tools/swarmery, scripts/, plugins/ or any workflow; install a Rust toolchain on the operator machine (if `cargo` is missing, stop and report).
Verify:
  cd tools/desktop && cargo test --manifest-path core/Cargo.toml
  cd tools/desktop && cargo build --workspace && cargo clippy --workspace --all-targets -- -D warnings
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `tools/desktop` is a Cargo workspace with members `core` and `src-tauri`; `core/Cargo.toml` has no Tauri or GUI dependency (`grep -c tauri tools/desktop/core/Cargo.toml` → 0)
- [x] `cd tools/desktop && cargo test --manifest-path core/Cargo.toml` passes, including `port_defaults_to_7777`, `origin_is_the_ip_literal_never_localhost`, `open_print_runs_the_installed_daemon`, `fake_runner_records_calls`
- [x] `cd tools/desktop && cargo build --workspace` exits 0 (checked on Linux with WebKitGTK 4.1) and `cargo check --workspace --all-targets --target x86_64-pc-windows-gnu` exits 0 with no warnings
- [x] The Tauri facts in Implementation Details are each confirmed from the pinned crate sources (recorded in the Completion Report)
- [ ] [MANUAL] On a Mac: `cd tools/desktop && make dev` opens a window; terminal, code editor, diagram and graph of the dashboard draw and take input (quickstart A1.3, SC-3)
- [ ] [LAND] phase PR merged into main

## Risks

- `cargo` missing on the executor → stop (installing a toolchain is outside the repo).
- WKWebView differences for xterm/CodeMirror/mermaid/xyflow are only visible on a real Mac (the [MANUAL] box).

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

**Shipped (SC-1, SC-3 groundwork).** The workspace, `core` with the target/command/HTTP seams and their tests, the Tauri shell skeleton (window created in `setup`, close-to-tray, plugins notification/opener/dialog), the bundled `ui/` screens and the two string tables. Icons generated with `npx tauri icon` from a drawn 1024 px source (desktop sizes only).

**Verification:** `cargo test --manifest-path core/Cargo.toml` → 6 suites, 67 tests, 0 failed (whole core at the end of the plan); `cargo build --workspace` exit 0 on Linux (WebKitGTK 4.1); `cargo clippy --workspace --all-targets -- -D warnings` clean; `cargo check --workspace --all-targets --target x86_64-pc-windows-gnu` clean.

**Tauri facts (from crate sources, tauri 2.13.1, tauri-plugin-notification 2.8.1):** remote-origin IPC via a run-time capability (`Manager::add_capability` + `CapabilityBuilder::remote`) — used instead of a static `capabilities/dashboard.json`, so the grant names the exact port; navigation hook and new-window hook both exist; desktop notification clicks reach `on_action` (`tap`); `remove_active` is a no-op on macOS and Windows (see phase 3); the tray icon is replaceable at run time.

**Deviations:** AD-4 names `src-tauri/capabilities/dashboard.json`; the dashboard capability is added at run time for `http://127.0.0.1:<port>/*` instead (`src-tauri/src/lib.rs`, `dashboard_capability`), because the port comes from `SWARMERY_PORT`. A static `capabilities/ui.json` covers the bundled pages.

**Decisions not in the doc**
- `core` uses `ureq` 2 with rustls, no async runtime — tools/desktop/core/Cargo.toml:14
- `Debug` of `RunOutput`/`Cmd` hides stdout/stdin — tools/desktop/core/src/target.rs
- macOS minimum set to 12.0 in the bundle config — tools/desktop/src-tauri/tauri.conf.json

not implemented: none.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
