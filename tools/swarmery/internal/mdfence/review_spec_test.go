package mdfence

import (
	"slices"
	"testing"
)

// `spec` is a known finding type (proportional quality gates, phase 4): the
// review says the phase doc itself is wrong. It parses like any other type and
// is part of the closed taxonomy, so nothing downstream flags it as unknown.
func TestFindingTypeSpecIsKnown(t *testing.T) {
	if !slices.Contains(FindingTypes, "spec") {
		t.Fatalf("FindingTypes = %v, want spec among them", FindingTypes)
	}
	doc := "## Review\n\n```yaml\nkind: review\nround: 1\nverdict: FAIL\nfindings:\n" +
		"  - id: R1-1\n    type: spec\n    criterion: \"the export is fast\"\n    evidence: \"no number makes it falsifiable\"\n```\n"
	rs, errs := ParseReviews(doc)
	if len(errs) != 0 || len(rs) != 1 || len(rs[0].Findings) != 1 {
		t.Fatalf("reviews = %+v, errors %+v; want one block with one finding", rs, errs)
	}
	if f := rs[0].Findings[0]; f.Type != "spec" || f.Criterion != "the export is fast" {
		t.Errorf("finding = %+v, want type spec with its criterion", f)
	}
}
