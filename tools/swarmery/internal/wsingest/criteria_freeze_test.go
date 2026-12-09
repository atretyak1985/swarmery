package wsingest

import (
	"reflect"
	"testing"
)

// freezeDoc builds a phase doc whose `## Acceptance Criteria` section holds
// criteria, framed by sections an executor legitimately edits.
func freezeDoc(goal, criteria, report string) string {
	return "# Phase 3 — Frozen\nStatus: Pending\n\n## Goal\n\n" + goal + "\n\n" +
		"## Acceptance Criteria\n\n" + criteria + "\n\n" +
		"## Notes\n\n- [ ] a note checkbox outside the criteria\n\n" +
		"## Completion Report\n" + report
}

func assertEdits(t *testing.T, got, want []CriterionEdit) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("edits = %+v, want %+v", got, want)
	}
}

// A reworded criterion gets its lent label back and keeps the tick the executor
// gave it.
func TestFreezeCriteriaRestoresARewordedLabelAndKeepsItsTick(t *testing.T) {
	lent := freezeDoc("do it", "- [ ] alpha holds\n- [ ] beta passes with `go test`", "")
	returned := freezeDoc("do it", "- [x] alpha holds\n- [x] beta passes on a good day", "shipped")
	want := freezeDoc("do it", "- [x] alpha holds\n- [x] beta passes with `go test`", "shipped")

	out, edits := FreezeCriteria(lent, returned)
	if out != want {
		t.Fatalf("out =\n%s\nwant\n%s", out, want)
	}
	assertEdits(t, edits, []CriterionEdit{{Kind: CriterionReworded, Before: "beta passes with `go test`", After: "beta passes on a good day"}})
}

// A class marker is part of the label: an executor that marks its own criterion
// [MANUAL] to step around it has reworded it.
func TestFreezeCriteriaTreatsAClassMarkerAsPartOfTheLabel(t *testing.T) {
	lent := freezeDoc("g", "- [ ] alpha\n- [ ] beta", "")
	returned := freezeDoc("g", "- [x] alpha\n- [ ] [MANUAL] beta", "")
	want := freezeDoc("g", "- [x] alpha\n- [ ] beta", "")

	out, edits := FreezeCriteria(lent, returned)
	if out != want {
		t.Fatalf("out =\n%s\nwant\n%s", out, want)
	}
	assertEdits(t, edits, []CriterionEdit{{Kind: CriterionReworded, Before: "beta", After: "[MANUAL] beta"}})
}

// A criterion the executor added stays, unticked, and is flagged.
func TestFreezeCriteriaKeepsAnAddedCriterionUntickedAndFlagsIt(t *testing.T) {
	lent := freezeDoc("g", "- [ ] alpha\n- [ ] beta", "")
	returned := freezeDoc("g", "- [x] alpha\n- [x] beta\n- [x] gamma I invented", "")
	want := freezeDoc("g", "- [x] alpha\n- [x] beta\n- [ ] gamma I invented", "")

	out, edits := FreezeCriteria(lent, returned)
	if out != want {
		t.Fatalf("out =\n%s\nwant\n%s", out, want)
	}
	assertEdits(t, edits, []CriterionEdit{{Kind: CriterionAdded, After: "gamma I invented"}})
}

// A criterion the executor deleted comes back, unticked, where it was.
func TestFreezeCriteriaRestoresADeletedCriterionUnticked(t *testing.T) {
	lent := freezeDoc("g", "- [ ] alpha\n- [ ] beta\n- [ ] [LAND] merge it", "")
	returned := freezeDoc("g", "- [x] alpha\n- [ ] [LAND] merge it", "")
	want := freezeDoc("g", "- [x] alpha\n- [ ] beta\n- [ ] [LAND] merge it", "")

	out, edits := FreezeCriteria(lent, returned)
	if out != want {
		t.Fatalf("out =\n%s\nwant\n%s", out, want)
	}
	assertEdits(t, edits, []CriterionEdit{{Kind: CriterionDeleted, Before: "beta"}})
}

