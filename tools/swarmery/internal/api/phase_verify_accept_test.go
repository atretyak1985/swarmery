package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

func phaseVerifyAcceptURL(srv *httptest.Server, taskID, phaseID int64) string {
	return srv.URL + "/api/epics/" + i64(taskID) + "/phases/" + i64(phaseID) + "/verify/accept"
}

// acceptCols reads the two acceptance columns of one phase.
func acceptCols(t *testing.T, db *sql.DB, id int64) (at, reason sql.NullString) {
	t.Helper()
	if err := db.QueryRow(`SELECT verify_accepted_at, verify_accept_reason FROM epic_phases WHERE id=?`, id).
		Scan(&at, &reason); err != nil {
		t.Fatal(err)
	}
	return at, reason
}

// phaseFromEpics fetches the epic list and returns one phase's payload.
func phaseFromEpics(t *testing.T, srv *httptest.Server, phaseID int64) epicPhaseDTO {
	t.Helper()
	resp, err := http.Get(srv.URL + "/api/epics?projectId=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var epics []epicDTO
	if err := json.NewDecoder(resp.Body).Decode(&epics); err != nil {
		t.Fatal(err)
	}
	for _, e := range epics {
		for _, p := range e.Phases {
			if p.ID == phaseID {
				return p
			}
		}
	}
	t.Fatalf("phase %d not in the epic list", phaseID)
	return epicPhaseDTO{}
}

// TestPhaseVerifyAccept_200 — an inconclusive verdict is accepted with a reason:
// only the two acceptance columns change, the verdict stays inconclusive, and the
// payload then reports the acceptance and stops offering it.
func TestPhaseVerifyAccept_200(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeReverifiable(t, db, p1)

	resp := postPhaseBody(t, phaseVerifyAcceptURL(srv, taskID, p1), `{"reason":"  verifier timed out twice on unchanged work  "}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		PhaseID            int64  `json:"phaseId"`
		VerifyAcceptedAt   string `json:"verifyAcceptedAt"`
		VerifyAcceptReason string `json:"verifyAcceptReason"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.PhaseID != p1 || body.VerifyAcceptedAt == "" || body.VerifyAcceptReason != "verifier timed out twice on unchanged work" {
		t.Errorf("body = %+v, want the phase, a timestamp and the trimmed reason", body)
	}

	at, reason := acceptCols(t, db, p1)
	if !at.Valid || at.String == "" || reason.String != "verifier timed out twice on unchanged work" {
		t.Errorf("columns = (%v, %v), want a timestamp and the trimmed reason", at, reason)
	}
	var verdict, state string
	if err := db.QueryRow(`SELECT verify_verdict, run_state FROM epic_phases WHERE id=?`, p1).Scan(&verdict, &state); err != nil {
		t.Fatal(err)
	}
	if verdict != "inconclusive" || state != "done" {
		t.Errorf("verdict/run_state = %q/%q, want inconclusive/done unchanged", verdict, state)
	}

	p := phaseFromEpics(t, srv, p1)
	if p.VerifyAcceptedAt == nil || *p.VerifyAcceptedAt != at.String {
		t.Errorf("verifyAcceptedAt = %v, want %q", p.VerifyAcceptedAt, at.String)
	}
	if p.VerifyAcceptReason != "verifier timed out twice on unchanged work" {
		t.Errorf("verifyAcceptReason = %q", p.VerifyAcceptReason)
	}
	if p.CanAcceptVerify {
		t.Error("canAcceptVerify = true after the acceptance, want false")
	}
}

// TestPhaseVerifyAccept_409NotInconclusive — only an inconclusive verdict can be
// accepted: pass, fail and never-graded rows answer 409 not-inconclusive and
// nothing is written.
func TestPhaseVerifyAccept_409NotInconclusive(t *testing.T) {
	for _, verdict := range []string{"pass", "fail", ""} {
		t.Run("verdict="+verdict, func(t *testing.T) {
			srv, db, taskID, _ := epicFixture(t)
			p1, _ := fixturePhaseIDs(t, db, taskID)
			makeReverifiable(t, db, p1)
			if _, err := db.Exec(`UPDATE epic_phases SET verify_verdict=NULLIF(?, '') WHERE id=?`, verdict, p1); err != nil {
				t.Fatal(err)
			}

			resp := postPhaseBody(t, phaseVerifyAcceptURL(srv, taskID, p1), `{"reason":"looks fine"}`)
			if resp.StatusCode != http.StatusConflict {
				t.Fatalf("status = %d, want 409", resp.StatusCode)
			}
			var body struct {
				Code string `json:"code"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Code != "not-inconclusive" {
				t.Errorf("code = %q, want not-inconclusive", body.Code)
			}
			if at, reason := acceptCols(t, db, p1); at.Valid || reason.Valid {
				t.Errorf("columns = (%v, %v), want untouched NULLs", at, reason)
			}
		})
	}
}

// TestPhaseVerifyAccept_409Fail_NamesFollowUpEndpoint: a FAIL verdict is still
// refused (decision D5 / bloomblum 12.12.2026 — the landed-before-verdict fix
// is a new phase, not an acceptance), and the refusal's message points at the
// follow-up endpoint instead of leaving the operator to guess.
func TestPhaseVerifyAccept_409Fail_NamesFollowUpEndpoint(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeReverifiable(t, db, p1)
	if _, err := db.Exec(`UPDATE epic_phases SET verify_verdict='fail' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}

	resp := postPhaseBody(t, phaseVerifyAcceptURL(srv, taskID, p1), `{"reason":"looks fine"}`)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}
	var body struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "not-inconclusive" {
		t.Errorf("code = %q, want not-inconclusive", body.Code)
	}
	if !strings.Contains(body.Error, "/follow-up") {
		t.Errorf("error = %q, want it to name the follow-up endpoint", body.Error)
	}
}

// TestPhaseVerifyAccept_400EmptyReason — an acceptance without a reason is not
// one: an empty, blank or missing reason (and a malformed body) is a 400.
func TestPhaseVerifyAccept_400EmptyReason(t *testing.T) {
	for _, b := range []string{`{"reason":""}`, `{"reason":"   "}`, `{}`, `not json`} {
		t.Run(b, func(t *testing.T) {
			srv, db, taskID, _ := epicFixture(t)
			p1, _ := fixturePhaseIDs(t, db, taskID)
			makeReverifiable(t, db, p1)

			resp := postPhaseBody(t, phaseVerifyAcceptURL(srv, taskID, p1), b)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", resp.StatusCode)
			}
			if at, reason := acceptCols(t, db, p1); at.Valid || reason.Valid {
				t.Errorf("columns = (%v, %v), want untouched NULLs", at, reason)
			}
		})
	}
}

// TestPhaseVerifyAccept_404 — a phase of another plan is not found.
func TestPhaseVerifyAccept_404(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeReverifiable(t, db, p1)
	resp := postPhaseBody(t, phaseVerifyAcceptURL(srv, taskID+999, p1), `{"reason":"x"}`)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}

// TestEpicsPayload_MergedInconclusive_VerifyAcceptOffered — a merged phase whose
// verdict is inconclusive is no longer offered "Verify again" (its work is on the
// default branch); it is offered the acceptance instead.
func TestEpicsPayload_MergedInconclusive_VerifyAcceptOffered(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeReverifiable(t, db, p1)

	// Before landing: still re-verifiable, and acceptable.
	p := phaseFromEpics(t, srv, p1)
	if !p.CanReverify || !p.CanAcceptVerify {
		t.Fatalf("unlanded inconclusive: canReverify=%v canAcceptVerify=%v, want both true", p.CanReverify, p.CanAcceptVerify)
	}
	if p.VerifyAcceptedAt != nil || p.VerifyAcceptReason != "" {
		t.Errorf("unaccepted row: verifyAcceptedAt=%v verifyAcceptReason=%q, want unset", p.VerifyAcceptedAt, p.VerifyAcceptReason)
	}

	if _, err := db.Exec(`UPDATE epic_phases SET landing_state='merged', landed_at='2026-12-01T00:00:00Z' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	p = phaseFromEpics(t, srv, p1)
	if p.CanReverify {
		t.Error("canReverify = true for a merged phase, want false")
	}
	if !p.CanAcceptVerify {
		t.Error("canAcceptVerify = false for a merged inconclusive phase, want true")
	}

	// landed_at alone (a landing the poller stamped without a merged state) is landed too.
	if _, err := db.Exec(`UPDATE epic_phases SET landing_state='none' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	if p = phaseFromEpics(t, srv, p1); p.CanReverify {
		t.Error("canReverify = true with landed_at set, want false")
	}
}

// TestEpicsPayload_MergedInconclusive_AcceptHiddenWhileLive — phase 11: a
// merged, unaccepted, inconclusive phase offers the acceptance only while no
// run for it is live. A phase run (run_state='running') and a re-verification
// in flight (verification_runs status='running') each hide it; once neither
// is live, it is offered again.
func TestEpicsPayload_MergedInconclusive_AcceptHiddenWhileLive(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeReverifiable(t, db, p1)
	if _, err := db.Exec(`UPDATE epic_phases SET landing_state='merged', landed_at='2026-12-01T00:00:00Z' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}

	p := phaseFromEpics(t, srv, p1)
	if !p.CanAcceptVerify {
		t.Fatal("canAcceptVerify = false for a merged, unaccepted, inconclusive phase with no live run, want true")
	}

	if _, err := db.Exec(`UPDATE epic_phases SET run_state='running' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	if p = phaseFromEpics(t, srv, p1); p.CanAcceptVerify {
		t.Error("canAcceptVerify = true while the phase's own run is live, want false")
	}
	if _, err := db.Exec(`UPDATE epic_phases SET run_state='done' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`INSERT INTO verification_runs (target_key, status, started_at) VALUES (?, 'running', '2026-12-01T00:00:00Z')`,
		verify.PhaseKey(p1)); err != nil {
		t.Fatal(err)
	}
	if p = phaseFromEpics(t, srv, p1); p.CanAcceptVerify {
		t.Error("canAcceptVerify = true while a re-verification is live, want false")
	}

	if _, err := db.Exec(`UPDATE verification_runs SET status='fail' WHERE target_key=?`, verify.PhaseKey(p1)); err != nil {
		t.Fatal(err)
	}
	if p = phaseFromEpics(t, srv, p1); !p.CanAcceptVerify {
		t.Error("canAcceptVerify = false once no run is live, want true")
	}
}

// TestPhaseVerifyAccept_MergedInconclusive_LandsAndReleasesDependent — phase
// 11: accepting a merged phase's inconclusive verdict flips its
// completionState to complete (the row reads landed, with its report badge —
// PhaseLedger shows that from `status === 'done'`) and its dependent, held by
// the same unconfirmed grade, is no longer blocked
// (phasegate.DependencySatisfied — regression-covered directly by
// TestDependencySatisfied's "inconclusive, accepted" case).
func TestPhaseVerifyAccept_MergedInconclusive_LandsAndReleasesDependent(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, p2 := fixturePhaseIDs(t, db, taskID)
	makeReverifiable(t, db, p1)
	if _, err := db.Exec(`UPDATE epic_phases SET landing_state='merged', landed_at='2026-12-01T00:00:00Z',
		run_started_at='2026-12-01T00:00:00Z' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET checkboxes_done=checkboxes_total WHERE id=?`, p2); err != nil {
		t.Fatal(err)
	}

	before := phaseFromEpics(t, srv, p1)
	if before.CompletionState != "unverified" {
		t.Fatalf("completionState before accept = %q, want unverified", before.CompletionState)
	}

	resp := postPhaseBody(t, phaseVerifyAcceptURL(srv, taskID, p1), `{"reason":"work is on main, re-verifying would re-grade nothing"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept status = %d, want 200", resp.StatusCode)
	}

	after := phaseFromEpics(t, srv, p1)
	if after.CompletionState != "complete" {
		t.Errorf("completionState after accept = %q, want complete", after.CompletionState)
	}
}

// TestEpicsPayload_VerifyAcceptOmittedWhenUnset — the JSON carries no
// verifyAcceptedAt / verifyAcceptReason keys for a row never accepted, and
// canAcceptVerify is false for a non-inconclusive verdict.
func TestEpicsPayload_VerifyAcceptOmittedWhenUnset(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	makeReverifiable(t, db, p1)
	if _, err := db.Exec(`UPDATE epic_phases SET verify_verdict='fail' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(srv.URL + "/api/epics?projectId=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw []struct {
		Phases []map[string]json.RawMessage `json:"phases"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range raw {
		for _, p := range e.Phases {
			var id int64
			if err := json.Unmarshal(p["id"], &id); err != nil || id != p1 {
				continue
			}
			found = true
			if _, ok := p["verifyAcceptedAt"]; ok {
				t.Error("verifyAcceptedAt present for an unaccepted row, want omitted")
			}
			if _, ok := p["verifyAcceptReason"]; ok {
				t.Error("verifyAcceptReason present for an unaccepted row, want omitted")
			}
			if string(p["canAcceptVerify"]) != "false" {
				t.Errorf("canAcceptVerify = %s for a failed verdict, want false", p["canAcceptVerify"])
			}
		}
	}
	if !found {
		t.Fatalf("phase %d not in the payload", p1)
	}
}
