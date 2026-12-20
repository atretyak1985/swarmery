package phasestate

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// fixture is a real store (temp file, real migrations) with one project at
// repo and one workspace plan to hang phases off.
type fixture struct {
	db     *sql.DB
	taskID int64
	repo   string
}

func newFixture(t *testing.T, repo string) *fixture {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "phasestate.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	mustExec(t, db, `INSERT INTO projects(id, path, slug, first_seen) VALUES(1, ?, 'p', '2026-01-01T00:00:00Z')`, repo)
	res, err := db.Exec(`INSERT INTO tasks (project_id, title, prompt, status, created_at, started_at, source, external_id)
		VALUES (1, 'Plan', 'goal', 'running', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', 'workspace', '2026-12-01-plan')`)
	if err != nil {
		t.Fatalf("insert task: %v", err)
	}
	id, _ := res.LastInsertId()
	return &fixture{db: db, taskID: id, repo: repo}
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// phase inserts a phase (seq, total/done) and returns its id.
func (f *fixture) phase(t *testing.T, seq int, deps string, total, done int) int64 {
	t.Helper()
	res, err := f.db.Exec(`INSERT INTO epic_phases
		(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, f.taskID, seq, "Phase", filepath.Join("/ws/plan", "phase-"+string(rune('0'+seq))+".md"),
		deps, total, done)
	if err != nil {
		t.Fatalf("insert phase: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

// ran stamps a finished run on the phase.
func (f *fixture) ran(t *testing.T, id int64, state, uuid string) {
	t.Helper()
	mustExec(t, f.db, `UPDATE epic_phases SET run_state = ?, run_session_uuid = ?, run_branch = ?,
		run_started_at = '2026-12-01T10:00:00Z', run_ended_at = '2026-12-01T10:30:00Z',
		run_checkboxes_before = 0, run_checkboxes_after = checkboxes_done WHERE id = ?`,
		state, uuid, runcore.PhaseBranch(id), id)
}

func TestLoadFacts_NotFound(t *testing.T) {
	f := newFixture(t, "/repo")
	if _, err := LoadFacts(f.db, 404); !errors.Is(err, ErrPhaseNotFound) {
		t.Fatalf("err = %v, want ErrPhaseNotFound", err)
	}
	// A phase whose plan row is gone is gone too (phasediag joins it).
	id := f.phase(t, 1, "[]", 1, 0)
	mustExec(t, f.db, `DELETE FROM tasks WHERE id = ?`, f.taskID)
	if _, err := LoadFacts(f.db, id); !errors.Is(err, ErrPhaseNotFound) {
		t.Fatalf("orphan phase: err = %v, want ErrPhaseNotFound", err)
	}
}

func TestLoadFacts_ReadsTheRow(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 4, 3)
	f.ran(t, id, "done", "run-uuid")
	mustExec(t, f.db, `UPDATE epic_phases SET doc_status = 'done', criteria_land_open = 1,
		landing_state = 'pr_open', pr_url = 'https://h/pr/3', pr_number = 3,
		pr_status = '{"state":"open","draft":false,"ci":"pending","review":"none","checkedAt":"2026-12-01T11:00:00Z"}',
		verify_mode = 'normal', verify_verdict = 'pass', verify_detail = 'ok' WHERE id = ?`, id)
	for i, uuid := range []string{"old-run", "run-uuid"} {
		mustExec(t, f.db, `INSERT INTO phase_actuals (phase_id, session_uuid, computed_at) VALUES (?, ?, ?)`,
			id, uuid, "2026-12-01T1"+string(rune('0'+i))+":00:00Z")
	}
	mustExec(t, f.db, `INSERT INTO phase_reviews (scope, phase_id, workspace_task_id, run_session_uuid, verdict, started_at, guard_json)
		VALUES ('phase', ?, ?, 'run-uuid', 'fail', '2026-12-01T10:31:00Z', '{"guardBlocksTotal":3}')`, id, f.taskID)
	var doc string
	if err := f.db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ?`, id).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	for i, resolved := range []any{nil, nil, "2"} {
		mustExec(t, f.db, `INSERT INTO review_findings (workspace_task_id, phase_id, doc_path, round, finding_id, resolved_by, created_at)
			VALUES (?, ?, ?, '1', ?, ?, '2026-12-01T10:32:00Z')`, f.taskID, id, doc, "r1-"+string(rune('1'+i)), resolved)
	}

	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.TaskID != f.taskID || got.DocStatus != "done" || got.RunState != "done" || got.RunBranch != runcore.PhaseBranch(id) {
		t.Errorf("row = %+v", got)
	}
	if got.CriteriaTotal != 4 || got.CriteriaDone != 3 || got.LandOpen != 1 || got.ManualOpen != 0 {
		t.Errorf("criteria = %d/%d land %d manual %d", got.CriteriaDone, got.CriteriaTotal, got.LandOpen, got.ManualOpen)
	}
	if got.LandingState != "pr_open" || got.PRURL != "https://h/pr/3" || got.PRNumber != 3 ||
		got.PRStatus == nil || got.PRStatus.CI != "pending" {
		t.Errorf("landing = %s %s %d %+v", got.LandingState, got.PRURL, got.PRNumber, got.PRStatus)
	}
	if got.RunOutcome != phasediag.OutcomeCompleted && got.RunOutcome != phasediag.OutcomePartial {
		t.Errorf("outcome = %q", got.RunOutcome)
	}
	if got.CriteriaBefore == nil || *got.CriteriaBefore != 0 || got.CriteriaAfter != 3 {
		t.Errorf("interval = %v → %d", got.CriteriaBefore, got.CriteriaAfter)
	}
	if got.Runs != 2 || got.GuardBlocks != 3 || got.ReviewVerdict != "fail" || got.ReviewFindings != 2 {
		t.Errorf("story = runs %d guard %d review %q findings %d", got.Runs, got.GuardBlocks, got.ReviewVerdict, got.ReviewFindings)
	}
	if got.InFlight || got.ExecutorInFlight || got.VerifyFailed || got.Decision != nil || len(got.Deps) != 0 {
		t.Errorf("unexpected facts: %+v", got)
	}

	st := Derive(got)
	if st.Blocker.Code != CodePROpen || st.Next.ID != ActionMergePR || waitCode(st.Next) != WaitCIPending {
		t.Errorf("state = %q/%+v", st.Blocker.Code, st.Next)
	}
}

// TestLoadFacts_VerifyAcceptance covers the bloomblum 13.12.2026 gap: a phase
// whose inconclusive verdict the operator accepted (POST …/verify/accept)
// must carry that acceptance where /state reads it, not just where phasegate
// reads it for the plan list.
func TestLoadFacts_VerifyAcceptance(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 3, 3)
	mustExec(t, f.db, `UPDATE epic_phases SET verify_mode = 'normal', verify_verdict = 'inconclusive',
		verify_accepted_at = '2026-12-13T09:00:00Z', verify_accept_reason = 'env flaky' WHERE id = ?`, id)
	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.VerifyAccepted || got.VerifyAcceptedAt != "2026-12-13T09:00:00Z" || got.VerifyAcceptReason != "env flaky" {
		t.Errorf("verify acceptance = accepted=%v at=%q reason=%q", got.VerifyAccepted, got.VerifyAcceptedAt, got.VerifyAcceptReason)
	}
}

