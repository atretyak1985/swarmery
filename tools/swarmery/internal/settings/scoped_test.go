package settings_test

// Project and phase scope are catalogued from the files that define them —
// plugins/core/requirements.json `projectConfig` and the header-rows table of
// plugins/core/skills/workspace-plans/resources/plan-format.md — never copied
// by hand, so these tests read the committed files and check that what the
// registry builds from them follows when they grow.

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

const (
	requirementsPath = "../../../../plugins/core/requirements.json"
	planFormatPath   = "../../../../plugins/core/skills/workspace-plans/resources/plan-format.md"
)

func readFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return b
}

func findSpec(specs []settings.Spec, env string) (settings.Spec, bool) {
	for _, s := range specs {
		if s.Env == env {
			return s, true
		}
	}
	return settings.Spec{}, false
}

func TestScoped_ProjectSpecsFromRequirements(t *testing.T) {
	specs := settings.ProjectSpecs(readFile(t, requirementsPath))
	s, ok := findSpec(specs, "tdd")
	if !ok {
		t.Fatalf("ProjectSpecs: no `tdd` key in %v", specs)
	}
	if s.Scope != settings.ScopeProject {
		t.Errorf("tdd: Scope = %q, want %q", s.Scope, settings.ScopeProject)
	}
	if s.Editable {
		t.Error("tdd: project keys are read-only in the registry (edited in Project settings)")
	}
	if s.Link == "" {
		t.Error("tdd: no Link to where it is edited")
	}
	if s.Description == "" {
		t.Error("tdd: empty Description (from the requirement's title/why)")
	}
	for _, p := range specs {
		if p.Scope != settings.ScopeProject || p.Editable || p.Link == "" {
			t.Errorf("%s: want Scope project, read-only, with a Link; got %+v", p.Env, p)
		}
	}
}

func TestScoped_ProjectSpecsFollowTheFile(t *testing.T) {
	raw := readFile(t, requirementsPath)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode %s: %v", requirementsPath, err)
	}
	pc, _ := doc["projectConfig"].([]any)
	before := len(settings.ProjectSpecs(raw))
	if before != len(pc) {
		t.Fatalf("ProjectSpecs = %d specs for %d projectConfig entries", before, len(pc))
	}
	doc["projectConfig"] = append(pc, map[string]any{
		"key":    "fixtureKey",
		"title":  "Fixture key",
		"why":    "Added by the test to prove the registry follows the file.",
		"schema": map[string]any{"type": "string", "default": "x"},
	})
	grown, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	after := settings.ProjectSpecs(grown)
	if len(after) != before+1 {
		t.Fatalf("an extra projectConfig entry gave %d specs, want %d", len(after), before+1)
	}
	s, ok := findSpec(after, "fixtureKey")
	if !ok {
		t.Fatal("the extra entry is not in ProjectSpecs")
	}
	if s.Default != "x" {
		t.Errorf("fixtureKey: Default = %q, want the schema default %q", s.Default, "x")
	}
	if settings.ProjectSpecs([]byte("{not json")) != nil {
		t.Error("malformed requirements.json must yield no specs")
	}
}

func TestScoped_PhaseSpecsFromPlanFormat(t *testing.T) {
	specs := settings.PhaseSpecs(readFile(t, planFormatPath))
	s, ok := findSpec(specs, "**TDD:**")
	if !ok {
		t.Fatalf("PhaseSpecs: no **TDD:** row in %v", specs)
	}
	if s.Scope != settings.ScopePhase || s.Editable || s.Link == "" {
		t.Errorf("**TDD:**: want Scope phase, read-only, with a Link; got %+v", s)
	}
	if !slices.Contains(s.Enum, "on") {
		t.Errorf("**TDD:**: Enum = %v, want it to list `on`", s.Enum)
	}
	if s.Default != "off" {
		t.Errorf("**TDD:**: Default = %q, want %q (a missing value means off)", s.Default, "off")
	}
	for _, row := range []string{"**Verify:**", "**Review:**", "**Effort:**"} {
		if _, ok := findSpec(specs, row); !ok {
			t.Errorf("PhaseSpecs: no %s row", row)
		}
	}
}

func TestScoped_PhaseSpecsFollowTheTable(t *testing.T) {
	md := `# x

| Row | Values | Meaning | Default |
|---|---|---|---|
| ` + "`**Verify:**`" + ` | ` + "`off` \\| `normal`" + ` | Grades the run. A missing value means ` + "`off`" + `. | L: normal. |
`
	one := settings.PhaseSpecs([]byte(md))
	if len(one) != 1 {
		t.Fatalf("one-row table gave %d specs: %v", len(one), one)
	}
	md += "| `**Quality:**` | `light` \\| `full` | How hard the gates are. | Omit. |\n"
	two := settings.PhaseSpecs([]byte(md))
	if len(two) != 2 {
		t.Fatalf("an extra header row gave %d specs, want 2", len(two))
	}
	q, ok := findSpec(two, "**Quality:**")
	if !ok || !slices.Equal(q.Enum, []string{"light", "full"}) {
		t.Errorf("**Quality:** = %+v, %v; want Enum [light full]", q, ok)
	}
	if len(settings.PhaseSpecs([]byte("# no table here\n"))) != 0 {
		t.Error("a document without the header-rows table must yield no specs")
	}
}
