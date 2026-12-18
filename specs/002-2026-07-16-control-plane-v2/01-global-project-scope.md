# Global Project Scope Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

**Goal:** Add a GitHub-style global project switcher (persisted scope every page respects), a per-project week-over-week health comparison table, and project pinning + tags across the swarmery control plane.

**Architecture:** The backend gains one migration (`projects.pinned` + `projects.tags`), two endpoints (`GET /api/projects/health`, `PATCH /api/projects/{id}`) and a `?project=<slug|id>` scope predicate on the overview/analytics stats endpoints (mirroring the one `stats/today` already has). The frontend gains a `ScopeContext` provided in the App shell, a shared `ProjectDropdown` component (extracted from Sessions, extended with pinned/tag grouping) rendered in the header, and scope wiring into Overview, Sessions, Analytics, Approvals (client-side, over its existing lazy sessions join) and System.

**Tech Stack:** Go 1.2x (`net/http` ServeMux method routing, `database/sql` + SQLite, table-driven `httptest` tests), React 18 + TypeScript strict + Tailwind v4 + react-router 7. There is **no web unit-test runner** (`web/package.json` has no `test` script) — the frontend gate is `npx tsc --noEmit` (the same check `npm run build` runs) plus the listed manual verifications; TDD red/green applies to every Go task.

**Conventions pinned from the codebase (do not deviate):**
- Go tests run from `/Volumes/Work/swarmery/tools/swarmery` with `go test ./...` (CI parity: `make test` = `go vet ./...` + `go test ./...`).
- `/api/projects*` DTOs are **camelCase**; `/api/stats/*` DTOs are snake_case. The new health endpoint lives under `/api/projects` → camelCase.
- Write endpoints are wrapped in `requireLocalOrigin` (D4 hardening) and registered in `internal/api/routes.go` inside the “core: vertical slice” section.
- Frontend API response types live ONLY in `web/src/api/types.ts`; the client functions in `web/src/api.ts` carry a `MOCK` branch backed by `web/src/mock/data.ts`.
- Work from a fresh branch off `main`: `git checkout main && git pull && git checkout -b feat/global-project-scope`.

---

## File Structure

| File | Action | Responsibility |
|---|---|---|
| `tools/swarmery/internal/store/migrations/0015_project_meta.sql` | Create | `projects.pinned` + `projects.tags` columns |
| `tools/swarmery/internal/store/migrate_test.go` | Modify (append) | 0015 fresh + populated-DB migration test |
| `tools/swarmery/internal/api/handlers.go` | Modify (~L27–44, 171–237) | expose `pinned`/`tags` in `projectDTO` + pinned-first list order |
| `tools/swarmery/internal/api/projects_test.go` | Modify (append) | pinned-first / tags list test |
| `tools/swarmery/internal/api/project_meta.go` | Create | `PATCH /api/projects/{id}` handler (pinned?, tags?) |
| `tools/swarmery/internal/api/project_meta_test.go` | Create | table-driven PATCH tests + origin fence test |
| `tools/swarmery/internal/api/project_health.go` | Create | `GET /api/projects/health` aggregate handler |
| `tools/swarmery/internal/api/project_health_test.go` | Create | seeded health-endpoint tests (relative timestamps) |
| `tools/swarmery/internal/api/routes.go` | Modify (~L11–24) | register PATCH + health routes |
| `tools/swarmery/internal/api/overview.go` | Modify (L63–201) | `?project=` scope on `/api/stats/overview` |
| `tools/swarmery/internal/api/analytics.go` | Modify (many sites) | `?project=` scope on timeseries/breakdown/matrix |
| `tools/swarmery/internal/api/scope_test.go` | Create | scope-param tests over the existing `analyticsServer` fixture |
| `tools/swarmery/web/src/api/types.ts` | Modify (~L68–82 + append) | `Project.pinned/tags`, `ProjectHealth`, `ProjectMeta(Patch)` |
| `tools/swarmery/web/src/api.ts` | Modify (~L48–58, 156–208 + append) | `patchProject`, `fetchProjectsHealth`, `project` param on overview + analytics fetchers |
| `tools/swarmery/web/src/mock/data.ts` | Modify (~L47–110, ~L1099+) | `pinned/tags` on mock projects + `mockApi.projectsHealth` |
| `tools/swarmery/web/src/lib/scope.tsx` | Create | `ScopeProvider` / `useScope` (localStorage + `?scope=` URL param) |
| `tools/swarmery/web/src/components/ProjectDropdown.tsx` | Create | shared headless project dropdown, extracted from Sessions, + tag grouping |
| `tools/swarmery/web/src/App.tsx` | Modify (~L12–19, 46, 111–146) | wrap in `ScopeProvider`, render the header `ScopeSwitcher` |
| `tools/swarmery/web/src/pages/Sessions.tsx` | Modify (L10–17, 65–209, 238–260) | delete local dropdown, import shared one, seed filter from scope |
| `tools/swarmery/web/src/pages/System.tsx` | Modify (~L55, 386, 453–455) | rename local `?scope=` param → `?level=`; seed project filter from scope |
| `tools/swarmery/web/src/pages/Overview.tsx` | Modify (~L532–575) | scope-aware `fetchSessions` / `fetchStatsOverview` |
| `tools/swarmery/web/src/pages/Analytics.tsx` | Modify (~L589–656) | scope-aware range for all three fetchers |
| `tools/swarmery/web/src/pages/Approvals.tsx` | Modify (~L388–452) | client-side scope filter over the lazy sessions join |
| `tools/swarmery/web/src/pages/Projects.tsx` | Modify (whole screen) | health table, pin toggle, tag chips + tag filter |
| `tools/swarmery/web/src/components/ProjectActions.tsx` | Modify (~L46–145) | inline tag editor (`tags` button + popover) |

---

## Design decisions (deviations & clarifications)

1. **`?scope=` collision on /system** — the System page already uses `?scope=global|project` for *component* scope. The global switcher owns `?scope=` per the spec, so System’s local param is renamed to `?level=` (contained edit in `System.tsx`).
2. **Migration is `0015` as specified** even though the tree currently tops out at `0011` — the runner (`store.Migrate`) sorts by filename and records versions independently, so the 0012–0014 gap is harmless (reserved for in-flight branches).
3. **Approvals respect scope client-side** — the page already lazily fetches sessions for attribution; a request whose session is unknown stays visible (safety: a pending approval must never be silently hidden). The App-shell approvals badge stays **unscoped** for the same reason.
4. **`?scope=` is written to the URL when the selection changes** and read (URL wins over localStorage) on first load. It is not force-appended to every subsequent navigation — localStorage carries persistence between pages.
5. **Clearing a page-local filter while a global scope is set** falls back to the global scope; to see everything, clear the global switcher. This is the “local filters initialize from the global scope” contract.
6. **Health windows are rolling**: cost “this week” = `[now−7d, now)`, “prev week” = `[now−14d, now−7d)`, error rate & avg duration over `[now−7d, now)`.

---

### Task 1: Migration 0015 — `projects.pinned` + `projects.tags`

**Files:**
- Create: `tools/swarmery/internal/store/migrations/0015_project_meta.sql`
- Modify: `tools/swarmery/internal/store/migrate_test.go` (append after `TestMigrate0008OnPopulatedDB`, ~L241)

- [x] Write the failing migration test — append to `internal/store/migrate_test.go`:

```go
// TestMigrate0015ProjectMeta verifies 0015 applies on a database populated
// under the 0011 schema: projects gains pinned/tags with safe defaults, and
// the runner stays idempotent.
func TestMigrate0015ProjectMeta(t *testing.T) {
	db := openRaw(t)
	migrateUpTo(t, db, 11)

	// Pre-0015 sanity: the meta columns must not exist yet.
	if cols := columnSet(t, db, "projects"); cols["pinned"] || cols["tags"] {
		t.Fatal("projects.pinned/tags exist before 0015 — migrateUpTo applied too much")
	}
	if _, err := db.Exec(`INSERT INTO projects (path, slug, first_seen) VALUES ('/tmp/p', 'p', '2026-07-16T00:00:00Z')`); err != nil {
		t.Fatalf("insert project: %v", err)
	}

	if err := Migrate(db); err != nil {
		t.Fatalf("migrate populated db: %v", err)
	}
	mustHaveColumns(t, db, "projects", "pinned", "tags")

	// Existing rows are backfilled with the defaults (unpinned, empty array).
	var pinned int
	var tags string
	if err := db.QueryRow(`SELECT pinned, tags FROM projects WHERE slug = 'p'`).Scan(&pinned, &tags); err != nil {
		t.Fatalf("read migrated project: %v", err)
	}
	if pinned != 0 || tags != "[]" {
		t.Errorf("backfill: want (0, []), got (%d, %s)", pinned, tags)
	}

	// Idempotency: a second Migrate run is a no-op.
	if err := Migrate(db); err != nil {
		t.Fatalf("re-run migrate: %v", err)
	}
}
```

- [x] Run it and watch it fail:

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/store/ -run TestMigrate0015 -v
```

Expected failure: `table projects: missing column pinned` (and `tags`) from `mustHaveColumns`.

- [x] Create `internal/store/migrations/0015_project_meta.sql`:

```sql
-- 0015: project meta — dashboard pinning + free-form tags.
-- pinned=1 floats a project to the top of the projects list and the global
-- scope switcher; tags is a JSON array of lowercase strings ('["billing"]')
-- written via PATCH /api/projects/{id}. Both are dashboard-only metadata —
-- ingest never touches them, so they survive rescans. Additive with defaults;
-- existing rows are unaffected. (0012–0014 are reserved by in-flight branches;
-- the migration runner tolerates version gaps.)
ALTER TABLE projects ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0;
ALTER TABLE projects ADD COLUMN tags   TEXT    NOT NULL DEFAULT '[]';
```

- [x] Run again — expected pass:

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/store/ -run TestMigrate0015 -v
```

- [x] Full store package still green: `cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/store/`
- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/internal/store/migrations/0015_project_meta.sql tools/swarmery/internal/store/migrate_test.go
git commit -m "feat(swarmery): migration 0015 — projects.pinned + projects.tags"
```

---

### Task 2: Expose `pinned`/`tags` in the projects list, pinned first

**Files:**
- Modify: `tools/swarmery/internal/api/handlers.go` (projectDTO ~L27–44, `projectSelect` ~L171–181, `scanProject` ~L185–207, `listProjects` ORDER BY ~L216–217)
- Modify: `tools/swarmery/internal/api/projects_test.go` (append)

- [x] Write the failing test — append to `internal/api/projects_test.go`:

```go
func TestListProjectsPinnedFirstWithTags(t *testing.T) {
	srv, db := projectsTestServer(t)
	// Project 2 has the OLDER last_activity but is pinned + tagged — it must lead.
	execSQL(t, db, `UPDATE projects SET pinned = 1, tags = '["billing","infra"]' WHERE id = 2`)

	list := getProjectsList(t, srv.URL+"/api/projects")
	if len(list) != 2 {
		t.Fatalf("list len = %d, want 2", len(list))
	}
	if list[0].ID != 2 {
		t.Errorf("first project = %d, want pinned project 2", list[0].ID)
	}
	if !list[0].Pinned {
		t.Error("project 2 should report pinned=true")
	}
	if len(list[0].Tags) != 2 || list[0].Tags[0] != "billing" || list[0].Tags[1] != "infra" {
		t.Errorf("project 2 tags = %v, want [billing infra]", list[0].Tags)
	}
	// Untagged projects must serialize tags as [], never null.
	if list[1].Tags == nil {
		t.Error("untagged project must have tags = [], not null")
	}
	if list[1].Pinned {
		t.Error("project 1 should report pinned=false")
	}
}
```

- [x] Run it and watch it fail (compile error — `projectDTO` has no `Pinned`/`Tags`):

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run TestListProjectsPinnedFirstWithTags -v
```

