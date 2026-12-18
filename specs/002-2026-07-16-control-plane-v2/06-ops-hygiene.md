# Ops Hygiene (Pagination, Retention, Export, Outcomes) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

## Goal

Four independent, individually shippable features on the swarmery control plane (`tools/swarmery`):

1. **Cursor pagination** for `GET /api/sessions` (keyset, default limit 100, max 500) + infinite scroll on the Sessions page.
2. **Session outcomes**: a manual `success | fail | abandoned` verdict per session, set via `PATCH /api/sessions/{id}`, shown as chips on the detail header and a glyph in the list, and surfaced as a per-agent success-rate column in the analytics breakdown.
3. **CSV export**: `?format=csv` on `/api/stats/timeseries` and `/api/stats/breakdown` + Export CSV buttons on the Analytics page.
4. **Retention**: a `swarmery prune --older-than Nd [--dry-run]` subcommand that rolls up per-day/per-project aggregates of old sessions into the (currently unpopulated) `daily_rollups` table, deletes their `events`/`file_changes`/`turns`, keeps the session header rows (`pruned=1`), VACUUMs — and an analytics union so pruned days keep contributing to cost/tokens series.

## Architecture

**Pagination.** `GET /api/sessions` keeps its filters (`project`, `status`) and gains `limit`/`cursor`. The order becomes `(started_at DESC, id DESC)` — the `id` tiebreak makes the keyset stable for same-second sessions. The cursor is `base64url("<started_at>|<id>")` of the last returned row; the WHERE predicate is `(started_at < ? OR (started_at = ? AND id < ?))`. The response becomes an **envelope always**: `{"sessions": [...], "nextCursor": "…"|null}` (default-limit chosen over legacy bare-array compat — the frontend is ours and every consumer is updated in this plan: `Sessions.tsx`, `Overview.tsx`, `Approvals.tsx`, `mock/data.ts`, and five Go tests that decode the bare array today). `nextCursor` is produced by querying `limit+1` rows and trimming. WS live updates need no protocol change: `applySessionMessage` already upserts by id and prepends unknown sessions; the loaded window stays newest-first, and `onReconnect` re-fetches page 1 (documented, simplest-correct).

**Outcomes.** Migration `0014_session_pruned.sql` adds BOTH new sessions columns (`pruned`, `outcome`) in one file — it lands with the outcomes task (Task 3) and the prune tasks reuse it. `PATCH /api/sessions/{id}` accepts `{"outcome": "success"|"fail"|"abandoned"|null}` (null clears). The existing `DELETE /api/sessions/{id}` soft-hide is **untouched** — PATCH is added alongside, same `requireLocalOrigin` hardening. `outcome` is added to the shared `sessionSelect` projection + `scanSession`, so the list, the detail, AND the WS `session_updated` frames (ws.go:152 uses the same pair) all carry it with one change.

**Success rate (pivot choice — decision).** Per-agent session attribution **is** cleanly available: `turns.agent_name` exists since migration 0010 and is already the source of exact per-agent $ (`agentTurnTotals` in analytics.go). So the success-rate column is implemented for **pivot=agent** as specced: `success / (success + fail)` over sessions that (a) carry any outcome in `('success','fail')` and (b) contain turns of that agent (folded by the existing `agentKey`, `NULL agent_name` = "main") within the range. `abandoned` is excluded from the denominator (it is a "don't count me" verdict). pivot=project is NOT added (no gold-plating); model/skill stay null.

**CSV.** Both stats handlers compute their DTO exactly as today, then branch on `?format=csv`: a shared `internal/api/export_csv.go` renders the same payload with `Content-Type: text/csv` and `Content-Disposition: attachment; filename="swarmery-<kind>-<YYYY-MM-DD>.csv"`. No second aggregation path to keep in sync.

**Retention.** New package `internal/prune`. The candidate set is one shared SQL fragment (`pruned = 0 AND ended_at IS NOT NULL AND ended_at < cutoff`) embedded in every count/rollup/delete so they can never disagree. Rollup grain: **(local day, project_id), agent_id NULL** — day bucketing uses SQLite `date(x,'localtime')`, which matches the Go `time.Local` folding in analytics.go on the same host. Tokens/cost bucket by the turn's day, tool_calls/errors by the event's day, session counts by the session's start day; a `keys` UNION + LEFT JOINs merges the three grains into `daily_rollups` rows. Re-runs are safe: pruned sessions leave the candidate set, and **all readers SUM over daily_rollups**, so multiple accumulated rows per `(day, project)` (the PK with a NULL `agent_id` does not dedupe — SQLite NULLs are distinct) are correct by construction. Deletes run in FK-safe order (`permission_requests.event_id → NULL`, then `file_changes`, `events`, `turns`), the session rows get `pruned = 1`, the transaction commits, then `VACUUM` runs outside it.

**Analytics-over-rollups scoping (decision, stated honestly).** `daily_rollups` carries no model/agent/skill dimension (agent_id stays NULL per the per-project rollup design), so pruned days can ONLY be reconstructed at the per-project grain. Therefore:
- `timeseries` `metric=cost|tokens` × `group=project` → exact union (rollup rows folded into the same accumulator by `dr.index[day]`).
- `breakdown` `by=project` → exact union (cost/tokens/sessions merged, re-ranked).
- `group=model|agent`, `by=model|agent|skill`, and `metric=runs` **cannot** be served from rollups — those responses set the already-reserved `approx: true` flag whenever the requested range overlaps rolled-up days, so the UI badge (`TimeseriesResp.approx`, frozen in types.ts) is honest instead of silently under-reporting. The matrix endpoint is left as-is (documented limitation).
- Caveat to document in code: `swarmery backfill --rebuild-text` replays transcripts from byte 0 and would re-insert pruned turns/events (dedup keys don't survive the delete). Acceptable — rebuild-text is an explicit repair tool; the next `prune` run re-collapses them (candidate sessions with `pruned=1` are skipped, so re-inserted rows of already-pruned sessions are only removed if `pruned` is reset — noted in the package doc as the one known interaction).

**Migration numbering.** Current migrations end at 0011; numbers 0012/0013 are reserved by earlier plans in this control-plane-v2 series. This plan uses **0014** as specced — the runner (`internal/store/migrate.go`) sorts by filename and tolerates gaps, so 0014 applies cleanly whether or not 0012/0013 have landed.

**Frontend verification (reality check).** `web/package.json` has **no test runner** (scripts: dev/build/preview/screenshots only; React is 18.3.1). TDD applies to the Go backend; every frontend step is verified with `cd web && npm run build` (`tsc --noEmit && vite build`).

## Tech Stack

- Go 1.2x, `net/http` ServeMux (method+path patterns), `modernc.org/sqlite` (single-conn pool, WAL), own migration runner (`internal/store/migrate.go`), stdlib `encoding/csv`, `encoding/base64`.
- Tests: stdlib `testing` + `httptest` against a real temp SQLite DB (pattern: `analyticsServer`, `hideTestServer`); helpers `getJSON` (server_test.go:44), `getRaw` (archive_scope_test.go:61), `doJSON` (system_write_test.go:90).
- Web: React 18.3 + TypeScript strict, react-router 7, Tailwind 4, recharts; typed client in `web/src/api.ts`, frozen contract in `web/src/api/types.ts` (additive changes only, annotated).
- All commands run from `/Volumes/Work/swarmery/tools/swarmery`.

## File Structure

| File | Change | Responsibility |
| --- | --- | --- |
| `internal/api/handlers.go` | Modify (listSessions 376–412, sessionSelect 338–374, sessionDTO 76–114, scanSession 535–551) | Envelope + keyset pagination; `outcome` in the shared projection |
| `internal/api/sessions_page_test.go` | Create | Pagination TDD: envelope, cursor walk, tiebreak, limit validation, bad cursor |
| `internal/api/server_test.go` | Modify (~62–86) | Decode the new envelope |
| `internal/api/session_hide_test.go` | Modify (46–58) | `sessionsListLen` decodes the envelope |
| `internal/api/archive_scope_test.go` | Modify (76–86) | Envelope decode |
| `internal/api/sessions_agg_test.go` | Modify (58–60, ~105–110) | Envelope decode |
| `internal/api/tasks_test.go` | Modify (114–120) | Envelope decode |
| `internal/store/migrations/0014_session_pruned.sql` | Create | `sessions.pruned` + `sessions.outcome` (one file, lands with Task 3) |
| `internal/api/session_patch.go` | Create | `PATCH /api/sessions/{id}` — outcome writes |
| `internal/api/session_patch_test.go` | Create | Outcome TDD: set/clear/validate/404 |
| `internal/api/routes.go` | Modify (~61) | Register the PATCH route next to the DELETE soft-hide |
| `internal/api/analytics.go` | Modify (breakdownRow 308–317, breakdownTurns 349–395, breakdownAgent 513–563, statsTimeseries 160–304, statsBreakdown 320–345) | success_rate; CSV branch; rollup union + approx flag |
| `internal/api/analytics_outcome_test.go` | Create | Success-rate TDD |
| `internal/api/export_csv.go` | Create | CSV renderers + download headers |
| `internal/api/export_csv_test.go` | Create | CSV TDD (headers, disposition, rows) |
| `internal/api/analytics_rollup_test.go` | Create | Rollup-union TDD (timeseries/breakdown/approx) |
| `internal/prune/prune.go` | Create | Retention engine: counts, rollup insert, FK-safe deletes, VACUUM |
| `internal/prune/prune_test.go` | Create | Prune TDD: dry-run, rollup values, deletes, idempotency |
| `cmd/swarmery/main.go` | Modify (switch 51–87, usage 93–122) | `prune` subcommand + `parseRetentionDays` |
| `cmd/swarmery/prune_cli_test.go` | Create | `parseRetentionDays` table test |
| `web/src/api/types.ts` | Modify (Session 145–188, SessionsResponse 255–256, BreakdownRow 371–381) | `SessionsPage`, `SessionOutcome`, `Session.outcome`, `BreakdownRow.success_rate` (all additive) |
| `web/src/api.ts` | Modify (fetchSessions 136–143) + add | Page options; `patchSessionOutcome` |
| `web/src/mock/data.ts` | Modify (sessions() 1144–1153) | Envelope in mock mode |
| `web/src/pages/Overview.tsx` | Modify (541–548) | Unwrap `.sessions` |
| `web/src/pages/Approvals.tsx` | Modify (413–418) | Unwrap `.sessions` |
| `web/src/pages/Sessions.tsx` | Modify (238–397) | Infinite scroll (IntersectionObserver sentinel), page merge, WS preserved |
| `web/src/components/OutcomePicker.tsx` | Create | ✓/✗/⊘ chip group + shared glyph map |
| `web/src/pages/SessionDetail.tsx` | Modify (header ~226–248) | Outcome chips in the header |
| `web/src/components/SessionCard.tsx` | Modify (stacked header ~108–118, flat row ~186–196) | Outcome glyph in list rows |
| `web/src/pages/Analytics.tsx` | Modify (BreakdownPanel 456–504, screen 658–708) | success-rate column; Export CSV buttons |
| `README.md` (tools/swarmery) | Modify | Document `swarmery prune` |

---

## Task 1: Cursor pagination — backend

**Files:**
- Create: `internal/api/sessions_page_test.go`
- Modify: `internal/api/handlers.go` (imports 1–14; listSessions 376–412; new DTO/helpers next to sessionDTO)
- Modify: `internal/api/server_test.go` (~62–90), `internal/api/session_hide_test.go` (46–58), `internal/api/archive_scope_test.go` (76–86), `internal/api/sessions_agg_test.go` (58–60 and the fixture test ~105–110), `internal/api/tasks_test.go` (114–120)

- [x] **Write the failing test** — create `internal/api/sessions_page_test.go`:

```go
package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// pageSession is the thin projection the pagination tests need.
type pageSession struct {
	ID          int64  `json:"id"`
	SessionUUID string `json:"sessionUuid"`
	StartedAt   string `json:"startedAt"`
}

// pageEnvelope mirrors sessionsPageDTO.
type pageEnvelope struct {
	Sessions   []pageSession `json:"sessions"`
	NextCursor *string       `json:"nextCursor"`
}

// pageServer plants 7 sessions: five with distinct start times plus two
// sharing one timestamp, so the (started_at, id) keyset tiebreak is exercised.
func pageServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "page.db"))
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
	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen) VALUES
		(1, '/work/p', '-work-p', 'P', '2026-07-01T00:00:00Z')`)
	for i := 1; i <= 5; i++ {
		mustExec(fmt.Sprintf(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at)
			VALUES (%d, 1, 'u%d', 'completed', '2026-07-%02dT10:00:00.000Z')`, i, i, i))
	}
	// 6 and 7 share a start time: DESC order must yield 7 before 6 (id DESC).
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at) VALUES
		(6, 1, 'u6', 'completed', '2026-07-06T10:00:00.000Z'),
		(7, 1, 'u7', 'completed', '2026-07-06T10:00:00.000Z')`)

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestSessionsEnvelopeDefault(t *testing.T) {
	srv := pageServer(t)
	var page pageEnvelope
	getJSON(t, srv.URL+"/api/sessions", &page)
	if len(page.Sessions) != 7 {
		t.Fatalf("sessions = %d, want 7", len(page.Sessions))
	}
	if page.NextCursor != nil {
		t.Errorf("nextCursor = %q, want null (fewer rows than the default limit)", *page.NextCursor)
	}
}

func TestSessionsCursorWalk(t *testing.T) {
	srv := pageServer(t)
	var got []int64
	url := srv.URL + "/api/sessions?limit=3"
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("cursor walk did not terminate")
		}
		var page pageEnvelope
		getJSON(t, url, &page)
		if len(page.Sessions) > 3 {
			t.Fatalf("page size = %d, want <= 3", len(page.Sessions))
		}
		for _, s := range page.Sessions {
			got = append(got, s.ID)
		}
		if page.NextCursor == nil {
			break
		}
		url = srv.URL + "/api/sessions?limit=3&cursor=" + *page.NextCursor
	}
	want := []int64{7, 6, 5, 4, 3, 2, 1} // started_at DESC, id DESC tiebreak; no dupes, no gaps
	if len(got) != len(want) {
		t.Fatalf("walked ids = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("walked ids = %v, want %v", got, want)
		}
	}
}

