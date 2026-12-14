package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// rerunFixture is epicFixture's phase 1 with a synchronous phase-run service
// attached and one open decision raised on it.
func rerunFixture(t *testing.T, options []string, payload string) (settleFixture, *phaseStubRunner) {
	t.Helper()
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	r := &phaseStubRunner{}
	svc := attachPhaseRun(t, db, r, true)
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	d, created, err := store.UpsertStopDecision(db, taskID, p1, "criterion b needs a production console",
		options, payload, "2026-12-06T09:00:00Z")
	if err != nil || !created {
		t.Fatalf("raise decision: created=%v err=%v", created, err)
	}
	return settleFixture{srv: srv, db: db, svc: svc, taskID: taskID, phaseID: p1, docPath: docPath, decision: d}, r
}

// answerRerun posts an answer with rerun:true and decodes {decision, rerun}.
func answerRerun(t *testing.T, f settleFixture, option string) decisionAnswerWithRerun {
	t.Helper()
	code, body := f.answer(t, `{"option":"`+option+`","rerun":true}`)
	if code != http.StatusOK {
		t.Fatalf("answer status = %d (%s), want 200", code, body)
	}
	var out decisionAnswerWithRerun
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if out.Decision.DecisionID != f.decision.DecisionID || out.Decision.Status != store.DecisionDecided {
		t.Errorf("decision = %+v, want %s decided", out.Decision, f.decision.DecisionID)
	}
	got, err := store.GetDecision(f.db, f.decision.ID)
	if err != nil || got.Status != store.DecisionDecided {
		t.Fatalf("stored decision = %+v, %v — want decided", got, err)
	}
	return out
}

// TestPhaseDecisionRerunStarts (SC-10): answering a guard stop with rerun:true
// records the answer and starts the phase's run in the same request — the body
// names the run's session.
func TestPhaseDecisionRerunStarts(t *testing.T) {
	f, r := rerunFixture(t, phaserun.GuardOptions, "{}")

	out := answerRerun(t, f, "reject")
	if !out.Rerun.Started || out.Rerun.SessionUUID != "phase-uuid-1" || out.Rerun.Code != "" {
		t.Fatalf("rerun = %+v, want started with session phase-uuid-1", out.Rerun)
	}
	if n := specCount(r); n != 1 {
		t.Errorf("runner got %d spec(s), want the one rerun", n)
	}
}

// TestPhaseDecisionRerunNoFreeSlot (SC-10): the run budget is full. The answer
// still stands; the rerun says why it did not start with the run endpoint's code.
func TestPhaseDecisionRerunNoFreeSlot(t *testing.T) {
	f, r := rerunFixture(t, phaserun.GuardOptions, "{}")
	f.svc.Slots = runcore.NewSlots(1)
	if _, err := f.svc.Slots.TryAcquire(runcore.SlotKey("planrun", 77), "u-plan", nil); err != nil {
		t.Fatal(err)
	}

	out := answerRerun(t, f, "reject")
	if out.Rerun.Started || out.Rerun.Code != codeNoRunSlot || out.Rerun.SessionUUID != "" {
		t.Fatalf("rerun = %+v, want not started, code %s", out.Rerun, codeNoRunSlot)
	}
	if !strings.Contains(out.Rerun.Message, "Nothing was started") {
		t.Errorf("message = %q, want the run endpoint's sentence", out.Rerun.Message)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("a refused rerun started %d run(s)", n)
	}
}

