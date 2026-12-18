# Global Search (FTS5 + Command Palette) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

## Goal

Global full-text search across the swarmery control plane: an FTS5 index over `turns.text`, a grouped `GET /api/search` endpoint (sessions / turns / files / projects), a reverse file→sessions lookup, and a Cmd+K command palette in the web UI with debounced search, grouped results, keyboard navigation, and a static Navigation section.

## Architecture

The SQLite driver is **`modernc.org/sqlite v1.53.0` (pure Go, no cgo) — FTS5 is compiled in and verified working on this exact version**: `CREATE VIRTUAL TABLE … USING fts5`, `snippet()`, and `bm25()` all succeed (checked with a scratch program against `v1.53.0` before writing this plan). We use the **external-content** FTS5 pattern (`content='turns'`, `content_rowid='id'`) kept in sync by three triggers, because `turns.text` has exactly one writer (`UPDATE turns SET text = ? WHERE id = ?` in `internal/ingest/ingest.go:627`, after an INSERT with NULL text at `ingest.go:1048`) — an `AFTER UPDATE OF text` trigger covers it precisely without churning on the frequent `ended_at`/`cost_usd` updates. Session titles, file paths, and project names are matched with escaped `LIKE` (hundreds–thousands of rows; a second FTS table + trigger set would be pure overhead). The migration runner (`internal/store/migrate.go`) executes each file inside one transaction, so virtual table + triggers + backfill are atomic.

**Frontend note:** the web app runs React 18 + TS strict + Tailwind v4 with **no unit-test runner** (package.json scripts: `tsc --noEmit && vite build`; CI runs `npm run build` only). Frontend "red/green" gates in this plan are therefore `npx tsc --noEmit` type-check failures/passes plus a `npm run build` and a mock-mode smoke check — stated honestly rather than pretending a Jest suite exists.

## Tech Stack

- **Backend:** Go 1.25, `net/http` ServeMux method patterns, `modernc.org/sqlite v1.53.0` (FTS5, bm25, snippet), table-driven `httptest` tests (pattern: `internal/api/overview_test.go`).
- **Migration:** embedded SQL, own runner (`internal/store/migrate.go`), test helpers `openRaw`/`migrateUpTo` (`internal/store/migrate_test.go`).
- **Frontend:** React 18, react-router-dom 7 (`useNavigate`), Tailwind v4 tokens from `web/src/index.css` (`bg-bg/70` overlay, `bg-surface` panel, `border-line`, brand amber `text-brand`/`bg-amber/20`), modal pattern from `web/src/components/DetachModal.tsx`, typed client `web/src/api.ts` + frozen contract `web/src/api/types.ts`.

## Key design decisions

1. **External-content FTS5, not contentless** — `snippet()` needs the original text; external content reads it from `turns` at query time so the index stores only tokens (smaller DB, no duplicated prose).
2. **Session titles via LIKE, no FTS** — sessions number in the hundreds; titles/branches are short. A second external-content table would need its own trigger set over several `UPDATE sessions` call sites in the ingester. LIKE with `ESCAPE '\'` is O(n) over a tiny table and index-free by nature. Same reasoning for `file_changes.file_path` (substring semantics are actually *wanted* for paths — FTS tokenization would split on `/` and lose extension/partial-segment matches) and `projects`.
3. **FTS query safety** — user input is never passed raw to `MATCH`. Each whitespace-separated term is wrapped in double quotes with embedded quotes doubled (`"` → `""`), joined with implicit AND, and the last term gets a `*` suffix (`"tok"*` = valid FTS5 prefix phrase) so the palette matches while typing. Malformed input like `"foo OR (` cannot produce an FTS syntax error.
4. **Snippet highlight markers are non-HTML** (`⟦`/`⟧`): the client splits on them and renders styled `<span>`s — no `dangerouslySetInnerHTML`, no XSS surface from transcript prose.
5. **No `/files` page (YAGNI)** — spec item 5 resolved as: palette **File results drill in-place** into the reverse lookup (`GET /api/files/sessions`) showing the sessions that touched that path; Enter on one navigates to `/sessions/:id`, Escape/Backspace returns to search. No existing page fits a file panel (Sessions/Analytics/Projects all have different concerns), and a dedicated route would duplicate what the palette already renders. The endpoint stays a clean API so a page can be added later without rework.
6. **Hidden/archived scoping** — every group excludes `sessions.hidden = 1` rows and sessions/files of `projects.archived = 1`, matching `listSessions` (`internal/api/handlers.go:383`). The `project=<slug>` param scopes the sessions/turns/files groups; the projects group ignores it (searching projects while scoped to one project is self-contradictory).
7. **MOCK mode** (`VITE_MOCK=1`) returns empty result groups inline in `api.ts` (no `mock/data.ts` changes) — the palette still works for the Navigation section in mock mode.

## File Structure

```
tools/swarmery/
  internal/store/migrations/0012_fts.sql        CREATE — turns_fts external-content FTS5 + 3 sync triggers + backfill
  internal/store/migrate_test.go                MODIFY (append after line 240) — fresh-DB trigger test + populated-DB backfill test
  internal/api/search.go                        CREATE — GET /api/search handler: 4 grouped queries, ftsQuery/likePattern escaping
  internal/api/search_test.go                   CREATE — searchServer fixture + endpoint/ranking/scoping/injection tests
  internal/api/files.go                         CREATE — GET /api/files/sessions reverse file lookup handler
  internal/api/files_test.go                    CREATE — reverse lookup tests (reuses searchServer fixture)
  internal/api/routes.go                        MODIFY (insert before closing brace, line 99–100) — register the two routes
  web/src/api/types.ts                          MODIFY (append at end) — SearchResponse/FileSessionsResponse contract types
  web/src/api.ts                                MODIFY (append at end) — fetchSearch + fetchFileSessions, MOCK-aware
  web/src/components/CommandPalette.tsx         CREATE — Cmd+K overlay: debounce, sections, arrow-nav, file drill-in
  web/src/App.tsx                               MODIFY — global Cmd+K listener, header search button, palette mount
```

---

### Task 1: Migration 0012 — `turns_fts` FTS5 index with triggers + backfill

**Files:**
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/store/migrations/0012_fts.sql`
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/store/migrate_test.go` (append after line 240, end of file)

- [x] **Write the failing tests.** Append to `internal/store/migrate_test.go` (the file already provides `openRaw`, `migrateUpTo`, and imports `database/sql`, `testing` — no new imports needed):