// TestLoadFacts_VerifyAcceptanceAbsent: an inconclusive verdict nobody accepted
// yet reads VerifyAccepted false with an empty timestamp and reason — never a
// zero value that could be mistaken for "accepted at the epoch".
func TestLoadFacts_VerifyAcceptanceAbsent(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 3, 3)
	mustExec(t, f.db, `UPDATE epic_phases SET verify_mode = 'normal', verify_verdict = 'inconclusive' WHERE id = ?`, id)
	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.VerifyAccepted || got.VerifyAcceptedAt != "" || got.VerifyAcceptReason != "" {
		t.Errorf("verify acceptance = accepted=%v at=%q reason=%q, want all empty", got.VerifyAccepted, got.VerifyAcceptedAt, got.VerifyAcceptReason)
	}
}

func TestLoadFacts_RunningAndUnreadablePRStatus(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 2, 0)
	mustExec(t, f.db, `UPDATE epic_phases SET run_state = 'running', run_started_at = '2026-12-01T10:00:00Z',
		pr_status = 'not json' WHERE id = ?`, id)
	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.InFlight || !got.ExecutorInFlight {
		t.Errorf("running row: InFlight=%v ExecutorInFlight=%v", got.InFlight, got.ExecutorInFlight)
	}
	if got.PRStatus != nil {
		t.Errorf("unreadable pr_status parsed: %+v", got.PRStatus)
	}
	if got.Runs != 1 {
		t.Errorf("a dispatched phase without actuals: runs %d, want 1", got.Runs)
	}
	if st := Derive(got); st.Blocker.Code != CodeRunning {
		t.Errorf("blocker %q, want running", st.Blocker.Code)
	}
}