// TestPhaseDecisionRerunNotNeededAfterHandOver (SC-10): a hand-over turns the
// impossible criterion into a [MANUAL] one — the phase has nothing left for an
// agent, so the rerun is not-needed and nothing starts.
func TestPhaseDecisionRerunNotNeededAfterHandOver(t *testing.T) {
	raw, err := json.Marshal(map[string]any{"stop": phaserun.StopPayload{
		Trigger: mdfence.StopTriggerCriterionImpossible, Reason: "criterion b needs a production console",
		Options:  []mdfence.StopOption{{ID: "wait", Label: "Wait"}, {ID: "drop", Label: "Drop"}},
		Criteria: []string{"b"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	f, r := rerunFixture(t, []string{"wait", "drop", mdfence.StopOptionHandOver, mdfence.StopOptionSplitOff}, string(raw))

	out := answerRerun(t, f, mdfence.StopOptionHandOver)
	if out.Rerun.Started || out.Rerun.Code != codeRerunNotNeeded {
		t.Fatalf("rerun = %+v, want not started, code %s", out.Rerun, codeRerunNotNeeded)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("a hand-over rerun started %d run(s)", n)
	}
	if doc := readDoc(t, f.docPath); !strings.Contains(doc, "[MANUAL]") {
		t.Errorf("hand-over did not mark the criterion [MANUAL]:\n%s", doc)
	}
}

// TestPhaseDecisionWithoutRerunKeepsBareRow: no rerun asked — the body is the
// bare decided row it always was, and nothing starts.
func TestPhaseDecisionWithoutRerunKeepsBareRow(t *testing.T) {
	f, r := rerunFixture(t, phaserun.GuardOptions, "{}")

	code, body := f.answer(t, `{"option":"reject"}`)
	if code != http.StatusOK {
		t.Fatalf("answer status = %d (%s)", code, body)
	}
	var d store.Decision
	if err := json.Unmarshal([]byte(body), &d); err != nil || d.Status != store.DecisionDecided {
		t.Fatalf("body = %s (%v), want the bare decided row", body, err)
	}
	if strings.Contains(body, `"rerun"`) {
		t.Errorf("body carries rerun when none was asked: %s", body)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("an answer without rerun started %d run(s)", n)
	}
}

// TestPhaseDecisionStartRefusalCodes: phaseStartRefusal reads the run endpoint's
// own body — its code where the arm wrote one, the status class where it did not.
func TestPhaseDecisionStartRefusalCodes(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{
		{phaserun.ErrRunning, codeAlreadyRunning},
		{phaserun.ErrPhaseNotFound, codeStartNotFound},
		{errors.New("disk on fire"), codeStartFailed},
		{runcore.ErrLowQuota, codeLowQuota},
	} {
		code, msg := phaseStartRefusal(tc.err)
		if code != tc.code || msg == "" || msg == codeLowQuota {
			t.Errorf("%v → (%q, %q), want code %q with a sentence", tc.err, code, msg, tc.code)
		}
	}
}

// allow-add-to-scope on a stop that named no paths: 400 allow-needs-paths
// without `paths`, the guard widened with them.
func TestPhaseDecisionAllowNeedsPaths(t *testing.T) {
	payload := `{"hasGuard":true,"protectedPaths":["**/*_test.go"],` +
		`"stop":{"trigger":"protected-path","reason":"the new test file does not exist yet",` +
		`"options":[{"id":"allow-add-to-scope","label":"Allow"},{"id":"skip","label":"Skip"}]}}`
	f, _ := rerunFixture(t, []string{"allow-add-to-scope", "skip"}, payload)
	if err := os.WriteFile(f.docPath, []byte("# Phase 1 — Schema\n\n## Acceptance criteria\n- [ ] a\n\n## Guard\n\n"+
		"```yaml\nkind: guard\nprotected_paths:\n  - \"**/*_test.go\"\nstop_if:\n  - protected path\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, body := f.answer(t, `{"option":"allow-add-to-scope"}`)
	if code != http.StatusBadRequest || !strings.Contains(body, `"code":"allow-needs-paths"`) {
		t.Fatalf("no paths: %d %s, want 400 allow-needs-paths", code, body)
	}
	code, body = f.answer(t, `{"option":"allow-add-to-scope","paths":["docs/**"]}`)
	if code != http.StatusBadRequest {
		t.Fatalf("path outside the guard: %d %s, want 400", code, body)
	}
	code, body = f.answer(t, `{"option":"allow-add-to-scope","paths":["pkg/new/**/*_test.go"]}`)
	if code != http.StatusOK {
		t.Fatalf("with paths: %d %s, want 200", code, body)
	}
}
