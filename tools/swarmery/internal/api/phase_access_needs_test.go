package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// accessStopGuard is an access-error stop with one need of each kind, as
// phaserun.raiseStopDecision stores it.
const accessStopGuard = `{"hasGuard":true,"protectedPaths":["**/*_test.go"],"stop":{"trigger":"access-error",` +
	`"reason":"The prod DB is not reachable.","options":[` +
	`{"id":"wait-for-access","label":"I will restore the access","consequence":"the next run repeats the checks"},` +
	`{"id":"drop-checks","label":"Skip these checks","consequence":"the criteria stay open"}],` +
	`"needs":[{"kind":"login","label":"AWS SSO","command":"aws sso login --profile billing-prod"},` +
	`{"kind":"operator-check","label":"max_connections on prod"},` +
	`{"kind":"external","label":"PR 114","ref":"https://github.com/acme/widgets/pull/114"}]}}`

// seedAccessStop turns the phase's seeded guard decision into an access-error
// stop with three needs.
func seedAccessStop(t *testing.T, db *sql.DB, taskID, phaseID int64) (store.Decision, string) {
	t.Helper()
	_, doc := seedGuardDecision(t, db, taskID, phaseID, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
	d, created, err := store.UpsertStopDecision(db, taskID, phaseID, "The prod DB is not reachable.",
		[]string{"wait-for-access", "drop-checks"}, accessStopGuard, time.Now().UTC().Format(time.RFC3339))
	if err != nil || created {
		t.Fatalf("refresh into an access stop: created=%v err=%v", created, err)
	}
	return d, doc
}

type needPost struct {
	status int
	body   map[string]any
}

func postNeed(t *testing.T, u, body string) needPost {
	t.Helper()
	resp, err := http.Post(u, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := needPost{status: resp.StatusCode}
	_ = json.NewDecoder(resp.Body).Decode(&out.body)
	return out
}

func TestAccessNeedEndpoint(t *testing.T) {
	srv, db := needsYouServerDB(t)
	alphaTask, alphaPhase, betaPhase := decisionPlans(t, db)
	d, doc := seedAccessStop(t, db, alphaTask, alphaPhase)
	base := srv.URL + "/api/epics/" + strconv.FormatInt(alphaTask, 10) + "/phases/" + strconv.FormatInt(alphaPhase, 10) +
		"/decisions/"
	need := func(i string) string { return base + d.DecisionID + "/needs/" + i }

	// The queue lists the phase as access-missing, its state carrying the needs.
	var held []needsYouItem
	for _, it := range getNeedsYou(t, srv.URL+"/api/needs-you").Items {
		if it.State != nil && it.State.Blocker.Code == phasestate.CodeAccessMissing {
			held = append(held, it)
		}
	}
	if len(held) != 1 || held[0].Phase.PhaseID != alphaPhase || held[0].State.Next.ID != phasestate.ActionRestoreAccess ||
		len(held[0].State.Next.Needs) != 3 || held[0].Preview == "" {
		t.Fatalf("access-missing items = %+v", held)
	}

	// 404s: unknown phase of the plan, unknown decision, unknown index.
	other := srv.URL + "/api/epics/" + strconv.FormatInt(alphaTask, 10) + "/phases/" + strconv.FormatInt(betaPhase, 10) +
		"/decisions/" + d.DecisionID + "/needs/0"
	for name, u := range map[string]string{
		"other plan's phase": other,
		"unknown decision":   base + "D-99/needs/0",
		"index past the end": need("3"),
		"negative index":     need("-1"),
		"not a number":       need("x"),
	} {
		if got := postNeed(t, u, `{}`); got.status != http.StatusNotFound {
			t.Errorf("%s: %d, want 404 (%v)", name, got.status, got.body)
		}
	}
	// 400: a bad body; an operator-check without a note.
	if got := postNeed(t, need("1"), `not json`); got.status != http.StatusBadRequest {
		t.Errorf("bad body: %d, want 400", got.status)
	}
	if got := postNeed(t, need("1"), `{"note":"  "}`); got.status != http.StatusBadRequest || got.body["code"] != codeNoteRequired {
		t.Errorf("check without note: %d %v, want 400 %s", got.status, got.body, codeNoteRequired)
	}
	if got := postNeed(t, need("1"), `{"note":"`+strings.Repeat("n", 4001)+`"}`); got.status != http.StatusBadRequest || got.body["code"] != codeNoteTooLong {
		t.Errorf("long note: %d %v, want 400 %s", got.status, got.body, codeNoteTooLong)
	}

	// 200: the login, with no body at all; twice, idempotently.
	resp, err := http.Post(need("0"), "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: %d, want 200", resp.StatusCode)
	}
	first := postNeed(t, need("0"), `{}`)
	needs, _ := first.body["needs"].([]any)
	if first.status != http.StatusOK || len(needs) != 3 || first.body["status"] != store.DecisionUndecided {
		t.Fatalf("re-mark: %d %v", first.status, first.body)
	}
	if n0, _ := needs[0].(map[string]any); n0["doneAt"] == nil || n0["doneBy"] != "operator" {
		t.Errorf("need 0 = %v, want done by operator", n0)
	}

	// The check with its note, then the external by hand: the last answers.
	if got := postNeed(t, need("1"), `{"note":"max_connections=500"}`); got.status != http.StatusOK {
		t.Fatalf("check: %d %v", got.status, got.body)
	}
	last := postNeed(t, need("2"), `{}`)
	if last.status != http.StatusOK || last.body["status"] != store.DecisionDecided {
		t.Fatalf("last need: %d %v, want 200 decided", last.status, last.body)
	}
	answer := "access-restored: login «AWS SSO» done; check «max_connections on prod»: max_connections=500; external «PR 114» done"
	if last.body["answer"] != answer {
		t.Errorf("answer = %v, want %q", last.body["answer"], answer)
	}
	body, _ := os.ReadFile(doc)
	if line := "- **D-1** (stop: access-error) — The prod DB is not reachable. → " + answer + "\n"; !strings.Contains(string(body), line) {
		t.Errorf("doc lacks %q:\n%s", line, body)
	}

	// A done need on the closed decision is still 200; the answer endpoint now
	// refuses the decision as answered.
	if got := postNeed(t, need("2"), `{}`); got.status != http.StatusOK {
		t.Errorf("re-mark after the answer: %d, want 200", got.status)
	}
	if got := postNeed(t, base+d.DecisionID, `{"option":"drop-checks"}`); got.status != http.StatusConflict {
		t.Errorf("answer after access-restored: %d, want 409", got.status)
	}
}

// An open need on a stop the operator answered by hand is 409 decision-closed.
func TestAccessNeedEndpointDecisionClosed(t *testing.T) {
	srv, db := needsYouServerDB(t)
	alphaTask, alphaPhase, _ := decisionPlans(t, db)
	d, _ := seedAccessStop(t, db, alphaTask, alphaPhase)
	base := srv.URL + "/api/epics/" + strconv.FormatInt(alphaTask, 10) + "/phases/" + strconv.FormatInt(alphaPhase, 10) +
		"/decisions/" + d.DecisionID
	if got := postNeed(t, base, `{"option":"drop-checks"}`); got.status != http.StatusOK {
		t.Fatalf("answer: %d %v", got.status, got.body)
	}
	if got := postNeed(t, base+"/needs/0", `{}`); got.status != http.StatusConflict || got.body["code"] != codeDecisionClosed {
		t.Fatalf("mark on a closed decision: %d %v, want 409 %s", got.status, got.body, codeDecisionClosed)
	}
}
