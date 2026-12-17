package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// SC-13: the retro-analysis route starts the same planning wizard as the
// wizard route, so a project with no plans home is refused there too — 409
// plans-home-missing naming plansRepo, no planner spawned, and the analysis
// stays accepted so it can be planned once the project has a home.
func TestRetroAnalysisPlanning_SC13_409WhenProjectHasNoPlansHome(t *testing.T) {
	rec := &planRecorder{}
	srv, db, svc := planHandoffServer(t, analysisValidOut, rec)
	if _, err := db.Exec(`UPDATE projects SET path = ? WHERE id = 1`, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	id := startAndDecide(t, srv, svc, "accepted")

	code, body := analysisReq(t, srv, "POST", planPath(id), `{"projectId":1}`)
	if code != http.StatusConflict {
		t.Fatalf("plan = %d %s, want 409", code, body)
	}
	var out struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if out.Code != "plans-home-missing" {
		t.Errorf("code = %q, want plans-home-missing; body: %s", out.Code, body)
	}
	if !strings.Contains(out.Error, "plansRepo") {
		t.Errorf("error %q does not name plansRepo", out.Error)
	}

	time.Sleep(20 * time.Millisecond) // a wrongly spawned planner runs on its own goroutine
	if n := len(rec.seen()); n != 0 {
		t.Errorf("planner spawned %d times, want 0", n)
	}
	got, err := svc.Get(id)
	if err != nil {
		t.Fatalf("get analysis: %v", err)
	}
	if got.Status != "accepted" {
		t.Errorf("analysis status = %q, want accepted (a refused plan must not mark it planned)", got.Status)
	}
}
