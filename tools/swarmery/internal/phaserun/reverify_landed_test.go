package phaserun

import (
	"net/http"
	"testing"
)

// TestReverifyEligibleLanded — a phase whose work reached the default branch is
// not re-verified as a phase: its landing is the evidence, and a verdict on a
// merged branch grades nothing that can still change. Landed sits after
// no-run-branch and before already-passed / already-running.
func TestReverifyEligibleLanded(t *testing.T) {
	ok := Eligibility{VerifyMode: "normal", VerifyVerdict: "inconclusive", RunState: "done",
		RunBranch: "swarm/phase-1", CriteriaDone: 3, CriteriaTotal: 3}
	with := func(f func(*Eligibility)) Eligibility { e := ok; f(&e); return e }
	cases := []struct {
		name   string
		in     Eligibility
		code   string
		status int
	}{
		{"landed (merged or landed_at set)", with(func(e *Eligibility) { e.Landed = true }), ReverifyCodeLanded, http.StatusConflict},
		{"neither merged nor landed_at", ok, "", 0},
		// Order: the row facts before landed still win.
		{"landed but verify off", with(func(e *Eligibility) { e.Landed = true; e.VerifyMode = "off" }), ReverifyCodeVerifyOff, http.StatusUnprocessableEntity},
		{"landed but criteria open", with(func(e *Eligibility) { e.Landed = true; e.CriteriaDone = 1 }), ReverifyCodeCriteriaOpen, http.StatusUnprocessableEntity},
		{"landed without a run branch", with(func(e *Eligibility) { e.Landed = true; e.RunBranch = "" }), ReverifyCodeNoRunBranch, http.StatusUnprocessableEntity},
		// …and landed outranks the ones after it.
		{"landed and passed", with(func(e *Eligibility) { e.Landed = true; e.VerifyVerdict = "pass" }), ReverifyCodeLanded, http.StatusConflict},
		{"landed and running", with(func(e *Eligibility) { e.Landed = true; e.RunState = "running" }), ReverifyCodeLanded, http.StatusConflict},
		// A landed phase that was NEVER graded has no verdict to accept: refusing it
		// would leave the phase unverified for good (phase 13 of the
		// proportional-quality-gates plan sat exactly there). It is graded instead.
		{"landed, never graded", with(func(e *Eligibility) { e.Landed = true; e.VerifyVerdict = "" }), "", 0},
		{"landed, never graded, running", with(func(e *Eligibility) { e.Landed = true; e.VerifyVerdict = ""; e.RunState = "running" }), ReverifyCodeAlreadyRunning, http.StatusConflict},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ReverifyEligible(c.in)
			if c.code == "" {
				if got != nil {
					t.Fatalf("refused %+v with %q, want eligible", c.in, got.Code)
				}
				return
			}
			if got == nil {
				t.Fatalf("eligible, want refusal %q", c.code)
			}
			if got.Code != c.code || got.Status != c.status || got.Msg == "" {
				t.Errorf("refusal = %+v, want code %q status %d with a message", got, c.code, c.status)
			}
		})
	}
}

// TestReverifyRowReadsLanding — AdmitReverify reads the landing facts off the row:
// landing_state='merged' and a stamped landed_at each refuse with `landed`.
func TestReverifyRowReadsLanding(t *testing.T) {
	cases := []struct {
		name string
		set  string
	}{
		{"merged", `landing_state='merged'`},
		{"landed_at set", `landed_at='2026-12-01T00:00:00Z'`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, _, p1, _ := fixture(t)
			readyForReverify(t, db, p1, "start0ffee")
			mustExec(t, db, `UPDATE epic_phases SET `+c.set+` WHERE id=?`, p1)
			s, _, v := newReverifyService(t, db)
			start, err := s.AdmitReverify(p1)
			if start != nil {
				t.Fatal("refused admission returned a start body")
			}
			if ref := asRefusal(t, err); ref.Code != ReverifyCodeLanded {
				t.Errorf("refusal = %+v, want %s", ref, ReverifyCodeLanded)
			}
			if s.InFlight(p1) {
				t.Error("refusal left the run slot held")
			}
			if n := len(v.calls()); n != 0 {
				t.Errorf("VerifyPhase calls = %d, want 0", n)
			}
		})
	}
}

// probingStubWt is existingStubWt plus the branchProber seam: present answers
// whether the run branch is still in the repo (local or origin).
type probingStubWt struct {
	*existingStubWt
	present bool
	probed  []string
}

func (w *probingStubWt) BranchPresent(_, branch string) (bool, error) {
	w.probed = append(w.probed, branch)
	return w.present, nil
}

// TestAdmitReverifyRefusesADeletedRunBranch — the recorded run branch is gone from
// the run root (neither refs/heads nor origin): admission refuses `no-run-branch`
// from the live probe, before any other live gate (here an active plan run, which
// would otherwise answer plan-running) and without taking the slot.
func TestAdmitReverifyRefusesADeletedRunBranch(t *testing.T) {
	db, taskID, p1, _ := fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	mustExec(t, db, `INSERT INTO plan_runs (workspace_task_id, run_state) VALUES (?, 'running')`, taskID)
	s, ew, v := newReverifyService(t, db)
	pw := &probingStubWt{existingStubWt: ew, present: false}
	s.Wt = pw

	start, err := s.AdmitReverify(p1)
	if start != nil {
		t.Fatal("refused admission returned a start body")
	}
	ref := asRefusal(t, err)
	if ref.Code != ReverifyCodeNoRunBranch || ref.Status != http.StatusUnprocessableEntity {
		t.Errorf("refusal = %+v, want 422 %s", ref, ReverifyCodeNoRunBranch)
	}
	if len(pw.probed) != 1 {
		t.Errorf("BranchPresent calls = %v, want exactly one probe of the run branch", pw.probed)
	}
	if s.InFlight(p1) {
		t.Error("refusal left the run slot held")
	}
	if n := len(v.calls()); n != 0 {
		t.Errorf("VerifyPhase calls = %d, want 0", n)
	}
	if len(ew.existing) != 0 {
		t.Errorf("AcquireExisting called %v, want never", ew.existing)
	}
}

// TestAdmitReverifyAdmitsAPresentRunBranch — the probe answering "present" changes
// nothing: the admission goes on to the next gate as before.
func TestAdmitReverifyAdmitsAPresentRunBranch(t *testing.T) {
	db, _, p1, _ := fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	s, ew, _ := newReverifyService(t, db)
	s.Wt = &probingStubWt{existingStubWt: ew, present: true}

	start, err := s.AdmitReverify(p1)
	if err != nil {
		t.Fatalf("AdmitReverify: %v", err)
	}
	if start == nil {
		t.Fatal("admitted without a start body")
	}
	start()
}
