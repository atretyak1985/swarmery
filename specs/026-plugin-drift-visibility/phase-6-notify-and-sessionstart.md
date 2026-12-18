# Phase 6 — Webhook event + SessionStart injection

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (work in `tools/swarmery/`) |
| **Branch** | `feat/plugin-drift-visibility` |
| **Depends on** | Phase 3 (findings persisted, `OnNewError` hook exists) — independent of 4 and 5 |
| **Estimate** | ~2.5 h |

## Objective

Push the warning to where it is felt: one webhook event when drift first appears, and a line inside the session that is starting — including the case where the missing plugin is `core` itself.

## Design

### 6.1 Webhook event

`internal/notify/notify.go` — add to the event vocabulary (lines 22-31):

```go
	EventPluginDrift = "plugin_drift"
```

and to `KnownEvents`. Emission hangs off the `OnNewError` hook added in phase 3, so deduplication is free: the callback fires only when a row is newly INSERTed, and a rule that keeps firing refreshes its row in place.

In `cmd/swarmery/main.go`, inside the phase-3 drift block, set the callback on the `Ticker` before `go dt.Run(...)`:

```go
		dt.OnNewError = func(target, rule, message string) {
			if notifier == nil {
				return
			}
			id, projectPath, ok := plugindrift.ParseTarget(target)
			if !ok {
				id, projectPath = target, ""
			}
			notifier.Emit(notify.Event{
				Type:    notify.EventPluginDrift,
				TS:      time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
				Project: projectPath,
				Title:   "plugin unavailable: " + id,
				Body:    message,
			})
		}
```

`notifier` is the `*notify.Notifier` already constructed at `cmd/swarmery/main.go:791-803`; the drift block must therefore sit **after** that construction. If it currently sits before, move the drift block down rather than reordering the notifier.

`plugindrift.ParseTarget` (added in phase 2, the inverse of `Target`) is the single implementation of the target format — this phase consumes it, it does not redefine it.

### 6.2 SessionStart injection

**The constraint:** `sessionStartTimeout` is 2 s (`internal/hookshim/shim.go:41`) and a detection pass is a process spawn. The endpoint therefore never scans inline — it reads the last persisted pass and kicks an asynchronous refresh.

**Which project?** The Claude Code SessionStart hook payload carries `cwd`. The shim already forwards the body with the PPID injected (`shim.go:105-113`), so `cwd` is present; the handler decodes it and canonicalises it with `ingest.CanonicalProjectPath` (`internal/ingest/ingest.go:1211`) to reach the registered project path that findings are keyed by. Do **not** resolve the project through the `sessions` row: at SessionStart that row may not exist yet.

`internal/api/prockill.go` — extend the decode struct in `hookSessionStart` (lines 68-71) with `CWD string \`json:"cwd"\`` and, after the existing PID binding work, replace the final `w.WriteHeader(http.StatusNoContent)` with:

```go
	if ctx := h.driftContext(body.CWD); ctx != "" {
		writeJSON(w, map[string]string{"additionalContext": ctx}, nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
```

The PID-binding early returns above it keep returning 204 — a body that fails to decode, or a PID that is not a `claude` process, must not become a drift lookup.

