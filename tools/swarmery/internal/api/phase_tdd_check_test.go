package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

// tddCheckStub is the TDD seam: every check passes and is counted.
type tddCheckStub struct{ got chan tddcheck.Request }

func (s *tddCheckStub) Check(_ context.Context, req tddcheck.Request) tddcheck.Verdict {
	s.got <- req
	return tddcheck.Passed()
}

// makeTDDCheckable stamps what a finished TDD-on run whose check never ran
// leaves behind: run done on its run branch, criteria ticked, no verdict.
func makeTDDCheckable(t *testing.T, db *sql.DB, phaseID int64) {
	t.Helper()
	if _, err := db.Exec(`UPDATE epic_phases
		SET run_state='done', run_branch=?, run_start_point='start-sha',
		    tdd_mode='on', tdd_verdict='', checkboxes_done=checkboxes_total
		WHERE id=?`, runcore.PhaseBranch(phaseID), phaseID); err != nil {
		t.Fatal(err)
	}
}

func phaseTDDCheckURL(srv *httptest.Server, taskID, phaseID int64) string {
	return srv.URL + "/api/epics/" + i64(taskID) + "/phases/" + i64(phaseID) + "/tdd-check"
}

func TestPhaseTDDCheck_Accepted_202(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeTDDCheckable(t, db, p1)
	svc, _ := attachReverify(t, db)
	stub := &tddCheckStub{got: make(chan tddcheck.Request, 1)}
	svc.TDD = stub

	resp := postPhase(t, phaseTDDCheckURL(srv, taskID, p1))
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	var body struct {
		Started bool `json:"started"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.Started {
		t.Errorf("body.started = false, want true")
	}
	// The check itself only runs when the project declares suites; either way the
	// slot is released and a verdict is stamped.
	deadline := time.Now().Add(5 * time.Second)
	for {
		var v string
		if err := db.QueryRow(`SELECT tdd_verdict FROM epic_phases WHERE id=?`, p1).Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v != "" && !svc.InFlight(p1) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no verdict stamped / slot still held (verdict %q)", v)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPhaseTDDCheck_TDDOff_422(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeTDDCheckable(t, db, p1)
	if _, err := db.Exec(`UPDATE epic_phases SET tdd_mode='off' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	attachReverify(t, db)

	resp := postPhase(t, phaseTDDCheckURL(srv, taskID, p1))
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != "tdd-off" {
		t.Errorf("code = %v, want tdd-off", body["code"])
	}
}

func TestPhaseTDDCheck_Running_409(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeTDDCheckable(t, db, p1)
	if _, err := db.Exec(`UPDATE epic_phases SET run_state='running' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	attachReverify(t, db)

	resp := postPhase(t, phaseTDDCheckURL(srv, taskID, p1))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != "already-running" {
		t.Errorf("code = %v, want already-running", body["code"])
	}
}

// The phase JSON answers canCheckTDD for the same fixtures the endpoint judges.
func TestEpicPayloadCanCheckTDD(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, p2 := fixturePhaseIDs(t, db, taskID)
	makeTDDCheckable(t, db, p1)

	list := func() map[int64]epicPhaseDTO {
		t.Helper()
		resp, err := http.Get(srv.URL + "/api/epics?projectId=1")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var epics []epicDTO
		if err := json.NewDecoder(resp.Body).Decode(&epics); err != nil {
			t.Fatal(err)
		}
		if len(epics) != 1 {
			t.Fatalf("epics = %d, want 1", len(epics))
		}
		out := map[int64]epicPhaseDTO{}
		for _, p := range epics[0].Phases {
			out[p.ID] = p
		}
		return out
	}

	got := list()
	if !got[p1].CanCheckTDD {
		t.Error("phase 1 canCheckTDD = false, want true (TDD on, no verdict, run branch, done)")
	}
	if got[p2].CanCheckTDD {
		t.Error("phase 2 canCheckTDD = true, want false (never ran, TDD off)")
	}

	steps := []struct {
		name, sql string
	}{
		{"tdd off", `UPDATE epic_phases SET tdd_mode='off' WHERE id=?`},
		{"verdict stamped", `UPDATE epic_phases SET tdd_verdict='fail' WHERE id=?`},
		{"running", `UPDATE epic_phases SET run_state='running' WHERE id=?`},
		{"no run branch", `UPDATE epic_phases SET run_branch='' WHERE id=?`},
	}
	for _, st := range steps {
		makeTDDCheckable(t, db, p1)
		if _, err := db.Exec(st.sql, p1); err != nil {
			t.Fatal(err)
		}
		if list()[p1].CanCheckTDD {
			t.Errorf("%s: canCheckTDD = true, want false", st.name)
		}
	}

	// A plan run active on the plan.
	makeTDDCheckable(t, db, p1)
	if _, err := db.Exec(`INSERT INTO plan_runs (workspace_task_id, run_state) VALUES (?, 'running')`, taskID); err != nil {
		t.Fatal(err)
	}
	if list()[p1].CanCheckTDD {
		t.Error("plan run active: canCheckTDD = true, want false")
	}
}
