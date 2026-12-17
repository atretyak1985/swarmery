package main

// Phase 3 of sdd-repo-specs: `swarmery plan-check` on the requirement /
// decision / constitution fixtures. Fixtures are built into temp dirs here.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pcReqReadme = "# Plan\n\n" +
	"## Decisions\n\n" +
	"- **D-1** (cheap, decided) — Which format? → markdown\n\n" +
	"## Constitution check\n\n" +
	"- C-1 — дотримано\n\n" +
	"## Phases\n\n" +
	"| # | Phase | Doc | Depends on |\n|---|---|---|---|\n" +
	"| 1 | One | `phase-1-one.md` | — |\n| 2 | Two | `phase-2-two.md` | 1 |\n"

const pcReqResearch = "# Research\n\n## Decision D-1 — Format\n**Decision:** markdown\n**Rationale:** simple\n**Alternatives considered:** none\n"

const pcReqPhase1 = "# Phase 1 — One\n\n**Covers:** SC-1\n**Depends on decisions:** D-1\n**Effort:** high\n\n## Acceptance Criteria\n\n- [ ] a\n"
const pcReqPhase2 = "# Phase 2 — Two\n\n**Covers:** SC-2\n**Effort:** high\n\n## Acceptance Criteria\n\n- [ ] b\n"

const pcReqSpecOK = "# Spec\n\n## Requirements\n\n" +
	"- **FR-1** — the first requirement\n- **FR-2** — the second requirement\n\n" +
	"## Acceptance criteria\n\n" +
	"- [ ] **SC-1** — one (FR-1)\n- [ ] **SC-2** — two (FR-2)\n"

func pcReqFixture(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	readme, spec, p1, p2 := pcReqReadme, pcReqSpecOK, pcReqPhase1, pcReqPhase2
	switch name {
	case "fr-ok":
	case "fr-uncovered": // FR-2 declared, no criterion reaches it
		spec = strings.Replace(spec, "two (FR-2)", "two (FR-1)", 1)
	case "fr-unknown": // SC-2 names the undeclared FR-9
		spec = strings.Replace(spec, "two (FR-2)", "two (FR-2, FR-9)", 1)
	case "decision-unknown": // phase 2 depends on the undeclared D-14
		p2 = strings.Replace(p2, "**Effort:** high", "**Depends on decisions:** D-14\n**Effort:** high", 1)
	case "no-constitution-check":
		readme = strings.Replace(readme, "## Constitution check\n\n- C-1 — дотримано\n\n", "", 1)
	default:
		t.Fatalf("unknown fixture %q", name)
	}
	for file, body := range map[string]string{
		"README.md": readme, "spec.md": spec, "research.md": pcReqResearch,
		"phase-1-one.md": p1, "phase-2-two.md": p2,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// SC-5: each FAIL fixture exits 1 and names the offending id.
func TestPlanCheckCLIRequirements_FailFixturesExit1AndNameID_SC5(t *testing.T) {
	for fixture, id := range map[string]string{
		"fr-uncovered":     "FR-2",
		"fr-unknown":       "FR-9",
		"decision-unknown": "D-14",
	} {
		t.Run(fixture, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := cmdPlanCheck([]string{pcReqFixture(t, fixture)}, &out, &errOut)
			if code != 1 {
				t.Errorf("exit code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, out.String(), errOut.String())
			}
			if !strings.Contains(out.String(), id) {
				t.Errorf("output does not name %s:\n%s", id, out.String())
			}
		})
	}
}

// SC-6: plan-check warns about a README without `## Constitution check`.
func TestPlanCheckCLIRequirements_WarnsNoConstitutionCheck_SC6(t *testing.T) {
	var out, errOut bytes.Buffer
	cmdPlanCheck([]string{pcReqFixture(t, "no-constitution-check")}, &out, &errOut)
	if !strings.Contains(out.String(), "Constitution check") {
		t.Errorf("output does not warn about the missing Constitution check:\n%s", out.String())
	}
}
