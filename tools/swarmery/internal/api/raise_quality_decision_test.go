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

// raise-quality (proportional quality gates, phase 6) rides on the decision card
// with its label, and is answered through the same endpoint as every other
// per-phase decision. Like relaunch it discards the run's branch, so without a
// phase runner it is refused BEFORE anything is recorded and the decision stays
// open; a review decision that never offered it refuses it as a bad option.
func TestRaiseQualityDecisionCardAndAnswer(t *testing.T) {
	srv, db := needsYouServerDB(t)
	alphaTask, alphaPhase, _ := decisionPlans(t, db)
	d, _ := seedTDDDecision(t, db, alphaTask, alphaPhase)
	opts := append(append([]string{}, phaserun.TDDOptions...), phaserun.QualityOptionRaise)
	if _, err := db.Exec(`UPDATE phase_decisions SET option_ids_json = ? WHERE id = ?`,
		`["`+strings.Join(opts, `","`)+`"]`, d.ID); err != nil {
		t.Fatal(err)
	}

	dec := (&Handler{DB: db}).phaseGuardDecisions(alphaTask)[alphaPhase]
	if dec == nil || len(dec.Options) != len(opts) {
		t.Fatalf("decision card = %+v", dec)
	}
	last := dec.Options[len(dec.Options)-1]
	if last.ID != phaserun.QualityOptionRaise || last.Label != "Raise this phase to strict and relaunch from a clean branch" {
		t.Errorf("raise-quality option = %+v", last)
	}

	post := func(decisionID, body string) int {
		t.Helper()
		url := srv.URL + "/api/epics/" + strconv.FormatInt(alphaTask, 10) + "/phases/" + strconv.FormatInt(alphaPhase, 10) +
			"/decisions/" + decisionID
		resp, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.ReadAll(resp.Body)
		return resp.StatusCode
	}
	if c := post(d.DecisionID, `{"option":"raise-quality"}`); c != http.StatusServiceUnavailable {
		t.Errorf("raise-quality without a phase runner: %d, want 503", c)
	}
	if got, err := store.GetDecision(db, d.ID); err != nil || got.Status != store.DecisionUndecided {
		t.Fatalf("a refused raise-quality closed the decision: %+v, %v", got, err)
	}

	// A review decision opened at strict offers only its two answers.
	if _, err := db.Exec(`UPDATE phase_decisions SET status = 'decided', answer = 'accept as is' WHERE id = ?`, d.ID); err != nil {
		t.Fatal(err)
	}
	rd, _, err := store.UpsertReviewDecision(db, alphaTask, alphaPhase, "Review round 2 did not settle.",
		[]string{phaserun.ReviewOptionRepeat, phaserun.ReviewOptionAccept}, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	if c := post(rd.DecisionID, `{"option":"raise-quality"}`); c != http.StatusBadRequest {
		t.Errorf("raise-quality on a decision that does not offer it: %d, want 400", c)
	}
}
