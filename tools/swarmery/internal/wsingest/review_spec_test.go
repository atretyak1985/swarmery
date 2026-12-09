package wsingest

import (
	"strings"
	"testing"
)

// A `type: spec` finding (proportional quality gates, phase 4) is a known type:
// stored in review_findings.type as spec, with no "type: spec" flag pushed into
// its note the way an unknown type is.
func TestReviewBlocksSpecTypeStored(t *testing.T) {
	db := carryFixture(t)
	body := "# Phase 1 — X\nStatus: In progress\n\n## Review\n\n```yaml\nkind: review\nround: 1\nverdict: FAIL\n" +
		"findings:\n  - id: R1-1\n    type: spec\n    criterion: \"the export is fast\"\n    evidence: \"no number makes it falsifiable\"\n" +
		"    note: \"the operator revises the doc\"\n```\n\n## Completion Report\n"
	planDir, doc := reviewPlan(t, body)
	scanReviewPlan(t, db, planDir)
	fs := readFindings(t, db, doc)
	f, ok := fs["1/R1-1"]
	if !ok {
		t.Fatalf("findings = %v, want 1/R1-1", keys(fs))
	}
	if f.typ != "spec" {
		t.Errorf("type = %q, want spec", f.typ)
	}
	if strings.Contains(f.note, "type: spec") || f.note != "the operator revises the doc" {
		t.Errorf("note = %q, want the finding's own note, unflagged", f.note)
	}
}
