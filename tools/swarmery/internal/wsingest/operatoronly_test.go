package wsingest

import (
	"reflect"
	"testing"
)

func TestIsOperatorCriterion(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"[MANUAL] check prod", true},
		{"[LAND] phase PR merged into main", true},
		{"screenshots of the account page attached", true},
		{"скріншот сторінки кошика", true},
		{"go test ./... passes", false},
	} {
		if got := IsOperatorCriterion(tc.text); got != tc.want {
			t.Errorf("IsOperatorCriterion(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestOperatorOnlyOpen(t *testing.T) {
	doc := "# Phase 82\n\n## Acceptance Criteria\n\n- [x] code shipped\n" +
		"- [ ] screenshots of the browse page on desktop and mobile\n- [ ] [LAND] phase PR merged into main\n"
	open, ok := OperatorOnlyOpen(doc)
	if !ok {
		t.Fatalf("OperatorOnlyOpen = %v, false; want operator-only", open)
	}
	want := []string{"screenshots of the browse page on desktop and mobile", "[LAND] phase PR merged into main"}
	if !reflect.DeepEqual(open, want) {
		t.Errorf("open = %q, want %q", open, want)
	}

	// One agent-doable criterion: not operator-only.
	if open, ok := OperatorOnlyOpen(doc + "- [ ] go vet ./... clean\n"); ok {
		t.Errorf("with agent work: OperatorOnlyOpen = %q, true; want false", open)
	}
	// Nothing open: done, not operator-only.
	if _, ok := OperatorOnlyOpen("- [x] a\n- [x] b\n"); ok {
		t.Error("a phase with nothing open is done, not operator-only")
	}
	// Only [LAND] open: the run's landing flow, not operator-only either.
	if _, ok := OperatorOnlyOpen("- [x] a\n- [ ] [LAND] merged\n"); ok {
		t.Error("[LAND]-only is a landing step, not operator-only")
	}
}
