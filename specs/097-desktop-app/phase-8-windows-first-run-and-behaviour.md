# Phase 8 — Windows: перший запуск і поведінка у вікні
Status: Done
**Covers:** SC-27, SC-28, SC-31, SC-32, SC-33
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 7 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

Перший запуск на Windows встановлює демон усередині обраного дистрибутива тим самим шляхом, що й на Mac: вшитий `install.sh` через `bash -s` у WSL, потім `swarmery install`. Перед реєстрацією сервісу застосунок перевіряє, що в дистрибутиві працює systemd, і якщо ні, показує, як його ввімкнути. Вихід із застосунку на Windows попереджає, що фонова робота у WSL2 зупиниться. CI тепер збирає застосунок і на `windows-latest`.

## Goal

The Windows install path with the systemd check (`no_systemd`), the quit warning (FR-25), and `windows-latest` in `desktop-ci.yml`.

## Out of scope

- No WebView2-specific code: the SPA path is identical to macOS.

## Files to Create / Files to Modify

- Modify `tools/desktop/core/src/install.rs` (systemd check before `swarmery install` on WSL), `core/src/target.rs` (`systemd_check_cmd`), `src-tauri/src/lib.rs` (`quit` with a confirm dialog on Windows), `.github/workflows/desktop-ci.yml` (Windows leg).
- Extend `core/tests/wsl.rs`.

## Implementation Details

- `systemd_check_cmd`: `[ "$(cat /proc/1/comm)" = systemd ]` inside the distro; failure → `InstallFailed{no_systemd}` with the `/etc/wsl.conf` steps.
- Quit on Windows: `tauri-plugin-dialog` OK/Cancel with the localized warning; on confirm the keep-alive child is killed and the app exits.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: tools/swarmery/internal/installer/systemd.go.
Tasks: the Files and Implementation sections of this doc.
Do NOT: rely on WSL2 in CI; change the daemon installer.
Verify:
  cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test wsl
  cd tools/desktop && cargo check --workspace --all-targets --target x86_64-pc-windows-gnu
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

7

## Acceptance Criteria

- [x] `cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test wsl` passes `wsl_install_without_systemd_stops_before_the_service` and `wsl_install_refuses_when_already_installed`
- [x] `desktop-ci.yml` has a `windows-latest` leg that builds the NSIS bundle
- [x] The quit warning strings exist in both tables (`quit.windows.*`) and `quit()` asks only on Windows
- [ ] [LAND] `desktop-ci.yml` green on `windows-latest` for the plan's PR
- [ ] [MANUAL] quickstart B2.1–B2.5 recorded in the table below (SC-27, SC-28, SC-31, SC-32, SC-33)
- [ ] [LAND] phase PR merged into main

## Risks

- Windows toasts report a click only while on screen, not from the Action Center (plugin docs); B2.4 records the real behaviour.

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

**Shipped (SC-27, SC-28, SC-31…SC-33 logic; on-machine checks [MANUAL]).** The systemd check, the quit confirmation, the Windows CI leg.

**Verification:** `cargo test --test wsl` → 10 passed; Windows cross-check clean.

**Checklist B2 (operator, Windows 11 x64 + WSL2):**

| # | Result |
|---|---|
| B2.1 | не перевірено — потрібна Windows-машина оператора |
| B2.2 | не перевірено — потрібна Windows-машина оператора |
| B2.3 | не перевірено — потрібна Windows-машина оператора |
| B2.4 | не перевірено — потрібна Windows-машина оператора |
| B2.5 | не перевірено — потрібна Windows-машина оператора |

**Decisions not in the doc**
- systemd is detected through `/proc/1/comm`, not `systemctl` (works before the user manager starts) — tools/desktop/core/src/target.rs

not implemented: none.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
