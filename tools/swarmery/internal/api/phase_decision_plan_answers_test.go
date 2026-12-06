package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// TestPhaseDecision_PlanAnswersRefusedWhileExecuting: hand-over and split-off
// rewrite the phase doc the executor holds (split-off the plan too). While the
// executor runs, both are refused 409 with code phase-running; nothing in the
// plan is written and the decision stays open.
func TestPhaseDecision_PlanAnswersRefusedWhileExecuting(t *testing.T) {
	r := &phaseStubRunner{block: make(chan struct{})}
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	svc := attachPhaseRun(t, db, r, false)
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	planDir := filepath.Dir(docPath)
	readme := "# My Epic\n\n| # | Phase | Doc | Depends on |\n|---|---|---|---|\n" +
		"| 1 | Schema | `phase-1-schema.md` | — |\n| 2 | UI | `phase-2-ui.md` | 1 |\n"
	if err := os.WriteFile(filepath.Join(planDir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"stop": phaserun.StopPayload{
		Trigger: mdfence.StopTriggerCriterionImpossible, Reason: "criterion b needs a production console",
		Options:  []mdfence.StopOption{{ID: "wait", Label: "Wait"}, {ID: "drop", Label: "Drop"}},
		Criteria: []string{"b"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	d, created, err := store.UpsertStopDecision(db, taskID, p1, "criterion b needs a production console",
		[]string{"wait", "drop", mdfence.StopOptionHandOver, mdfence.StopOptionSplitOff}, string(raw), "2026-12-04T21:00:00Z")
	if err != nil || !created {
		t.Fatalf("raise decision: created=%v err=%v", created, err)
	}
	f := settleFixture{srv: srv, db: db, svc: svc, taskID: taskID, phaseID: p1, docPath: docPath, decision: d}
	unblocked := false
	unblock := func() {
		if !unblocked {
			unblocked = true
			close(r.block)
		}
	}
	t.Cleanup(func() { unblock(); f.waitIdle(t) })

	if resp := postPhase(t, phaseRunURL(srv, taskID, p1)); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("run status = %d, want 202", resp.StatusCode)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !svc.ExecutorInFlight(p1) {
		if time.Now().After(deadline) {
			t.Fatal("the executor never started")
		}
		time.Sleep(5 * time.Millisecond)
	}
	before := planFiles(t, planDir)

	for _, opt := range []string{mdfence.StopOptionHandOver, mdfence.StopOptionSplitOff} {
		code, body := f.answer(t, `{"option":"`+opt+`"}`)
		if code != http.StatusConflict {
			t.Fatalf("%s: status = %d (%s), want 409 while the executor runs", opt, code, body)
		}
		var resp struct {
			Code  string `json:"code"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(body), &resp); err != nil || resp.Code != codePhaseRunning ||
			resp.Error != "the phase is running — answer once its run has finished" {
			t.Fatalf("%s: body = %s, want code %q with the unchanged message", opt, body, codePhaseRunning)
		}
	}
	if after := planFiles(t, planDir); len(after) != len(before) {
		t.Fatalf("plan files %d → %d: a refused answer wrote the plan", len(before), len(after))
	} else {
		for name, b := range before {
			if after[name] != b {
				t.Errorf("%s changed under a refused answer", name)
			}
		}
	}
	got, err := store.GetDecision(db, d.ID)
	if err != nil || got.Status != store.DecisionUndecided {
		t.Fatalf("decision = %+v, %v — want still open", got, err)
	}
}

// planFiles reads every regular file of the plan dir.
func planFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(b)
	}
	return out
}
