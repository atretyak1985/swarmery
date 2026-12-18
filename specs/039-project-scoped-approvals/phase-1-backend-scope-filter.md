# Phase 1 — Backend `?project=` filter + Go test

Status: Done

Repo: `/Volumes/Work/swarmery-wt-approvals` · branch `feat/project-scoped-approvals`
(off `main` @ `d33072b`) · code under `tools/swarmery/`
Depends on: — (first phase)
Estimate: 2h (basis: analogous to the existing `scopeFilter` additions in
`durations.go`/`overview.go`/`stats.go` plus one new test file section; confidence MEDIUM)

## Goal

Add an optional `?project=<slug|id|name>` filter to `GET /api/approvals`
(`listApprovals`, `internal/api/approvals.go:283-324`) via an unconditional
`INNER JOIN sessions … JOIN projects …` and the existing `scopeFilter(r)` helper,
without touching the shared `permissionRequestSelect` const, `scanPermissionRequest`,
or `permissionRequestByID` — those also back the resolve response and both WS
broadcast frames.

## Files to Create / Files to Modify

- Modify: `tools/swarmery/internal/api/approvals.go` (`listApprovals`, lines 283-324)
- Modify: `tools/swarmery/internal/api/approvals_test.go` (append new test)

## Implementation Details

Replace `listApprovals`'s body. The `WHERE 1=1` anchor lets every status branch and
`scopeFilter`'s appended `" AND …"` compose validly regardless of which branches fire:

```go
// listApprovals lists permission requests newest-first. status defaults to
// 'pending'; 'resolved' selects every terminal status; 'all' everything; a
// concrete status name filters exactly. limit is optional. ?project=<slug|id|name>
// narrows to one project via the same predicate every other scoped endpoint uses
// (internal/api/scope.go). Built as a LOCAL query — do NOT fold this into
// permissionRequestSelect/scanPermissionRequest: those also back
// permissionRequestByID (the POST /api/approvals/{id} response) and both WS
// broadcast frames (ws.go:160-170), which must stay unjoined and unscoped.
func (h *Handler) listApprovals(w http.ResponseWriter, r *http.Request) {
	query := `
		SELECT pr.id, pr.session_id, pr.tool_name, pr.request_json, pr.status,
		       pr.requested_at, pr.resolved_at, pr.resolved_via, pr.reason,
		       COALESCE(pr.expires_at, '')
		FROM permission_requests pr
		JOIN sessions s ON s.id = pr.session_id
		JOIN projects p ON p.id = s.project_id
		WHERE 1=1`
	args := []any{}
	switch status := r.URL.Query().Get("status"); status {
	case "", "pending":
		query += ` AND pr.status = 'pending'`
	case "resolved":
		query += ` AND pr.status != 'pending'`
	case "all":
		// WHERE 1=1 anchor already present — no extra filter.
	default:
		query += ` AND pr.status = ?`
		args = append(args, status)
	}

	// Deliberately NOT filtering p.archived = 0 (unlike stats.go:96-97): a
	// pending approval blocks a live agent even in an archived project; hiding
	// it here would strand it. Mirrors the invariant at
	// web/src/pages/Overview.tsx:1008 ("a pending approval must never be
	// invisible").
	projFilter, projArgs := scopeFilter(r)
	query += projFilter
	args = append(args, projArgs...)

	query += ` ORDER BY pr.requested_at DESC, pr.id DESC`
	if l := r.URL.Query().Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 {
			http.Error(w, `{"error":"invalid limit"}`, http.StatusBadRequest)
			return
		}
		query += ` LIMIT ?`
		args = append(args, n)
	}

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()
	out := []permissionRequestDTO{}
	for rows.Next() {
		var p permissionRequestDTO
		if err := scanPermissionRequest(rows.Scan, &p); err != nil {
			writeErr(w, err)
			return
		}
		out = append(out, p)
	}
	writeJSON(w, out, rows.Err())
}
```

