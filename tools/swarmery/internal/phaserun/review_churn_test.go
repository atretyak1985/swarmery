package phaserun

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// Pre-existing test churn (proportional quality gates, phase 13). The TDD check
// lists every edited hunk of a test that existed before the run; from quality
// standard up the round-1 reviewer brief carries that list under
// PRE-EXISTING TESTS CHANGED, and the reviewer either cites the criterion or D-n
// that requires each change or raises a `quality` finding. At off the brief is
// untouched.

var churnVerdict = tddcheck.Verdict{
	Verdict: tddcheck.VerdictPass, Pass: true,
	Churn: []tddcheck.ChurnEntry{
		{File: "web/src/old.test.ts", Line: 5, Kind: tddcheck.ChurnChanged,
			Old: "expect(add(2, 2)).toBe(4)", New: "expect(add(2, 2)).toBe(5)"},
	},
}

// reviewPromptWithChurn runs one round-1 review of a phase stamped at level
// with churnVerdict, and returns the reviewer's prompt.
func reviewPromptWithChurn(t *testing.T, level string) string {
	t.Helper()
	s, db, p1, info := reviewFixture(t)
	mustExec(t, db, `UPDATE epic_phases SET quality_level = ? WHERE id = ?`, level, p1)
	s.stampTDD(p1, churnVerdict, "")
	rev := &fakeReviewer{outputs: []string{reviewerOutput("PASS", "[]")}}
	s.Review = rev
	dir, base := gitRepo(t)
	if verdict, _ := s.reviewRun(p1, info, worktree.Acquired{Path: dir, Branch: "swarm/x", StartPoint: base}, "done", GuardResult{}); verdict != "pass" {
		t.Fatalf("verdict = %q", verdict)
	}
	calls := rev.calls()
	if len(calls) != 1 {
		t.Fatalf("%d reviewer calls", len(calls))
	}
	return calls[0].Prompt
}

func TestReviewBriefCarriesPreexistingTestChurnAtStandard(t *testing.T) {
	p := reviewPromptWithChurn(t, "standard")
	i := strings.Index(p, "PRE-EXISTING TESTS CHANGED")
	if i < 0 {
		t.Fatalf("no PRE-EXISTING TESTS CHANGED section at standard:\n%s", p)
	}
	sec := p[i:]
	for _, want := range []string{"web/src/old.test.ts:5", "toBe(4)", "toBe(5)", "quality"} {
		if !strings.Contains(sec, want) {
			t.Errorf("section lacks %q:\n%s", want, sec)
		}
	}
}

func TestReviewBriefOmitsPreexistingTestChurnAtOff(t *testing.T) {
	if p := reviewPromptWithChurn(t, "off"); strings.Contains(p, "PRE-EXISTING TESTS CHANGED") {
		t.Fatalf("the off brief carries the churn section:\n%s", p)
	}
}

// The stamped detail carries the churn list, and reads back from the row.
func TestTDDDetailCarriesChurn(t *testing.T) {
	var d struct {
		Churn []tddcheck.ChurnEntry `json:"churn"`
	}
	if err := json.Unmarshal([]byte(TDDDetailJSON(churnVerdict)), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Churn) != 1 || d.Churn[0].File != "web/src/old.test.ts" || d.Churn[0].Kind != "changed" {
		t.Fatalf("detail churn = %+v", d.Churn)
	}
	// A verdict without churn stamps the detail it always did.
	if strings.Contains(TDDDetailJSON(tddcheck.Passed()), "churn") {
		t.Fatalf("a churn-free detail grew a churn key: %s", TDDDetailJSON(tddcheck.Passed()))
	}
}