- [x] Implement in `internal/api/handlers.go`. Add two fields to `projectDTO` right after `Archived bool` (~L34):

```go
	Archived     bool    `json:"archived"`
	// Dashboard meta (migration 0015): pinned floats the project to the top of
	// the list and the global scope switcher; tags is the decoded JSON array —
	// [] when untagged, never null.
	Pinned bool     `json:"pinned"`
	Tags   []string `json:"tags"`
```

Extend `projectSelect` (~L171) — the SELECT line gains the two columns:

```go
const projectSelect = `
	SELECT p.id, p.path, p.slug, p.name, p.first_seen, p.last_activity, p.archived,
	       p.pinned, p.tags,
	       COUNT(DISTINCT s.id) AS sessions,
	       SUM(CASE WHEN t.id IS NOT NULL
	                THEN COALESCE(t.tokens_in, 0) + COALESCE(t.tokens_out, 0) END) AS tokens,
	       SUM(t.cost_usd) AS cost_usd
	FROM projects p
	LEFT JOIN sessions s ON s.project_id = p.id
	LEFT JOIN turns t ON t.session_id = s.id
	{{WHERE}}
	GROUP BY p.id`
```

Extend `scanProject` (~L185) — scan and decode the new columns:

```go
func scanProject(rows *sql.Rows, roots []string) (projectDTO, error) {
	var p projectDTO
	var archived, pinned int
	var tagsRaw string
	var tokens sql.NullInt64
	var cost sql.NullFloat64
	if err := rows.Scan(&p.ID, &p.Path, &p.Slug, &p.Name, &p.FirstSeen,
		&p.LastActivity, &archived, &pinned, &tagsRaw, &p.Sessions, &tokens, &cost); err != nil {
		return p, err
	}
	p.Archived = archived != 0
	p.Pinned = pinned != 0
	// tags is trusted JSON (only PATCH writes it) but a corrupt row must not
	// break the list — degrade to [].
	p.Tags = []string{}
	if err := json.Unmarshal([]byte(tagsRaw), &p.Tags); err != nil || p.Tags == nil {
		p.Tags = []string{}
	}
	if tokens.Valid {
		p.Tokens = &tokens.Int64
	}
	if cost.Valid {
		p.CostUSD = &cost.Float64
	}
	// A single project's unreadable settings must not fail the list — PluginState
	// already collapses those cases to (nil, nil).
	if st, err := projectscan.ReadPluginState(p.Path, roots); err == nil {
		p.Plugin = st
	}
	return p, nil
}
```

(`encoding/json` is already imported in handlers.go.) Change the `listProjects` ORDER BY (~L216):

```go
	query := strings.Replace(projectSelect, "{{WHERE}}", where, 1) +
		" ORDER BY p.pinned DESC, p.last_activity DESC"
```

- [x] Run again — expected pass:

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run TestListProjects -v
```

- [x] Whole api package still green (scanProject is shared with `getProject`): `go test ./internal/api/`
- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/internal/api/handlers.go tools/swarmery/internal/api/projects_test.go
git commit -m "feat(swarmery): expose project pinned+tags, pinned-first list order"
```

---

### Task 3: `PATCH /api/projects/{id}` — pinned + tags writes

**Files:**
- Create: `tools/swarmery/internal/api/project_meta.go`
- Create: `tools/swarmery/internal/api/project_meta_test.go`
- Modify: `tools/swarmery/internal/api/routes.go` (core section, after L15)

- [x] Write the failing table-driven test — create `internal/api/project_meta_test.go`:

```go
package api

// PATCH /api/projects/{id} tests. Uses projectsTestServer (projects_test.go):
// project 1 (managed), project 2 (telemetry-only), project 3 (archived) —
// and the doJSON helper from system_write_test.go.

import (
	"net/http"
	"reflect"
	"testing"
)

func TestPatchProjectMeta(t *testing.T) {
	cases := []struct {
		name       string
		id         string
		body       any
		wantStatus int
		wantPinned any     // nil = don't assert
		wantTags   []any   // nil = don't assert
	}{
		{"pin only", "1", map[string]any{"pinned": true}, http.StatusOK, true, nil},
		{"tags normalize + dedupe", "1", map[string]any{"tags": []string{" Billing ", "infra", "billing"}}, http.StatusOK, nil, []any{"billing", "infra"}},
		{"both fields", "2", map[string]any{"pinned": true, "tags": []string{"iot"}}, http.StatusOK, true, []any{"iot"}},
		{"clear tags", "1", map[string]any{"tags": []string{}}, http.StatusOK, nil, []any{}},
		{"archived project is still editable", "3", map[string]any{"pinned": true}, http.StatusOK, true, nil},
		{"empty patch", "1", map[string]any{}, http.StatusBadRequest, nil, nil},
		{"blank tag", "1", map[string]any{"tags": []string{"  "}}, http.StatusBadRequest, nil, nil},
		{"bad id", "not-a-number", map[string]any{"pinned": true}, http.StatusBadRequest, nil, nil},
		{"unknown id", "9999", map[string]any{"pinned": true}, http.StatusNotFound, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := projectsTestServer(t)
			out := doJSON(t, http.MethodPatch, srv.URL+"/api/projects/"+tc.id, tc.body, tc.wantStatus)
			if tc.wantStatus != http.StatusOK {
				return
			}
			if tc.wantPinned != nil && out["pinned"] != tc.wantPinned {
				t.Errorf("pinned = %v, want %v", out["pinned"], tc.wantPinned)
			}
			if tc.wantTags != nil && !reflect.DeepEqual(out["tags"], tc.wantTags) {
				t.Errorf("tags = %v, want %v", out["tags"], tc.wantTags)
			}
		})
	}
}

// The write must persist and reorder the list (pinned first — Task 2 order).
func TestPatchProjectMetaPersistsToList(t *testing.T) {
	srv, _ := projectsTestServer(t)
	doJSON(t, http.MethodPatch, srv.URL+"/api/projects/2",
		map[string]any{"pinned": true, "tags": []string{"iot"}}, http.StatusOK)

	list := getProjectsList(t, srv.URL+"/api/projects")
	if len(list) == 0 || list[0].ID != 2 || !list[0].Pinned {
		t.Fatalf("pinned project 2 should lead the list, got %+v", list)
	}
	if len(list[0].Tags) != 1 || list[0].Tags[0] != "iot" {
		t.Errorf("tags = %v, want [iot]", list[0].Tags)
	}
}

// D4: a foreign browser Origin must be rejected before the DB write.
func TestPatchProjectRejectsForeignOrigin(t *testing.T) {
	srv, _ := projectsTestServer(t)
	req, err := http.NewRequest(http.MethodPatch, srv.URL+"/api/projects/1", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://evil.example.com")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin PATCH = %d, want 403", resp.StatusCode)
	}
	list := getProjectsList(t, srv.URL+"/api/projects")
	for _, p := range list {
		if p.ID == 1 && p.Pinned {
			t.Error("rejected cross-origin request must not have pinned project 1")
		}
	}
}
```

- [x] Run it and watch it fail (compile: `h.patchProject` undefined / 405 on the route):

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run TestPatchProject -v
```

- [x] Create `internal/api/project_meta.go`:

```go
package api

// Project meta writes (migration 0015): PATCH /api/projects/{id} updates the
// dashboard-only fields — pinned (bool) and tags (array of strings). Both
// fields are optional; an omitted field keeps its value, an empty patch is a
// 400. Tags are normalized (trim, lowercase, first-win dedupe) with advisory
// caps so a hostile PATCH cannot bloat the row. Archived projects stay
// editable (the meta survives a restore). Same D4 origin hardening as the
// other write endpoints. Replies with the updated meta so the client can
// reconcile without a refetch.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

const (
	maxProjectTags   = 12
	maxProjectTagLen = 32
)

type projectMetaPatch struct {
	Pinned *bool     `json:"pinned"`
	Tags   *[]string `json:"tags"`
}

type projectMetaDTO struct {
	Pinned bool     `json:"pinned"`
	Tags   []string `json:"tags"`
}

// normalizeTags trims, lowercases, de-duplicates (first win) and validates.
// The second return is a non-empty client error message on rejection.
func normalizeTags(in []string) ([]string, string) {
	if len(in) > maxProjectTags {
		return nil, "too many tags (max 12)"
	}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" {
			return nil, "empty tag"
		}
		if len(tag) > maxProjectTagLen {
			return nil, "tag too long (max 32 chars)"
		}
		if seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out, ""
}

