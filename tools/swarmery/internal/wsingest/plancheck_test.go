package wsingest

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writePlanFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const checkReadme = "# Plan\n\n| # | Phase | Doc | Depends on |\n|---|---|---|---|\n" +
	"| 1 | One | `phase-1-one.md` | — |\n| 2 | Two | `phase-2-two.md` | 1 |\n"

const checkSpec = "# Spec\n\n- [ ] **SC-1** — one\n- [ ] **SC-2** — two\n"

// The 2026-11-28 shape: the table names a doc the planner never wrote, so the
// criterion only that doc would cover is uncovered.
func TestCheckPlan_MissingDocLeavesCriterionUncovered(t *testing.T) {
	dir := t.TempDir()
	writePlanFile(t, dir, "README.md", checkReadme)
	writePlanFile(t, dir, "spec.md", checkSpec)
	writePlanFile(t, dir, "phase-1-one.md", "# One\n\n**Covers:** SC-1, SC-9\n\n- [ ] a\n")
	writePlanFile(t, dir, "phase-3-stray.md", "# Stray\n")
	writePlanFile(t, dir, "manifest.json", "{not json")

	c := CheckPlan(dir)
	if c.OK() {
		t.Fatal("OK() = true, want false")
	}
	if !reflect.DeepEqual(c.MissingDocs, []string{"phase-2-two.md"}) {
		t.Errorf("MissingDocs = %v", c.MissingDocs)
	}
	if !reflect.DeepEqual(c.Uncovered, []string{"SC-2"}) {
		t.Errorf("Uncovered = %v", c.Uncovered)
	}
	if !reflect.DeepEqual(c.UnknownCovers, []string{"SC-9"}) {
		t.Errorf("UnknownCovers = %v", c.UnknownCovers)
	}
	if !reflect.DeepEqual(c.Untracked, []string{"phase-3-stray.md"}) {
		t.Errorf("Untracked = %v", c.Untracked)
	}
	if c.Manifest == "" {
		t.Error("Manifest = \"\", want the JSON error")
	}
}

func TestCheckPlan_CompletePlanPasses(t *testing.T) {
	dir := t.TempDir()
	writePlanFile(t, dir, "README.md", checkReadme)
	writePlanFile(t, dir, "spec.md", checkSpec)
	writePlanFile(t, dir, "phase-1-one.md", "# One\n\n**Covers:** SC-1\n**Effort:** high\n\n- [ ] a\n")
	writePlanFile(t, dir, "phase-2-two.md", "# Two\n\n**Covers:** SC-2\n**Effort:** high\n\n- [ ] b\n")
	writePlanFile(t, dir, "manifest.json", `{"phases":[]}`)

	c := CheckPlan(dir)
	if !c.OK() {
		t.Fatalf("OK() = false: %+v", c)
	}
	if c.Phases != 2 {
		t.Errorf("Phases = %d, want 2", c.Phases)
	}
}
