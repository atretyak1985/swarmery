# Step 02 — Read endpoint: `GET /api/projects/{id}/plugins`

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/project-plugin-toggles` · **Depends on:** step 01 · **Estimate:** 1 h

## Objective

An unfenced read endpoint that merges the swarmery marketplace catalog with the project's `enabledPlugins` state and reports whether the write fence would admit a toggle (`canWrite`), so the UI can render rows and disable toggles appropriately.

## API contract (frozen — step 04 codes against this)

`GET /api/projects/{id}/plugins`

```json
{
  "marketplaceVersion": "1.13.0",
  "canWrite": true,
  "plugins": [
    {"name": "core",     "description": "…", "enabled": true,  "locked": true},
    {"name": "uav-pack", "description": "…", "enabled": false, "locked": false}
  ]
}
```

- `404 {"error":"project not found"}` — unknown id; `400` — non-numeric id.
- `404 {"error":"swarmery marketplace is not installed on this machine — run a Claude Code marketplace update"}` — no clone under `~/.claude/plugins/marketplaces/swarmery/`.
- Rows follow manifest order; a pack that is **enabled** in settings but missing from the (stale) clone is appended with description `"(enabled here, but missing from the local marketplace clone — refresh marketplaces)"` so enabled state is never invisible.
- `canWrite` = `len(onboardCfg.Roots) > 0` **and** `resolveUnderRoots(path, onboardCfg.Roots)` succeeds — the same predicate the PUT fence enforces (`internal/api/attach.go:42-87`).

## Design

**Files:**
- Create: `tools/swarmery/internal/api/project_plugins.go` (this step: config, DTOs, GET handler; step 03 appends the PUT handler here)
- Modify: `tools/swarmery/internal/api/routes.go` (register route next to the attach/detach block, `routes.go:21-27`)
- Create: `tools/swarmery/internal/api/project_plugins_test.go`

`project_plugins.go`:

```go
package api

// phase: projects — GET /api/projects/{id}/plugins merges the swarmery
// marketplace catalog (the clone under ~/.claude/plugins/marketplaces/swarmery,
// read via internal/marketplace) with the project's enabledPlugins state
// (projectscan.ReadPluginState). Read-only and unfenced; the canWrite flag
// tells the UI whether the PUT fence (step 03, same file) would admit a write.

import (
	"database/sql"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/marketplace"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/projectscan"
)

// pluginMarketplace is the only marketplace this surface manages — matches
// projectscan's marketplaceSuffix ("@swarmery") view of enabledPlugins.
const pluginMarketplace = "swarmery"

// pluginCatalogDir is attached once at startup (or per-test); empty ⇒ resolve
// ~/.claude at request time. Mirrors AttachOnboard (onboard.go:41).
var pluginCatalogDir string

// AttachPluginCatalog points the project-plugins endpoints at the directory
// holding plugins/marketplaces/ (production: ~/.claude; tests: a temp dir).
func AttachPluginCatalog(claudeDir string) { pluginCatalogDir = claudeDir }

