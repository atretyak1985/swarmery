package phaserun

import (
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/workaround"
)

// Implicit decisions (proportional quality gates, phase 12). From standard up the
// reviewer is asked for an `implicit_decisions:` list and the executor for a
// `**Decisions not in the doc**` report field; at off both prompts are untouched.

// testdata/review_prompt_off.golden is reviewPromptWithDecisions' output for
// implicitDoc, captured on this phase's tests-only first commit, before the
// level existed. Never regenerate it: at off the prompt must not move.
const goldenReviewOff = "testdata/review_prompt_off.golden"

const implicitDoc = "# Phase 2 — Export\n**Covers:** SC-1\n\n## Goal\n\nExport orders as CSV.\n\n## Acceptance Criteria\n\n" +
	"- [x] `go test ./internal/export/...` passes\n\n## Completion Report\n\nShipped.\n"

func implicitReviewPrompt(level quality.Level) string {
	return reviewPromptAt(level, "", "Phase 2 — Export", implicitDoc, "DIFF: none", "", 7777, 1, 0, workaround.PhaseHits{}, "")
}

func TestReviewPromptOffIsGolden(t *testing.T) {
	want, err := os.ReadFile(goldenReviewOff)
	if err != nil {
		t.Fatal(err)
	}
	for _, level := range []quality.Level{quality.Off, ""} {
		if got := implicitReviewPrompt(level); got != string(want) {
			t.Fatalf("level %q: the reviewer prompt moved at off:\n--- golden\n%s\n--- got\n%s", level, want, got)
		}
	}
	if strings.Contains(string(want), "implicit_decisions") {
		t.Fatal("the off golden already asks for implicit_decisions")
	}
}

func TestReviewPromptStandardAsksForImplicitDecisions(t *testing.T) {
	for _, level := range []quality.Level{quality.Standard, quality.Strict} {
		got := implicitReviewPrompt(level)
		if !strings.Contains(got, "implicit_decisions:") {
			t.Fatalf("level %s: no implicit_decisions paragraph:\n%s", level, got)
		}
		// Not a finding, never the verdict; observable behaviour only, capped.
		for _, want := range []string{"never change the verdict", "observe", "at most 10"} {
			if !strings.Contains(got, want) {
				t.Errorf("level %s: paragraph lacks %q", level, want)
			}
		}
		// The paragraph sits inside the role, before the verdict line's rule.
		if strings.Index(got, "implicit_decisions:") > strings.Index(got, "End with exactly one final line") {
			t.Errorf("level %s: the paragraph comes after the verdict rule", level)
		}
	}
}

// The executor prompt names the report field from standard up; at off it is
// buildPromptNoted's prompt byte for byte.
func TestExecutorPromptDecisionsField(t *testing.T) {
	render := func(level quality.Level) string {
		return buildPromptLeveled(level, "p.md", "p.md", implicitDoc, "", "", "", "", "", "", runcore.Budget{})
	}
	off := buildPromptNoted("p.md", "p.md", implicitDoc, "", "", "", "", "", "", runcore.Budget{})
	if got := render(quality.Off); got != off {
		t.Fatalf("the executor prompt moved at off")
	}
	if strings.Contains(off, "Decisions not in the doc") {
		t.Fatal("the off prompt already names the field")
	}
	got := render(quality.Standard)
	if !strings.Contains(got, "**Decisions not in the doc**") {
		t.Fatalf("standard prompt does not name the field:\n%s", got)
	}
	if i, j := strings.Index(got, "WRITE THE PHASE SUMMARY"), strings.Index(got, "**Decisions not in the doc**"); j < i {
		t.Fatalf("the field is named before the summary bullet")
	}
}
