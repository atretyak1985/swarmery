package phaserun

// SC-7 (plan 099, AD-6): on a plan whose autopilot switch is on, a phase whose
// change request merged and whose verification then failed gets its follow-up
// phase opened by the daemon — from the criteria the verdict text names as not
// met, every executable criterion when none parse — once per phase. These tests
// pin the text parse (unmetCriteria) and what the sweep selects and leaves alone.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// unmetDoc numbers its criteria so a test can read the mapping: the executable
// ones are 1..5 in the verifier's counting, [MANUAL] and [LAND] are skipped.
//
//	ListCriteria index: 0 one, 1 [MANUAL], 2 two, 3 three, 4 four, 5 five, 6 [LAND]
const unmetDoc = "# Phase 4 — Lists\nStatus: Done\n**Verify:** normal\n\n## Acceptance Criteria\n\n" +
	"- [x] one: the list renders\n" +
	"- [x] [MANUAL] spot check the staging dashboard\n" +
	"- [x] two: the pill shows the count (SC-4)\n" +
	"- [x] three: the footer links out\n" +
	"- [x] four: the header keeps SC-4's order\n" +
	"- [x] five: the Files section lists the pill, footer and header items\n" +
	"- [ ] [LAND] phase PR merged into main\n"

// plan097Detail is the verifier's evidence on plan 097, word for word.
const plan097Detail = "- Criteria 1–4 and 6: met; every Verify command exits 0.\n" +
	"- Criterion 5: not met; the pill, footer and header items in the Files section are missing from the app's list column."

// SC-7
func TestUnmetCriteria(t *testing.T) {
	every := []int{0, 2, 3, 4, 5}
	cases := []struct {
		name   string
		detail string
		want   []int
	}{
		{"plan 097 evidence: criterion 5 only", plan097Detail, []int{5}},
		{"a range", "Criteria 2–3: not met; both are missing.", []int{2, 3}},
		{"a range with a hyphen", "criteria 2-3 are not met", []int{2, 3}},
		{"lowercase criterion with words between", "criterion 4 was checked by hand and is not met", []int{4}},
		{"two lines, doc order kept and deduplicated", "Criterion 5: not met.\nCriterion 1: not met.\ncriterion 5 not met", []int{0, 5}},
		{"SC-n maps to the criteria mentioning it", "SC-4 not met", []int{2, 4}},
		{"nothing parses: every executable criterion", "checkout bug", every},
		{"empty detail: every executable criterion", "", every},
		{"a number out of range: every executable criterion", "Criterion 9: not met", every},
		{"an SC no criterion mentions: every executable criterion", "SC-9 not met", every},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := unmetCriteria(tc.detail, unmetDoc)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("unmetCriteria(%q) = %v, want %v", tc.detail, got, tc.want)
			}
		})
	}
}

// autoFollowUpFixture is followUpFixture (phase 2 merged, verify normal,
// verdict fail, its README and manifest on disk) wired to a service, with the
// plan's autopilot switch set to autopilot.
func autoFollowUpFixture(t *testing.T, autopilot bool) (s *Service, taskID, p2 int64, docPath string, notified *[]int64) {
	t.Helper()
	db, taskID, p2, docPath := followUpFixture(t)
	s = newTestService(db, &stubRunner{}, &stubWt{})
	var got []int64
	s.Notify = func(id int64) { got = append(got, id) }
	if err := store.SetPlanAutopilot(db, taskID, autopilot, testEpoch); err != nil {
		t.Fatal(err)
	}
	return s, taskID, p2, docPath, &got
}

func verifyVerdictOf(t *testing.T, s *Service, id int64) (verdict, detail string) {
	t.Helper()
	if err := s.DB.QueryRow(`SELECT COALESCE(verify_verdict,''), COALESCE(verify_detail,'') FROM epic_phases WHERE id = ?`, id).
		Scan(&verdict, &detail); err != nil {
		t.Fatal(err)
	}
	return verdict, detail
}

