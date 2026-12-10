package verify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// budgetSecOf reads inputs_json.budgetSec of the newest verification_runs row.
func budgetSecOf(t *testing.T, rows []string) int {
	t.Helper()
	if len(rows) == 0 {
		t.Fatal("no verification_runs rows")
	}
	var in struct {
		BudgetSec int `json:"budgetSec"`
	}
	if err := json.Unmarshal([]byte(rows[len(rows)-1]), &in); err != nil {
		t.Fatalf("inputs_json %q: %v", rows[len(rows)-1], err)
	}
	return in.BudgetSec
}

// A phase target's verifier spawns with the budget its Completion Report earns:
// 20 measured minutes → 1.5 × 20m + 10m = 40m, recorded as inputs_json.budgetSec,
// and the prompt tells the verifier that budget.
func TestVerifyPhase_SpawnsWithTheBudget(t *testing.T) {
	db := testDB(t)
	runner := &stubRunner{out: "VERDICT: PASS"}
	s := newTestService(t, db, runner, stubTrees{hash: "phasetree"})
	phaseID, epicID := insertPhase(t, db, "normal")

	req := phaseReqWithInputs(phaseID, epicID)
	req.CompletionReport = "ok  \tgithub.com/x/y/internal/api\t1200.000s\n"
	if err := s.VerifyPhase(context.Background(), req); err != nil {
		t.Fatalf("VerifyPhase: %v", err)
	}
	if runner.count() != 1 {
		t.Fatalf("spawns = %d, want 1", runner.count())
	}
	spec := runner.specs[0]
	if spec.Timeout != 40*time.Minute {
		t.Errorf("spec.Timeout = %s, want 40m", spec.Timeout)
	}
	if got := budgetSecOf(t, runInputs(t, db)); got != 2400 {
		t.Errorf("inputs_json.budgetSec = %d, want 2400", got)
	}
	if !strings.Contains(spec.Prompt, "Time budget: 40 minutes. Run the doc's Verify commands once each; do not repeat a passing suite.") {
		t.Errorf("phase prompt carries no time budget line:\n%s", spec.Prompt)
	}
}

// With no measured suites a phase still gets a budget: the formula's 10m (above the
// harness floor of 1m), and the default 90m ceiling NewService fills.
func TestVerifyPhase_BudgetWithoutReport(t *testing.T) {
	db := testDB(t)
	runner := &stubRunner{out: "VERDICT: PASS"}
	s := newTestService(t, db, runner, stubTrees{hash: "phasetree"})
	if s.Cfg.MaxRunTimeout != DefaultMaxRunTimeout {
		t.Errorf("NewService MaxRunTimeout = %s, want the default %s", s.Cfg.MaxRunTimeout, DefaultMaxRunTimeout)
	}
	phaseID, epicID := insertPhase(t, db, "normal")
	if err := s.VerifyPhase(context.Background(), phaseReqWithInputs(phaseID, epicID)); err != nil {
		t.Fatalf("VerifyPhase: %v", err)
	}
	if got := runner.specs[0].Timeout; got != 10*time.Minute {
		t.Errorf("spec.Timeout = %s, want 10m", got)
	}
}