func TestLoadFacts_StopDecision(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 3, 1)
	f.ran(t, id, "blocked", "")
	guard := `{"protectedPaths":["a/*"],"protectedChanged":["a/x.go"],"guardBlocks":[],"guardBlocksTotal":0,
		"stop":{"trigger":"protected-path","reason":"needs a/x.go","options":[
			{"id":"allow-add-to-scope","label":"agent label","consequence":"c"},
			{"id":"skip-it","label":"Skip it","consequence":"the test stays red"}]}}`
	mustExec(t, f.db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status,
		option_ids_json, phase_id, created_at, guard_json)
		VALUES (?, 'D-5', 5, 'stop', 'needs a/x.go', 'undecided', '["allow-add-to-scope","skip-it"]', ?, '2026-12-01T10:30:00Z', ?)`,
		f.taskID, id, guard)

	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	d := got.Decision
	if d == nil || d.ID != "D-5" || d.Source != DecisionSourceStop || d.Trigger != "protected-path" || d.Since != "2026-12-01T10:30:00Z" {
		t.Fatalf("decision = %+v", d)
	}
	want := map[string]string{
		"allow-add-to-scope": ConsequenceKeepsBranch,
		"skip-it":            ConsequenceDropsBranch,
		"reject":             ConsequenceDropsBranch, // the guard's own choice, merged in by StopOptionsOf
	}
	for _, o := range d.Options {
		if c, ok := want[o.ID]; !ok || c != o.Consequence {
			t.Errorf("option %+v, want consequence %q", o, want[o.ID])
		}
		if o.Label == "" {
			t.Errorf("option %s has no label", o.ID)
		}
		delete(want, o.ID)
	}
	if len(want) != 0 {
		t.Errorf("missing options %v in %+v", want, d.Options)
	}
	if got.GuardBlocks != 0 {
		t.Errorf("guard blocks = %d", got.GuardBlocks)
	}
	st := Derive(got)
	if st.Blocker.Code != CodeDecisionOpen || st.Next.ID != ActionAnswerDecision || len(st.Next.Options) != 3 {
		t.Errorf("state = %q/%+v", st.Blocker.Code, st.Next)
	}
	if st.Blocker.Params["trigger"] != "protected-path" || st.Blocker.Params["question"] != "needs a/x.go" {
		t.Errorf("params = %v", st.Blocker.Params)
	}
}

// An access-error stop with needs loads them in order, done state included, and
// derives access-missing with restore-access; the agent's options ride along.
func TestLoadFacts_AccessStopNeeds(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 3, 1)
	f.ran(t, id, "blocked", "")
	guard := `{"stop":{"trigger":"access-error","reason":"prod DB unreachable","options":[
			{"id":"wait-for-access","label":"I will restore it","consequence":"c"},
			{"id":"drop-checks","label":"Skip","consequence":"c"}],
		"needs":[{"kind":"login","label":"AWS SSO","command":"aws sso login","doneAt":"2026-12-01T11:00:00Z","doneBy":"operator"},
			{"kind":"operator-check","label":"max_connections"}]}}`
	mustExec(t, f.db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status,
		option_ids_json, phase_id, created_at, guard_json)
		VALUES (?, 'D-2', 2, 'stop', 'prod DB unreachable', 'undecided', '["wait-for-access","drop-checks"]', ?, '2026-12-01T10:30:00Z', ?)`,
		f.taskID, id, guard)

	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	want := []Need{
		{Index: 0, Kind: "login", Label: "AWS SSO", Command: "aws sso login", Done: true, DoneBy: "operator"},
		{Index: 1, Kind: "operator-check", Label: "max_connections"},
	}
	if d := got.Decision; d == nil || d.Trigger != "access-error" || !reflect.DeepEqual(d.Needs, want) {
		t.Fatalf("decision = %+v", got.Decision)
	}
	st := Derive(got)
	if st.Blocker.Code != CodeAccessMissing || st.Next.ID != ActionRestoreAccess || !st.Next.Enabled {
		t.Fatalf("state = %q/%+v", st.Blocker.Code, st.Next)
	}
	if !reflect.DeepEqual(st.Next.Needs, want) || len(st.Next.Options) != 2 || st.Blocker.Params["needsOpen"] != 1 {
		t.Errorf("next = %+v, params %v", st.Next, st.Blocker.Params)
	}
}

