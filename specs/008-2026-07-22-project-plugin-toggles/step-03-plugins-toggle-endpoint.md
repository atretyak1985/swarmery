# Step 03 — Toggle endpoint: `PUT /api/projects/{id}/plugins/{name}`

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/project-plugin-toggles` · **Depends on:** steps 01–02 · **Estimate:** 1.5 h

## Objective

A fenced write endpoint that flips `enabledPlugins["<pack>@swarmery"]` in the project's `.claude/settings.json` via merge-only surgery (foreign keys survive, `.bak` backup, 409 instead of overwrite on malformed JSON). The file surgery lives in the `onboard` package next to Attach/Detach; the API handler stays thin.

## API contract (frozen — step 04 codes against this)

`PUT /api/projects/{id}/plugins/{name}` body `{"enabled": true|false}` →

```json
{"name": "lsp-pack", "enabled": true, "changed": true, "backup": ".claude/settings.json.bak"}
```

- `403` — `SWARMERY_ONBOARD_ROOTS` unset, or project path outside the allow-list (same fence + wording style as `attach.go:42-47,81-87`); route wrapped in `requireLocalOrigin`.
- `400` — non-numeric id, invalid body, or `name == "core"` (`{"error":"core is managed via attach/detach"}`).
- `404` — unknown project; or (enable only) `name` not in the marketplace catalog. Disable never consults the catalog, so a stale-clone pack can still be turned off.
- `409` — no `.claude/settings.json` (`attach the project first`) or malformed JSON (file is never overwritten in either case).
- `changed:false` (and no `backup`) when the toggle was already in the requested state — no write, no `.bak`.

## Design

**Files:**
- Create: `tools/swarmery/internal/onboard/toggle.go`
- Create: `tools/swarmery/internal/onboard/toggle_test.go`
- Modify: `tools/swarmery/internal/api/project_plugins.go` (append PUT handler)
- Modify: `tools/swarmery/internal/api/routes.go`
- Modify: `tools/swarmery/internal/api/project_plugins_test.go` (append PUT tests)

`onboard/toggle.go`:

```go
package onboard

// TogglePlugin flips enabledPlugins["<pack>@swarmery"] in
// <projectDir>/.claude/settings.json — merge-only surgery in the Attach mold
// (attach.go:132-186, 294-306): every foreign key survives, the pre-edit file
// is backed up to settings.json.bak before a real write. Enable sets the key
// to true; disable DELETES the key — the same end state Detach leaves
// (onboard.go:368-373) and what projectscan reads as "off". core is refused:
// its lifecycle (hooks, statusline, project.json) belongs to Attach/Detach.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var (
	// ErrCoreLocked — core carries hooks/statusline/project.json; use Attach/Detach.
	ErrCoreLocked = errors.New("core is managed via attach/detach")
	// ErrNoSettings — nothing to edit; the caller maps this to 409.
	ErrNoSettings = errors.New("no .claude/settings.json — attach the project first")
	// ErrBadSettings — settings.json is not valid JSON; never overwritten.
	ErrBadSettings = errors.New("malformed .claude/settings.json")
)

// ToggleResult reports what a TogglePlugin call did.
type ToggleResult struct {
	Changed bool
	// Backup is ".claude/settings.json.bak" when a real write happened, else "".
	Backup string
}

