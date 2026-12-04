package api

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// blockingVerifier holds the run's verify stage — the minutes-long tail of a run
// whose executor has already exited and returned the doc — until release closes.
type blockingVerifier struct {
	entered chan struct{}
	release chan struct{}
}

func (v *blockingVerifier) VerifyPhase(ctx context.Context, _ runcore.PhaseVerifyRequest) error {
	close(v.entered)
	select {
	case <-v.release:
	case <-ctx.Done():
	}
	return nil
}

// settleFixture is an epic fixture with an async phaserun service attached and one
// open guard decision (D-1, source 'stop') on phase 1.
type settleFixture struct {
	srv             *httptest.Server
	db              *sql.DB
	svc             *phaserun.Service
	taskID, phaseID int64
	docPath         string
	decision        store.Decision
}

func newSettleFixture(t *testing.T, r *phaseStubRunner) settleFixture {
	t.Helper()
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	svc := attachPhaseRun(t, db, r, false) // real goroutine — the run stays in flight
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	d, created, err := store.UpsertStopDecision(db, taskID, p1, "the run touched a protected path",
		phaserun.GuardOptions, "{}", "2026-12-04T21:00:00Z")
	if err != nil || !created {
		t.Fatalf("raise decision: created=%v err=%v", created, err)
	}
	return settleFixture{srv: srv, db: db, svc: svc, taskID: taskID, phaseID: p1, docPath: docPath, decision: d}
}

func (f settleFixture) answer(t *testing.T, body string) (int, string) {
	t.Helper()
	url := f.srv.URL + "/api/epics/" + i64(f.taskID) + "/phases/" + i64(f.phaseID) + "/decisions/" + f.decision.DecisionID
	resp := postPhaseBody(t, url, body)
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (f settleFixture) waitIdle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for f.svc.InFlight(f.phaseID) {
		if time.Now().After(deadline) {
			t.Fatal("the run never released its slot")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestAnswerDecision_AcceptedWhileVerifying (SC-3): the executor has exited and
// handed the doc back; the verify stage still holds the run slot. The answer is
// accepted at once — it no longer waits minutes for the verifier — and its D-n
// line survives the rest of the run.
func TestAnswerDecision_AcceptedWhileVerifying(t *testing.T) {
	r := &phaseStubRunner{}
	f := newSettleFixture(t, r)
	if _, err := f.db.Exec(`UPDATE epic_phases SET verify_mode='strict' WHERE id=?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	v := &blockingVerifier{entered: make(chan struct{}), release: make(chan struct{})}
	f.svc.Verify = v
	released := false
	release := func() {
		if !released {
			released = true
			close(v.release)
		}
	}
	t.Cleanup(func() { release(); f.waitIdle(t) })

	if resp := postPhase(t, phaseRunURL(f.srv, f.taskID, f.phaseID)); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("run status = %d, want 202", resp.StatusCode)
	}
	select {
	case <-v.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the verify stage never started")
	}
	if !f.svc.InFlight(f.phaseID) {
		t.Fatal("precondition: the run slot must still be held during verify")
	}

	code, body := f.answer(t, `{"option":"reject"}`)
	if code != http.StatusOK {
		t.Fatalf("answer status = %d (%s), want 200 while the verifier runs", code, body)
	}
	line := "**" + f.decision.DecisionID + "** (stop)"
	doc, err := os.ReadFile(f.docPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), line) || !strings.Contains(string(doc), "→ reject") {
		t.Fatalf("doc lacks the %s answer line:\n%s", f.decision.DecisionID, doc)
	}

	release()
	f.waitIdle(t)
	doc, _ = os.ReadFile(f.docPath)
	if !strings.Contains(string(doc), line) {
		t.Fatalf("the rest of the run overwrote the answer line:\n%s", doc)
	}
	got, err := store.GetDecision(f.db, f.decision.ID)
	if err != nil || got.Status != store.DecisionDecided {
		t.Fatalf("decision = %+v, %v — want decided", got, err)
	}
}

// TestAnswerDecision_RefusedWhileExecuting: while the executor still runs it owns
// its lent copy of the doc, and its copy-back would overwrite the answer — 409 with
// the unchanged message, and the decision stays open.
func TestAnswerDecision_RefusedWhileExecuting(t *testing.T) {
	r := &phaseStubRunner{block: make(chan struct{})}
	f := newSettleFixture(t, r)
	unblocked := false
	unblock := func() {
		if !unblocked {
			unblocked = true
			close(r.block)
		}
	}
	t.Cleanup(func() { unblock(); f.waitIdle(t) })

	if resp := postPhase(t, phaseRunURL(f.srv, f.taskID, f.phaseID)); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("run status = %d, want 202", resp.StatusCode)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !f.svc.ExecutorInFlight(f.phaseID) {
		if time.Now().After(deadline) {
			t.Fatal("the executor never started")
		}
		time.Sleep(5 * time.Millisecond)
	}

	code, body := f.answer(t, `{"option":"reject"}`)
	if code != http.StatusConflict {
		t.Fatalf("answer status = %d (%s), want 409 while the executor runs", code, body)
	}
	if !strings.Contains(body, "the phase is running — answer once its run has finished") {
		t.Fatalf("409 body = %s, want the unchanged message", body)
	}
	got, err := store.GetDecision(f.db, f.decision.ID)
	if err != nil || got.Status != store.DecisionUndecided {
		t.Fatalf("decision = %+v, %v — want still open", got, err)
	}
}