func TestSessionsLimitValidation(t *testing.T) {
	srv := pageServer(t)
	for _, q := range []string{"limit=0", "limit=-2", "limit=abc"} {
		resp, err := http.Get(srv.URL + "/api/sessions?" + q)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", q, resp.StatusCode)
		}
	}
	// Over-max clamps to 500 instead of erroring.
	var page pageEnvelope
	getJSON(t, srv.URL+"/api/sessions?limit=9999", &page)
	if len(page.Sessions) != 7 {
		t.Errorf("clamped limit: sessions = %d, want 7", len(page.Sessions))
	}
}

func TestSessionsBadCursor(t *testing.T) {
	srv := pageServer(t)
	resp, err := http.Get(srv.URL + "/api/sessions?cursor=%21%21not-base64")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad cursor: status = %d, want 400", resp.StatusCode)
	}
}
```

- [x] **Run and watch it fail**: `cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestSessions(EnvelopeDefault|CursorWalk|LimitValidation|BadCursor)'` — expect FAIL: `getJSON` decode error `json: cannot unmarshal array into Go value of type api.pageEnvelope` (the handler still returns a bare array).

- [x] **Implement** — in `internal/api/handlers.go`, add `"encoding/base64"` and `"fmt"` to the imports (lines 3–14), then insert immediately above `listSessions` (line 376):

```go
// sessionsPageDTO is the GET /api/sessions envelope (ops-hygiene wave):
// keyset pagination over (started_at DESC, id DESC). nextCursor is null on
// the last page.
type sessionsPageDTO struct {
	Sessions   []sessionDTO `json:"sessions"`
	NextCursor *string      `json:"nextCursor"`
}

const (
	defaultSessionsLimit = 100
	maxSessionsLimit     = 500
)

// encodeSessionCursor packs the keyset position (started_at, id) of the last
// returned row into an opaque URL-safe token.
func encodeSessionCursor(startedAt string, id int64) string {
	return base64.URLEncoding.EncodeToString([]byte(startedAt + "|" + strconv.FormatInt(id, 10)))
}

// decodeSessionCursor is the inverse of encodeSessionCursor. Any malformed
// token is a client error (400), never a 500.
func decodeSessionCursor(cursor string) (startedAt string, id int64, err error) {
	raw, err := base64.URLEncoding.DecodeString(cursor)
	if err != nil {
		return "", 0, fmt.Errorf("invalid cursor")
	}
	startedAt, idStr, ok := strings.Cut(string(raw), "|")
	if !ok || startedAt == "" {
		return "", 0, fmt.Errorf("invalid cursor")
	}
	id, err = strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return "", 0, fmt.Errorf("invalid cursor")
	}
	return startedAt, id, nil
}
```

  and REPLACE the whole `listSessions` (lines 376–412) with:

```go
// GET /api/sessions?project=<slug|id>&status=<status>&limit=<n>&cursor=<opaque>
//
// Keyset pagination: rows are ordered by (started_at DESC, id DESC); the
// cursor is the opaque position of the last row of the previous page. The
// response is ALWAYS the {sessions, nextCursor} envelope (default limit 100,
// max 500); nextCursor is null on the last page.
func (h *Handler) listSessions(w http.ResponseWriter, r *http.Request) {
	limit := defaultSessionsLimit
	if q := r.URL.Query().Get("limit"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 {
			http.Error(w, `{"error":"invalid limit"}`, http.StatusBadRequest)
			return
		}
		if n > maxSessionsLimit {
			n = maxSessionsLimit
		}
		limit = n
	}

	// Soft-hidden sessions (DELETE /api/sessions/{id}) never appear in the list;
	// they remain reachable by direct id (getSession) so the hide is reversible.
	// Sessions of ARCHIVED projects are excluded too — archiving a project hides
	// it everywhere (list/analytics/overview), while its rows stay reachable by
	// direct id and reappear if the project is restored.
	query := sessionSelect + ` WHERE s.hidden = 0 AND p.archived = 0`
	args := []any{}
	if project := r.URL.Query().Get("project"); project != "" {
		query += ` AND (p.slug = ? OR CAST(p.id AS TEXT) = ?)`
		args = append(args, project, project)
	}
	if status := r.URL.Query().Get("status"); status != "" {
		query += ` AND s.status = ?`
		args = append(args, status)
	}
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		startedAt, id, err := decodeSessionCursor(cursor)
		if err != nil {
			http.Error(w, `{"error":"invalid cursor"}`, http.StatusBadRequest)
			return
		}
		query += ` AND (s.started_at < ? OR (s.started_at = ? AND s.id < ?))`
		args = append(args, startedAt, startedAt, id)
	}
	// limit+1 probes for a next page without a COUNT query.
	query += ` ORDER BY s.started_at DESC, s.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()

	sessions := []sessionDTO{}
	for rows.Next() {
		var s sessionDTO
		if err := scanSession(rows.Scan, &s); err != nil {
			writeErr(w, err)
			return
		}
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, err)
		return
	}

	page := sessionsPageDTO{Sessions: sessions}
	if len(sessions) > limit {
		page.Sessions = sessions[:limit]
		last := page.Sessions[limit-1]
		c := encodeSessionCursor(last.StartedAt, last.ID)
		page.NextCursor = &c
	}
	writeJSON(w, page, nil)
}
```

- [x] **Update the five pre-envelope tests** (they decode a bare array today):
  - `internal/api/session_hide_test.go` (46–58) — replace the body of `sessionsListLen`:

```go
// sessionsListLen GETs /api/sessions and returns the envelope's list length.
func sessionsListLen(t *testing.T, base string) int {
	t.Helper()
	resp, err := http.Get(base + "/api/sessions")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var page struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	return len(page.Sessions)
}
```

  - `internal/api/archive_scope_test.go` (76–86) — in `TestArchivedProjectExcludedFromSessionsList`:

```go
	var page struct {
		Sessions []map[string]any `json:"sessions"`
	}
	getRaw(t, srv.URL+"/api/sessions", &page)
	list := page.Sessions
	if len(list) != 1 {
		t.Fatalf("sessions list len = %d, want 1 (archived project's session hidden)", len(list))
	}
	if list[0]["projectSlug"] != "keep" {
		t.Errorf("remaining session project = %v, want keep", list[0]["projectSlug"])
	}
```

  - `internal/api/sessions_agg_test.go` — at BOTH call sites (~line 59 and ~line 107) replace `var sessions []sessionAgg` + `getJSON(t, srv.URL+"/api/sessions", &sessions)` with:

```go
	var page struct {
		Sessions []sessionAgg `json:"sessions"`
	}
	getJSON(t, srv.URL+"/api/sessions", &page)
	sessions := page.Sessions
```

  - `internal/api/tasks_test.go` (~114–120) — in `TestSessionTaskAttribution`:

```go
	var page struct {
		Sessions []map[string]any `json:"sessions"`
	}
	getJSON(t, srv.URL+"/api/sessions", &page)
	sessions := page.Sessions
```

  - `internal/api/server_test.go` (~62–90) — in `TestEndpoints`, replace the two list decodes:

```go
	var page struct {
		Sessions []map[string]any `json:"sessions"`
	}
	getJSON(t, srv.URL+"/api/sessions", &page)
	sessions := page.Sessions
	if len(sessions) != 1 {
		t.Fatalf("sessions = %d, want 1", len(sessions))
	}

	// Filters narrow correctly.
	var filtered struct {
		Sessions []map[string]any `json:"sessions"`
	}
	getJSON(t, srv.URL+"/api/sessions?status=active", &filtered)
	if len(filtered.Sessions) != 0 {
		t.Errorf("active sessions = %d, want 0 (fixture is completed)", len(filtered.Sessions))
	}
	getJSON(t, srv.URL+"/api/sessions?status=completed", &filtered)
	if len(filtered.Sessions) != 1 {
		t.Errorf("completed sessions = %d, want 1", len(filtered.Sessions))
	}
