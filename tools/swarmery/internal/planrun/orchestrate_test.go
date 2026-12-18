package planrun

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// An orchestrated run is the one that exists FOR plans spanning repositories: it
// has no worktree, so the one-worktree refusal must not apply to it.
func TestStartOrchestrate_PlanSpansRepos_Admits(t *testing.T) {
	db, taskID, _ := fixture(t)
	projectRoot, _ := multiRepoFixture(t, db, taskID, "`app`")
	mkRepo(t, filepath.Join(projectRoot, "infra"))
	mustExec(t, db, `UPDATE epic_phases SET repo='`+"`infra`"+`' WHERE workspace_task_id=? AND seq=2`, taskID)

	r := &stubRunner{}
	wt := &stubWt{}
	s := newTestService(db, r, wt)
	s.RepoRoot = nil
	s.SwarmeryBin = "/opt/bin/swarmery"

	if _, err := s.Start(taskID, "tech-lead", "orchestrate"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	spec := r.firstSpec()
	if spec.Cwd != projectRoot {
		t.Errorf("spec.Cwd = %q, want the project root %q", spec.Cwd, projectRoot)
	}
	if spec.SettingsFile != "" {
		t.Errorf("spec.SettingsFile = %q, want none (cwd is the project root)", spec.SettingsFile)
	}
	// No worktree, no run branch — so nothing to acquire, reclaim or remove.
	if wt.acquiredCount() != 0 || wt.removedCount() != 0 || len(wt.reclaimedList()) != 0 {
		t.Errorf("acquire/remove/reclaim = %d/%d/%d, want 0/0/0",
			wt.acquiredCount(), wt.removedCount(), len(wt.reclaimedList()))
	}
	var mode string
	if err := db.QueryRow(`SELECT mode FROM plan_runs WHERE workspace_task_id=?`, taskID).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "orchestrate" {
		t.Errorf("plan_runs.mode = %q, want orchestrate", mode)
	}
}

// The orchestrator resumes a plan whose phase runs it already started; those
// runs are its own work, not a competing mechanism.
func TestStartOrchestrate_AdmitsWhilePhaseRunActive(t *testing.T) {
	db, taskID, _ := fixture(t)
	mustExec(t, db, `UPDATE epic_phases SET run_state='running' WHERE workspace_task_id=? AND seq=1`, taskID)
	s := newTestService(db, &stubRunner{}, &stubWt{})

	if _, err := s.Start(taskID, "", "orchestrate"); err != nil {
		t.Fatalf("orchestrate Start = %v, want admitted", err)
	}
	// Every other mode still refuses: two mechanisms on the same docs.
	mustExec(t, db, `DELETE FROM plan_runs`)
	if _, err := s.Start(taskID, "", "auto"); err != ErrPhaseRunning {
		t.Errorf("auto Start = %v, want ErrPhaseRunning", err)
	}
}

func TestBuildOrchestratePrompt(t *testing.T) {
	phases := []Phase{
		{ID: 41, Seq: 1, Name: "Contract", DocPath: "/ws/plan/phase-1.md", Done: 2, Total: 2},
		{ID: 42, Seq: 2, Name: "Edge", DocPath: "/ws/plan/phase-2.md", Total: 3, DependsOn: []int{1}},
	}
	p := BuildOrchestratePrompt(7, "/ws/plan", "# Readme body", phases, "/opt/bin/swarmery", runcore.Budget{})
	for _, want := range []string{
		"run-plan", "ROUTE D", "daemon-orchestration.md",
		"PLAN TASK ID (the {taskId} of every API path): 7",
		"/opt/bin/swarmery api",
		"Phase 1 (phaseId 41) [DONE]",
		"Phase 2 (phaseId 42) [TODO] Edge — 0/3 criteria, depends on: 1",
		"NEVER merge",
		`land {"action":"pr"}`,
		"# Readme body",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("orchestrate prompt missing %q", want)
		}
	}
}

func TestValidModeOrchestrate(t *testing.T) {
	if got := ValidMode(" orchestrate "); got != ModeOrchestrate {
		t.Errorf("ValidMode(orchestrate) = %q", got)
	}
	// The worktree prompt never carries the orchestrate directive.
	if d := modeDirective(ModeOrchestrate); d != "" {
		t.Errorf("modeDirective(orchestrate) = %q, want empty", d)
	}
}

