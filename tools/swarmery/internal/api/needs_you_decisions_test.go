package api

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

const guardDecisionDoc = "# Phase 1\n\n## Acceptance Criteria\n\n- [ ] x\n\n## Guard\n\n```yaml\nkind: guard\n" +
	"protected_paths:\n  - \"**/*_test.go\"\nstop_if: [protected path]\n```\n\n## Completion Report\n"

// seedGuardDecision gives phaseID a real doc and an open guard decision about
// trap_test.go, the way phaserun.raiseGuardDecision writes it.
func seedGuardDecision(t *testing.T, db *sql.DB, taskID, phaseID int64, created string) (store.Decision, string) {
	t.Helper()
	doc := filepath.Join(t.TempDir(), "phase-1.md")
	if err := os.WriteFile(doc, []byte(guardDecisionDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET doc_path = ? WHERE id = ?`, doc, phaseID); err != nil {
		t.Fatal(err)
	}
	guard := `{"hasGuard":true,"protectedPaths":["**/*_test.go"],"allow":[],"protectedChanged":["trap_test.go"],` +
		`"docCopyMismatch":false,"guardBlocks":[],"guardBlocksTotal":0,"malformedLogLines":0,"parseError":null,"base":"abc"}`
	d, created2, err := store.UpsertStopDecision(db, taskID, phaseID,
		"The run touched protected paths: trap_test.go. Allow (add to scope) or reject?",
		phaserun.GuardOptions, guard, created)
	if err != nil || !created2 {
		t.Fatalf("seed decision: %v (created %v)", err, created2)
	}
	return d, doc
}

// decisionPlans plants one plan per project, each with one phase a run left
// half done — the shape a guard or review decision lands on — on top of
// needsYouServerDB's session fixture.
func decisionPlans(t *testing.T, db *sql.DB) (alphaTask, alphaPhase, betaPhase int64) {
	t.Helper()
	f := phaseStateDB{t: t, db: db, now: time.Now().UTC()}
	stubLanded(t)
	alphaTask = f.task(1, "2026-10-01-alpha-plan", "Alpha plan", nil)
	alphaPhase = f.phase(alphaTask, statePhase{seq: 1, total: 2, done: 1, runBranch: "swarm/phase-1", runState: "blocked", runEnded: 2 * time.Hour})
	beta := f.task(2, "2026-10-02-beta-plan", "Beta plan", nil)
	betaPhase = f.phase(beta, statePhase{seq: 1, total: 2, done: 1, runBranch: "swarm/phase-2", runState: "blocked", runEnded: 2 * time.Hour})
	return alphaTask, alphaPhase, betaPhase
}

// decisionOpenItems are the queue's phase items held by an open decision.
func decisionOpenItems(items []needsYouItem) []needsYouItem {
	var out []needsYouItem
	for _, it := range phaseItems(items) {
		if codeOf(it) == phasestate.CodeDecisionOpen {
			out = append(out, it)
		}
	}
	return out
}

// An open guard decision lists its phase ONCE, as a `phase` item whose state
// names the decision; the answer form lives on the phase (phaseGuardDecisions),
// not in the queue.
func TestNeedsYouPhaseDecision(t *testing.T) {
	srv, db := needsYouServerDB(t)
	alphaTask, alphaPhase, betaPhase := decisionPlans(t, db)
	d, _ := seedGuardDecision(t, db, alphaTask, alphaPhase, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))

	resp := getNeedsYou(t, srv.URL+"/api/needs-you")
	got := decisionOpenItems(resp.Items)
	if len(got) != 1 {
		t.Fatalf("decision-open items = %+v", got)
	}
	it := got[0]
	if it.Phase == nil || it.Phase.PhaseID != alphaPhase || it.State.Blocker.Params["decisionId"] != d.DecisionID ||
		it.State.Blocker.Params["source"] != phasestate.DecisionSourceStop {
		t.Fatalf("item = %+v / %+v", it, it.State)
	}
	if next := it.State.Next; next == nil || next.ID != phasestate.ActionAnswerDecision || !next.Enabled || len(next.Options) != 2 {
		t.Errorf("next = %+v", next)
	}
	if it.SessionName != "Alpha plan · Phase 1: Phase name 1" || it.BlockingSeconds <= 0 {
		t.Errorf("name/blocking = %q / %d", it.SessionName, it.BlockingSeconds)
	}
	// One phase, one item.
	n := 0
	for _, p := range phaseItems(resp.Items) {
		if p.Phase.PhaseID == alphaPhase {
			n++
		}
	}
	if n != 1 {
		t.Errorf("phase %d listed %d times", alphaPhase, n)
	}
	// The card's payload is on the phase.
	if card := (&Handler{DB: db}).phaseGuardDecisions(alphaTask)[alphaPhase]; card == nil || card.DecisionID != d.DecisionID ||
		len(card.Options) != 2 || card.Options[0] != (needsYouDecisionOption{ID: "allow-add-to-scope", Label: "Allow (add to scope)"}) {
		t.Errorf("phase card decision = %+v", card)
	}

	// ?project= scopes it like every other source.
	if scoped := decisionOpenItems(getNeedsYou(t, srv.URL+"/api/needs-you?project=-work-beta").Items); len(scoped) != 0 {
		t.Errorf("beta scope lists alpha's decision: %+v", scoped)
	}
	_ = betaPhase

	// Answered ⇒ gone.
	if _, err := store.DecideDecision(db, d.ID, "reject", time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if left := decisionOpenItems(getNeedsYou(t, srv.URL+"/api/needs-you").Items); len(left) != 0 {
		t.Errorf("an answered decision is still listed: %+v", left)
	}
}

func TestNeedsYouDedupeKeepsSessionRules(t *testing.T) {
	ph := func(n int64) *needsYouPhase { return &needsYouPhase{PhaseID: n} }
	deduped := dedupeNeedsYou([]needsYouItem{
		{Kind: needsYouFailed, SessionID: 1},
		{Kind: needsYouAwaitingReply, SessionID: 1},
		{Kind: needsYouAwaitingReply, SessionID: 2},
		{Kind: needsYouPhaseKind, Phase: ph(4)},
	})
	var got []string
	for _, it := range deduped {
		got = append(got, it.Kind)
	}
	if want := "failed awaiting_reply phase"; strings.Join(got, " ") != want {
		t.Errorf("dedupe = %s, want %s", strings.Join(got, " "), want)
	}
}

func TestAnswerPhaseDecisionEndpoint(t *testing.T) {
	srv, db := needsYouServerDB(t)
	alphaTask, alphaPhase, betaPhase := decisionPlans(t, db)
	d, doc := seedGuardDecision(t, db, alphaTask, alphaPhase, time.Now().UTC().Format(time.RFC3339))
	url := func(phase int64, decision string) string {
		return srv.URL + "/api/epics/" + strconv.FormatInt(alphaTask, 10) + "/phases/" + strconv.FormatInt(phase, 10) +
			"/decisions/" + decision
	}
	post := func(u, body string) int {
		t.Helper()
		resp, err := http.Post(u, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	if c := post(url(alphaPhase, d.DecisionID), `{"option":"maybe"}`); c != http.StatusBadRequest {
		t.Errorf("unknown option: %d, want 400", c)
	}
	if c := post(url(alphaPhase, d.DecisionID), `not json`); c != http.StatusBadRequest {
		t.Errorf("bad body: %d, want 400", c)
	}
	if c := post(url(alphaPhase, "D-99"), `{"option":"reject"}`); c != http.StatusNotFound {
		t.Errorf("unknown decision: %d, want 404", c)
	}
	if c := post(url(betaPhase, d.DecisionID), `{"option":"reject"}`); c != http.StatusNotFound {
		t.Errorf("a phase of another plan: %d, want 404", c)
	}
	if c := post(url(alphaPhase, d.DecisionID), `{"option":"allow-add-to-scope","note":"the test was wrong"}`); c != http.StatusOK {
		t.Fatalf("allow: %d, want 200", c)
	}
	body, _ := os.ReadFile(doc)
	if !strings.Contains(string(body), "## Decisions\n\n- **D-1** (stop) — The run touched protected paths: trap_test.go. "+
		"Allow (add to scope) or reject? → allow (add to scope): trap_test.go — the test was wrong\n") {
		t.Errorf("doc lacks the D-1 line:\n%s", body)
	}
	if g, perr := mdfence.ParseGuard(string(body)); perr != nil || len(g.Allow) != 1 || g.Allow[0] != "trap_test.go" {
		t.Errorf("guard after allow = %+v, %v", g, perr)
	}
	if c := post(url(alphaPhase, d.DecisionID), `{"option":"reject"}`); c != http.StatusConflict {
		t.Errorf("second answer: %d, want 409", c)
	}
}
