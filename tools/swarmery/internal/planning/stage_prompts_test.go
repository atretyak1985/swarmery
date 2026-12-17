package planning

// The staged wizard's per-stage instructions: what the planner is told to
// write when a stage starts (BuildStageMessage) and what it may rewrite when
// the operator returns a stage (BuildStageReturnMessage). The one-shot prompt
// (PromptOptions.Stages=false) stays the recorded golden byte for byte.

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/textdiff"
)

const tStagePlanDir = "/ws-root/acme/workspace/working/2026/12/17/bulk-export/plan"

func requireAll(t *testing.T, what, msg string, musts ...string) {
	t.Helper()
	for _, must := range musts {
		if !strings.Contains(msg, must) {
			t.Errorf("%s missing %q\n--- message ---\n%s", what, must, msg)
		}
	}
}

// ── stage spec ──

// SC-3: the spec stage asks for research.md with one block per decision that
// names the rejected options under "Alternatives considered".
func TestStageSpecMessage_SC3_RequiresResearchWithAlternatives(t *testing.T) {
	for _, dir := range []string{"", tStagePlanDir} {
		msg := BuildStageMessage(StageSpec, dir)
		requireAll(t, "spec stage message (dir="+dir+")", msg, "research.md", "Alternatives considered")
	}
}

// SC-3: the spec stage asks for spec.md with prioritised user stories, FR-n
// requirements and SC-n criteria.
func TestStageSpecMessage_SC3_RequiresSpecWithStoriesRequirementsCriteria(t *testing.T) {
	msg := BuildStageMessage(StageSpec, tStagePlanDir)
	requireAll(t, "spec stage message", msg, "spec.md", "US-", "(P1)", "FR-", "SC-")
}

// SC-3: the spec stage asks for the spec's self-check checklist.
func TestStageSpecMessage_SC3_RequiresRequirementsChecklist(t *testing.T) {
	msg := BuildStageMessage(StageSpec, tStagePlanDir)
	requireAll(t, "spec stage message", msg, "checklists/requirements.md")
}

// SC-3: the spec stage closes with the STAGE SAVED line naming the spec stage.
func TestStageSpecMessage_SC3_ClosesWithStageSavedSpec(t *testing.T) {
	for _, dir := range []string{"", tStagePlanDir} {
		msg := BuildStageMessage(StageSpec, dir)
		requireAll(t, "spec stage message (dir="+dir+")", msg, "STAGE SAVED: spec")
	}
}

// ── stage plan ──

// SC-4: the plan stage asks for README.md with a `## Constitution check` section.
func TestStagePlanMessage_SC4_RequiresConstitutionCheck(t *testing.T) {
	msg := BuildStageMessage(StagePlan, tStagePlanDir)
	requireAll(t, "plan stage message", msg, "README.md", "## Constitution check")
}

// SC-4: for each of data-model.md, contracts/ and quickstart.md the plan stage
// asks for either the artifact or a `not needed — <reason>` line.
func TestStagePlanMessage_SC4_OptionalArtifactsOrNotNeededLine(t *testing.T) {
	msg := BuildStageMessage(StagePlan, tStagePlanDir)
	requireAll(t, "plan stage message", msg, "data-model.md", "contracts/", "quickstart.md", "not needed — ")
}

// ── return of the plan stage ──

// phaseDocRe matches a phase doc name in any of the shapes a prompt writes it:
// phase-N, phase-N-*.md, phase-1-store.md, phase-*.md.
var phaseDocRe = regexp.MustCompile(`phase-(N|\d+|\*)`)

// negated reports whether a line mentions its file as something NOT to touch.
func negated(line string) bool {
	l := strings.ToLower(line)
	for _, w := range []string{"not ", "never", "n't", "untouched", "read-only", "leave ", "keep "} {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// SC-2: returning the plan stage lets the planner rewrite only the plan stage's
// files — spec.md and the phase-N docs are never offered as rewritable.
func TestStagePlanReturnMessage_SC2_DoesNotOfferSpecOrPhaseDocs(t *testing.T) {
	msg := BuildStageReturnMessage(StagePlan, tStagePlanDir, "the API contract is missing the error shape")
	for _, line := range strings.Split(msg, "\n") {
		mentions := strings.Contains(line, "spec.md") || phaseDocRe.MatchString(line)
		if mentions && !negated(line) {
			t.Errorf("plan-stage return offers a file outside the plan stage as rewritable: %q\n--- message ---\n%s", line, msg)
		}
	}
}

// SC-2: returning the plan stage still names the plan stage's own files as the
// ones to rewrite around the remark.
func TestStagePlanReturnMessage_SC2_OffersPlanStageFiles(t *testing.T) {
	msg := BuildStageReturnMessage(StagePlan, tStagePlanDir, "the API contract is missing the error shape")
	requireAll(t, "plan-stage return message", msg,
		"the API contract is missing the error shape", "README.md", "STAGE SAVED: plan")
}

// ── the one-shot fallback ──

// SC-3, SC-4: the stage instructions live on the staged path only — with
// Stages=false the one-shot prompt is the recorded golden byte for byte, so the
// fallback with SWARMERY_PLANNING_STAGES off is unchanged.
func TestStagesOff_SC3_SC4_BuildPromptWithMatchesGolden(t *testing.T) {
	got := BuildPromptWith("fixed regression idea", "/ws-root", PromptOptions{Stages: false})
	want, err := os.ReadFile(goldenPlanPrompt)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if got != string(want) {
		t.Fatalf("one-shot prompt with Stages=false drifted from %s:\n%s",
			goldenPlanPrompt, textdiff.UnifiedDiff(goldenPlanPrompt, "BuildPromptWith(Stages=false)", string(want), got))
	}
}