func catalogDir() (string, error) {
	if pluginCatalogDir != "" {
		return pluginCatalogDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

type projectPluginDTO struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	// Locked marks plugins this surface refuses to toggle: core's lifecycle is
	// attach/detach (hooks + statusline + project.json travel with it).
	Locked bool `json:"locked"`
}

type projectPluginsResponse struct {
	MarketplaceVersion string             `json:"marketplaceVersion"`
	CanWrite           bool               `json:"canWrite"`
	Plugins            []projectPluginDTO `json:"plugins"`
}

// projectPlugins handles GET /api/projects/{id}/plugins.
func (h *Handler) projectPlugins(w http.ResponseWriter, r *http.Request) {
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

	cdir, err := catalogDir()
	if err != nil {
		writeErr(w, err)
		return
	}
	cat, err := marketplace.Read(cdir, pluginMarketplace)
	if errors.Is(err, fs.ErrNotExist) {
		writeJSONStatus(w, http.StatusNotFound, map[string]string{
			"error": "swarmery marketplace is not installed on this machine — run a Claude Code marketplace update",
		})
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}

	// Enabled state: Managed covers core, Packs the domain packs. A nil state
	// (telemetry-only project, unreadable settings) renders everything off.
	enabledCore, enabledPacks := false, []string{}
	if st, serr := projectscan.ReadPluginState(path, nil); serr == nil && st != nil {
		enabledCore = st.Managed
		enabledPacks = st.Packs
	}

	canWrite := false
	if len(onboardCfg.Roots) > 0 {
		if _, ferr := resolveUnderRoots(path, onboardCfg.Roots); ferr == nil {
			canWrite = true
		}
	}

	resp := projectPluginsResponse{MarketplaceVersion: cat.Version, CanWrite: canWrite}
	seen := map[string]bool{}
	for _, p := range cat.Plugins {
		seen[p.Name] = true
		enabled := p.Name == "core" && enabledCore || slices.Contains(enabledPacks, p.Name)
		resp.Plugins = append(resp.Plugins, projectPluginDTO{
			Name: p.Name, Description: p.Description,
			Enabled: enabled, Locked: p.Name == "core",
		})
	}
	// Enabled-but-unknown packs (stale clone) must stay visible.
	for _, name := range enabledPacks {
		if !seen[name] {
			resp.Plugins = append(resp.Plugins, projectPluginDTO{
				Name:        name,
				Description: "(enabled here, but missing from the local marketplace clone — refresh marketplaces)",
				Enabled:     true,
			})
		}
	}
	writeJSON(w, resp, nil)
}
```

> Adjust `projectscan.ReadPluginState(path, nil)` to the real signature — `handlers.go:225` calls it as `ReadPluginState(p.Path, roots)`; pass the same `roots` value the projects list uses (read `handlers.go:215-235` first and copy that call shape). Verify `writeJSON`/`writeJSONStatus`/`writeErr` signatures in `internal/api/errors.go` before use.

`routes.go` — add next to the attach/detach block (after line 27):

```go
	// plugins: the marketplace catalog × this project's enabledPlugins, plus
	// a fenced per-pack toggle (PUT added in step 03).
	mux.HandleFunc("GET /api/projects/{id}/plugins", h.projectPlugins)
```

`project_plugins_test.go` — **read `internal/api/detach_test.go` and `internal/api/projects_test.go` first** and reuse their exact server/project fixture helpers (`projectsTestServer`, `doJSON`, `getJSON`); the tests below express intent against that harness:

```go
package api

// GET /api/projects/{id}/plugins tests. Harness: the same server + on-disk
// project fixture pattern detach_test.go uses (a real temp project dir with
// .claude/settings.json, its path in the projects row), plus
// AttachPluginCatalog(tempClaudeDir) with a manifest fixture; reset both
// AttachPluginCatalog("") and AttachOnboard(OnboardConfig{}) via t.Cleanup.

// TestProjectPluginsMergesCatalogAndState:
//   manifest: core + uav-pack + lsp-pack; settings.json enables core + lsp-pack.
//   Expect rows in manifest order: core{enabled:true,locked:true},
//   uav-pack{enabled:false}, lsp-pack{enabled:true}; marketplaceVersion "1.13.0".
// TestProjectPluginsCanWriteFollowsFence:
//   without AttachOnboard roots → canWrite=false; with roots covering the
//   project dir → canWrite=true.
// TestProjectPluginsStaleCloneKeepsEnabledPack:
//   settings enables web-pack, manifest lists only core → web-pack row appended,
//   enabled:true, description mentions the stale clone.
// TestProjectPluginsNoMarketplace:
//   AttachPluginCatalog(empty temp dir) → 404 with the marketplace-not-installed error.
// TestProjectPluginsUnknownProject: /api/projects/9999/plugins → 404.
```

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/project-plugin-toggles (step 01 must
already be merged into the branch — internal/marketplace exists).

Read first:
- tools/swarmery/internal/api/attach.go        (fence + path-resolution idiom)
- tools/swarmery/internal/api/onboard.go:23-45 (AttachOnboard config pattern)
- tools/swarmery/internal/api/handlers.go:210-240 (ReadPluginState call shape + roots)
- tools/swarmery/internal/api/errors.go        (writeJSON/writeJSONStatus/writeErr)
- tools/swarmery/internal/api/detach_test.go and projects_test.go (test harness)
- tools/swarmery/internal/api/routes.go:21-32  (where the route goes)

Tasks (TDD):
1. Write tools/swarmery/internal/api/project_plugins_test.go implementing the
   five test cases named in step-02-plugins-read-endpoint.md, reusing the
   existing test harness helpers. Run:
     cd tools/swarmery && go test ./internal/api/ -run TestProjectPlugins
   Expected: FAIL (handler missing).
2. Create tools/swarmery/internal/api/project_plugins.go from the step doc
   (adjust ReadPluginState/writeJSON call shapes to the real signatures you
   read), and register the GET route in routes.go.
3. go test ./internal/api/ -run TestProjectPlugins — expected PASS.
4. cd tools/swarmery && make test — expected all green.
5. Commit:
     git add tools/swarmery/internal/api/project_plugins.go \
             tools/swarmery/internal/api/project_plugins_test.go \
             tools/swarmery/internal/api/routes.go
     git commit -m "feat(swarmery): project plugins read endpoint (catalog x enabledPlugins)"

Report back: test output and commit hash, plus the exact ReadPluginState call
shape you used (step 03 reuses it).
```

## Acceptance criteria

- [ ] All five `TestProjectPlugins*` cases pass; `make test` green.
- [ ] Response is the frozen contract above (field names exactly `marketplaceVersion`, `canWrite`, `plugins[].{name,description,enabled,locked}`).
- [ ] `core` row always `locked:true`; rows follow manifest order; stale-clone enabled packs appended.
- [ ] No fence on GET; `canWrite` truthfully mirrors the PUT fence predicate.
- [ ] Package-level catalog dir reset in tests via `t.Cleanup` (no cross-test leakage).
