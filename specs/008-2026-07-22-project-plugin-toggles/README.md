# Project Plugin Toggles — Implementation Plan

**Started:** 2026-07-22 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Task-id:** `2026-07-22-project-plugin-toggles`
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`)
**Branch:** `feat/project-plugin-toggles` (from fresh `main`)

**Goal:** The ProjectDetail page of the swarmery control plane shows every plugin the swarmery marketplace offers (core, uav-pack, iot-pack, web-pack, infra-pack, lsp-pack, claude-eng-pack) with a per-project enable/disable toggle that edits the project's `.claude/settings.json → enabledPlugins`.

**Architecture:** A small Go catalog reader parses the marketplace clone Claude Code keeps at `~/.claude/plugins/marketplaces/swarmery/.claude-plugin/marketplace.json`; two new API endpoints merge that catalog with the project's `enabledPlugins` (read) and perform merge-only settings surgery (write), fenced exactly like attach/detach. A new PluginsCard on ProjectDetail renders the rows with toggles.

**Tech stack:** Go 1.x (stdlib `net/http` mux with `PathValue`), SQLite (read-only here), React 19 + Vite 8 + Tailwind 4 (strict TS).

## Key architecture decisions

1. **Catalog source = marketplace clone, not plugin cache.** `~/.claude/plugins/cache/swarmery/` holds only *installed* packs (today: core, web-pack); the clone at `~/.claude/plugins/marketplaces/swarmery/.claude-plugin/marketplace.json` lists everything installable. Manifest shape verified: `{name, metadata:{version}, plugins:[{name, source, description}]}` — there is **no per-plugin version** in the manifest, so rows carry name+description only, and the response carries the marketplace `metadata.version`.
2. **Write path mirrors `onboard.Attach` merge surgery** (`tools/swarmery/internal/onboard/attach.go:132-186`): parse the existing `settings.json` into `map[string]any`, touch **only** `enabledPlugins["<name>@swarmery"]`, keep every foreign key, back up to `.claude/settings.json.bak`, re-marshal with 2-space indent. Disable **deletes** the key (same semantics as `onboard.Detach`, `tools/swarmery/internal/onboard/onboard.go:368-373`, which drops `@swarmery` keys rather than setting `false`).
3. **Fence identical to attach/detach** (`tools/swarmery/internal/api/attach.go:40-93`): `requireLocalOrigin` at the route + `SWARMERY_ONBOARD_ROOTS` allow-list (`onboardCfg.Roots`, empty ⇒ 403) + symlink-safe `resolveUnderRoots` before any write. The GET endpoint is unfenced (read-only) but reports `canWrite` so the UI can disable toggles.
4. **`core` is locked in this surface.** Enabling/disabling core is the attach/detach lifecycle (hooks + statusline + project.json restore live there); the PUT endpoint answers 400 for `core`, the UI shows it as a locked row.
5. **`claudeDir` injection** mirrors `api.AttachOnboard` (`tools/swarmery/internal/api/onboard.go:41`): package-level `AttachPluginCatalog(claudeDir)`, zero value resolves `~/.claude` at request time — production needs no wiring, tests attach a `t.TempDir()`.
6. **Enabled state read reuses `projectscan.ReadPluginState`** (`tools/swarmery/internal/projectscan/projectscan.go:61`) — already tested, already used by `internal/api/handlers.go:225`. Enabled-but-unknown packs (enabled in settings, absent from a stale clone) still get a row, so nothing enabled is ever invisible.

## Step sequencing

| Step | Doc | Repo area | Depends on | Parallelizable |
|---|---|---|---|---|
| 01 | `step-01-marketplace-catalog.md` | `internal/marketplace/` (new) | — | — |
| 02 | `step-02-plugins-read-endpoint.md` | `internal/api/` | 01 | with 03 after 01 |
| 03 | `step-03-plugins-toggle-endpoint.md` | `internal/api/` | 01 | with 02 after 01 |
| 04 | `step-04-ui-plugins-card.md` | `web/src/` | 02 + 03 (contract frozen there) | — |

Critical path: 01 → 02/03 → 04. All in one repo/branch; steps 02 and 03 share `internal/api/project_plugins.go` — if run by parallel agents use separate files, otherwise run sequentially (recommended).

## Cross-cutting risks

- **Stale marketplace clone.** On this machine the clone currently lists only 4 of 7 plugins (no infra-pack/lsp-pack/claude-eng-pack). The card can only offer what the clone knows; refresh via Claude Code marketplace update. The UI surfaces the marketplace version so staleness is visible. Not a blocker — showing "what is installable *now*" is the correct contract.
- **Daemon writes into consumer repos' `.claude/settings.json`.** Mitigated by the attach-grade fence, merge-only surgery, mandatory `.bak`, and 409 (never overwrite) on malformed JSON.
- **Toggle takes effect only in the next Claude Code session** — the card states this; no daemon restart involved.
- **Go coverage floor 70%** (swarmery-ci.yml, gated): every new Go file lands with table tests; `cmd/swarmery`, `web` are excluded so UI needs only `npm run build` (includes `tsc --noEmit`).

## Definition of Done

- [ ] `GET /api/projects/{id}/plugins` returns catalog×state rows with `marketplaceVersion`, `canWrite`, locked `core`.
- [ ] `PUT /api/projects/{id}/plugins/{name}` enables/disables a pack by editing only `enabledPlugins["<name>@swarmery"]`, creates `.claude/settings.json.bak`, preserves foreign keys byte-for-byte at the JSON level; 403 outside fence, 400 for core, 404 unknown plugin/project, 409 missing/malformed settings.
- [ ] ProjectDetail shows a "plugins" card for managed projects: one row per catalog plugin, toggle flips state and refreshes, core locked, next-session hint shown, toggles disabled when `canWrite=false`.
- [ ] `cd tools/swarmery && make test` green; `cd tools/swarmery/web && npm run build` green (tsc strict).
- [ ] Conventional commits per step; no plan artifacts inside the repo.