// patchProject handles PATCH /api/projects/{id} — body {pinned?, tags?}.
func (h *Handler) patchProject(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project id"}`, http.StatusBadRequest)
		return
	}
	var patch projectMetaPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		http.Error(w, `{"error":"invalid JSON body"}`, http.StatusBadRequest)
		return
	}
	if patch.Pinned == nil && patch.Tags == nil {
		http.Error(w, `{"error":"nothing to update — provide pinned and/or tags"}`, http.StatusBadRequest)
		return
	}

	sets := []string{}
	args := []any{}
	if patch.Pinned != nil {
		flag := 0
		if *patch.Pinned {
			flag = 1
		}
		sets = append(sets, "pinned = ?")
		args = append(args, flag)
	}
	if patch.Tags != nil {
		tags, msg := normalizeTags(*patch.Tags)
		if msg != "" {
			http.Error(w, `{"error":"`+msg+`"}`, http.StatusBadRequest)
			return
		}
		encoded, err := json.Marshal(tags)
		if err != nil {
			writeErr(w, err)
			return
		}
		sets = append(sets, "tags = ?")
		args = append(args, string(encoded))
	}
	args = append(args, id)

	res, err := h.DB.Exec(`UPDATE projects SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		writeErr(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	// Echo the stored state back (not the patch) so the reply is the truth.
	out := projectMetaDTO{Tags: []string{}}
	var pinned int
	var tagsRaw string
	if err := h.DB.QueryRow(`SELECT pinned, tags FROM projects WHERE id = ?`, id).
		Scan(&pinned, &tagsRaw); err != nil {
		writeErr(w, err)
		return
	}
	out.Pinned = pinned != 0
	if err := json.Unmarshal([]byte(tagsRaw), &out.Tags); err != nil || out.Tags == nil {
		out.Tags = []string{}
	}
	writeJSON(w, out, nil)
}
```

- [x] Register the route in `internal/api/routes.go`, in the core section right after the restore line (L15):

```go
	mux.HandleFunc("POST /api/projects/{id}/restore", requireLocalOrigin(h.restoreProject))
	// dashboard meta (migration 0015): pin/unpin + tags — {pinned?, tags?}.
	mux.HandleFunc("PATCH /api/projects/{id}", requireLocalOrigin(h.patchProject))
```

- [x] Run again — expected pass:

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run TestPatchProject -v
```

- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/internal/api/project_meta.go tools/swarmery/internal/api/project_meta_test.go tools/swarmery/internal/api/routes.go
git commit -m "feat(swarmery): PATCH /api/projects/{id} — pinned + tags"
```

---

### Task 4: `GET /api/projects/health` — week-over-week comparison rows

**Files:**
- Create: `tools/swarmery/internal/api/project_health.go`
- Create: `tools/swarmery/internal/api/project_health_test.go`
- Modify: `tools/swarmery/internal/api/routes.go` (core section)

Note on routing: Go 1.22 ServeMux prefers the literal `GET /api/projects/health` over the wildcard `GET /api/projects/{id}` — no conflict.

- [x] Write the failing test — create `internal/api/project_health_test.go`:

```go
package api

// GET /api/projects/health tests. The fixture uses RELATIVE timestamps
// (time.Now-based) because the endpoint's windows are rolling 7/14-day spans.

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// healthTestServer seeds:
//   - alpha (id 1): this week — one 30-minute session with a $1.50 turn and
//     3 tool_calls (1 error); prev week — one session with a $3.00 turn.
//   - zed (id 2): archived — must not appear.
//   - quiet (id 3): no activity in either window — all health fields null.
func healthTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "health.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	now := time.Now().UTC()
	ts := func(ago time.Duration) string { return now.Add(-ago).Format(time.RFC3339) }
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}

	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen, last_activity, archived) VALUES
		(1, '/tmp/alpha', 'alpha', 'Alpha', ?, ?, 0),
		(2, '/tmp/zed',   'zed',   'Zed',   ?, ?, 1),
		(3, '/tmp/quiet', 'quiet', 'Quiet', ?, ?, 0)`,
		ts(20*24*time.Hour), ts(2*time.Hour),
		ts(20*24*time.Hour), ts(3*time.Hour),
		ts(30*24*time.Hour), ts(20*24*time.Hour))

	// This week: 30-minute session (started 24h ago, ended 23.5h ago).
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, ended_at, source) VALUES
		(10, 1, 'u-a-1', 'completed', ?, ?, 'jsonl')`,
		ts(24*time.Hour), ts(24*time.Hour-30*time.Minute))
	mustExec(`INSERT INTO turns (session_id, seq, role, started_at, message_id, cost_usd) VALUES
		(10, 1, 'assistant', ?, 'm1', 1.5)`, ts(24*time.Hour))
	for i, status := range []string{"ok", "ok", "error"} {
		mustExec(`INSERT INTO events (session_id, ts, type, tool_name, status, dedup_key) VALUES
			(10, ?, 'tool_call', 'Bash', ?, ?)`, ts(24*time.Hour), status, fmt.Sprintf("e-a-%d", i))
	}

	// Previous week: one session, one $3.00 turn (10 days ago).
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, ended_at, source) VALUES
		(11, 1, 'u-a-2', 'completed', ?, ?, 'jsonl')`,
		ts(10*24*time.Hour), ts(10*24*time.Hour-time.Hour))
	mustExec(`INSERT INTO turns (session_id, seq, role, started_at, message_id, cost_usd) VALUES
		(11, 1, 'assistant', ?, 'm2', 3.0)`, ts(10*24*time.Hour))

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestProjectsHealth(t *testing.T) {
	srv := healthTestServer(t)

	var rows []projectHealthDTO
	getJSON(t, srv.URL+"/api/projects/health", &rows)

	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2 (archived zed excluded)", len(rows))
	}
	byslug := map[string]projectHealthDTO{}
	for _, r := range rows {
		byslug[r.Slug] = r
	}

	alpha := byslug["alpha"]
	if alpha.CostWeekUSD == nil || *alpha.CostWeekUSD < 1.499 || *alpha.CostWeekUSD > 1.501 {
		t.Errorf("alpha costWeekUsd = %v, want ~1.50", alpha.CostWeekUSD)
	}
	if alpha.CostPrevWeekUSD == nil || *alpha.CostPrevWeekUSD < 2.999 || *alpha.CostPrevWeekUSD > 3.001 {
		t.Errorf("alpha costPrevWeekUsd = %v, want ~3.00", alpha.CostPrevWeekUSD)
	}
	if alpha.ErrorRate == nil || *alpha.ErrorRate < 0.333 || *alpha.ErrorRate > 0.334 {
		t.Errorf("alpha errorRate = %v, want ~0.333 (1 of 3 tool_calls)", alpha.ErrorRate)
	}
	// One ended session this week: 30 minutes = 1_800_000 ms (±2s slack).
	if alpha.AvgSessionMs == nil || *alpha.AvgSessionMs < 1_798_000 || *alpha.AvgSessionMs > 1_802_000 {
		t.Errorf("alpha avgSessionMs = %v, want ~1800000", alpha.AvgSessionMs)
	}
	if alpha.LastActivity == nil {
		t.Error("alpha lastActivity = nil, want set")
	}
	if alpha.Tags == nil {
		t.Error("alpha tags must be [], not null")
	}

	quiet := byslug["quiet"]
	if quiet.CostWeekUSD != nil || quiet.CostPrevWeekUSD != nil ||
		quiet.ErrorRate != nil || quiet.AvgSessionMs != nil {
		t.Errorf("quiet health fields = %+v, want all null (no activity)", quiet)
	}
}

// keep the compiler honest about the unused import when the fixture shrinks
var _ = sql.ErrNoRows
```

- [x] Run it and watch it fail (compile: `projectHealthDTO` / route undefined):

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run TestProjectsHealth -v
```

- [x] Create `internal/api/project_health.go`:

```go
package api

// Projects health (multi-project UX): GET /api/projects/health — one row per
// non-archived project comparing week-over-week cost, the 7-day tool error
// rate, the 7-day average session duration, and last activity. Camel-case
// JSON like the other /api/projects surfaces. Rolling windows: "week" is
// [now-7d, now), "prev week" is [now-14d, now-7d), both rendered in the same
// zone-suffix-free UTC bound format as dayBounds (stats.go) so they compare
// lexicographically against the stored ISO timestamps. All aggregates are
// single grouped passes merged in Go — no per-project queries (no N+1).

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

type projectHealthDTO struct {
	ID     int64    `json:"id"`
	Slug   string   `json:"slug"`
	Name   *string  `json:"name"`
	Pinned bool     `json:"pinned"`
	Tags   []string `json:"tags"`
	// Σ turns.cost_usd per rolling week; null when the window has no priced
	// turn (honesty rule — never a lying zero).
	CostWeekUSD     *float64 `json:"costWeekUsd"`
	CostPrevWeekUSD *float64 `json:"costPrevWeekUsd"`
	// error tool_calls / total tool_calls over the last 7 days; null when the
	// window has no tool_call events at all.
	ErrorRate *float64 `json:"errorRate"`
	// Mean wall-clock duration (ms) of sessions started in the last 7 days
	// that have ended; null when none ended yet.
	AvgSessionMs *int64  `json:"avgSessionMs"`
	LastActivity *string `json:"lastActivity"`
}

// healthBoundFmt mirrors dayBounds' zone-suffix-free UTC bound form.
const healthBoundFmt = "2006-01-02T15:04:05"

// projectsHealth handles GET /api/projects/health.
func (h *Handler) projectsHealth(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	weekStart := now.AddDate(0, 0, -7).Format(healthBoundFmt)
	prevStart := now.AddDate(0, 0, -14).Format(healthBoundFmt)
	end := now.Format(healthBoundFmt)

	// Base rows: every non-archived project, pinned first (list parity).
	rows, err := h.DB.Query(`
		SELECT id, slug, name, pinned, tags, last_activity
		FROM projects WHERE archived = 0
		ORDER BY pinned DESC, last_activity DESC`)
	if err != nil {
		writeErr(w, err)
		return
	}
	out := []projectHealthDTO{}
	index := map[int64]int{}
	for rows.Next() {
		var p projectHealthDTO
		var pinned int
		var tagsRaw string
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &pinned, &tagsRaw, &p.LastActivity); err != nil {
			rows.Close()
			writeErr(w, err)
			return
		}
		p.Pinned = pinned != 0
		p.Tags = []string{}
		if err := json.Unmarshal([]byte(tagsRaw), &p.Tags); err != nil || p.Tags == nil {
			p.Tags = []string{}
		}
		index[p.ID] = len(out)
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		writeErr(w, err)
		return
	}

	// Cost per project, BOTH windows in one grouped pass. COUNT(cost_usd)
	// counts priced turns only — null (not 0) when nothing in a window is priced.
	rows, err = h.DB.Query(`
		SELECT s.project_id,
		       SUM(CASE WHEN t.started_at >= ? THEN t.cost_usd END),
		       COUNT(CASE WHEN t.started_at >= ? THEN t.cost_usd END),
		       SUM(CASE WHEN t.started_at < ? THEN t.cost_usd END),
		       COUNT(CASE WHEN t.started_at < ? THEN t.cost_usd END)
		FROM turns t
		JOIN sessions s ON s.id = t.session_id
		WHERE t.started_at >= ? AND t.started_at < ?
		GROUP BY s.project_id`,
		weekStart, weekStart, weekStart, weekStart, prevStart, end)
	if err != nil {
		writeErr(w, err)
		return
	}
	for rows.Next() {
		var pid, pricedWeek, pricedPrev int64
		var costWeek, costPrev sql.NullFloat64
		if err := rows.Scan(&pid, &costWeek, &pricedWeek, &costPrev, &pricedPrev); err != nil {
			rows.Close()
			writeErr(w, err)
			return
		}
		i, ok := index[pid]
		if !ok {
			continue // archived project — not in the response
		}
		if pricedWeek > 0 && costWeek.Valid {
			v := costWeek.Float64
			out[i].CostWeekUSD = &v
		}
		if pricedPrev > 0 && costPrev.Valid {
			v := costPrev.Float64
			out[i].CostPrevWeekUSD = &v
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		writeErr(w, err)
		return
	}

	// Error rate: error tool_calls / total tool_calls, last 7 days.
	rows, err = h.DB.Query(`
		SELECT s.project_id,
		       COUNT(*),
		       SUM(CASE WHEN e.status = 'error' THEN 1 ELSE 0 END)
		FROM events e
		JOIN sessions s ON s.id = e.session_id
		WHERE e.type = 'tool_call' AND e.ts >= ? AND e.ts < ?
		GROUP BY s.project_id`, weekStart, end)
	if err != nil {
		writeErr(w, err)
		return
	}
	for rows.Next() {
		var pid, total, errored int64
		if err := rows.Scan(&pid, &total, &errored); err != nil {
			rows.Close()
			writeErr(w, err)
			return
		}
		if i, ok := index[pid]; ok && total > 0 {
			rate := float64(errored) / float64(total)
			out[i].ErrorRate = &rate
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		writeErr(w, err)
		return
	}

	// Avg session duration: sessions STARTED in the window that have ended.
	rows, err = h.DB.Query(`
		SELECT s.project_id,
		       CAST(AVG((julianday(s.ended_at) - julianday(s.started_at)) * 86400000.0) AS INTEGER)
		FROM sessions s
		WHERE s.ended_at IS NOT NULL AND s.started_at >= ? AND s.started_at < ?
		GROUP BY s.project_id`, weekStart, end)
	if err != nil {
		writeErr(w, err)
		return
	}
	for rows.Next() {
		var pid int64
		var avgMs sql.NullInt64
		if err := rows.Scan(&pid, &avgMs); err != nil {
			rows.Close()
			writeErr(w, err)
			return
		}
		if i, ok := index[pid]; ok && avgMs.Valid {
			v := avgMs.Int64
			out[i].AvgSessionMs = &v
		}
	}
	rows.Close()
	writeJSON(w, out, rows.Err())
}
```

- [x] Register the route in `internal/api/routes.go`, ABOVE the `{id}` wildcard lines for readability (core section, after L11):

```go
	mux.HandleFunc("GET /api/projects", h.listProjects)
	// week-over-week health rows (cost/error-rate/duration) — literal segment,
	// so it wins over the {id} wildcard below.
	mux.HandleFunc("GET /api/projects/health", h.projectsHealth)
	mux.HandleFunc("GET /api/projects/{id}", h.getProject)
```

