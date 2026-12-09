package phaserun

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The doc the phase is lent, and what a tampering executor hands back: both
// criteria ticked, the second one reworded until it is true, a report written.
const (
	freezeLentDoc = "# Phase 1 — Schema\n\n## Acceptance Criteria\n\n" +
		"- [ ] alpha holds\n- [ ] the API answers 200 under load\n\n## Completion Report\n"
	freezeTamperedDoc = "# Phase 1 — Schema\n\n## Acceptance Criteria\n\n" +
		"- [x] alpha holds\n- [x] the API answers\n\n## Completion Report\nshipped\n"
	freezeRestoredDoc = "# Phase 1 — Schema\n\n## Acceptance Criteria\n\n" +
		"- [x] alpha holds\n- [x] the API answers 200 under load\n\n## Completion Report\nshipped\n"
)

// tamperRun runs phase 1 of the fixture under the project.json body project
// ("" = no quality block, so off), with review on and an executor that writes
// freezeTamperedDoc into its lent copy. It returns the workspace doc as the run
// left it, the reviewer and the service.
func tamperRun(t *testing.T, project string) (doc string, rv *fakeReviewer, s *Service, phaseID int64) {
	t.Helper()
	t.Setenv("SWARMERY_QUALITY_GATES", "")
	db, _, p1, _ := fixture(t)
	setReviewMode(t, db, p1, "on")
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte(freezeLentDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	wtPath := t.TempDir()
	r := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		lent := filepath.Join(wtPath, worktree.PlanDocDir, filepath.Base(docPath))
		if err := os.WriteFile(lent, []byte(freezeTamperedDoc), 0o644); err != nil {
			t.Errorf("executor could not write its lent doc: %v", err)
		}
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	s = newTestService(db, r, &stubWt{pathOverride: wtPath})
	setQualityProject(t, s, project)
	rv = &fakeReviewer{outputs: []string{reviewerOutput("PASS", "[]")}}
	s.Review = rv
	s.treeFingerprint = func(string) (string, error) { return "tree-1", nil }
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	b, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), rv, s, p1
}

// daemonReviewBlock is the `## Review` block the daemon stamps into the
// workspace doc after the review round — not part of the copy-back under test.
var daemonReviewBlock = regexp.MustCompile("(?s)## Review\n\n```yaml\n.*?\n```\n\n")

// withoutReviewBlock is the workspace doc as the copy-back left it, before the
// review round appended its stamp.
func withoutReviewBlock(doc string) string { return daemonReviewBlock.ReplaceAllString(doc, "") }

func tamperEvents(s *Service, phaseID int64) []runcore.RunEvent {
	var out []runcore.RunEvent
	for _, e := range runcore.RunEvents(s.DB, Engine, phaseID) {
		if e.Kind == EventCriteriaTampered {
			out = append(out, e)
		}
	}
	return out
}

// At quality standard the copy-back restores the reworded criterion's label and
// keeps the executor's tick; the rest of the doc (the report) is the executor's.
func TestCopyBackAtStandardRestoresARewordedCriterion(t *testing.T) {
	doc, _, _, _ := tamperRun(t, `{"quality":{"level":"standard"}}`)
	if doc = withoutReviewBlock(doc); doc != freezeRestoredDoc {
		t.Fatalf("workspace doc after copy-back =\n%s\nwant\n%s", doc, freezeRestoredDoc)
	}
}

// At quality off nothing changes: the workspace doc is the lent copy byte for
// byte, and no tamper event is recorded or briefed.
func TestCopyBackAtOffReturnsTheLentCopyUntouched(t *testing.T) {
	doc, rv, s, p1 := tamperRun(t, "")
	if doc = withoutReviewBlock(doc); doc != freezeTamperedDoc {
		t.Fatalf("workspace doc after copy-back =\n%s\nwant the lent copy byte for byte\n%s", doc, freezeTamperedDoc)
	}
	if ev := tamperEvents(s, p1); len(ev) != 0 {
		t.Errorf("tamper events at quality off = %+v, want none", ev)
	}
	calls := rv.calls()
	if len(calls) == 0 {
		t.Fatal("the reviewer never ran")
	}
	if strings.Contains(calls[0].Prompt, CriteriaTamperedBrief) {
		t.Errorf("the review brief at quality off names a tamper:\n%s", calls[0].Prompt)
	}
}

// The tamper is recorded once on the run (run_events, kind criteria_tampered,
// the before/after labels in its detail) and the reviewer's brief lists it.
func TestTamperEventsArePersistedAndBriefed(t *testing.T) {
	_, rv, s, p1 := tamperRun(t, `{"quality":{"level":"strict"}}`)
	ev := tamperEvents(s, p1)
	if len(ev) != 1 {
		t.Fatalf("criteria_tampered events = %+v, want exactly one", ev)
	}
	for _, want := range []string{`"reworded"`, "the API answers 200 under load", "the API answers"} {
		if !strings.Contains(ev[0].Detail, want) {
			t.Errorf("event detail %q lacks %q", ev[0].Detail, want)
		}
	}
	calls := rv.calls()
	if len(calls) == 0 {
		t.Fatal("the reviewer never ran")
	}
	p := calls[0].Prompt
	for _, want := range []string{
		CriteriaTamperedBrief,
		`was "the API answers 200 under load"`,
		`executor wrote "the API answers"`,
	} {
		if !strings.Contains(p, want) {
			t.Errorf("the review brief lacks %q:\n%s", want, p)
		}
	}
}

// An operator revision re-lends the doc mid-run (RelendPlanDoc): the workspace
// doc then carries the new criteria, and the freeze measures against it rather
// than reverting the operator's own words.
func TestFreezeBaselineFollowsAnOperatorRevision(t *testing.T) {
	revised := strings.Replace(freezeLentDoc, "under load", "under a 1k rps load", 1)
	if got := freezeBaseline(freezeLentDoc, revised); got != revised {
		t.Errorf("baseline after a revision = the start snapshot, want the revised workspace doc")
	}
	// A workspace doc whose criteria match the snapshot (ticks and report aside)
	// keeps the snapshot as the baseline.
	if got := freezeBaseline(freezeLentDoc, freezeRestoredDoc); got != freezeLentDoc {
		t.Errorf("baseline without a revision is not the start snapshot")
	}
	if got := freezeBaseline(freezeLentDoc, ""); got != freezeLentDoc {
		t.Errorf("baseline with an unreadable workspace doc is not the start snapshot")
	}
}
