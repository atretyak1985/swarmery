# Phase 5 — Трей і підказка про нову версію
Status: Done
**Covers:** SC-14, SC-15, SC-16, SC-17, SC-21
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 3, 4 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

Застосунок живе в треї. Раз на 5 секунд він читає чергу «Потребує вас» і малює на іконці кількість записів. Іконка стає бурштиновою, поки чекає погодження чи питання агента, і сірим кільцем, коли демон не відповідає. Клік відкриває вікно на сторінці черги, а закриття вікна лишає застосунок у треї. Під час запуску і раз на добу застосунок дивиться, чи вийшов новіший реліз `desktop-v*`, і тоді показує в меню посилання на нього. Сам він нічого не завантажує.

## Goal

Tray state, icon and menu from `/api/needs-you` (AD-9, D-11), and the release hint (FR-20).

## Out of scope

- No auto-update, no download.
- No WebSocket in the shell (the stream needs a session).

## Files to Create / Files to Modify

- Create `tools/desktop/core/src/{tray.rs,update.rs}`; `core/tests/tray_update.rs`.
- Modify `tools/desktop/src-tauri/src/lib.rs` (`build_tray`, `tray_menu`, `refresh_tray`, `background`, update checker, `open_route`).

## Implementation Details

- `TrayTracker::observe`: a good poll sets count/urgent/up; `down` only after two failed polls in a row.
- `render_icon`: 32×32 RGBA, filled disc (normal violet, urgent amber), a hollow grey ring when down (no digits), the badge `1`…`9`, `9+` drawn with a 3×5 bitmap font; zero draws nothing.
- `latest_desktop`: the highest `desktop-vX.Y.Z` among non-draft, non-prerelease releases with a github.com page; any error → no hint. `lastUpdateCheck` is stored in settings.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: tools/swarmery/internal/api/needs_you.go (item kinds), contracts/release-artifacts.md.
Tasks: the Files and Implementation sections of this doc.
Do NOT: download or install anything; open a WebSocket from the shell.
Verify:
  cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test tray_update
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

3, 4

## Acceptance Criteria

- [x] `cd tools/desktop && cargo test --manifest-path core/Cargo.toml --test tray_update` passes (10 tests): count = queue length, urgent iff approval/question, unknown kinds not urgent, down after two failures and back, badge text, icon painted per state (down wins, hollow, no digits), release hint skips drafts/prereleases/other tools, silent on errors, daily due check
- [x] The poll interval constant is ≤ 5 s (`POLL_INTERVAL`) and the poll reads only `GET <origin>/api/needs-you`
- [x] [MANUAL] quickstart A2.1–A2.4 on a Mac (SC-14, SC-15, SC-16, SC-17) and the update hint against a published `desktop-v*` newer than the running app (SC-21)
- [x] [LAND] phase PR merged into main

## Risks

- The plan `specs/097-needs-you-redesign/` kept `/needs-you` and `?tab=approvals`; checked on current main (`web/src/main.tsx` routes).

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

**Shipped (SC-14, SC-15, SC-16, SC-17, SC-21 — logic by tests; on-screen checks [MANUAL]).** Tray with icon, tooltip and a menu: status line (opens Needs you), Open dashboard, the update hint when one exists, Choose WSL distribution (Windows), Quit. Left click opens `/needs-you` (a `navigate` event when the dashboard is shown).

**Verification:** `cargo test --test tray_update` → 10 passed.

**Decisions not in the doc**
- The status line of the menu is clickable and opens Needs you — tools/desktop/src-tauri/src/lib.rs (`tray_menu`)
- Update URLs not on `https://github.com/` are ignored — tools/desktop/core/src/update.rs
- The update checker wakes hourly and checks when 24 h have passed since `lastUpdateCheck` — tools/desktop/src-tauri/src/lib.rs (`move_update_checker`)

not implemented: none.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