// auto means "the skill picks the route"; for a plan spanning repos the only
// route is orchestration, so auto is promoted rather than refused.
func TestStartAuto_PlanSpansRepos_PromotedToOrchestrate(t *testing.T) {
	for _, mode := range []string{"", "auto"} {
		t.Run("mode="+mode, func(t *testing.T) {
			db, taskID, _ := fixture(t)
			projectRoot, _ := multiRepoFixture(t, db, taskID, "`app`")
			mkRepo(t, filepath.Join(projectRoot, "infra"))
			mustExec(t, db, `UPDATE epic_phases SET repo='`+"`infra`"+`' WHERE workspace_task_id=? AND seq=2`, taskID)

			r := &stubRunner{}
			wt := &stubWt{}
			s := newTestService(db, r, wt)
			s.RepoRoot = nil

			if _, err := s.Start(taskID, "", mode); err != nil {
				t.Fatalf("Start = %v, want admitted as orchestrate", err)
			}
			var got string
			if err := db.QueryRow(`SELECT mode FROM plan_runs WHERE workspace_task_id=?`, taskID).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != "orchestrate" {
				t.Errorf("plan_runs.mode = %q, want orchestrate", got)
			}
			spec := r.firstSpec()
			if !spec.Orchestrate || spec.Cwd != projectRoot {
				t.Errorf("spec Orchestrate=%v Cwd=%q, want true + project root %q", spec.Orchestrate, spec.Cwd, projectRoot)
			}
			if wt.acquiredCount() != 0 {
				t.Errorf("acquired %d worktrees, want 0", wt.acquiredCount())
			}
		})
	}
}

// The orchestrator's whole job is `swarmery api`; the executor deny set refused
// every call and the run exited 0 having started nothing.
func TestDenyArgsFor_OrchestratorMayCallSwarmeryAPI(t *testing.T) {
	t.Setenv(claudeflags.AgentDenyEnv, "") // main_test.go opts the package out
	join := func(a []string) string { return strings.Join(a, " ") }
	exec := join(denyArgsFor(RunSpec{}))
	orch := join(denyArgsFor(RunSpec{Orchestrate: true}))
	if !strings.Contains(exec, "Bash(*/swarmery api*)") {
		t.Errorf("executor deny set lost the swarmery api rule: %s", exec)
	}
	for _, rule := range []string{"Bash(swarmery api*)", "Bash(*/swarmery api*)", "Bash(command swarmery*)"} {
		if strings.Contains(orch, rule) {
			t.Errorf("orchestrator deny set still carries %s", rule)
		}
	}
	for _, rule := range []string{"Bash(git push*)", "Bash(gh pr create*)", "Bash(swarmery link*)", "Bash(curl *127.0.0.1:", "Read(~/.swarmery/link-token)"} {
		if !strings.Contains(orch, rule) {
			t.Errorf("orchestrator deny set dropped %s", rule)
		}
	}
}

// A run for one phase is an orchestration told to touch that phase alone, with
// the body the operator chose for its start.
func TestStartWithOnlyPhase(t *testing.T) {
	db, taskID, _ := fixture(t)
	var phaseID int64
	if err := db.QueryRow(`SELECT id FROM epic_phases WHERE workspace_task_id=? AND seq=2`, taskID).Scan(&phaseID); err != nil {
		t.Fatal(err)
	}
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{})
	s.SwarmeryBin = "/opt/bin/swarmery"

	if _, err := s.StartWith(taskID, "", "inline", StartOptions{OnlyPhaseID: phaseID, Model: "opus"}); err != nil {
		t.Fatalf("StartWith: %v", err)
	}
	spec := r.firstSpec()
	if !spec.Orchestrate {
		t.Error("a one-phase run is not an orchestration")
	}
	for _, want := range []string{
		"THIS RUN IS FOR ONE PHASE ONLY: Phase 2",
		"/opt/bin/swarmery api POST /api/epics/" + itoa(taskID) + "/phases/" + itoa(phaseID) + `/run --data '{"model":"opus"}'`,
		"Never start, return, land or clean up any other phase",
	} {
		if !strings.Contains(spec.Prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}

	mustExec(t, db, `DELETE FROM plan_runs`)
	// A value that could close the shell quote it is printed in never starts a run.
	for _, bad := range []string{`opus'; rm -rf ~ #`, "two words", `a"b`} {
		if _, err := s.StartWith(taskID, "", "", StartOptions{OnlyPhaseID: phaseID, Model: bad}); err != ErrBadRunArg {
			t.Errorf("model %q: err = %v, want ErrBadRunArg", bad, err)
		}
		if strings.Contains(OnlyPhaseNote(taskID, Phase{ID: phaseID, Seq: 2}, "sw", bad, ""), "--data") {
			t.Errorf("model %q reached the printed command", bad)
		}
	}
	if !SafeRunArg("claude-opus-5-5[1m]") || !SafeRunArg("xhigh") {
		t.Error("an ordinary model id or effort is refused")
	}
	if _, err := s.StartWith(taskID, "", "", StartOptions{OnlyPhaseID: 987654}); err != ErrPhaseNotFound {
		t.Errorf("an unknown phase: err = %v, want ErrPhaseNotFound", err)
	}
	mustExec(t, db, `UPDATE epic_phases SET checkboxes_done = checkboxes_total WHERE id = ?`, phaseID)
	if _, err := s.StartWith(taskID, "", "", StartOptions{OnlyPhaseID: phaseID}); err != ErrComplete {
		t.Errorf("a finished phase: err = %v, want ErrComplete", err)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
