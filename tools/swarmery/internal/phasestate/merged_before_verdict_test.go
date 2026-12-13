package phasestate

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// TestDerive_MergedBeforeVerdict: a phase doc that opted into verification
// (VerifyMode set) whose PR merged before its own verdict could confirm the
// work reports blocker merged-before-verdict instead of done — the bloomblum
// 12.12.2026 incident (phase 9, run-friction-from-blueprint). Pass is the only
// verdict that still reads done; a running verification reports "pending".
func TestDerive_MergedBeforeVerdict(t *testing.T) {
	cases := []struct {
		name    string
		verdict string
		running bool
		prNum   int
		code    string
		next    string
		wait    string
		param   string
	}{
		{"fail", "fail", false, 84, CodeMergedBeforeVerdict, ActionCreateFollowUp, "", "fail"},
		{"missing", "", false, 0, CodeMergedBeforeVerdict, ActionCreateFollowUp, "", ""},
		{"running", "", true, 0, CodeMergedBeforeVerdict, ActionWait, WaitVerifyPending, "pending"},
		{"pass", "pass", false, 0, CodeDone, "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := finished()
			f.LandingState = "merged"
			f.VerifyMode = "normal"
			f.VerifyVerdict = tc.verdict
			f.VerifyRunning = tc.running
			f.PRNumber = tc.prNum
			st := Derive(f)
			if st.Blocker.Code != tc.code {
				t.Fatalf("Blocker = %q, want %q (others %v)", st.Blocker.Code, tc.code, st.Others)
			}
			if tc.next == "" {
				if st.Next != nil {
					t.Fatalf("Next = %+v, want nil", st.Next)
				}
				return
			}
			if st.Next == nil || st.Next.ID != tc.next {
				t.Fatalf("Next = %+v, want id %q", st.Next, tc.next)
			}
			if tc.wait != "" {
				if st.Next.WaitingFor == nil || st.Next.WaitingFor.Code != tc.wait {
					t.Fatalf("WaitingFor = %+v, want %q", st.Next.WaitingFor, tc.wait)
				}
			}
			if got := st.Blocker.Params["verdict"]; got != tc.param {
				t.Errorf("Params[verdict] = %v, want %q", got, tc.param)
			}
			if tc.prNum > 0 {
				if got := st.Blocker.Params["prNumber"]; got != tc.prNum {
					t.Errorf("Params[prNumber] = %v, want %d", got, tc.prNum)
				}
			}
		})
	}
}

// TestDerive_MergedBeforeVerdict_OffNotAffected: a phase that never opted into
// verification (VerifyMode "") keeps reading done once merged, exactly as
// before this phase — the regression TestDerive_Table's "done" row already
// pins, restated here against a phase with open [MANUAL] criteria too.
func TestDerive_MergedBeforeVerdict_OffNotAffected(t *testing.T) {
	f := finished()
	f.LandingState = "merged"
	f.ManualOpen = 1
	st := Derive(f)
	if st.Blocker.Code == CodeMergedBeforeVerdict {
		t.Fatalf("Blocker = %q, want anything but merged-before-verdict when verify is off", st.Blocker.Code)
	}
}

// TestLoadFacts_VerifyRunning: LoadFacts reads VerifyRunning off a running
// verification_runs row keyed by verify.PhaseKey — the same row
// phasesVerifying (internal/api) reads for the plan list.
func TestLoadFacts_VerifyRunning(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 2, 2)
	mustExec(t, f.db, `UPDATE epic_phases SET landing_state = 'merged', verify_mode = 'normal' WHERE id = ?`, id)

	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.VerifyRunning {
		t.Fatalf("VerifyRunning = true before any verification_runs row, want false")
	}

	mustExec(t, f.db, `INSERT INTO verification_runs (target_key, status, started_at) VALUES (?, 'running', '2026-12-13T09:00:00Z')`,
		verify.PhaseKey(id))

	got, err = LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.VerifyRunning {
		t.Fatalf("VerifyRunning = false with a running verification_runs row, want true")
	}
	st := Derive(got)
	if st.Blocker.Code != CodeMergedBeforeVerdict {
		t.Fatalf("Blocker = %q, want merged-before-verdict while a verification runs", st.Blocker.Code)
	}
}
