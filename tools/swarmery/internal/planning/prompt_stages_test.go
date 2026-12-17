package planning

// Goldens and rule-preservation checks for the staged wizard's prompts: each
// stage message, the return message and the initial prompt with Stages on are
// recorded byte for byte, and every PHASE B rule the one-shot template carries
// is checked to reach the staged path (the stage messages or the staged prompt).
//
// Rewrite the goldens with: go test ./internal/planning -run Golden -update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/textdiff"
)

// checkGolden compares got with testdata/<name>, rewriting it under -update.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v — regenerate with -update", err)
	}
	if got != string(want) {
		t.Fatalf("%s drifted:\n%s\nIf the change is deliberate, rerun with -update and commit the golden.",
			name, textdiff.UnifiedDiff(path, "got", string(want), got))
	}
}

var tStageDecisions = []string{
	"- **D-1** (cheap, decided) — Which store? → SQLite (reason: a config value)",
	"- **D-2** (expensive, undecided) — Which wire format? → undecided (reason: a public contract)",
}

// SC-3: the spec stage message, recorded.
func TestStageSpecMessage_SC3_Golden(t *testing.T) {
	checkGolden(t, "stage_spec.golden", BuildStageMessage(StageSpec, "", tStageDecisions...))
}

// SC-4: the plan stage message, recorded.
func TestStagePlanMessage_SC4_Golden(t *testing.T) {
	checkGolden(t, "stage_plan.golden", BuildStageMessage(StagePlan, tStagePlanDir))
}

// The phases stage message, recorded.
func TestStagePhasesMessage_Golden(t *testing.T) {
	checkGolden(t, "stage_phases.golden", BuildStageMessage(StagePhases, tStagePlanDir))
}

// SC-2: the return of the plan stage, recorded.
func TestStageReturnMessage_SC2_Golden(t *testing.T) {
	checkGolden(t, "stage_return.golden", BuildStageReturnMessage(StagePlan, tStagePlanDir, "split the storage contract"))
}

// The initial prompt with Stages on, recorded.
func TestStagedPrompt_Golden(t *testing.T) {
	checkGolden(t, "plan_prompt_stages.golden", BuildPromptWith("fixed regression idea", "/ws-root", PromptOptions{Stages: true}))
}

// The phases stage must end the wizard with the one-shot sentinel.
func TestStagePhasesMessage_RequiresPlanSaved(t *testing.T) {
	msg := BuildStageMessage(StagePhases, tStagePlanDir)
	if !strings.HasSuffix(msg, "PLAN SAVED: "+tStagePlanDir) {
		t.Errorf("phases stage does not close with PLAN SAVED:\n%s", msg)
	}
	if strings.Contains(msg, stageSavedMarker) {
		t.Errorf("phases stage asks for a STAGE SAVED line:\n%s", msg)
	}
}

// Every stage message ends with its closing line, after the decisions.
func TestStageMessage_ClosingLineIsLast(t *testing.T) {
	for _, st := range []Stage{StageSpec, StagePlan, StagePhases} {
		msg := BuildStageMessage(st, tStagePlanDir, tStageDecisions...)
		if want := stageDoneLine(st, tStagePlanDir); !strings.HasSuffix(msg, want) {
			t.Errorf("stage %s message does not end with %q", st, want)
		}
	}
}

// The phase-doc rules of the one-shot PHASE B all reach the phases stage, in the
// same words (no rule is lost in the split).
func TestStagePhasesMessage_CarriesEveryPhaseDocRule(t *testing.T) {
	msg := BuildStageMessage(StagePhases, tStagePlanDir)
	for name, rule := range map[string]string{
		"completion report": completionReportStub,
		"covers":            coversRule,
		"SC tags":           scTagRule,
		"effort":            effortRule,
		"forecast":          forecastRule,
		"blast radius":      blastRadiusStep,
		"depends on":        dependsOnDecisionsRule,
		"plain words":       plainWordsTail,
		"out of scope":      outOfScopeRule,
		"criterion":         criterionRule,
		"README table only": phasesReadmeRule,
	} {
		if !strings.Contains(msg, rule) {
			t.Errorf("phases stage lost the %s rule", name)
		}
	}
	requireAll(t, "phases stage message", msg, "manifest.json", "## Guard", "TEST-FIRST PHASES")
}

// The README rules reach the plan stage: decisions, plain words.
func TestStagePlanMessage_CarriesReadmeRules(t *testing.T) {
	msg := BuildStageMessage(StagePlan, tStagePlanDir)
	requireAll(t, "plan stage message", msg, decisionsRule, plainWordsTail,
		"| # | Phase | Doc | Depends on |", "specs/constitution.md", "no constitution", "## Artifacts", "written")
}

// The decision lines reach every stage they are passed to, verbatim.
func TestStageMessage_DecisionLinesVerbatim(t *testing.T) {
	for _, st := range []Stage{StageSpec, StagePlan, StagePhases} {
		requireAll(t, "stage "+string(st), BuildStageMessage(st, "", tStageDecisions...), tStageDecisions...)
	}
}

// The staged prompt keeps the project-dependent rules (quality row, test-first)
// and the location rules, and drops the one-shot plan contents.
func TestStagedPrompt_KeepsProjectRules(t *testing.T) {
	opts := PromptOptions{Stages: true, TDDSuites: true, Quality: quality.Auto, QualitySet: true}
	p := BuildPromptWith("idea", "/ws-root", opts)
	_, row := qualityPrompt(opts.Quality, opts.QualitySet)
	requireAll(t, "staged prompt", p,
		"PHASE A", "PHASE B — STAGED PLAN", row, tddPlannerRule,
		"/ws-root/<project>/workspace/working/<YYYY>/<MM>/<DD>/<slug>/plan/README.md",
		"workspace/plans/", noImplementRule, writeToolRule, "PLAN SAVED:",
		"The user's idea:\nidea")
	for _, oneShot := range []string{"PHASE B — PLAN (", blastRadiusStep, forecastRule} {
		if strings.Contains(p, oneShot) {
			t.Errorf("staged prompt still carries the one-shot %q", tailStr(oneShot, 40))
		}
	}
}

// Returning the phases stage names the phase docs and the README table rule,
// and never research.md or spec.md as writable.
func TestStagePhasesReturn_OffersPhaseFilesOnly(t *testing.T) {
	msg := BuildStageReturnMessage(StagePhases, tStagePlanDir, "merge phases 2 and 3")
	requireAll(t, "phases return", msg, "merge phases 2 and 3", "phase-N-*.md", "manifest.json", phasesReadmeRule, "PLAN SAVED: "+tStagePlanDir)
	for _, f := range []string{"spec.md", "research.md"} {
		if strings.Contains(msg, f) {
			t.Errorf("phases return names %s", f)
		}
	}
}

// A remark that needs an earlier stage's file changes nothing.
func TestStageReturn_EarlierStageRule(t *testing.T) {
	for _, st := range []Stage{StagePlan, StagePhases} {
		requireAll(t, "return "+string(st), BuildStageReturnMessage(st, tStagePlanDir, "x"),
			"earlier stage, change nothing", "end it with the same line")
	}
}