// A verifier killed by its budget names THAT budget, and the next verification of
// the same phase gets twice as long.
func TestVerifyPhase_TimeoutDoublesTheNextBudget(t *testing.T) {
	db := testDB(t)
	runner := &stubRunner{run: &Run{ExitCode: -1, TimedOut: true}}
	s := newTestService(t, db, runner, stubTrees{hash: "phasetree"})
	phaseID, epicID := insertPhase(t, db, "normal")
	req := phaseReqWithInputs(phaseID, epicID)
	req.CompletionReport = "ok  \tgithub.com/x/y/internal/api\t1200s\n"

	if err := s.VerifyPhase(context.Background(), req); err != nil {
		t.Fatalf("VerifyPhase 1: %v", err)
	}
	v, detail := phaseVerdict(t, db, phaseID)
	if v != string(VerdictInconclusive) || !strings.HasPrefix(detail, ClassTimedOut) {
		t.Fatalf("verdict = %q detail = %q, want a timed-out inconclusive", v, detail)
	}
	if !strings.Contains(detail, "40m0s hard timeout") {
		t.Errorf("timeout detail %q does not name the real budget (40m0s)", detail)
	}

	runner.mu.Lock()
	runner.run = nil
	runner.out = "VERDICT: PASS"
	runner.mu.Unlock()
	if err := s.VerifyPhase(context.Background(), req); err != nil {
		t.Fatalf("VerifyPhase 2: %v", err)
	}
	if got := runner.specs[len(runner.specs)-1].Timeout; got != 80*time.Minute {
		t.Errorf("second spec.Timeout = %s, want 80m (2 × the 40m that timed out)", got)
	}
	if got := budgetSecOf(t, runInputs(t, db)); got != 4800 {
		t.Errorf("second inputs_json.budgetSec = %d, want 4800", got)
	}
}

// A timed-out row from before budgets were recorded ran at RunTimeout: that is
// the budget the doubling starts from.
func TestVerifyPhase_LegacyTimeoutRowDoublesTheFloor(t *testing.T) {
	db := testDB(t)
	runner := &stubRunner{out: "VERDICT: PASS"}
	s := newTestService(t, db, runner, stubTrees{hash: "phasetree"})
	s.Cfg.RunTimeout = 20 * time.Minute
	phaseID, epicID := insertPhase(t, db, "normal")
	if _, err := db.Exec(`
		INSERT INTO verification_runs(target_key, status, started_at, finished_at, detail)
		VALUES(?, 'inconclusive', '2026-12-01T00:00:00.000Z', '2026-12-01T00:20:00.000Z',
		       'verifier-timed-out: killed by the 20m0s hard timeout before it reported a verdict')`,
		PhaseKey(phaseID)); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyPhase(context.Background(), phaseReqWithInputs(phaseID, epicID)); err != nil {
		t.Fatalf("VerifyPhase: %v", err)
	}
	if got := runner.specs[0].Timeout; got != 40*time.Minute {
		t.Errorf("spec.Timeout = %s, want 40m (2 × the 20m RunTimeout the legacy row ran at)", got)
	}
}

// A board card keeps RunTimeout: no per-run timeout on the spec (the runner's own
// Timeout applies), no budget line, and a prompt byte-identical to BuildPromptForPort.
func TestVerifyTask_KeepsRunTimeoutAndPrompt(t *testing.T) {
	db := testDB(t)
	runner := &stubRunner{out: "VERDICT: PASS"}
	s := newTestService(t, db, runner, stubTrees{hash: "h"})
	taskID := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), taskID); err != nil {
		t.Fatalf("VerifyTask: %v", err)
	}
	spec := runner.specs[0]
	if spec.Timeout != 0 {
		t.Errorf("task spec.Timeout = %s, want 0 (the runner's RunTimeout)", spec.Timeout)
	}
	want := BuildPromptForPort("title T-root1", "do the thing for T-root1", defaultStartPoint, StrictnessNormal, DefaultDaemonPort)
	if spec.Prompt != want {
		t.Errorf("task prompt changed:\n got: %q\nwant: %q", spec.Prompt, want)
	}
	if strings.Contains(spec.Prompt, "Time budget:") {
		t.Error("a task prompt must not carry a time budget line")
	}
}

