package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The plan-authoring lints ride the forecast-lint channel (SC-14): GET
// /api/epics returns criterion_operator_unmarked for an operator-worded open
// criterion with no marker, and guard_protects_own_files for a guard that
// protects a file the phase names as its own work. Phase 2's plain doc carries
// neither. Advisory — neither lint reaches the completion blockers.
func TestListEpicsPlanAuthoringLints(t *testing.T) {
	srv, _, _, planDir := epicFixture(t)
	doc := "# Phase 1 — Schema\n\n" +
		"## Files to Create / Files to Modify\n\n- Modify `internal/store/migrations/0130_x.sql`.\n\n" +
		"## Acceptance criteria\n- [x] a\n- [ ] Configure the API key for the exporter\n- [ ] [LAND] PR merged\n\n" +
		"## Guard\n\n```yaml\nkind: guard\nprotected_paths:\n  - \"internal/store/migrations/*\"\nstop_if:\n  - protected path\n```\n"
	if err := os.WriteFile(filepath.Join(planDir, "phase-1-schema.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	var epics []epicDTO
	getJSON(t, srv.URL+"/api/epics", &epics)
	if len(epics) != 1 || len(epics[0].Phases) < 2 {
		t.Fatalf("epics = %+v, want one epic with two phases", epics)
	}
	p1, p2 := epics[0].Phases[0], epics[0].Phases[1]

	got := map[string]string{}
	for _, l := range p1.ForecastLints {
		got[l.Code] = l.Message
	}
	if m, ok := got[wsingest.LintCriterionOperatorUnmarked]; !ok || !strings.Contains(m, "Configure the API key") {
		t.Errorf("phase 1 lints = %+v, want %s quoting the criterion", p1.ForecastLints, wsingest.LintCriterionOperatorUnmarked)
	}
	if m, ok := got[wsingest.LintGuardProtectsOwnFiles]; !ok || !strings.Contains(m, "`internal/store/migrations/0130_x.sql`") {
		t.Errorf("phase 1 lints = %+v, want %s naming the migration", p1.ForecastLints, wsingest.LintGuardProtectsOwnFiles)
	}
	if len(p1.ForecastLints) != 2 {
		t.Errorf("phase 1 lints = %+v, want exactly the two (the [LAND] criterion is marked)", p1.ForecastLints)
	}
	if len(p2.ForecastLints) != 0 {
		t.Errorf("phase 2 lints = %+v, want none", p2.ForecastLints)
	}
	for _, b := range p1.CompletionBlockers {
		if strings.Contains(b, "API key") || strings.Contains(b, "migrations") {
			t.Errorf("a plan lint leaked into a completion blocker: %q", b)
		}
	}
}