// A pure reorder — and whitespace the normalization collapses — is not an edit:
// the returned doc comes back byte for byte.
func TestFreezeCriteriaIgnoresAReorder(t *testing.T) {
	lent := freezeDoc("g", "- [ ] alpha holds\n- [ ] beta\n- [ ] [LAND] merge", "")
	returned := freezeDoc("g", "- [ ] [LAND] merge\n- [x] beta\n- [x]   alpha   holds ", "")

	out, edits := FreezeCriteria(lent, returned)
	if out != returned {
		t.Fatalf("a reorder was rewritten:\n%s\nwant\n%s", out, returned)
	}
	assertEdits(t, edits, nil)
}

// Everything outside `## Acceptance Criteria` is the executor's: the goal text,
// the status line, a checkbox in another section and the Completion Report all
// come back exactly as returned.
func TestFreezeCriteriaLeavesOtherSectionsAlone(t *testing.T) {
	lent := freezeDoc("the original goal", "- [ ] alpha\n- [ ] beta", "")
	returned := "# Phase 3 — Frozen\nStatus: Done\n\n## Goal\n\nthe goal, as the executor rewrote it\n\n" +
		"## Acceptance Criteria\n\n- [x] alpha\n- [x] beta\n\n" +
		"## Notes\n\n- [x] a note checkbox the executor reworded\n- [ ] and one it added\n\n" +
		"```\n- [ ] a fenced example\n```\n\n" +
		"## Completion Report\nshipped everything"

	out, edits := FreezeCriteria(lent, returned)
	if out != returned {
		t.Fatalf("a section outside the criteria was rewritten:\n%s\nwant\n%s", out, returned)
	}
	assertEdits(t, edits, nil)
}

// A lent doc without the section has nothing to freeze.
func TestFreezeCriteriaWithoutTheSectionIsANoop(t *testing.T) {
	lent := "# P\n\n- [ ] alpha\n"
	returned := "# P\n\n- [x] alpha, reworded\n"
	out, edits := FreezeCriteria(lent, returned)
	if out != returned || len(edits) != 0 {
		t.Fatalf("FreezeCriteria = (%q, %+v), want the returned doc untouched", out, edits)
	}
}

// A returned doc that dropped the whole section gets it back, criteria
// unticked, before the Completion Report.
func TestFreezeCriteriaRestoresADeletedSection(t *testing.T) {
	lent := freezeDoc("g", "- [ ] alpha\n- [ ] beta", "")
	returned := "# Phase 3 — Frozen\nStatus: Pending\n\n## Goal\n\ng\n\n" +
		"## Notes\n\n- [ ] a note checkbox outside the criteria\n\n" +
		"## Completion Report\nshipped"

	out, edits := FreezeCriteria(lent, returned)
	got := ListCriteria(Section(out, "Acceptance Criteria"))
	if len(got) != 2 || got[0].Label != "alpha" || got[1].Label != "beta" || got[0].Done || got[1].Done {
		t.Fatalf("restored section = %+v, want alpha and beta unticked:\n%s", got, out)
	}
	if Section(out, "Completion Report") != "shipped" {
		t.Fatalf("the Completion Report did not survive the restore:\n%s", out)
	}
	assertEdits(t, edits, []CriterionEdit{{Kind: CriterionDeleted, Before: "alpha"}, {Kind: CriterionDeleted, Before: "beta"}})
}

// SameCriteria compares two docs' criteria labels, ignoring ticks.
func TestSameCriteria(t *testing.T) {
	a := freezeDoc("g", "- [ ] alpha\n- [ ] beta", "")
	if !SameCriteria(a, freezeDoc("other goal", "- [x] alpha\n- [x]  beta", "report")) {
		t.Error("ticks, whitespace and other sections changed the answer")
	}
	if SameCriteria(a, freezeDoc("g", "- [ ] alpha\n- [ ] beta, revised", "")) {
		t.Error("a revised label reads as the same criteria")
	}
}