```go
// TestMigrate0012FreshDB verifies turns_fts exists after a fresh migrate and
// that the triggers track the ingester's REAL write pattern: INSERT with NULL
// text (ingest.go upsertTurn) followed by UPDATE turns SET text (flushTurnTexts).
func TestMigrate0012FreshDB(t *testing.T) {
	db := openRaw(t)
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}
	matchCount := func(match string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(
			`SELECT COUNT(*) FROM turns_fts WHERE turns_fts MATCH ?`, match).Scan(&n); err != nil {
			t.Fatalf("match %q: %v", match, err)
		}
		return n
	}

	mustExec(`INSERT INTO projects (id, path, slug, first_seen) VALUES (1, '/tmp/p', 'p', '2026-07-16T00:00:00Z')`)
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, started_at) VALUES (1, 1, 'u1', '2026-07-16T00:00:00Z')`)
	mustExec(`INSERT INTO turns (id, session_id, seq, role, started_at) VALUES (7, 1, 0, 'user', '2026-07-16T00:00:00Z')`)

	// INSERT trigger indexed the row with NULL text → no tokens yet.
	if n := matchCount(`"refactor"`); n != 0 {
		t.Errorf("match before text set = %d, want 0", n)
	}

	// UPDATE OF text trigger: delete-old + insert-new.
	mustExec(`UPDATE turns SET text = 'please refactor the reactor loop' WHERE id = 7`)
	if n := matchCount(`"refactor"`); n != 1 {
		t.Errorf("match after UPDATE OF text = %d, want 1", n)
	}

	// External-content contract: rowid == turns.id.
	var rowid int64
	if err := db.QueryRow(
		`SELECT rowid FROM turns_fts WHERE turns_fts MATCH '"refactor"'`).Scan(&rowid); err != nil {
		t.Fatalf("read rowid: %v", err)
	}
	if rowid != 7 {
		t.Errorf("rowid = %d, want 7 (turns.id)", rowid)
	}

	// A second text update replaces tokens (no stale matches).
	mustExec(`UPDATE turns SET text = 'now about databases instead' WHERE id = 7`)
	if n := matchCount(`"refactor"`); n != 0 {
		t.Errorf("stale token after re-update = %d, want 0", n)
	}
	if n := matchCount(`"databases"`); n != 1 {
		t.Errorf("match after re-update = %d, want 1", n)
	}

	// DELETE trigger removes the row from the index.
	mustExec(`DELETE FROM turns WHERE id = 7`)
	if n := matchCount(`"databases"`); n != 0 {
		t.Errorf("match after delete = %d, want 0", n)
	}
}

// TestMigrate0012Backfill verifies the one-time backfill: rows written under
// the 0011 schema (turns.text already set by the ingester) become searchable
// when 0012 applies, and the external-content index passes integrity-check.
func TestMigrate0012Backfill(t *testing.T) {
	db := openRaw(t)
	migrateUpTo(t, db, 11)

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}
	mustExec(`INSERT INTO projects (id, path, slug, first_seen) VALUES (1, '/tmp/p', 'p', '2026-07-16T00:00:00Z')`)
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, started_at) VALUES (1, 1, 'u1', '2026-07-16T00:00:00Z')`)
	mustExec(`INSERT INTO turns (id, session_id, seq, role, started_at, text) VALUES
		(1, 1, 0, 'user',      '2026-07-16T00:00:00Z', 'stabilize the plasma containment'),
		(2, 1, 1, 'assistant', '2026-07-16T00:00:01Z', NULL)`)

	if err := Migrate(db); err != nil {
		t.Fatalf("migrate populated db: %v", err)
	}

	var rowid int64
	if err := db.QueryRow(
		`SELECT rowid FROM turns_fts WHERE turns_fts MATCH '"plasma"'`).Scan(&rowid); err != nil {
		t.Fatalf("backfilled row not searchable: %v", err)
	}
	if rowid != 1 {
		t.Errorf("rowid = %d, want 1", rowid)
	}

	// The NULL-text row must be registered too (index/content consistency):
	// fts5 integrity-check errors if the shadow tables disagree with `turns`.
	if _, err := db.Exec(`INSERT INTO turns_fts(turns_fts) VALUES ('integrity-check')`); err != nil {
		t.Errorf("fts5 integrity-check failed: %v", err)
	}

	// Idempotency: a second Migrate run is a no-op (no double-backfill).
	if err := Migrate(db); err != nil {
		t.Fatalf("re-run migrate: %v", err)
	}
}
```

- [x] **Run — expect failure:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/store/ -run 'TestMigrate0012' -v
```
Expected: both tests FAIL with `match "…": SQL logic error: no such table: turns_fts` (migration file doesn't exist yet, so `Migrate` succeeds but the virtual table is absent).

- [x] **Write the migration.** Create `internal/store/migrations/0012_fts.sql`:

```sql
-- 0012_fts: global full-text search over turns.text (external-content FTS5).
--
-- Driver note: modernc.org/sqlite (v1.53.0) ships FTS5, snippet() and bm25()
-- compiled in — verified before this migration was written.
--
-- turns_fts shadows turns(text) with content='turns' / content_rowid='id':
-- the index stores tokens only, snippet() reads the prose from turns at query
-- time, and rowid == turns.id. Triggers mirror the ingester's exact write
-- paths (internal/ingest/ingest.go):
--   INSERT INTO turns …                    upsertTurn — text is NULL here
--   UPDATE turns SET text = ? WHERE id = ? flushTurnTexts — the ONLY text writer
--   DELETE FROM turns                      no current caller; future-proofing
-- The UPDATE trigger is scoped `OF text` so the frequent ended_at / cost_usd
-- updates on the same rows never churn the index.
--
-- Session titles / file paths / project names are deliberately NOT
-- FTS-indexed: tiny cardinality, matched with escaped LIKE in
-- internal/api/search.go (substring semantics are wanted for paths).

CREATE VIRTUAL TABLE turns_fts USING fts5(
    text,
    content='turns',
    content_rowid='id',
    tokenize='unicode61'
);

CREATE TRIGGER turns_fts_ai AFTER INSERT ON turns BEGIN
    INSERT INTO turns_fts(rowid, text) VALUES (new.id, new.text);
END;

CREATE TRIGGER turns_fts_ad AFTER DELETE ON turns BEGIN
    INSERT INTO turns_fts(turns_fts, rowid, text) VALUES ('delete', old.id, old.text);
END;

CREATE TRIGGER turns_fts_au AFTER UPDATE OF text ON turns BEGIN
    INSERT INTO turns_fts(turns_fts, rowid, text) VALUES ('delete', old.id, old.text);
    INSERT INTO turns_fts(rowid, text) VALUES (new.id, new.text);
END;

-- One-time backfill of every existing row. NULL text indexes as zero tokens
-- but MUST still be inserted so later 'delete' commands (UPDATE/DELETE
-- triggers) stay consistent with what was indexed. Runs inside the migration
-- runner's transaction — atomic with the table/trigger creation.
INSERT INTO turns_fts(rowid, text) SELECT id, text FROM turns;
```

- [x] **Run — expect pass:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/store/ -run 'TestMigrate0012' -v
```
Expected: `--- PASS: TestMigrate0012FreshDB` and `--- PASS: TestMigrate0012Backfill`.

