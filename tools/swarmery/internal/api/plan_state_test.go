package api

// SC-17 over HTTP: with SWARMERY_PLAN_BRANCH_MODE on, a plan kept in the
// project's specs/ is local, pr-open or merged, and the dashboard sees it:
//
//   - starting a phase of a plan whose plan/<id> branch is under review is
//     refused 409 plan-unmerged — its work must not build on a plan the
//     default branch does not have yet;
//   - the epic DTO carries planState (and planPr once a PR is known);
//   - approving the wizard's third stage with {"openPr": true} sends the plan
//     for review (planPROpener), and a failed PR does not undo the approval;
//   - POST /api/epics/{taskId}/plan-pr is the retry of that.
//
// With the setting off none of it is visible: no planState, no offer, phases
// start as they always did.
//
// The world: a bare "origin" whose default branch (main) holds plan
// 001-alpha, the operator's checkout of it (the project root) holding the
// wizard's draft 003-bulk-export, and a teammate's clone that pushes plan
// branches. Never a real remote.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

const (
	psDraftID  = "003-bulk-export"
	psMergedID = "001-alpha"
)

type planStateWorld struct {
	t      *testing.T
	base   string
	origin string
	code   string
	mate   string
	db     *sql.DB
	srv    *httptest.Server
}

// newPlanStateWorld builds the repos, indexes the checkout's specs/ the way
// the daemon does and serves the API over it. mode is the value of
// SWARMERY_PLAN_BRANCH_MODE ("" leaves it unset).
func newPlanStateWorld(t *testing.T, mode string, before func(w *planStateWorld)) *planStateWorld {
	t.Helper()
	base := t.TempDir()
	w := &planStateWorld{
		t:      t,
		base:   base,
		origin: filepath.Join(base, "host", "acme.git"),
		code:   filepath.Join(base, "code", "acme"),
		mate:   filepath.Join(base, "mate", "acme"),
	}
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv("GIT_AUTHOR_NAME", "Plan State Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "plan-state@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "Plan State Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "plan-state@example.test")
	t.Setenv("AGENT_WORKSPACE_ROOT", filepath.Join(home, "swarmery-workspace"))
	t.Setenv("SWARMERY_WORKSPACE_ROOT", filepath.Join(home, "swarmery-workspace"))
	if mode == "" {
		t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "")
		os.Unsetenv("SWARMERY_PLAN_BRANCH_MODE")
	} else {
		t.Setenv("SWARMERY_PLAN_BRANCH_MODE", mode)
	}

	seed := filepath.Join(base, "seed")
	psGit(t, base, "init", "-q", "-b", "main", seed)
	psWrite(t, filepath.Join(seed, "README.md"), "# acme\n")
	psWritePlan(t, seed, psMergedID, "Alpha")
	psGit(t, seed, "add", "-A")
	psGit(t, seed, "commit", "-q", "-m", "seed")
	if err := os.MkdirAll(filepath.Dir(w.origin), 0o755); err != nil {
		t.Fatal(err)
	}
	psGit(t, base, "init", "-q", "--bare", "-b", "main", w.origin)
	psGit(t, seed, "push", "-q", w.origin, "main")
	for _, dir := range []string{w.code, w.mate} {
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		psGit(t, base, "clone", "-q", w.origin, dir)
	}
	// The wizard's draft: untracked files under specs/<id>/.
	psWritePlan(t, w.code, psDraftID, "Bulk export")

	if before != nil {
		before(w)
	}

	db, err := store.Open(filepath.Join(home, ".swarmery", "swarmery.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	w.db = db
	if _, err := db.Exec(`INSERT INTO projects (id, path, slug, name, first_seen)
		VALUES (1, ?, 'acme', 'Acme', '2026-12-01T00:00:00Z')`, w.code); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	root := os.Getenv("SWARMERY_WORKSPACE_ROOT")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := wsingest.New(db, wsingest.Config{WorkspaceRoot: root}).Scan(); err != nil {
		t.Fatalf("scan: %v", err)
	}

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	w.srv = httptest.NewServer(h)
	t.Cleanup(w.srv.Close)
	return w
}

// matePushesPlanBranch puts plan id on plan/<id> on the host — the plan is
// under review — and the operator fetches.
func (w *planStateWorld) matePushesPlanBranch(id, title string) {
	w.t.Helper()
	psGit(w.t, w.mate, "checkout", "-q", "-B", "plan/"+id, "origin/main")
	psWritePlan(w.t, w.mate, id, title)
	psGit(w.t, w.mate, "add", "-A")
	psGit(w.t, w.mate, "commit", "-q", "-m", "plan "+id)
	psGit(w.t, w.mate, "push", "-q", "origin", "plan/"+id)
	psGit(w.t, w.mate, "checkout", "-q", "main")
	psGit(w.t, w.code, "fetch", "-q", "origin")
}

func (w *planStateWorld) taskID(externalID string) int64 {
	w.t.Helper()
	var id int64
	if err := w.db.QueryRow(`SELECT id FROM tasks WHERE external_id = ? ORDER BY id DESC LIMIT 1`,
		externalID).Scan(&id); err != nil {
		w.t.Fatalf("task %s: %v", externalID, err)
	}
	return id
}

func (w *planStateWorld) phaseID(taskID int64, seq int) int64 {
	w.t.Helper()
	var id int64
	if err := w.db.QueryRow(`SELECT id FROM epic_phases WHERE workspace_task_id = ? AND seq = ?`,
		taskID, seq).Scan(&id); err != nil {
		w.t.Fatalf("phase %d of task %d: %v", seq, taskID, err)
	}
	return id
}

// epics is GET /api/epics?projectId=1 decoded loosely, keyed by externalId, so
// an absent field stays absent.
func (w *planStateWorld) epics() map[string]map[string]any {
	w.t.Helper()
	resp, err := http.Get(w.srv.URL + "/api/epics?projectId=1")
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("GET /api/epics = %d", resp.StatusCode)
	}
	var list []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		w.t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, e := range list {
		if id, _ := e["externalId"].(string); id != "" {
			out[id] = e
		}
	}
	return out
}

func (w *planStateWorld) epic(externalID string) map[string]any {
	w.t.Helper()
	e, ok := w.epics()[externalID]
	if !ok {
		w.t.Fatalf("GET /api/epics has no plan %s", externalID)
	}
	return e
}

// runPhase1 starts phase 1 of plan id through the phase-run route and returns
// the status and the decoded body.
func (w *planStateWorld) runPhase1(id string) (int, map[string]any) {
	w.t.Helper()
	attachPhaseRun(w.t, w.db, &phaseStubRunner{}, true)
	task := w.taskID(id)
	resp := postPhase(w.t, phaseRunURL(w.srv, task, w.phaseID(task, 1)))
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode, body
}

// ─── phase start ────────────────────────────────────────────────────────────

// SC-17: a phase of a plan under review does not start.
func TestSC17_PhaseOfPROpenPlanIsRefusedPlanUnmerged(t *testing.T) {
	w := newPlanStateWorld(t, "1", func(w *planStateWorld) {
		w.matePushesPlanBranch(psDraftID, "Bulk export")
	})
	status, body := w.runPhase1(psDraftID)
	if status != http.StatusConflict {
		t.Fatalf("run phase of a pr-open plan = %d %v, want 409", status, body)
	}
	if body["code"] != "plan-unmerged" {
		t.Errorf("code = %v, want plan-unmerged (body %v)", body["code"], body)
	}
	if msg, _ := body["error"].(string); strings.TrimSpace(msg) == "" {
		t.Errorf("the refusal carries no message: %v", body)
	}
}

// SC-17: a local plan still starts — by borrowing, as today.
func TestSC17_PhaseOfLocalPlanStartsWithTheSettingOn(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	if status, body := w.runPhase1(psDraftID); status != http.StatusAccepted {
		t.Fatalf("run phase of a local plan = %d %v, want 202", status, body)
	}
}

// SC-17: with the setting off a plan branch on the host changes nothing.
func TestSC17_SettingOffPhaseOfPlanUnderReviewStartsAsBefore(t *testing.T) {
	w := newPlanStateWorld(t, "0", func(w *planStateWorld) {
		w.matePushesPlanBranch(psDraftID, "Bulk export")
	})
	if status, body := w.runPhase1(psDraftID); status != http.StatusAccepted {
		t.Fatalf("run phase with the setting off = %d %v, want 202 as before", status, body)
	}
}

// ─── the epic DTO ───────────────────────────────────────────────────────────

// SC-17: the epic DTO carries each plan's state.
func TestSC17_EpicDTOCarriesPlanState(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	epics := w.epics()
	for id, want := range map[string]string{psDraftID: "local", psMergedID: "merged"} {
		e, ok := epics[id]
		if !ok {
			t.Fatalf("GET /api/epics has no plan %s", id)
		}
		if got := e["planState"]; got != want {
			t.Errorf("%s planState = %v, want %q", id, got, want)
		}
	}
}

// SC-17: a plan under review reads pr-open on the wire.
func TestSC17_EpicDTOPlanStatePROpen(t *testing.T) {
	w := newPlanStateWorld(t, "1", func(w *planStateWorld) {
		w.matePushesPlanBranch(psDraftID, "Bulk export")
	})
	if got := w.epic(psDraftID)["planState"]; got != "pr-open" {
		t.Errorf("planState = %v, want pr-open", got)
	}
}

// SC-17: with the setting off the DTO has no planState at all.
func TestSC17_SettingOffEpicDTOHasNoPlanState(t *testing.T) {
	w := newPlanStateWorld(t, "0", func(w *planStateWorld) {
		w.matePushesPlanBranch(psDraftID, "Bulk export")
	})
	for id, e := range w.epics() {
		if _, ok := e["planState"]; ok {
			t.Errorf("%s carries planState %v with the setting off", id, e["planState"])
		}
		if _, ok := e["planPr"]; ok {
			t.Errorf("%s carries planPr %v with the setting off", id, e["planPr"])
		}
	}
}

// ─── the wizard's third stage ───────────────────────────────────────────────

// openerCalls swaps planPROpener for a recorder answering with result/err.
type openerCalls struct {
	mu  sync.Mutex
	ids []string
}

func (c *openerCalls) list() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.ids...)
}

