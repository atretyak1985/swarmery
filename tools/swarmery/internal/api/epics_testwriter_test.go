package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The phase DTO carries the strict test-writer stage (phaserun/testwriter.go,
// migration 0148) as testWriter {state, commit, reason}: what the stage did on the
// phase's current run, or null when that run never ran it (SC-8).
func TestEpicPhaseDTOCarriesTestWriter(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	mustExecEpics(t, db, `UPDATE epic_phases SET testwriter_state='failed', testwriter_commit='abc1234',
		testwriter_reason='the suites pass at the test-writer''s commit abc1234: its tests prove nothing'
		WHERE workspace_task_id=? AND seq=1`, taskID)

	resp, err := http.Get(srv.URL + "/api/epics?projectId=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw []struct {
		Phases []map[string]json.RawMessage `json:"phases"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 || len(raw[0].Phases) != 2 {
		t.Fatalf("raw epics = %+v", raw)
	}

	tw, ok := raw[0].Phases[0]["testWriter"]
	if !ok {
		t.Fatal("testWriter missing from the phase DTO")
	}
	var got struct {
		State  string `json:"state"`
		Commit string `json:"commit"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(tw, &got); err != nil {
		t.Fatalf("testWriter = %s: %v", tw, err)
	}
	if got.State != "failed" || got.Commit != "abc1234" || got.Reason == "" {
		t.Errorf("testWriter = %+v, want state failed, its commit and its reason", got)
	}

	never, ok := raw[0].Phases[1]["testWriter"]
	if !ok {
		t.Fatal("testWriter missing from a phase that never ran the stage (want null, not absent)")
	}
	if string(never) != "null" {
		t.Errorf("testWriter of a phase that never ran the stage = %s, want null", never)
	}
}
