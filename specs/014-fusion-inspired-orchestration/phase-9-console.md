# Phase 9 — Console / DX (`swarmery status`, `swarmery console`, log ring)

**Repo:** `/Volumes/Work/swarmery` (all work in `tools/swarmery/`)
**Branch:** `feat/swarmery-console` (from fresh `main`; dispatcher pause hotkey needs Phase 3)
**Depends on:** Phase 3 (pause endpoint; degrade gracefully without it)
**Estimate:** 1.5 d

## Objective

Fusion's launch console (screenshot, TUI v0.73) adapted to our launchd model: the daemon gets structured, phase-timed startup logs and an in-memory log ring exposed over HTTP; two new CLI subcommands attach to it — `swarmery status` (one-shot snapshot) and `swarmery console` (bubbletea TUI: system panel, live event feed, approvals y/n, dispatcher pause). The daemon itself stays a background service.

## Design

### Daemon side

| File | Responsibility |
|---|---|
| `internal/logbuf/logbuf.go` | Ring buffer (1000 entries) of `{ts, level, tag, msg}`; an `slog.Handler` wrapper that tees existing logging into the ring. Tags = subsystem (`ingest`, `approvals`, `dispatch`, `verify`, `routines`, `provision`, `api`, `wsingest`). Thread-safe; `Snapshot(sinceID)` for polling. |
| `cmd/swarmery/main.go` (modify) | Adopt tagged slog throughout boot; instrument startup phases with durations — log lines exactly like: `startup phase store.migrate: 12ms`, `startup phase ingest.backfill: 340ms`, `startup phase api.listen: 3ms`, final `ready in 356ms`. Wire the logbuf handler. |
| `internal/api/logs.go` | `GET /api/logs?sinceId=&tag=&limit=` → ring snapshot (localhost-only like everything else). |
| `GET /api/health` (extend) | Add: `uptimeSec`, `dbSizeBytes`, `migrationVersion`, `wsClients`, `ingestLagSec` (now − newest ingested event ts), `dispatch: {active, paused}` (zero-value if Phase 3 absent). |

### CLI side (subcommands in `cmd/swarmery`, cobra-style if already used, else plain flag dispatch — match existing `cmd/swarmery` arg handling)

**`swarmery status`** — GET `/api/health` + `/api/stats/today` + `/api/approvals`, print a compact block:

```
swarmery v0.x.y   up 3h12m   db 84 MB   migrations 0028   ingest lag 2s
today: 14 sessions · $4.12 · 1.2M tok    dispatch: 1 running / 2 slots (active)
approvals pending: 2   ws clients: 1     url http://localhost:7777
```

Nonzero exit + red line when the daemon is unreachable (usable in scripts).

**`swarmery console`** — bubbletea (`github.com/charmbracelet/bubbletea` + `lipgloss`) three-pane TUI:
- **Header**: the `status` block, refreshed 5s.
- **Left pane — Events**: live feed from the WS stream (`/api/ws`, reuse the message envelope; reconnect with backoff) + `/api/logs` merged, tag-colored, `[w]` wrap toggle, `[f]` tag filter cycle.
- **Right pane — Approvals**: pending list (poll 5s + WS `permission_requested`); `↑↓` select, shows full request context (tool, args/cwd from `request_json`), `[y]` approve / `[n]` deny (POST `/api/approvals/{id}`), with the resolved item flashing out.
- **Hotkeys**: `[p]` toggle global dispatcher pause (POST `/api/dispatch/pause`), `[o]` open dashboard in browser, `[q]` quit. Bottom bar shows keys (Fusion pattern).

Testing: TUI model logic (update fn on synthetic messages) unit-tested headlessly (bubbletea models are pure); HTTP/WS client behind an interface with a stub.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/swarmery-console off fresh main (Phase 3 merged if available). Work only inside tools/swarmery/.

Read first:
- Phase doc phase-9-console.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (status block layout + hotkeys are normative).
- cmd/swarmery/main.go (current arg handling + boot sequence to instrument), internal/api/ws.go (WS envelope), internal/api/handlers.go (health), an approvals handler for the resolve POST shape.

Tasks:
1. internal/logbuf + slog tee + tagged logging sweep of boot path + startup-phase instrumentation with the exact line format from the doc; /api/logs endpoint; /api/health extensions.
2. `swarmery status` subcommand printing the documented block; exit 1 on unreachable daemon.
3. go get bubbletea+lipgloss; `swarmery console` per the pane spec; client (HTTP+WS) behind an interface; bubbletea model unit tests: event append/filter/wrap, approval select+resolve flow, pause toggle, reconnect state.
4. Update the Makefile if a build tag or ldflags version stamp is needed for the header.
5. cd tools/swarmery && make test race-clean; run `./swarmery status` and `./swarmery console` against the live daemon and capture behavior in the PR description. bash scripts/scan-flavor.sh ✓ clean.

Report back: files, model-test list, live-run notes, binary size delta, deviations.
```

## Acceptance criteria

- [ ] Daemon boot logs show every startup phase with ms timing and a final `ready in …`; `GET /api/logs?tag=dispatch` filters correctly.
- [ ] `swarmery status` prints the block with live numbers; exit 1 + clear message when daemon down.
- [ ] `swarmery console`: events stream live; selecting a pending approval shows tool+args+cwd; `y` approves it (verified end-to-end with a real permission request); `p` pauses/resumes dispatch and the header chip reflects it; `q` exits cleanly restoring the terminal.
- [ ] WS drop → console shows reconnecting state and recovers without restart.
- [ ] `make test` green race-clean; floor holds; scan-flavor ✓ clean.