- [x] **Full regression** (existing ingest/api tests run migrations too — they must survive 0012's triggers):
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test ./...
```
Expected: all packages `ok`.

- [x] **Commit:**
```bash
git add tools/swarmery/internal/store/migrations/0012_fts.sql tools/swarmery/internal/store/migrate_test.go
git commit -m "feat(swarmery): FTS5 index over turns.text with sync triggers (migration 0012)"
```

---

### Task 2: `GET /api/search` — grouped search endpoint

**Files:**
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/search.go`
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/search_test.go`
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/routes.go` (insert before the closing `}` at line 100)

- [x] **Write the failing tests.** Create `internal/api/search_test.go`. The `searchServer` fixture is shared with Task 3 (`files_test.go` is the same package):

```go
package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// searchServer plants a fixture for /api/search and /api/files/sessions:
// project alpha (visible), beta (visible), old (ARCHIVED); session 1 matches
// 'tokamak' by title AND branch, session 3 is HIDDEN, session 4 belongs to
// the archived project. Turn text is written INSERT-then-UPDATE — the exact
// ingester write path — so the 0012 triggers are exercised end-to-end.
func searchServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "search.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}

	const ts = "2026-07-15T10:00:00.000Z"
	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen, archived) VALUES
		(1, '/work/alpha', '-work-alpha', 'Alpha', ?, 0),
		(2, '/work/beta',  '-work-beta',  'Beta',  ?, 0),
		(3, '/work/old',   '-work-old',   'Tokamak Legacy', ?, 1)`, ts, ts, ts)

	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, git_branch, status, started_at, title, hidden) VALUES
		(1, 1, 'u1', 'fix/tokamak-cooling', 'completed', ?, 'Tokamak cooling loop',      0),
		(2, 1, 'u2', 'main',                'completed', ?, 'Unrelated work',            0),
		(3, 2, 'u3', 'main',                'completed', ?, 'Hidden tokamak session',    1),
		(4, 3, 'u4', 'main',                'completed', ?, 'Archived tokamak session',  0)`,
		ts, ts, ts, ts)

	mustExec(`INSERT INTO turns (session_id, seq, role, started_at, agent_name) VALUES
		(1, 0, 'user',      ?, NULL),
		(1, 1, 'assistant', ?, 'tech-lead'),
		(2, 0, 'assistant', ?, NULL),
		(3, 0, 'user',      ?, NULL)`, ts, ts, ts, ts)
	mustExec(`UPDATE turns SET text = 'tokamak tokamak tokamak' WHERE session_id = 1 AND seq = 0`)
	mustExec(`UPDATE turns SET text = 'a long reply that mentions the tokamak once among many other words about plasma containment and magnet cooling loops' WHERE session_id = 1 AND seq = 1`)
	mustExec(`UPDATE turns SET text = 'nothing relevant here at all' WHERE session_id = 2 AND seq = 0`)
	mustExec(`UPDATE turns SET text = 'hidden tokamak prose' WHERE session_id = 3 AND seq = 0`)

	// Files: sessions 1 and 2 both touched reactor.go (2 changes in s2);
	// s2's later event drives the recency ordering of the reverse lookup.
	mustExec(`INSERT INTO events (id, session_id, ts, type, dedup_key) VALUES
		(1, 1, '2026-07-15T10:05:00.000Z', 'file_change', 'ev1'),
		(2, 2, '2026-07-15T11:00:00.000Z', 'file_change', 'ev2'),
		(3, 2, '2026-07-15T11:30:00.000Z', 'file_change', 'ev3')`)
	mustExec(`INSERT INTO file_changes (event_id, session_id, file_path, change_type, additions, deletions) VALUES
		(1, 1, 'internal/reactor/reactor.go', 'edit',   10, 2),
		(2, 2, 'internal/reactor/reactor.go', 'edit',    5, 1),
		(3, 2, 'internal/reactor/reactor.go', 'edit',    3, 0)`)

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

type searchResp struct {
	Query    string `json:"query"`
	Sessions []struct {
		ID          int64   `json:"id"`
		Title       *string `json:"title"`
		GitBranch   *string `json:"gitBranch"`
		ProjectSlug string  `json:"projectSlug"`
	} `json:"sessions"`
	Turns []struct {
		TurnID       int64   `json:"turnId"`
		SessionID    int64   `json:"sessionId"`
		SessionTitle *string `json:"sessionTitle"`
		ProjectSlug  string  `json:"projectSlug"`
		StartedAt    string  `json:"startedAt"`
		Role         string  `json:"role"`
		AgentName    *string `json:"agentName"`
		Snippet      string  `json:"snippet"`
	} `json:"turns"`
	Files []struct {
		Path        string `json:"path"`
		Sessions    int64  `json:"sessions"`
		LastTouched string `json:"lastTouched"`
	} `json:"files"`
	Projects []struct {
		ID   int64   `json:"id"`
		Slug string  `json:"slug"`
		Name *string `json:"name"`
	} `json:"projects"`
}

func TestSearchEndpoint(t *testing.T) {
	srv := searchServer(t)

	t.Run("grouped results, hidden and archived excluded", func(t *testing.T) {
		var r searchResp
		getJSON(t, srv.URL+"/api/search?q=tokamak", &r)

		// Sessions: only s1 (title+branch match); s3 hidden, s4 archived project.
		if len(r.Sessions) != 1 || r.Sessions[0].ID != 1 {
			t.Fatalf("sessions = %+v, want only session 1", r.Sessions)
		}
		// Turns: both alpha turns; the term-dense user turn ranks first (bm25).
		if len(r.Turns) != 2 {
			t.Fatalf("turns = %d, want 2 (hidden session's turn excluded)", len(r.Turns))
		}
		if r.Turns[0].SessionID != 1 || r.Turns[0].Role != "user" {
			t.Errorf("turns[0] = %+v, want the term-dense user turn first", r.Turns[0])
		}
		if !strings.Contains(r.Turns[0].Snippet, "⟦tokamak⟧") {
			t.Errorf("snippet %q: missing ⟦⟧ highlight markers", r.Turns[0].Snippet)
		}
		if r.Turns[1].AgentName == nil || *r.Turns[1].AgentName != "tech-lead" {
			t.Errorf("turns[1].agentName = %v, want tech-lead", r.Turns[1].AgentName)
		}
		// Projects: the only name match is archived → empty group.
		if len(r.Projects) != 0 {
			t.Errorf("projects = %+v, want none (archived excluded)", r.Projects)
		}
		// Files: 'tokamak' matches no path.
		if len(r.Files) != 0 {
			t.Errorf("files = %+v, want none", r.Files)
		}
	})

	t.Run("file group matches path substring", func(t *testing.T) {
		var r searchResp
		getJSON(t, srv.URL+"/api/search?q=reactor.go", &r)
		if len(r.Files) != 1 || r.Files[0].Path != "internal/reactor/reactor.go" ||
			r.Files[0].Sessions != 2 || r.Files[0].LastTouched != "2026-07-15T11:30:00.000Z" {
			t.Errorf("files = %+v, want reactor.go with 2 sessions, last 11:30", r.Files)
		}
	})

	t.Run("prefix match while typing", func(t *testing.T) {
		var r searchResp
		getJSON(t, srv.URL+"/api/search?q=tokam", &r)
		if len(r.Turns) != 2 {
			t.Errorf("prefix turns = %d, want 2 ('tokam' → \"tokam\"*)", len(r.Turns))
		}
	})

	t.Run("project scoping", func(t *testing.T) {
		var r searchResp
		getJSON(t, srv.URL+"/api/search?q=tokamak&project=-work-beta", &r)
		if len(r.Sessions) != 0 || len(r.Turns) != 0 || len(r.Files) != 0 {
			t.Errorf("beta-scoped = %d/%d/%d sessions/turns/files, want 0/0/0",
				len(r.Sessions), len(r.Turns), len(r.Files))
		}
	})

	t.Run("limit caps each group", func(t *testing.T) {
		var r searchResp
		getJSON(t, srv.URL+"/api/search?q=tokamak&limit=1", &r)
		if len(r.Turns) != 1 {
			t.Errorf("turns with limit=1 = %d, want 1", len(r.Turns))
		}
	})

	t.Run("hostile FTS syntax never 500s", func(t *testing.T) {
		for _, q := range []string{`"foo`, `foo OR (`, `col:val NEAR/x`, `*`, `""`} {
			resp, err := http.Get(srv.URL + "/api/search?q=" + urlQueryEscape(q))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode == http.StatusInternalServerError {
				t.Errorf("q=%q → 500, want safe handling", q)
			}
		}
	})

	t.Run("missing q → 400", func(t *testing.T) {
		for _, u := range []string{"/api/search", "/api/search?q=", "/api/search?q=%20"} {
			resp, err := http.Get(srv.URL + u)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("%s status = %d, want 400", u, resp.StatusCode)
			}
		}
	})

	t.Run("invalid limit → 400", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/api/search?q=x&limit=abc")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("limit=abc status = %d, want 400", resp.StatusCode)
		}
	})
}

