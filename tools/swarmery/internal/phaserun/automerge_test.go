package phaserun

// SC-6 (plan 099): the rest of the phaserun side of the autopilot merge pass —
// the hooks phase_green_test.go and record_auto_merge_test.go do not reach, and
// the green answers an operator's acceptance gives. Every answer a hook cannot
// give for certain falls on the side of not merging.

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// SC-6: RunLive is the phase's slot — and a service without a run registry
// cannot tell, so it answers live (nothing merges on a guess).
func TestAutoMergeHooks_RunLive(t *testing.T) {
	db, _, p1, p2 := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})

	if s.RunLive(p1) {
		t.Fatal("RunLive = true with no run holding the slot")
	}
	release, err := s.Slots.TryAcquire(s.slotKey(p1), "uuid-held", func() {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	if !s.RunLive(p1) {
		t.Error("RunLive = false while a run holds the phase's slot")
	}
	if s.RunLive(p2) {
		t.Error("RunLive = true for a phase whose own slot is free")
	}

	bare := &Service{DB: db}
	if !bare.RunLive(p1) {
		t.Error("RunLive = false on a service without a run registry; it cannot know, so it must answer live")
	}
}

// SC-6: OpenDecisions counts the decisions still waiting for an answer on the
// phase, and only those.
func TestAutoMergeHooks_OpenDecisions(t *testing.T) {
	db, taskID, p1, p2 := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})

	if n, err := s.OpenDecisions(p1); err != nil || n != 0 {
		t.Fatalf("OpenDecisions on a phase with none = %d, %v; want 0, nil", n, err)
	}
	if _, err := store.InsertAutoDecision(db, taskID, p1, "auto", "done", testEpoch); err != nil {
		t.Fatal(err)
	}
	if n, err := s.OpenDecisions(p1); err != nil || n != 0 {
		t.Fatalf("OpenDecisions with only a decided row = %d, %v; want 0, nil", n, err)
	}
	if _, _, err := store.UpsertReviewDecision(db, taskID, p1, "Repeat the review or accept it as is?",
		[]string{"repeat-review", "accept-as-is"}, testEpoch); err != nil {
		t.Fatal(err)
	}
	if n, err := s.OpenDecisions(p1); err != nil || n != 1 {
		t.Fatalf("OpenDecisions with one undecided review decision = %d, %v; want 1, nil", n, err)
	}
	if n, err := s.OpenDecisions(p2); err != nil || n != 0 {
		t.Errorf("OpenDecisions of another phase = %d, %v; want 0, nil", n, err)
	}
}

// SC-6: AutopilotOn is the plan's switch; a plan that never set it is off.
func TestAutoMergeHooks_AutopilotOn(t *testing.T) {
	db, taskID, _, _ := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	if on, err := s.AutopilotOn(taskID); err != nil || on {
		t.Fatalf("AutopilotOn of a plan without a switch = %v, %v; want false, nil", on, err)
	}
	if err := store.SetPlanAutopilot(db, taskID, true, testEpoch); err != nil {
		t.Fatal(err)
	}
	if on, err := s.AutopilotOn(taskID); err != nil || !on {
		t.Fatalf("AutopilotOn after switching it on = %v, %v; want true, nil", on, err)
	}
	if err := store.SetPlanAutopilot(db, taskID, false, testEpoch); err != nil {
		t.Fatal(err)
	}
	if on, err := s.AutopilotOn(taskID); err != nil || on {
		t.Fatalf("AutopilotOn after switching it off = %v, %v; want false, nil", on, err)
	}
}

