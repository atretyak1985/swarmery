package wsingest

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// SC-5: the FR parsers.
func TestParseSpecRequirements_SC5(t *testing.T) {
	spec := "## Requirements\n\n- **FR-1** — a\n* **fr-2** — b\n- **FR-1** — dup\n```\n- **FR-7** — fenced\n```\n- [ ] **SC-1** — c (FR-1)\n"
	if got := ParseSpecRequirements(spec); !reflect.DeepEqual(got, []string{"FR-1", "FR-2"}) {
		t.Errorf("ParseSpecRequirements = %v, want [FR-1 FR-2]", got)
	}
	if got := ParseSpecRequirements("- [ ] **SC-1** — no requirements\n"); got != nil {
		t.Errorf("ParseSpecRequirements on a legacy spec = %v, want nil", got)
	}
}

func TestParseCriterionRequirements_SC5(t *testing.T) {
	for in, want := range map[string][]string{
		"one (FR-1)":                          {"FR-1"},
		"two (FR-2, FR-9, FR-2)":              {"FR-2", "FR-9"},
		"keeps (FR-1) prose then (FR-3)":      {"FR-3"},
		"last group is prose (FR-1) (see x)":  {"FR-1"},
		"no tail (see the README)":            nil,
		"mixed group is not a tail (FR-1, x)": nil,
	} {
		if got := ParseCriterionRequirements(in); !reflect.DeepEqual(got, want) {
			t.Errorf("ParseCriterionRequirements(%q) = %v, want %v", in, got, want)
		}
	}
}

// SC-6: with an explicit constitution path, a legacy plan without the section
// is flagged; the checklist warnings are reported and stay non-blocking.
func TestCheckPlanWith_ConstitutionAndChecklist_SC6(t *testing.T) {
	dir := t.TempDir()
	writePlanFile(t, dir, "README.md", checkReadme)
	writePlanFile(t, dir, "spec.md", checkSpec)
	writePlanFile(t, dir, "phase-1-one.md", "# One\n\n**Covers:** SC-1\n**Effort:** high\n\n- [ ] a\n")
	writePlanFile(t, dir, "phase-2-two.md", "# Two\n\n**Covers:** SC-2\n**Effort:** high\n\n- [ ] b\n")
	con := filepath.Join(t.TempDir(), "constitution.md")
	if err := os.WriteFile(con, []byte("### C-1 — x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c := CheckPlanWith(dir, PlanCheckOptions{ConstitutionPath: con}); !c.NoConstitutionCheck || !c.OK() {
		t.Errorf("with a constitution: NoConstitutionCheck=%v OK=%v, want true/true", c.NoConstitutionCheck, c.OK())
	}
	if c := CheckPlanWith(dir, PlanCheckOptions{ConstitutionPath: con + ".missing"}); c.NoConstitutionCheck {
		t.Error("NoConstitutionCheck = true with no constitution and no FR-n")
	}

	fr := reqFixture(t, "fr-ok")
	if c := CheckPlan(fr); !c.NoChecklist || !c.OK() {
		t.Errorf("no checklist: NoChecklist=%v OK=%v, want true/true", c.NoChecklist, c.OK())
	}
	if err := os.Mkdir(filepath.Join(fr, "checklists"), 0o755); err != nil {
		t.Fatal(err)
	}
	writePlanFile(t, fr, "checklists/requirements.md", "- [x] done\n- [ ] every FR testable\n")
	c := CheckPlan(fr)
	if c.NoChecklist || !reflect.DeepEqual(c.ChecklistOpen, []string{"every FR testable"}) || !c.OK() {
		t.Errorf("checklist: NoChecklist=%v ChecklistOpen=%v OK=%v", c.NoChecklist, c.ChecklistOpen, c.OK())
	}
}