```go
// driftContext renders the active error-severity plugin findings for the
// project owning cwd, as a short block for injection into the starting
// session. Returns "" when cwd is unknown or nothing is wrong.
//
// Reads only: the 2s hook budget rules out running a detection pass here, so
// this serves the last persisted pass and asks the ticker for a fresh one.
func (h *Handler) driftContext(cwd string) string {
	if cwd == "" {
		return ""
	}
	path := ingest.CanonicalProjectPath(h.DB, cwd)
	rows, err := h.DB.Query(
		`SELECT target, message FROM config_lint_findings
		  WHERE resolved_at IS NULL AND severity = 'error'
		    AND rule LIKE 'plugin\_%' ESCAPE '\'
		  ORDER BY target`)
	if err != nil {
		return ""
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var target, message string
		if err := rows.Scan(&target, &message); err != nil {
			return ""
		}
		id, p, ok := plugindrift.ParseTarget(target)
		if !ok || p != path {
			continue
		}
		lines = append(lines, "- "+id+": "+message)
		if len(lines) == maxDriftContextLines {
			break
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if driftRefresher != nil {
		go driftRefresher()
	}
	return "Plugin problem detected in this project — the following enabled plugins are NOT loaded in this session, " +
		"so their agents, skills and commands are unavailable:\n" + strings.Join(lines, "\n") +
		"\nFix from the swarmery dashboard (project → plugins → repair), or run `claude plugin install <name>@<marketplace>`. " +
		"A restart is required for a repair to take effect."
}

// maxDriftContextLines caps the injection: this text is prepended to every
// affected session and is paid for in tokens each time.
const maxDriftContextLines = 5

// driftRefresher asks the drift ticker for an out-of-band pass; attached at
// startup, nil in tests and when the scanner is disabled.
var driftRefresher func()

// AttachDriftRefresher wires the out-of-band drift refresh.
func AttachDriftRefresher(f func()) { driftRefresher = f }
```

The `plugin_detector_unavailable` finding has target `plugin:detector` with no `|`, so `ParseTarget` returns `ok == false` and it is skipped here — machine-wide blindness belongs on the dashboard, not injected into every session on the box.

Wire in `cmd/swarmery/main.go`, inside the successful drift block:

```go
		api.AttachDriftRefresher(func() { dt.Once(context.Background()) })
```

### 6.3 Shim: print the injected context

`internal/hookshim/shim.go:105-113` — `post` currently discards the response for this event. Pass a handler that turns a 200 body into the Claude Code SessionStart output shape on stdout:

```go
	case EventSessionStart:
		injected, err := injectPPID(body)
		if err != nil {
			logLine(cfg.LogPath, event, "", "ppid-inject-error")
			return 0
		}
		outcome := post(cfg, EventSessionStart, injected, sessionStartTimeout, func(resp *http.Response) string {
			if resp.StatusCode != http.StatusOK {
				return fmt.Sprintf("http-%d", resp.StatusCode) // incl. 204 = nothing to say
			}
			var d struct {
				AdditionalContext string `json:"additionalContext"`
			}
			if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil {
				return "bad-body"
			}
			if d.AdditionalContext == "" {
				return "empty-context"
			}
			out, err := json.Marshal(map[string]any{
				"hookSpecificOutput": map[string]string{
					"hookEventName":     "SessionStart",
					"additionalContext": d.AdditionalContext,
				},
			})
			if err != nil {
				return "marshal-error"
			}
			fmt.Fprintln(cfg.Stdout, string(out))
			return "context-injected"
		})
		logLine(cfg.LogPath, event, "", outcome)
```

Every failure path returns an outcome string and prints nothing — the hook stays fail-open. A daemon that is down, slow, or older simply yields the current silent behaviour.

## Agent prompt