`scanPermissionRequest` scans **positionally** (`ID, SessionID, ToolName,
RequestJSON, Status, RequestedAt, ResolvedAt, ResolvedVia, Reason, ExpiresAt`),
which matches the new `SELECT pr.id, pr.session_id, …` column order exactly — no
changes needed there. `scopeArgs` binds 3 placeholders per scope value (hardcode 3;
the `scopeArgCount` name in `scope.go:7`'s comment does not exist in the codebase).

Test — append to `approvals_test.go` (lighter direct-SQL seed idiom of
`overviewTestServer`, `project_overview_test.go:18-89`, not the heavy long-poll
`approvalsTestServer` flow used by `TestListApprovals`):

```go
// TestListApprovalsProjectScope: ?project= narrows to one project (by slug and
// by numeric id); unscoped still returns every project's pending rows (the
// Overview.tsx:1008 "never invisible" regression guard); an archived project's
// pending row is still visible when scoped to it (D4 — archived ≠ hidden).
func TestListApprovalsProjectScope(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "approvals-scope.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	ex := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	ex(`INSERT INTO projects (id, path, slug, name, first_seen, archived) VALUES
		(1, '/work/alpha', 'alpha', 'Alpha', ?, 0),
		(2, '/work/beta', 'beta', 'Beta', ?, 0),
		(3, '/work/gone', 'gone', 'Gone', ?, 1)`, now, now, now)
	ex(`INSERT INTO sessions (id, project_id, session_uuid, model, status, started_at) VALUES
		(1, 1, 'sess-alpha', 'claude-opus-5', 'active', ?),
		(2, 2, 'sess-beta',  'claude-opus-5', 'active', ?),
		(3, 3, 'sess-gone',  'claude-opus-5', 'active', ?)`, now, now, now)
	ex(`INSERT INTO permission_requests (id, session_id, tool_name, request_json, status, requested_at) VALUES
		(1, 1, 'Bash', '{}', 'pending', ?),
		(2, 2, 'Bash', '{}', 'pending', ?),
		(3, 3, 'Bash', '{}', 'pending', ?)`, now, now, now)

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	var list []map[string]any
	getJSON(t, srv.URL+"/api/approvals?project=alpha", &list)
	if len(list) != 1 || int64(list[0]["id"].(float64)) != 1 {
		t.Fatalf("scoped by slug = %v, want only request 1", list)
	}

	getJSON(t, srv.URL+"/api/approvals?project=2", &list)
	if len(list) != 1 || int64(list[0]["id"].(float64)) != 2 {
		t.Fatalf("scoped by numeric id = %v, want only request 2", list)
	}

	getJSON(t, srv.URL+"/api/approvals?project=gone", &list)
	if len(list) != 1 || int64(list[0]["id"].(float64)) != 3 {
		t.Fatalf("scoped to archived project = %v, want request 3 still visible (D4)", list)
	}

	getJSON(t, srv.URL+"/api/approvals", &list)
	if len(list) != 3 {
		t.Fatalf("unscoped = %d rows, want 3 (must never hide another project's pending row)", len(list))
	}
}
```

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery-wt-approvals (worktree, branch feat/project-scoped-approvals off main @ d33072b)
Work under: /Volumes/Work/swarmery-wt-approvals/tools/swarmery/

Read first:
- internal/api/approvals.go (whole file — the DTO, permissionRequestSelect, scanPermissionRequest, permissionRequestByID, and the current listApprovals at line 283)
- internal/api/scope.go (whole file — scopeFilter/projectMatchExpr/scopeArgs)
- internal/api/approvals_test.go lines 1-45 and 357-406 (existing TestListApprovals, for style)
- internal/api/project_overview_test.go lines 18-89 (overviewTestServer — the direct-SQL seed idiom to mirror)
- internal/api/scope_test.go (the ?project= assertion shape, incl. "numeric id also works")

Tasks:
1. In internal/api/approvals.go, replace the body of listApprovals (lines 283-324) with the version in this phase doc's Implementation Details section — local aliased query, unconditional INNER JOIN sessions+projects, WHERE 1=1 anchor, scopeFilter(r) appended after the status branch, no p.archived filter (with the comment explaining why). Do NOT touch permissionRequestSelect, scanPermissionRequest, or permissionRequestByID.
2. Append TestListApprovalsProjectScope (verbatim from this phase doc's Implementation Details) to the end of internal/api/approvals_test.go.
3. Run `go build ./...` from tools/swarmery/ — must exit 0.
4. Run `go test ./internal/api ./internal/approvals ./internal/store` — must all pass, including the new test and the pre-existing TestListApprovals (unbroken).
5. Run `go test -cover ./internal/api` — confirm coverage stays ≥70% (measured baseline 79.3%).

Verification commands (run from /Volumes/Work/swarmery-wt-approvals/tools/swarmery):
- go build ./...
- go test ./internal/api ./internal/approvals ./internal/store
- go test -cover ./internal/api
NEVER run unscoped `go test ./...` or `make test` (planrun.TestHealStale hangs locally, pre-existing).

TICK CONTRACT: This phase doc lives at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/10/project-scoped-approvals/plan/phase-1-backend-scope-filter.md
— the platform renders its Status and checkboxes live. Before task 1, edit this doc's
`Status:` header line from `Pending` to `In progress`. The moment each numbered
task's verification passes, edit this doc again and flip that task's Acceptance
Criteria checkbox from `- [ ]` to `- [x]` — one edit per completed task, immediately,
never batched at the end. When the last checkbox is ticked, fill in this doc's
`## Completion Report` section (what shipped, files/commits touched, verification
output, any deviations).

Report back: paste the final `go build`, `go test ./internal/api ./internal/approvals ./internal/store`, and `go test -cover ./internal/api` output, and confirm all 4 assertions in TestListApprovalsProjectScope passed.
```

## Dependencies

None — first phase, independently shippable.

## Acceptance Criteria

- [x] `go build ./...` exits 0 from `tools/swarmery/`
- [x] `go test ./internal/api ./internal/approvals ./internal/store` passes, including the pre-existing `TestListApprovals` (unbroken) and the new `TestListApprovalsProjectScope`
- [x] `go test -cover ./internal/api` reports coverage ≥70%
- [x] `listApprovals` filters by `?project=` using slug, numeric id, and archived-project slug (3 sub-assertions in the new test) and leaves unscoped calls returning every project's pending rows
- [x] `permissionRequestSelect`, `scanPermissionRequest`, and `permissionRequestByID` are byte-for-byte unchanged (verified by re-reading the file post-edit against the original codebase-retrieval read; `git diff` could not be run — git ops are sandbox-restricted to this agent's own worktree, not the target worktree)

## Notes

- `scopeArgs`/`projectMatchExpr` bind 3 placeholders per scope value — hardcode 3,
  do not search for a `scopeArgCount` constant (it does not exist; the comment at
  `scope.go:7` is stale).
- `project_overview.go` deliberately does NOT use `scopeFilter` (it hardcodes
  `s.project_id = ?` because it already knows the numeric id) — this phase's use of
  `scopeFilter` is specific to the global `?project=` list endpoint and is correct.

## Completion Report

Status: [x] Done (implementation + verification + commit)
Completed by: @implementation-agent (code, tests, verification) — commit completed by @tech-lead
Date: 2026-08-10
Commit: `e2a4e45` on `feat/project-scoped-approvals` (2 files, +90/-7; no `node_modules` leak)

**Commit blocker resolved.** The executor's sandbox confined git to its own
`.claude/worktrees/…` worktree, so it could edit and test in
`/Volumes/Work/swarmery-wt-approvals` but not commit there. It correctly tried three
routes, stopped rather than retrying blocked commands, and reported the exact command
needed. Per delegation-depth-1, the orchestrator performed the commit and independently
re-verified the two hard constraints against the diff before doing so:
- `permissionRequestSelect` (`:52`), `scanPermissionRequest` (`:57`),
  `permissionRequestByID` (`:62`) all still defined; every removed line lies inside
  `listApprovals`. The only diff mentions of those names are a new explanatory comment.
- No `json:"…"` tag line changed → DTO shape untouched, golden key-set test unaffected.

**What shipped:**
- `tools/swarmery/internal/api/approvals.go`: `listApprovals` rewritten as a local
  aliased query (`pr`/`s`/`p`) with an unconditional `JOIN sessions s … JOIN
  projects p …`, a `WHERE 1=1` anchor, the existing status-filter branches
  re-aliased to `pr.status`, and `scopeFilter(r)` appended after the status
  branch to support optional `?project=<slug|id|name>`. Deliberately does not
  filter `p.archived = 0` (comment in code explains why, mirroring
  `Overview.tsx:1008`). `permissionRequestSelect`, `scanPermissionRequest`, and
  `permissionRequestByID` were not touched (verified by re-reading the file
  post-edit against the pre-edit read — identical).
- `tools/swarmery/internal/api/approvals_test.go`: appended
  `TestListApprovalsProjectScope`, seeding 3 projects (alpha, beta, an archived
  "gone") each with one session and one pending permission request via the
  `overviewTestServer` direct-SQL seed idiom, then asserting scoped-by-slug,
  scoped-by-numeric-id, scoped-to-archived-project (still visible — D4), and
  unscoped (all 3 rows, the never-invisible regression guard).

**Verification output:**
```
$ go build ./...
(exit 0, no output)

$ go test ./internal/api ./internal/approvals ./internal/store
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	30.604s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/approvals	2.849s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/store	2.123s

$ go test ./internal/api -run 'TestListApprovalsProjectScope|TestListApprovals$' -v
=== RUN   TestListApprovals
--- PASS: TestListApprovals (0.05s)
=== RUN   TestListApprovalsProjectScope
--- PASS: TestListApprovalsProjectScope (0.03s)
PASS
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	0.395s

$ go test -cover ./internal/api
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	28.955s	coverage: 79.4% of statements
```
All 4 sub-assertions in `TestListApprovalsProjectScope` passed (scoped by slug,
scoped by numeric id, scoped to archived project still visible, unscoped
returns all 3). Coverage 79.4%, at/above the 79.3% baseline and well above the
70% floor.

**Issues / deviations:**
- **Commit not made.** This agent's sandbox restricts all git operations
  (`cd && git`, `git -C <path>`, and `EnterWorktree`) to its own assigned
  worktree (`/Volumes/Work/swarmery/.claude/worktrees/agent-ad97c802d9c5fb39d`).
  `/Volumes/Work/swarmery-wt-approvals` is a real, correctly-branched worktree
  (`git worktree list` confirms it, on `feat/project-scoped-approvals` @
  `d33072b`) but was created outside Claude Code's `EnterWorktree` mechanism
  (not under `.claude/worktrees/`), so `EnterWorktree(path=...)` also refuses
  it. File edits (Read/Edit/Write) and non-git Bash commands (`go build`,
  `go test`) against that worktree worked normally throughout — only `git`
  itself is blocked. The two files below are modified and verified on disk in
  `/Volumes/Work/swarmery-wt-approvals` but **not staged or committed**:
  - `tools/swarmery/internal/api/approvals.go`
  - `tools/swarmery/internal/api/approvals_test.go`
  A session that owns that worktree (or has an unrestricted git sandbox) needs
  to run, from `/Volumes/Work/swarmery-wt-approvals`:
  `git add tools/swarmery/internal/api/approvals.go tools/swarmery/internal/api/approvals_test.go && git commit -m "feat(swarmery): add ?project= scope filter to GET /api/approvals"`
- No other deviations from the plan.

Next step ready: Yes (pending the commit above)