```

  (the later `sessions[0]["id"]` / `sessions[0]["sessionUuid"]` lines keep working via the new `sessions` local).

- [x] **Run the whole backend suite**: `cd /Volumes/Work/swarmery/tools/swarmery && go test ./...` — expect PASS.
- [x] **Commit**: `git add -A tools/swarmery && git commit -m "feat(swarmery): cursor pagination for GET /api/sessions (keyset envelope)"`

---

## Task 2: Cursor pagination — frontend infinite scroll

**Files:**
- Modify: `web/src/api/types.ts` (SessionsResponse, lines 252–256)
- Modify: `web/src/api.ts` (fetchSessions, lines 136–143 + imports 5–28)
- Modify: `web/src/mock/data.ts` (sessions(), lines 1144–1153)
- Modify: `web/src/pages/Overview.tsx` (loadSessions, 541–548)
- Modify: `web/src/pages/Approvals.tsx` (session attribution effect, 413–418)
- Modify: `web/src/pages/Sessions.tsx` (238–397)

- [x] In `web/src/api/types.ts`, replace line 255–256 (`/** GET /api/sessions… */ export type SessionsResponse = Session[];`) with:

```ts
/**
 * GET /api/sessions?project=&status=&limit=&cursor= — keyset-paginated
 * envelope (ops-hygiene wave; additive contract change resolved at
 * integration: the bare array became this envelope, all consumers updated).
 */
export interface SessionsPage {
  sessions: Session[];
  /** Opaque keyset cursor for the next page; null on the last page. */
  nextCursor: string | null;
}
export type SessionsResponse = SessionsPage;
```

- [x] In `web/src/api.ts`, replace `fetchSessions` (136–143) with (the `SessionsResponse` import already covers the type):

```ts
export interface SessionPageOpts {
  /** Server default 100, max 500. */
  limit?: number;
  /** nextCursor of the previous page. */
  cursor?: string;
}

export function fetchSessions(
  filters: SessionFilters = {},
  page: SessionPageOpts = {},
): Promise<SessionsResponse> {
  if (MOCK) return mockApi.sessions(filters);
  const qs = new URLSearchParams();
  if (filters.project !== undefined) qs.set('project', filters.project);
  if (filters.status !== undefined) qs.set('status', filters.status);
  if (page.limit !== undefined) qs.set('limit', String(page.limit));
  if (page.cursor !== undefined) qs.set('cursor', page.cursor);
  const query = qs.toString();
  return get(`/api/sessions${query === '' ? '' : `?${query}`}`);
}
```

- [x] In `web/src/mock/data.ts` (1144–1153), make the mock return the envelope:

```ts
  async sessions(filters: MockFilters = {}): Promise<SessionsResponse> {
    await delay(150);
    const sessions = mockSessions
      .filter((s) => {
        if (filters.project !== undefined && filters.project !== s.projectSlug) return false;
        if (filters.status !== undefined && filters.status !== s.status) return false;
        return true;
      })
      .map((s) => ({ ...s }));
    return { sessions, nextCursor: null };
  },
```

- [x] In `web/src/pages/Overview.tsx` (541–548), unwrap the envelope:

```ts
  const loadSessions = useCallback((): void => {
    fetchSessions()
      .then((page) => {
        setSessions(page.sessions);
        setError(null);
      })
      .catch((e: unknown) => setError(String(e)));
  }, []);
```

- [x] In `web/src/pages/Approvals.tsx` (413–418), unwrap the envelope:

```ts
  useEffect(() => {
    if (requests === null || requests.length === 0 || sessions !== null) return;
    fetchSessions()
      .then((page) => setSessions(page.sessions))
      .catch(() => setSessions([]));
  }, [requests, sessions]);
```

- [x] In `web/src/pages/Sessions.tsx`, wire infinite scroll. Add near the top (after `SEARCH_DEBOUNCE_MS`):

```ts
const PAGE_LIMIT = 100;
```

  Inside `Sessions()` replace the state + `load` block (lines 244–278) with:

```tsx
  const [sessions, setSessions] = useState<Session[] | null>(null);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [nowById, setNowById] = useState<Record<number, string>>({});
  const loadingMoreRef = useRef(false);
  const sentinelRef = useRef<HTMLDivElement>(null);

  // Title search: raw input + a ~150ms-debounced lowercase query.
  const [search, setSearch] = useState('');
  const [query, setQuery] = useState('');
  useEffect(() => {
    const t = setTimeout(() => setQuery(search.trim().toLowerCase()), SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(t);
  }, [search]);

  useEffect(() => {
    fetchProjects()
      .then(setProjects)
      .catch(() => setProjects([])); // dropdown degrades to "all projects"
  }, []);

  // First page — also the WS-reconnect refetch: the live socket keeps the
  // loaded window fresh in between, so resetting to page 1 on reconnect is
  // the simplest correct behaviour (older pages reload on scroll).
  const load = useCallback((): void => {
    const filters: { project?: string } = {};
    if (project !== null) filters.project = project;
    fetchSessions(filters, { limit: PAGE_LIMIT })
      .then((page) => {
        setSessions(page.sessions);
        setNextCursor(page.nextCursor);
        setError(null);
      })
      .catch((e: unknown) => setError(String(e)));
  }, [project]);

  useEffect(() => {
    setSessions(null);
    setNextCursor(null);
    load();
  }, [load]);

  // Next page: append, dedup by id (a WS prepend may already hold a row).
  const loadMore = useCallback((): void => {
    if (nextCursor === null || loadingMoreRef.current) return;
    loadingMoreRef.current = true;
    const filters: { project?: string } = {};
    if (project !== null) filters.project = project;
    fetchSessions(filters, { limit: PAGE_LIMIT, cursor: nextCursor })
      .then((page) => {
        setSessions((prev) => {
          const seen = new Set((prev ?? []).map((s) => s.id));
          return [...(prev ?? []), ...page.sessions.filter((s) => !seen.has(s.id))];
        });
        setNextCursor(page.nextCursor);
      })
      .catch((e: unknown) => setError(String(e)))
      .finally(() => {
        loadingMoreRef.current = false;
      });
  }, [nextCursor, project]);

  // Infinite scroll: a sentinel row after the last day group fetches the next
  // page while one exists (rootMargin prefetches before it is visible).
  useEffect(() => {
    const el = sentinelRef.current;
    if (el === null || nextCursor === null) return undefined;
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) loadMore();
      },
      { rootMargin: '400px' },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [nextCursor, loadMore]);
```

  The existing `matchesProject` / `onMessage` / `useLiveUpdates(onMessage, load)` blocks stay EXACTLY as they are (280–305): `applySessionMessage` merges WS-updated sessions into the loaded pages by id and prepends new sessions; `load` on reconnect resets to page 1. Update the chip-count comment (306–307) to note counts cover the **loaded** pages. Finally, render the sentinel after the day groups — after the closing `))}` of `groups.map` (line 394), insert:

```tsx
      {nextCursor !== null && (
        <div ref={sentinelRef} className="py-6 text-center font-mono text-[11px] text-ink-faint">
          loading more…
        </div>
      )}
```

- [x] **Verify**: `cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build` — expect a clean `tsc --noEmit` + vite build (there is no web unit-test runner). Optional manual check: `go run ./cmd/swarmery serve` and scroll the Sessions page past 100 sessions.
- [x] **Commit**: `git add -A tools/swarmery/web && git commit -m "feat(swarmery): sessions infinite scroll over cursor pages"`

---

## Task 3: Session outcomes — migration 0014 + PATCH endpoint

**Files:**
- Create: `internal/store/migrations/0014_session_pruned.sql`  ← carries BOTH ops-hygiene columns; Task 8 (prune) reuses `pruned` without a new migration
- Create: `internal/api/session_patch.go`, `internal/api/session_patch_test.go`
- Modify: `internal/api/handlers.go` (sessionDTO ~101–103, sessionSelect ~343, scanSession ~535–551)
- Modify: `internal/api/routes.go` (~61)

- [x] **Write the failing test** — create `internal/api/session_patch_test.go`:

```go
package api

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

func patchTestServer(t *testing.T) (*httptest.Server, *sql.DB, int64) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "patch.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if _, err := db.Exec(
		`INSERT INTO projects (path, slug, name, first_seen, last_activity)
		 VALUES ('/tmp/op', '-tmp-op', 'op', '2026-07-16T00:00:00Z', '2026-07-16T00:00:00Z')`); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	res, err := db.Exec(
		`INSERT INTO sessions (project_id, session_uuid, status, started_at, source)
		 VALUES (1, 'u-outcome-1', 'completed', '2026-07-16T00:00:00Z', 'jsonl')`)
	if err != nil {
		t.Fatalf("insert session: %v", err)
	}
	id, _ := res.LastInsertId()

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, db, id
}

func TestPatchSessionOutcome(t *testing.T) {
	srv, db, id := patchTestServer(t)
	url := srv.URL + "/api/sessions/" + strconv.FormatInt(id, 10)

	doJSON(t, http.MethodPatch, url, map[string]any{"outcome": "success"}, http.StatusOK)

	var got sql.NullString
	if err := db.QueryRow(`SELECT outcome FROM sessions WHERE id = ?`, id).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if !got.Valid || got.String != "success" {
		t.Errorf("outcome = %v, want success", got)
	}

	// The shared projection surfaces it (list + detail + WS use sessionSelect).
	var detail struct {
		Outcome *string `json:"outcome"`
	}
	getJSON(t, url, &detail)
	if detail.Outcome == nil || *detail.Outcome != "success" {
		t.Errorf("detail outcome = %v, want success", detail.Outcome)
	}
}

func TestPatchSessionOutcomeClear(t *testing.T) {
	srv, db, id := patchTestServer(t)
	url := srv.URL + "/api/sessions/" + strconv.FormatInt(id, 10)

	doJSON(t, http.MethodPatch, url, map[string]any{"outcome": "fail"}, http.StatusOK)
	doJSON(t, http.MethodPatch, url, map[string]any{"outcome": nil}, http.StatusOK)

	var got sql.NullString
	if err := db.QueryRow(`SELECT outcome FROM sessions WHERE id = ?`, id).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got.Valid {
		t.Errorf("outcome = %q, want NULL after clear", got.String)
	}
}

func TestPatchSessionOutcomeValidation(t *testing.T) {
	srv, _, id := patchTestServer(t)
	url := srv.URL + "/api/sessions/" + strconv.FormatInt(id, 10)

	doJSON(t, http.MethodPatch, url, map[string]any{"outcome": "meh"}, http.StatusBadRequest)
	doJSON(t, http.MethodPatch, url, map[string]any{}, http.StatusBadRequest)
	doJSON(t, http.MethodPatch, srv.URL+"/api/sessions/99999",
		map[string]any{"outcome": "success"}, http.StatusNotFound)
}

