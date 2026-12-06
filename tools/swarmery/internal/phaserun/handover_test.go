package phaserun

import (
	"errors"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// SC-2: hand-over marks exactly the stop's stored criteria [MANUAL] — nothing
// else in the doc moves — writes the D-n line naming them, and decides the row.
func TestHandOverMarksExactlyTheStoredCriteria(t *testing.T) {
	s, r, taskID, p1, docPath := ciService(t)
	blockWithCriterionStop(t, s, r, p1, ciStop)

	got, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1",
		GuardAnswer{Option: " Hand-Over ", Note: "I have the\nconsole"}, answerAt(t))
	if err != nil {
		t.Fatal(err)
	}
	wantAnswer := "hand-over: check the production console by hand; confirm the vendor sandbox accepts the callback — I have the console"
	if got.Status != store.DecisionDecided || got.Answer != wantAnswer {
		t.Fatalf("decided = %+v, want answer %q", got, wantAnswer)
	}
	doc := readFileT(t, docPath)
	want := strings.Replace(strings.Replace(ciPhaseDoc,
		"- [ ] check the production console by hand", "- [ ] [MANUAL] check the production console by hand", 1),
		"- [ ] confirm the vendor sandbox", "- [ ] [MANUAL] confirm the vendor sandbox", 1)
	if !strings.HasPrefix(doc, strings.TrimSuffix(want, "## Completion Report\n")) {
		t.Fatalf("doc =\n%s\nwant the criteria marked and nothing else changed:\n%s", doc, want)
	}
	if n := strings.Count(doc, "[MANUAL]"); n != 2 {
		t.Errorf("[MANUAL] count = %d, want 2", n)
	}
	line := "- **D-1** (stop: criterion-impossible) — " + ciReason + " → " + wantAnswer
	if !strings.Contains(doc, "## Decisions\n\n"+line+"\n") {
		t.Fatalf("doc lacks %q:\n%s", line, doc)
	}
	// The counts the rescan folds in: the handed criteria are no longer the run's.
	cc := wsingest.CountCriteria(doc)
	if cc.ManualOpen != 2 || cc.LandOpen != 1 || cc.Executable()-cc.Done != 1 {
		t.Errorf("counts = %+v, want 2 manual, 1 land, 1 executable open", cc)
	}
	// The guard's allow list is the stopped phase's, untouched.
	if g, perr := mdfence.ParseGuard(doc); perr != nil || len(g.Allow) != 1 {
		t.Errorf("guard = %+v, %v", g, perr)
	}
	// Decided: a second answer is refused.
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: mdfence.StopOptionHandOver}, answerAt(t)); !errors.Is(err, ErrDecisionNotOpen) {
		t.Errorf("second answer: %v, want ErrDecisionNotOpen", err)
	}
}

// A stored criterion ticked or edited away between the stop and the answer is
// skipped and named `missing:`; one classed meanwhile keeps its class.
func TestHandOverReportsMissingCriteria(t *testing.T) {
	s, r, taskID, p1, docPath := ciService(t)
	blockWithCriterionStop(t, s, r, p1, ciStop)
	// Between the stop and the answer the operator ticked one criterion.
	edited := strings.Replace(readFileT(t, docPath),
		"- [ ] confirm the vendor sandbox accepts the callback", "- [x] confirm the vendor sandbox accepts the callback", 1)
	mustWriteDoc(t, docPath, edited)

	got, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: mdfence.StopOptionHandOver}, answerAt(t))
	if err != nil {
		t.Fatal(err)
	}
	wantAnswer := "hand-over: check the production console by hand (missing: confirm the vendor sandbox accepts the callback)"
	if got.Answer != wantAnswer {
		t.Fatalf("answer = %q, want %q", got.Answer, wantAnswer)
	}
	doc := readFileT(t, docPath)
	if strings.Count(doc, "[MANUAL]") != 1 || !strings.Contains(doc, "- [ ] [MANUAL] check the production console by hand\n") ||
		!strings.Contains(doc, "- [x] confirm the vendor sandbox accepts the callback\n") {
		t.Fatalf("doc =\n%s", doc)
	}
	if !strings.Contains(doc, "→ "+wantAnswer+"\n") {
		t.Errorf("D-1 line lacks the missing list:\n%s", doc)
	}
}

// Nothing left to hand over: refused, the doc untouched, the decision open.
func TestHandOverRefusedWhenNothingIsOpen(t *testing.T) {
	s, r, taskID, p1, docPath := ciService(t)
	blockWithCriterionStop(t, s, r, p1, ciStop)
	ticked := strings.NewReplacer(
		"- [ ] check the production console", "- [x] check the production console",
		"- [ ] confirm the vendor sandbox", "- [x] confirm the vendor sandbox").Replace(readFileT(t, docPath))
	mustWriteDoc(t, docPath, ticked)

	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: mdfence.StopOptionHandOver}, answerAt(t)); !errors.Is(err, ErrDecisionBadOption) {
		t.Fatalf("err = %v, want ErrDecisionBadOption", err)
	}
	if doc := readFileT(t, docPath); doc != ticked {
		t.Errorf("a refused hand-over wrote the doc:\n%s", doc)
	}
	if d, err := store.GetTaskDecision(s.DB, taskID, "D-1"); err != nil || d.Status != store.DecisionUndecided {
		t.Errorf("decision = %+v, %v; want still open", d, err)
	}
}
