# Phase 7 — Windows: транспорт WSL2 і вибір дистрибутива
Status: Done
**Covers:** SC-23, SC-24, SC-25, SC-26
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 5 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

На Windows демон живе всередині WSL2. Застосунок читає `wsl.exe -l -v` (той пише UTF-16, тож розбір уміє обидва кодування), відкидає службові дистрибутиви Docker, Rancher і Podman, сам обирає той, де є демон, а якщо таких кілька, питає один раз і запам'ятовує вибір. Усі команди демона йдуть через `wsl.exe -d <дистрибутив>`, а HTTP — на `127.0.0.1`. Поки застосунок запущений, дочірній процес тримає дистрибутив живим. Без WSL2 застосунок показує, як його встановити.

## Goal

WSL2 lookup, distro choice (D-12), the WSL command lines, the keep-alive child and the WSL-missing / distro-choice screens (AD-10, FR-22…FR-25).

## Out of scope

- No native Windows daemon.
- No auto-start of the app at login.

## Files to Create / Files to Modify

- Create `tools/desktop/core/src/wsl.rs`; `core/tests/wsl.rs`.
- Modify `tools/desktop/core/src/target.rs` (WSL command forms), `tools/desktop/src-tauri/src/lib.rs` (`resolve_target` on Windows, `set_distro`, `ui_choose_distro`, tray "Choose WSL distribution").

## Implementation Details

- Commands: `wsl.exe -d <distro> --exec sh -c '<script>' sh <args…>` — `--exec` skips the login shell, the daemon path is `$HOME/.swarmery/bin/swarmery` resolved inside.
- `choose`: a saved distro that still exists → use; one with the daemon → use; several → ask among them; none → the only usable one (first run follows) or ask among all.
- Keep-alive: `wsl.exe -d <distro> --exec sleep infinity`, started when the distro is known, killed on quit or on a distro change.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: research.md (WSL2 findings), quickstart.md part B1.
Tasks: the Files and Implementation sections of this doc.
Do NOT: rely on WSL2 in CI (D-6); change the daemon.
Verify:
  cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test wsl
  cd tools/desktop && cargo check --workspace --all-targets --target x86_64-pc-windows-gnu
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

5

## Acceptance Criteria

- [x] `cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test wsl` passes (10 tests): UTF-16LE with/without BOM and UTF-8, a UTF-16 stream split by a line reader, the verbose list, service distros and WSL1 dropped, D-12 choice, WSL missing, command lines, install check through WSL
- [x] `cargo check --workspace --all-targets --target x86_64-pc-windows-gnu` exits 0 with no warnings (the Windows-only `resolve_target` compiles)
- [ ] [MANUAL] quickstart B1.1 recorded first: `http://127.0.0.1:7777/api/health` answers from Windows with the daemon in WSL2 (the "address on Windows" risk; if only `localhost` answers, stop for an operator decision)
- [ ] [MANUAL] quickstart B1.2–B1.7 recorded in the table below (SC-23, SC-24, SC-25, SC-26)
- [ ] [LAND] phase PR merged into main

## Risks

- NAT-mode WSL2 guarantees `localhost`, not `127.0.0.1` (research.md, Not verified); the unlock ticket is bound to the IP literal. B1.1 decides.
- `systemd --user` inside WSL2 is undocumented by Microsoft; B2.1 confirms.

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

**Shipped (SC-23…SC-26 logic; every on-machine check is [MANUAL]).** `core/src/wsl.rs`, the WSL forms of every command, the Windows start-up path in the shell (`resolve_target`), the distro screen and the tray item to change it, the keep-alive child.

**Verification:** `cargo test --test wsl` → 10 passed; `cargo check --target x86_64-pc-windows-gnu` clean.

**Checklist B1 (operator, Windows 11 x64 + WSL2):**

| # | Result |
|---|---|
| B1.1 | не перевірено — потрібна Windows-машина оператора |
| B1.2 | не перевірено — потрібна Windows-машина оператора |
| B1.3 | не перевірено — потрібна Windows-машина оператора |
| B1.4 | не перевірено — потрібна Windows-машина оператора |
| B1.5 | не перевірено — потрібна Windows-машина оператора |
| B1.6 | не перевірено — потрібна Windows-машина оператора |
| B1.7 | не перевірено — потрібна Windows-машина оператора |

**Decisions not in the doc**
- `WSL_UTF8=1` is set for every spawned command, and the decoder still copes with raw UTF-16 — tools/desktop/core/src/target.rs, wsl.rs
- `podman-machine*` is treated as a service distro next to Docker and Rancher — tools/desktop/core/src/wsl.rs

not implemented: none.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
