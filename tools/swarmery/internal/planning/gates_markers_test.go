package planning

// Edge cases of the staged wizard beyond the SC-1/SC-2 walk in stages_test.go:
// the STAGE SAVED marker, a marker of another stage, an off-convention dir,
// Cancel of a stage under review, and the stage messages' minimal content.

import (
	"database/sql"
	"strings"
	"testing"
)

func TestStage_Next(t *testing.T) {
	for _, tc := range []struct {
		in   Stage
		want Stage
		ok   bool
	}{
		{StageSpec, StagePlan, true},
		{StagePlan, StagePhases, true},
		{StagePhases, "", false},
		{"", "", false},
		{"bogus", "", false},
	} {
		if got, ok := tc.in.Next(); got != tc.want || ok != tc.ok {
			t.Errorf("Stage(%q).Next() = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestStageClose_LastMarkerWins(t *testing.T) {
	for _, tc := range []struct {
		text      string
		stage     Stage
		dir       string
		wantFound bool
	}{
		{"no marker here", "", "", false},
		{"done\nSTAGE SAVED: spec /a/b\n", StageSpec, "/a/b", true},
		{"done\nPLAN SAVED: /a/b\n", "", "/a/b", true},
		{"STAGE SAVED: spec /x\nthen\nPLAN SAVED: /a/b", "", "/a/b", true},
		{"PLAN SAVED: /x\nthen\nSTAGE SAVED: plan /a/b", StagePlan, "/a/b", true},
	} {
		stage, dir, found := stageClose(tc.text)
		if stage != tc.stage || dir != tc.dir || found != tc.wantFound {
			t.Errorf("stageClose(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.text, stage, dir, found, tc.stage, tc.dir, tc.wantFound)
		}
	}
}

// The doc's own marker: "STAGE SAVED: <stage> <dir>" closes the matching stage.
func TestStages_StageSavedMarkerClosesStage(t *testing.T) {
	s, uuid := tProceedStaged(t)
	insertAssistantTurn(t, s.DB, 42, 2, "Spec written.\nSTAGE SAVED: spec "+tSavedDir+"\n")
	s.OnSessionTurns(uuid)
	status, stage := tStageSnap(t, s)
	if status != StatusAwaitingReview || stage != "spec" {
		t.Fatalf("status=%q stage=%q, want awaiting_review/spec", status, stage)
	}
	if _, _, _, planDir := wizardState(t, s.DB, uuid); planDir.String != tSavedDir {
		t.Errorf("plan_dir = %q, want %q", planDir.String, tSavedDir)
	}
}

func lastErrorOf(t *testing.T, db *sql.DB, uuid string) string {
	t.Helper()
	var le sql.NullString
	if err := db.QueryRow(`SELECT last_error FROM planning_sessions WHERE session_uuid=?`, uuid).Scan(&le); err != nil {
		t.Fatal(err)
	}
	return le.String
}

// A reply closing a stage other than the running one fails the wizard, with
// the reason on the row.
func TestStages_MarkerOfAnotherStageFails(t *testing.T) {
	s, uuid := tProceedStaged(t)
	insertAssistantTurn(t, s.DB, 42, 2, "Plan written.\nSTAGE SAVED: plan "+tSavedDir+"\n")
	s.OnSessionTurns(uuid)
	if status, _, _, _ := wizardState(t, s.DB, uuid); status != StatusFailed {
		t.Fatalf("status = %q, want failed", status)
	}
	if le := lastErrorOf(t, s.DB, uuid); !strings.Contains(le, "plan") || !strings.Contains(le, "spec") {
		t.Errorf("last_error = %q, want it to name both stages", le)
	}
}

// A stage closed with a dir the workspace scanner never walks fails the wizard.
func TestStages_OffConventionDirFails(t *testing.T) {
	s, uuid := tProceedStaged(t)
	insertAssistantTurn(t, s.DB, 42, 2, "Spec written.\nPLAN SAVED: /ws/acme/workspace/plans/dark-mode\n")
	s.OnSessionTurns(uuid)
	if status, _, _, _ := wizardState(t, s.DB, uuid); status != StatusFailed {
		t.Fatalf("status = %q, want failed", status)
	}
	if le := lastErrorOf(t, s.DB, uuid); !strings.Contains(le, "workspace/plans") {
		t.Errorf("last_error = %q, want it to name the rejected dir", le)
	}
}

// Cancel reaches a wizard resting in awaiting_review.
func TestStages_CancelInReview(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")
	if !s.Cancel(1) {
		t.Fatal("Cancel of a wizard in awaiting_review reported nothing cancelled")
	}
	if status, _, _, _ := wizardState(t, s.DB, uuid); status != StatusCancelled {
		t.Errorf("status = %q, want cancelled", status)
	}
}

// awaiting_review is a rest state: the stale reconcile never touches it.
func TestStages_ReviewIsNotReconciledAsStale(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")
	if _, err := s.DB.Exec(`UPDATE planning_sessions SET updated_at='2020-01-01T00:00:00Z' WHERE session_uuid=?`, uuid); err != nil {
		t.Fatal(err)
	}
	if status, stage := tStageSnap(t, s); status != StatusAwaitingReview || stage != "spec" {
		t.Errorf("after a long wait: status=%q stage=%q, want awaiting_review/spec", status, stage)
	}
}

// Proceed after a mid-stage fallback to awaiting_answer resumes THAT stage.
func TestStages_ReproceedKeepsStage(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")
	if _, _, err := s.ApproveStage(1); err != nil {
		t.Fatal(err)
	}
	s.RevertToAwaiting(uuid, "resume failed")
	text, _, err := s.Proceed(1)
	if err != nil {
		t.Fatalf("Proceed: %v", err)
	}
	if status, stage := tStageSnap(t, s); status != StatusProceeding || stage != "plan" {
		t.Errorf("status=%q stage=%q, want proceeding/plan", status, stage)
	}
	if !strings.Contains(text, `"plan"`) {
		t.Errorf("re-proceed message does not start the plan stage:\n%s", text)
	}
}

func TestBuildStageMessage_MinimalContent(t *testing.T) {
	const dir = "/ws/acme/workspace/working/2026/08/09/x/plan"
	for _, tc := range []struct {
		stage  Stage
		files  []string
		marker string
	}{
		{StageSpec, []string{"research.md", "spec.md", "checklists/requirements.md"}, "STAGE SAVED: spec " + dir},
		{StagePlan, []string{"README.md", "data-model.md", "contracts/", "quickstart.md"}, "STAGE SAVED: plan " + dir},
		{StagePhases, []string{"phase-N-*.md", "manifest.json"}, "PLAN SAVED: " + dir},
	} {
		msg := BuildStageMessage(tc.stage, dir)
		for _, want := range append(tc.files, string(tc.stage), dir, tc.marker) {
			if !strings.Contains(msg, want) {
				t.Errorf("BuildStageMessage(%s) lacks %q:\n%s", tc.stage, want, msg)
			}
		}
	}
	if msg := BuildStageMessage(StageSpec, "", "- **D-1** x"); !strings.Contains(msg, "- **D-1** x") {
		t.Errorf("decision lines missing from the spec message:\n%s", msg)
	}
}

func TestBuildStageReturnMessage_CarriesRemark(t *testing.T) {
	msg := BuildStageReturnMessage(StagePlan, tSavedDir, "split storage")
	for _, want := range []string{"split storage", `"plan"`, tSavedDir, "STAGE SAVED: plan " + tSavedDir} {
		if !strings.Contains(msg, want) {
			t.Errorf("return message lacks %q:\n%s", want, msg)
		}
	}
}