// taskPromptGolden is the verifier prompt of a board card as it rendered before
// budgets existed. A task prompt must stay byte-identical.
const taskPromptGolden = `You are a read-only verification agent. You are in a git worktree containing completed work for this task.
TASK: Ship it
ACCEPTANCE CRITERIA / ORIGINAL CONTRACT:
- [ ] it ships

Rules:
- READ ONLY: you may run builds/tests/linters and read any file; you MUST NOT edit files, commit, or mutate git state.
- Do not call the HTTP API of the swarmery daemon that started this run (127.0.0.1:7777, localhost:7777) with curl, wget, http, ` + "`swarmery api`" + ` or any other client: judge the work in this worktree, not what the daemon reports about it. Never read or use the link token (~/.swarmery/link-token).
- Judge only whether the acceptance criteria are met by the work on this branch (diff vs base0000).
- Behavioral criteria default to FAIL unless you can confirm the behavior by running the relevant command/test here.
- If you cannot run what's needed to conclude (missing deps, broken env), the answer is INCONCLUSIVE — not FAIL.
End your reply with reason bullets and a final line exactly: VERDICT: PASS | FAIL | INCONCLUSIVE`

func TestBuildPromptWithBudget(t *testing.T) {
	plain := BuildPromptForPort("Ship it", "- [ ] it ships", "base0000", StrictnessNormal, 7777)
	if plain != taskPromptGolden {
		t.Fatalf("task prompt golden changed:\n got: %q\nwant: %q", plain, taskPromptGolden)
	}
	if got := BuildPromptWithBudget("Ship it", "- [ ] it ships", "base0000", StrictnessNormal, 7777, 0); got != plain {
		t.Errorf("a zero budget must render byte-identically to BuildPromptForPort:\n got: %q\nwant: %q", got, plain)
	}
	got := BuildPromptWithBudget("Ship it", "- [ ] it ships", "base0000", StrictnessStrict, 7777, 52*time.Minute+40*time.Second)
	line := "Time budget: 52 minutes. Run the doc's Verify commands once each; do not repeat a passing suite."
	if strings.Count(got, line) != 1 {
		t.Errorf("budgeted prompt carries %d budget lines, want 1:\n%s", strings.Count(got, line), got)
	}
	if !strings.Contains(got, "STRICT REVIEW") || !strings.HasSuffix(got, "VERDICT: PASS | FAIL | INCONCLUSIVE") {
		t.Errorf("the budget line displaced the strict clause or the verdict line:\n%s", got)
	}
}

// ClaudeRunner honours a per-run timeout on the spec over its own Timeout.
func TestClaudeRunner_SpecTimeoutWins(t *testing.T) {
	dir := t.TempDir()
	fakeClaudeRunner(t, `sleep 5; exit 0`)
	start := time.Now()
	run, err := ClaudeRunner{Timeout: time.Minute}.Run(context.Background(), RunSpec{
		Prompt: "p", SessionUUID: "u", Cwd: dir, Timeout: 300 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !run.TimedOut {
		t.Errorf("TimedOut = false, want true: the spec's 300ms must win over the runner's 1m")
	}
	if el := time.Since(start); el > 4*time.Second {
		t.Errorf("run took %s, the spec timeout did not apply", el)
	}
}

func TestConfigFromEnv_MaxRunTimeout(t *testing.T) {
	t.Setenv("SWARMERY_VERIFY_TIMEOUT_MAX_MIN", "")
	if got := ConfigFromEnv().MaxRunTimeout; got != DefaultMaxRunTimeout || got != 90*time.Minute {
		t.Errorf("default MaxRunTimeout = %s, want 90m", got)
	}
	t.Setenv("SWARMERY_VERIFY_TIMEOUT_MAX_MIN", "120")
	if got := ConfigFromEnv().MaxRunTimeout; got != 120*time.Minute {
		t.Errorf("MaxRunTimeout = %s, want 120m", got)
	}
	t.Setenv("SWARMERY_VERIFY_TIMEOUT_MAX_MIN", "nope")
	if got := ConfigFromEnv().MaxRunTimeout; got != DefaultMaxRunTimeout {
		t.Errorf("invalid MaxRunTimeout = %s, want the default", got)
	}
}