// SC-7
func TestAutoFollowUpSweep_OpensTheFollowUpOnce(t *testing.T) {
	s, taskID, p2, docPath, notified := autoFollowUpFixture(t, true)
	now := time.Date(2026, 12, 20, 19, 0, 0, 0, time.UTC)

	created, err := s.AutoFollowUpSweep(now)
	if err != nil {
		t.Fatalf("AutoFollowUpSweep: %v", err)
	}
	if !slices.Equal(created, []int64{p2}) {
		t.Fatalf("created = %v, want [%d]", created, p2)
	}

	// The new phase doc: phase 3, its reason line opening with "autopilot: ",
	// and — "checkout bug" names no criterion — both executable criteria.
	newDoc := readFollowUpFile(t, filepath.Join(filepath.Dir(docPath), "phase-3-line-item-crud-follow-up.md"))
	if !strings.Contains(newDoc, "## In plain words\n\nautopilot: ") {
		t.Errorf("the follow-up's reason line does not start with \"autopilot: \":\n%s", newDoc)
	}
	if !strings.Contains(newDoc, "checkout bug") {
		t.Errorf("the follow-up's reason does not carry the verdict text:\n%s", newDoc)
	}
	for _, want := range []string{"- [ ] the API returns 201 on create", "- [ ] the API returns 404 on an unknown id"} {
		if !strings.Contains(newDoc, want) {
			t.Errorf("the follow-up is missing %q:\n%s", want, newDoc)
		}
	}
	if strings.Contains(newDoc, "[MANUAL] spot check") {
		t.Errorf("the fallback carried a [MANUAL] criterion:\n%s", newDoc)
	}

	verdict, detail := verifyVerdictOf(t, s, p2)
	if verdict != "superseded-by-follow-up" {
		t.Errorf("source verify_verdict = %q, want superseded-by-follow-up", verdict)
	}
	if !strings.Contains(detail, "autopilot: ") {
		t.Errorf("source verify_detail = %q, want the autopilot reason", detail)
	}

	answers, err := store.ListAutopilotAnswers(s.DB, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if len(answers) != 1 {
		t.Fatalf("autopilot answers = %d, want 1", len(answers))
	}
	if a := answers[0]; a.PhaseID != p2 || a.Option != "follow-up" || !strings.HasPrefix(a.Note, "autopilot: ") {
		t.Errorf("autopilot answer = %+v, want phase %d, option follow-up, the reason as its note", a, p2)
	}
	if !slices.Contains(*notified, taskID) {
		t.Errorf("notified = %v, want the plan %d", *notified, taskID)
	}

	// At most once per phase: the next tick finds nothing.
	created, err = s.AutoFollowUpSweep(now.Add(10 * time.Minute))
	if err != nil {
		t.Fatalf("AutoFollowUpSweep (second tick): %v", err)
	}
	if len(created) != 0 {
		t.Fatalf("second tick created %v, want nothing", created)
	}
	entries, err := os.ReadDir(filepath.Dir(docPath))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "-follow-up.md") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("follow-up docs on disk = %d, want 1", n)
	}
}

// SC-7: what the sweep leaves alone.
func TestAutoFollowUpSweep_LeavesAlone(t *testing.T) {
	cases := []struct {
		name      string
		autopilot bool
		setup     func(t *testing.T, s *Service, taskID, p2 int64)
	}{
		{"autopilot off", false, nil},
		{"verdict pending: a verification is running", true, func(t *testing.T, s *Service, _, p2 int64) {
			mustExec(t, s.DB, `INSERT INTO verification_runs (target_key, status, started_at)
				VALUES ('phase:'||?, 'running', ?)`, p2, testEpoch)
		}},
		{"no verdict yet", true, func(t *testing.T, s *Service, _, p2 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET verify_verdict = '' WHERE id = ?`, p2)
		}},
		{"slot held", true, func(t *testing.T, s *Service, _, p2 int64) {
			release, err := s.Slots.TryAcquire(s.slotKey(p2), "uuid-held", func() {})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(release)
		}},
		{"verify off", true, func(t *testing.T, s *Service, _, p2 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET verify_mode = 'off' WHERE id = ?`, p2)
		}},
		{"not merged", true, func(t *testing.T, s *Service, _, p2 int64) {
			mustExec(t, s.DB, `UPDATE epic_phases SET landing_state = 'pr_open' WHERE id = ?`, p2)
		}},
		{"plan archived", true, func(t *testing.T, s *Service, taskID, _ int64) {
			mustExec(t, s.DB, `UPDATE tasks SET archived_at = ? WHERE id = ?`, testEpoch, taskID)
		}},
		{"an open decision on the phase", true, func(t *testing.T, s *Service, taskID, p2 int64) {
			if _, _, err := store.UpsertTDDDecision(s.DB, taskID, p2, autoAnswerTDDQuestion, TDDFixableOptions, autoAnswerTDDGuard, testEpoch); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, taskID, p2, docPath, _ := autoFollowUpFixture(t, tc.autopilot)
			if tc.setup != nil {
				tc.setup(t, s, taskID, p2)
			}
			created, err := s.AutoFollowUpSweep(time.Now())
			if err != nil {
				t.Fatalf("AutoFollowUpSweep: %v", err)
			}
			if len(created) != 0 {
				t.Fatalf("created = %v, want nothing", created)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(docPath), "phase-3-line-item-crud-follow-up.md")); !os.IsNotExist(err) {
				t.Fatalf("a follow-up doc was written (stat err %v)", err)
			}
			if n, err := store.CountAutopilotAnswers(s.DB, p2); err != nil || n != 0 {
				t.Fatalf("autopilot answers = %d (err %v), want 0", n, err)
			}
		})
	}
}
