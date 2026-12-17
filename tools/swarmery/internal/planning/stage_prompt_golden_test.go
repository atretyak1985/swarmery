package planning

// The stage messages of the staged wizard after the first stop (SC-10). At a
// review stop the operator may fix a file of the finished stage by hand, so the
// planner starting the NEXT stage must re-read the earlier stages' files from
// disk rather than trust what it remembers writing. The plan and phases stage
// messages carry that instruction, and goldens record both messages so any
// later wording change shows up as a reviewable diff.
//
// Regenerate after a deliberate change:
//
//	go test ./internal/planning -run TestBuildStageMessageMatchesGolden -update

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/textdiff"
)

const tGoldenStageDir = "/ws-root/acme/workspace/working/2026/12/17/bulk-export/plan"

var tGoldenStages = []struct {
	stage  Stage
	golden string
}{
	{StagePlan, "testdata/stage_plan.golden"},
	{StagePhases, "testdata/stage_phases.golden"},
}

// reReadRe matches the instruction to re-read files from disk.
var reReadRe = regexp.MustCompile(`(?i)re-?read`)

// SC-10: the recorded plan/phases stage messages match the rendered ones and
// carry the re-read line.
func TestBuildStageMessageMatchesGolden(t *testing.T) {
	for _, tc := range tGoldenStages {
		t.Run(string(tc.stage), func(t *testing.T) {
			got := BuildStageMessage(tc.stage, tGoldenStageDir)
			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(tc.golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(tc.golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Logf("rewrote %s (%d bytes)", tc.golden, len(got))
				return
			}
			want, err := os.ReadFile(tc.golden)
			if err != nil {
				t.Fatalf("read golden: %v — regenerate with `go test ./internal/planning -run TestBuildStageMessageMatchesGolden -update`", err)
			}
			if !reReadRe.Match(want) {
				t.Errorf("%s has no line telling the planner to re-read the earlier stages' files:\n%s", tc.golden, want)
			}
			if got != string(want) {
				t.Fatalf("stage %q message changed (%d bytes, golden has %d):\n%s\n"+
					"If the change is deliberate, rerun with -update and commit the golden file alongside it.",
					tc.stage, len(got), len(want), textdiff.UnifiedDiff(tc.golden, "BuildStageMessage()", string(want), got))
			}
		})
	}
}

// reReadLine returns the first line of msg that tells the planner to re-read.
func reReadLine(msg string) string {
	for _, l := range strings.Split(msg, "\n") {
		if reReadRe.MatchString(l) {
			return l
		}
	}
	return ""
}

// SC-10: the plan stage re-reads the spec stage's files — the operator may
// have edited them at the spec stop.
func TestBuildStageMessage_PlanRereadsSpecFiles(t *testing.T) {
	msg := BuildStageMessage(StagePlan, tGoldenStageDir)
	line := reReadLine(msg)
	if line == "" {
		t.Fatalf("plan stage message has no re-read line:\n%s", msg)
	}
	for _, want := range []string{"spec.md", "research.md"} {
		if !strings.Contains(msg, want) {
			t.Errorf("plan stage message does not name the earlier stage's %q:\n%s", want, msg)
		}
	}
}

// SC-10: the phases stage re-reads the files of both earlier stages.
func TestBuildStageMessage_PhasesRereadsEarlierStagesFiles(t *testing.T) {
	msg := BuildStageMessage(StagePhases, tGoldenStageDir)
	line := reReadLine(msg)
	if line == "" {
		t.Fatalf("phases stage message has no re-read line:\n%s", msg)
	}
	for _, want := range []string{"spec.md", "README.md"} {
		if !strings.Contains(msg, want) {
			t.Errorf("phases stage message does not name the earlier stages' %q:\n%s", want, msg)
		}
	}
}
