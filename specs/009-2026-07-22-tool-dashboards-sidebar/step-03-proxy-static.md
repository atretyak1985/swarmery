# Step 03 — Serena reverse proxy + Graphify static serving

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/tool-dashboards` · **Depends on:** step 02 · **Estimate:** 1.5 h

## Objective

Same-origin embedding surfaces: `/api/projects/{id}/serena/*` reverse-proxies the live serena dashboard (incl. websocket upgrade); `/api/projects/{id}/graphify/*` serves the repo's `graphify-out/` read-only with traversal protection.

## Contract

- `GET|POST /api/projects/{id}/serena/{rest...}` → proxy to the project's `toolproc.Status().DashboardURL` **origin** (scheme+host+port only; the `rest` path is passed through as-is, so `/api/projects/11/serena/dashboard/index.html` → `http://127.0.0.1:24282/dashboard/index.html`). 502 `{"error":"serena is not running for this project"}` when state ≠ running or URL empty. 404 unknown project. No write fence (localhost daemon; the proxy only ever targets 127.0.0.1 addresses produced by our own manager).
- `GET /api/projects/{id}/graphify/{rest...}` → serve `<projectPath>/graphify-out/<rest>` (default `graph.html` when rest is empty). 404 unknown project / missing file; 403 on any path escaping the jail. Read-only (GET/HEAD only → 405 otherwise).
- `dashboardPath` from step 02 (`/api/projects/{id}/serena/`) must resolve to the dashboard UI: when `rest` is empty, redirect (302) to `dashboard/index.html` under the same prefix.

## Design

**Files:**
- Create: `tools/swarmery/internal/api/tools_embed.go`
- Create: `tools/swarmery/internal/api/tools_embed_test.go`
- Modify: `tools/swarmery/internal/api/routes.go`

Proxy sketch (verify against real signatures):

```go
// serenaProxy handles /api/projects/{id}/serena/{rest...}.
func (h *Handler) serenaProxy(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	// … 400/404 as elsewhere …
	st := toolMgr.Status(id) // nil-manager guard → 503 like toolsDash
	if st.State != toolproc.StateRunning || st.DashboardURL == "" {
		writeJSONStatus(w, http.StatusBadGateway, map[string]string{"error": "serena is not running for this project"})
		return
	}
	target, _ := url.Parse(st.DashboardURL)
	rest := r.PathValue("rest")
	if rest == "" {
		http.Redirect(w, r, "/api/projects/"+strconv.FormatInt(id, 10)+"/serena/dashboard/index.html", http.StatusFound)
		return
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
		pr.Out.URL.Scheme = target.Scheme
		pr.Out.URL.Host = target.Host
		pr.Out.URL.Path = "/" + rest
		pr.Out.URL.RawQuery = r.URL.RawQuery
		pr.Out.Host = target.Host
	}}
	proxy.ServeHTTP(w, r)
}
```

Static jail sketch:

```go
// graphifyStatic handles GET /api/projects/{id}/graphify/{rest...}.
// Jail: resolve the requested path with path.Clean under graphify-out and
// reject anything that escapes (strings.HasPrefix check on the joined path
// after filepath.Clean; symlinks inside graphify-out are trusted — the dir is
// produced by the graphify CLI in the user's own repo).
```

Routes (both unfenced-but-localhost like the rest of the API; graphify is GET-only):

```go
	mux.HandleFunc("/api/projects/{id}/serena/{rest...}", h.serenaProxy)
	mux.HandleFunc("GET /api/projects/{id}/graphify/{rest...}", h.graphifyStatic)
```

(`{rest...}` wildcard requires Go 1.22 mux — already in use if `{id}` PathValue works; confirm and adapt to the codebase's Go version.)

Tests:
1. `TestSerenaProxyPassthrough` — fake dashboard = `httptest.Server` returning a marker body + echoing `X-Probe` header; hand-craft a toolproc state (export a test hook in toolproc: `func (m *Manager) SetStatusForTest(id int64, s Status)` guarded by `//nolint` comment, or start a stub that prints the fake server's URL on a "dashboard" line — prefer the stub, no new API). Assert body + query-string passthrough.
2. `TestSerenaProxyWebsocketUpgrade` — fake backend using `golang.org/x/net/websocket`? Avoid new deps: implement a minimal ws-echo with `http.Hijacker` on the fake backend and assert the 101 handshake round-trips through the proxy (`Sec-WebSocket-Accept` present). Keep it handshake-only.
3. `TestSerenaProxyNotRunning` — no process → 502 with the exact error.
4. `TestSerenaRootRedirect` — empty rest → 302 to `…/serena/dashboard/index.html`.
5. `TestGraphifyStaticServes` — seed `graphify-out/graph.html` + `sub/data.json` in the project dir; GET both; default doc when rest empty → graph.html content.
6. `TestGraphifyStaticJail` — `rest=../settings.json`, `rest=..%2F..%2Fetc%2Fpasswd` → 403/404, never file content from outside graphify-out.
7. `TestGraphifyStaticMethodGuard` — POST → 405.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/tool-dashboards (steps 01-02 on branch).
Work only inside tools/swarmery.

Read first:
- tools/swarmery/internal/api/tools_dash.go + toolproc surface (what you consume)
- tools/swarmery/internal/api/routes.go (mux patterns; confirm {rest...} wildcard support)
- tools/swarmery/internal/api/tools_dash_test.go (harness + stub-manager pattern)

Tasks (TDD): the 7 tests from step-03-proxy-static.md first (FAIL) → implement
tools_embed.go + routes (PASS) → go test ./internal/api/ -run "TestSerena|TestGraphify" -race
→ make test. Prefer driving proxy state through a real stub process printing the
fake backend URL (no new toolproc API); only add a test hook if that proves
impractical — and say so in the report.
Commit: "feat(swarmery): serena dashboard reverse proxy + graphify static jail"

Report: status, test tails, files, commit hash, ws-handshake evidence, how proxy
state was arranged (stub vs hook).
```

## Acceptance criteria

- [ ] Serena dashboard reachable same-origin via `/api/projects/{id}/serena/` (redirect → index); query strings and ws handshake pass through.
- [ ] Graphify static jail proven by traversal tests; GET/HEAD only.
- [ ] 502/404/503 states exact; `make test` green with `-race`.