// urlQueryEscape percent-encodes the handful of characters the hostile-input
// cases use, without pulling net/url into the import block.
func urlQueryEscape(s string) string {
	r := strings.NewReplacer(`"`, "%22", " ", "%20", "(", "%28", "*", "%2A", "/", "%2F")
	return r.Replace(s)
}
```

- [x] **Run — expect failure:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestSearchEndpoint' -v
```
Expected: FAIL — `GET …/api/search?q=tokamak: status 404` (route not registered).

- [x] **Implement.** Create `internal/api/search.go`:

```go
package api

import (
	"net/http"
	"strconv"
	"strings"
)

// Global search (Cmd+K palette): one endpoint, four independently-queried
// result groups. Turns match through the turns_fts external-content FTS5
// index (migration 0012), ranked by bm25; sessions/files/projects are escaped
// LIKE matches (tiny cardinality — rationale in 0012_fts.sql). Hidden
// sessions and archived projects are excluded everywhere, matching
// listSessions' scoping.

const (
	searchDefaultLimit = 20
	searchMaxLimit     = 50
)

// Snippet highlight markers — deliberately NOT HTML: the client splits on
// them and renders styled spans (no dangerouslySetInnerHTML).
const (
	snipOpen  = "⟦"
	snipClose = "⟧"
)

type searchSessionDTO struct {
	ID          int64   `json:"id"`
	Title       *string `json:"title"`
	GitBranch   *string `json:"gitBranch"`
	Status      string  `json:"status"`
	StartedAt   string  `json:"startedAt"`
	ProjectSlug string  `json:"projectSlug"`
	ProjectName *string `json:"projectName"`
}

type searchTurnDTO struct {
	TurnID       int64   `json:"turnId"`
	SessionID    int64   `json:"sessionId"`
	SessionTitle *string `json:"sessionTitle"`
	ProjectSlug  string  `json:"projectSlug"`
	StartedAt    string  `json:"startedAt"`
	Role         string  `json:"role"`
	AgentName    *string `json:"agentName"`
	Snippet      string  `json:"snippet"`
}

type searchFileDTO struct {
	Path        string `json:"path"`
	Sessions    int64  `json:"sessions"`
	LastTouched string `json:"lastTouched"`
}

type searchProjectDTO struct {
	ID   int64   `json:"id"`
	Slug string  `json:"slug"`
	Name *string `json:"name"`
}

type searchResponseDTO struct {
	Query    string             `json:"query"`
	Sessions []searchSessionDTO `json:"sessions"`
	Turns    []searchTurnDTO    `json:"turns"`
	Files    []searchFileDTO    `json:"files"`
	Projects []searchProjectDTO `json:"projects"`
}

// ftsQuery converts raw user input into a SAFE FTS5 MATCH expression: every
// whitespace-separated term becomes a quoted phrase (embedded quotes doubled
// per FTS5 string rules), joined with implicit AND; the last term gets a `*`
// prefix suffix so the palette matches mid-word while typing. User input can
// never inject FTS operators (OR/NEAR/column filters) or unbalanced quotes.
func ftsQuery(raw string) string {
	terms := strings.Fields(raw)
	if len(terms) == 0 {
		return ""
	}
	parts := make([]string, len(terms))
	for i, t := range terms {
		parts[i] = `"` + strings.ReplaceAll(t, `"`, `""`) + `"`
	}
	parts[len(parts)-1] += "*"
	return strings.Join(parts, " ")
}

// likePattern wraps raw input in %…% for a substring LIKE, escaping the LIKE
// metacharacters. Every LIKE below uses ESCAPE '\'.
func likePattern(raw string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(raw)
	return "%" + escaped + "%"
}

// GET /api/search?q=<query>&project=<slug>&limit=<n>
func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		http.Error(w, `{"error":"missing q"}`, http.StatusBadRequest)
		return
	}
	limit := searchDefaultLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			http.Error(w, `{"error":"invalid limit"}`, http.StatusBadRequest)
			return
		}
		limit = min(n, searchMaxLimit)
	}
	project := r.URL.Query().Get("project")

	resp := searchResponseDTO{Query: q}
	var err error
	if resp.Sessions, err = h.searchSessions(q, project, limit); err != nil {
		writeErr(w, err)
		return
	}
	if resp.Turns, err = h.searchTurns(q, project, limit); err != nil {
		writeErr(w, err)
		return
	}
	if resp.Files, err = h.searchFiles(q, project, limit); err != nil {
		writeErr(w, err)
		return
	}
	if resp.Projects, err = h.searchProjects(q, limit); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, resp, nil)
}

