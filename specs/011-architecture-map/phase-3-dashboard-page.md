# Phase 3 — Dashboard: Architecture page (Go + React)

**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) | **Branch:** `feat/architecture-map-dashboard` (from fresh `main`, after Phase 1–2 PR merges) | **Depends on:** Phase 2 (a real `architecture-out/` artifact to smoke against) | **Estimate:** 0.5 d

**Objective:** Serve `<project>/architecture-out/` read-only behind the existing traversal jail, surface it in `GET /api/tools` as an artifact-gated `architecture` section, and add an `Architecture` sidebar page (clone of the Graphify page) with an iframe + freshness row.

**Read first:** `tools/swarmery/internal/api/tools_embed.go` (jail: `filepath.IsLocal`, method guard — line 101-136), `tools_embed_test.go` (test harness to mirror), `tools_dash.go` (feed loop — note the `continue` at line 115-119), `routes.go:147-156`, `web/src/pages/Graphify.tsx`, `web/src/App.tsx:52,148-167,290`, `web/src/main.tsx:56`, `web/src/api/types.ts` (ToolsResponse), `web/src/mock/data.ts`.

**Design note:** unlike serena (pack `lsp-pack`) and graphify (pack `graphify-pack`), architecture is **artifact-gated**: any non-archived project with `architecture-out/architecture-map.html` appears — there is no pack to toggle. The artifact check therefore runs **before** the `ReadPluginState` nil-`continue` in the feed loop, so telemetry-only projects with maps still show up.

---

## Task 1: Go — jailed static route

**Files:**
- Modify: `tools/swarmery/internal/api/tools_embed.go` (extract shared jail, add handler)
- Modify: `tools/swarmery/internal/api/routes.go` (one line, next to line 156)
- Test: `tools/swarmery/internal/api/tools_embed_test.go`

- [ ] **Step 1: Write the failing tests.** Mirror the existing graphifyStatic cases in `tools_embed_test.go` (same harness/fixture helpers — read them first; the graphify tests set up a temp project dir with `graphify-out/graph.html` and hit the mux). Add `TestArchitectureStatic` covering, against a temp project with `architecture-out/architecture-map.html` (content `<html>arch</html>`) and `architecture-out/architecture-map.json`:
  - `GET /api/projects/{id}/architecture/architecture-map.html` → 200, body contains `arch`.
  - `GET /api/projects/{id}/architecture/` (empty rest) → 200 serving the default doc `architecture-map.html`.
  - `GET /api/projects/{id}/architecture/..%2Fsecret` → 403.
  - `GET /api/projects/{id}/architecture/missing.css` → 404.
  - `POST /api/projects/{id}/architecture/architecture-map.html` → 405 with `Allow: GET, HEAD`.
  - unknown project id → 404.

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd tools/swarmery && go test ./internal/api -run TestArchitectureStatic
# Expected: FAIL (404s — route not registered)
```

- [ ] **Step 3: Implement.** In `tools_embed.go`, replace the body of `graphifyStatic` with a call to a shared helper and add the new handler:

```go
// jailedProjectStatic serves <projectPath>/<subdir> read-only. Jail contract
// identical to the original graphifyStatic: method guard here (the "/" SPA
// catch-all would swallow non-GET otherwise), filepath.IsLocal rejects every
// escaping/rooted/empty rest, symlinks inside the artifact dir are trusted
// (produced by tooling in the user's own repo).
func (h *Handler) jailedProjectStatic(w http.ResponseWriter, r *http.Request, subdir, defaultDoc string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	_, projectPath, ok := h.projectPathByID(w, r)
	if !ok {
		return
	}
	rest := r.PathValue("rest")
	if rest == "" {
		rest = defaultDoc
	}
	if !filepath.IsLocal(filepath.FromSlash(rest)) {
		http.Error(w, `{"error":"path escapes `+subdir+`"}`, http.StatusForbidden)
		return
	}
	full := filepath.Join(projectPath, subdir, filepath.FromSlash(rest))
	fi, err := os.Stat(full)
	if err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full)
}

// graphifyStatic handles GET|HEAD /api/projects/{id}/graphify/{rest...}.
func (h *Handler) graphifyStatic(w http.ResponseWriter, r *http.Request) {
	h.jailedProjectStatic(w, r, "graphify-out", "graph.html")
}

