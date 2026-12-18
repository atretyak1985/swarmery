package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// autopilotFixture is rerunFixture with a criterion-impossible stop that offers
// one constructive option and one that deletes.
func autopilotFixture(t *testing.T) (settleFixture, *phaseStubRunner) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"stop": phaserun.StopPayload{
		Trigger: mdfence.StopTriggerCriterionImpossible, Reason: "twelve tests assert the old location",
		Options: []mdfence.StopOption{
			{ID: "move-assertions", Label: "Move the assertions to the service tree"},
			{ID: "legacy-tests", Label: "Allow deleting the 12 legacy-location tests"},
		},
		Criteria: []string{"b"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return rerunFixture(t, []string{"move-assertions", "legacy-tests", mdfence.StopOptionHandOver, mdfence.StopOptionSplitOff}, string(raw))
}

func (f settleFixture) autopilotAnswer(t *testing.T, body string) (int, string) {
	t.Helper()
	resp := postPhaseBody(t, f.srv.URL+"/api/epics/"+i64(f.taskID)+"/phases/"+i64(f.phaseID)+
		"/decisions/"+f.decision.DecisionID+"/autopilot", body)
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (f settleFixture) autopilotOn(t *testing.T, orchestrating bool) {
	t.Helper()
	if err := store.SetPlanAutopilot(f.db, f.taskID, true, "2026-12-17T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if orchestrating {
		if _, err := f.db.Exec(`INSERT INTO plan_runs (workspace_task_id, mode, run_state) VALUES (?, 'orchestrate', 'running')`, f.taskID); err != nil {
			t.Fatal(err)
		}
	}
}

func refusalCode(t *testing.T, body string) string {
	t.Helper()
	var resp struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return resp.Code
}

func (f settleFixture) decisionOpen(t *testing.T) {
	t.Helper()
	got, err := store.GetDecision(f.db, f.decision.ID)
	if err != nil || got.Status != store.DecisionUndecided {
		t.Fatalf("decision = %+v, %v — a refused autopilot answer must leave it open", got, err)
	}
}

// The endpoint answers for a running autopilot run and for nothing else: with
// the switch off, or on with no orchestrated run, the decision stays the
// operator's.
func TestAutopilotAnswerNeedsSwitchAndRun(t *testing.T) {
	f, r := autopilotFixture(t)
	body := `{"option":"move-assertions","note":"keeps the tests"}`

	code, out := f.autopilotAnswer(t, body)
	if code != http.StatusConflict || refusalCode(t, out) != codeAutopilotOff {
		t.Fatalf("switch off: %d %s, want 409 %s", code, out, codeAutopilotOff)
	}
	f.autopilotOn(t, false)
	code, out = f.autopilotAnswer(t, body)
	if code != http.StatusConflict || refusalCode(t, out) != codeAutopilotNotRunning {
		t.Fatalf("no run: %d %s, want 409 %s", code, out, codeAutopilotNotRunning)
	}
	f.decisionOpen(t)
	if n := specCount(r); n != 0 {
		t.Errorf("a refused answer started %d run(s)", n)
	}
}

// What the policy keeps for the operator is refused with its reason, and the
// note is not optional.
func TestAutopilotAnswerRefusals(t *testing.T) {
	f, _ := autopilotFixture(t)
	f.autopilotOn(t, true)

	code, out := f.autopilotAnswer(t, `{"option":"legacy-tests","note":"fastest"}`)
	if code != http.StatusConflict || refusalCode(t, out) != codeAutopilotRefused || !strings.Contains(out, "deletes") {
		t.Fatalf("a deleting option: %d %s, want 409 %s naming why", code, out, codeAutopilotRefused)
	}
	if code, out = f.autopilotAnswer(t, `{"option":"move-assertions"}`); code != http.StatusBadRequest {
		t.Fatalf("no note: %d %s, want 400", code, out)
	}
	for i := 0; i < phaserun.AutopilotMaxAnswersPerPhase; i++ {
		if err := store.InsertAutopilotAnswer(f.db, store.AutopilotAnswer{
			TaskID: f.taskID, PhaseID: f.phaseID, DecisionID: "D-0", Option: "other", CreatedAt: "2026-12-17T10:00:00Z",
		}); err != nil {
			t.Fatal(err)
		}
	}
	code, out = f.autopilotAnswer(t, `{"option":"move-assertions","note":"keeps the tests"}`)
	if code != http.StatusConflict || refusalCode(t, out) != codeAutopilotBudget {
		t.Fatalf("budget spent: %d %s, want 409 %s", code, out, codeAutopilotBudget)
	}
	f.decisionOpen(t)
}

// An allowed answer is the operator's "answer and rerun" with the autopilot's
// name on it: the decision is decided, the doc and the audit table say who
// answered, and the phase is running again.
func TestAutopilotAnswerRecordsAndReruns(t *testing.T) {
	f, r := autopilotFixture(t)
	f.autopilotOn(t, true)

	code, out := f.autopilotAnswer(t, `{"option":"move-assertions","note":"keeps the tests"}`)
	if code != http.StatusOK {
		t.Fatalf("status = %d (%s), want 200", code, out)
	}
	var resp decisionAnswerWithRerun
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}
	if resp.Decision.Status != store.DecisionDecided || !strings.Contains(resp.Decision.Answer, "autopilot: keeps the tests") {
		t.Errorf("decision = %+v, want decided with the autopilot's note", resp.Decision)
	}
	if !resp.Rerun.Started || specCount(r) != 1 {
		t.Errorf("rerun = %+v with %d spec(s), want the phase restarted", resp.Rerun, specCount(r))
	}
	doc, err := os.ReadFile(f.docPath)
	if err != nil || !strings.Contains(string(doc), "move-assertions — autopilot: keeps the tests") {
		t.Errorf("the doc's decision line does not name the autopilot (%v):\n%s", err, doc)
	}

	get, err := http.Get(f.srv.URL + "/api/epics/" + i64(f.taskID) + "/autopilot")
	if err != nil {
		t.Fatal(err)
	}
	defer get.Body.Close()
	var view autopilotDTO
	if err := json.NewDecoder(get.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	if !view.Enabled || !view.Running || len(view.Answers) != 1 || view.Answers[0].Option != "move-assertions" ||
		view.Answers[0].DecisionID != f.decision.DecisionID || len(view.Decisions) != 0 {
		t.Errorf("view = %+v, want on, running, one answer and nothing open", view)
	}
}

// The view lists what is open with the policy's verdict on every option, and
// the operator's PUT turns the switch.
func TestAutopilotViewAndSwitch(t *testing.T) {
	f, _ := autopilotFixture(t)

	put := func(body string) (int, autopilotDTO) {
		req, err := http.NewRequest(http.MethodPut, f.srv.URL+"/api/epics/"+i64(f.taskID)+"/autopilot", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v autopilotDTO
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return resp.StatusCode, v
	}
	if code, _ := put(`{}`); code != http.StatusBadRequest {
		t.Fatalf("PUT {} = %d, want 400", code)
	}
	code, v := put(`{"enabled":true}`)
	if code != http.StatusOK || !v.Enabled || v.Running || v.MaxAnswersPerPhase != phaserun.AutopilotMaxAnswersPerPhase {
		t.Fatalf("PUT on = %d %+v", code, v)
	}
	if len(v.Decisions) != 1 || v.Decisions[0].DecisionID != f.decision.DecisionID || !v.Decisions[0].OtherAllowed ||
		v.Decisions[0].AnswersLeft != phaserun.AutopilotMaxAnswersPerPhase {
		t.Fatalf("decisions = %+v, want the one open stop", v.Decisions)
	}
	allowed := map[string]bool{}
	for _, o := range v.Decisions[0].Options {
		allowed[o.ID] = o.Allowed
	}
	if !allowed["move-assertions"] || allowed["legacy-tests"] || !allowed[mdfence.StopOptionHandOver] {
		t.Errorf("options = %+v", v.Decisions[0].Options)
	}
	if code, v = put(`{"enabled":false}`); code != http.StatusOK || v.Enabled {
		t.Fatalf("PUT off = %d %+v", code, v)
	}
}

// Starting a run with autopilot turns the plan's switch on, makes the run an
// orchestration and tells the orchestrator how to answer; the next start without
// it turns the switch off again.
func TestRunPlanAutopilot(t *testing.T) {
	srv, db, taskID, planDir := epicFixture(t)
	if err := os.WriteFile(planDir+"/README.md", []byte("# My Epic\n\nObjective: ship it.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &planrunStubRunner{}
	attachPlanRun(t, db, r, true)

	resp := postPlanRun(t, planRunURL(srv, taskID), `{"mode":"inline","autopilot":true}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	spec := r.lastSpec()
	if !spec.Orchestrate || !strings.Contains(spec.Prompt, "AUTOPILOT IS ON") ||
		!strings.Contains(spec.Prompt, "/api/epics/"+i64(taskID)+"/autopilot") {
		t.Errorf("orchestrate = %v; the prompt does not carry the autopilot procedure", spec.Orchestrate)
	}
	if on, err := store.PlanAutopilotEnabled(db, taskID); err != nil || !on {
		t.Fatalf("switch = (%v, %v), want on", on, err)
	}

	postPlanRun(t, planRunURL(srv, taskID), `{"mode":"orchestrate"}`)
	if on, err := store.PlanAutopilotEnabled(db, taskID); err != nil || on {
		t.Fatalf("switch after a plain start = (%v, %v), want off", on, err)
	}
	if specs := r.specs; len(specs) > 1 && strings.Contains(specs[len(specs)-1].Prompt, "AUTOPILOT IS ON") {
		t.Error("a run started without autopilot carries its procedure")
	}
}

// Starting one phase on autopilot is an orchestrated run narrowed to that phase,
// with the switch on; an unknown phase is a 404 and starts nothing.
func TestRunPlanOnePhaseAutopilot(t *testing.T) {
	srv, db, taskID, planDir := epicFixture(t)
	if err := os.WriteFile(planDir+"/README.md", []byte("# My Epic\n\nObjective: ship it.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p1, _ := fixturePhaseIDs(t, db, taskID)
	r := &planrunStubRunner{}
	attachPlanRun(t, db, r, true)

	if resp := postPlanRun(t, planRunURL(srv, taskID), `{"autopilot":true,"phaseId":999999}`); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown phase: status = %d, want 404", resp.StatusCode)
	}
	resp := postPlanRun(t, planRunURL(srv, taskID), `{"autopilot":true,"phaseId":`+i64(p1)+`,"effort":"high"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	spec := r.lastSpec()
	if !spec.Orchestrate || !strings.Contains(spec.Prompt, "AUTOPILOT IS ON") ||
		!strings.Contains(spec.Prompt, "THIS RUN IS FOR ONE PHASE ONLY") ||
		!strings.Contains(spec.Prompt, `/phases/`+i64(p1)+`/run --data '{"effort":"high"}'`) {
		t.Errorf("orchestrate = %v; the prompt does not narrow the autopilot run to the phase:\n%s", spec.Orchestrate, spec.Prompt[len(spec.Prompt)-900:])
	}
}
