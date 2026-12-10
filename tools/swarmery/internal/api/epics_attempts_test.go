package api

import (
	"os"
	"path/filepath"
	"testing"
)

// The phase detail carries the doc's `## Attempts` entries as data
// (`attempts: [{n, at, outcome, decisionId, ref, tip}]`), so the UI lists them
// without reparsing markdown; a phase without the section serves [].
func TestListEpicsPhaseAttempts(t *testing.T) {
	srv, _, _, planDir := epicFixture(t)
	doc := "# Phase 1 — Schema\n\n## Acceptance criteria\n- [ ] a\n\n" +
		"## Attempts\n\n" +
		"### Attempt 1 — 2026-12-10T08:00:00Z\n" +
		"- Outcome: test-first fail — check tests-only, class history\n" +
		"- Decision: D-4 answered `relaunch from a clean branch` by operator\n" +
		"- Commits: `refs/swarmery/attempts/phase-1/1` @ 0123456789ab (base ba5eba5eba5e)\n" +
		"- Criteria unticked: 1\n" +
		"- Previous Completion Report:\n  > - [x] a\n\n" +
		"### Attempt 2 — 2026-12-11T09:30:00Z\n" +
		"- Outcome: review hand-over (executor, round 2)\n" +
		"- Decision: D-9 answered `raise this phase to strict` by operator\n" +
		"- Commits: none (branch already gone)\n" +
		"- Criteria unticked: 0\n" +
		"- Previous Completion Report: none\n\n" +
		"## Completion Report\n"
	if err := os.WriteFile(filepath.Join(planDir, "phase-1-schema.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	var epics []struct {
		Phases []struct {
			Attempts []map[string]any `json:"attempts"`
		} `json:"phases"`
	}
	getJSON(t, srv.URL+"/api/epics", &epics)
	if len(epics) != 1 || len(epics[0].Phases) < 2 {
		t.Fatalf("epics = %+v, want one epic with two phases", epics)
	}
	got := epics[0].Phases[0].Attempts
	if len(got) != 2 {
		t.Fatalf("attempts = %+v, want 2", got)
	}
	want := []map[string]any{
		{"n": float64(1), "at": "2026-12-10T08:00:00Z", "outcome": "test-first fail — check tests-only, class history",
			"decisionId": "D-4", "ref": "refs/swarmery/attempts/phase-1/1", "tip": "0123456789ab"},
		{"n": float64(2), "at": "2026-12-11T09:30:00Z", "outcome": "review hand-over (executor, round 2)",
			"decisionId": "D-9", "ref": "", "tip": ""},
	}
	for i := range want {
		for k, v := range want[i] {
			if got[i][k] != v {
				t.Errorf("attempt %d %s = %#v, want %#v", i+1, k, got[i][k], v)
			}
		}
	}
	if a := epics[0].Phases[1].Attempts; a == nil || len(a) != 0 {
		t.Errorf("phase 2 attempts = %#v, want [] (never null)", a)
	}
}