// architectureStatic handles GET|HEAD /api/projects/{id}/architecture/{rest...}
// — same jail over <projectPath>/architecture-out (default document
// architecture-map.html, produced by the project-local /architecture-map skill).
func (h *Handler) architectureStatic(w http.ResponseWriter, r *http.Request) {
	h.jailedProjectStatic(w, r, "architecture-out", "architecture-map.html")
}
```

Keep the original doc comment block on top of the file, extended with one sentence about `architectureStatic`. In `routes.go`, after line 156:

```go
	mux.HandleFunc("/api/projects/{id}/architecture/{rest...}", h.architectureStatic)
```

- [ ] **Step 4: Run tests**

```bash
cd tools/swarmery && go test ./internal/api -run 'TestArchitectureStatic|TestGraphifyStatic'
# Expected: PASS (both — refactor must not regress graphify)
```

- [ ] **Step 5: Commit**

```bash
git add tools/swarmery/internal/api/tools_embed.go tools/swarmery/internal/api/routes.go tools/swarmery/internal/api/tools_embed_test.go
git commit -m "feat(swarmery): jailed static route for architecture-out artifacts"
```

## Task 2: Go — `/api/tools` architecture section

**Files:**
- Modify: `tools/swarmery/internal/api/tools_dash.go`
- Test: `tools/swarmery/internal/api/tools_dash_test.go`

- [ ] **Step 1: Write the failing test.** In `tools_dash_test.go` (mirror the existing graphify feed cases): a non-archived project whose dir contains `architecture-out/architecture-map.html` + `.json` yields `architecture.projects[0]` with `hasMap: true`, non-null `builtAt`, `mapPath: "/api/projects/<id>/architecture/architecture-map.html"`; a project without the artifact yields an empty `architecture.projects`. Also: a project whose `.claude/settings.json` is unreadable (plugin state nil) but which has the artifact **still appears** in `architecture.projects`.

- [ ] **Step 2: Run to verify failure** — `go test ./internal/api -run TestToolsDash`. Expected: FAIL (no `architecture` key).

- [ ] **Step 3: Implement.** In `tools_dash.go` add the DTO + section, wire into `toolsResponse`, and populate in the loop **before** the plugin-state `continue`:

```go
type architectureProjectDTO struct {
	ID      int64   `json:"id"`
	Slug    string  `json:"slug"`
	Name    *string `json:"name"`
	HasMap  bool    `json:"hasMap"`
	BuiltAt *string `json:"builtAt"`
	MapPath string  `json:"mapPath"`
}

type toolsArchitectureSection struct {
	Projects []architectureProjectDTO `json:"projects"`
}
```

`toolsResponse` gains `Architecture toolsArchitectureSection \`json:"architecture"\`` and the initializer gains `Architecture: toolsArchitectureSection{Projects: []architectureProjectDTO{}}`. Inside the rows loop, immediately after the `rows.Scan` error check and **before** `projectscan.ReadPluginState` (architecture is artifact-gated — see Design note):

```go
		var scanName *string
		if name.Valid {
			n := name.String
			scanName = &n
		}
		if d, ok := architectureDTO(id, slug, scanName, path); ok {
			resp.Architecture.Projects = append(resp.Architecture.Projects, d)
		}
```

(Then let the existing `namePtr` logic remain for serena/graphify — or reuse `scanName`; keep one pointer var, adjust the existing code accordingly.) And the DTO builder next to `graphifyDTO`:

```go
// architectureDTO reports <project>/architecture-out artifacts (produced by
// the project-local /architecture-map skill). ok=false → project has no map
// and stays off the list entirely (artifact-gated, not pack-gated).
func architectureDTO(id int64, slug string, name *string, projectPath string) (architectureProjectDTO, bool) {
	out := filepath.Join(projectPath, "architecture-out")
	fi, err := os.Stat(filepath.Join(out, "architecture-map.html"))
	if err != nil || fi.IsDir() {
		return architectureProjectDTO{}, false
	}
	v := fi.ModTime().UTC().Format(time.RFC3339)
	return architectureProjectDTO{
		ID:      id,
		Slug:    slug,
		Name:    name,
		HasMap:  true,
		BuiltAt: &v,
		MapPath: fmt.Sprintf("/api/projects/%d/architecture/architecture-map.html", id),
	}, true
}
```

- [ ] **Step 4: Run the full package** — `cd tools/swarmery && make test`. Expected: all green (existing serena/graphify feed tests must not regress).
- [ ] **Step 5: Commit**

