package phaserun

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// A plan shaped like the one that deadlocked: phase 80 stopped twice on the same
// precondition (client decision D-84 undecided, no vendor sandbox), each stop
// answered split-off.

const dlReadme = "# Shop\n\n## Phases\n\n" +
	"| # | Phase | Doc | Depends on |\n" +
	"|---|-------|-----|------------|\n" +
	"| 79 | Payments core | `phase-79-payments-core.md` | — |\n" +
	"| 80 | Vendor adapter | `phase-80-vendor-adapter.md` | 79 |\n"

const dlReason = "D-84 is undecided and no vendor sandbox exists."

const dlPhase80 = "# Phase 80 — Vendor adapter\nStatus: In progress\n" +
	"**Repo:** `shop` · **Depends on:** 79\n**Verify:** normal\n\n" +
	"## Acceptance Criteria\n\n" +
	"- [x] adapter interface agreed\n" +
	"- [ ] sandbox webhook round-trip passes\n" +
	"- [ ] settlement reconciliation matches the ledger\n" +
	"- [ ] [MANUAL] client confirms the fee schedule\n" +
	"- [ ] [LAND] PR фази злито в dev\n\n" +
	"## Guard\n\n```yaml\nkind: guard\nprotected_paths:\n  - \"migrations/**\"\nstop_if:\n  - D-84 undecided or no vendor sandbox\n```\n\n" +
	"## Completion Report\n"

// dlFollowup is phase 85, the first split-off of phase 80, still open.
const dlFollowup = "# Phase 85 — Vendor adapter (follow-up)\nStatus: Pending\n**Repo:** `shop` · **Depends on:** 80\n\n" +
	"## In plain words\n\n" + dlReason + "\n\n" +
	"## Goal\n\nClose the acceptance criteria phase 80 could not close.\n\n" +
	"## Acceptance Criteria\n\n- [ ] sandbox webhook round-trip passes\n\n" +
	"## Completion Report\n"

func dlReadmeWithFollowup() string {
	return dlReadme + "| 85 | Vendor adapter (follow-up) | `phase-85-vendor-adapter-followup.md` | 80 |\n"
}

// Rule 1: a second split-off of the same phase while its first follow-up is open
// adds the criteria to that follow-up and creates no new phase.
func TestSplitOffAppendsToTheOpenFollowup(t *testing.T) {
	doc := strings.Replace(dlPhase80, "- [ ] sandbox webhook round-trip passes\n", "", 1)
	in := splitOffInput{
		Seq: 80, DocName: "phase-80-vendor-adapter.md", Doc: doc, Readme: dlReadmeWithFollowup(),
		Reason: "Still blocked: " + dlReason, Stored: []string{"settlement reconciliation matches the ledger"}, DecisionID: "D-89",
		Followups: map[string]string{"phase-85-vendor-adapter-followup.md": dlFollowup},
	}
	p, err := planSplitOff(in)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Existing || p.Seq != 85 || p.DocName != "phase-85-vendor-adapter-followup.md" {
		t.Fatalf("plan = existing %v seq %d doc %s; want phase 85 extended", p.Existing, p.Seq, p.DocName)
	}
	if p.Readme != in.Readme || p.Manifest != nil {
		t.Errorf("an extended follow-up changed the README or manifest:\n%s", p.Readme)
	}
	crits := wsingest.ListCriteria(p.Doc)
	var labels []string
	for _, c := range crits {
		labels = append(labels, c.Label)
	}
	if want := []string{"sandbox webhook round-trip passes", "settlement reconciliation matches the ledger"}; !reflect.DeepEqual(labels, want) {
		t.Errorf("follow-up criteria = %q, want %q", labels, want)
	}
	if !strings.Contains(p.Doc, "## In plain words\n\n"+dlReason+"\n") || !strings.Contains(p.Doc, "D-89: Still blocked: "+dlReason) {
		t.Errorf("plain words lack the new stop reason:\n%s", p.Doc)
	}
	if strings.Contains(p.Source, "settlement reconciliation") {
		t.Errorf("the moved line is still in the stopped doc:\n%s", p.Source)
	}
}

// A skipped (or finished) follow-up is not reused: the split-off makes a new phase.
func TestSplitOffSkipsAClosedFollowup(t *testing.T) {
	for name, fu := range map[string]string{
		"skipped":    strings.Replace(dlFollowup, "Status: Pending", "Status: Skipped", 1),
		"all ticked": strings.Replace(dlFollowup, "- [ ] sandbox", "- [x] sandbox", 1),
	} {
		t.Run(name, func(t *testing.T) {
			p, err := planSplitOff(splitOffInput{
				Seq: 80, DocName: "phase-80-vendor-adapter.md", Doc: dlPhase80, Readme: dlReadmeWithFollowup(),
				Reason: dlReason, Stored: []string{"settlement reconciliation matches the ledger"}, DecisionID: "D-89",
				Followups: map[string]string{"phase-85-vendor-adapter-followup.md": fu},
			})
			if err != nil {
				t.Fatal(err)
			}
			if p.Existing || p.Seq != 86 {
				t.Errorf("plan = existing %v seq %d; want a new phase 86", p.Existing, p.Seq)
			}
		})
	}
}

