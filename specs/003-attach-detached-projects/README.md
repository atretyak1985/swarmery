# Attach — re-enable a detached swarmery project

**Started:** 2026-07-16 · **Status:** archived

**Task-id:** 2026-07-16-attach-detached-projects
**Repo:** /Volumes/Work/swarmery (`tools/swarmery`, Go + React control plane)
**Branch:** builds on top of the uncommitted full-detach WIP already in the working tree (detach.go / onboard.go / DetachModal.tsx); ships as one branch/PR with it.

## Objective

After a project is detached (now including *full* detach: `project.json` → `.bak`, statusline scripts removed, hooks stripped from `settings.local.json`), there is no way back:

- `onboard.Run` (`tools/swarmery/internal/onboard/onboard.go:132` `writeSettings`) **skips** an existing `settings.json`, so re-onboarding never restores `enabledPlugins` — the dashboard badge stays "not enabled".
- Re-onboard writes a TODO-skeleton `project.json` instead of restoring `project.json.bak`.
- Hooks in `settings.local.json` are never reinstalled.
- The dashboard shows a disabled "detach" button and no action at all for a not-enabled project.

Fix: a first-class **attach** operation — the exact inverse of full detach — exposed via Go core, HTTP API, CLI, and a dashboard button. (Root cause observed live on the ProjectA project, 2026-07-16, restored manually.)

## Key architecture decisions

1. **Core logic in `internal/onboard/attach.go`** (new file, same package as `Run`/`Detach`) — single source of truth reused by CLI and API, mirroring how `Detach` is structured. Reuses existing helpers: `writeProject`, `deployStatusline`, `carveWorkspace`, `writeJSON`, `KnownPacks`, `marketplaceSuffix`, `statuslineMarker`.
2. **Merge, never skip, never clobber.** Unlike `writeSettings`, `Attach` merges swarmery-owned keys into an existing `settings.json`: `enabledPlugins.{core,<pack>}@swarmery`, `extraKnownMarketplaces.swarmery`, `env.AGENT_PROJECT` / `env.AGENT_WORKSPACE_ROOT`, `statusLine`, `permissions.additionalDirectories` (append), missing `permissions.deny` entries. Foreign values survive: an `env.AGENT_PROJECT` with a different value or a non-swarmery `statusLine` is left alone with a `!`-prefixed warning step. Backup to `settings.json.bak` before any write (symmetric with `Detach`).
3. **`project.json`: restore-from-.bak only when the file is absent.** Present file always wins (a skeleton is indistinguishable from a user-edited file); a step notes the `.bak` when both exist. Absent + no `.bak` → skeleton via `writeProject`.
4. **Slug/packs come from the (restored) `project.json`:** `name` + `enabledPacks ∩ KnownPacks`. No project.json → slug from `filepath.Base(ProjectDir)` lower-kebab-cased, packs empty (core only).
5. **Hooks reinstall lives at the API/CLI layer** (`hookcfg.System.Install(target, 0)`), matching where the detach WIP does hook removal — `internal/onboard` stays hookcfg-free. Non-fatal: a hook failure never voids the settings attach.
6. **Fencing identical to detach/onboard:** `requireLocalOrigin` at the route + `SWARMERY_ONBOARD_ROOTS` allow-list (empty ⇒ 403) + symlink-safe `resolveUnderRoots` before any write.
7. **DryRun end-to-end** so AttachModal previews the plan exactly like DetachModal.

## Phase sequencing

| # | Phase | Files | Depends on | Parallelizable |
|---|-------|-------|-----------|----------------|
| 1 | Core `onboard.Attach` + tests | `internal/onboard/attach.go`, `attach_test.go` | — | — |
| 2 | API endpoint + tests | `internal/api/attach.go`, `attach_test.go`, `routes.go` | 1 | with 3 |
| 3 | CLI `swarmery attach` | `cmd/swarmery/main.go` | 1 | with 2 |
| 4 | Web UI | `web/src/api.ts`, `web/src/api/types.ts`, `web/src/components/AttachModal.tsx`, `ProjectActions.tsx` | 2 | — |
| 5 | Verification | — | 1–4 | — |

Critical path: 1 → 2 → 4 → 5.

## Steps

See `step-01-onboard-attach.md`, `step-02-api-endpoint.md`, `step-03-cli.md`, `step-04-web-ui.md`, `step-05-verification.md`.

## Cross-cutting risks

- **Clobbering user settings** — mitigated by merge-only-missing semantics + `.bak` + table tests asserting foreign keys survive byte-for-byte.
- **JSON re-serialisation reorders keys** (encoding/json sorts) — cosmetic, same accepted behaviour as `Detach`; `.bak` preserves the original.
- **Slug derived from dir name may violate `slugRe`** — sanitize (lowercase, non-`[a-z0-9-]` → `-`) and validate; fail with a clear error rather than write a bad `AGENT_PROJECT`.
- **WIP interaction** — the working tree already contains full-detach changes; attach tests must pass alongside `onboard/detach_test.go` WIP tests, `go test ./...` is the gate.

## Definition of Done

- [ ] `onboard.Attach` restores a full-detached project (ProjectA scenario fixture: stripped `settings.json` + `project.json.bak` + no statusline) to managed state in one call; second call reports nothing to do.
- [ ] Foreign settings keys/values survive attach byte-equivalent (modulo key order).
- [ ] `POST /api/projects/{id}/attach` fenced (403 without roots; 403 outside roots), supports `?dryRun=1`, reinstalls hooks.
- [ ] `swarmery attach [--dir] [--dry-run]` works against a detached dir.
- [ ] Dashboard: not-enabled project under onboard root shows **attach**; modal previews dry-run steps; after apply the badge flips to managed on reload.
- [ ] `go test ./...`, `go vet ./...`, `web` typecheck + build green.
