# Phase 4 — API surfaces: plugin status, health counts, repair

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (work in `tools/swarmery/`) |
| **Branch** | `feat/plugin-drift-visibility` |
| **Depends on** | Phase 3 (findings are being persisted) |
| **Estimate** | ~3 h |

## Objective

Expose the persisted findings on three endpoints: per-plugin status on the project plugins card, an aggregate count on `/api/health`, and a fenced repair action.

## Design

### 4.1 Per-plugin status

`internal/api/project_plugins.go` — extend the DTO (currently lines 49-56):

```go
type projectPluginDTO struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Locked      bool   `json:"locked"`
	// Status is the drift verdict from the plugin_* findings:
	// ok | missing | behind | orphaned | unknown ("unknown" = the plugin is
	// disabled here, so no finding is expected either way).
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}
```

Add to the same file:

```go
// driftStatus maps active plugin_* findings for one project onto the per-row
// status. Rule precedence is severity order: a missing plugin outranks a
// version-behind one, which outranks an orphaned cache dir.
func driftStatus(db *sql.DB, projectPath string) (map[string]projectPluginDrift, error) {
	rows, err := db.Query(
		`SELECT target, rule, message FROM config_lint_findings
		  WHERE resolved_at IS NULL AND rule LIKE 'plugin\_%' ESCAPE '\'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]projectPluginDrift{}
	for rows.Next() {
		var target, rule, message string
		if err := rows.Scan(&target, &rule, &message); err != nil {
			return nil, err
		}
		id, path, ok := plugindrift.ParseTarget(target)
		if !ok || path != projectPath {
			continue
		}
		name, _, _ := strings.Cut(id, "@")
		st, ok := statusForRule(rule)
		if !ok {
			continue // plugin_note / plugin_detector_unavailable are not row statuses
		}
		if cur, exists := out[name]; exists && rank(cur.status) >= rank(st) {
			continue
		}
		out[name] = projectPluginDrift{status: st, detail: message}
	}
	return out, rows.Err()
}

type projectPluginDrift struct{ status, detail string }

func statusForRule(rule string) (string, bool) {
	switch rule {
	case plugindrift.RuleEnabledNotInstalled:
		return "missing", true
	case plugindrift.RuleVersionBehind:
		return "behind", true
	case plugindrift.RuleCacheOrphaned:
		return "orphaned", true
	}
	return "", false
}

func rank(status string) int {
	switch status {
	case "missing":
		return 3
	case "orphaned":
		return 2
	case "behind":
		return 1
	}
	return 0
}
```

In `projectPlugins` (currently lines 118-137), after computing `enabled` for each catalogue row:

```go
	drift, derr := driftStatus(h.DB, path)
	if derr != nil {
		writeErr(w, derr)
		return
	}
	// … inside the catalogue loop, replacing the current append:
		status, detail := "ok", ""
		if !enabled {
			status = "unknown"
		} else if d, ok := drift[p.Name]; ok {
			status, detail = d.status, d.detail
		}
		resp.Plugins = append(resp.Plugins, projectPluginDTO{
			Name: p.Name, Description: p.Description,
			Enabled: enabled, Locked: p.Name == "core",
			Status: status, Detail: detail,
		})
```

And the enabled-but-unknown branch (lines 128-137) stops smuggling an explanation into `Description`:

```go
	for _, name := range enabledPacks {
		if !seen[name] {
			status, detail := "missing", "enabled here, but missing from the local marketplace clone — refresh marketplaces"
			if d, ok := drift[name]; ok {
				detail = d.detail
			}
			resp.Plugins = append(resp.Plugins, projectPluginDTO{
				Name: name, Enabled: true, Status: status, Detail: detail,
			})
		}
	}
```

### 4.2 Health aggregate

`internal/api/health.go` — add to `healthDTO` (after `Dispatch`, line 47):

```go
	PluginDrift healthPluginDrift `json:"pluginDrift"`
```

```go
// healthPluginDrift counts unresolved plugin_* findings by severity. Zero
// values mean "scanned, nothing wrong"; a detector that cannot run reports
// itself as an error finding, so a blind detector never reads as healthy.
type healthPluginDrift struct {
	Error int `json:"error"`
	Warn  int `json:"warn"`
}

