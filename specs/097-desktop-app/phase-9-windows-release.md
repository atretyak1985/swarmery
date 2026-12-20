# Phase 9 — Реліз для Windows
Status: Done
**Covers:** SC-29, SC-30
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 6, 8 · **Estimate:** S
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

Тег релізу тепер додає до сторінки релізу інсталятор для Windows x64 і його рядок у `SHA256SUMS`. Інсталятор ставиться для поточного користувача без прав адміністратора і сам довстановлює WebView2, якщо його немає. `install.sh`, запущений у Git Bash на Windows, більше не каже просто «не підтримується», а веде на застосунок.

## Goal

The Windows leg of `desktop-release.yml` (FR-26) and the Windows message of `install.sh` (FR-27).

## Out of scope

- No signing; no MSI; no ARM64 build.

## Files to Create / Files to Modify

- Modify `.github/workflows/desktop-release.yml` (Windows job), `tools/desktop/src-tauri/tauri.conf.json` (`webviewInstallMode: downloadBootstrapper`, NSIS `currentUser`, en+uk), `scripts/install.sh` (Windows message), `scripts/tests/install-release-pick.test.sh` (case 6).

## Implementation Details

- The Windows job `needs: macos`, builds `--bundles nsis`, copies `*-setup.exe` to `Swarmery-<v>-windows-x64-setup.exe`, downloads `SHA256SUMS` from the release, appends its line, uploads both with `--clobber`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: contracts/release-artifacts.md.
Tasks: the Files and Implementation sections of this doc.
Do NOT: push a tag.
Verify:
  bash scripts/tests/install-release-pick.test.sh
  node -e "JSON.parse(require('fs').readFileSync('tools/desktop/src-tauri/tauri.conf.json'))"
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

6, 8

## Acceptance Criteria

- [x] `bash scripts/tests/install-release-pick.test.sh` case 6 passes: under a faked `MINGW64` `uname`, the script exits 1 with a message that names the desktop app and links `releases?q=desktop-v` (SC-30)
- [x] `tauri.conf.json` sets `bundle.windows.webviewInstallMode.type = downloadBootstrapper` and NSIS `installMode = currentUser`
- [x] `desktop-release.yml` Windows job names the installer `Swarmery-<version>-windows-x64-setup.exe` and appends it to `SHA256SUMS`
- [ ] [MANUAL] quickstart B3.1–B3.3 recorded in the table below (SC-29)
- [ ] [LAND] phase PR merged into main

## Risks

- The bootstrapper needs internet on the target machine to fetch WebView2; an offline machine without WebView2 cannot finish the install.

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

**Shipped (SC-30; SC-29 workflow, the real install is [MANUAL]).**

**Verification:** `install-release-pick.test.sh` → 7 passed; `tauri.conf.json` parses; `npx tauri build --no-bundle` validated the config on Linux.

**Checklist B3 (operator):**

| # | Result |
|---|---|
| B3.1 | не перевірено — потрібен опублікований реліз `desktop-v*` |
| B3.2 | не перевірено — потрібна чиста Windows-машина без WebView2 |
| B3.3 | так — перевірено тестом з підставним `uname` (MINGW64); на справжньому Git Bash не перевірено |

**Decisions not in the doc**
- The NSIS installer offers English and Ukrainian — tools/desktop/src-tauri/tauri.conf.json

not implemented: none.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
