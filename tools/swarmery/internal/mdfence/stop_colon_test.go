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