func (h *Handler) pluginDriftCounts() healthPluginDrift {
	var out healthPluginDrift
	rows, err := h.DB.Query(
		`SELECT severity, COUNT(*) FROM config_lint_findings
		  WHERE resolved_at IS NULL AND rule LIKE 'plugin\_%' ESCAPE '\'
		  GROUP BY severity`)
	if err != nil {
		return out // best effort: health must never 500 over this
	}
	defer rows.Close()
	for rows.Next() {
		var sev string
		var n int
		if err := rows.Scan(&sev, &n); err != nil {
			return out
		}
		switch sev {
		case "error":
			out.Error = n
		case "warn":
			out.Warn = n
		}
	}
	return out
}
```

Set `PluginDrift: h.pluginDriftCounts()` in the `healthDTO` literal at line 69-79.

### 4.3 Repair endpoint

`internal/api/routes.go` — register next to the existing plugin routes (lines 30-31):

```go
	mux.HandleFunc("POST /api/projects/{id}/plugins/{name}/repair", requireLocalOrigin(h.repairProjectPlugin))
```

`{name}` is the **full plugin id** (`core@swarmery`); `@` is a legal path-segment character. The action is derived server-side from the current status, so the client cannot ask for an install when an update is what is needed.

Add to `internal/api/project_plugins.go`:

```go
type repairPluginResponse struct {
	ID       string `json:"id"`
	Action   string `json:"action"` // install | update
	Output   string `json:"output"`
	Status   string `json:"status"` // recomputed after the run
	Restart  bool   `json:"restart"`
}

// repairProjectPlugin handles POST /api/projects/{id}/plugins/{name}/repair.
// Fenced exactly like the PUT above: requireLocalOrigin at the route, plus the
// project path resolving under a configured onboard root.
func (h *Handler) repairProjectPlugin(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project id"}`, http.StatusBadRequest)
		return
	}
	var path string
	err = h.DB.QueryRow(`SELECT path FROM projects WHERE id = ?`, id).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	if len(onboardCfg.Roots) == 0 {
		http.Error(w, `{"error":"read-only — daemon started without SWARMERY_ONBOARD_ROOTS"}`, http.StatusForbidden)
		return
	}
	if _, ferr := resolveUnderRoots(path, onboardCfg.Roots); ferr != nil {
		http.Error(w, `{"error":"project is outside the configured onboard roots"}`, http.StatusForbidden)
		return
	}

	pluginID := r.PathValue("name")
	if !strings.Contains(pluginID, "@") {
		http.Error(w, `{"error":"plugin must be given as name@marketplace"}`, http.StatusBadRequest)
		return
	}
	name, _, _ := strings.Cut(pluginID, "@")

	drift, derr := driftStatus(h.DB, path)
	if derr != nil {
		writeErr(w, derr)
		return
	}
	action := "install"
	if d, ok := drift[name]; ok && d.status == "behind" {
		action = "update"
	}

	out, rerr := pluginRepairer.Run(r.Context(), path, "plugin", action, pluginID, "--scope", "project")
	resp := repairPluginResponse{ID: pluginID, Action: action, Output: string(out), Restart: true}
	if rerr != nil {
		resp.Output = strings.TrimSpace(resp.Output + "\n" + rerr.Error())
		writeJSONStatus(w, http.StatusBadGateway, resp)
		return
	}
	if again, aerr := driftStatus(h.DB, path); aerr == nil {
		if d, ok := again[name]; ok {
			resp.Status = d.status
		} else {
			resp.Status = "ok"
		}
	}
	writeJSON(w, resp, nil)
}
```

`pluginRepairer` is a package-level `plugindrift.Runner` attached at startup, mirroring `AttachPluginCatalog` (`project_plugins.go:30-36`) so tests can substitute a stub:

```go
// pluginRepairer runs the claude CLI for repair actions; attached once at
// startup, stubbed in tests.
var pluginRepairer plugindrift.Runner

// AttachPluginRepairer points the repair endpoint at a CLI runner.
func AttachPluginRepairer(r plugindrift.Runner) { pluginRepairer = r }
```

Call `api.AttachPluginRepairer(plugindrift.ExecRunner{Bin: bin})` in `cmd/swarmery/main.go` inside the block added in phase 3, only on the `berr == nil` path. When it was never attached, the handler returns 503:

```go
	if pluginRepairer == nil {
		http.Error(w, `{"error":"repair unavailable — the claude CLI was not resolved at startup"}`, http.StatusServiceUnavailable)
		return
	}