```bash
git add tools/swarmery/internal/api/tools_dash.go tools/swarmery/internal/api/tools_dash_test.go
git commit -m "feat(swarmery): artifact-gated architecture section in /api/tools feed"
```

## Task 3: React — types, mock, page, nav

**Files:**
- Modify: `tools/swarmery/web/src/api/types.ts`, `web/src/mock/data.ts`, `web/src/App.tsx`, `web/src/main.tsx`
- Create: `tools/swarmery/web/src/pages/Architecture.tsx`

- [ ] **Step 1: Types.** In `types.ts`, next to the existing graphify types (read the file for exact naming style):

```ts
export interface ArchitectureProject {
  id: number;
  slug: string;
  name: string | null;
  hasMap: boolean;
  builtAt: string | null;
  mapPath: string;
}
```

and extend `ToolsResponse` with `architecture: { projects: ArchitectureProject[] }`. Extend the tools mock in `mock/data.ts` with an `architecture` section (one project with a map, matching the shape).

- [ ] **Step 2: Page.** Create `pages/Architecture.tsx` as a structural clone of `Graphify.tsx` (same unmount-guard idiom, single load + ErrorBox retry, no polling — artifacts are static):

```tsx
// Architecture page (/architecture): per-project architecture-map.html served
// through the daemon's jailed static route (architecture-out/). Artifact-gated:
// the feed lists only projects that have a built map, so the page's own empty
// state covers direct navigation. Clone of the Graphify page idioms — single
// load with ErrorBox retry, project selection by id, same-origin iframe.

import { useCallback, useEffect, useRef, useState } from 'react';
import type { ToolsResponse } from '../api/types';
import { fetchTools } from '../api';
import { Card, Empty, ErrorBox, Loading, SectionTitle } from '../components/ui';
import { fmtAgo } from '../lib/format';

export function Architecture(): JSX.Element {
  const [data, setData] = useState<ToolsResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const aliveRef = useRef(true);

  const load = useCallback((): void => {
    fetchTools()
      .then((d) => {
        if (!aliveRef.current) return;
        setData(d);
        setError(null);
      })
      .catch((e: unknown) => {
        if (!aliveRef.current) return;
        setError(e instanceof Error ? e.message : String(e));
      });
  }, []);

  useEffect(() => {
    aliveRef.current = true;
    load();
    return () => {
      aliveRef.current = false;
    };
  }, [load]);

  const projects = data?.architecture.projects ?? [];
  const project = projects.find((p) => p.id === selectedId) ?? projects[0];

  return (
    <div className="min-w-0 px-4 pt-6 pb-10 desk:px-10 desk:pt-[34px] desk:pb-[60px]">
      <SectionTitle>architecture</SectionTitle>
      {error !== null && (
        <div className="mb-2">
          <ErrorBox message={error} onRetry={load} />
        </div>
      )}
      {data === null && error === null ? (
        <Loading label="architecture…" />
      ) : data !== null ? (
        project === undefined ? (
          <Empty>no architecture maps yet — run /architecture-map in a project repo</Empty>
        ) : (
          <>
            <Card>
              <div className="flex flex-wrap items-center gap-3">
                <select
                  value={String(project.id)}
                  onChange={(e) => setSelectedId(Number(e.target.value))}
                  aria-label="architecture project"
                  className="rounded-[9px] border border-line-strong bg-field px-2.5 py-[6px] font-mono text-[12px] text-ink transition-colors outline-none focus:border-ink-dim"
                >
                  {projects.map((p) => (
                    <option key={p.id} value={String(p.id)}>
                      {p.name ?? p.slug}
                    </option>
                  ))}
                </select>
                {project.builtAt !== null && (
                  <span className="font-mono text-[10.5px] text-ink-faint">
                    map built {fmtAgo(project.builtAt)} — commit stamp inside the map header
                  </span>
                )}
              </div>
            </Card>
            <div className="mt-3">
              <iframe
                key={project.id}
                src={project.mapPath}
                title="Architecture map"
                className="h-[calc(100vh-180px)] w-full rounded-xl border border-line bg-surface"
              />
            </div>
          </>
        )
      ) : null}
    </div>
  );
}
```