> Repo: `/Volumes/Work/swarmery`, branch `feat/plugin-drift-visibility`. Work under `tools/swarmery/`. Phases 2 and 3 must be merged first; phases 4 and 5 are independent of this one and need not have landed.
>
> Read first:
> - `tools/swarmery/internal/hookshim/shim.go` — the whole file; note `runPermissionRequest` at lines 121-150, which is the existing example of a response handler that prints to stdout
> - `tools/swarmery/internal/api/prockill.go:64-91` — `hookSessionStart`
> - `tools/swarmery/internal/notify/notify.go:20-55` — the event vocabulary and `Event`
> - `tools/swarmery/cmd/swarmery/main.go:786-812` — where `notifier` is constructed
> - `tools/swarmery/internal/ingest/ingest.go:1200-1232` — `CanonicalProjectPath`
>
> Tasks:
> 1. Add `EventPluginDrift` to `internal/notify` (constant + `KnownEvents`) with a test asserting it is accepted by `Config.withDefaults` as an enabled event.
> 2. Wire `OnNewError` in `cmd/swarmery/main.go` per §6.1, moving the drift block below the `notifier` construction if needed. Use the existing `plugindrift.ParseTarget` — do not add a second copy of the target format anywhere.
> 3. Implement `driftContext`, `maxDriftContextLines`, `driftRefresher`, `AttachDriftRefresher` and the `hookSessionStart` change per §6.2. Tests:
>    - A project with one active error finding: POST a session-start body carrying that project's `cwd` → 200, and the `additionalContext` string contains the plugin id and the finding message.
>    - No findings → 204 with an empty body.
>    - A finding belonging to a **different** project → 204 for this cwd.
>    - A `warn`-severity finding alone → 204 (only errors inject).
>    - The `plugin:detector` target is **never** injected, even when active at severity error.
>    - More than `maxDriftContextLines` findings → exactly `maxDriftContextLines` lines in the output.
>    - A body with a bad PID or an undecodable body still returns 204 and never reaches the drift query.
>    - `driftRefresher` is invoked when context is returned, and not invoked when it is empty.
> 4. Implement the shim change per §6.3, with tests using an `httptest` server: a 200 with `additionalContext` makes the shim print exactly one line of JSON to stdout whose `hookSpecificOutput.additionalContext` matches, and returns outcome `context-injected`; a 204 prints **nothing**; a connection failure prints nothing and does not error out. Follow the existing shim test style.
> 5. Wire `api.AttachDriftRefresher` in `cmd/swarmery/main.go`.
> 6. Verify: `cd tools/swarmery && make test`, then `make install` to swap the launchd-managed binary, then start a **real** Claude Code session in `/Volumes/Work/swarmery` and confirm the drift warning appears as session context. Capture what the session shows.
> 7. Commit: `feat(swarmery): plugin_drift webhook event and SessionStart drift warning`
>
> Careful: `make install` replaces the running daemon and the `swarmery` binary the hooks in `.claude/settings.local.json` call. If the shim change is broken, every session on this machine starts with a broken SessionStart hook — so make sure the shim tests pass **before** running `make install`, and keep every failure path silent and fail-open.
>
> Report back: test output, the session transcript excerpt showing the injected warning, and confirmation that a session in a clean project shows nothing.

## Acceptance criteria

- [x] `notify.EventPluginDrift` exists and is accepted in `--notify-events`.
- [x] `plugindrift.ParseTarget` is the single implementation of the target format; `internal/api` has no private copy.
- [x] `OnNewError` emits one webhook event per newly-detected error finding, with the project path in `Event.Project`.
- [x] `POST /api/hooks/session-start` returns 200 + `additionalContext` only for the matching project, only for `error` findings, capped at 5 lines, never for `plugin:detector`.
- [x] All pre-existing 204 paths in `hookSessionStart` are unchanged.
- [x] The shim prints the SessionStart JSON on 200, prints nothing on 204 or on failure, and never returns non-zero.
- [x] A real Claude Code session in `/Volumes/Work/swarmery` shows the warning; a session in a project with no drift shows nothing.
- [x] `make test` green.

## Verification note (2026-07-28)

The endpoint and the shim verb were not enough: `internal/hookcfg` installed only
`PermissionRequest` and `Stop`, so Claude Code never invoked `swarmery hook
session-start` and the warning could not reach a session. `SessionStart` is now
part of the `managedEvents` table (`b63a482`); installs predating it report
`stale` and heal on `swarmery hooks install`.

The warning cannot ride on core's own `SessionStart` hooks instead — the drift it
warns about can BE a missing core, and a plugin that is not installed ships no
hooks.

Observed after `swarmery hooks install --project /Volumes/Work/swarmery`:

```
Plugin problem detected in this project — the following enabled plugins are NOT
loaded in this session, so their agents, skills and commands are unavailable:
- core@swarmery: enabled here, but installed only for /Volumes/Work/ProjectA/scripts
Fix from the swarmery dashboard (project → plugins → repair), or run
`claude plugin install <name>@<marketplace>`. A restart is required for a repair
to take effect.
```

A hooked project with no findings printed nothing (`NONE`).