func recordOpener(t *testing.T, err error) *openerCalls {
	t.Helper()
	calls := &openerCalls{}
	prev := planPROpener
	planPROpener = func(_ context.Context, _ *sql.DB, h planhome.Home, planID string) (planstate.Info, error) {
		calls.mu.Lock()
		calls.ids = append(calls.ids, planID)
		calls.mu.Unlock()
		if err != nil {
			return planstate.Info{State: planstate.Local, Dir: filepath.Join(h.SpecsDir, planID)}, err
		}
		return planstate.Info{
			State:    planstate.PROpen,
			Branch:   "plan/" + planID,
			PRNumber: 7,
			PRURL:    "https://code.example.test/acme/pull/7",
		}, nil
	}
	t.Cleanup(func() { planPROpener = prev })
	return calls
}

// awaitPhasesReview attaches a planning service and parks a wizard at the
// third stop, its plan the checkout's draft.
func (w *planStateWorld) awaitPhasesReview(uuid string) {
	w.t.Helper()
	svc := planning.NewService(w.db, &planStubRunner{})
	svc.UUID = func() string { return uuid }
	AttachPlanning(svc)
	w.t.Cleanup(func() { AttachPlanning(nil) })
	seedWizard(w.t, w.db, uuid, planning.StatusAwaitingReview, false)
	seedPlannerSession(w.t, w.db, 906, uuid)
	if _, err := w.db.Exec(`UPDATE planning_sessions SET stage='phases', plan_dir=? WHERE session_uuid=?`,
		filepath.Join(w.code, "specs", psDraftID), uuid); err != nil {
		w.t.Fatal(err)
	}
}

