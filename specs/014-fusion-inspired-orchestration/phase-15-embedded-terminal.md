# Phase 15 — Embedded Terminal (Bottom Dock + Per-Task Worktree)

**Repo:** `/Volumes/Work/swarmery` (daemon + web)
**Branch:** `feat/embedded-terminal` (from fresh `main`)
**Depends on:** Phase 4 (workspace layout hosts the dock); Phase 3 (worktree paths for per-task terminals)
**Estimate:** 1.5 d

## Objective

Fusion's bottom-docked terminal (screenshot: tabs, font size ±, Clear, Shortcuts, pin, fullscreen) — one PTY infrastructure serving two surfaces: a dockable terminal at the bottom of the project workspace (cwd = project path) and an "Open terminal in worktree" action in the TaskDrawer (cwd = `worktree_path`).

## Design

### Daemon (`internal/term/`)

| File | Responsibility |
|---|---|
| `internal/term/session.go` | PTY sessions via `github.com/creack/pty`: spawn `$SHELL` (fallback `/bin/zsh`) with `-l`, cwd from request; io pump PTY↔WS; resize on control message; kill on WS close after 5s grace (no detach/reattach in v1 — keep it simple, note as follow-up); hard cap **5 concurrent** PTYs (429 beyond), 4h idle timeout. |
| `internal/api/term.go` | `GET /api/term/ws?cwd=<path>` → WS upgrade. Security: same localhost bind as everything + `requireLocalOrigin` ON THE UPGRADE (browser-originated — must carry a local Origin, unlike hook shims); `cwd` MUST resolve (EvalSymlinks) inside a registered project path or a live task `worktree_path` — else 403. Binary frames = raw bytes; JSON text frames = control (`{"resize":{cols,rows}}`). |

### Web

| Component | Content |
|---|---|
| `web/src/terminal/TerminalDock.tsx` | Bottom dock in `ProjectWorkspaceLayout` (Phase 4), toggled by the StatusBar "Terminal ▸" button (Fusion bottom-bar position). Height-resizable drag handle; state (open/height/tabs) persisted per project in localStorage. Tab strip: `+` opens a new PTY (cwd = project path), tab close kills it; toolbar: font − / 14px / +, Clear, fullscreen (maximize dock), close-all. |
| `web/src/terminal/XTerm.tsx` | `@xterm/xterm` + `@xterm/addon-fit` wrapper: attaches to the WS, binary passthrough, fit-on-resize → sends the resize control, theme matched to Tailwind palette, disposed cleanly on unmount (kills PTY). |
| TaskDrawer action (Phase 4 component, modify) | "Open terminal in worktree" (enabled when `worktree_path` set) → opens the dock with a new tab labeled by task id, cwd = worktree. |

Testing: Go — session lifecycle with a stub command (`/bin/cat`), cap enforcement, cwd validation matrix (project path ok, worktree ok, `/etc` 403, symlink escape 403), idle reap with injected clock. Web — WS mock smoke for the wrapper; the rest is manual.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/embedded-terminal off fresh main (Phase 4 merged). Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-15-embedded-terminal.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (security rules are normative: Origin check on upgrade + cwd allow-list; no detach in v1).
- tools/swarmery/internal/api/ws.go (upgrade helper), the serena reverse-proxy websocket upgrade code (existing WS-upgrade-with-checks example), web workspace layout + StatusBar (Phase 4).

Tasks:
1. go get creack/pty; internal/term + internal/api/term.go per spec; Go tests per the listed matrix (stub command, no real shell in CI).
2. npm i @xterm/xterm @xterm/addon-fit; XTerm wrapper + TerminalDock with tabs/toolbar/persistence; TaskDrawer worktree action.
3. Manual e2e: open dock in a project → run `git status` → matches reality; open a dispatched task's worktree terminal → `git branch --show-current` prints swarm/<task-id>; two tabs independent; refresh page → PTYs die within grace (no zombies: verify with ps).
4. cd tools/swarmery && make test race-clean; cd web && npm run build; bash scripts/scan-flavor.sh ✓ clean.

Report back: security test matrix results, zombie check, bundle delta from xterm, deviations.
```

## Acceptance criteria

- [ ] Dock opens from the status bar, runs a real shell in the project dir; tabs, font ±, Clear, fullscreen, resize all work; state persists per project.
- [ ] TaskDrawer opens a worktree terminal on the task's branch.
- [ ] `cwd=/etc` or symlink escape → 403 (test-proven); cross-origin upgrade rejected; 6th concurrent PTY → 429.
- [ ] Closing tab/navigating away leaves no orphan shell processes (ps-verified).
- [ ] `make test` + `npm run build` green; scan-flavor ✓ clean.