- [ ] **Step 3: Nav + route.** In `App.tsx`: add `const ARCHITECTURE_NAV: NavItem = { to: '/architecture', glyph: '▦', label: 'Architecture' };` next to `GRAPHIFY_NAV` (line 52); add `const [hasArchitecture, setHasArchitecture] = useState(false);` beside `hasGraphify` (line 153); in the same tools-feed effect set it from `t.architecture.projects.length > 0` (line 161) and reset to `false` in the catch (line 167); spread `...(hasArchitecture ? [ARCHITECTURE_NAV] : [])` next to line 290. In `main.tsx` add `{ path: 'architecture', element: <Architecture /> }` beside the graphify route (line 56).

- [ ] **Step 4: Build gate**

```bash
cd tools/swarmery/web && npm run build
# Expected: tsc --noEmit + vite build both green
cd tools/swarmery && make test
# Expected: green (coverage floor 70% enforced by swarmery-ci)
```

- [ ] **Step 5: Commit**

```bash
git add tools/swarmery/web/src/api/types.ts tools/swarmery/web/src/mock/data.ts tools/swarmery/web/src/pages/Architecture.tsx tools/swarmery/web/src/App.tsx tools/swarmery/web/src/main.tsx
git commit -m "feat(swarmery): Architecture sidebar page serving architecture-map artifacts"
```

## Task 4: E2E smoke + deploy

- [ ] **Step 1:** `cd tools/swarmery && make build && make install` (launchd swap, macOS).
- [ ] **Step 2:** With swarmery's own `architecture-out/` present (Phase 2 Task 5):

```bash
curl -s localhost:7777/api/tools | python3 -m json.tool | grep -A3 architecture
# Expected: swarmery project with hasMap true and mapPath
SWID=$(curl -s localhost:7777/api/tools | python3 -c "import json,sys;print(json.load(sys.stdin)['architecture']['projects'][0]['id'])")
curl -s -o /dev/null -w '%{http_code}\n' "localhost:7777/api/projects/$SWID/architecture/architecture-map.html"   # 200
curl -s -o /dev/null -w '%{http_code}\n' "localhost:7777/api/projects/$SWID/architecture/..%2F.claude%2Fsettings.json"  # 403
```

- [ ] **Step 3:** Open `localhost:7777` — `Architecture` item in sidebar, map renders in iframe, flow selection works inside the iframe.
- [ ] **Step 4:** Push, open PR `feat(swarmery): architecture map dashboard page`; watch `swarmery-ci.yml` (70% coverage gate).

## Copy-paste agent prompt (Tasks 1–3)

```text
Repo: /Volumes/Work/swarmery, branch feat/architecture-map-dashboard (from fresh main).
Read first: tools/swarmery/internal/api/tools_embed.go, tools_embed_test.go (test
harness — mirror its fixtures exactly), tools_dash.go (note the ReadPluginState
nil-continue at ~line 115), tools_dash_test.go, routes.go:147-156,
web/src/pages/Graphify.tsx, web/src/App.tsx (nav gating, lines 52/148-167/290),
web/src/main.tsx:56, web/src/api/types.ts, web/src/mock/data.ts.

Implement per swarmery-workspace/swarmery/workspace/working/2026/07/23/architecture-map/plan/phase-3-dashboard-page.md (code given there; adapt only
test-harness helper names to what tools_embed_test.go actually uses):
1. TDD Task 1: failing TestArchitectureStatic (6 cases listed) → extract
   jailedProjectStatic helper, add architectureStatic + route → green, and
   TestGraphifyStatic must stay green after the refactor. Commit.
2. TDD Task 2: failing tools_dash test (architecture section, artifact-gated,
   including the unreadable-plugin-state project case) → DTO + loop wiring
   BEFORE the plugin-state continue → make test green. Commit.
3. Task 3: types.ts + mock/data.ts + pages/Architecture.tsx + App.tsx nav +
   main.tsx route; cd web && npm run build green. Commit.

Verification to report back: go test output for the api package, make test
summary, npm run build output, the three commit SHAs. Do NOT run make install
or touch the running daemon — deploy is a separate human-gated step.
```

## Acceptance criteria

- [ ] `TestArchitectureStatic`: 200 / default-doc / 403 traversal / 404 / 405 / unknown-project all pass; `TestGraphifyStatic` unregressed after the helper extraction.
- [ ] `/api/tools` exposes `architecture.projects` artifact-gated, including projects with unreadable plugin state.
- [ ] `make test` and `web npm run build` green; CI coverage gate (70%) holds.
- [ ] Live daemon: sidebar item appears only when ≥ 1 project has a map; iframe serves swarmery's own map; traversal curl returns 403.