// Rule 2: a phase left with only [MANUAL]/[LAND] by a run that made no commit is
// a shell: the follow-up depends on the shell's own dependencies and takes its
// [LAND], since the follow-up is where the PR will come from.
func TestSplitOffFromAShellDependsOnItsDeps(t *testing.T) {
	stored := []string{"sandbox webhook round-trip passes", "settlement reconciliation matches the ledger"}
	in := splitOffInput{
		Seq: 80, DocName: "phase-80-vendor-adapter.md", Doc: dlPhase80, Readme: dlReadme,
		Reason: dlReason, Stored: stored, DecisionID: "D-88", NoCommit: true,
	}
	p, err := planSplitOff(in)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := wsingest.ParsePlanTable(p.Readme)
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	if !reflect.DeepEqual(rows[2].DependsOn, []int{79}) {
		t.Errorf("follow-up depends on %v, want the shell's deps [79]", rows[2].DependsOn)
	}
	if !strings.Contains(p.Doc, "**Depends on:** 79\n") {
		t.Errorf("follow-up header does not depend on 79:\n%s", p.Doc)
	}
	if !strings.Contains(p.Doc, "- [ ] [LAND] PR фази злито в dev\n") {
		t.Errorf("follow-up does not carry the [LAND]:\n%s", p.Doc)
	}
	if strings.Contains(p.Source, "[LAND]") || !strings.Contains(p.Source, "- [ ] [MANUAL] client confirms the fee schedule") {
		t.Errorf("stopped doc should keep [MANUAL] and lose [LAND]:\n%s", p.Source)
	}

	// The same split after a run that did commit keeps the plain dependency.
	in.NoCommit = false
	if p, err = planSplitOff(in); err != nil {
		t.Fatal(err)
	}
	rows, _ = wsingest.ParsePlanTable(p.Readme)
	if !reflect.DeepEqual(rows[2].DependsOn, []int{80}) || !strings.Contains(p.Source, "[LAND]") {
		t.Errorf("a run with commits: deps %v, source keeps LAND %v", rows[2].DependsOn, strings.Contains(p.Source, "[LAND]"))
	}
}

// Rule 3: a precondition stop on a phase with an open follow-up does not offer
// split-off (it cannot help); it offers waiting instead.
func TestPreconditionStopWithOpenFollowupOffersNoSplitOff(t *testing.T) {
	followups := map[string]string{"phase-85-vendor-adapter-followup.md": dlFollowup}
	if !splitOffCannotHelp(dlReason, "phase-80-vendor-adapter.md", dlPhase80, dlReadmeWithFollowup(), followups) {
		t.Fatal("a precondition stop with an open follow-up should not offer split-off")
	}
	for name, c := range map[string]struct{ reason, readme string }{
		"no follow-up":       {dlReason, dlReadme},
		"not a precondition": {"The settlement API returns 500 on every call.", dlReadmeWithFollowup()},
	} {
		if splitOffCannotHelp(c.reason, "phase-80-vendor-adapter.md", dlPhase80, c.readme, followups) {
			t.Errorf("%s: split-off withheld", name)
		}
	}

	st := &StopPayload{Trigger: mdfence.StopTriggerCriterionImpossible, Reason: dlReason,
		Criteria: []string{"settlement reconciliation matches the ledger"}, NoSplitOff: true,
		Options: []mdfence.StopOption{{ID: mdfence.StopOptionSplitOff, Label: "x", Consequence: "y"}}}
	ids := (&mdfence.Stop{Options: stopOptions(st, GuardResult{})}).OptionIDs()
	if slices.Contains(ids, mdfence.StopOptionSplitOff) || !slices.Contains(ids, stopWaitOption.ID) {
		t.Errorf("options = %v; want no split-off and a wait option", ids)
	}
	st.NoSplitOff = false
	if ids := (&mdfence.Stop{Options: stopOptions(st, GuardResult{})}).OptionIDs(); !slices.Contains(ids, mdfence.StopOptionSplitOff) {
		t.Errorf("options = %v; want split-off offered", ids)
	}
}

// The answer path writes into the open follow-up and adds no phase file or row.
func TestAnswerSplitOffExtendsTheOpenFollowup(t *testing.T) {
	s, r, taskID, p1, docPath := splitService(t)
	dir := filepath.Dir(docPath)
	readme := strings.Replace(splitReadme, "\nCritical path", "| 3 | Payment callbacks (follow-up) | `phase-3-schema-followup.md` | 1 | /repo/p |\n\nCritical path", 1)
	mustWriteDoc(t, filepath.Join(dir, "README.md"), readme)
	followup := "# Phase 3 — Payment callbacks (follow-up)\nStatus: Pending\n**Depends on:** 1\n\n## In plain words\n\nearlier stop\n\n" +
		"## Acceptance Criteria\n\n- [ ] an earlier moved criterion\n\n## Completion Report\n"
	mustWriteDoc(t, filepath.Join(dir, "phase-3-schema-followup.md"), followup)
	blockWithCriterionStop(t, s, r, p1, ciStop)

	got, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: mdfence.StopOptionSplitOff}, answerAt(t))
	if err != nil {
		t.Fatal(err)
	}
	if want := "split-off: phase-3 (2 пункти)"; got.Answer != want {
		t.Errorf("answer = %q, want %q", got.Answer, want)
	}
	if readFileT(t, filepath.Join(dir, "README.md")) != readme {
		t.Error("README changed")
	}
	if _, err := os.Stat(filepath.Join(dir, "phase-4-schema-followup.md")); !os.IsNotExist(err) {
		t.Errorf("a new phase file was created: %v", err)
	}
	fu := readFileT(t, filepath.Join(dir, "phase-3-schema-followup.md"))
	if cc := wsingest.CountCriteria(fu); cc.Total != 3 {
		t.Errorf("follow-up has %d criteria, want 3:\n%s", cc.Total, fu)
	}
}
