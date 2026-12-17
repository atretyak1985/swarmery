package wsingest

// Phase 3 of sdd-repo-specs: plan-check follows the FR-n → SC-n → phase chain,
// the D-n references of `**Depends on decisions:**` and the README's
// `## Constitution check` section. The fixtures live in this file (built into a
// temp dir) so each one reads as the plan a planner would have written.

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const reqFixtureReadme = "# Plan\n\n" +
	"## Decisions\n\n" +
	"- **D-1** (cheap, decided) — Which format? → markdown\n\n" +
	"## Constitution check\n\n" +
	"- C-1 — дотримано\n\n" +
	"## Phases\n\n" +
	"| # | Phase | Doc | Depends on |\n|---|---|---|---|\n" +
	"| 1 | One | `phase-1-one.md` | — |\n| 2 | Two | `phase-2-two.md` | 1 |\n"

const reqFixtureResearch = "# Research\n\n## Decision D-1 — Format\n**Decision:** markdown\n**Rationale:** simple\n**Alternatives considered:** none\n"

const reqFixturePhase1 = "# Phase 1 — One\n\n**Covers:** SC-1\n**Depends on decisions:** D-1\n**Effort:** high\n\n## Acceptance Criteria\n\n- [ ] a\n"
const reqFixturePhase2 = "# Phase 2 — Two\n\n**Covers:** SC-2\n**Effort:** high\n\n## Acceptance Criteria\n\n- [ ] b\n"

const reqFixtureSpecOK = "# Spec\n\n## Requirements\n\n" +
	"- **FR-1** — the first requirement\n- **FR-2** — the second requirement\n\n" +
	"## Acceptance criteria\n\n" +
	"- [ ] **SC-1** — one (FR-1)\n- [ ] **SC-2** — two (FR-2)\n"

// reqFixture writes the named fixture plan into a fresh temp dir and returns it.
//
//	fr-ok                 — every FR covered through an SC a phase covers; every D-n declared
//	fr-uncovered          — FR-2 is declared but no criterion (hence no phase) reaches it
//	fr-unknown            — SC-2 names FR-9, which spec.md never declares
//	decision-unknown      — phase 2 depends on D-14, which no decision list declares
//	no-constitution-check — fr-ok without the README's `## Constitution check`
func reqFixture(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	readme, spec, p1, p2 := reqFixtureReadme, reqFixtureSpecOK, reqFixturePhase1, reqFixturePhase2
	switch name {
	case "fr-ok":
	case "fr-uncovered":
		spec = "# Spec\n\n## Requirements\n\n" +
			"- **FR-1** — the first requirement\n- **FR-2** — the second requirement\n\n" +
			"## Acceptance criteria\n\n" +
			"- [ ] **SC-1** — one (FR-1)\n- [ ] **SC-2** — two (FR-1)\n"
	case "fr-unknown":
		spec = "# Spec\n\n## Requirements\n\n" +
			"- **FR-1** — the first requirement\n- **FR-2** — the second requirement\n\n" +
			"## Acceptance criteria\n\n" +
			"- [ ] **SC-1** — one (FR-1)\n- [ ] **SC-2** — two (FR-2, FR-9)\n"
	case "decision-unknown":
		p2 = "# Phase 2 — Two\n\n**Covers:** SC-2\n**Depends on decisions:** D-14\n**Effort:** high\n\n## Acceptance Criteria\n\n- [ ] b\n"
	case "no-constitution-check":
		readme = strings.Replace(readme, "## Constitution check\n\n- C-1 — дотримано\n\n", "", 1)
		if strings.Contains(readme, "Constitution check") {
			t.Fatal("fixture still carries a Constitution check section")
		}
	default:
		t.Fatalf("unknown fixture %q", name)
	}
	writePlanFile(t, dir, "README.md", readme)
	writePlanFile(t, dir, "spec.md", spec)
	writePlanFile(t, dir, "research.md", reqFixtureResearch)
	writePlanFile(t, dir, "phase-1-one.md", p1)
	writePlanFile(t, dir, "phase-2-two.md", p2)
	return dir
}

// SC-5: a plan whose every requirement is reached by a covered criterion and
// whose every decision reference is declared passes, with no new finding.
func TestCheckPlanRequirements_FrOK_SC5(t *testing.T) {
	c := CheckPlan(reqFixture(t, "fr-ok"))
	if !c.OK() {
		t.Fatalf("OK() = false on fr-ok: %+v", c)
	}
	if len(c.UncoveredRequirements) != 0 {
		t.Errorf("UncoveredRequirements = %v, want none", c.UncoveredRequirements)
	}
	if len(c.UnknownRequirements) != 0 {
		t.Errorf("UnknownRequirements = %v, want none", c.UnknownRequirements)
	}
	if len(c.UnknownDecisions) != 0 {
		t.Errorf("UnknownDecisions = %v, want none", c.UnknownDecisions)
	}
	if c.NoConstitutionCheck {
		t.Error("NoConstitutionCheck = true, but the README has the section")
	}
}

