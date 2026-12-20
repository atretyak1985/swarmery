# Phase 4 — Перший запуск, екрани стану і встановлення демона
Status: Done
**Covers:** SC-9, SC-10, SC-11, SC-12, SC-13
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

Коли демона на машині немає, застосунок показує один екран з кнопкою «Встановити». Вона запускає вшиту в застосунок копію `scripts/install.sh`, потім `swarmery install`, показує перебіг і відкриває дашборд. Якщо демон уже встановлено, застосунок ніколи його не замінює. Для кожного збою є свій екран із причиною і наступним кроком. Сам `install.sh` тепер бере найновіший реліз демона за тегом `swarmery-v*`, а не «останній реліз» репозиторію, який міг бути релізом нотча чи застосунку.

## Goal

The first-run state machine (data-model.md, AD-7), the one-click install from the embedded script (FR-9…FR-12), the status screens, and `install.sh` picking the newest `swarmery-v*` (AD-8, D-15).

## Out of scope

- No tray (phase 5); no WSL specifics beyond the shared code paths (phase 7–8).

## Files to Create / Files to Modify

- Create `tools/desktop/core/src/{probe.rs,state.rs,install.rs}`; `core/tests/first_run.rs`.
- Modify `tools/desktop/src-tauri/src/lib.rs` (`start`, `ui_state`, `ui_retry`, `ui_install`), `tools/desktop/ui/screens.js`.
- Modify `scripts/install.sh` (release pick); create `scripts/tests/install-release-pick.test.sh`.
- Create `.gitattributes` (`*.sh text eol=lf`).

## Implementation Details

- `INSTALL_SH = include_bytes!("../../../../scripts/install.sh")` — no copy in the tree; a test compares SHA256 with the file and asserts LF endings.
- `decide`: not installed and not reachable → `DaemonMissing`; installed, not reachable → `DaemonDown`; reachable with `bridge < 1` → `DaemonOutdated`; else `Unlocking`. A reachable daemon without the installed binary (source build in the foreground) is connected to, never installed over.
- `run_install` refuses when installed (`AlreadyInstalled`); `bash -s` with the embedded bytes; `swarmery install`; waits up to 60 s for `/api/health`. Causes: `rate_limited`, `checksum`, `network` from the script's stderr, `service`, `timeout`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: scripts/install.sh, tools/swarmery/internal/installer/cmd.go, tools/swarmery/internal/api/health.go.
Tasks: the Files and Implementation sections of this doc.
Do NOT: download a script at install time; replace an installed daemon; mark any release "latest".
Verify:
  cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test first_run
  bash scripts/tests/install-release-pick.test.sh
  shellcheck -S error scripts/install.sh scripts/tests/install-release-pick.test.sh
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

2

## Acceptance Criteria

- [x] `cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test first_run` passes (12 tests): `decide_covers_every_start_state`, `installing_is_reachable_only_from_daemon_missing`, `embedded_install_script_is_the_repository_file`, `embedded_install_script_has_unix_line_endings`, `failure_markers_exist_in_the_real_script`, `install_refuses_when_the_daemon_is_installed`, `install_runs_the_embedded_script_then_registers_and_waits`, `install_failures_name_their_cause`
- [x] `bash scripts/tests/install-release-pick.test.sh` passes (7/7) and fails against the old `install.sh` (verified: 0 passed, 7 failed on `git show HEAD:scripts/install.sh`)
- [x] `shellcheck scripts/install.sh scripts/tests/install-release-pick.test.sh` clean at default severity
- [x] Every state with a screen has a title in both string tables (`every_state_screen_and_cause_has_strings`)
- [ ] [MANUAL] quickstart A1.7, A3.1–A3.3 on a Mac (SC-9, SC-11, SC-12)
- [ ] [LAND] phase PR merged into main

## Risks

- `include_bytes!` reaches outside the crate (`../../../../scripts/install.sh`); the crate cannot be published alone — it is `publish = false`.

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

**Shipped (SC-9, SC-10, SC-11, SC-12, SC-13 — SC-10 and SC-13 fully by tests; SC-9/11/12 logic by tests, real machine [MANUAL]).** State machine, probe, install runner, the screens in `ui/screens.js` (all text through `textContent`), and the `install.sh` change with its fake-curl test.

**Verification:** `cargo test --test first_run` → 12 passed; `install-release-pick.test.sh` → 7 passed (and 0/7 against the old script); shellcheck clean.

**Deviations:** SC-10 says "the build fails if the embedded script differs" — with `include_bytes!` straight from `scripts/install.sh` the two cannot differ at build time; the SHA256 test guards against someone replacing the macro with a copy.

**Decisions not in the doc**
- `install.sh` reads `releases?per_page=50` and takes the first `swarmery-v[0-9]*` tag; none → `✗ no swarmery-v* release found` — scripts/install.sh
- `.gitattributes` forces LF on `*.sh`, so a Windows checkout embeds a script bash can run — .gitattributes
- A reachable daemon without `~/.swarmery/bin/swarmery` is used as is (`decide`) — tools/desktop/core/src/state.rs

not implemented: none.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