func (h *Handler) searchSessions(q, project string, limit int) ([]searchSessionDTO, error) {
	query := `
		SELECT s.id, s.title, s.git_branch, s.status, s.started_at, p.slug, p.name
		FROM sessions s
		JOIN projects p ON p.id = s.project_id
		WHERE s.hidden = 0 AND p.archived = 0
		  AND (s.title LIKE ? ESCAPE '\' OR s.git_branch LIKE ? ESCAPE '\')`
	pat := likePattern(q)
	args := []any{pat, pat}
	if project != "" {
		query += ` AND p.slug = ?`
		args = append(args, project)
	}
	query += ` ORDER BY s.started_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []searchSessionDTO{}
	for rows.Next() {
		var s searchSessionDTO
		if err := rows.Scan(&s.ID, &s.Title, &s.GitBranch, &s.Status,
			&s.StartedAt, &s.ProjectSlug, &s.ProjectName); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (h *Handler) searchTurns(q, project string, limit int) ([]searchTurnDTO, error) {
	query := `
		SELECT t.id, s.id, s.title, p.slug, t.started_at, t.role, t.agent_name,
		       snippet(turns_fts, 0, '` + snipOpen + `', '` + snipClose + `', '…', 12)
		FROM turns_fts
		JOIN turns t ON t.id = turns_fts.rowid
		JOIN sessions s ON s.id = t.session_id
		JOIN projects p ON p.id = s.project_id
		WHERE turns_fts MATCH ? AND s.hidden = 0 AND p.archived = 0`
	args := []any{ftsQuery(q)}
	if project != "" {
		query += ` AND p.slug = ?`
		args = append(args, project)
	}
	query += ` ORDER BY bm25(turns_fts) LIMIT ?`
	args = append(args, limit)

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []searchTurnDTO{}
	for rows.Next() {
		var t searchTurnDTO
		if err := rows.Scan(&t.TurnID, &t.SessionID, &t.SessionTitle, &t.ProjectSlug,
			&t.StartedAt, &t.Role, &t.AgentName, &t.Snippet); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (h *Handler) searchFiles(q, project string, limit int) ([]searchFileDTO, error) {
	query := `
		SELECT fc.file_path, COUNT(DISTINCT fc.session_id) AS sessions, MAX(e.ts) AS last_touched
		FROM file_changes fc
		JOIN events e ON e.id = fc.event_id
		JOIN sessions s ON s.id = fc.session_id
		JOIN projects p ON p.id = s.project_id
		WHERE fc.file_path LIKE ? ESCAPE '\' AND s.hidden = 0 AND p.archived = 0`
	args := []any{likePattern(q)}
	if project != "" {
		query += ` AND p.slug = ?`
		args = append(args, project)
	}
	query += `
		GROUP BY fc.file_path
		ORDER BY last_touched DESC
		LIMIT ?`
	args = append(args, limit)

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []searchFileDTO{}
	for rows.Next() {
		var f searchFileDTO
		if err := rows.Scan(&f.Path, &f.Sessions, &f.LastTouched); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// searchProjects ignores the project= scope on purpose: scoping a project
// search to one project is self-contradictory.
func (h *Handler) searchProjects(q string, limit int) ([]searchProjectDTO, error) {
	pat := likePattern(q)
	rows, err := h.DB.Query(`
		SELECT id, slug, name FROM projects
		WHERE archived = 0 AND (slug LIKE ? ESCAPE '\' OR name LIKE ? ESCAPE '\')
		ORDER BY last_activity DESC
		LIMIT ?`, pat, pat, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []searchProjectDTO{}
	for rows.Next() {
		var p searchProjectDTO
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
```

- [x] **Register the route.** In `internal/api/routes.go`, insert before the closing `}` of `Routes` (after line 99, the `restoreSystemAgent` registration):

```go
	// global search: FTS5 over turns.text (migration 0012) + LIKE groups for
	// sessions/files/projects — powers the Cmd+K command palette.
	mux.HandleFunc("GET /api/search", h.search)
```

- [x] **Run — expect pass:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestSearchEndpoint' -v
```
Expected: `--- PASS: TestSearchEndpoint` with all eight subtests.

- [x] **Full package check:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test ./internal/api/
```
Expected: `ok`.

- [x] **Commit:**
```bash
git add tools/swarmery/internal/api/search.go tools/swarmery/internal/api/search_test.go tools/swarmery/internal/api/routes.go
git commit -m "feat(swarmery): grouped global search endpoint GET /api/search (FTS5 + bm25)"
```

---

### Task 3: `GET /api/files/sessions` — reverse file lookup

**Files:**
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/files.go`
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/files_test.go`
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/routes.go` (append below the `/api/search` line added in Task 2)

- [x] **Write the failing tests.** Create `internal/api/files_test.go` (reuses `searchServer` from `search_test.go`, same package):

```go
package api

import (
	"net/http"
	"testing"
)

type fileSessionsResp struct {
	Path     string `json:"path"`
	Sessions []struct {
		SessionID   int64   `json:"sessionId"`
		Title       *string `json:"title"`
		ProjectSlug string  `json:"projectSlug"`
		Status      string  `json:"status"`
		StartedAt   string  `json:"startedAt"`
		Changes     int64   `json:"changes"`
		LastTouched string  `json:"lastTouched"`
	} `json:"sessions"`
}

func TestFileSessions(t *testing.T) {
	srv := searchServer(t)

	t.Run("sessions grouped with counts, ordered by recency", func(t *testing.T) {
		var r fileSessionsResp
		getJSON(t, srv.URL+"/api/files/sessions?path=reactor.go", &r)
		if r.Path != "reactor.go" {
			t.Errorf("path = %q, want reactor.go", r.Path)
		}
		if len(r.Sessions) != 2 {
			t.Fatalf("sessions = %d, want 2", len(r.Sessions))
		}
		// Session 2 touched the file last (11:30) with 2 changes → first.
		if r.Sessions[0].SessionID != 2 || r.Sessions[0].Changes != 2 ||
			r.Sessions[0].LastTouched != "2026-07-15T11:30:00.000Z" {
			t.Errorf("sessions[0] = %+v, want session 2, 2 changes, last 11:30", r.Sessions[0])
		}
		if r.Sessions[1].SessionID != 1 || r.Sessions[1].Changes != 1 {
			t.Errorf("sessions[1] = %+v, want session 1 with 1 change", r.Sessions[1])
		}
	})

	t.Run("project scoping", func(t *testing.T) {
		var r fileSessionsResp
		getJSON(t, srv.URL+"/api/files/sessions?path=reactor.go&project=-work-beta", &r)
		if len(r.Sessions) != 0 {
			t.Errorf("beta-scoped sessions = %d, want 0", len(r.Sessions))
		}
	})

	t.Run("no match → empty array, not null", func(t *testing.T) {
		var r fileSessionsResp
		getJSON(t, srv.URL+"/api/files/sessions?path=nonexistent.xyz", &r)
		if r.Sessions == nil || len(r.Sessions) != 0 {
			t.Errorf("sessions = %v, want []", r.Sessions)
		}
	})

	t.Run("missing path → 400", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/api/files/sessions")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", resp.StatusCode)
		}
	})
}
```

- [x] **Run — expect failure:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestFileSessions' -v
```
Expected: FAIL — `GET …/api/files/sessions?path=reactor.go: status 404`.

- [x] **Implement.** Create `internal/api/files.go`:

```go
package api

import (
	"net/http"
	"strings"
)

// Reverse file lookup: which sessions touched files matching a path
// substring. Backs the command palette's file drill-in (a File search result
// expands into this list in place — no dedicated /files page, by design).

const fileSessionsLimit = 50

type fileSessionDTO struct {
	SessionID   int64   `json:"sessionId"`
	Title       *string `json:"title"`
	ProjectSlug string  `json:"projectSlug"`
	Status      string  `json:"status"`
	StartedAt   string  `json:"startedAt"`
	Changes     int64   `json:"changes"`
	LastTouched string  `json:"lastTouched"`
}

type fileSessionsResponseDTO struct {
	Path     string           `json:"path"`
	Sessions []fileSessionDTO `json:"sessions"`
}

// GET /api/files/sessions?path=<substr>&project=<slug>
func (h *Handler) fileSessions(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		http.Error(w, `{"error":"missing path"}`, http.StatusBadRequest)
		return
	}
	project := r.URL.Query().Get("project")

	query := `
		SELECT s.id, s.title, p.slug, s.status, s.started_at,
		       COUNT(fc.id) AS changes, MAX(e.ts) AS last_touched
		FROM file_changes fc
		JOIN events e ON e.id = fc.event_id
		JOIN sessions s ON s.id = fc.session_id
		JOIN projects p ON p.id = s.project_id
		WHERE fc.file_path LIKE ? ESCAPE '\' AND s.hidden = 0 AND p.archived = 0`
	args := []any{likePattern(path)}
	if project != "" {
		query += ` AND p.slug = ?`
		args = append(args, project)
	}
	query += `
		GROUP BY s.id
		ORDER BY last_touched DESC
		LIMIT ?`
	args = append(args, fileSessionsLimit)

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()

	resp := fileSessionsResponseDTO{Path: path, Sessions: []fileSessionDTO{}}
	for rows.Next() {
		var fs fileSessionDTO
		if err := rows.Scan(&fs.SessionID, &fs.Title, &fs.ProjectSlug, &fs.Status,
			&fs.StartedAt, &fs.Changes, &fs.LastTouched); err != nil {
			writeErr(w, err)
			return
		}
		resp.Sessions = append(resp.Sessions, fs)
	}
	writeJSON(w, resp, rows.Err())
}
```

- [x] **Register the route.** In `internal/api/routes.go`, directly below the `GET /api/search` line from Task 2:

```go
	mux.HandleFunc("GET /api/files/sessions", h.fileSessions)
```

- [x] **Run — expect pass:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestFileSessions' -v
```
Expected: `--- PASS: TestFileSessions` with all four subtests.

- [x] **Full backend regression:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test ./...
```
Expected: all packages `ok`.

- [x] **Commit:**
```bash
git add tools/swarmery/internal/api/files.go tools/swarmery/internal/api/files_test.go tools/swarmery/internal/api/routes.go
git commit -m "feat(swarmery): reverse file lookup GET /api/files/sessions"
```

---

### Task 4: Typed API client — contract types + fetch functions

**Files:**
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api/types.ts` (append at end of file)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api.ts` (add imports to the type-import block at lines 5–28; append functions at end of file)

No unit-test runner exists in `web/` — the red/green gate for this task is the TypeScript compiler: Task 5's component imports these symbols, so writing Task 5 first would fail `tsc`. Within this task the gate is: `npx tsc --noEmit` passes after both edits.

- [x] **Add contract types.** Append to `web/src/api/types.ts`:

```ts
// --- global search (GET /api/search) + reverse file lookup ------------------

/** Go: searchSessionDTO — a session matched by title or git branch. */
export interface SearchSession {
  id: number;
  title: string | null;
  gitBranch: string | null;
  status: SessionStatus;
  startedAt: string;
  projectSlug: string;
  projectName: string | null;
}

/** Go: searchTurnDTO — snippet carries ⟦…⟧ highlight markers (never HTML). */
export interface SearchTurn {
  turnId: number;
  sessionId: number;
  sessionTitle: string | null;
  projectSlug: string;
  startedAt: string;
  role: TurnRole;
  /** Subagent that produced the turn; null = orchestrator. */
  agentName: string | null;
  snippet: string;
}

/** Go: searchFileDTO — a file path matched by substring, with session reach. */
export interface SearchFile {
  path: string;
  sessions: number;
  lastTouched: string;
}

/** Go: searchProjectDTO */
export interface SearchProject {
  id: number;
  slug: string;
  name: string | null;
}

/** Go: searchResponseDTO — GET /api/search grouped results. */
export interface SearchResponse {
  query: string;
  sessions: SearchSession[];
  turns: SearchTurn[];
  files: SearchFile[];
  projects: SearchProject[];
}

/** Go: fileSessionDTO — one session that touched a matching file. */
export interface FileSession {
  sessionId: number;
  title: string | null;
  projectSlug: string;
  status: SessionStatus;
  startedAt: string;
  changes: number;
  lastTouched: string;
}

/** Go: fileSessionsResponseDTO — GET /api/files/sessions. */
export interface FileSessionsResponse {
  path: string;
  sessions: FileSession[];
}
```

- [x] **Add client functions.** In `web/src/api.ts`: add `FileSessionsResponse` and `SearchResponse` to the alphabetized type-import block (after `DocMeta,` line 11 insert `FileSessionsResponse,`; after `ProjectsResponse,` line 20 insert nothing; after `SessionsResponse,` line 22 insert — correct alphabetical spots: `FileSessionsResponse` between `DocMeta` and `HealthResponse`; `SearchResponse` between `ProjectsResponse` and `SessionDetailResponse`). Then append at the end of the file:

```ts
// --- global search (Cmd+K palette) ---------------------------------------------

/**
 * GET /api/search — grouped global search (sessions / turns / files /
 * projects). Mock mode returns empty groups so the palette still renders its
 * static Navigation section offline.
 */
export function fetchSearch(q: string, project?: string, limit = 20): Promise<SearchResponse> {
  if (MOCK) {
    return Promise.resolve({ query: q, sessions: [], turns: [], files: [], projects: [] });
  }
  const qs = new URLSearchParams({ q, limit: String(limit) });
  if (project !== undefined && project !== '') qs.set('project', project);
  return get(`/api/search?${qs.toString()}`);
}

/** GET /api/files/sessions — sessions that touched files matching `path`. */
export function fetchFileSessions(path: string, project?: string): Promise<FileSessionsResponse> {
  if (MOCK) return Promise.resolve({ path, sessions: [] });
  const qs = new URLSearchParams({ path });
  if (project !== undefined && project !== '') qs.set('project', project);
  return get(`/api/files/sessions?${qs.toString()}`);
}
```

- [x] **Run — expect pass:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
```
Expected: exit 0, no diagnostics.

- [x] **Commit:**
```bash
git add tools/swarmery/web/src/api/types.ts tools/swarmery/web/src/api.ts
git commit -m "feat(swarmery): typed api client for global search + file lookup"
```

---

### Task 5: Command palette component

**Files:**
- Create: `/Volumes/Work/swarmery/tools/swarmery/web/src/components/CommandPalette.tsx`

Gate: `npx tsc --noEmit` (strict mode catches prop/typing mistakes; there is no component test runner in this repo — see Architecture).

- [x] **Create the component.** `web/src/components/CommandPalette.tsx` — overlay language copied from `DetachModal.tsx` (`fixed inset-0 z-50 bg-bg/70` scrim, `rounded-xl border border-line bg-surface` panel), tokens from `index.css` (brand amber highlight, ink scale, mono micro-labels):

```tsx
// Cmd+K command palette: global search overlay over GET /api/search plus a
// static client-side Navigation section. 150 ms debounced queries; results
// grouped Sessions / Messages / Files / Projects / Navigation; ↑/↓ + Enter
// navigates, Escape closes. Selecting a FILE result drills in place into the
// sessions that touched it (GET /api/files/sessions) — Escape or Backspace on
// an empty input backs out. No dedicated /files page by design (YAGNI): the
// palette IS the reverse-lookup surface.
//
// Snippets arrive with non-HTML ⟦…⟧ markers; <Snippet> splits on them and
// renders amber marks — transcript prose never touches innerHTML.

import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
} from 'react';
import { useNavigate } from 'react-router-dom';
import type {
  FileSession,
  SearchFile,
  SearchProject,
  SearchResponse,
  SearchSession,
  SearchTurn,
} from '../api/types';
import { fetchFileSessions, fetchSearch } from '../api';

interface NavEntry {
  label: string;
  to: string;
}

/** Static client-side navigation targets — always available, no fetch. */
const NAV_ENTRIES: NavEntry[] = [
  { label: 'Overview', to: '/' },
  { label: 'Sessions', to: '/sessions' },
  { label: 'Analytics', to: '/analytics' },
  { label: 'Approvals', to: '/approvals' },
  { label: 'Projects', to: '/projects' },
  { label: 'System', to: '/system' },
  { label: 'Docs', to: '/docs' },
];

type PaletteItem =
  | { kind: 'session'; session: SearchSession }
  | { kind: 'turn'; turn: SearchTurn }
  | { kind: 'file'; file: SearchFile }
  | { kind: 'project'; project: SearchProject }
  | { kind: 'nav'; nav: NavEntry }
  | { kind: 'fileSession'; fs: FileSession };

interface Section {
  title: string;
  items: PaletteItem[];
}

function sectionsFor(query: string, results: SearchResponse | null): Section[] {
  const q = query.trim().toLowerCase();
  const sections: Section[] = [];
  if (results !== null) {
    if (results.sessions.length > 0) {
      sections.push({
        title: 'Sessions',
        items: results.sessions.map((session) => ({ kind: 'session' as const, session })),
      });
    }
    if (results.turns.length > 0) {
      sections.push({
        title: 'Messages',
        items: results.turns.map((turn) => ({ kind: 'turn' as const, turn })),
      });
    }
    if (results.files.length > 0) {
      sections.push({
        title: 'Files',
        items: results.files.map((file) => ({ kind: 'file' as const, file })),
      });
    }
    if (results.projects.length > 0) {
      sections.push({
        title: 'Projects',
        items: results.projects.map((project) => ({ kind: 'project' as const, project })),
      });
    }
  }
  const nav = NAV_ENTRIES.filter((n) => q === '' || n.label.toLowerCase().includes(q));
  if (nav.length > 0) {
    sections.push({ title: 'Navigation', items: nav.map((n) => ({ kind: 'nav' as const, nav: n })) });
  }
  return sections;
}

export function CommandPalette({ onClose }: { onClose: () => void }): JSX.Element {
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResponse | null>(null);
  // File drill-in: non-null while listing the sessions that touched one path.
  const [filePath, setFilePath] = useState<string | null>(null);
  const [fileSessions, setFileSessions] = useState<FileSession[]>([]);
  const [active, setActive] = useState(0);
  const listRef = useRef<HTMLDivElement>(null);
  const reqSeq = useRef(0);

  // Debounced search (150 ms); stale responses dropped by sequence number.
  useEffect(() => {
    const q = query.trim();
    if (q === '') {
      setResults(null);
      setActive(0);
      return undefined;
    }
    const seq = ++reqSeq.current;
    const timer = setTimeout(() => {
      fetchSearch(q)
        .then((r) => {
          if (reqSeq.current === seq) {
            setResults(r);
            setActive(0);
          }
        })
        .catch(() => {
          if (reqSeq.current === seq) setResults(null);
        });
    }, 150);
    return () => clearTimeout(timer);
  }, [query]);

  const sections = useMemo<Section[]>(() => {
    if (filePath !== null) {
      if (fileSessions.length === 0) return [];
      return [
        {
          title: 'Sessions touching file',
          items: fileSessions.map((fs) => ({ kind: 'fileSession' as const, fs })),
        },
      ];
    }
    return sectionsFor(query, results);
  }, [filePath, fileSessions, query, results]);
  const flat = useMemo(() => sections.flatMap((s) => s.items), [sections]);

  function go(to: string): void {
    navigate(to);
    onClose();
  }

  function drillIntoFile(path: string): void {
    setFilePath(path);
    setFileSessions([]);
    setActive(0);
    fetchFileSessions(path)
      .then((r) => setFileSessions(r.sessions))
      .catch(() => setFileSessions([]));
  }

  function select(item: PaletteItem): void {
    switch (item.kind) {
      case 'session':
        go(`/sessions/${String(item.session.id)}`);
        break;
      case 'turn':
        go(`/sessions/${String(item.turn.sessionId)}`);
        break;
      case 'file':
        drillIntoFile(item.file.path);
        break;
      case 'project':
        go(`/projects/${String(item.project.id)}`);
        break;
      case 'nav':
        go(item.nav.to);
        break;
      case 'fileSession':
        go(`/sessions/${String(item.fs.sessionId)}`);
        break;
    }
  }

  function onKeyDown(e: ReactKeyboardEvent<HTMLInputElement>): void {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActive((i) => (flat.length === 0 ? 0 : (i + 1) % flat.length));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActive((i) => (flat.length === 0 ? 0 : (i - 1 + flat.length) % flat.length));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      const item = flat[active];
      if (item !== undefined) select(item);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      if (filePath !== null) setFilePath(null);
      else onClose();
    } else if (e.key === 'Backspace' && filePath !== null && query === '') {
      e.preventDefault();
      setFilePath(null);
    }
  }

  // Keep the active row visible while arrowing through a long list.
  useEffect(() => {
    listRef.current
      ?.querySelector(`[data-idx="${String(active)}"]`)
      ?.scrollIntoView({ block: 'nearest' });
  }, [active]);

  let idx = -1;
  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-bg/70 p-4 pt-[12vh]"
      role="dialog"
      aria-modal="true"
      aria-label="Search"
      onClick={onClose}
    >
      <div
        className="w-full max-w-xl overflow-hidden rounded-xl border border-line bg-surface"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-2 border-b border-line-soft px-3.5 py-2.5">
          {filePath !== null && (
            <span className="max-w-[40%] shrink-0 truncate rounded-[6px] border border-line-strong bg-surface2 px-1.5 py-0.5 font-mono text-[10.5px] text-brand">
              {filePath}
            </span>
          )}
          <input
            autoFocus
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={onKeyDown}
            placeholder={
              filePath !== null
                ? 'sessions touching this file…'
                : 'search sessions, messages, files…'
            }
            className="min-w-0 flex-1 bg-transparent font-mono text-[13px] text-ink outline-none"
          />
          <span className="shrink-0 font-mono text-[10px] text-ink-faint">esc</span>
        </div>

        <div ref={listRef} className="max-h-[52vh] overflow-y-auto py-1.5">
          {sections.length === 0 && (
            <div className="px-3.5 py-3 font-mono text-[11.5px] text-ink-faint">
              {filePath !== null ? 'no sessions touched this file' : 'no matches'}
            </div>
          )}
          {sections.map((section) => (
            <div key={section.title}>
              <div className="px-3.5 pt-2 pb-1 font-mono text-[10px] tracking-[0.12em] text-ink-faint uppercase">
                {section.title}
              </div>
              {section.items.map((item) => {
                idx += 1;
                const i = idx;
                return (
                  <button
                    key={`${section.title}-${String(i)}`}
                    type="button"
                    data-idx={i}
                    onClick={() => select(item)}
                    onMouseMove={() => setActive(i)}
                    className={`flex w-full items-baseline gap-2 px-3.5 py-1.5 text-left ${
                      i === active ? 'bg-surface2' : ''
                    }`}
                  >
                    <ItemRow item={item} />
                  </button>
                );
              })}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function ItemRow({ item }: { item: PaletteItem }): JSX.Element {
  switch (item.kind) {
    case 'session':
      return (
        <>
          <span className="truncate text-[13px] text-ink">
            {item.session.title ?? item.session.gitBranch ?? `session #${String(item.session.id)}`}
          </span>
          <span className="ml-auto shrink-0 font-mono text-[10.5px] text-ink-faint">
            {item.session.projectSlug} · {item.session.startedAt.slice(0, 10)}
          </span>
        </>
      );
    case 'turn':
      return (
        <>
          <span className="shrink-0 font-mono text-[10px] text-ink-faint uppercase">
            {item.turn.agentName ?? item.turn.role}
          </span>
          <span className="truncate text-[12.5px] text-ink-2">
            <Snippet text={item.turn.snippet} />
          </span>
          <span className="ml-auto shrink-0 font-mono text-[10.5px] text-ink-faint">
            {item.turn.sessionTitle ?? item.turn.projectSlug}
          </span>
        </>
      );
    case 'file':
      return (
        <>
          <span className="truncate font-mono text-[12px] text-ink">{item.file.path}</span>
          <span className="ml-auto shrink-0 font-mono text-[10.5px] text-ink-faint">
            {String(item.file.sessions)} session{item.file.sessions === 1 ? '' : 's'} ❯
          </span>
        </>
      );
    case 'project':
      return (
        <>
          <span className="truncate text-[13px] text-ink">
            {item.project.name ?? item.project.slug}
          </span>
          <span className="ml-auto shrink-0 font-mono text-[10.5px] text-ink-faint">project</span>
        </>
      );
    case 'nav':
      return (
        <>
          <span className="truncate text-[13px] text-ink">{item.nav.label}</span>
          <span className="ml-auto shrink-0 font-mono text-[10.5px] text-ink-faint">
            {item.nav.to}
          </span>
        </>
      );
    case 'fileSession':
      return (
        <>
          <span className="truncate text-[13px] text-ink">
            {item.fs.title ?? `session #${String(item.fs.sessionId)}`}
          </span>
          <span className="ml-auto shrink-0 font-mono text-[10.5px] text-ink-faint">
            {String(item.fs.changes)} change{item.fs.changes === 1 ? '' : 's'} ·{' '}
            {item.fs.lastTouched.slice(0, 10)}
          </span>
        </>
      );
  }
}