// The DELETE soft-hide contract must survive the PATCH addition untouched.
func TestPatchDoesNotBreakSoftHide(t *testing.T) {
	srv, _, id := patchTestServer(t)
	doJSON(t, http.MethodDelete, srv.URL+"/api/sessions/"+strconv.FormatInt(id, 10), nil, http.StatusOK)
	if n := sessionsListLen(t, srv.URL); n != 0 {
		t.Errorf("after hide: list len = %d, want 0", n)
	}
}
```

- [x] **Run and watch it fail**: `go test ./internal/api/ -run TestPatchSession` — expect FAIL with `405 Method Not Allowed` (no PATCH route) and, once routed, `no such column: outcome` until the migration lands.

- [x] **Implement the migration** — create `internal/store/migrations/0014_session_pruned.sql`:

```sql
-- 0014: operational-hygiene columns on sessions (one migration, two features).
--
-- pruned: `swarmery prune` rolled this session's raw rows (turns/events/
--   file_changes) into daily_rollups and deleted them; the header row stays
--   browsable in the list and detail. 0 = raw rows intact.
--
-- outcome: manual verdict set from the dashboard (PATCH /api/sessions/{id});
--   NULL = not judged. Feeds the analytics success-rate column. The CHECK
--   applies to new writes only — existing rows are NULL, which passes.
--
-- NOTE: 0012/0013 are reserved by earlier control-plane-v2 plans; the runner
-- sorts by filename and tolerates gaps, so 0014 applies either way.
ALTER TABLE sessions ADD COLUMN pruned INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN outcome TEXT CHECK(outcome IN ('success','fail','abandoned'));
```

- [x] **Implement the endpoint** — create `internal/api/session_patch.go`:

```go
package api

// PATCH /api/sessions/{id} — partial session updates. Today the only
// patchable field is `outcome` ('success'|'fail'|'abandoned'|null to clear;
// migration 0014). The DELETE soft-hide contract (session_hide.go) is
// deliberately untouched — PATCH lives alongside it, with the same D4
// requireLocalOrigin hardening.

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// validOutcomes mirrors the CHECK constraint in migration 0014.
var validOutcomes = map[string]bool{"success": true, "fail": true, "abandoned": true}

// patchSession handles PATCH /api/sessions/{id}.
func (h *Handler) patchSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid session id"}`, http.StatusBadRequest)
		return
	}
	// map[string]*string distinguishes {"outcome": null} (clear) from an
	// absent key (400) and rejects non-string values at decode time.
	var body map[string]*string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid JSON body"}`, http.StatusBadRequest)
		return
	}
	outcome, ok := body["outcome"]
	if !ok {
		http.Error(w, `{"error":"outcome is required"}`, http.StatusBadRequest)
		return
	}
	if outcome != nil && !validOutcomes[*outcome] {
		http.Error(w, `{"error":"outcome must be success|fail|abandoned|null"}`, http.StatusBadRequest)
		return
	}

	res, err := h.DB.Exec(`UPDATE sessions SET outcome = ? WHERE id = ?`, outcome, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, `{"error":"session not found"}`, http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"id": id, "outcome": outcome}, nil)
}
```

- [x] **Wire the projection** — in `internal/api/handlers.go`:
  - `sessionDTO` (after `ProcPID`, line ~103): add

```go
	// Manual verdict (migration 0014): success | fail | abandoned; null = not judged.
	Outcome *string `json:"outcome"`
```

  - `sessionSelect` (line ~343): change `s.proc_state, s.pid,` to `s.proc_state, s.pid, s.outcome,` (column order must match the scan).
  - `scanSession` (~537–542): add `&s.Outcome,` between `&s.ProcState, &s.ProcPID,` and `&whyRaw`. `ws.go:152` uses the same pair, so `session_updated` WS frames carry `outcome` with no further change.

- [x] **Register the route** — in `internal/api/routes.go`, after the DELETE soft-hide line (61):

```go
	// partial update (ops-hygiene): today only {outcome} — see session_patch.go.
	mux.HandleFunc("PATCH /api/sessions/{id}", requireLocalOrigin(h.patchSession))
```

- [x] **Run**: `go test ./...` — expect PASS (including the untouched soft-hide tests).
- [x] **Commit**: `git add -A tools/swarmery && git commit -m "feat(swarmery): session outcome column (migration 0014) + PATCH /api/sessions/{id}"`

---

## Task 4: Session outcomes — UI (detail chips + list glyph)

**Files:**
- Modify: `web/src/api/types.ts` (Session, ~145–188)
- Modify: `web/src/api.ts` (new function after `cancelSessionMessage`)
- Create: `web/src/components/OutcomePicker.tsx`
- Modify: `web/src/pages/SessionDetail.tsx` (header Kv row ~231–250, imports, a `setOutcome` handler)
- Modify: `web/src/components/SessionCard.tsx` (stacked header ~108–118; flat row title cell ~186–196)

- [x] In `web/src/api/types.ts`, above `Session` add the union and inside `Session` (after `procPid`) the field:

```ts
/** sessions.outcome (migration 0014) — manual verdict; null = not judged. */
export type SessionOutcome = 'success' | 'fail' | 'abandoned';
```

```ts
  /** Manual verdict set from the dashboard (additive optional). */
  outcome?: SessionOutcome | null;
```

- [x] In `web/src/api.ts` add (and import `SessionOutcome` in the type import block):

```ts
/**
 * PATCH /api/sessions/{id} — set or clear (null) the manual session outcome.
 */
export async function patchSessionOutcome(
  id: number,
  outcome: SessionOutcome | null,
): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await fetch(`/api/sessions/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ outcome }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? `outcome failed: ${String(res.status)}`);
  }
}
```

- [x] Create `web/src/components/OutcomePicker.tsx`:

```tsx
// Session outcome controls (ops-hygiene): a ✓/✗/⊘ chip group for the detail
// header, plus the shared glyph map the Sessions list rows reuse. Clicking
// the selected chip clears the verdict (outcome = null).

import type { SessionOutcome } from '../api/types';

export const OUTCOME_GLYPH: Record<SessionOutcome, { glyph: string; className: string }> = {
  success: { glyph: '✓', className: 'text-green' },
  fail: { glyph: '✗', className: 'text-red' },
  abandoned: { glyph: '⊘', className: 'text-ink-dim' },
};

const OPTIONS: { v: SessionOutcome; label: string; on: string }[] = [
  { v: 'success', label: 'success', on: 'border-green/50 bg-green/10 text-green' },
  { v: 'fail', label: 'fail', on: 'border-red/50 bg-red/10 text-red' },
  { v: 'abandoned', label: 'abandoned', on: 'border-line-strong bg-surface2 text-ink' },
];

export function OutcomePicker({
  value,
  onChange,
}: {
  value: SessionOutcome | null;
  onChange: (next: SessionOutcome | null) => void;
}): JSX.Element {
  return (
    <div className="flex items-center gap-1" role="group" aria-label="session outcome">
      {OPTIONS.map((o) => {
        const selected = value === o.v;
        return (
          <button
            key={o.v}
            type="button"
            aria-pressed={selected}
            title={selected ? `clear ${o.label}` : o.label}
            onClick={() => onChange(selected ? null : o.v)}
            className={`rounded-full border px-[9px] py-0.5 font-mono text-[11px] transition-colors ${
              selected ? o.on : 'border-line-strong text-ink-dim hover:text-ink'
            }`}
          >
            {OUTCOME_GLYPH[o.v].glyph}
          </button>
        );
      })}
    </div>
  );
}
```

- [x] In `web/src/pages/SessionDetail.tsx`: import `OutcomePicker` and `patchSessionOutcome` + the `SessionOutcome` type; add next to the other handlers (the page holds `const [detail, setDetail] = useState<SessionDetail | null>(…)`):

```tsx
  // Optimistic outcome toggle; revert on API failure.
  const setOutcome = (next: SessionOutcome | null): void => {
    if (detail === null) return;
    const prev = detail.outcome ?? null;
    setDetail({ ...detail, outcome: next });
    patchSessionOutcome(detail.id, next).catch(() => {
      setDetail((d) => (d === null ? d : { ...d, outcome: prev }));
    });
  };
```

  and render the picker at the END of the Kv metadata row (after the `TaskChip` conditional, ~line 248):

```tsx
              <OutcomePicker value={detail.outcome ?? null} onChange={setOutcome} />
```

- [x] In `web/src/components/SessionCard.tsx`: import `OUTCOME_GLYPH` from `./OutcomePicker`. In the **stacked card** header row (after `<ProcBadge session={session} />`, ~line 116) add:

```tsx
        {session.outcome != null && (
          <span
            title={session.outcome}
            className={`font-mono text-[11px] ${OUTCOME_GLYPH[session.outcome].className}`}
          >
            {OUTCOME_GLYPH[session.outcome].glyph}
          </span>
        )}
```

  In the **flat desktop row**, inside the title cell — wrap the title span (~186–192) in a flex line so the glyph sits beside it:

```tsx
        <span className="min-w-0">
          <span className="flex min-w-0 items-baseline gap-1.5">
            <span
              className={`min-w-0 truncate text-[14px] font-semibold ${
                session.title === null ? 'font-normal text-ink-faint italic' : 'text-ink'
              }`}
            >
              {session.title ?? '(untitled session)'}
            </span>
            {session.outcome != null && (
              <span
                title={session.outcome}
                className={`shrink-0 font-mono text-[11px] ${OUTCOME_GLYPH[session.outcome].className}`}
              >
                {OUTCOME_GLYPH[session.outcome].glyph}
              </span>
            )}
          </span>
```

  (the following meta/`now:` line and chips block stay unchanged; close the outer `<span className="min-w-0">` where it closed before).

- [x] **Verify**: `cd web && npm run build` — clean. Manual: open a session detail, click ✓, reload — the glyph appears in the list row.
- [x] **Commit**: `git add -A tools/swarmery/web && git commit -m "feat(swarmery): outcome picker on session detail + list glyphs"`

---

## Task 5: Success-rate column in the analytics breakdown (pivot=agent)

**Files:**
- Create: `internal/api/analytics_outcome_test.go`
- Modify: `internal/api/analytics.go` (breakdownRow 308–317; breakdownAgent 513–563; new helper)
- Modify: `web/src/api/types.ts` (BreakdownRow 371–381)
- Modify: `web/src/pages/Analytics.tsx` (BreakdownPanel 456–504)

- [x] **Write the failing test** — create `internal/api/analytics_outcome_test.go`:

```go
package api

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// outcomeServer plants 4 sessions today: success / fail / no-outcome /
// abandoned. tech-lead turns appear in all four (one via the "core:" notation
// to exercise the agentKey fold); "main" (NULL agent_name) turns only in the
// success session. Expected rates: tech-lead 1/(1+1)=0.5 (no-outcome and
// abandoned excluded), main 1/1=1.0.
func outcomeServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "outcome.db"))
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
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location()).
		UTC().Format("2006-01-02T15:04:05.000Z")

	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen) VALUES
		(1, '/work/o', '-work-o', 'O', ?)`, today)
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, outcome) VALUES
		(1, 1, 'o1', 'completed', ?, 'success'),
		(2, 1, 'o2', 'completed', ?, 'fail'),
		(3, 1, 'o3', 'completed', ?, NULL),
		(4, 1, 'o4', 'completed', ?, 'abandoned')`, today, today, today, today)
	mustExec(`INSERT INTO turns (session_id, seq, role, started_at, agent_name, tokens_in, tokens_out, cost_usd) VALUES
		(1, 0, 'assistant', ?, NULL,             100, 50, 0.5),
		(1, 1, 'assistant', ?, 'tech-lead',      10,  5,  0.1),
		(2, 0, 'assistant', ?, 'core:tech-lead', 10,  5,  0.1),
		(3, 0, 'assistant', ?, 'tech-lead',      10,  5,  0.1),
		(4, 0, 'assistant', ?, 'tech-lead',      10,  5,  0.1)`,
		today, today, today, today, today)

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestBreakdownAgentSuccessRate(t *testing.T) {
	srv := outcomeServer(t)
	var rows []struct {
		Key         string   `json:"key"`
		SuccessRate *float64 `json:"success_rate"`
	}
	getJSON(t, srv.URL+"/api/stats/breakdown?by=agent", &rows)
	byKey := map[string]*float64{}
	for _, r := range rows {
		byKey[r.Key] = r.SuccessRate
	}
	if rate, ok := byKey["tech-lead"]; !ok || rate == nil || *rate != 0.5 {
		t.Errorf("tech-lead success_rate = %v, want 0.5", rate)
	}
	if rate, ok := byKey["main"]; !ok || rate == nil || *rate != 1.0 {
		t.Errorf("main success_rate = %v, want 1.0", rate)
	}
}

func TestBreakdownProjectHasNoSuccessRate(t *testing.T) {
	srv := outcomeServer(t)
	var rows []struct {
		Key         string   `json:"key"`
		SuccessRate *float64 `json:"success_rate"`
	}
	getJSON(t, srv.URL+"/api/stats/breakdown?by=project", &rows)
	for _, r := range rows {
		if r.SuccessRate != nil {
			t.Errorf("project %q success_rate = %v, want null (agent pivot only)", r.Key, *r.SuccessRate)
		}
	}
}
```