func TogglePlugin(projectDir, pack string, enabled bool) (*ToggleResult, error) {
	if pack == "core" {
		return nil, ErrCoreLocked
	}
	sPath := filepath.Join(projectDir, ".claude", "settings.json")
	orig, err := os.ReadFile(sPath)
	if os.IsNotExist(err) {
		return nil, ErrNoSettings
	}
	if err != nil {
		return nil, err
	}
	settings := map[string]any{}
	if uerr := json.Unmarshal(orig, &settings); uerr != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadSettings, uerr)
	}

	key := pack + marketplaceSuffix
	res := &ToggleResult{}
	if enabled {
		ep, ok := settings["enabledPlugins"].(map[string]any)
		if !ok {
			if _, present := settings["enabledPlugins"]; present {
				return nil, fmt.Errorf("%w: enabledPlugins has an unexpected shape", ErrBadSettings)
			}
			ep = map[string]any{}
			settings["enabledPlugins"] = ep
		}
		if on, _ := ep[key].(bool); !on {
			ep[key] = true
			res.Changed = true
		}
	} else if ep, _ := settings["enabledPlugins"].(map[string]any); ep != nil {
		if _, present := ep[key]; present {
			delete(ep, key)
			res.Changed = true
		}
	}
	if !res.Changed {
		return res, nil
	}
	if err := os.WriteFile(sPath+".bak", orig, 0o644); err != nil {
		return nil, fmt.Errorf("write backup %s.bak: %w", sPath, err)
	}
	res.Backup = ".claude/settings.json.bak"
	if err := writeJSON(sPath, settings); err != nil {
		return nil, err
	}
	return res, nil
}
```

(`marketplaceSuffix` and `writeJSON` already exist in the `onboard` package — `onboard.go:32`, used at `attach.go:303`.)

`onboard/toggle_test.go` — table tests over a `t.TempDir()` project dir:

```go
package onboard

// Cases (each seeds .claude/settings.json, calls TogglePlugin, then re-reads):
// 1. enable adds "lsp-pack@swarmery": true, preserves foreign keys
//    (permissions.deny array, env, a foreign enabledPlugins entry
//    "other@elsewhere": true) — compare the re-parsed map, and assert the
//    .bak file equals the original bytes.
// 2. enable when enabledPlugins section is absent → section created.
// 3. enable when already true → Changed=false, no .bak created.
// 4. disable deletes the key; foreign enabledPlugins entries survive.
// 5. disable when key absent → Changed=false, no write.
// 6. core → ErrCoreLocked (errors.Is).
// 7. missing settings.json → ErrNoSettings (errors.Is).
// 8. malformed settings.json → ErrBadSettings (errors.Is); file bytes unchanged.
// 9. enabledPlugins holding a non-object (e.g. []) + enable → ErrBadSettings.
```

Write each case out fully in Go (no loops over under-specified fixtures — a plain table with `name / seed / pack / enabled / wantChanged / wantErr / wantKeys` struct works).

`project_plugins.go` — append:

```go
type putPluginRequest struct {
	Enabled bool `json:"enabled"`
}

type putPluginResponse struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Changed bool   `json:"changed"`
	Backup  string `json:"backup,omitempty"`
}