func (w *planStateWorld) approve(body any) (int, map[string]any) {
	w.t.Helper()
	resp := postPlanningJSON(w.t, w.srv.URL+"/api/projects/1/planning/stage/approve", body)
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// SC-17: approving the third stage with openPr:true sends the plan for review.
func TestSC17_ApprovePhasesWithOpenPRCallsOpenPlanPR(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	calls := recordOpener(t, nil)
	w.awaitPhasesReview("uuid-plan-pr")

	status, out := w.approve(map[string]any{"openPr": true})
	if status != http.StatusOK {
		t.Fatalf("approve phases = %d %v, want 200", status, out)
	}
	if out["status"] != planning.StatusDone {
		t.Errorf("status = %v, want done", out["status"])
	}
	if got := calls.list(); len(got) != 1 || got[0] != psDraftID {
		t.Fatalf("OpenPlanPR calls = %v, want exactly [%s]", got, psDraftID)
	}
	pr, _ := out["planPr"].(map[string]any)
	if pr == nil || pr["state"] != "pr-open" {
		t.Errorf("planPr = %v, want state pr-open", out["planPr"])
	}
}

// SC-17: without the flag the approval opens nothing.
func TestSC17_ApprovePhasesWithoutOpenPRDoesNotOpen(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	calls := recordOpener(t, nil)
	w.awaitPhasesReview("uuid-plan-no-pr")
	if status, out := w.approve(map[string]any{"openPr": false}); status != http.StatusOK || out["status"] != planning.StatusDone {
		t.Fatalf("approve phases = %d %v, want 200 done", status, out)
	}
	if got := calls.list(); len(got) != 0 {
		t.Errorf("OpenPlanPR called %v without openPr", got)
	}
}

// SC-17: a failed PR does not undo the approval: the wizard is done, the plan
// stays local, and the answer names the error.
func TestSC17_FailedPlanPRKeepsTheApproval(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	recordOpener(t, errors.New("push refused: no push access"))
	w.awaitPhasesReview("uuid-plan-pr-fails")

	status, out := w.approve(map[string]any{"openPr": true})
	if status != http.StatusOK || out["status"] != planning.StatusDone {
		t.Fatalf("approve phases = %d %v, want 200 done", status, out)
	}
	if s := wizardStatusInDB(t, w.db, "uuid-plan-pr-fails"); s != planning.StatusDone {
		t.Errorf("wizard status = %q, want done", s)
	}
	pr, _ := out["planPr"].(map[string]any)
	if pr == nil {
		t.Fatalf("no planPr in %v", out)
	}
	if msg, _ := pr["error"].(string); !strings.Contains(msg, "no push access") {
		t.Errorf("planPr.error = %v, want the provider's error", pr["error"])
	}
	if pr["state"] != "local" {
		t.Errorf("planPr.state = %v, want local", pr["state"])
	}
}

// SC-17: with the setting off the flag is ignored — approval as before.
func TestSC17_SettingOffApproveIgnoresOpenPR(t *testing.T) {
	w := newPlanStateWorld(t, "0", nil)
	calls := recordOpener(t, nil)
	w.awaitPhasesReview("uuid-plan-pr-off")
	status, out := w.approve(map[string]any{"openPr": true})
	if status != http.StatusOK || out["status"] != planning.StatusDone {
		t.Fatalf("approve phases = %d %v, want 200 done", status, out)
	}
	if got := calls.list(); len(got) != 0 {
		t.Errorf("OpenPlanPR called %v with the setting off", got)
	}
	if _, ok := out["planPr"]; ok {
		t.Errorf("planPr %v in the answer with the setting off", out["planPr"])
	}
}

// SC-17: the wizard's status offers the PR at a specs/ plan only with the
// setting on.
func TestSC17_WizardStatusOffersPlanPR(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want bool
	}{{"1", true}, {"0", false}} {
		t.Run("mode="+tc.mode, func(t *testing.T) {
			w := newPlanStateWorld(t, tc.mode, nil)
			w.awaitPhasesReview("uuid-offer-" + tc.mode)
			resp, err := http.Get(w.srv.URL + "/api/projects/1/planning")
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var out map[string]any
			_ = json.NewDecoder(resp.Body).Decode(&out)
			if got, _ := out["planPrOffer"].(bool); got != tc.want {
				t.Errorf("planPrOffer = %v, want %v", out["planPrOffer"], tc.want)
			}
		})
	}
}