- [x] **Run and watch it fail**: `go test ./internal/api/ -run 'TestBreakdown(AgentSuccessRate|ProjectHasNoSuccessRate)'` — expect FAIL: `tech-lead success_rate = <nil>, want 0.5` (field absent).

- [x] **Implement** — in `internal/api/analytics.go`:
  - `breakdownRow` (308–317): add

```go
	// success/(success+fail) over outcome-carrying sessions that contain this
	// agent's turns in range (agent pivot only; 'abandoned' excluded). Null
	// for the other pivots and for agents with no judged sessions.
	SuccessRate *float64 `json:"success_rate"`
```

  - New helper (place after `agentTurnTotals`, ~line 508):

```go
// agentOutcomeRates computes per-agent success/(success+fail) over sessions
// that carry a manual outcome AND contain turns of that agent within the
// range. Attribution uses turns.agent_name folded by agentKey — the same
// grain as agentTurnTotals, so the rate column lines up with the $ column.
// 'abandoned' is excluded from the denominator by the WHERE clause.
func (h *Handler) agentOutcomeRates(dr dateRange) (map[string]float64, error) {
	rows, err := h.DB.Query(`
		SELECT DISTINCT t.agent_name, t.session_id, s.outcome
		  FROM turns t
		  JOIN sessions s ON s.id = t.session_id
		  JOIN projects p ON p.id = s.project_id
		 WHERE s.outcome IN ('success','fail')
		   AND t.started_at >= ? AND t.started_at < ? AND p.archived = 0`, dr.start, dr.end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type sf struct{ success, fail map[int64]struct{} }
	acc := map[string]*sf{}
	for rows.Next() {
		var an, outcome sql.NullString
		var sess int64
		if err := rows.Scan(&an, &sess, &outcome); err != nil {
			return nil, err
		}
		key := agentKey(an)
		a := acc[key]
		if a == nil {
			a = &sf{success: map[int64]struct{}{}, fail: map[int64]struct{}{}}
			acc[key] = a
		}
		if outcome.String == "success" {
			a.success[sess] = struct{}{}
		} else {
			a.fail[sess] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := map[string]float64{}
	for key, a := range acc {
		if n := len(a.success) + len(a.fail); n > 0 {
			out[key] = float64(len(a.success)) / float64(n)
		}
	}
	return out, nil
}
```

  - In `breakdownAgent` (513–563), after the `totals` merge loop and BEFORE the sort, add:

```go
	rates, err := h.agentOutcomeRates(dr)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rate, ok := rates[rows[i].Key]; ok {
			r := rate
			rows[i].SuccessRate = &r
		}
	}
```

- [x] **Run**: `go test ./internal/api/` — expect PASS.
- [x] **Frontend column** — in `web/src/api/types.ts` `BreakdownRow` (371–381) add:

```ts
  /** Agent pivot only: success/(success+fail) over judged sessions; else null. */
  success_rate?: number | null;
```

  In `web/src/pages/Analytics.tsx` `BreakdownPanel` (456–504): after `const hasRuns = …` add `const hasRate = rows.some((r) => r.success_rate != null);` and, in the row markup after the runs span (~483–485), add:

```tsx
              {hasRate && (
                <span className="w-10 text-right text-ink-dim">
                  {r.success_rate != null
                    ? `${String(Math.round(r.success_rate * 100))}%`
                    : '—'}
                </span>
              )}
```

- [x] **Verify**: `cd web && npm run build` — clean.
- [x] **Commit**: `git add -A tools/swarmery && git commit -m "feat(swarmery): per-agent success rate in analytics breakdown"`

---

## Task 6: CSV export — backend

**Files:**
- Create: `internal/api/export_csv.go`, `internal/api/export_csv_test.go`
- Modify: `internal/api/analytics.go` (statsTimeseries tail ~288–304; statsBreakdown tail ~340–345)

- [x] **Write the failing test** — create `internal/api/export_csv_test.go` (reuses the existing `analyticsServer` harness from analytics_test.go — same package):

```go
package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestBreakdownCSV(t *testing.T) {
	srv := analyticsServer(t)
	resp, err := http.Get(srv.URL + "/api/stats/breakdown?by=project&format=csv")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("Content-Type = %q, want text/csv", ct)
	}
	cd := resp.Header.Get("Content-Disposition")
	if !strings.HasPrefix(cd, `attachment; filename="swarmery-breakdown-project-`) ||
		!strings.HasSuffix(cd, `.csv"`) {
		t.Errorf("Content-Disposition = %q, want attachment with dated csv filename", cd)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	if lines[0] != "key,name,cost_usd,tokens_in,tokens_out,runs,sessions,last_used,success_rate" {
		t.Errorf("header = %q", lines[0])
	}
	// analyticsServer: alpha has $0.75 / 110 in / 55 out / 2 sessions in range.
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "-work-alpha,Alpha,0.75,110,55,,2,") {
		t.Errorf("first row = %q, want alpha totals", lines[1])
	}
}

func TestTimeseriesCSV(t *testing.T) {
	srv := analyticsServer(t)
	resp, err := http.Get(srv.URL + "/api/stats/timeseries?metric=cost&group=project&format=csv")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("Content-Type = %q, want text/csv", ct)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	if lines[0] != "day,-work-alpha" {
		t.Errorf("header = %q, want day,-work-alpha", lines[0])
	}
	if len(lines) != 15 { // header + 14 default days
		t.Fatalf("lines = %d, want 15", len(lines))
	}
	// Today (the last bucket) carries alpha's $0.75.
	if !strings.HasSuffix(lines[14], ",0.75") {
		t.Errorf("last row = %q, want …,0.75", lines[14])
	}
}

func TestCSVDoesNotAffectJSON(t *testing.T) {
	srv := analyticsServer(t)
	var rows []breakdownRow
	getJSON(t, srv.URL+"/api/stats/breakdown?by=project", &rows) // asserts application/json
	if len(rows) == 0 {
		t.Fatal("json breakdown empty")
	}
}
```

- [x] **Run and watch it fail**: `go test ./internal/api/ -run 'TestBreakdownCSV|TestTimeseriesCSV|TestCSVDoesNotAffectJSON'` — expect FAIL: `Content-Type = "application/json", want text/csv`.

- [x] **Implement** — create `internal/api/export_csv.go`:

```go
package api