func TestLoadFacts_GuardDecisionAndRefusals(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 3, 1)
	f.ran(t, id, "blocked", "uuid-g")
	// A plain guard decision, stored option ids, nothing on the branch: every
	// answer keeps it. Its guard check carries the refusals.
	mustExec(t, f.db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status,
		option_ids_json, phase_id, created_at, guard_json)
		VALUES (?, 'D-2', 2, 'stop', 'guard', 'undecided', '[]', ?, '2026-12-01T10:30:00Z', '{"guardBlocksTotal":2}')`,
		f.taskID, id)
	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.GuardBlocks != 2 {
		t.Errorf("guard blocks = %d, want 2 (from the run's decision)", got.GuardBlocks)
	}
	if got.Decision == nil || len(got.Decision.Options) != 2 {
		t.Fatalf("decision = %+v, want the guard's two options", got.Decision)
	}
	for _, o := range got.Decision.Options {
		if o.Consequence != ConsequenceKeepsBranch || o.Label != "" {
			t.Errorf("option %+v", o)
		}
	}
}

// A test-first churn decision's guard_json stamps File and FileCommit from
// its own check/commit/files, the way phaserun's handOverTDD writes it — the
// production source review round 1 found missing (R1-1).
func TestLoadFacts_ChurnDecision(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 3, 1)
	f.ran(t, id, "blocked", "")
	guard := `{"tdd":true,"check":"churn","class":"history","commit":"8e10c54abcdef",
		"files":["Plans.deepLink.test.tsx"],"rounds":2,"verdict":"fail"}`
	mustExec(t, f.db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status,
		option_ids_json, phase_id, created_at, guard_json)
		VALUES (?, 'D-9', 9, 'stop', 'test-first check', 'undecided', '[]', ?, '2026-12-01T10:30:00Z', ?)`,
		f.taskID, id, guard)

	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	want := &ChurnFacts{File: "Plans.deepLink.test.tsx", FileCommit: "8e10c54abcdef"}
	if d := got.Decision; d == nil || !reflect.DeepEqual(d.Churn, want) {
		t.Fatalf("decision.Churn = %+v, want %+v", got.Decision, want)
	}
	st := Derive(got)
	if st.Blocker.HeadlineKey != HeadlineKeyChurn {
		t.Errorf("headlineKey = %q, want %q", st.Blocker.HeadlineKey, HeadlineKeyChurn)
	}
}

// A test-first decision NOT raised by the churn check (a hollow-test fail, say)
// stamps no Churn: the headline falls back to the decision's own question.
func TestLoadFacts_TDDDecisionWithoutChurnCheck(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 3, 1)
	f.ran(t, id, "blocked", "")
	guard := `{"tdd":true,"check":"hollow","class":"fixable","files":["a_test.go"],"rounds":1,"verdict":"fail"}`
	mustExec(t, f.db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status,
		option_ids_json, phase_id, created_at, guard_json)
		VALUES (?, 'D-9', 9, 'stop', 'test-first check', 'undecided', '[]', ?, '2026-12-01T10:30:00Z', ?)`,
		f.taskID, id, guard)

	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Decision == nil || got.Decision.Churn != nil {
		t.Fatalf("decision.Churn = %+v, want nil", got.Decision)
	}
}

func TestLoadFacts_ReviewDecision(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 2, 2)
	f.ran(t, id, "done", "uuid-r")
	mustExec(t, f.db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status,
		option_ids_json, phase_id, created_at)
		VALUES (?, 'D-3', 3, 'review', 'review still failing', 'undecided', '["repeat-review","accept-as-is"]', ?, '2026-12-01T10:40:00Z')`,
		f.taskID, id)
	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	d := got.Decision
	if d == nil || d.Source != DecisionSourceReview || len(d.Options) != 2 || d.Options[0].ID != "repeat-review" || d.Options[0].Consequence != "" {
		t.Fatalf("decision = %+v", d)
	}
	// The review decision holds a finished phase: it is about this run's work.
	if st := Derive(got); st.Blocker.Code != CodeDecisionOpen {
		t.Errorf("blocker %q, want decision-open", st.Blocker.Code)
	}
}