/** Renders a server snippet, mapping ⟦…⟧ highlight markers to amber marks. */
function Snippet({ text }: { text: string }): JSX.Element {
  const parts = text.split(/⟦(.*?)⟧/g);
  return (
    <>
      {parts.map((part, i) =>
        i % 2 === 1 ? (
          <span key={i} className="rounded-[3px] bg-amber/20 px-0.5 text-brand">
            {part}
          </span>
        ) : (
          <span key={i}>{part}</span>
        ),
      )}
    </>
  );
}
```

- [x] **Run — expect pass:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
```
Expected: exit 0. (The component compiles standalone; it is intentionally unused until Task 6 — `noUnusedLocals` applies to file-locals only, an un-imported module is fine.)

- [x] **Commit:**
```bash
git add tools/swarmery/web/src/components/CommandPalette.tsx
git commit -m "feat(swarmery): command palette component (grouped search + file drill-in)"
```

---

### Task 6: Wire Cmd+K into the app shell

**Files:**
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/App.tsx` (imports at lines 12–19; state at line 51; header at lines 114–146; mount before line 215's closing `</div>`)

- [x] **Add the global keyboard listener + palette state.** In `App.tsx`:

1. Line 15–16 — extend imports:
```tsx
import { fetchApprovals, fetchDocs, fetchStatsOverview, MOCK } from './api';
import { CommandPalette } from './components/CommandPalette';
import { NewProjectButton } from './components/NewProjectButton';
```

2. After the `pendingIds` state declaration (line 51), add:
```tsx
  const [paletteOpen, setPaletteOpen] = useState(false);