// CSV export (ops-hygiene wave): ?format=csv on /api/stats/timeseries and
// /api/stats/breakdown renders the SAME computed payload as CSV with an
// attachment disposition — one URL per spreadsheet pull, no second
// aggregation path to keep in sync.

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// csvStart sets the download headers (text/csv + a dated attachment filename
// like swarmery-breakdown-project-2026-07-16.csv) and returns the writer.
func csvStart(w http.ResponseWriter, kind string) *csv.Writer {
	filename := fmt.Sprintf("swarmery-%s-%s.csv", kind, time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	return csv.NewWriter(w)
}

// fmtCSVFloat renders a float without artificial padding ("0.75", not "0.750000").
func fmtCSVFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// writeTimeseriesCSV renders the daily series wide: a day column plus one
// column per series key, aligned to the buckets (zero-filled, like the JSON).
func writeTimeseriesCSV(w http.ResponseWriter, ts timeseriesDTO) {
	cw := csvStart(w, "timeseries")
	header := []string{"day"}
	for _, s := range ts.Series {
		header = append(header, s.Key)
	}
	_ = cw.Write(header)
	for i, day := range ts.Buckets {
		row := []string{day}
		for _, s := range ts.Series {
			row = append(row, fmtCSVFloat(s.Values[i]))
		}
		_ = cw.Write(row)
	}
	cw.Flush()
}

// writeBreakdownCSV renders the ranked rows; nullable measures become empty
// cells — the JSON-null contract, spelled the CSV way.
func writeBreakdownCSV(w http.ResponseWriter, by string, rows []breakdownRow) {
	cw := csvStart(w, "breakdown-"+by)
	_ = cw.Write([]string{"key", "name", "cost_usd", "tokens_in", "tokens_out",
		"runs", "sessions", "last_used", "success_rate"})
	for _, r := range rows {
		row := []string{r.Key, r.Name, "", "", "", "",
			strconv.FormatInt(r.Sessions, 10), "", ""}
		if r.CostUSD != nil {
			row[2] = fmtCSVFloat(*r.CostUSD)
		}
		if r.TokensIn != nil {
			row[3] = strconv.FormatInt(*r.TokensIn, 10)
		}
		if r.TokensOut != nil {
			row[4] = strconv.FormatInt(*r.TokensOut, 10)
		}
		if r.Runs != nil {
			row[5] = strconv.FormatInt(*r.Runs, 10)
		}
		if r.LastUsed != nil {
			row[7] = *r.LastUsed
		}
		if r.SuccessRate != nil {
			row[8] = fmtCSVFloat(*r.SuccessRate)
		}
		_ = cw.Write(row)
	}
	cw.Flush()
}
```

  In `internal/api/analytics.go`:
  - `statsTimeseries` — replace the final `writeJSON(w, out, nil)` (line ~303) with:

```go
	if r.URL.Query().Get("format") == "csv" {
		writeTimeseriesCSV(w, out)
		return
	}
	writeJSON(w, out, nil)
```

  - `statsBreakdown` — replace the final `writeJSON(w, out, nil)` (line ~344) with:

```go
	if r.URL.Query().Get("format") == "csv" {
		writeBreakdownCSV(w, by, out)
		return
	}
	writeJSON(w, out, nil)
```

- [x] **Run**: `go test ./internal/api/` — expect PASS.
- [x] **Commit**: `git add -A tools/swarmery && git commit -m "feat(swarmery): CSV export on stats timeseries/breakdown (?format=csv)"`

---

## Task 7: CSV export — Analytics page buttons

**Files:**
- Modify: `web/src/pages/Analytics.tsx` (screen component, insert after the `<Controls …/>` block ~667–689)

- [x] Inside `Analytics()` add a query helper (after `rangeLabel`, ~line 656):

```tsx
  // Export links mirror the exact query the page is showing.
  const csvQuery = (extra: Record<string, string>): string =>
    new URLSearchParams({ from, to, format: 'csv', ...extra }).toString();
```

  and directly under the `<Controls …/>` wrapper `<div className="mt-[18px]">…</div>` insert:

```tsx
      {/* Export CSV (ops-hygiene): same range + pivot as the panels above. */}
      <div className="mt-2.5 flex flex-wrap items-center gap-2 font-mono text-[10.5px] text-ink-dim">
        <span className="text-[10px] tracking-[0.14em] text-ink-faint uppercase">Export CSV</span>
        <a
          href={`/api/stats/breakdown?${csvQuery({ by: pivot })}`}
          download
          className="rounded-[7px] border border-line-strong px-[9px] py-[5px] transition-colors hover:text-ink"
        >
          breakdown · {pivot}
        </a>
        <a
          href={`/api/stats/timeseries?${csvQuery({ metric, group: pivot })}`}
          download
          className="rounded-[7px] border border-line-strong px-[9px] py-[5px] transition-colors hover:text-ink"
        >
          series · {metric}
        </a>
      </div>
```

  (`pivot` is always valid for the current `metric` — `pivotsFor` gates it — so the timeseries link never 400s.)

- [x] **Verify**: `cd web && npm run build` — clean. Manual: click both links against a live daemon; a dated .csv downloads.
- [x] **Commit**: `git add -A tools/swarmery/web && git commit -m "feat(swarmery): Export CSV buttons on Analytics"`

---

## Task 8: Retention engine — `internal/prune` (rollup SQL + deletes + dry-run)

**Files:**
- Create: `internal/prune/prune.go`, `internal/prune/prune_test.go`

Depends on migration 0014 (Task 3) for `sessions.pruned` — no new migration here.

- [x] **Write the failing test** — create `internal/prune/prune_test.go`:

```go
package prune

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

const cutoff = "2026-05-01T00:00:00.000Z"

// oldDay/oldTS: well before the cutoff, mid-day UTC. The expected rollup day
// is computed via Go time.Local so the test is TZ-independent (the SQL uses
// date(x,'localtime'), which follows the same host zone).
const oldTS = "2026-03-10T12:00:00.000Z"

func localDayOf(t *testing.T, utc string) string {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, utc)
	if err != nil {
		t.Fatal(err)
	}
	return ts.Local().Format("2006-01-02")
}

// seedDB: project 1 with
//   session 1 — ended long before the cutoff (prunable): 2 turns, 3 events
//               (2 tool_calls, 1 error), 1 file_change, 1 permission_request
//               referencing an event
//   session 2 — recent (kept intact)
//   session 3 — old but still open (ended_at NULL → never pruned)
func seedDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "prune.db"))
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
	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen) VALUES
		(1, '/work/r', '-work-r', 'R', ?)`, oldTS)
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, ended_at) VALUES
		(1, 1, 'r1', 'completed', ?, ?),
		(2, 1, 'r2', 'completed', '2026-06-20T12:00:00.000Z', '2026-06-20T13:00:00.000Z'),
		(3, 1, 'r3', 'active',    ?, NULL)`, oldTS, oldTS, oldTS)
	mustExec(`INSERT INTO turns (session_id, seq, role, started_at, tokens_in, tokens_out, cost_usd) VALUES
		(1, 0, 'assistant', ?, 100, 50, 0.5),
		(1, 1, 'assistant', ?, 30,  20, NULL),
		(2, 0, 'assistant', '2026-06-20T12:00:01.000Z', 10, 5, 0.1)`, oldTS, oldTS)
	mustExec(`INSERT INTO events (id, session_id, ts, type, status, dedup_key) VALUES
		(1, 1, ?, 'tool_call', 'ok',    'e1'),
		(2, 1, ?, 'tool_call', 'error', 'e2'),
		(3, 1, ?, 'error',     NULL,    'e3'),
		(4, 2, '2026-06-20T12:00:02.000Z', 'tool_call', 'ok', 'e4')`, oldTS, oldTS, oldTS)
	mustExec(`INSERT INTO file_changes (event_id, session_id, file_path, change_type) VALUES
		(1, 1, '/work/r/a.go', 'edit')`)
	mustExec(`INSERT INTO permission_requests (session_id, event_id, tool_name, request_json, status, requested_at) VALUES
		(1, 1, 'Bash', '{}', 'approved', ?)`, oldTS)
	return db
}