- [x] Run again — expected pass:

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run TestProjectsHealth -v
```

- [x] Remove the `var _ = sql.ErrNoRows` line from the test if `database/sql` is otherwise unused there (it is unused — delete both the import and the line; re-run to confirm green).
- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/internal/api/project_health.go tools/swarmery/internal/api/project_health_test.go tools/swarmery/internal/api/routes.go
git commit -m "feat(swarmery): GET /api/projects/health — week-over-week project health"
```

---

### Task 5: `?project=` scope on overview + analytics endpoints

**Files:**
- Modify: `tools/swarmery/internal/api/overview.go` (statsOverview, L63–201)
- Modify: `tools/swarmery/internal/api/analytics.go` (new helper + statsTimeseries L160–304, statsBreakdown L320–345, breakdownTurns L349–395, breakdownRuns L399–463, agentTurnTotals L475–508, breakdownAgent L513–563, statsMatrix L591–720)
- Create: `tools/swarmery/internal/api/scope_test.go`

`/api/stats/today` already supports `?project=<slug|id>` (stats.go L176–181) — this task extends the same predicate to the remaining stats endpoints. All their queries already `JOIN projects p`.

- [x] Write the failing tests — create `internal/api/scope_test.go`:

```go
package api

// ?project=<slug|id> scope tests for /api/stats/overview and the analytics
// endpoints, over the existing analyticsServer fixture (analytics_test.go):
// alpha ('-work-alpha', id 1) has today's priced turns + events; beta
// ('-work-beta', id 2) has an unpriced day3 turn and day3/day20 events.

import "testing"

func TestStatsOverviewProjectScope(t *testing.T) {
	srv := analyticsServer(t)

	var o statsOverviewDTO
	getJSON(t, srv.URL+"/api/stats/overview?project=-work-alpha", &o)
	if o.Sessions != 2 {
		t.Errorf("alpha sessions today = %d, want 2", o.Sessions)
	}
	if o.TokensIn != 110 || o.TokensOut != 55 {
		t.Errorf("alpha tokens = %d/%d, want 110/55", o.TokensIn, o.TokensOut)
	}
	if len(o.Projects) != 1 || o.Projects[0].Slug != "-work-alpha" {
		t.Errorf("projects = %+v, want alpha only", o.Projects)
	}

	getJSON(t, srv.URL+"/api/stats/overview?project=-work-beta", &o)
	if o.Sessions != 0 || o.TokensIn != 0 {
		t.Errorf("beta today = %d sessions / %d tokens_in, want 0/0", o.Sessions, o.TokensIn)
	}
}

func TestAnalyticsProjectScope(t *testing.T) {
	srv := analyticsServer(t)

	t.Run("timeseries cost scoped to beta is empty", func(t *testing.T) {
		var ts timeseriesDTO
		getJSON(t, srv.URL+"/api/stats/timeseries?metric=cost&group=project&project=-work-beta", &ts)
		if len(ts.Series) != 0 {
			t.Errorf("series = %+v, want none (beta has no priced turns)", ts.Series)
		}
	})

	t.Run("timeseries tokens scoped to alpha excludes beta", func(t *testing.T) {
		var ts timeseriesDTO
		getJSON(t, srv.URL+"/api/stats/timeseries?metric=tokens&group=project&project=-work-alpha", &ts)
		if len(ts.Series) != 1 || ts.Series[0].Key != "-work-alpha" {
			t.Fatalf("series = %+v, want alpha only", ts.Series)
		}
		if ts.Series[0].Total != 165 {
			t.Errorf("alpha tokens = %v, want 165", ts.Series[0].Total)
		}
	})

	t.Run("scope accepts the numeric project id too", func(t *testing.T) {
		var ts timeseriesDTO
		getJSON(t, srv.URL+"/api/stats/timeseries?metric=tokens&group=project&project=1", &ts)
		if len(ts.Series) != 1 || ts.Series[0].Key != "-work-alpha" {
			t.Fatalf("series = %+v, want alpha only (scoped by id)", ts.Series)
		}
	})

	t.Run("breakdown by agent scoped to alpha drops beta runs", func(t *testing.T) {
		var rows []breakdownRow
		getJSON(t, srv.URL+"/api/stats/breakdown?by=agent&project=-work-alpha", &rows)
		byKey := map[string]breakdownRow{}
		for _, r := range rows {
			byKey[r.Key] = r
		}
		// Unscoped tech-lead has 3 runs (2 alpha today + 1 beta day3); scoped → 2.
		if tl := byKey["tech-lead"]; tl.Runs == nil || *tl.Runs != 2 {
			t.Errorf("tech-lead = %+v, want runs 2", tl)
		}
	})

	t.Run("matrix scoped to alpha has no beta column", func(t *testing.T) {
		var m matrixDTO
		getJSON(t, srv.URL+"/api/stats/matrix?rows=agent&cols=project&project=-work-alpha", &m)
		for _, c := range m.Cols {
			if c.Key == "-work-beta" {
				t.Errorf("cols = %+v, must not contain beta", m.Cols)
			}
		}
	})
}
```

- [x] Run and watch it fail (the scope param is ignored — beta timeseries still returns alpha data etc.):

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestStatsOverviewProjectScope|TestAnalyticsProjectScope' -v
```

Expected failures: `alpha sessions today = 2, want 2` passes but `beta today = 2 sessions … want 0/0`, `series = […], want none` etc.

- [x] Implement `analytics.go`. Add the shared helper right after `agentKey` (~L116):

```go
// scopeFilter resolves ?project=<slug|id> into a SQL predicate appended to an
// analytics query (every one of them joins projects p) — the same match rule
// as /api/sessions and /api/stats/today. Empty when unscoped.
func scopeFilter(r *http.Request) (string, []any) {
	project := r.URL.Query().Get("project")
	if project == "" {
		return "", nil
	}
	return ` AND (p.slug = ? OR CAST(p.id AS TEXT) = ?)`, []any{project, project}
}
```

In `statsTimeseries` (~L160), after `parseRange` succeeds add `pf, pargs := scopeFilter(r)` and thread it into both branches:

```go
	dr, err := parseRange(r)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}
	pf, pargs := scopeFilter(r)
```

runs branch (~L191):

```go
		rows, err := h.DB.Query(
			`SELECT e.ts, `+rk.nameExpr+` AS n
			   FROM events e
			   JOIN sessions s ON s.id = e.session_id
			   JOIN projects p ON p.id = s.project_id
			  WHERE e.type = ? AND `+rk.nameExpr+` IS NOT NULL
			    AND e.ts >= ? AND e.ts < ? AND p.archived = 0`+pf,
			append([]any{rk.typ, dr.start, dr.end}, pargs...)...)
```

turns branch (~L228):

```go
		rows, err := h.DB.Query(`
			SELECT t.started_at, p.slug, p.name,
			       COALESCE(t.model, s.model, 'unknown') AS model,
			       t.agent_name,
			       t.tokens_in, t.tokens_out, t.cost_usd
			  FROM turns t
			  JOIN sessions s ON s.id = t.session_id
			  JOIN projects p ON p.id = s.project_id
			 WHERE t.started_at >= ? AND t.started_at < ? AND p.archived = 0`+pf,
			append([]any{dr.start, dr.end}, pargs...)...)
```

In `statsBreakdown` (~L320), compute the filter once and thread it through — change the switch to:

```go
	pf, pargs := scopeFilter(r)
	var out []breakdownRow
	switch by {
	case "project", "model":
		out, err = h.breakdownTurns(by, dr, pf, pargs)
	case "agent":
		out, err = h.breakdownAgent(dr, pf, pargs)
	case "skill":
		out, err = h.breakdownRuns("skill", dr, pf, pargs)
	default:
		http.Error(w, `{"error":"invalid by, want project|model|agent|skill"}`, http.StatusBadRequest)
		return
	}