// ─── the retry route ────────────────────────────────────────────────────────

// SC-17: POST /api/epics/{taskId}/plan-pr opens the plan's PR again.
func TestSC17_PlanPRRetryRoute(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	calls := recordOpener(t, nil)
	resp := postPlanningJSON(t, fmt.Sprintf("%s/api/epics/%d/plan-pr", w.srv.URL, w.taskID(psDraftID)), nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST plan-pr = %d, want 200", resp.StatusCode)
	}
	if got := calls.list(); len(got) != 1 || got[0] != psDraftID {
		t.Errorf("OpenPlanPR calls = %v, want [%s]", got, psDraftID)
	}
}

// SC-17: the retry route does not exist for the client with the setting off.
func TestSC17_SettingOffPlanPRRouteIsNotFound(t *testing.T) {
	w := newPlanStateWorld(t, "0", nil)
	calls := recordOpener(t, nil)
	resp := postPlanningJSON(t, fmt.Sprintf("%s/api/epics/%d/plan-pr", w.srv.URL, w.taskID(psDraftID)), nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("POST plan-pr with the setting off = %d, want 404", resp.StatusCode)
	}
	if got := calls.list(); len(got) != 0 {
		t.Errorf("OpenPlanPR called %v with the setting off", got)
	}
}

