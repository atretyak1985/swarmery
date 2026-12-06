package api

// Tests for the needs-you phase source (needs_you_phase_state.go): a phase is
// listed as ONE `phase` item exactly when its phasestate blocker waits on the
// operator, and an item whose action waits (CI still running) sorts last.

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// statePhase is one epic_phases row of the phase-state fixture.
type statePhase struct {
	seq, total, done, manualOpen, landOpen int
	runBranch, runState, landingState      string
	docStatus, prURL, prStatus, verdict    any
	prNumber                               int
	runEnded                               time.Duration
}

// phaseStateDB plants plans on the needs-you session fixture.
type phaseStateDB struct {
	t   *testing.T
	db  *sql.DB
	now time.Time
}

func (f phaseStateDB) ago(d time.Duration) string { return f.now.Add(-d).Format(time.RFC3339) }

func (f phaseStateDB) task(project int64, ext, title string, archived any) int64 {
	f.t.Helper()
	res, err := f.db.Exec(`INSERT INTO tasks (project_id, title, prompt, status, created_at, started_at, source, external_id, archived_at)
		VALUES (?, ?, 'goal', 'running', ?, ?, 'workspace', ?, ?)`, project, title, f.ago(96*time.Hour), f.ago(96*time.Hour), ext, archived)
	if err != nil {
		f.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (f phaseStateDB) phase(taskID int64, p statePhase) int64 {
	f.t.Helper()
	landing := p.landingState
	if landing == "" {
		landing = "none"
	}
	var ended any
	if p.runEnded > 0 {
		ended = f.ago(p.runEnded)
	}
	res, err := f.db.Exec(`INSERT INTO epic_phases
		(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done,
		 criteria_manual_open, criteria_land_open, doc_status, doc_updated_at,
		 run_branch, run_state, run_ended_at, landing_state, pr_url, pr_number, pr_status, verify_verdict)
		VALUES (?, ?, ?, ?, '[]', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		taskID, p.seq, "Phase name "+strconv.Itoa(p.seq),
		"/ws/state-"+strconv.FormatInt(taskID, 10)+"/phase-"+strconv.Itoa(p.seq)+".md",
		p.total, p.done, p.manualOpen, p.landOpen, p.docStatus, f.ago(30*time.Hour),
		p.runBranch, p.runState, ended, landing, p.prURL, p.prNumber, p.prStatus, p.verdict)
	if err != nil {
		f.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// stubLanded answers the already-landed fact for the listed phases only.
func stubLanded(t *testing.T, landed ...int64) {
	t.Helper()
	prev := needsYouLanded
	set := map[int64]bool{}
	for _, id := range landed {
		set[id] = true
	}
	needsYouLanded = func(_ *sql.DB, phaseID int64, _ string) bool { return set[phaseID] }
	t.Cleanup(func() { needsYouLanded = prev })
}

func phaseItems(items []needsYouItem) []needsYouItem {
	var out []needsYouItem
	for _, it := range items {
		if it.Kind == needsYouPhaseKind {
			out = append(out, it)
		}
	}
	return out
}

func codeOf(it needsYouItem) string {
	if it.State == nil {
		return ""
	}
	return it.State.Blocker.Code
}

// stateFixture: four phases of one plan — an open decision, a PR whose checks
// still run, a finished phase and one already on the default branch.
type stateFixture struct {
	task                                int64
	decision, prOpen, done, landedPhase int64
	decisionID                          string
	decisionRow                         int64
}

func newStateFixture(t *testing.T, db *sql.DB) stateFixture {
	t.Helper()
	f := phaseStateDB{t: t, db: db, now: time.Now().UTC()}
	var s stateFixture
	s.task = f.task(1, "2026-12-01-state-plan", "State plan", nil)
	s.decision = f.phase(s.task, statePhase{seq: 1, total: 2, done: 1, runBranch: "swarm/phase-1", runState: "blocked", runEnded: 4 * time.Hour})
	d, _ := seedGuardDecision(t, db, s.task, s.decision, f.ago(3*time.Hour))
	s.decisionID, s.decisionRow = d.DecisionID, d.ID
	// The oldest blocker of the four, but its merge waits for CI: it sorts last.
	s.prOpen = f.phase(s.task, statePhase{seq: 2, total: 2, done: 1, landOpen: 1, runBranch: "swarm/phase-2", runState: "done",
		landingState: "pr_open", prURL: "https://example.test/pr/2", prNumber: 2,
		prStatus: `{"state":"open","ci":"pending","review":"none"}`, runEnded: 10 * time.Hour})
	s.done = f.phase(s.task, statePhase{seq: 3, total: 2, done: 2, runBranch: "swarm/phase-3", runState: "done", docStatus: "done", runEnded: 9 * time.Hour})
	s.landedPhase = f.phase(s.task, statePhase{seq: 4, total: 2, done: 1, landOpen: 1, runBranch: "swarm/phase-4", runState: "done", runEnded: 2 * time.Hour})
	stubLanded(t, s.landedPhase)
	return s
}

func TestNeedsYouPhaseStates(t *testing.T) {
	srv, db := needsYouServerDB(t)
	s := newStateFixture(t, db)

	got := phaseItems(getNeedsYou(t, srv.URL+"/api/needs-you").Items)
	if len(got) != 3 {
		t.Fatalf("phase items = %d, want 3: %+v", len(got), got)
	}
	type want struct {
		id      int64
		code    string
		enabled bool
	}
	// Enabled actions first, oldest first among them; the waiting merge last.
	wants := []want{
		{s.decision, phasestate.CodeDecisionOpen, true},
		{s.landedPhase, phasestate.CodeAlreadyLanded, true},
		{s.prOpen, phasestate.CodePROpen, false},
	}
	for i, w := range wants {
		it := got[i]
		if it.Phase == nil || it.Phase.PhaseID != w.id || codeOf(it) != w.code {
			t.Fatalf("item %d = phase %+v code %q, want phase %d code %q", i, it.Phase, codeOf(it), w.id, w.code)
		}
		if it.State.Next == nil || it.State.Next.Enabled != w.enabled {
			t.Errorf("item %d next = %+v, want enabled=%v", i, it.State.Next, w.enabled)
		}
		if it.SessionID != 0 || it.RequestID != nil || it.BlockingSeconds <= 0 {
			t.Errorf("item %d session/request/blocking = %d/%v/%d", i, it.SessionID, it.RequestID, it.BlockingSeconds)
		}
	}
	for _, it := range got {
		if it.Phase.PhaseID == s.done {
			t.Errorf("a done phase is listed: %+v", it)
		}
	}

	dec := got[0]
	if dec.SessionName != "State plan · Phase 1: Phase name 1" || dec.ProjectSlug != "-work-alpha" ||
		dec.Phase.PlanExternalID != "2026-12-01-state-plan" || dec.Phase.Seq != 1 || dec.Phase.TaskID != s.task {
		t.Errorf("decision item = %+v / %+v", dec, dec.Phase)
	}
	if dec.State.Blocker.Params["decisionId"] != s.decisionID || dec.Preview != needsYouPhaseReasons[phasestate.CodeDecisionOpen] {
		t.Errorf("decision params/preview = %v / %q", dec.State.Blocker.Params, dec.Preview)
	}
	// blockingSince is the blocker's own Since: the decision's creation (3h),
	// not the run's end (4h).
	if dec.BlockingSince != dec.State.Blocker.Since || dec.BlockingSeconds > int64((3*time.Hour+time.Minute).Seconds()) {
		t.Errorf("decision blockingSince = %q (%ds), want the decision's creation", dec.BlockingSince, dec.BlockingSeconds)
	}
	// pr-open has no Since of its own: the run's end stands in.
	if pr := got[2]; pr.BlockingSeconds < int64((10*time.Hour - time.Minute).Seconds()) {
		t.Errorf("pr-open blockingSeconds = %d, want ≈ 10h (run_ended_at)", pr.BlockingSeconds)
	}

	// Answered ⇒ the decision no longer holds the phase; with no other waiting
	// blocker (an executable criterion is open: a run moves it) it leaves.
	if _, err := store.DecideDecision(db, s.decisionRow, "reject", time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	for _, it := range phaseItems(getNeedsYou(t, srv.URL+"/api/needs-you").Items) {
		if it.Phase.PhaseID == s.decision {
			t.Errorf("an answered decision's phase is still listed: %s", codeOf(it))
		}
	}
}

// Every other queued code, and the phases the queue leaves to a run, a
// dependency or nobody.
func TestNeedsYouPhaseStatesCodes(t *testing.T) {
	srv, db := needsYouServerDB(t)
	stubLanded(t)
	f := phaseStateDB{t: t, db: db, now: time.Now().UTC()}
	alpha := f.task(1, "2026-12-02-codes", "Codes", nil)
	manual := f.phase(alpha, statePhase{seq: 1, total: 3, done: 2, manualOpen: 1, runBranch: "swarm/phase-11", runState: "done", docStatus: "done", runEnded: 5 * time.Hour})
	notPushed := f.phase(alpha, statePhase{seq: 2, total: 3, done: 2, landOpen: 1, runBranch: "swarm/phase-12", runState: "done", runEnded: 4 * time.Hour})
	openPR := f.phase(alpha, statePhase{seq: 3, total: 2, done: 1, landOpen: 1, runBranch: "swarm/phase-13", runState: "done",
		landingState: "pr_open", prURL: "https://example.test/pr/13", prNumber: 13,
		prStatus: `{"state":"open","ci":"success","review":"none"}`, runEnded: 3 * time.Hour})
	// Not listed: a phase that never ran (a run moves it), a merged one, a
	// running one, and one whose doc and counters say done.
	f.phase(alpha, statePhase{seq: 4, total: 3, done: 0})
	f.phase(alpha, statePhase{seq: 5, total: 2, done: 1, landOpen: 1, runBranch: "swarm/phase-15", runState: "done", landingState: "merged", runEnded: time.Hour})
	f.phase(alpha, statePhase{seq: 6, total: 2, done: 1, runBranch: "swarm/phase-16", runState: "running"})
	f.phase(alpha, statePhase{seq: 7, total: 2, done: 2, runBranch: "swarm/phase-17", runState: "done", docStatus: "done", runEnded: time.Hour})
	archived := f.task(1, "2026-09-01-old", "Old", f.ago(24*time.Hour))
	f.phase(archived, statePhase{seq: 1, total: 2, done: 1, manualOpen: 1, runBranch: "swarm/phase-21", runState: "done", runEnded: time.Hour})
	beta := f.task(2, "2026-12-02-beta", "Beta", nil)
	betaPhase := f.phase(beta, statePhase{seq: 1, total: 2, done: 1, manualOpen: 1, runBranch: "swarm/phase-31", runState: "done", runEnded: time.Hour})

	got := phaseItems(getNeedsYou(t, srv.URL+"/api/needs-you?project=-work-alpha").Items)
	codes := map[int64]string{}
	for _, it := range got {
		codes[it.Phase.PhaseID] = codeOf(it)
	}
	want := map[int64]string{
		manual:    phasestate.CodeManualOpen,
		notPushed: phasestate.CodeNotPushed,
		openPR:    phasestate.CodePROpen,
	}
	if len(codes) != len(want) {
		t.Fatalf("alpha phase items = %v, want %v", codes, want)
	}
	for id, code := range want {
		if codes[id] != code {
			t.Errorf("phase %d code = %q, want %q", id, codes[id], code)
		}
	}

	// ?project= scopes the source; the archived plan is never listed.
	scoped := phaseItems(getNeedsYou(t, srv.URL+"/api/needs-you?project=-work-beta").Items)
	if len(scoped) != 1 || scoped[0].Phase.PhaseID != betaPhase {
		t.Fatalf("scoped to beta = %+v", scoped)
	}
	for _, it := range phaseItems(getNeedsYou(t, srv.URL+"/api/needs-you").Items) {
		if it.Phase.PlanTitle == "Old" {
			t.Errorf("archived plan listed: %+v", it)
		}
	}
}

// The git answer is asked only for a phase shaped like a close.
func TestNeedsYouPhaseStatesAsksGitOnlyForCloseShape(t *testing.T) {
	srv, db := needsYouServerDB(t)
	s := newStateFixture(t, db)
	var asked []int64
	needsYouLanded = func(_ *sql.DB, phaseID int64, _ string) bool {
		asked = append(asked, phaseID)
		return phaseID == s.landedPhase
	}
	getNeedsYou(t, srv.URL+"/api/needs-you")
	if len(asked) != 1 || asked[0] != s.landedPhase {
		t.Fatalf("git asked for %v, want only the close-shaped phase %d", asked, s.landedPhase)
	}
}

func TestNeedsYouPhaseStatesJSONShape(t *testing.T) {
	srv, db := needsYouServerDB(t)
	newStateFixture(t, db)
	res, err := http.Get(srv.URL + "/api/needs-you?project=-work-alpha")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var body struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	var phases int
	for _, it := range body.Items {
		if string(it["kind"]) != `"phase"` {
			if _, has := it["state"]; has {
				t.Errorf("a %s item carries state: %s", it["kind"], raw)
			}
			continue
		}
		phases++
		for _, k := range []string{"taskId", "planExternalId", "planTitle", "phaseId", "seq", "name"} {
			if !strings.Contains(string(it["phase"]), `"`+k+`":`) {
				t.Errorf("phase lacks %q: %s", k, it["phase"])
			}
		}
		for _, k := range []string{`"blocker":{"code":`, `"next":`, `"others":`, `"story":`, `"checks":`} {
			if !strings.Contains(string(it["state"]), k) {
				t.Errorf("state lacks %s: %s", k, it["state"])
			}
		}
		if _, has := it["decision"]; has {
			t.Errorf("a phase item carries the old decision payload: %s", raw)
		}
	}
	if phases != 3 {
		t.Fatalf("phase items = %d, want 3: %s", phases, raw)
	}
}

func TestSortNeedsYouPhaseWaitsLast(t *testing.T) {
	at := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	st := func(enabled bool) *phasestate.PhaseState {
		return &phasestate.PhaseState{Next: &phasestate.Action{ID: phasestate.ActionMergePR, Enabled: enabled}}
	}
	items := []needsYouItem{
		{Kind: needsYouPhaseKind, Phase: &needsYouPhase{PhaseID: 1}, State: st(false), at: at.Add(-5 * time.Hour)},
		{Kind: needsYouPhaseKind, Phase: &needsYouPhase{PhaseID: 9}, State: st(true), at: at},
		{Kind: needsYouPhaseKind, Phase: &needsYouPhase{PhaseID: 3}, State: st(true), at: at},
		{Kind: needsYouFailed, SessionID: 50, at: at},
		{Kind: needsYouWorktreeCleanup, Cleanup: &needsYouCleanup{ID: 2}, at: at},
	}
	sortNeedsYou(items)
	var order []string
	for _, it := range items {
		s := it.Kind
		if it.Phase != nil {
			s += "#" + strconv.FormatInt(it.Phase.PhaseID, 10)
		}
		order = append(order, s)
	}
	if want := "failed phase#3 phase#9 worktree_cleanup phase#1"; strings.Join(order, " ") != want {
		t.Fatalf("order = %s\nwant    %s", strings.Join(order, " "), want)
	}
}

// A skipped phase is settled by the operator: whatever its counters still say
// (here [MANUAL] open, which queues the same shape un-skipped), it is not listed.
func TestNeedsYouPhaseStatesSkippedIsNotListed(t *testing.T) {
	srv, db := needsYouServerDB(t)
	stubLanded(t)
	f := phaseStateDB{t: t, db: db, now: time.Now().UTC()}
	plan := f.task(1, "2026-12-06-skip", "Skip", nil)
	listed := f.phase(plan, statePhase{seq: 1, total: 3, done: 2, manualOpen: 1, runBranch: "swarm/phase-41", runState: "done", runEnded: 2 * time.Hour})
	skipped := f.phase(plan, statePhase{seq: 2, total: 3, done: 2, manualOpen: 1, runBranch: "swarm/phase-42", runState: "done", docStatus: "skipped", runEnded: 2 * time.Hour})

	ids := map[int64]bool{}
	for _, it := range phaseItems(getNeedsYou(t, srv.URL+"/api/needs-you").Items) {
		ids[it.Phase.PhaseID] = true
	}
	if !ids[listed] {
		t.Errorf("the un-skipped control phase %d is not listed", listed)
	}
	if ids[skipped] {
		t.Errorf("skipped phase %d is listed", skipped)
	}
}
