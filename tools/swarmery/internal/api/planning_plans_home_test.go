package api

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// SC-13: the wizard saves a new plan into the project's own specs/ — so a
// project with no plans home (its root is no git repository and its
// project.json names no plansRepo) cannot start one: 409 with the
// machine-readable code plans-home-missing, and no planner is spawned.
func TestStartPlanning_SC13_409WhenProjectHasNoPlansHome(t *testing.T) {
	r := &planStubRunner{}
	srv, db, _ := serverWithPlanning(t, r)
	if _, err := db.Exec(`UPDATE projects SET path = ? WHERE id = 1`, t.TempDir()); err != nil {
		t.Fatal(err)
	}

	resp := postPlanningJSON(t, srv.URL+"/api/projects/1/planning", map[string]string{"idea": "build a thing"})
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body: %s", resp.StatusCode, body)
	}
	var out struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if out.Code != "plans-home-missing" {
		t.Errorf("code = %q, want plans-home-missing; body: %s", out.Code, body)
	}
	if out.Error == "" {
		t.Errorf("error message is empty; body: %s", body)
	}
	if n := r.count(); n != 0 {
		t.Errorf("planner spawned %d times, want 0", n)
	}
}