```

3. After the docs `useEffect` (below line 59), add the global listener (Cmd+K on macOS, Ctrl+K elsewhere; toggle so a second press closes):
```tsx
  // Global Cmd+K / Ctrl+K → command palette. Window-level so it works from
  // any focused element; preventDefault stops the browser's own search-bar
  // focus shortcut.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent): void => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setPaletteOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);
```

- [x] **Add the discoverability button to the header and mount the palette.** In the `<header>` (lines 114–146):

1. Insert a search button between the breadcrumb span (ends line 121) and the `{!MOCK && …}` block (line 123). It takes over the `ml-auto` push:
```tsx
        <button
          type="button"
          onClick={() => setPaletteOpen(true)}
          className="ml-auto hidden items-center gap-2 rounded-lg border border-line bg-field px-2.5 py-1 font-mono text-[10.5px] text-ink-faint transition-colors hover:border-line-strong hover:text-ink-dim sm:flex"
        >
          search <span className="rounded-[4px] border border-line-strong px-1">⌘K</span>
        </button>
```

2. Line 124 — the NewProjectButton wrapper loses its `ml-auto` (the search button owns it now):
```tsx
          <span className="ml-3">
            <NewProjectButton />
          </span>
```

3. Line 129 — the daemon-status span no longer needs the conditional margin; replace
```tsx
          className={`flex items-center gap-1.5 font-mono text-[10.5px] text-ink-dim ${MOCK ? 'ml-auto' : 'ml-3'}`}