func TestPruneDryRun(t *testing.T) {
	db := seedDB(t)
	st, err := Run(db, cutoff, true)
	if err != nil {
		t.Fatal(err)
	}
	if st.Sessions != 1 || st.Turns != 2 || st.Events != 3 || st.FileChanges != 1 {
		t.Errorf("dry-run counts = %+v, want sessions 1 / turns 2 / events 3 / fc 1", st)
	}
	var turns int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM turns`).Scan(&turns); err != nil {
		t.Fatal(err)
	}
	if turns != 3 {
		t.Errorf("dry-run must not delete: turns = %d, want 3", turns)
	}
}

func TestPruneRun(t *testing.T) {
	db := seedDB(t)
	st, err := Run(db, cutoff, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Sessions != 1 || st.RollupRows == 0 {
		t.Fatalf("stats = %+v, want 1 session pruned with rollup rows", st)
	}

	// The rollup carries the pruned session's aggregates on its local day.
	day := localDayOf(t, oldTS)
	var sessions, toolCalls, errors, tin, tout int64
	var cost float64
	if err := db.QueryRow(`
		SELECT SUM(sessions), SUM(tool_calls), SUM(errors),
		       SUM(tokens_in), SUM(tokens_out), SUM(cost_usd)
		  FROM daily_rollups WHERE day = ? AND project_id = 1 AND agent_id IS NULL`,
		day).Scan(&sessions, &toolCalls, &errors, &tin, &tout, &cost); err != nil {
		t.Fatal(err)
	}
	if sessions != 1 || toolCalls != 2 || errors != 2 || tin != 130 || tout != 70 || cost != 0.5 {
		t.Errorf("rollup = sess %d, tools %d, errs %d, in %d, out %d, $%v; want 1/2/2/130/70/0.5",
			sessions, toolCalls, errors, tin, tout, cost)
	}

	// Raw rows of session 1 are gone; session 2 is intact; headers remain.
	for q, want := range map[string]int64{
		`SELECT COUNT(*) FROM turns WHERE session_id = 1`:        0,
		`SELECT COUNT(*) FROM events WHERE session_id = 1`:       0,
		`SELECT COUNT(*) FROM file_changes WHERE session_id = 1`: 0,
		`SELECT COUNT(*) FROM turns WHERE session_id = 2`:        1,
		`SELECT COUNT(*) FROM events WHERE session_id = 2`:       1,
		`SELECT COUNT(*) FROM sessions`:                          3,
		`SELECT COUNT(*) FROM sessions WHERE pruned = 1`:         1,
		`SELECT COUNT(*) FROM sessions WHERE id = 3 AND pruned = 0`: 1,
	} {
		var got int64
		if err := db.QueryRow(q).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}

	// The approval row survives with its event edge cleared (FK safety).
	var evID sql.NullInt64
	if err := db.QueryRow(`SELECT event_id FROM permission_requests WHERE session_id = 1`).Scan(&evID); err != nil {
		t.Fatal(err)
	}
	if evID.Valid {
		t.Errorf("permission_requests.event_id = %v, want NULL", evID.Int64)
	}
}

func TestPruneIdempotent(t *testing.T) {
	db := seedDB(t)
	if _, err := Run(db, cutoff, false); err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM daily_rollups`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	st, err := Run(db, cutoff, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Sessions != 0 || st.Turns != 0 {
		t.Errorf("second run = %+v, want zero candidates", st)
	}
	var after int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM daily_rollups`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("rollup rows grew on a no-op re-run: %d → %d", before, after)
	}
}
```

  Note on the expected `errors = 2`: the rollup counts `type='error'` OR `status='error'` — event 2 (tool_call/error) and event 3 (error) both match, mirroring how the overview/today error tiles count.

- [x] **Run and watch it fail**: `go test ./internal/prune/` — expect FAIL to compile (`undefined: Run`) or, after stubbing, wrong counts.

- [x] **Implement** — create `internal/prune/prune.go`:

```go
// Package prune implements retention (ops-hygiene wave): sessions that ended
// before a cutoff get their per-day, per-project aggregates written into
// daily_rollups, then their bulky child rows (events, file_changes, turns)
// deleted. Session HEADER rows are kept and flagged pruned=1 (migration 0014)
// so the sessions list and detail stay browsable; analytics unions the
// rollups back in for the days that lost raw rows.
//
// Rollup grain: (local day, project_id) with agent_id NULL. Day bucketing
// uses SQLite date(x,'localtime'), matching the Go time.Local folding in
// internal/api/analytics.go on the same host. Re-runs are safe: pruned=1
// sessions leave the candidate set, and every reader SUMs over daily_rollups,
// so accumulated rows per (day, project) stay correct (the table's PK does
// not dedupe NULL agent_id rows — SQLite treats NULLs as distinct).
//
// Known interaction: `swarmery backfill --rebuild-text` replays transcripts
// from byte 0 and re-inserts pruned turns/events (their dedup keys were
// deleted). That is an explicit repair tool; re-inserted rows of a pruned=1
// session are simply raw rows again — reset pruned=0 before re-pruning them.
package prune

import (
	"database/sql"
	"fmt"
)

// Stats reports one prune pass (the would-be numbers under DryRun).
type Stats struct {
	Cutoff      string
	DryRun      bool
	Sessions    int64 // sessions marked pruned
	Turns       int64
	Events      int64
	FileChanges int64
	RollupRows  int64 // daily_rollups rows inserted (0 under DryRun)
}

// candidateSet is the single source of truth for "what gets pruned": ended
// before the cutoff and not yet pruned. Every count, the rollup insert, and
// every delete embeds it, so they can never disagree.
const candidateSet = `SELECT id, project_id, started_at FROM sessions
	WHERE pruned = 0 AND ended_at IS NOT NULL AND ended_at < ?`

// rollupInsert aggregates the candidate sessions into daily_rollups
// (agent_id NULL — the per-project grain). Tokens/cost bucket by the turn's
// local day, tool_calls/errors by the event's local day, session counts by
// the session's local start day; the keys UNION merges the three grains.
const rollupInsert = `
WITH pruned AS (` + candidateSet + `),
tk AS (
	SELECT date(t.started_at, 'localtime') AS day, pr.project_id,
	       SUM(COALESCE(t.tokens_in, 0))  AS tokens_in,
	       SUM(COALESCE(t.tokens_out, 0)) AS tokens_out,
	       SUM(COALESCE(t.cost_usd, 0))   AS cost_usd
	  FROM turns t JOIN pruned pr ON pr.id = t.session_id
	 GROUP BY 1, 2
),
ev AS (
	SELECT date(e.ts, 'localtime') AS day, pr.project_id,
	       SUM(CASE WHEN e.type = 'tool_call' THEN 1 ELSE 0 END) AS tool_calls,
	       SUM(CASE WHEN e.type = 'error' OR e.status = 'error' THEN 1 ELSE 0 END) AS errors
	  FROM events e JOIN pruned pr ON pr.id = e.session_id
	 GROUP BY 1, 2
),
ss AS (
	SELECT date(started_at, 'localtime') AS day, project_id, COUNT(*) AS sessions
	  FROM pruned GROUP BY 1, 2
),
keys AS (
	SELECT day, project_id FROM tk
	UNION SELECT day, project_id FROM ev
	UNION SELECT day, project_id FROM ss
)
INSERT INTO daily_rollups
	(day, project_id, agent_id, sessions, tasks_done, tasks_reverted,
	 tool_calls, errors, tokens_in, tokens_out, cost_usd, wait_minutes)
SELECT k.day, k.project_id, NULL,
       COALESCE(ss.sessions, 0), 0, 0,
       COALESCE(ev.tool_calls, 0), COALESCE(ev.errors, 0),
       COALESCE(tk.tokens_in, 0), COALESCE(tk.tokens_out, 0),
       COALESCE(tk.cost_usd, 0), 0
  FROM keys k
  LEFT JOIN tk ON tk.day = k.day AND tk.project_id = k.project_id
  LEFT JOIN ev ON ev.day = k.day AND ev.project_id = k.project_id
  LEFT JOIN ss ON ss.day = k.day AND ss.project_id = k.project_id`

// Run executes one prune pass. cutoff is an ISO-8601 UTC timestamp (the TEXT
// collation the schema stores). Everything except the final VACUUM runs in
// one transaction; dryRun stops after counting.
func Run(db *sql.DB, cutoff string, dryRun bool) (Stats, error) {
	st := Stats{Cutoff: cutoff, DryRun: dryRun}
	counts := []struct {
		q   string
		dst *int64
	}{
		{`SELECT COUNT(*) FROM (` + candidateSet + `)`, &st.Sessions},
		{`SELECT COUNT(*) FROM turns t JOIN (` + candidateSet + `) pr ON pr.id = t.session_id`, &st.Turns},
		{`SELECT COUNT(*) FROM events e JOIN (` + candidateSet + `) pr ON pr.id = e.session_id`, &st.Events},
		{`SELECT COUNT(*) FROM file_changes fc JOIN (` + candidateSet + `) pr ON pr.id = fc.session_id`, &st.FileChanges},
	}
	for _, c := range counts {
		if err := db.QueryRow(c.q, cutoff).Scan(c.dst); err != nil {
			return st, fmt.Errorf("count candidates: %w", err)
		}
	}
	if dryRun || st.Sessions == 0 {
		return st, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return st, err
	}
	defer tx.Rollback() // no-op after a successful Commit

	res, err := tx.Exec(rollupInsert, cutoff)
	if err != nil {
		return st, fmt.Errorf("rollup insert: %w", err)
	}
	st.RollupRows, _ = res.RowsAffected()

	// FK-safe order: permission_requests.event_id references events — keep
	// the approval history rows, drop the edge to the rows being deleted.
	// file_changes references events; both reference sessions (kept).
	steps := []string{
		`UPDATE permission_requests SET event_id = NULL
		  WHERE event_id IS NOT NULL AND session_id IN (SELECT id FROM (` + candidateSet + `))`,
		`DELETE FROM file_changes WHERE session_id IN (SELECT id FROM (` + candidateSet + `))`,
		`DELETE FROM events       WHERE session_id IN (SELECT id FROM (` + candidateSet + `))`,
		`DELETE FROM turns        WHERE session_id IN (SELECT id FROM (` + candidateSet + `))`,
		`UPDATE sessions SET pruned = 1 WHERE id IN (SELECT id FROM (` + candidateSet + `))`,
	}
	for _, q := range steps {
		if _, err := tx.Exec(q, cutoff); err != nil {
			return st, fmt.Errorf("prune step: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return st, err
	}

	// Reclaim the freed pages. VACUUM cannot run inside a transaction; the
	// store's single-connection pool serialises it against other writers.
	if _, err := db.Exec(`VACUUM`); err != nil {
		return st, fmt.Errorf("vacuum: %w", err)
	}
	return st, nil
}
```

- [x] **Run**: `go test ./internal/prune/` — expect PASS.
- [x] **Commit**: `git add -A tools/swarmery && git commit -m "feat(swarmery): retention engine — daily_rollups population + prune deletes"`

---

## Task 9: `swarmery prune` subcommand

**Files:**
- Modify: `cmd/swarmery/main.go` (doc comment 1–12; switch 51–87; usage 93–122; new funcs after `cmdBackup`)
- Create: `cmd/swarmery/prune_cli_test.go`
- Modify: `tools/swarmery/README.md` (commands section — add one `swarmery prune` entry mirroring the usage line)

- [x] **Write the failing test** — create `cmd/swarmery/prune_cli_test.go`:

```go
package main

import "testing"

func TestParseRetentionDays(t *testing.T) {
	cases := []struct {
		in      string
		want    int
		wantErr bool
	}{
		{"90d", 90, false},
		{"1d", 1, false},
		{"365d", 365, false},
		{"0d", 0, true},
		{"-5d", 0, true},
		{"90", 0, true},
		{"90h", 0, true},
		{"", 0, true},
		{"abcd", 0, true},
	}
	for _, c := range cases {
		got, err := parseRetentionDays(c.in)
		if c.wantErr != (err != nil) {
			t.Errorf("parseRetentionDays(%q) err = %v, wantErr %v", c.in, err, c.wantErr)
			continue
		}
		if !c.wantErr && got != c.want {
			t.Errorf("parseRetentionDays(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}
```

- [x] **Run and watch it fail**: `go test ./cmd/swarmery/` — expect FAIL: `undefined: parseRetentionDays`.

- [x] **Implement** — in `cmd/swarmery/main.go`:
  - Import `"github.com/atretyak1985/swarmery/tools/swarmery/internal/prune"` (import block 14–40).
  - Doc comment (1–12): add `//	swarmery prune                 retention: roll up + delete old sessions' raw rows`.
  - Switch (after `case "backup":`, line 60–61): add

```go
	case "prune":
		err = cmdPrune(os.Args[2:])
```

  - Usage (after the `swarmery backup` line, ~103): add

```go
  swarmery prune    [--db <path>] --older-than <Nd> [--dry-run]
                                   retention: write daily_rollups for sessions ended > Nd ago,
                                   delete their events/file_changes/turns (headers kept, pruned=1),
                                   VACUUM at the end; --dry-run prints per-table counts only
```

  - New functions (place after `cmdBackup`, ~line 246):

```go
// cmdPrune implements retention — see internal/prune. --older-than is
// REQUIRED (a destructive default would be a foot-gun); --dry-run prints the
// per-table candidate counts and writes nothing.
func cmdPrune(args []string) error {
	fs := flag.NewFlagSet("prune", flag.ExitOnError)
	dbPath := dbFlag(fs)
	olderThan := fs.String("older-than", "",
		"retention window, e.g. 90d — prune sessions that ENDED more than this long ago (required)")
	dryRun := fs.Bool("dry-run", false, "count what would be pruned per table; write nothing")
	fs.Parse(args)
	if fs.NArg() != 0 || *olderThan == "" {
		return fmt.Errorf("usage: swarmery prune [--db <path>] --older-than <Nd> [--dry-run]")
	}
	days, err := parseRetentionDays(*olderThan)
	if err != nil {
		return err
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02T15:04:05.000Z")

	if port := envPort(); daemonRunning(port) {
		log.Printf("warn: a swarmery daemon appears to be running on port %d — prune deletes rows and VACUUMs the same WAL; prefer stopping the daemon first", port)
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	st, err := prune.Run(db, cutoff, *dryRun)
	if err != nil {
		return err
	}
	mode := "pruned"
	if st.DryRun {
		mode = "would prune (dry-run)"
	}
	fmt.Printf("prune %s (cutoff %s)\n  %s:\n  sessions marked: %d\n  turns: %d\n  events: %d\n  file_changes: %d\n  daily_rollups rows written: %d\n",
		*dbPath, st.Cutoff, mode, st.Sessions, st.Turns, st.Events, st.FileChanges, st.RollupRows)
	return nil
}

// parseRetentionDays parses "90d" → 90. Days are the only supported unit:
// retention is a calendar policy, not duration arithmetic.
func parseRetentionDays(s string) (int, error) {
	v, ok := strings.CutSuffix(s, "d")
	if !ok {
		return 0, fmt.Errorf("--older-than wants <N>d (e.g. 90d), got %q", s)
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("--older-than wants a positive day count, got %q", s)
	}
	return n, nil
}
```

- [x] Add the same one-liner to `tools/swarmery/README.md`'s CLI/commands section (mirror the usage text; note `--dry-run` first-run recommendation).
- [x] **Run**: `go test ./cmd/... ./internal/...` then a smoke test: `go build -o /tmp/swarmery ./cmd/swarmery && /tmp/swarmery prune --db /tmp/prune-smoke.db --older-than 90d --dry-run` — prints zero counts against a fresh DB.
- [x] **Commit**: `git add -A tools/swarmery && git commit -m "feat(swarmery): swarmery prune subcommand (--older-than, --dry-run)"`

---

## Task 10: Analytics union over daily_rollups (pruned days)

**Files:**
- Create: `internal/api/analytics_rollup_test.go`
- Modify: `internal/api/analytics.go` (statsTimeseries 160–304; breakdownTurns 349–395 + new helper)

Scope (restating the honest boundary): exact union ONLY for `timeseries metric=cost|tokens × group=project` and `breakdown by=project` — the rollup grain has no model/agent/skill dimension. All other timeseries combinations set `approx: true` when the range overlaps rolled-up days. `runs`, agent/skill breakdowns, and the matrix stay live-only (documented).

- [x] **Write the failing test** — create `internal/api/analytics_rollup_test.go`:

```go
package api

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// rollupAnalyticsServer plants one project with a LIVE priced turn today plus
// a daily_rollups row 5 days ago (as `swarmery prune` would have written it:
// per-project, agent_id NULL) and the pruned session's bare header.
func rollupAnalyticsServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "rollup.db"))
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
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	today := todayStart.Add(12 * time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")
	prunedDay := todayStart.AddDate(0, 0, -5).Format("2006-01-02") // local-day key

	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen) VALUES
		(1, '/work/alpha', '-work-alpha', 'Alpha', ?)`, today)
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, pruned) VALUES
		(1, 1, 'live-1',   'active',    ?, 0),
		(2, 1, 'pruned-1', 'completed', ?, 1)`, today, today)
	mustExec(`INSERT INTO turns (session_id, seq, role, started_at, tokens_in, tokens_out, cost_usd)
		VALUES (1, 0, 'assistant', ?, 100, 50, 0.5)`, today)
	mustExec(`INSERT INTO daily_rollups
		(day, project_id, agent_id, sessions, tasks_done, tasks_reverted,
		 tool_calls, errors, tokens_in, tokens_out, cost_usd, wait_minutes)
		VALUES (?, 1, NULL, 3, 0, 0, 40, 2, 1000, 400, 2.0, 0)`, prunedDay)

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, prunedDay
}

func TestTimeseriesUnionsRollups(t *testing.T) {
	srv, prunedDay := rollupAnalyticsServer(t)
	var ts timeseriesDTO
	getJSON(t, srv.URL+"/api/stats/timeseries?metric=cost&group=project", &ts)
	if ts.Approx {
		t.Error("approx = true, want false (project grouping is exact over rollups)")
	}
	if len(ts.Series) != 1 || ts.Series[0].Key != "-work-alpha" {
		t.Fatalf("series = %+v, want one -work-alpha series", ts.Series)
	}
	if ts.Series[0].Total != 2.5 { // 0.5 live + 2.0 rolled up
		t.Errorf("total = %v, want 2.5", ts.Series[0].Total)
	}
	idx := -1
	for i, d := range ts.Buckets {
		if d == prunedDay {
			idx = i
		}
	}
	if idx == -1 {
		t.Fatalf("pruned day %s not in buckets %v", prunedDay, ts.Buckets)
	}
	if ts.Series[0].Values[idx] != 2.0 {
		t.Errorf("pruned-day value = %v, want 2.0", ts.Series[0].Values[idx])
	}
}

func TestTimeseriesApproxForNonProjectGroups(t *testing.T) {
	srv, _ := rollupAnalyticsServer(t)
	var ts timeseriesDTO
	getJSON(t, srv.URL+"/api/stats/timeseries?metric=cost&group=model", &ts)
	if !ts.Approx {
		t.Error("approx = false, want true (rollups carry no model grain)")
	}
	getJSON(t, srv.URL+"/api/stats/timeseries?metric=runs&group=agent", &ts)
	if !ts.Approx {
		t.Error("runs approx = false, want true (pruned days lost their events)")
	}
}

func TestBreakdownUnionsRollups(t *testing.T) {
	srv, _ := rollupAnalyticsServer(t)
	var rows []breakdownRow
	getJSON(t, srv.URL+"/api/stats/breakdown?by=project", &rows)
	if len(rows) != 1 || rows[0].Key != "-work-alpha" {
		t.Fatalf("rows = %+v, want one -work-alpha row", rows)
	}
	r := rows[0]
	if r.CostUSD == nil || *r.CostUSD != 2.5 {
		t.Errorf("cost = %v, want 2.5", r.CostUSD)
	}
	if r.TokensIn == nil || *r.TokensIn != 1100 || r.TokensOut == nil || *r.TokensOut != 450 {
		t.Errorf("tokens = %v/%v, want 1100/450", r.TokensIn, r.TokensOut)
	}
	if r.Sessions != 4 { // 1 live (has turns in range) + 3 rolled up
		t.Errorf("sessions = %d, want 4", r.Sessions)
	}
}
```