// SC-6: HeadSHA is the tip of the stamped run branch; with no branch tip to read
// there is no judged head, which the pass refuses to merge.
func TestAutoMergeHooks_HeadSHA(t *testing.T) {
	const tip = "0123456789abcdef0123456789abcdef01234567"
	setup := func(t *testing.T, branch string, wt *stubWtWithTip) (*Service, int64) {
		t.Helper()
		db, _, p1, _ := fixture(t)
		if branch != "" {
			mustExec(t, db, `UPDATE epic_phases SET run_state = 'done', run_branch = ? WHERE id = ?`, branch, p1)
		}
		s := newTestService(db, &stubRunner{}, &stubWt{})
		if wt != nil {
			s.Wt = wt
		}
		return s, p1
	}

	t.Run("the run branch's tip", func(t *testing.T) {
		s, p1 := setup(t, "swarm/phase-1", &stubWtWithTip{stubWt: &stubWt{}, tip: tip + "\n"})
		got, err := s.HeadSHA(p1)
		if err != nil || strings.TrimSpace(got) != tip {
			t.Fatalf("HeadSHA = %q, %v; want %s", got, err, tip)
		}
	})
	t.Run("a gone local branch has no judged head", func(t *testing.T) {
		s, p1 := setup(t, "swarm/phase-1", &stubWtWithTip{stubWt: &stubWt{}, tip: ""})
		if got, err := s.HeadSHA(p1); err != nil || got != "" {
			t.Fatalf("HeadSHA = %q, %v; want \"\", nil", got, err)
		}
	})
	t.Run("no run branch stamped", func(t *testing.T) {
		s, p1 := setup(t, "", &stubWtWithTip{stubWt: &stubWt{}, tip: tip})
		if _, err := s.HeadSHA(p1); !errors.Is(err, ErrNoRunBranch) {
			t.Fatalf("HeadSHA err = %v, want ErrNoRunBranch", err)
		}
	})
	t.Run("a worktree manager that cannot read a tip", func(t *testing.T) {
		s, p1 := setup(t, "swarm/phase-1", nil)
		if _, err := s.HeadSHA(p1); !errors.Is(err, ErrNoWorktrees) {
			t.Fatalf("HeadSHA err = %v, want ErrNoWorktrees", err)
		}
	})
	t.Run("git cannot answer", func(t *testing.T) {
		s, p1 := setup(t, "swarm/phase-1", &stubWtWithTip{stubWt: &stubWt{}, tipErr: errors.New("lock held")})
		if _, err := s.HeadSHA(p1); err == nil {
			t.Fatal("HeadSHA succeeded although the tip could not be read")
		}
	})
}

