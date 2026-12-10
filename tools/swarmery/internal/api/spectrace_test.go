package api

// SC-7: the spec coverage in GET /api/epics joins spec_trace — each criterion
// answers its test state, the backing test paths and the phase that proved it,
// beside (never merged into) the phases that merely claim it.

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestListEpicsSpecTraceStateAndTests(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	if _, err := db.Exec(`INSERT INTO spec_criteria (workspace_task_id, pos, cid, text, done, line)
		VALUES (?, 0, 'SC-1', 'first', 0, 2), (?, 1, 'SC-2', 'second', 0, 3)`, taskID, taskID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET covers='["SC-1","SC-2"]' WHERE workspace_task_id=? AND seq=2`, taskID); err != nil {
		t.Fatal(err)
	}
	var phase2 int64
	if err := db.QueryRow(`SELECT id FROM epic_phases WHERE workspace_task_id=? AND seq=2`, taskID).Scan(&phase2); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO spec_trace (task_id, sc_id, state, tests_json, phase_id, updated_at)
		VALUES (?, 'SC-1', 'verified', '["internal/a/a_test.go","web/src/b.test.tsx"]', ?, '2026-12-10T00:00:00Z')`,
		taskID, phase2); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(srv.URL + "/api/epics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw []struct {
		Spec struct {
			Criteria []map[string]json.RawMessage `json:"criteria"`
		} `json:"spec"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 || len(raw[0].Spec.Criteria) != 2 {
		t.Fatalf("epics = %+v, want one epic with two criteria", raw)
	}
	c1, c2 := raw[0].Spec.Criteria[0], raw[0].Spec.Criteria[1]

	if got := string(c1["state"]); got != `"verified"` {
		t.Errorf("SC-1 state = %s, want \"verified\"", got)
	}
	var tests []string
	if err := json.Unmarshal(c1["tests"], &tests); err != nil {
		t.Fatalf("SC-1 tests = %s: %v", c1["tests"], err)
	}
	if !reflect.DeepEqual(tests, []string{"internal/a/a_test.go", "web/src/b.test.tsx"}) {
		t.Errorf("SC-1 tests = %v", tests)
	}
	if got := string(c1["testPhase"]); got != "2" {
		t.Errorf("SC-1 testPhase = %s, want 2 (the proving phase's seq)", got)
	}
	// The claim is untouched by the trace: coveredBy stays the Covers join.
	if got := string(c1["coveredBy"]); got != "[2]" {
		t.Errorf("SC-1 coveredBy = %s, want [2]", got)
	}

	// No trace row: state null (not computed — quality off or not run yet),
	// tests [] (never null), testPhase null.
	if got := string(c2["state"]); got != "null" {
		t.Errorf("SC-2 state = %s, want null", got)
	}
	if got := string(c2["tests"]); got != "[]" {
		t.Errorf("SC-2 tests = %s, want []", got)
	}
	if got := string(c2["testPhase"]); got != "null" {
		t.Errorf("SC-2 testPhase = %s, want null", got)
	}
}
