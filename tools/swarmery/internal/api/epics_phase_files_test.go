package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/gitstat"
)

// GET /api/epics/{taskId}/phases/{phaseId}/files (phase 5, D-5): the files a
// phase's run actually changed, for the Forecast and actual tab's files row.
// Three sources, in order: a stored phase_actuals row for the CURRENT run
// (authoritative, never recomputed here — out of scope), a live git diff via
// actuals.Recorder.Compute when none is stored yet, or neither when the run
// has not finished.

type phaseFilesFixture struct {
	db              *sql.DB
	srv             string
	taskID, phaseID int64
}

// newPhaseFilesFixture seeds one epic_phases row with the given run columns.
// sessionUUID == "" leaves run_session_uuid NULL (the phase never ran).
func newPhaseFilesFixture(t *testing.T, sessionUUID, runState, branch, startPoint string) phaseFilesFixture {
	t.Helper()
	srv, db := reviewServer(t, t.TempDir())
	res, err := db.Exec(`INSERT INTO tasks (project_id, title, prompt, status, created_at, started_at, source, external_id)
		VALUES (1, 'Orders', 'goal', 'running', '2026-10-09T00:00:00Z', '2026-10-09T00:00:00Z', 'workspace', '2026-10-09-orders')`)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := res.LastInsertId()
	res, err = db.Exec(`INSERT INTO epic_phases
		(workspace_task_id, seq, name, doc_path, checkboxes_total, checkboxes_done,
		 run_session_uuid, run_state, run_branch, run_start_point)
		VALUES (?, 1, 'Phase 1', '/plan/phase-1.md', 3, 3, ?, ?, ?, ?)`,
		taskID, nullableStr(sessionUUID), runState, nullableStr(branch), nullableStr(startPoint))
	if err != nil {
		t.Fatal(err)
	}
	phaseID, _ := res.LastInsertId()
	return phaseFilesFixture{db: db, srv: srv.URL, taskID: taskID, phaseID: phaseID}
}

func (f phaseFilesFixture) url(taskID, phaseID int64) string {
	return fmt.Sprintf("%s/api/epics/%d/phases/%d/files", f.srv, taskID, phaseID)
}

func (f phaseFilesFixture) get(t *testing.T, taskID, phaseID int64) (int, phaseFilesDTO) {
	t.Helper()
	resp, err := http.Get(f.url(taskID, phaseID))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out phaseFilesDTO
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, out
}

// A stored phase_actuals row for the phase's CURRENT run is served as-is,
// live=false, with the row's own computed_at.
func TestPhaseFilesStored(t *testing.T) {
	f := newPhaseFilesFixture(t, "sess-1", "done", "swarm/phase-1", "abc123")
	if _, err := f.db.Exec(`INSERT INTO phase_actuals
		(phase_id, session_uuid, run_state, branch, start_point, files_json, areas_json,
		 area_depth, outcome, source, computed_at)
		VALUES (?, 'sess-1', 'done', 'swarm/phase-1', 'abc123',
		        '[{"path":"a.go","added":3,"removed":1}]', '["."]', 2, 'completed',
		        'run-end', '2026-12-01T00:00:00Z')`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	status, body := f.get(t, f.taskID, f.phaseID)
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	want := []gitstat.FileStat{{Path: "a.go", Added: 3, Removed: 1}}
	if len(body.Files) != 1 || body.Files[0] != want[0] {
		t.Errorf("files = %+v, want %+v", body.Files, want)
	}
	if body.Live {
		t.Error("a stored row must not read as live")
	}
	if body.MeasuredAt != "2026-12-01T00:00:00Z" {
		t.Errorf("measuredAt = %q", body.MeasuredAt)
	}
	if body.Reason != "" {
		t.Errorf("reason = %q, want empty for a measured row", body.Reason)
	}
}

// A phase addressed through the wrong task, or one that does not exist at
// all, is 404 — the same rule every other phase-scoped route applies.
func TestPhaseFilesUnknownPhase(t *testing.T) {
	f := newPhaseFilesFixture(t, "sess-1", "done", "swarm/phase-1", "abc123")
	if status, _ := f.get(t, f.taskID, 999999); status != http.StatusNotFound {
		t.Errorf("unknown phase = %d, want 404", status)
	}
	if status, _ := f.get(t, f.taskID+1, f.phaseID); status != http.StatusNotFound {
		t.Errorf("phase of another task = %d, want 404", status)
	}
}

// phaseFilesFakeGit always fails, standing in for a run branch whose worktree
// is gone — the undiffable case the live Compute path must still answer
// cleanly, never with a 500.
type phaseFilesFakeGit struct{}

func (phaseFilesFakeGit) Run(dir string, args ...string) (string, error) {
	return "", fmt.Errorf("fake git: no such repository %s", dir)
}

// A finished run with no stored phase_actuals row yet is measured LIVE
// (actuals.Recorder.Compute); when its branch cannot be diffed (no worktree),
// the response carries files: null and a non-empty reason, never a 500.
func TestPhaseFilesUndiffableLiveRun(t *testing.T) {
	f := newPhaseFilesFixture(t, "sess-2", "done", "swarm/phase-missing", "deadbeef")
	prevGit, prevRunRoot := phaseFilesGit, phaseFilesRunRoot
	AttachPhaseFiles(phaseFilesFakeGit{}, func(int64) (string, error) { return "/nonexistent/repo", nil })
	t.Cleanup(func() { AttachPhaseFiles(prevGit, prevRunRoot) })

	status, body := f.get(t, f.taskID, f.phaseID)
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if body.Files != nil {
		t.Errorf("files = %+v, want null", body.Files)
	}
	if body.Reason == "" {
		t.Error("reason must say why the run could not be diffed")
	}
	if !body.Live {
		t.Error("a measurement attempted right now must read as live")
	}
}