func TestLoadFacts_PlanDecisionHold(t *testing.T) {
	f := newFixture(t, "/repo")
	id := f.phase(t, 1, "[]", 2, 0)
	mustExec(t, f.db, `UPDATE epic_phases SET decision_deps = '["D-1"]' WHERE id = ?`, id)
	mustExec(t, f.db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, cost, status, created_at)
		VALUES (?, 'D-1', 1, 'interview', 'Which store?', 'expensive', 'undecided', '2026-12-01T09:00:00Z')`, f.taskID)
	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	d := got.Decision
	if d == nil || d.ID != "D-1" || d.Source != DecisionSourcePlan || d.Question == "" {
		t.Fatalf("decision = %+v", d)
	}
	if st := Derive(got); st.Blocker.Code != CodeDecisionOpen || st.Next.ID != ActionAnswerDecision {
		t.Errorf("state = %q/%+v", st.Blocker.Code, st.Next)
	}
	// Once the phase's own work is done, a plan decision no longer holds it.
	got.CriteriaDone, got.LandOpen = 1, 1
	if st := Derive(got); st.Blocker.Code == CodeDecisionOpen {
		t.Errorf("a plan decision held a finished phase: %+v", st)
	}
}

func TestLoadFacts_DepsAndVerifyFailed(t *testing.T) {
	f := newFixture(t, "/repo")
	dep := f.phase(t, 1, "[]", 3, 1)
	id := f.phase(t, 2, "[1]", 2, 1)
	f.ran(t, id, "done", "uuid-v")
	mustExec(t, f.db, `UPDATE epic_phases SET verify_mode = 'strict', verify_verdict = 'fail', verify_detail = 'missing test' WHERE id = ?`, id)
	got, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Deps) != 1 || got.Deps[0].Kind != phasediag.KindDepIncomplete || got.Deps[0].Summary == "" {
		t.Errorf("deps = %+v", got.Deps)
	}
	// SC-9: the dependency's identity and its own next step travel with it.
	if d := got.Deps[0]; d.PhaseID != dep || d.Seq != 1 || d.Name != "Phase" || d.Code != CodeNotStarted || d.Next != ActionRun {
		t.Errorf("dep = %+v, want phase %d seq 1 not-started/run", d, dep)
	}
	if !got.VerifyFailed || got.VerifyDetail != "missing test" {
		t.Errorf("verify = %v %q", got.VerifyFailed, got.VerifyDetail)
	}
	st := Derive(got)
	if st.Blocker.Code != CodeDeps || st.Next.ID != ActionWait || st.Next.Enabled {
		t.Errorf("state = %q/%+v, want deps/wait", st.Blocker.Code, st.Next)
	}
	if deps, ok := st.Blocker.Params["deps"].([]Dep); !ok || len(deps) != 1 {
		t.Errorf("params = %v", st.Blocker.Params)
	}
}

// TestWithGit folds a diagnosis made with the repository: the run branch's state
// and the landed answer reach Derive.
func TestWithGit(t *testing.T) {
	repo := newRepo(t) // carries swarm/phase-7 with two commits
	f := newFixture(t, repo)
	var id int64
	for id != 7 { // ids are rowids: insert until the phase is #7, so its branch is swarm/phase-7
		id = f.phase(t, int(id)+1, "[]", 3, 2)
	}
	f.ran(t, id, "done", "uuid-w")
	mustExec(t, f.db, `UPDATE epic_phases SET criteria_land_open = 1 WHERE id = ?`, id)

	base, err := LoadFacts(f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if base.GitKnown || base.BranchDirty {
		t.Fatalf("database-only facts carry git: %+v", base)
	}
	d, err := phasediag.Diagnose(f.db, worktree.ExecGit{}, nil, id)
	if err != nil {
		t.Fatal(err)
	}
	got := WithGit(base, d, false)
	if !got.GitKnown || !got.BranchDirty || got.BranchAhead != 2 || got.BranchBase != "main" || got.AlreadyLanded {
		t.Errorf("git facts = known %v dirty %v ahead %d base %q landed %v",
			got.GitKnown, got.BranchDirty, got.BranchAhead, got.BranchBase, got.AlreadyLanded)
	}
	if st := Derive(got); st.Blocker.Code != CodeNotPushed || st.Next.ID != ActionPushPR {
		t.Errorf("unlanded: %q/%+v, want not-pushed/push-pr", st.Blocker.Code, st.Next)
	}

	squashInto(t, repo)
	landedNow, err := AlreadyLanded(worktree.ExecGit{}, repo, got.RunBranch, DefaultRef(worktree.ExecGit{}, repo))
	if err != nil || !landedNow {
		t.Fatalf("AlreadyLanded after squash = %v, %v", landedNow, err)
	}
	got = WithGit(base, d, landedNow)
	if st := Derive(got); st.Blocker.Code != CodeAlreadyLanded || st.Next.ID != ActionClosePhase {
		t.Errorf("landed: %q/%+v, want already-landed/close-phase", st.Blocker.Code, st.Next)
	}

	// An empty leftover and a branch the run continues on are their own facts.
	got = WithGit(base, phasediag.Diagnosis{Blockers: []phasediag.Blocker{{Kind: phasediag.KindBranchBlocksRetry}}}, false)
	if !got.BranchBlocksRetry || got.BranchDirty {
		t.Errorf("blocks-retry facts = %+v", got)
	}
	got = WithGit(base, phasediag.Diagnosis{Blockers: []phasediag.Blocker{
		{Kind: phasediag.KindOwnWorktree}, {Kind: phasediag.KindDepUnmerged, Branch: "swarm/phase-1", CommitsAhead: 1}}}, false)
	if !got.BranchContinues || len(got.Deps) != 1 || got.Deps[0].Branch != "swarm/phase-1" {
		t.Errorf("continues/dep-unmerged facts = %+v", got)
	}
}

// The expansion is depth 1 and database-only: a dependency that itself waits
// reads deps/wait, and its own dependency is not listed under this phase. A
// dependency with only [MANUAL] open is not waited on (D-3).
func TestLoadFacts_ExpandDeps(t *testing.T) {
	f := newFixture(t, "/repo")
	p1 := f.phase(t, 1, "[]", 2, 0)
	p2 := f.phase(t, 2, "[1]", 2, 0)
	p3 := f.phase(t, 3, "[2]", 1, 0)

	got, err := LoadFacts(f.db, p3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Deps) != 1 {
		t.Fatalf("deps = %+v, want only phase 2 (depth 1)", got.Deps)
	}
	if d := got.Deps[0]; d.PhaseID != p2 || d.Seq != 2 || d.Code != CodeDeps || d.Next != ActionWait {
		t.Errorf("dep = %+v, want phase 2 deps/wait", d)
	}

	// WithGit re-applies a diagnosis: the expanded state survives it, and a
	// dependency git added (dep-unmerged) is expanded by ExpandDeps.
	again := WithGit(got, phasediag.Diagnosis{Blockers: []phasediag.Blocker{
		{Kind: phasediag.KindDepIncomplete, PhaseID: p2, PhaseSeq: 2, PhaseName: "Phase"},
		{Kind: phasediag.KindDepUnmerged, PhaseID: p1, PhaseSeq: 1, PhaseName: "Phase", Branch: "swarm/phase-1"},
	}}, false)
	if again.Deps[0].Code != CodeDeps || again.Deps[1].Code != "" {
		t.Fatalf("after WithGit = %+v, want phase 2 kept and phase 1 not yet expanded", again.Deps)
	}
	again, err = ExpandDeps(f.db, again)
	if err != nil {
		t.Fatal(err)
	}
	if d := again.Deps[1]; d.Code != CodeNotStarted || d.Next != ActionRun {
		t.Errorf("dep-unmerged dependency = %+v, want not-started/run", d)
	}

	// A gone dependency is skipped, not an error.
	gone := WithGit(got, phasediag.Diagnosis{Blockers: []phasediag.Blocker{
		{Kind: phasediag.KindDepIncomplete, PhaseID: 9999, PhaseSeq: 9}}}, false)
	if gone, err = ExpandDeps(f.db, gone); err != nil || gone.Deps[0].Code != "" {
		t.Errorf("gone dependency = %+v, %v", gone.Deps, err)
	}

	// Phase 2 with only a [MANUAL] hand check left: phase 3 does not wait.
	mustExec(t, f.db, `UPDATE epic_phases SET checkboxes_done = 1, criteria_manual_open = 1 WHERE id = ?`, p2)
	got, err = LoadFacts(f.db, p3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Deps) != 0 {
		t.Errorf("deps = %+v, want none — [MANUAL] does not hold a dependent", got.Deps)
	}
	if st := Derive(got); st.Blocker.Code != CodeNotStarted || st.Next.ID != ActionRun {
		t.Errorf("state = %q/%+v, want not-started/run", st.Blocker.Code, st.Next)
	}
}
