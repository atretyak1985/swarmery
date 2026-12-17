package mdfence

import (
	"errors"
	"reflect"
	"testing"
)

// phase74Stop is the stop block bloomblum phase 74 wrote on 2026-12-12: a
// criterion copied verbatim carries ": " twice, which plain yaml reads as a
// nested mapping and rejects.
const phase74Stop = "PHASE BLOCKED: criterion-impossible\n\n```yaml\nkind: stop\n" +
	"trigger: criterion-impossible\n" +
	"reason: the design screens are only reachable in the operator's Figma session\n" +
	"criteria:\n" +
	"  - UI відповідає екранам дизайну v3 (ревізія 09.12): C6, F2, R10 (…): компоненти збігаються\n" +
	"options:\n" +
	"  - id: wait-for-figma\n    label: Wait for Figma access\n    consequence: the phase stays blocked\n" +
	"  - id: drop-check\n    label: Drop the design check\n    consequence: the criterion is removed\n" +
	"```\n"

func TestParseStopColonInCriterion(t *testing.T) {
	st, err := ParseStop(phase74Stop)
	if err != nil {
		t.Fatalf("ParseStop(phase-74) = %v, want the block read", err)
	}
	if st.Trigger != StopTriggerCriterionImpossible {
		t.Errorf("trigger = %q", st.Trigger)
	}
	if st.Reason != "the design screens are only reachable in the operator's Figma session" {
		t.Errorf("reason = %q", st.Reason)
	}
	want := []string{"UI відповідає екранам дизайну v3 (ревізія 09.12): C6, F2, R10 (…): компоненти збігаються"}
	if !reflect.DeepEqual(st.Criteria, want) {
		t.Errorf("criteria = %q, want %q", st.Criteria, want)
	}
	if got := st.OptionIDs(); !reflect.DeepEqual(got, []string{"wait-for-figma", "drop-check"}) {
		t.Errorf("options = %q", got)
	}
	if len(st.Flags) != 0 {
		t.Errorf("flags = %q, want none", st.Flags)
	}
}

func TestParseStopColonInPathAndQuotes(t *testing.T) {
	st, err := ParseStop("```yaml\nkind: stop\ntrigger: protected-path\nreason: r\n" +
		"paths:\n  - docs/a: b.md\n" +
		"criteria:\n  - already \"quoted\": ok \\ fine: yes\n" +
		"options:\n  - id: a\n  - id: b\n```\n")
	if err != nil {
		t.Fatalf("ParseStop = %v", err)
	}
	// "docs/a: b.md" is not a literal repo path (space), so it is dropped and
	// flagged — but the block itself reads.
	if len(st.OptionIDs()) != 2 {
		t.Errorf("options = %q", st.OptionIDs())
	}
}

func TestParseStopStructuralErrorStillUnparsable(t *testing.T) {
	// The criteria item is fine once quoted, but the options list is broken:
	// re-quoting list items must not paper over that.
	st, err := ParseStop("```yaml\nkind: stop\ntrigger: criterion-impossible\nreason: r\n" +
		"criteria:\n  - a: b: c\n" +
		"options: [\n```\n")
	var perr *ParseError
	if st != nil || !errors.As(err, &perr) || perr.Kind != ErrUnparsable {
		t.Fatalf("ParseStop = %+v, %v; want unparsable", st, err)
	}
}

// stagedWizardStop is a stop block whose option label quotes a marker with ": "
// in it and whose criterion carries ": " too: neither is a plain yaml scalar.
const stagedWizardStop = "```yaml\nkind: stop\n" +
	"trigger: criterion-impossible\n" +
	"reason: Fixing finding R1-1 would break the tests-only first commit, whose helpers expect awaiting_review.\n" +
	"criteria:\n" +
	"  - \"OnSessionTurns: STAGE SAVED closes spec/plan, PLAN SAVED closes phases\"\n" +
	"options:\n" +
	"  - id: allow-edit-first-commit-tests\n" +
	"    label: Add a TDD allow row, so they close spec/plan with \"STAGE SAVED: <stage> <dir>\"\n" +
	"    consequence: The next run changes those helpers; PLAN SAVED on spec/plan fails.\n" +
	"  - id: accept-plan-saved-any-stage\n" +
	"    label: Accept the current behaviour (PLAN SAVED closes whichever stage is running; STAGE SAVED must name it)\n" +
	"    consequence: No code change; the next review checks against the amended doc.\n" +
	"```\n\nPHASE BLOCKED: criterion-impossible\n"

func TestParseStopColonInOptionLabel(t *testing.T) {
	st, err := ParseStop(stagedWizardStop)
	if err != nil {
		t.Fatalf("ParseStop = %v, want the block read", err)
	}
	if got := st.OptionIDs(); !reflect.DeepEqual(got, []string{"allow-edit-first-commit-tests", "accept-plan-saved-any-stage"}) {
		t.Fatalf("options = %q", got)
	}
	if want := `Add a TDD allow row, so they close spec/plan with "STAGE SAVED: <stage> <dir>"`; st.Options[0].Label != want {
		t.Errorf("label = %q, want %q", st.Options[0].Label, want)
	}
	if len(st.Criteria) != 1 || len(st.Flags) != 0 {
		t.Errorf("criteria = %q, flags = %q", st.Criteria, st.Flags)
	}
}

func TestRequoteStopTextLeavesQuotedAndBlockScalars(t *testing.T) {
	in := "reason: \"a: b\"\noptions:\n  - id: x\n    label: |\n      two\n    consequence: 'c: d'\n"
	if out, changed := requoteStopText(in); changed || out != in {
		t.Fatalf("requoteStopText changed %q into %q", in, out)
	}
}