// SC-5: an FR-n no phase covers (no covered SC names it) blocks the plan.
func TestCheckPlanRequirements_FrUncovered_SC5(t *testing.T) {
	c := CheckPlan(reqFixture(t, "fr-uncovered"))
	if !reflect.DeepEqual(c.UncoveredRequirements, []string{"FR-2"}) {
		t.Errorf("UncoveredRequirements = %v, want [FR-2]", c.UncoveredRequirements)
	}
	if c.OK() {
		t.Error("OK() = true, want false for an uncovered requirement")
	}
}

// SC-5: an SC-n naming an FR-n spec.md does not declare blocks the plan.
func TestCheckPlanRequirements_FrUnknown_SC5(t *testing.T) {
	c := CheckPlan(reqFixture(t, "fr-unknown"))
	if !reflect.DeepEqual(c.UnknownRequirements, []string{"FR-9"}) {
		t.Errorf("UnknownRequirements = %v, want [FR-9]", c.UnknownRequirements)
	}
	if c.OK() {
		t.Error("OK() = true, want false for a criterion naming an undeclared requirement")
	}
}

// SC-5: `**Depends on decisions:**` naming an undeclared D-n blocks the plan.
func TestCheckPlanRequirements_DecisionUnknown_SC5(t *testing.T) {
	c := CheckPlan(reqFixture(t, "decision-unknown"))
	if !reflect.DeepEqual(c.UnknownDecisions, []string{"D-14"}) {
		t.Errorf("UnknownDecisions = %v, want [D-14]", c.UnknownDecisions)
	}
	if c.OK() {
		t.Error("OK() = true, want false for a dependency on an undeclared decision")
	}
}

// SC-5 (compatibility): a plan whose spec.md declares no FR-n — every plan
// written before the format — gets no new finding and keeps passing.
func TestCheckPlanRequirements_LegacyPlanWithoutFRUnchanged_SC5(t *testing.T) {
	dir := t.TempDir()
	writePlanFile(t, dir, "README.md", checkReadme)
	writePlanFile(t, dir, "spec.md", checkSpec)
	writePlanFile(t, dir, "phase-1-one.md", "# One\n\n**Covers:** SC-1\n**Effort:** high\n\n- [ ] a\n")
	writePlanFile(t, dir, "phase-2-two.md", "# Two\n\n**Covers:** SC-2\n**Effort:** high\n\n- [ ] b\n")

	c := CheckPlan(dir)
	if !c.OK() {
		t.Fatalf("OK() = false on a legacy plan: %+v", c)
	}
	if len(c.UncoveredRequirements) != 0 || len(c.UnknownRequirements) != 0 || len(c.UnknownDecisions) != 0 {
		t.Errorf("legacy plan got requirement/decision findings: uncovered=%v unknown=%v decisions=%v",
			c.UncoveredRequirements, c.UnknownRequirements, c.UnknownDecisions)
	}
	if c.NoConstitutionCheck {
		t.Error("NoConstitutionCheck = true on a plan without any FR-n — a new finding on a legacy plan")
	}
}

// SC-6: a README without `## Constitution check` is flagged.
func TestCheckPlanRequirements_NoConstitutionCheck_SC6(t *testing.T) {
	c := CheckPlan(reqFixture(t, "no-constitution-check"))
	if !c.NoConstitutionCheck {
		t.Errorf("NoConstitutionCheck = false, want true: %+v", c)
	}
}

// repoRoot is the repository root, four levels above this package
// (tools/swarmery/internal/wsingest).
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", "..", "..", ".."))
}

// SC-6: specs/constitution.md exists and carries at least six `### C-` articles.
func TestCheckPlanRequirements_ConstitutionFileHasArticles_SC6(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "specs", "constitution.md"))
	if err != nil {
		t.Fatalf("specs/constitution.md: %v", err)
	}
	n := len(regexp.MustCompile(`(?m)^### C-`).FindAllIndex(b, -1))
	if n < 6 {
		t.Errorf("specs/constitution.md has %d `### C-` headings, want at least 6", n)
	}
}

// SC-6: CLAUDE.md imports the constitution on exactly one `@specs/constitution.md` line.
func TestCheckPlanRequirements_ClaudeMDImportsConstitution_SC6(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "CLAUDE.md"))
	if err != nil {
		t.Fatalf("CLAUDE.md: %v", err)
	}
	n := len(regexp.MustCompile(`(?m)^@specs/constitution\.md$`).FindAllIndex(b, -1))
	if n != 1 {
		t.Errorf("CLAUDE.md has %d `@specs/constitution.md` lines, want 1", n)
	}
}
