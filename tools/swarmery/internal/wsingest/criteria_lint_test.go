package wsingest

import (
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
)

func vagueDoc(criteria string) string {
	return "# Phase 2 — Export\n\n## Goal\n\nx\n\n## Out of scope\n\n- the importer\n\n## Acceptance Criteria\n\n" +
		criteria + "\n\n## Completion Report\n"
}

// Case 1: a vague word with no code span and no digit is linted, English and
// Ukrainian alike, one lint per criterion, quoting it.
func TestLintCriteriaVague_VagueWithoutCheck(t *testing.T) {
	got := LintCriteriaVague(vagueDoc("- [ ] the export works correctly\n- [ ] експорт працює коректно\n- [ ] Retries are Robust"))
	if len(got) != 3 {
		t.Fatalf("want 3 lints, got %d: %+v", len(got), got)
	}
	for _, l := range got {
		if l.Code != LintCriterionVague {
			t.Errorf("code = %q, want %q", l.Code, LintCriterionVague)
		}
	}
	if !strings.Contains(got[0].Message, "the export works correctly") {
		t.Errorf("message does not quote the criterion: %q", got[0].Message)
	}
	if !strings.Contains(got[1].Message, "експорт працює коректно") {
		t.Errorf("message does not quote the uk criterion: %q", got[1].Message)
	}
}

// Case 2: a vague word next to a named check — a code span or a digit — is fine.
func TestLintCriteriaVague_NamedCheckIsFine(t *testing.T) {
	got := LintCriteriaVague(vagueDoc("- [ ] the export works: `go test ./internal/export/...` passes\n" +
		"- [ ] the export is fast: under 200 ms for 10k rows"))
	if len(got) != 0 {
		t.Fatalf("want no lints, got %+v", got)
	}
}

// Whole-word only: "networks" and "cleanup" do not contain "works" / "clean".
func TestLintCriteriaVague_WholeWordOnly(t *testing.T) {
	got := LintCriteriaVague(vagueDoc("- [ ] the networks table gets a cleanup job\n- [ ] доброчинний рядок"))
	if len(got) != 0 {
		t.Fatalf("want no lints, got %+v", got)
	}
}

// Case 3: [LAND] / [MANUAL] criteria are the operator's and are not linted.
func TestLintCriteriaVague_MarkedCriterionSkipped(t *testing.T) {
	got := LintCriteriaVague(vagueDoc("- [ ] [LAND] the PR merges properly\n- [ ] [MANUAL] the page looks good"))
	if len(got) != 0 {
		t.Fatalf("want no lints, got %+v", got)
	}
}

// Case 4: a criterion inside a fenced block is an illustration, not a criterion.
func TestLintCriteriaVague_FencedSkipped(t *testing.T) {
	got := LintCriteriaVague(vagueDoc("```markdown\n- [ ] everything works properly\n```"))
	if len(got) != 0 {
		t.Fatalf("want no lints, got %+v", got)
	}
}

// Case 5: a phase doc with no `## Out of scope` section is linted at standard.
func TestLintOutOfScope_MissingAtStandard(t *testing.T) {
	doc := "# Phase 2 — Export\n\n## Goal\n\nx\n\n## Acceptance Criteria\n\n- [ ] `make test` passes\n\n## Completion Report\n"
	if got := lintCodes(LintOutOfScope(doc)); len(got) != 1 || got[0] != LintOutOfScopeMissing {
		t.Fatalf("LintOutOfScope = %v, want [%s]", got, LintOutOfScopeMissing)
	}
	if got := lintCodes(LintPlanQuality(doc, quality.Standard)); len(got) != 1 || got[0] != LintOutOfScopeMissing {
		t.Fatalf("LintPlanQuality(standard) = %v, want [%s]", got, LintOutOfScopeMissing)
	}
	if got := LintOutOfScope(vagueDoc("- [ ] `make test` passes")); len(got) != 0 {
		t.Fatalf("doc with the section linted: %+v", got)
	}
}

// Case 6: at quality off neither lint fires; strict lints like standard.
func TestLintPlanQuality_OffIsSilent(t *testing.T) {
	doc := "# Phase 2 — Export\n\n## Goal\n\nx\n\n## Acceptance Criteria\n\n- [ ] it works correctly\n\n## Completion Report\n"
	if got := LintPlanQuality(doc, quality.Off); len(got) != 0 {
		t.Fatalf("LintPlanQuality(off) = %+v, want none", got)
	}
	got := lintCodes(LintPlanQuality(doc, quality.Strict))
	if len(got) != 2 || got[0] != LintCriterionVague || got[1] != LintOutOfScopeMissing {
		t.Fatalf("LintPlanQuality(strict) = %v, want [%s %s]", got, LintCriterionVague, LintOutOfScopeMissing)
	}
}

// A doc whose Completion Report is filled is history: not linted.
func TestLintPlanQuality_HistorySkipped(t *testing.T) {
	doc := "# Phase 2\n\n## Acceptance Criteria\n\n- [ ] it works correctly\n\n## Completion Report\n\nShipped.\n"
	if got := LintPlanQuality(doc, quality.Strict); len(got) != 0 {
		t.Fatalf("history doc linted: %+v", got)
	}
}