// SC-6: the operator's own answers that settle a gate settle it for the merge
// too — an accepted inconclusive verdict, an accept-as-is of the review
// decision, a not-applicable test-first verdict — while an open test-first
// decision and an inconclusive review still hold. The autopilot itself never
// gives those answers (D-2); only the operator does.
func TestPhaseGreen_OperatorAnswers(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, s *Service, taskID, p1 int64)
		green bool
		gate  string
	}{
		{"verify inconclusive, accepted by the operator", func(t *testing.T, s *Service, _, p1 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET verify_mode = 'normal', verify_verdict = 'inconclusive', verify_accepted_at = ? WHERE id = ?`, testEpoch, p1)
		}, true, ""},
		{"test-first not applicable", func(t *testing.T, s *Service, _, p1 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET tdd_mode = 'on', tdd_verdict = 'not-applicable' WHERE id = ?`, p1)
		}, true, ""},
		{"review failed, accepted as is by the operator", func(t *testing.T, s *Service, taskID, p1 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET review_mode = 'on' WHERE id = ?`, p1)
			mustExec(t, s.DB, `INSERT INTO phase_reviews (scope, phase_id, workspace_task_id, verdict, started_at, finished_at)
				VALUES ('phase', ?, ?, 'fail', ?, ?)`, p1, strconv.FormatInt(taskID, 10), testEpoch, testEpoch)
			mustExec(t, s.DB, `INSERT INTO phase_decisions
				(workspace_task_id, decision_id, seq, source, question, cost, status, answer, option_ids_json, phase_id, created_at, decided_at, guard_json)
				VALUES (?, 'D-1', 1, 'review', 'Repeat the review or accept it as is?', 'expensive', 'decided', 'accept as is', '[]', ?, ?, ?, '{}')`,
				taskID, p1, testEpoch, testEpoch)
		}, true, ""},
		{"review inconclusive", func(t *testing.T, s *Service, taskID, p1 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET review_mode = 'on' WHERE id = ?`, p1)
			mustExec(t, s.DB, `INSERT INTO phase_reviews (scope, phase_id, workspace_task_id, verdict, started_at, finished_at)
				VALUES ('phase', ?, ?, 'inconclusive', ?, ?)`, p1, strconv.FormatInt(taskID, 10), testEpoch, testEpoch)
		}, false, "review"},
		{"an earlier pass under a later fail", func(t *testing.T, s *Service, taskID, p1 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET review_mode = 'on' WHERE id = ?`, p1)
			for _, v := range []string{"pass", "fail"} {
				mustExec(t, s.DB, `INSERT INTO phase_reviews (scope, phase_id, workspace_task_id, verdict, started_at, finished_at)
					VALUES ('phase', ?, ?, ?, ?, ?)`, p1, strconv.FormatInt(taskID, 10), v, testEpoch, testEpoch)
			}
		}, false, "review"},
		{"test-first failed with its decision open", func(t *testing.T, s *Service, taskID, p1 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET tdd_mode = 'on', tdd_verdict = 'fail' WHERE id = ?`, p1)
			mustExec(t, s.DB, `INSERT INTO phase_decisions
				(workspace_task_id, decision_id, seq, source, question, cost, status, option_ids_json, phase_id, created_at, guard_json)
				VALUES (?, 'D-1', 1, 'stop', 'Rerun the check?', 'expensive', 'undecided', '[]', ?, ?, '{"tdd":true}')`,
				taskID, p1, testEpoch)
		}, false, "test-first"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, taskID, p1, _ := fixture(t)
			s := newTestService(db, &stubRunner{}, &stubWt{})
			c.setup(t, s, taskID, p1)
			green, why, err := s.PhaseGreen(p1)
			if err != nil {
				t.Fatalf("PhaseGreen: %v", err)
			}
			if green != c.green {
				t.Fatalf("PhaseGreen = %v (%q), want %v", green, why, c.green)
			}
			if !c.green && !strings.Contains(strings.ToLower(why), c.gate) {
				t.Errorf("reason %q does not name the %s gate", why, c.gate)
			}
		})
	}
}

// SC-6: an unknown phase is ErrPhaseNotFound, never green and never recorded.
func TestAutoMergeHooks_UnknownPhase(t *testing.T) {
	db, _, _, _ := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	if green, _, err := s.PhaseGreen(9999); !errors.Is(err, ErrPhaseNotFound) || green {
		t.Errorf("PhaseGreen(unknown) = %v, %v; want false, ErrPhaseNotFound", green, err)
	}
	if err := s.RecordAutoMerge(9999, autoMergeHead); !errors.Is(err, ErrPhaseNotFound) {
		t.Errorf("RecordAutoMerge(unknown) = %v, want ErrPhaseNotFound", err)
	}
}

// SC-6: RecordMerge — the name the landing poller calls — is RecordAutoMerge.
func TestAutoMergeHooks_RecordMerge(t *testing.T) {
	s, taskID, p1, doc := autoMergeFixture(t)
	if err := s.RecordMerge(p1, autoMergeHead); err != nil {
		t.Fatalf("RecordMerge: %v", err)
	}
	if ds := phaseDecisions(t, s.DB, taskID, p1); len(ds) != 1 {
		t.Fatalf("decisions = %+v, want one", ds)
	}
	got := readDoc(t, doc)
	if strings.Count(got, "(auto: merge)") != 1 || !strings.Contains(got, "https://github.com/acme/widgets/pull/42") {
		t.Errorf("the doc does not name the merge and its change request once:\n%s", got)
	}
}