// putProjectPlugin handles PUT /api/projects/{id}/plugins/{name}. Fenced like
// attach: requireLocalOrigin at the route, SWARMERY_ONBOARD_ROOTS here,
// resolveUnderRoots before the write.
func (h *Handler) putProjectPlugin(w http.ResponseWriter, r *http.Request) {
	if len(onboardCfg.Roots) == 0 {
		writeJSONStatus(w, http.StatusForbidden, map[string]string{
			"error": "plugin toggles are disabled — start the daemon with SWARMERY_ONBOARD_ROOTS set to the allowed parent directories",
		})
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project id"}`, http.StatusBadRequest)
		return
	}
	name := r.PathValue("name")
	if name == "core" {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "core is managed via attach/detach"})
		return
	}
	var req putPluginRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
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
	target, err := resolveUnderRoots(path, onboardCfg.Roots)
	if err != nil {
		writeJSONStatus(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}

	// Enabling requires the pack to exist in the catalog; disabling does not
	// (a stale clone must not trap an enabled pack in the on state).
	if req.Enabled {
		cdir, cerr := catalogDir()
		if cerr != nil {
			writeErr(w, cerr)
			return
		}
		cat, cerr := marketplace.Read(cdir, pluginMarketplace)
		if cerr != nil {
			writeErr(w, cerr)
			return
		}
		known := false
		for _, p := range cat.Plugins {
			if p.Name == name {
				known = true
				break
			}
		}
		if !known {
			writeJSONStatus(w, http.StatusNotFound, map[string]string{"error": "unknown plugin: " + name})
			return
		}
	}

	res, err := onboard.TogglePlugin(target, name, req.Enabled)
	switch {
	case errors.Is(err, onboard.ErrCoreLocked):
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, onboard.ErrNoSettings), errors.Is(err, onboard.ErrBadSettings):
		writeJSONStatus(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	writeJSON(w, putPluginResponse{Name: name, Enabled: req.Enabled, Changed: res.Changed, Backup: res.Backup}, nil)
}
```

`routes.go` — under the GET added in step 02:

```go
	mux.HandleFunc("PUT /api/projects/{id}/plugins/{name}", requireLocalOrigin(h.putProjectPlugin))
```

API tests to append to `project_plugins_test.go` (same harness as step 02):

```go
// TestPutPluginNoFence:      no AttachOnboard roots → 403.
// TestPutPluginCoreLocked:   PUT …/plugins/core → 400.
// TestPutPluginUnknownName:  enable "nope" (catalog: core only) → 404.
// TestPutPluginEnableDisable: enable lsp-pack → 200 {changed:true, backup set},
//   settings.json now has the key, .bak exists; GET reflects enabled:true;
//   second identical PUT → {changed:false, no backup}; disable → key gone.
// TestPutPluginMalformedSettings: settings.json = "{oops" → 409, file unchanged.
```

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/project-plugin-toggles (steps 01–02
already on the branch).

Read first:
- tools/swarmery/internal/onboard/attach.go (merge surgery + backup + writeJSON idiom)
- tools/swarmery/internal/onboard/onboard.go:32,360-380 (marketplaceSuffix, Detach key-drop)
- tools/swarmery/internal/api/attach.go (fence order and wording)
- tools/swarmery/internal/api/project_plugins.go + _test.go (step-02 output you extend)

Tasks (TDD, commit after each green pair):
1. Write tools/swarmery/internal/onboard/toggle_test.go covering the 9 cases in
   step-03-plugins-toggle-endpoint.md. Run:
     cd tools/swarmery && go test ./internal/onboard/ -run TestTogglePlugin
   Expected: FAIL (TogglePlugin undefined).
2. Create tools/swarmery/internal/onboard/toggle.go from the step doc. Re-run —
   expected PASS. Commit:
     git commit -m "feat(swarmery): TogglePlugin settings surgery (merge-only, backup, sentinels)"
3. Append the five TestPutPlugin* API tests to
   tools/swarmery/internal/api/project_plugins_test.go. Run:
     go test ./internal/api/ -run TestPutPlugin — expected FAIL.
4. Append putProjectPlugin to project_plugins.go and register the PUT route in
   routes.go. Re-run — expected PASS.
5. cd tools/swarmery && make test — all green. Commit:
     git commit -m "feat(swarmery): fenced plugin toggle endpoint (PUT /api/projects/{id}/plugins/{name})"

Report back: both test outputs, both commit hashes, and paste the final
settings.json produced by TestPutPluginEnableDisable.
```

## Acceptance criteria

- [ ] All 9 `TogglePlugin` cases + 5 `TestPutPlugin*` cases pass; `make test` green.
- [ ] A toggled `settings.json` diff touches ONLY the `enabledPlugins.<pack>@swarmery` key (verify in the golden test by comparing full re-parsed maps).
- [ ] `.bak` written on every real change, absent on no-ops; malformed/missing settings never overwritten (409).
- [ ] Fence order matches attach: 403 (roots) → 400 (id/body/core) → 404 (project) → 403 (resolveUnderRoots) → 404 (catalog, enable only) → surgery.
- [ ] Disable works for packs missing from the catalog.