```
with
```tsx
          className="ml-3 flex items-center gap-1.5 font-mono text-[10.5px] text-ink-dim"
```

4. Mount the palette just before the app-shell's closing `</div>` (after the mobile `</nav>` at line 213):
```tsx
      {paletteOpen && <CommandPalette onClose={() => setPaletteOpen(false)} />}
```

- [x] **Run — expect pass:**
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit && npm run build
```
Expected: type-check clean, vite build succeeds.

- [x] **Smoke-check in mock mode** (no daemon needed — palette must open on Cmd+K, show the Navigation section, filter it while typing, arrow-navigate, Enter routes, Escape closes):
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && VITE_MOCK=1 npm run dev
# open http://localhost:5173, press Cmd+K, type "ana", Enter → /analytics
```

- [ ] **End-to-end check against the real daemon** (optional but recommended: full FTS path):
```bash
cd /Volumes/Work/swarmery/tools/swarmery && make build && ./bin/swarmery serve
# open http://localhost:7777, Cmd+K, search a word from a recent session's
# transcript → Messages group shows amber-highlighted snippets; search a file
# name → Files group; Enter on a file → sessions list; Enter → session detail.
```

- [x] **Commit:**
```bash
git add tools/swarmery/web/src/App.tsx
git commit -m "feat(swarmery): wire Cmd+K command palette into the app shell"
```

---

## Post-implementation checklist

- [x] `cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test ./...` — green.
- [x] `cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build` — green (this is exactly what `.github/workflows/swarmery-ci.yml` runs).
- [x] Existing DBs: on first `serve` after upgrade, migration 0012 backfills `turns_fts` from all existing turns in one transactional pass — no offset reset, no re-ingest needed (unlike 0010).
