# Step 01 — Graceful Stop endpoint

**Repo:** `/Volumes/Work/swarmery` (worktree off `main`) · **Branch:** `feat/swarmery-session-tri-state` · **Depends on:** — · **Estimate:** 1–2 h

## Objective

`POST /api/sessions/{id}/stop`: end a session as `completed` (not `killed`). If the process is alive and provably ours — SIGTERM + the existing SIGKILL escalation; if there is no PID or the guard fails — still close the row. 409 only when already finished, 404 on unknown id.

## Read first

- `tools/swarmery/internal/api/prockill.go` — `KillSession`, `escalateKill`, `killEscalationDelay`, `hookSessionStart` (identity-guard pattern to mirror)
- `tools/swarmery/internal/api/prockill_test.go` — `openKillTestDB` helper and test style
- `tools/swarmery/internal/api/routes.go:71-78` — route block to extend
- `tools/swarmery/internal/procwatch/procwatch.go` — `StateRunning/StateOrphaned/StateDead`

## Steps

- [ ] **1. Write failing tests** — create `tools/swarmery/internal/api/procstop_test.go`:

```go
package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postStop(t *testing.T, h interface {
	StopSession(w http.ResponseWriter, r *http.Request)
}, id string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/sessions/"+id+"/stop", strings.NewReader(``))
	req.SetPathValue("id", id)
	w := httptest.NewRecorder()
	h.StopSession(w, req)
	return w
}

func TestStopSession_NotFound(t *testing.T) {
	h := openKillTestDB(t)
	if w := postStop(t, h, "9999"); w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestStopSession_AlreadyFinished(t *testing.T) {
	h := openKillTestDB(t)
	h.DB.Exec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, source)
		VALUES (1, 1, 'done-uuid', 'completed', '2024-01-01T00:00:00Z', 'jsonl')`)
	if w := postStop(t, h, "1"); w.Code != http.StatusConflict {
		t.Errorf("expected 409, got %d; body: %s", w.Code, w.Body.String())
	}

	h.DB.Exec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, source)
		VALUES (2, 1, 'killed-uuid', 'killed', '2024-01-01T00:00:00Z', 'jsonl')`)
	if w := postStop(t, h, "2"); w.Code != http.StatusConflict {
		t.Errorf("expected 409 for killed, got %d", w.Code)
	}
}

// No PID at all — Stop must still close the row (this is the case Kill 409s on).
func TestStopSession_NoPID_MarksCompleted(t *testing.T) {
	h := openKillTestDB(t)
	h.DB.Exec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, source)
		VALUES (3, 1, 'zombie-uuid', 'idle', '2024-01-01T00:00:00Z', 'jsonl')`)

	if w := postStop(t, h, "3"); w.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d; body: %s", w.Code, w.Body.String())
	}
	var status, procState string
	var endedAt string
	if err := h.DB.QueryRow(
		`SELECT status, COALESCE(proc_state,''), COALESCE(ended_at,'') FROM sessions WHERE id = 3`,
	).Scan(&status, &procState, &endedAt); err != nil {
		t.Fatal(err)
	}
	if status != "completed" || procState != "dead" || endedAt == "" {
		t.Errorf("row = status %q proc_state %q ended_at %q, want completed/dead/non-empty", status, procState, endedAt)
	}
}

// PID known but process already dead — no signal path, still 202 + completed.
func TestStopSession_DeadProc_MarksCompleted(t *testing.T) {
	h := openKillTestDB(t)
	h.DB.Exec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, source, pid, proc_state, ended_at)
		VALUES (4, 1, 'deadproc-uuid', 'active', '2024-01-01T00:00:00Z', 'jsonl', 1234, 'dead', '2024-01-01T05:00:00Z')`)

	if w := postStop(t, h, "4"); w.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d; body: %s", w.Code, w.Body.String())
	}
	var status, endedAt string
	h.DB.QueryRow(`SELECT status, ended_at FROM sessions WHERE id = 4`).Scan(&status, &endedAt)
	if status != "completed" {
		t.Errorf("status = %q, want completed", status)
	}
	// ended_at is "last activity" — Stop must NOT overwrite an existing value.
	if endedAt != "2024-01-01T05:00:00Z" {
		t.Errorf("ended_at = %q, want preserved 2024-01-01T05:00:00Z", endedAt)
	}
}

func TestStopSession_InvalidID(t *testing.T) {
	h := openKillTestDB(t)
	if w := postStop(t, h, "abc"); w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}
```

- [ ] **2. Run tests, verify they fail**

Run: `cd tools/swarmery && go test ./internal/api -run TestStopSession -v`
Expected: compile error `h.StopSession undefined` (that IS the failing state).

- [ ] **3. Implement** — create `tools/swarmery/internal/api/procstop.go`:

```go
package api

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procwatch"
)

// StopSession implements POST /api/sessions/{id}/stop.
//
// Stop is the graceful sibling of KillSession: the session ends as
// 'completed' (not 'killed'), and it succeeds even with no known PID — a
// zombie row must always be closable. When the process IS alive and provably
// the same claude process, it gets the same SIGTERM + SIGKILL escalation as
// Kill; any identity-guard failure silently downgrades to "mark only".
//
// Unlike 'killed', 'completed' is not terminal in ingest: a stopped session
// that later produces transcript records legitimately resurrects to active.
func (h *Handler) StopSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	var (
		status        string
		pid           sql.NullInt64
		procStartedAt sql.NullString
		procState     sql.NullString
		sessionUUID   string
	)
	err = h.DB.QueryRow(
		`SELECT session_uuid, status, pid, proc_started_at, proc_state FROM sessions WHERE id = ?`, id,
	).Scan(&sessionUUID, &status, &pid, &procStartedAt, &procState)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, `{"error":"session not found"}`, http.StatusNotFound)
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	if status == "completed" || status == "killed" {
		http.Error(w, `{"error":"session already finished"}`, http.StatusConflict)
		return
	}

	signalled := false
	if pid.Valid && pid.Int64 > 0 &&
		(procState.String == procwatch.StateRunning || procState.String == procwatch.StateOrphaned) {
		info, infoErr := procwatch.OsProvider{}.Info(int(pid.Int64))
		alive := infoErr == nil && info != nil &&
			strings.Contains(strings.ToLower(info.Command), "claude") &&
			(procStartedAt.String == "" || info.StartTime == procStartedAt.String)
		if alive {
			if killErr := syscall.Kill(int(pid.Int64), syscall.SIGTERM); killErr != nil {
				log.Printf("procstop: SIGTERM pid %d (session %s): %v", pid.Int64, sessionUUID, killErr)
			} else {
				signalled = true
				go escalateKill(int(pid.Int64), procStartedAt.String, sessionUUID, killEscalationDelay())
			}
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := h.DB.Exec(
		`UPDATE sessions SET status = 'completed', proc_state = ?, proc_checked_at = ?,
		 ended_at = COALESCE(ended_at, ?) WHERE id = ?`,
		procwatch.StateDead, now, now, id); err != nil {
		writeErr(w, err)
		return
	}
	log.Printf("procstop: session %s stopped (signalled=%v)", sessionUUID, signalled)
	publishSessionUpdated(id)
	w.WriteHeader(http.StatusAccepted)
}
```

- [ ] **4. Register the route** — `tools/swarmery/internal/api/routes.go`, directly under the kill line:

```go
	mux.HandleFunc("POST /api/sessions/{id}/kill", requireLocalOrigin(h.KillSession))
	// graceful stop — SIGTERM (escalated) but the row ends as 'completed', not
	// 'killed'; also the only way to close a zombie row with no known PID.
	mux.HandleFunc("POST /api/sessions/{id}/stop", requireLocalOrigin(h.StopSession))
```

- [ ] **5. Run tests, verify green**

Run: `cd tools/swarmery && go test ./internal/api -run TestStopSession -v`
Expected: 5 PASS. Then full gate: `make test` — all packages green.

- [ ] **6. Commit**

```bash
git add tools/swarmery/internal/api/procstop.go tools/swarmery/internal/api/procstop_test.go tools/swarmery/internal/api/routes.go
git commit -m "feat(swarmery): graceful stop endpoint — session ends as completed, not killed"
```

## Copy-paste agent prompt

```
Repo /Volumes/Work/swarmery, branch feat/swarmery-session-tri-state (create off main in a fresh worktree; do not touch uncommitted Overview.tsx edits in the primary checkout).

Read first: tools/swarmery/internal/api/prockill.go, prockill_test.go, routes.go:71-78, internal/procwatch/procwatch.go.

Task: add POST /api/sessions/{id}/stop per the step doc
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/session-states-simplification/plan/step-01-stop-endpoint.md
— follow its 6 checkbox steps exactly (tests first; the exact test and handler code is in the doc).

Verify: cd tools/swarmery && go test ./internal/api -run TestStopSession -v (5 PASS), then make test (all green).
Report back: test output tail, files changed, commit hash.
```

## Acceptance criteria

- [ ] `go test ./internal/api -run TestStopSession -v` → 5/5 PASS
- [ ] `cd tools/swarmery && make test` green (vet + full suite)
- [ ] Manual: `curl -i -X POST http://localhost:7777/api/sessions/<live-id>/stop` → `202`, session flips to done in the UI within one WS push (no reload)
- [ ] Kill endpoint behavior unchanged (`go test ./internal/api -run TestKillSession -v` still green)