- [x] **Run and watch it fail**: `go test ./internal/api/ -run 'TestTimeseriesUnions|TestTimeseriesApprox|TestBreakdownUnions'` — expect FAIL: totals miss the rollup contribution (0.5 ≠ 2.5) and approx stays false.

- [x] **Implement** — in `internal/api/analytics.go`, `statsTimeseries` (160–304). After the two metric branches (the `if metric == "runs" { … } else { … }` block ends ~line 286) and BEFORE the `out := timeseriesDTO{…}` construction, insert:

```go
	// Retention union (ops-hygiene): days pruned by `swarmery prune` have no
	// raw turns — fold their daily_rollups (local-day, per-project, agent_id
	// NULL) into the same accumulator. Only the project grouping can be
	// served exactly: rollups carry no model/agent/skill dimension.
	rolledUp := false
	if metric != "runs" && group == "project" {
		rrows, err := h.DB.Query(`
			SELECT r.day, p.slug, p.name,
			       SUM(r.tokens_in), SUM(r.tokens_out), SUM(r.cost_usd)
			  FROM daily_rollups r
			  JOIN projects p ON p.id = r.project_id
			 WHERE r.day >= ? AND r.day <= ? AND r.agent_id IS NULL AND p.archived = 0
			 GROUP BY r.day, p.slug`, dr.days[0], dr.days[len(dr.days)-1])
		if err != nil {
			writeErr(w, err)
			return
		}
		defer rrows.Close()
		for rrows.Next() {
			var day, slug string
			var name sql.NullString
			var tin, tout int64
			var cost float64
			if err := rrows.Scan(&day, &slug, &name, &tin, &tout, &cost); err != nil {
				writeErr(w, err)
				return
			}
			idx, ok := dr.index[day]
			if !ok {
				continue
			}
			v := cost
			if metric == "tokens" {
				v = float64(tin + tout)
			}
			if v <= 0 {
				continue // honesty rule: an unpriced/empty rollup adds no $ point
			}
			a := get(slug, projLabel(name, slug))
			a.values[idx] += v
			a.total += v
		}
		if err := rrows.Err(); err != nil {
			writeErr(w, err)
			return
		}
		rolledUp = true
	}
```

  Then, after `out := timeseriesDTO{…}` is built and before the sort/`writeJSON` tail, insert:

```go
	// Groupings the rollups cannot reconstruct are flagged approximate when
	// the range overlaps rolled-up days — the reserved `approx` badge in the
	// frozen contract is finally honest instead of the series silently
	// under-reporting pruned history.
	if !rolledUp {
		var n int
		if err := h.DB.QueryRow(
			`SELECT COUNT(*) FROM daily_rollups WHERE day >= ? AND day <= ?`,
			dr.days[0], dr.days[len(dr.days)-1]).Scan(&n); err != nil {
			writeErr(w, err)
			return
		}
		out.Approx = n > 0
	}
```

  In `breakdownTurns` (349–395), change the tail from `return out, rows.Err()` to:

```go
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if by == "project" {
		if err := h.mergeProjectRollups(dr, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
```

  and add the helper below it:

```go
// mergeProjectRollups folds daily_rollups (days pruned by `swarmery prune`)
// into the by=project breakdown: cost/tokens/sessions accumulate, then the
// ranking is recomputed (cost desc, key asc — same order as the SQL).
func (h *Handler) mergeProjectRollups(dr dateRange, out *[]breakdownRow) error {
	rows, err := h.DB.Query(`
		SELECT p.slug, p.name,
		       SUM(r.cost_usd), SUM(r.tokens_in), SUM(r.tokens_out), SUM(r.sessions)
		  FROM daily_rollups r
		  JOIN projects p ON p.id = r.project_id
		 WHERE r.day >= ? AND r.day <= ? AND r.agent_id IS NULL AND p.archived = 0
		 GROUP BY p.slug`, dr.days[0], dr.days[len(dr.days)-1])
	if err != nil {
		return err
	}
	defer rows.Close()

	idx := map[string]int{}
	for i := range *out {
		idx[(*out)[i].Key] = i
	}
	for rows.Next() {
		var slug string
		var name sql.NullString
		var cost float64
		var tin, tout, sess int64
		if err := rows.Scan(&slug, &name, &cost, &tin, &tout, &sess); err != nil {
			return err
		}
		i, ok := idx[slug]
		if !ok {
			zin, zout := int64(0), int64(0)
			*out = append(*out, breakdownRow{Key: slug, Name: projLabel(name, slug),
				TokensIn: &zin, TokensOut: &zout})
			i = len(*out) - 1
			idx[slug] = i
		}
		r := &(*out)[i]
		*r.TokensIn += tin
		*r.TokensOut += tout
		r.Sessions += sess
		// Honesty rule carried over: rollups store 0 for unpriced days, so
		// only a positive rollup cost counts as "priced".
		if cost > 0 {
			c := cost
			if r.CostUSD != nil {
				c += *r.CostUSD
			}
			r.CostUSD = &c
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	sort.Slice(*out, func(i, j int) bool {
		ci, cj := 0.0, 0.0
		if (*out)[i].CostUSD != nil {
			ci = *(*out)[i].CostUSD
		}
		if (*out)[j].CostUSD != nil {
			cj = *(*out)[j].CostUSD
		}
		if ci != cj {
			return ci > cj
		}
		return (*out)[i].Key < (*out)[j].Key
	})
	return nil
}
```

  Also update the PHASE-1 header comment of analytics.go (lines 1–19) with one line: `// Retention (ops-hygiene): pruned days are served from daily_rollups for the project grain; other groupings set approx=true over such ranges.`

- [x] **Run everything**: `go test ./...` — expect PASS (the existing analytics tests still pass: their DBs have empty `daily_rollups`, so the union adds nothing and approx stays false).
- [x] **Full local CI parity**: `cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test ./... && cd web && npm run build`.
- [x] **Commit**: `git add -A tools/swarmery && git commit -m "feat(swarmery): analytics union over daily_rollups for pruned days"`

---

## Ship checklist (per feature — each is independently deployable)

- Pagination: Tasks 1–2. Outcomes: Tasks 3–5. CSV: Tasks 6–7. Retention: Tasks 8–10 (Task 8 depends on Task 3's migration 0014 only).
- No plugin semver bumps: `tools/swarmery` is outside the marketplace rules (own CI `.github/workflows/swarmery-ci.yml` runs `go test` + web build).
- Post-merge manual smoke: `make build && ./swarmery serve`, scroll Sessions past page 1, set an outcome, export a CSV, then `swarmery prune --older-than 365d --dry-run` against the live DB.
