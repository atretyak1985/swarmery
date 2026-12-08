package api

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// seedTDDDecision gives phaseID a real doc that opts into the check and an open
// test-first decision, the way the run's follow-up writes it.
func seedTDDDecision(t *testing.T, db *sql.DB, taskID, phaseID int64) (store.Decision, string) {
	t.Helper()
	doc := filepath.Join(t.TempDir(), "phase-1.md")
	if err := os.WriteFile(doc, []byte("# Phase 1\n**TDD:** on\n\n## Acceptance Criteria\n\n- [x] x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET doc_path = ?, tdd_mode = 'on', tdd_verdict = 'fail' WHERE id = ?`, doc, phaseID); err != nil {
		t.Fatal(err)
	}
	d, created, err := store.UpsertTDDDecision(db, taskID, phaseID,
		"The test-first check failed (tests-only): the first commit also changes non-test files.",
		phaserun.TDDOptions, `{"tdd":true,"check":"tests-only","class":"history"}`, time.Now().UTC().Format(time.RFC3339))
	if err != nil || !created {
		t.Fatalf("seed tdd decision: %v (created %v)", err, created)
	}
	return d, doc
}

// A test-first decision rides on the phase card with its three labelled
// answers and is answered through the same endpoint as every other per-phase
// decision. A guard option is refused; relaunch without a phase runner is
// refused and leaves the decision open; accept records the D-n line.
func TestTDDDecisionCardAndAnswer(t *testing.T) {
	srv, db := needsYouServerDB(t)
	alphaTask, alphaPhase, _ := decisionPlans(t, db)
	d, doc := seedTDDDecision(t, db, alphaTask, alphaPhase)

	dec := (&Handler{DB: db}).phaseGuardDecisions(alphaTask)[alphaPhase]
	if dec == nil {
		t.Fatal("no test-first decision on the phase card")
	}
	want := []needsYouDecisionOption{
		{ID: phaserun.TDDOptionRelaunch, Label: "Relaunch from a clean branch"},
		{ID: phaserun.TDDOptionAccept, Label: "Accept as is"},
		{ID: phaserun.TDDOptionOff, Label: "Turn the test-first check off for this phase"},
	}
	if dec.DecisionID != d.DecisionID || len(dec.Options) != len(want) {
		t.Fatalf("decision card = %+v", dec)
	}
	for i := range want {
		if dec.Options[i] != want[i] {
			t.Errorf("option %d = %+v, want %+v", i, dec.Options[i], want[i])
		}
	}
	if len(dec.Paths) != 0 {
		t.Errorf("a test-first decision offers paths to add to scope: %v", dec.Paths)
	}

	url := srv.URL + "/api/epics/" + strconv.FormatInt(alphaTask, 10) + "/phases/" + strconv.FormatInt(alphaPhase, 10) +
		"/decisions/" + d.DecisionID
	post := func(body string) (int, string) {
		t.Helper()
		resp, err := http.Post(url, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if c, _ := post(`{"option":"allow-add-to-scope"}`); c != http.StatusBadRequest {
		t.Errorf("a guard option on a test-first decision: %d, want 400", c)
	}
	if c, _ := post(`{"option":"relaunch"}`); c != http.StatusServiceUnavailable {
		t.Errorf("relaunch without a phase runner: %d, want 503", c)
	}
	if got, err := store.GetDecision(db, d.ID); err != nil || got.Status != store.DecisionUndecided {
		t.Fatalf("a refused relaunch closed the decision: %+v, %v", got, err)
	}
	c, body := post(`{"option":"accept","note":"spike"}`)
	if c != http.StatusOK {
		t.Fatalf("accept: %d %s", c, body)
	}
	var decided store.Decision
	if err := json.Unmarshal([]byte(body), &decided); err != nil || decided.Status != store.DecisionDecided ||
		decided.Answer != "accept as is — spike" {
		t.Errorf("decided = %+v (%v)", decided, err)
	}
	b, _ := os.ReadFile(doc)
	if !strings.Contains(string(b), "**"+d.DecisionID+"**") || !strings.Contains(string(b), "→ accept as is — spike\n") {
		t.Errorf("doc lacks the D-n line:\n%s", b)
	}
	if c, _ := post(`{"option":"accept"}`); c != http.StatusConflict {
		t.Errorf("second answer: %d, want 409", c)
	}
}

// On the epic payload: a failed test-first verdict holds the phase, the open
// decision is named in the hold, and `accept` lifts it. The same payload carries
// the `tdd_without_suites` lint for a project that declares none.
func TestEpicPayloadTDDDecisionHoldsUntilAccepted(t *testing.T) {
	srv, db, taskID, phases := findingsFixture(t)
	p1 := phases[1]
	if _, err := db.Exec(`UPDATE epic_phases SET checkboxes_total = 1, checkboxes_done = 1,
		tdd_mode = 'on', tdd_verdict = 'fail', run_started_at = COALESCE(run_started_at, '2026-12-08T09:00:00Z')
		WHERE id = ?`, p1); err != nil {
		t.Fatal(err)
	}
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(docPath); err == nil {
		// The lint reads the doc, so the doc has to say what the row says.
		body := strings.Replace(string(b), "\n", "\n**TDD:** on\n", 1)
		if err := os.WriteFile(docPath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d, created, err := store.UpsertTDDDecision(db, taskID, p1, "The test-first check failed (tests-only).",
		phaserun.TDDOptions, `{"tdd":true,"check":"tests-only","class":"history"}`, "2026-12-08T10:00:00Z")
	if err != nil || !created {
		t.Fatal(err)
	}
	type lint struct {
		Code string `json:"code"`
	}
	type phaseShape struct {
		ID                 int64    `json:"id"`
		CompletionState    string   `json:"completionState"`
		CompletionBlockers []string `json:"completionBlockers"`
		ForecastLints      []lint   `json:"forecastLints"`
	}
	phase := func() phaseShape {
		t.Helper()
		var epics []struct {
			TaskID int64        `json:"taskId"`
			Phases []phaseShape `json:"phases"`
		}
		getJSON(t, srv.URL+"/api/epics", &epics)
		for _, e := range epics {
			for _, p := range e.Phases {
				if e.TaskID == taskID && p.ID == p1 {
					return p
				}
			}
		}
		t.Fatal("phase not in the payload")
		return phaseShape{}
	}
	p := phase()
	if p.CompletionState != "unverified" || !strings.Contains(strings.Join(p.CompletionBlockers, " | "), d.DecisionID) {
		t.Fatalf("held phase = %+v, want unverified with a blocker naming %s", p, d.DecisionID)
	}
	linted := false
	for _, l := range p.ForecastLints {
		linted = linted || l.Code == "tdd_without_suites"
	}
	if !linted {
		t.Errorf("lints = %+v, want tdd_without_suites — the fixture's project declares no suites", p.ForecastLints)
	}

	if _, err := phaserun.AnswerTDDDecision(db, taskID, p1, d.DecisionID,
		phaserun.GuardAnswer{Option: phaserun.TDDOptionAccept}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if p := phase(); strings.Contains(strings.Join(p.CompletionBlockers, " | "), "test-first") {
		t.Errorf("accepted phase is still held on the test-first check: %+v", p)
	}
}