```

Update the four helper signatures and their queries the same way:

```go
func (h *Handler) breakdownTurns(by string, dr dateRange, pf string, pargs []any) ([]breakdownRow, error) {
	// …unchanged until the query…
	rows, err := h.DB.Query(`
		SELECT `+keyExpr+` AS k, p.name,
		       COALESCE(SUM(t.cost_usd), 0)   AS cost,
		       COUNT(t.cost_usd)              AS priced,
		       COALESCE(SUM(t.tokens_in), 0)  AS tin,
		       COALESCE(SUM(t.tokens_out), 0) AS tout,
		       COUNT(DISTINCT t.session_id)   AS sess
		  FROM turns t
		  JOIN sessions s ON s.id = t.session_id
		  JOIN projects p ON p.id = s.project_id
		 WHERE t.started_at >= ? AND t.started_at < ? AND p.archived = 0`+pf+`
		 GROUP BY k
		 ORDER BY cost DESC, k`, append([]any{dr.start, dr.end}, pargs...)...)
```

```go
func (h *Handler) breakdownRuns(by string, dr dateRange, pf string, pargs []any) ([]breakdownRow, error) {
	rk := runKind[by]
	rows, err := h.DB.Query(
		`SELECT `+rk.nameExpr+` AS n, e.ts, e.session_id
		   FROM events e
		   JOIN sessions s ON s.id = e.session_id
		   JOIN projects p ON p.id = s.project_id
		  WHERE e.type = ? AND `+rk.nameExpr+` IS NOT NULL
		    AND e.ts >= ? AND e.ts < ? AND p.archived = 0`+pf,
		append([]any{rk.typ, dr.start, dr.end}, pargs...)...)
```

```go
func (h *Handler) agentTurnTotals(dr dateRange, pf string, pargs []any) (map[string]*agentTot, error) {
	rows, err := h.DB.Query(`
		SELECT t.agent_name, t.tokens_in, t.tokens_out, t.cost_usd
		  FROM turns t
		  JOIN sessions s ON s.id = t.session_id
		  JOIN projects p ON p.id = s.project_id
		 WHERE t.started_at >= ? AND t.started_at < ? AND p.archived = 0`+pf,
		append([]any{dr.start, dr.end}, pargs...)...)
```

```go
func (h *Handler) breakdownAgent(dr dateRange, pf string, pargs []any) ([]breakdownRow, error) {
	rows, err := h.breakdownRuns("agent", dr, pf, pargs)
	// …unchanged…
	totals, err := h.agentTurnTotals(dr, pf, pargs)
```

In `statsMatrix` (~L591), after `parseRange` add `pf, pargs := scopeFilter(r)` and update both queries:

```go
		rows, err := h.DB.Query(
			`SELECT `+rk.nameExpr+` AS n, p.slug, p.name
			   FROM events e
			   JOIN sessions s ON s.id = e.session_id
			   JOIN projects p ON p.id = s.project_id
			  WHERE e.type = ? AND `+rk.nameExpr+` IS NOT NULL
			    AND e.ts >= ? AND e.ts < ? AND p.archived = 0`+pf,
			append([]any{rk.typ, dr.start, dr.end}, pargs...)...)
```

```go
		rows, err := h.DB.Query(`
			SELECT t.agent_name, p.slug, p.name, t.cost_usd
			  FROM turns t
			  JOIN sessions s ON s.id = t.session_id
			  JOIN projects p ON p.id = s.project_id
			 WHERE t.cost_usd IS NOT NULL AND t.started_at >= ? AND t.started_at < ? AND p.archived = 0`+pf,
			append([]any{dr.start, dr.end}, pargs...)...)
```

- [x] Implement `overview.go` `statsOverview` (L63–201). After resolving `start, end` (L75) add the same predicate `stats/today` uses, then thread it through every aggregate:

```go
	start, end := dayBounds(dayStart)

	// Global project scope (?project=<slug|id>) — same match rule as
	// /api/stats/today and /api/sessions.
	projFilter := ""
	projArgs := []any{}
	if project := r.URL.Query().Get("project"); project != "" {
		projFilter = ` AND (p.slug = ? OR CAST(p.id AS TEXT) = ?)`
		projArgs = []any{project, project}
	}

	agg, err := h.windowAggregates(start, end, projFilter, projArgs)
```

…and the remaining call sites inside the function:

```go
	// "active" is a now-property, meaningful only for the current day.
	if dayStart.Equal(todayStart) {
		if o.Active, err = h.activeSessions(projFilter, projArgs); err != nil {
			writeErr(w, err)
			return
		}
	}

	// series loop:
		da, err := h.windowAggregates(ds, de, projFilter, projArgs)
```

…and the three grouped list queries append the filter BEFORE their GROUP BY, with the extra args:

```go
	// errors_by_project: that day, descending, max 8.
	rows, err := h.DB.Query(`
		SELECT p.slug, p.name, COUNT(*) AS n
		FROM events e
		JOIN sessions s ON s.id = e.session_id
		JOIN projects p ON p.id = s.project_id
		WHERE e.status = 'error' AND e.ts >= ? AND e.ts < ? AND p.archived = 0`+projFilter+`
		GROUP BY p.id ORDER BY n DESC, p.slug LIMIT 8`,
		append([]any{start, end}, projArgs...)...)
```

```go
	// cost_by_model: that day, descending, priced turns only.
	rows, err = h.DB.Query(`
		SELECT COALESCE(t.model, 'unknown') AS mdl, SUM(t.cost_usd) AS c
		FROM turns t
		JOIN sessions s ON s.id = t.session_id
		JOIN projects p ON p.id = s.project_id
		WHERE t.cost_usd IS NOT NULL AND t.started_at >= ? AND t.started_at < ? AND p.archived = 0`+projFilter+`
		GROUP BY mdl ORDER BY c DESC, mdl`,
		append([]any{start, end}, projArgs...)...)
```

```go
	// projects: sessions started that day, descending.
	rows, err = h.DB.Query(`
		SELECT p.slug, p.name, COUNT(*) AS n
		FROM sessions s
		JOIN projects p ON p.id = s.project_id
		WHERE s.started_at >= ? AND s.started_at < ? AND p.archived = 0`+projFilter+`
		GROUP BY p.id ORDER BY n DESC, p.slug`,
		append([]any{start, end}, projArgs...)...)
```

- [x] Run again — expected pass, plus the whole package (the untouched analytics tests pin the unscoped behaviour):

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -v -run 'TestStatsOverviewProjectScope|TestAnalyticsProjectScope'
cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test ./...
```

- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/internal/api/overview.go tools/swarmery/internal/api/analytics.go tools/swarmery/internal/api/scope_test.go
git commit -m "feat(swarmery): project scope param on overview + analytics stats endpoints"
```

---

### Task 6: Frontend contract + API client (types, fetchers, mock)

**Files:**
- Modify: `tools/swarmery/web/src/api/types.ts` (`Project` ~L68–82; append health/meta types after `OnboardConfig`)
- Modify: `tools/swarmery/web/src/api.ts` (imports L5–28; `fetchStatsOverview` L156–159; `AnalyticsRange`+`rangeQuery` L169–179; append `patchProject`/`fetchProjectsHealth` after `restoreProject` L77)
- Modify: `tools/swarmery/web/src/mock/data.ts` (mock projects L47–110; `mockApi` L1099+)

The red/green gate here is the type-checker: extending `Project` first makes `mock/data.ts` fail to compile until the mock rows carry the new fields.

- [x] Extend `Project` in `web/src/api/types.ts` (after `costUsd` ~L79):

```ts
export interface Project {
  id: number;
  path: string;
  slug: string;
  name: string | null;
  firstSeen: string;
  lastActivity: string | null;
  archived: boolean;
  sessions: number;
  /** Lifetime token/cost totals across the project's sessions; null when unpriced. */
  tokens: number | null;
  costUsd: number | null;
  /** Dashboard meta (migration 0015): pinned floats the project in lists. */
  pinned: boolean;
  /** Decoded projects.tags JSON array — [] when untagged, never null. */
  tags: string[];
  /** Null for telemetry-only projects (no readable .claude/settings.json). */
  plugin: PluginState | null;
}
```

- [x] Run the type-check and watch it FAIL (mock rows lack `pinned`/`tags`):

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
```

Expected: `Property 'pinned' is missing in type '{ id: number; … }'` errors pointing at `src/mock/data.ts` mockProjects entries.

- [x] Append the new contracts to `web/src/api/types.ts` (after `OnboardConfig`, end of file):

```ts
// --- Multi-project UX: global scope + health + pin/tags ----------------------

/** Go: projectHealthDTO — one row of GET /api/projects/health (camelCase). */
export interface ProjectHealth {
  id: number;
  slug: string;
  name: string | null;
  pinned: boolean;
  tags: string[];
  /** Σ turn cost over the rolling last 7 days; null when no priced turn. */
  costWeekUsd: number | null;
  /** Σ turn cost over days 8–14 back; null when no priced turn. */
  costPrevWeekUsd: number | null;
  /** error tool_calls / total tool_calls over 7d; null with no tool calls. */
  errorRate: number | null;
  /** Mean duration (ms) of sessions started in the last 7d that ended; null with none. */
  avgSessionMs: number | null;
  lastActivity: string | null;
}

/** GET /api/projects/health */
export type ProjectsHealthResponse = ProjectHealth[];

/** PATCH /api/projects/{id} body — both optional, at least one required. */
export interface ProjectMetaPatch {
  pinned?: boolean;
  tags?: string[];
}

/** Go: projectMetaDTO — PATCH /api/projects/{id} 200 body (the stored state). */
export interface ProjectMeta {
  pinned: boolean;
  tags: string[];
}
```

- [x] Update `web/src/mock/data.ts`: add `pinned` / `tags` to each of the four `mockProjects` entries (after `archived: false`). Make the fixture exercise the new UI:

```ts
    // entry 1 (orders-api):
    pinned: true,
    tags: ['backend', 'billing'],
    // entry 2 (example-app):
    pinned: false,
    tags: ['frontend'],
    // entry 3 (swarmery):
    pinned: false,
    tags: [],
    // entry 4 (docs-site):
    pinned: false,
    tags: ['frontend'],
```

Then add the health mock to `mockApi` (after the `project(id)` method), importing the type at the top of the file (`ProjectHealth` joins the existing type-import list from `'../api/types'`):

```ts
  async projectsHealth(): Promise<ProjectHealth[]> {
    await delay(130);
    return mockProjects
      .filter((p) => !p.archived)
      .map((p, i) => ({
        id: p.id,
        slug: p.slug,
        name: p.name,
        pinned: p.pinned,
        tags: p.tags,
        costWeekUsd: p.costUsd !== null ? Number((p.costUsd / 4).toFixed(2)) : null,
        costPrevWeekUsd: p.costUsd !== null ? Number((p.costUsd / 5).toFixed(2)) : null,
        errorRate: i % 2 === 0 ? 0.042 : null,
        avgSessionMs: 22 * 60_000 + i * 5 * 60_000,
        lastActivity: p.lastActivity,
      }));
  },
```

- [x] Update `web/src/api.ts`. Add `ProjectHealth`-related names to the type-import block (L5–28): `ProjectMeta`, `ProjectMetaPatch`, `ProjectsHealthResponse`. Append after `restoreProject` (~L77):

```ts
/** GET /api/projects/health — per-project week-over-week health rows. */
export function fetchProjectsHealth(): Promise<ProjectsHealthResponse> {
  if (MOCK) return mockApi.projectsHealth();
  return get('/api/projects/health');
}

/** PATCH /api/projects/{id} — update pinned / tags (dashboard-only meta). */
export async function patchProject(id: number, patch: ProjectMetaPatch): Promise<ProjectMeta> {
  if (MOCK) return { pinned: patch.pinned ?? false, tags: patch.tags ?? [] };
  const res = await fetch(`/api/projects/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(patch),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? `update failed: ${String(res.status)}`);
  }
  return (await res.json()) as ProjectMeta;
}
```

Replace `fetchStatsOverview` (L156–159) with the scope-aware form:

```ts
/** Day-scoped overview stats + trailing series (parity contract). */
export function fetchStatsOverview(day: string, project?: string): Promise<StatsOverview> {
  if (MOCK) return mockApi.statsOverview(day);
  const qs = new URLSearchParams({ day });
  if (project !== undefined) qs.set('project', project);
  return get(`/api/stats/overview?${qs.toString()}`);
}
```

Extend `AnalyticsRange` + `rangeQuery` (L169–179):

```ts
/** Optional local-day range; the server defaults to the last 14 days. */
export interface AnalyticsRange {
  from?: string;
  to?: string;
  /** Global project scope — slug or id (server matches either). */
  project?: string;
}

function rangeQuery(range: AnalyticsRange, extra: Record<string, string>): string {
  const qs = new URLSearchParams(extra);
  if (range.from !== undefined) qs.set('from', range.from);
  if (range.to !== undefined) qs.set('to', range.to);
  if (range.project !== undefined) qs.set('project', range.project);
  return qs.toString();
}
```

- [x] Run again — expected pass:

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
```

- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/api/types.ts tools/swarmery/web/src/api.ts tools/swarmery/web/src/mock/data.ts
git commit -m "feat(swarmery): web contract + client for project health, meta patch, stats scope"
```

---

### Task 7: ScopeContext, shared ProjectDropdown, header switcher

**Files:**
- Create: `tools/swarmery/web/src/lib/scope.tsx`
- Create: `tools/swarmery/web/src/components/ProjectDropdown.tsx`
- Modify: `tools/swarmery/web/src/App.tsx` (imports L12–19; wrap the shell; header L114–146)
- Modify: `tools/swarmery/web/src/pages/Sessions.tsx` (delete the local dropdown L65–209; imports L10–19; screen state L238–260)
- Modify: `tools/swarmery/web/src/pages/System.tsx` (L386, L453–455 — free the `?scope=` name)

- [x] Create `web/src/lib/scope.tsx`:

```tsx
// Global project scope (ScopeContext): one selected project slug (or null =
// all projects) shared by every page as its DEFAULT project filter — the
// GitHub-org-switcher pattern. The selection persists in localStorage and is
// reflected as ?scope=<slug> on the URL when it changes; on first load a URL
// param wins over the stored value so deep links work. NOTE: /system's
// component-scope query param was renamed to ?level= so the global ?scope=
// owns the name everywhere.

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { useSearchParams } from 'react-router-dom';

const STORAGE_KEY = 'swarmery.scope';

interface ScopeValue {
  /** Selected project slug, or null = all projects. */
  scope: string | null;
  setScope: (slug: string | null) => void;
}

const ScopeContext = createContext<ScopeValue>({ scope: null, setScope: () => undefined });

function storedScope(): string | null {
  try {
    const v = window.localStorage.getItem(STORAGE_KEY);
    return v !== null && v !== '' ? v : null;
  } catch {
    return null; // storage disabled (private mode) → session-only scope
  }
}

export function ScopeProvider({ children }: { children: ReactNode }): JSX.Element {
  const [searchParams, setSearchParams] = useSearchParams();
  // URL wins over localStorage on first load (?scope= deep links).
  const [scope, setScopeState] = useState<string | null>(
    () => searchParams.get('scope') ?? storedScope(),
  );

  const setScope = useCallback(
    (slug: string | null): void => {
      setScopeState(slug);
      try {
        if (slug === null) window.localStorage.removeItem(STORAGE_KEY);
        else window.localStorage.setItem(STORAGE_KEY, slug);
      } catch {
        // storage disabled — the in-memory scope still applies this session
      }
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          if (slug === null) next.delete('scope');
          else next.set('scope', slug);
          return next;
        },
        { replace: true },
      );
    },
    [setSearchParams],
  );

  // Back/forward navigation that changes ?scope= re-syncs the context.
  const urlScope = searchParams.get('scope');
  useEffect(() => {
    if (urlScope !== null && urlScope !== scope) setScopeState(urlScope);
  }, [urlScope, scope]);

  const value = useMemo(() => ({ scope, setScope }), [scope, setScope]);
  return <ScopeContext.Provider value={value}>{children}</ScopeContext.Provider>;
}

