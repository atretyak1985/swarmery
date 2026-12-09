package api

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// An `error` verdict's decision rides on the phase card with rerun-check and
// accept. rerun-check without a phase runner is refused before anything is
// recorded, so the decision stays open; a fail decision's options are refused
// on it.
func TestTDDErrorDecisionCardAndRerunRefusal(t *testing.T) {
	srv, db := needsYouServerDB(t)
	task, phase, _ := decisionPlans(t, db)
	seedTDDDecision(t, db, task, phase)
	// Re-open the seeded decision as an error decision (the hand-over refreshes
	// the open one in place).
	d, _, err := store.UpsertTDDDecision(db, task, phase,
		"The test-first check could not run: no temp root. What to do: free disk space, then re-run the check.",
		phaserun.TDDErrorOptions, `{"tdd":true,"check":"","class":"blocked","verdict":"error"}`, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}

	dec := (&Handler{DB: db}).phaseGuardDecisions(task)[phase]
	if dec == nil || len(dec.Options) != 2 ||
		dec.Options[0] != (needsYouDecisionOption{ID: phaserun.TDDOptionRerun, Label: "Re-run the check"}) ||
		dec.Options[1].ID != phaserun.TDDOptionAccept {
		t.Fatalf("decision card = %+v, want rerun-check then accept", dec)
	}

	url := srv.URL + "/api/epics/" + strconv.FormatInt(task, 10) + "/phases/" + strconv.FormatInt(phase, 10) +
		"/decisions/" + d.DecisionID
	post := func(body string) int {
		t.Helper()
		resp, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.ReadAll(resp.Body)
		return resp.StatusCode
	}
	if c := post(`{"option":"rerun-check"}`); c != http.StatusServiceUnavailable {
		t.Errorf("rerun-check without a phase runner: %d, want 503", c)
	}
	if got, err := store.GetDecision(db, d.ID); err != nil || got.Status != store.DecisionUndecided {
		t.Fatalf("a refused rerun-check closed the decision: %+v, %v", got, err)
	}
	if c := post(`{"option":"tdd-off"}`); c != http.StatusBadRequest {
		t.Errorf("tdd-off on an error decision: %d, want 400", c)
	}
}