// ─── the merge route ────────────────────────────────────────────────────────

func TestPlanPRMergeRoute(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		err        error
		status     int
		calls      int
	}{
		{"merged", "1", nil, http.StatusOK, 1},
		{"refused", "1", planstate.ErrPlanCI, http.StatusUnprocessableEntity, 1},
		{"setting off", "0", nil, http.StatusNotFound, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newPlanStateWorld(t, tc.mode, nil)
			var calls []string
			prev := planPRMerger
			planPRMerger = func(_ context.Context, _ *sql.DB, _ planhome.Home, id string) (planstate.Info, error) {
				calls = append(calls, id)
				if tc.err != nil {
					return planstate.Info{State: planstate.PROpen, PRNumber: 7}, tc.err
				}
				return planstate.Info{State: planstate.Merged, PRNumber: 7}, nil
			}
			t.Cleanup(func() { planPRMerger = prev })

			resp := postPlanningJSON(t, fmt.Sprintf("%s/api/epics/%d/plan-pr/merge", w.srv.URL, w.taskID(psDraftID)), nil)
			defer resp.Body.Close()
			if resp.StatusCode != tc.status {
				t.Fatalf("POST plan-pr/merge = %d, want %d", resp.StatusCode, tc.status)
			}
			if len(calls) != tc.calls || (tc.calls == 1 && calls[0] != psDraftID) {
				t.Errorf("merge calls = %v, want %d of %s", calls, tc.calls, psDraftID)
			}
			var body map[string]any
			_ = json.NewDecoder(resp.Body).Decode(&body)
			pr, _ := body["planPr"].(map[string]any)
			switch tc.name {
			case "merged":
				if pr["state"] != "merged" {
					t.Errorf("planPr = %v, want state merged", pr)
				}
			case "refused":
				if body["code"] != "plan-pr-merge-failed" || pr["state"] != "pr-open" {
					t.Errorf("body = %v, want plan-pr-merge-failed with the plan pr-open", body)
				}
			}
		})
	}
}

// ─── fixtures ───────────────────────────────────────────────────────────────

func psWritePlan(t *testing.T, root, id, title string) {
	t.Helper()
	dir := filepath.Join(root, "specs", id)
	psWrite(t, filepath.Join(dir, "README.md"), fmt.Sprintf(`# %s

**Started:** 2026-12-18 · **Status:** active

Objective: ship %s.

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Core | `+"`phase-1-core.md`"+` | — |
`, title, title))
	psWrite(t, filepath.Join(dir, "phase-1-core.md"), fmt.Sprintf(`# Phase 1 — Core of %s

## Acceptance criteria

- [ ] The core exists.

## Completion Report
`, title))
}

func psWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func psGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s (in %s): %v\n%s", strings.Join(args, " "), dir, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}