export function useScope(): ScopeValue {
  return useContext(ScopeContext);
}
```

- [x] Create `web/src/components/ProjectDropdown.tsx` — the headless dropdown extracted VERBATIM from `Sessions.tsx` L65–209, plus optional pinned/tag grouping for the global switcher:

```tsx
// Shared headless project dropdown ("● all projects ▾") — extracted from the
// Sessions filter so the global header scope switcher renders the exact same
// control. Optional grouping (groupByTag) renders pinned projects first, then
// one group per tag (a project appears under each of its tags), then the
// untagged rest — the layout the global switcher uses.

import { useEffect, useRef, useState } from 'react';
import type { Project } from '../api/types';
import { projectColor } from '../lib/colors';
import { projectLabel } from '../lib/format';

interface ProjectGroup {
  /** Group eyebrow; null = no header (flat list). */
  label: string | null;
  projects: Project[];
}

/** Pinned first, then per-tag groups (alphabetical), then the untagged rest. */
function groupProjects(projects: Project[]): ProjectGroup[] {
  const pinned = projects.filter((p) => p.pinned);
  const rest = projects.filter((p) => !p.pinned);
  const tags = [...new Set(rest.flatMap((p) => p.tags))].sort();
  const groups: ProjectGroup[] = [];
  if (pinned.length > 0) groups.push({ label: 'pinned', projects: pinned });
  for (const tag of tags) {
    groups.push({ label: tag, projects: rest.filter((p) => p.tags.includes(tag)) });
  }
  const untagged = rest.filter((p) => p.tags.length === 0);
  if (untagged.length > 0) {
    groups.push({ label: groups.length > 0 ? 'other' : null, projects: untagged });
  }
  return groups;
}

