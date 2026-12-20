package phaserun

import (
	"errors"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// SC-4: once a phase's change request is merged, new commits on its run branch
// land nowhere, so the daemon starts no automatic fix run on it — neither the
// review fix round nor the test-first fix round. The review still records its
// verdict; what follows from open findings is a follow-up phase's business.
func TestMergedPhaseNoFix(t *testing.T) {
	// start: StartWith refuses a ReviewFix or TDDFix start on a merged phase and
	// leaves no trace of a run; a plain start is not refused for being merged.
	t.Run("start", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			opts StartOptions
		}{
			{"review-fix", StartOptions{Returned: true, ReviewFix: true}},
			{"tdd-fix", StartOptions{TDDFix: true}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				db, _, p1, _ := fixture(t)
				mustExec(t, db, `UPDATE epic_phases SET landing_state='merged' WHERE id=?`, p1)
				r := &stubRunner{}
				s := newTestService(db, r, &stubWt{})

				uuid, err := s.StartWith(p1, tc.opts)
				if !errors.Is(err, ErrPhaseMerged) {
					t.Fatalf("StartWith(%+v) on a merged phase: err = %v, want ErrPhaseMerged", tc.opts, err)
				}
				if uuid != "" {
					t.Errorf("session uuid = %q, want none on a refused start", uuid)
				}
				if n := r.specCount(); n != 0 {
					t.Errorf("executor spawned %d times, want 0", n)
				}
				state, runUUID, startedAt, _ := phaseRow(t, db, p1)
				if state == "running" || runUUID.Valid || startedAt.Valid {
					t.Errorf("phase row after the refusal: run_state=%q session=%v started=%v, want no run recorded",
						state, runUUID, startedAt)
				}
				if got := landingState(t, db, p1); got != "merged" {
					t.Errorf("landing_state = %q, want merged kept", got)
				}
			})
		}

		t.Run("plain", func(t *testing.T) {
			db, _, p1, _ := fixture(t)
			mustExec(t, db, `UPDATE epic_phases SET landing_state='merged' WHERE id=?`, p1)
			s := newTestService(db, &stubRunner{}, &stubWt{})
			if _, err := s.StartWith(p1, StartOptions{}); errors.Is(err, ErrPhaseMerged) {
				t.Errorf("plain StartWith on a merged phase: err = %v, want not ErrPhaseMerged", err)
			}
		})
	})

	// review: a FAIL review on a phase whose change request merged while the run
	// was under review asks for no fix round, and its verdict is still recorded.
	t.Run("review", func(t *testing.T) {
		const finding = "[{id: R1-1, type: correctness, file: internal/x.go, line: 12, evidence: \"the error is swallowed\"}]"
		_, db, p1, runner, rv, _ := startReviewedHook(t, func(s *Service) {
			s.Review.(*fakeReviewer).onRun = func(verify.RunSpec) {
				// The landing poller sees the merge while the reviewer is working.
				mustExec(t, s.DB, `UPDATE epic_phases SET landing_state='merged' WHERE id=?`, p1ID(t, s))
			}
		}, reviewerOutput("FAIL", finding))

		if n := runner.specCount(); n != 1 {
			t.Errorf("executor runs = %d, want 1 — no fix re-run on a merged phase", n)
		}
		if n := len(rv.calls()); n != 1 {
			t.Errorf("reviews = %d, want 1", n)
		}
		if got := reviewFixRound(t, db, p1); got != 0 {
			t.Errorf("review_fix_round = %d, want 0 — no fix round was started", got)
		}
		rows := reviewRows(t, db, p1)
		if len(rows) != 1 || rows[0].verdict != string(verify.VerdictFail) {
			t.Fatalf("phase_reviews = %+v, want one fail row", rows)
		}
		doc, _, _, _ := phaseDocAndState(t, db, p1)
		rs, errs := mdfence.ParseReviews(doc)
		if len(errs) != 0 || len(rs) != 1 || !strings.EqualFold(rs[0].Verdict, "FAIL") {
			t.Errorf("doc review blocks = %+v %+v, want one FAIL block recorded", rs, errs)
		}
		if got := landingState(t, db, p1); got != "merged" {
			t.Errorf("landing_state = %q, want merged kept", got)
		}
	})
}

// p1ID is the id of the single phase-1 row of the fixture behind s.
func p1ID(t *testing.T, s *Service) int64 {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(`SELECT id FROM epic_phases WHERE seq=1`).Scan(&id); err != nil {
		t.Fatalf("phase 1 id: %v", err)
	}
	return id
}