```

Place that check immediately after the fence checks.

Note the freshly-recomputed `Status` reads the findings table, which the ticker only refreshes every 5 minutes — so right after a successful repair it will usually still report the pre-repair status. That is honest rather than misleading: the plugin genuinely is not loaded until Claude Code restarts, which is what `Restart: true` tells the UI to say.

## Agent prompt

> Repo: `/Volumes/Work/swarmery`, branch `feat/plugin-drift-visibility`. Work under `tools/swarmery/`. Phase 3 must be merged into the branch first.
>
> Read first (whole files, they are short):
> - `tools/swarmery/internal/api/project_plugins.go` — the DTO, the merge loop, and especially the `canWrite` fence at lines 111-116 and the PUT fence in the same file
> - `tools/swarmery/internal/api/project_plugins_test.go` — the test style to follow, including `getPluginsResponse`
> - `tools/swarmery/internal/api/health.go:30-90`
> - `tools/swarmery/internal/api/routes.go:26-35`
> - `tools/swarmery/internal/plugindrift/plugindrift.go` — for `Target`, the rule constants, and the `Runner` interface
>
> Tasks, test-first for each:
> 1. Extend `projectPluginDTO` with `Status` and `Detail`, and add `driftStatus`, `statusForRule`, `rank`, `projectPluginDrift` per §4.1. Wire them into `projectPlugins`, including the rewrite of the enabled-but-unknown branch. Use `plugindrift.ParseTarget` for target splitting — do **not** write a private copy in this package; that package owns the wire format.
> 2. Tests for §4.1, extending `project_plugins_test.go`: seed `config_lint_findings` directly with an INSERT (copy the INSERT style from `internal/api/system_insights_test.go:170`) and assert:
>    - An active `plugin_enabled_not_installed` row for target `plugin:core@swarmery|<project path>` renders `status:"missing"` with the finding's message as `detail`.
>    - A finding whose target names a **different** project path does not leak into this project's rows.
>    - A resolved (non-null `resolved_at`) finding is ignored.
>    - A plugin that is disabled in settings renders `status:"unknown"`.
>    - A plugin enabled with no findings renders `status:"ok"` and empty `detail`.
>    - With both a `plugin_version_behind` and a `plugin_enabled_not_installed` row for the same plugin, `missing` wins.
>    - A `plugin_note` row alone does not change the status away from `ok`.
> 3. Add `pluginDrift` to `/api/health` per §4.2, with tests: zero counts when the table is empty; correct `error`/`warn` counts with mixed severities; `info`-severity rows counted in neither; non-`plugin_` rules (e.g. `agent_dead`) excluded.
> 4. Add the repair endpoint and `AttachPluginRepairer` per §4.3, plus the route. Wire `AttachPluginRepairer` in `cmd/swarmery/main.go` on the successful-`ResolveBin` path from phase 3.
> 5. Tests for §4.3, with a stub Runner recording the args it was called with:
>    - Happy path: a `missing` plugin invokes exactly `plugin install core@swarmery --scope project` with the runner's `dir` equal to the project path, and returns 200 with `action:"install"` and `restart:true`.
>    - A `behind` plugin invokes `plugin update …` instead.
>    - A runner error returns 502 with the error text in `output`.
>    - A plugin id without `@` returns 400.
>    - With `onboardCfg.Roots` empty the endpoint returns 403 and the runner is **never** invoked — assert the stub's call count is zero.
>    - A project path outside the roots returns 403, runner not invoked.
>    - With `pluginRepairer` nil the endpoint returns 503.
> 6. Verify: `cd tools/swarmery && make test`. Then `make build && ./swarmery serve` and check `curl -s localhost:7777/api/health | jq .pluginDrift` — on this machine it must report `error >= 1`.
> 7. Commit: `feat(swarmery): plugin drift status on the plugins card, health counts, fenced repair endpoint`
>
> Do not touch the web app — that is phase 5. Do not change the existing PUT toggle behaviour.
>
> Report back: test output, the `curl … | jq .pluginDrift` result, and the stub-runner assertions proving the fence blocks execution.

## Acceptance criteria

- [x] `GET /api/projects/{id}/plugins` returns `status` and `detail` per row; `unknown` for disabled plugins.
- [x] Findings targeted at another project path never appear in this project's rows (test asserted).
- [x] `missing` outranks `behind` for the same plugin.
- [x] `GET /api/health` returns `pluginDrift: {error, warn}` counting only unresolved `plugin_*` findings.
- [x] `POST /api/projects/{id}/plugins/{name}/repair` runs `claude plugin install|update <id> --scope project` with `dir` = project path, and derives the action server-side.
- [x] The fence returns 403 **before** any process is spawned — asserted by a zero call count on the stub.
- [x] `pluginRepairer == nil` returns 503 rather than panicking.
- [x] `make test` green; on this machine `pluginDrift` = `{"error": 24, "warn": 9}`.
