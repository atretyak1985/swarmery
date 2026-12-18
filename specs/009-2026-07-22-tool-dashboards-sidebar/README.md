# Tool Dashboards in Sidebar (Serena + Graphify) — Implementation Plan

**Started:** 2026-07-22 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:subagent-driven-development (or superpowers:executing-plans). Steps use checkbox syntax.

**Task-id:** `2026-07-22-tool-dashboards-sidebar`
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) · **Branch:** `feat/tool-dashboards` (from fresh `main`)

**Goal:** When at least one project has `lsp-pack` / `graphify-pack` enabled, the control-plane sidebar shows «serena» / «graphify» items; each page has a project selector and an embedded window: Serena's live web dashboard (daemon-managed process, start/stop) and Graphify's static `graph.html` visualization.

**Architecture:** A new Go `internal/toolproc` package owns one serena process per project (spawn with sse transport + web dashboard, parse the dashboard URL from stdout, SIGTERM on stop, process-group kill on daemon shutdown). The API exposes a sidebar-driving `GET /api/tools` (pack enablement × process status × graphify artifact presence), fenced `POST /api/projects/{id}/serena/{start|stop}`, a same-origin **reverse proxy** to the serena dashboard, and a **path-jailed static server** for `graphify-out/`. The SPA adds two conditional nav items and two pages with project dropdown + iframe.

**Tech:** Go stdlib (`os/exec`, `httputil.ReverseProxy`, `http.FileServer` jail), React 19 + Tailwind 4 strict TS.

## Grounded facts (verified 2026-07-22)

- `serena start-mcp-server` supports `--project <path>`, `--transport sse --host 127.0.0.1 --port N`, `--enable-web-dashboard true`, `--open-web-dashboard false`; binary at `~/.local/bin/serena`. Dashboard port is NOT a CLI flag (default 24282, auto-increments) → the manager parses the dashboard URL from serena's stdout.
- Graphify viz is a static `graphify-out/graph.html` per repo (no serve mode; `--no-viz` skips it). Age proxy: `graph.json` mtime. swarmery's own `graphify-out/` currently has NO graph.html (built without viz) — post-merge op step regenerates it.
- Sidebar: `web/src/App.tsx` — `items` array rendered in desktop `<nav>` (~line 302) and mobile bottom nav (~line 344); NavLink pattern with glyph/label/badge.
- `cmd/swarmery/main.go` `cmdServe` has NO signal/shutdown handling today — step 02 adds `signal.NotifyContext` so toolproc children are killed on SIGTERM/SIGINT. Hard-kill (SIGKILL) orphans serena processes — accepted v1 limitation, documented.
- Fences to reuse: `requireLocalOrigin` (routes), `onboardCfg.Roots` + `resolveUnderRoots` (`internal/api/attach.go:42-87`). Pack enablement read: `projectscan.ReadPluginState` (`internal/api/project_plugins.go` shows the call shape).

## Step sequencing

| Step | Doc | Area | Depends on | Parallel |
|---|---|---|---|---|
| 01 | `step-01-toolproc.md` | `internal/toolproc` (new) | — | — |
| 02 | `step-02-tools-api.md` | `internal/api`, `cmd/swarmery` | 01 | — |
| 03 | `step-03-proxy-static.md` | `internal/api` | 02 | — |
| 04 | `step-04-sidebar-serena-page.md` | `web/src` | 02+03 contracts | with 05 |
| 05 | `step-05-graphify-page.md` | `web/src` | 03 contract | with 04 |

Critical path 01→02→03→(04|05). 04 and 05 touch App.tsx both — run sequentially in one session (04 then 05) to avoid conflicts.

## Risks

- **Dashboard URL parsing**: serena prints the dashboard URL on startup; if the format changes, status stays `starting` — the UI shows the raw log tail so the operator can see why. Manager also falls back to probing `http://127.0.0.1:24282..24290` if no URL parsed within 20s.
- **WebSockets through the proxy**: `httputil.ReverseProxy` passes Upgrade headers (Go ≥1.12). Step 03 verification includes a ws echo check against a fake backend.
- **Orphaned children** on daemon SIGKILL — v1 accepted; `Setpgid` + kill on graceful stop covers the launchd restart path (`launchctl kickstart -k` sends SIGTERM).
- **Port conflicts**: MCP sse port chosen via `net.Listen(":0")` probe; dashboard port owned by serena (parsed, not assumed).
- **Coverage floor 70%** (swarmery-ci): toolproc is tested against a stub script, not the real serena binary.

## Definition of Done

- [ ] `GET /api/tools` reports, per managed project: lsp/graphify pack enablement, serena `{state, dashboardPath, startedAt, logTail}`, graphify `{hasViz, builtAt}`.
- [ ] `POST /api/projects/{id}/serena/start|stop` fenced exactly like plugin toggles; start spawns serena for that project dir; stop SIGTERMs; daemon SIGTERM kills all children.
- [ ] `GET /api/projects/{id}/serena/` proxies the live dashboard same-origin (iframe works); `GET /api/projects/{id}/graphify/` serves `graphify-out/` read-only with traversal protection.
- [ ] Sidebar shows «serena»/«graphify» only when ≥1 project has the pack enabled; pages have project dropdown + iframe + honest empty/not-running states.
- [ ] `make test` + `cd web && npm run build` green; conventional commits per step.
- [ ] Post-merge ops: `make install`; regenerate swarmery viz (`graphify update .` without `--no-viz`).
