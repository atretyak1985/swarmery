package phaserun

// SC-6 (plan 099): on a plan whose autopilot switch is on, the landing poller
// merges a pr_open phase only when verify, review and test-first are each pass
// or off. PhaseGreen is the phaserun side of that check: whether a phase's three
// gates are each pass or off, and why not when they are not.

import (
	"strconv"
	"strings"
	"testing"
)

// gateRow is one phase's gate columns as the doc and the daemon stamp them.
type gateRow struct {
	verifyMode    string // off | normal | strict
	verifyVerdict any    // nil (never graded) | pass | fail | inconclusive
	reviewMode    string // off | on
	reviewVerdict string // the latest phase_reviews verdict; "" = no review recorded
	tddMode       string // off | on
	tddVerdict    string // "" (never checked) | pass | fail
}

func setGates(t *testing.T, s *Service, taskID, phaseID int64, g gateRow) {
	t.Helper()
	mustExec(t, s.DB, `UPDATE epic_phases SET verify_mode = ?, verify_verdict = ?, review_mode = ?, tdd_mode = ?, tdd_verdict = ?
		WHERE id = ?`, g.verifyMode, g.verifyVerdict, g.reviewMode, g.tddMode, g.tddVerdict, phaseID)
	if g.reviewVerdict != "" {
		mustExec(t, s.DB, `INSERT INTO phase_reviews (scope, phase_id, workspace_task_id, verdict, started_at, finished_at)
			VALUES ('phase', ?, ?, ?, ?, ?)`, phaseID, strconv.FormatInt(taskID, 10), g.reviewVerdict, testEpoch, testEpoch)
	}
}

// SC-6: green means verify, review and test-first are each pass or off; any
// other state of any of them is not green, and the reason names the gate.
func TestPhaseGreen(t *testing.T) {
	cases := []struct {
		name  string
		gates gateRow
		green bool
		gate  []string // when not green: words of which the reason must carry one (case-insensitive)
	}{
		{
			name:  "verify pass, review off, TDD pass",
			gates: gateRow{verifyMode: "normal", verifyVerdict: "pass", reviewMode: "off", tddMode: "on", tddVerdict: "pass"},
			green: true,
		},
		{
			name:  "every gate off",
			gates: gateRow{verifyMode: "off", reviewMode: "off", tddMode: "off"},
			green: true,
		},
		{
			name:  "review on and passed, the others off",
			gates: gateRow{verifyMode: "off", reviewMode: "on", reviewVerdict: "pass", tddMode: "off"},
			green: true,
		},
		{
			name:  "verify fail",
			gates: gateRow{verifyMode: "normal", verifyVerdict: "fail", reviewMode: "off", tddMode: "on", tddVerdict: "pass"},
			gate:  []string{"verif"},
		},
		{
			name:  "verify empty with verify mode on",
			gates: gateRow{verifyMode: "normal", verifyVerdict: nil, reviewMode: "off", tddMode: "on", tddVerdict: "pass"},
			gate:  []string{"verif"},
		},
		{
			name:  "verify inconclusive",
			gates: gateRow{verifyMode: "strict", verifyVerdict: "inconclusive", reviewMode: "off", tddMode: "off"},
			gate:  []string{"verif"},
		},
		{
			name:  "review FAIL",
			gates: gateRow{verifyMode: "normal", verifyVerdict: "pass", reviewMode: "on", reviewVerdict: "fail", tddMode: "on", tddVerdict: "pass"},
			gate:  []string{"review"},
		},
		{
			name:  "review on and not recorded yet",
			gates: gateRow{verifyMode: "normal", verifyVerdict: "pass", reviewMode: "on", tddMode: "off"},
			gate:  []string{"review"},
		},
		{
			name:  "TDD fail",
			gates: gateRow{verifyMode: "normal", verifyVerdict: "pass", reviewMode: "off", tddMode: "on", tddVerdict: "fail"},
			gate:  []string{"tdd", "test-first"},
		},
		{
			name:  "TDD empty with TDD on",
			gates: gateRow{verifyMode: "normal", verifyVerdict: "pass", reviewMode: "off", tddMode: "on", tddVerdict: ""},
			gate:  []string{"tdd", "test-first"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, taskID, p1, _ := fixture(t)
			s := newTestService(db, &stubRunner{}, &stubWt{})
			setGates(t, s, taskID, p1, c.gates)

			green, reason, err := s.PhaseGreen(p1)
			if err != nil {
				t.Fatalf("PhaseGreen: %v", err)
			}
			if green != c.green {
				t.Fatalf("PhaseGreen = %v (%q), want %v", green, reason, c.green)
			}
			if c.green {
				return
			}
			if strings.TrimSpace(reason) == "" {
				t.Fatal("not green with an empty reason")
			}
			low := strings.ToLower(reason)
			named := false
			for _, w := range c.gate {
				if strings.Contains(low, w) {
					named = true
				}
			}
			if !named {
				t.Errorf("reason %q does not name the gate (want one of %q)", reason, c.gate)
			}
		})
	}
}