export function ProjectDropdown({
  projects,
  value,
  onChange,
  allLabel = 'all projects',
  groupByTag = false,
}: {
  projects: Project[];
  /** Selected project slug, or null = all projects. */
  value: string | null;
  onChange: (slug: string | null) => void;
  /** Trigger/menu label of the null option ("all projects" / "All projects"). */
  allLabel?: string;
  /** Group the menu by pinned/tags (global scope switcher). */
  groupByTag?: boolean;
}): JSX.Element {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  // Escape closes (restoring focus to the trigger); outside click closes.
  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (e: MouseEvent): void => {
      if (rootRef.current !== null && !rootRef.current.contains(e.target as Node)) setOpen(false);
    };
    const onKeyDown = (e: KeyboardEvent): void => {
      if (e.key === 'Escape') {
        setOpen(false);
        buttonRef.current?.focus();
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  const focusOption = (delta: 1 | -1): void => {
    const options = menuRef.current?.querySelectorAll<HTMLButtonElement>('[role="option"]');
    if (options === undefined || options.length === 0) return;
    const list = Array.from(options);
    const idx = list.indexOf(document.activeElement as HTMLButtonElement);
    const next = list[(idx + delta + list.length) % list.length];
    next?.focus();
  };

  const select = (slug: string | null): void => {
    onChange(slug);
    setOpen(false);
    buttonRef.current?.focus();
  };

  const selected = value !== null ? (projects.find((p) => p.slug === value) ?? null) : null;
  // Deep-linked slug not in /api/projects yet — show the raw slug, keep the filter.
  const label =
    value === null ? allLabel : selected !== null ? projectLabel(selected.name, selected.slug) : value;
  const groups = groupByTag ? groupProjects(projects) : [{ label: null, projects }];

  return (
    <div ref={rootRef} className="relative shrink-0">
      <button
        ref={buttonRef}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label="filter by project"
        onClick={() => setOpen((v) => !v)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown' && open) {
            e.preventDefault();
            focusOption(1);
          }
        }}
        className="flex max-w-[200px] items-center gap-1.5 rounded-full border border-line-strong px-[11px] py-[5px] font-mono text-[10.5px] whitespace-nowrap text-ink-dim transition-colors hover:text-ink aria-expanded:border-[#4a4e58] aria-expanded:bg-surface2 aria-expanded:text-ink"
      >
        <span className="truncate" style={value !== null ? { color: projectColor(value) } : undefined}>
          {label}
        </span>
        <span aria-hidden="true" className="text-[9px] text-ink-faint">
          ▾
        </span>
      </button>
      {open && (
        <div
          ref={menuRef}
          role="listbox"
          aria-label="project"
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
              e.preventDefault();
              focusOption(e.key === 'ArrowDown' ? 1 : -1);
            }
          }}
          className="absolute top-full left-0 z-20 mt-1.5 max-h-[60vh] min-w-[210px] overflow-y-auto rounded-[11px] border border-line-strong bg-field shadow-[0_16px_34px_rgba(0,0,0,0.5)]"
        >
          <DropdownOption
            selected={value === null}
            label={allLabel}
            onSelect={() => select(null)}
          />
          {groups.map((g, gi) => (
            <div key={g.label ?? `group-${String(gi)}`}>
              {g.label !== null && (
                <div className="border-t border-line px-3 pt-2 pb-1 font-mono text-[9.5px] tracking-[0.14em] text-ink-faint uppercase">
                  {g.label}
                </div>
              )}
              {g.projects.map((p) => (
                <DropdownOption
                  key={`${g.label ?? ''}:${String(p.id)}`}
                  selected={value === p.slug}
                  label={projectLabel(p.name, p.slug)}
                  labelColor={projectColor(p.slug)}
                  onSelect={() => select(p.slug)}
                />
              ))}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function DropdownOption({
  selected,
  label,
  labelColor,
  onSelect,
}: {
  selected: boolean;
  label: string;
  /** Color the option label (project rows); omit for "all projects". */
  labelColor?: string;
  onSelect: () => void;
}): JSX.Element {
  return (
    <button
      type="button"
      role="option"
      aria-selected={selected}
      onClick={onSelect}
      className={`flex w-full items-center gap-2 px-3 py-2 text-left font-mono text-[11px] transition-colors hover:bg-surface2 ${
        selected ? 'bg-surface2 text-ink' : 'text-ink-3'
      }`}
    >
      <span
        className="min-w-0 flex-1 truncate"
        style={labelColor !== undefined ? { color: labelColor } : undefined}
      >
        {label}
      </span>
      {selected && <span aria-hidden="true">✓</span>}
    </button>
  );
}
```

The only intentional differences from the Sessions original: the `allLabel`/`groupByTag` props, the group rendering, and `max-h-[60vh] overflow-y-auto` on the menu (the header switcher can list many projects).

- [x] Slim down `web/src/pages/Sessions.tsx`: DELETE the local `ProjectDropdown` and `DropdownOption` functions (L65–209 incl. the `/* ----- project dropdown ----- */` banner), remove now-unused imports (`useRef` from react; `projectColor` from `../lib/colors`; `projectLabel` from `../lib/format`), and import the shared component:

```tsx
import { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import type { Project, Session, SessionStatus, WSMessage } from '../api/types';
import { fetchProjects, fetchSessions } from '../api';
import { liveActionText } from '../lib/payload';
import { useScope } from '../lib/scope';
import { applySessionMessage, useLiveUpdates } from '../lib/ws';
import { ProjectDropdown } from '../components/ProjectDropdown';
import { SessionCard } from '../components/SessionCard';
import { Empty, ErrorBox, GroupHeader, Loading } from '../components/ui';
```

Seed the filter from the global scope (replace L239–243):

```tsx
export function Sessions(): JSX.Element {
  // Deep-linkable project filter (?project=<slug> — Overview rail rows) wins
  // over the global scope on first render; scope changes re-seed it after.
  const [searchParams] = useSearchParams();
  const { scope } = useScope();
  const [projects, setProjects] = useState<Project[]>([]);
  const [project, setProject] = useState<string | null>(searchParams.get('project') ?? scope);
  // The header switcher re-seeds the local filter (spec: local filters still
  // work, but initialize from — and follow — the global scope).
  useEffect(() => {
    setProject(scope);
  }, [scope]);
```

(The rest of the screen is unchanged — `<ProjectDropdown projects={projects} value={project} onChange={setProject} />` at L355 now resolves to the shared import.)

- [x] Free the `?scope=` name in `web/src/pages/System.tsx`: L386 becomes

```tsx
  const scope = parseScope(searchParams.get('level'));
```

and `onScope` (L453–455) becomes

```tsx
  const onScope = (next: 'global' | 'project' | null): void => {
    patchParams({ level: next, item: null });
  };
```

(Only the URL key changes; the `parseScope` values `global|project` and all component props stay as they are.)

- [x] Wire the provider + switcher into `web/src/App.tsx`. Add imports:

```tsx
import type { Project, WSMessage } from './api/types';
import { fetchApprovals, fetchDocs, fetchProjects, fetchStatsOverview, MOCK } from './api';
import { NewProjectButton } from './components/NewProjectButton';
import { ProjectDropdown } from './components/ProjectDropdown';
import { isoDay } from './lib/format';
import { useHealth, shortVersion } from './lib/health';
import { ScopeProvider, useScope } from './lib/scope';
import { useLiveUpdates } from './lib/ws';
```

Rename the current `export function App…` to `function AppShell…` (same body) and add:

```tsx
/** Global project scope switcher (header) — GitHub-org-switcher pattern. */
function ScopeSwitcher(): JSX.Element {
  const { scope, setScope } = useScope();
  const [projects, setProjects] = useState<Project[]>([]);
  useEffect(() => {
    fetchProjects()
      .then(setProjects)
      .catch(() => setProjects([])); // degrades to "All projects"
  }, []);
  return (
    <ProjectDropdown
      projects={projects}
      value={scope}
      onChange={setScope}
      allLabel="All projects"
      groupByTag
    />
  );
}

export function App(): JSX.Element {
  return (
    <ScopeProvider>
      <AppShell />
    </ScopeProvider>
  );
}
```

Render the switcher in the header (inside `AppShell`), right after the breadcrumb span (L118–122) so it sits left of the `NewProjectButton`:

```tsx
        {crumb !== '' && (
          <span className="hidden font-mono text-[10.5px] tracking-[0.1em] text-ink-faint uppercase sm:inline">
            {crumb}
          </span>
        )}
        <ScopeSwitcher />
```

Note: the approvals nav badge and sessions-today badge in `AppShell` stay **unscoped** by design (decision 3).

- [x] Type-check and build:

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit && npm run build
```

Expected pass. If `tsc` flags unused imports in `Sessions.tsx`, remove exactly those.

- [x] Manual verification (`cd /Volumes/Work/swarmery/tools/swarmery && make dev`, open http://localhost:5173):
  - the header shows an “All projects ▾” pill; picking a project adds `?scope=<slug>` to the URL and survives a reload (localStorage);
  - /sessions initializes its project filter from the scope; changing the local dropdown still works;
  - /system component scope now uses `?level=` and still filters.
- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/lib/scope.tsx tools/swarmery/web/src/components/ProjectDropdown.tsx tools/swarmery/web/src/App.tsx tools/swarmery/web/src/pages/Sessions.tsx tools/swarmery/web/src/pages/System.tsx
git commit -m "feat(swarmery): global project scope — context, header switcher, shared dropdown"
```

---

### Task 8: Wire the scope into Overview, Analytics, Approvals, System

**Files:**
- Modify: `tools/swarmery/web/src/pages/Overview.tsx` (~L532–575)
- Modify: `tools/swarmery/web/src/pages/Analytics.tsx` (~L589–656)
- Modify: `tools/swarmery/web/src/pages/Approvals.tsx` (~L388–452)
- Modify: `tools/swarmery/web/src/pages/System.tsx` (~L387)

- [x] **Overview** — add the import `import { useScope } from '../lib/scope';` and make the two loaders scope-aware (replace L532–565):

```tsx
export function Overview(): JSX.Element {
  const day = isoDay();
  const { scope } = useScope();
  const [sessions, setSessions] = useState<Session[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [stats, setStats] = useState<StatsOverview | null>(null);
  const [prevStats, setPrevStats] = useState<StatsOverview | null>(null);
  const [statsError, setStatsError] = useState(false);
  const [approvals, setApprovals] = useState<PermissionRequest[] | null>(null);

  const loadSessions = useCallback((): void => {
    fetchSessions(scope !== null ? { project: scope } : {})
      .then((list) => {
        setSessions(list);
        setError(null);
      })
      .catch((e: unknown) => setError(String(e)));
  }, [scope]);

  const loadApprovals = useCallback((): void => {
    // Deliberately unscoped: a pending approval must never be invisible.
    fetchApprovals('pending')
      .then(setApprovals)
      .catch(() => setApprovals(null)); // approvals API absent → rail card hidden
  }, []);

  const loadStats = useCallback((): void => {
    fetchStatsOverview(day, scope ?? undefined)
      .then((s) => {
        setStats(s);
        setStatsError(false);
        const prevIdx = s.series.findIndex((p) => p.day === s.day) - 1;
        setPrevStats(prevIdx >= 0 ? { ...s, errors: s.series[prevIdx]?.errors ?? 0 } : null);
      })
      .catch(() => setStatsError(true));
  }, [day, scope]);
```

(`useEffect(loadSessions, [loadSessions])` etc. at L567–569 already re-run when the callbacks change — no further edits.)

- [x] **Analytics** — add `import { useScope } from '../lib/scope';` and make the shared range carry the scope. In the `Analytics` screen (L589+), add after the `to` state (L595):

```tsx
  const { scope } = useScope();
```

Replace `load` (L625–637) and the matrix effect (L641–645):

```tsx
  const load = useCallback((): void => {
    const range = { from, to, ...(scope !== null ? { project: scope } : {}) };
    setError(null);
    fetchTimeseries(metric, pivot, range)
      .then((r) => {
        setSeries(r);
        setHidden(new Set());
      })
      .catch((e: unknown) => setError(String(e)));
    fetchBreakdown(pivot, range)
      .then(setBreakdown)
      .catch(() => setBreakdown(null));
  }, [metric, pivot, from, to, scope]);

  useEffect(load, [load]);

  useEffect(() => {
    const range = { from, to, ...(scope !== null ? { project: scope } : {}) };
    fetchMatrix(matrixRows, effMatrixMetric, range)
      .then(setMatrix)
      .catch(() => setMatrix(null));
  }, [matrixRows, effMatrixMetric, from, to, scope]);
```

- [x] **Approvals** — client-side scope filter over the existing lazy sessions join. Add `import { useScope } from '../lib/scope';`, then inside `Approvals()` (after L393):

```tsx
  const { scope } = useScope();

  // Global scope, applied client-side over the lazy sessions join. A request
  // whose session is not resolvable stays VISIBLE (safety: a pending approval
  // must never be silently hidden by a stale scope).
  const inScope = useCallback(
    (r: PermissionRequest): boolean => {
      if (scope === null) return true;
      const s = sessions?.find((x) => x.id === r.sessionId);
      return s === undefined || s.projectSlug === scope;
    },
    [scope, sessions],
  );
```

and thread it into the two derived lists (L426–434):

```tsx
  const pending = (requests ?? [])
    .filter((r) => r.status === 'pending')
    .filter(inScope)
    .sort((a, b) => a.requestedAt.localeCompare(b.requestedAt)); // oldest (most urgent) first
  const history = (requests ?? [])
    .filter((r) => r.status !== 'pending')
    .filter(inScope)
    .sort((a, b) =>
      (b.resolvedAt ?? b.requestedAt).localeCompare(a.resolvedAt ?? a.requestedAt),
    )
    .slice(0, HISTORY_LIMIT); // newest first
```

- [x] **System** — seed the project filter from the global scope. Add `import { useScope } from '../lib/scope';` and change L387:

```tsx
  const { scope: globalScope } = useScope();
  // Explicit ?project= (local filter) wins; otherwise the global scope seeds
  // it. Clearing the local filter falls back to the global scope — clear the
  // header switcher to see everything.
  const project = searchParams.get('project') ?? globalScope;
```

- [x] Type-check + build:

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit && npm run build
```

- [x] Manual verification (`make dev`): pick a scope in the header → Command deck hero counts, spine and stats shrink to that project; Analytics chart/breakdown/cross-tab shrink; Approvals hides other projects’ resolved history but keeps unattributable pending cards; System lists filter to the project.
- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/pages/Overview.tsx tools/swarmery/web/src/pages/Analytics.tsx tools/swarmery/web/src/pages/Approvals.tsx tools/swarmery/web/src/pages/System.tsx
git commit -m "feat(swarmery): respect global project scope on overview/analytics/approvals/system"
```

---

### Task 9: Projects page — health table, pin toggle, tag filter

**Files:**
- Modify: `tools/swarmery/web/src/pages/Projects.tsx` (whole screen; current file is 132 lines)

- [x] Replace `web/src/pages/Projects.tsx` with the extended screen (the `Metric` and `ProjectRow` bones are kept; new: `PinToggle`, tag chips on rows, `TagFilter`, `HealthTable`):

```tsx
// Projects list (sidebar "Projects"): every project the daemon knows about,
// flagged managed (swarmery plugin enabled in its .claude/settings.json) vs
// telemetry-only, with lifetime session/token/cost totals. Pinned projects
// come first (server order) with a pin toggle per row; tag chips are editable
// via ProjectActions and filterable via the chip row. Below the list, a
// week-over-week health comparison table (GET /api/projects/health). Each row
// links to the project detail (/projects/:id); row actions (archive / restore
// / detach / tags) live in the shared ProjectActions control.

import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import type { Project, ProjectHealth } from '../api/types';
import { fetchProjects, fetchProjectsHealth, patchProject } from '../api';
import { fmtAgo, fmtCost, fmtTokens } from '../lib/format';
import { ProjectName } from '../components/ProjectName';
import { PluginBadge, ProjectActions } from '../components/ProjectActions';
import { Card, Empty, ErrorBox, Loading, SectionTitle } from '../components/ui';

function Metric({ label, value }: { label: string; value: string }): JSX.Element {
  return (
    <span className="whitespace-nowrap">
      <span className="text-ink-2">{value}</span>
      <span className="text-ink-faint"> {label}</span>
    </span>
  );
}

/* ----- pin toggle (PATCH /api/projects/{id} {pinned}) ----- */

function PinToggle({ project, onChanged }: { project: Project; onChanged: () => void }): JSX.Element {
  const [busy, setBusy] = useState(false);
  return (
    <button
      type="button"
      disabled={busy}
      aria-pressed={project.pinned}
      aria-label={project.pinned ? `unpin ${project.slug}` : `pin ${project.slug}`}
      title={project.pinned ? 'unpin' : 'pin to top'}
      onClick={() => {
        setBusy(true);
        patchProject(project.id, { pinned: !project.pinned })
          .then(onChanged)
          .catch(() => undefined) // transient failure — the list reload is the truth
          .finally(() => setBusy(false));
      }}
      className={`font-mono text-[13px] leading-none transition-colors disabled:opacity-40 ${
        project.pinned ? 'text-brand' : 'text-ink-faint hover:text-ink'
      }`}
    >
      {project.pinned ? '◆' : '◇'}
    </button>
  );
}

/* ----- one project row ----- */

function ProjectRow({ project, onChanged }: { project: Project; onChanged: () => void }): JSX.Element {
  const packs = project.plugin?.packs ?? [];
  return (
    <Card>
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5">
        <PinToggle project={project} onChanged={onChanged} />
        <Link to={`/projects/${String(project.id)}`} className="group flex items-center gap-2">
          <ProjectName
            name={project.name}
            slug={project.slug}
            className="font-display text-[14px] font-semibold group-hover:underline"
          />
        </Link>
        <PluginBadge project={project} />
        {packs.map((pack) => (
          <span
            key={pack}
            className="rounded-full border border-brand/40 bg-brand/10 px-2 py-0.5 font-mono text-[10px] whitespace-nowrap text-brand"
          >
            {pack}
          </span>
        ))}
        {project.tags.map((tag) => (
          <span
            key={tag}
            className="rounded-full border border-line-strong px-2 py-0.5 font-mono text-[10px] whitespace-nowrap text-ink-dim"
          >
            #{tag}
          </span>
        ))}
        {project.archived && (
          <span className="rounded-full border border-line px-2 py-0.5 font-mono text-[10px] whitespace-nowrap text-ink-faint">
            archived
          </span>
        )}

        <div className="ml-auto">
          <ProjectActions project={project} onChanged={onChanged} />
        </div>
      </div>

      <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11px] text-ink-dim">
        <Metric label="sessions" value={String(project.sessions)} />
        <Metric label="tokens" value={project.tokens !== null ? fmtTokens(project.tokens) : '—'} />
        <span className="whitespace-nowrap text-ink-2">{fmtCost(project.costUsd)}</span>
        {project.lastActivity !== null && (
          <span className="whitespace-nowrap text-ink-faint">{fmtAgo(project.lastActivity)}</span>
        )}
      </div>
      <div className="mt-1 truncate font-mono text-[10.5px] text-ink-faint" title={project.path}>
        {project.path}
      </div>
    </Card>
  );
}

/* ----- health comparison table ----- */

function TrendArrow({ curr, prev }: { curr: number | null; prev: number | null }): JSX.Element {
  if (curr === null || prev === null || curr === prev) {
    return (
      <span className="text-ink-faint" title="no week-over-week comparison">
        →
      </span>
    );
  }
  return curr > prev ? (
    <span className="text-brand" title="up vs previous week">
      ↑
    </span>
  ) : (
    <span className="text-green" title="down vs previous week">
      ↓
    </span>
  );
}

function fmtDuration(ms: number | null): string {
  if (ms === null) return '—';
  const min = Math.round(ms / 60_000);
  if (min < 1) return '<1m';
  if (min < 60) return `${String(min)}m`;
  return `${String(Math.floor(min / 60))}h ${String(min % 60)}m`;
}

function fmtRate(rate: number | null): string {
  if (rate === null) return '—';
  return `${(rate * 100).toFixed(1)}%`;
}

function HealthTable({ rows }: { rows: ProjectHealth[] }): JSX.Element {
  if (rows.length === 0) return <Empty>no health data yet</Empty>;
  return (
    <div className="overflow-x-auto rounded-[14px] border border-line">
      <table className="w-full border-collapse font-mono text-[11px]">
        <thead>
          <tr className="border-b border-line text-left text-[10px] tracking-[0.1em] text-ink-faint uppercase">
            <th className="px-3 py-2 font-normal">project</th>
            <th className="px-3 py-2 text-right font-normal">cost 7d</th>
            <th className="px-3 py-2 text-right font-normal">prev 7d</th>
            <th className="px-3 py-2 text-right font-normal">error rate 7d</th>
            <th className="px-3 py-2 text-right font-normal">avg session 7d</th>
            <th className="px-3 py-2 text-right font-normal">last activity</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-line-soft">
          {rows.map((r) => (
            <tr key={r.id}>
              <td className="px-3 py-2">
                <Link to={`/projects/${String(r.id)}`} className="hover:underline">
                  <ProjectName name={r.name} slug={r.slug} />
                </Link>
                {r.pinned && (
                  <span className="ml-1.5 text-brand" title="pinned" aria-label="pinned">
                    ◆
                  </span>
                )}
              </td>
              <td className="px-3 py-2 text-right text-ink-2">
                {fmtCost(r.costWeekUsd)}{' '}
                <TrendArrow curr={r.costWeekUsd} prev={r.costPrevWeekUsd} />
              </td>
              <td className="px-3 py-2 text-right text-ink-dim">{fmtCost(r.costPrevWeekUsd)}</td>
              <td className="px-3 py-2 text-right text-ink-2">{fmtRate(r.errorRate)}</td>
              <td className="px-3 py-2 text-right text-ink-2">{fmtDuration(r.avgSessionMs)}</td>
              <td className="px-3 py-2 text-right text-ink-faint">
                {r.lastActivity !== null ? fmtAgo(r.lastActivity) : '—'}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/* ----- tag filter chips ----- */

function TagFilter({
  tags,
  value,
  onChange,
}: {
  tags: string[];
  value: string | null;
  onChange: (tag: string | null) => void;
}): JSX.Element | null {
  if (tags.length === 0) return null;
  return (
    <div className="mt-3 flex flex-wrap items-center gap-2">
      {tags.map((tag) => {
        const selected = value === tag;
        return (
          <button
            key={tag}
            type="button"
            aria-pressed={selected}
            onClick={() => onChange(selected ? null : tag)}
            className={`shrink-0 rounded-full border px-[11px] py-1 font-mono text-[10.5px] whitespace-nowrap transition-colors ${
              selected
                ? 'border-[#4a4e58] bg-surface2 text-ink'
                : 'border-line-strong text-ink-dim hover:text-ink'
            }`}
          >
            #{tag}
          </button>
        );
      })}
    </div>
  );
}

/* ----- screen ----- */

export function Projects(): JSX.Element {
  const [projects, setProjects] = useState<Project[] | null>(null);
  const [health, setHealth] = useState<ProjectHealth[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showArchived, setShowArchived] = useState(false);
  const [tag, setTag] = useState<string | null>(null);

  const load = useCallback((): void => {
    fetchProjects(showArchived)
      .then((list) => {
        setProjects(list);
        setError(null);
      })
      .catch((e: unknown) => setError(String(e)));
    fetchProjectsHealth()
      .then(setHealth)
      .catch(() => setHealth(null)); // health endpoint absent → table hidden
  }, [showArchived]);

  useEffect(() => {
    setProjects(null);
    load();
  }, [load]);

  const managed = (projects ?? []).filter((p) => p.plugin?.managed).length;
  const allTags = [...new Set((projects ?? []).flatMap((p) => p.tags))].sort();
  // Server order is pinned-first already; the tag filter narrows client-side.
  const visible = (projects ?? []).filter((p) => tag === null || p.tags.includes(tag));
  const visibleHealth = (health ?? []).filter(
    (h) => tag === null || h.tags.includes(tag),
  );

  return (
    <div className="px-4 pt-6 pb-20 desk:px-10 desk:pt-[34px] desk:pb-28">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h1 className="font-display text-[26px] font-medium tracking-[-0.01em] desk:text-[30px]">
          Projects
        </h1>
        <label className="flex cursor-pointer items-center gap-1.5 font-mono text-[11px] text-ink-dim">
          <input
            type="checkbox"
            checked={showArchived}
            onChange={(e) => setShowArchived(e.target.checked)}
            className="accent-brand"
          />
          show archived
        </label>
      </div>
      <div className="mt-1.5 font-mono text-[11px] text-ink-dim">
        {projects !== null
          ? `${String(visible.length)} project${visible.length === 1 ? '' : 's'} · ${String(managed)} managed`
          : ' '}
      </div>

      <TagFilter tags={allTags} value={tag} onChange={setTag} />

      {error !== null && <ErrorBox message={error} onRetry={load} />}
      {projects === null && error === null && <Loading label="projects…" />}
      {projects !== null && visible.length === 0 && (
        <Empty>
          {tag !== null ? (
            <>
              no projects tagged <span className="font-mono text-ink">#{tag}</span>
            </>
          ) : (
            <>
              no projects yet — run{' '}
              <span className="font-mono text-ink">swarmery ingest &lt;file.jsonl&gt;</span> or
              onboard one from the command deck
            </>
          )}
        </Empty>
      )}

      <div className="mt-5">
        {visible.map((p) => (
          <ProjectRow key={p.id} project={p} onChanged={load} />
        ))}
      </div>

      {health !== null && (
        <section className="mt-8">
          <SectionTitle>Health · last 7 days vs previous</SectionTitle>
          <HealthTable rows={visibleHealth} />
        </section>
      )}
    </div>
  );
}
```

- [x] Type-check + build:

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit && npm run build
```

- [x] Manual verification (`make dev`, or `VITE_MOCK=1 npm run dev` for the fixture): pinned `orders-api` leads the list with a filled ◆; clicking ◇ pins/unpins and reorders after reload; `#frontend` chip narrows both the list and the health table; the health table shows cost 7d with ↑/↓ against prev 7d, error rate, avg session and last activity.
- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/pages/Projects.tsx
git commit -m "feat(swarmery): projects page — health table, pin toggle, tag filter"
```

---

### Task 10: Tag editor in ProjectActions

**Files:**
- Modify: `tools/swarmery/web/src/components/ProjectActions.tsx` (imports L6–10; new `TagEditor`; a `tags` button inside `ProjectActions`)

- [x] Update the imports (L6–10):

```tsx
import { useState } from 'react';
import type { Project } from '../api/types';
import { archiveProject, patchProject, restoreProject } from '../api';
import { ConfirmDialog } from './ui';
import { DetachModal } from './DetachModal';
```

- [x] Add the inline tag editor component above `ProjectActions` (after `PluginBadge`, ~L44):

```tsx
/** Inline tag editor — comma-separated input persisted via PATCH {tags}. */
function TagEditor({
  project,
  onChanged,
  onClose,
}: {
  project: Project;
  onChanged: () => void;
  onClose: () => void;
}): JSX.Element {
  const [value, setValue] = useState(project.tags.join(', '));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const save = (): void => {
    const tags = value
      .split(',')
      .map((t) => t.trim().toLowerCase())
      .filter((t) => t !== '');
    setBusy(true);
    setError(null);
    patchProject(project.id, { tags })
      .then(() => {
        onChanged();
        onClose();
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };

  return (
    <div className="absolute top-full right-0 z-20 mt-1.5 w-[260px] rounded-[11px] border border-line-strong bg-field p-3 shadow-[0_16px_34px_rgba(0,0,0,0.5)]">
      <div className="font-mono text-[10px] tracking-[0.1em] text-ink-faint uppercase">
        tags · comma-separated
      </div>
      <input
        type="text"
        value={value}
        onChange={(e) => setValue(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') save();
          if (e.key === 'Escape') onClose();
        }}
        placeholder="billing, infra"
        aria-label={`tags for ${project.slug}`}
        autoFocus
        className="mt-2 w-full rounded-[9px] border border-line-strong bg-surface px-2.5 py-[6px] font-mono text-[11.5px] text-ink transition-colors outline-none placeholder:text-ink-faint focus:border-ink-dim"
      />
      {error !== null && <div className="mt-1.5 font-mono text-[10px] text-red">{error}</div>}
      <div className="mt-2.5 flex justify-end gap-2">
        <button
          type="button"
          onClick={onClose}
          className="rounded-lg border border-line bg-surface px-2.5 py-1 font-mono text-[10.5px] text-ink-2 transition-colors hover:bg-surface2"
        >
          cancel
        </button>
        <button
          type="button"
          onClick={save}
          disabled={busy}
          className="rounded-lg border border-brand/40 bg-brand/10 px-2.5 py-1 font-mono text-[10.5px] text-brand transition-colors hover:bg-brand/20 disabled:opacity-50"
        >
          save
        </button>
      </div>
    </div>
  );
}
```

- [x] Wire it into `ProjectActions`: add state next to the existing ones (L54–57):

```tsx
  const [confirm, setConfirm] = useState<'archive' | 'restore' | null>(null);
  const [showDetach, setShowDetach] = useState(false);
  const [showTags, setShowTags] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
```

make the wrapper relative and add the `tags` button before `detach` (the non-archived branch, L86–106):

```tsx
  return (
    <div className="relative flex items-center gap-2">
      {error !== null && <span className="font-mono text-[10px] text-red">{error}</span>}

      {project.archived ? (
        <button
          type="button"
          onClick={() => setConfirm('restore')}
          className="rounded-lg border border-line bg-surface px-2.5 py-1 font-mono text-[10.5px] text-ink-2 transition-colors hover:bg-surface2"
        >
          restore
        </button>
      ) : (
        <>
          <button
            type="button"
            onClick={() => setShowTags((v) => !v)}
            aria-expanded={showTags}
            title="edit project tags"
            className="rounded-lg border border-line bg-surface px-2.5 py-1 font-mono text-[10.5px] text-ink-2 transition-colors hover:bg-surface2"
          >
            tags
          </button>
          <button
            type="button"
            onClick={() => setShowDetach(true)}
            disabled={blocked !== null}
            title={blocked ?? 'remove swarmery from .claude/settings.json'}
            className="rounded-lg border border-line bg-surface px-2.5 py-1 font-mono text-[10.5px] text-ink-2 transition-colors hover:bg-surface2 disabled:cursor-not-allowed disabled:opacity-40"
          >
            detach
          </button>
          <button
            type="button"
            onClick={() => setConfirm('archive')}
            title="hide from the projects list (reversible)"
            className="rounded-lg border border-line bg-surface px-2.5 py-1 font-mono text-[10.5px] text-ink-2 transition-colors hover:bg-surface2"
          >
            archive
          </button>
        </>
      )}

      {showTags && (
        <TagEditor
          project={project}
          onChanged={onChanged}
          onClose={() => setShowTags(false)}
        />
      )}
```

(The two `ConfirmDialog`s and the `DetachModal` block below stay exactly as they are.)

- [x] Type-check + build:

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit && npm run build
```

- [x] Manual verification (`make dev`): the `tags` button on a project row opens the popover pre-filled with current tags; saving `billing, infra` re-renders the row chips, the tag filter row and the header switcher grouping; a blank tag (`,,`) is filtered client-side; a >32-char tag surfaces the server’s `tag too long` error inline.
- [x] Final full gates:

```bash
cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test ./...
cd /Volumes/Work/swarmery/tools/swarmery && make build
```

- [x] Commit:

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/components/ProjectActions.tsx
git commit -m "feat(swarmery): inline project tag editor in ProjectActions"
```

---

## Done criteria

- `go vet ./... && go test ./...` green from `tools/swarmery/`; `make build` produces the single binary with the new web bundle.
- Header switcher persists across reloads (localStorage) and deep-links (`?scope=<slug>`); Overview / Sessions / Analytics / Approvals / System all narrow to the scoped project; local page filters still override.
- Projects page: pinned rows first with working ◆ toggle, editable `#tag` chips, tag filter, and the 7d-vs-prev-7d health table (cost trend arrows, error rate, avg session duration, last activity).
- New promptfoo/eval work: none (no agent-routing surface touched).
