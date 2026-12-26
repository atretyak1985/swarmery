package api

// SC-21 over HTTP: where the daemon writes a file of a plan that is already in
// the default branch (planState merged). Nobody writes straight into the
// default branch — the operator's checkout of it is never dirtied:
//
//   - the operator's answer to a phase decision is committed on that phase's
//     run branch;
//   - an applied revision, a [LAND] tick and an edit made on the dashboard go
//     to the plan's overlay (planstate.OverlayDir) — the content its record
//     branch plan/<id>-record is built from — and the doc endpoint serves them
//     back at once (origin "overlay");
//   - a phase whose document has such an edit not yet merged does not start:
//     409 plan-record-unmerged, while another phase of the plan starts;
//   - the document of a phase that is running is read-only to the dashboard:
//     409 plan-tracked-readonly.
//
// A local plan keeps today's behaviour: every write goes to its dir in the
// working tree — with plan branch mode on by default.
//
// The world is plan_state_test.go's (newPlanStateWorld), with the merged plan
// 001-alpha given two independent phases and a [LAND] criterion in phase 1.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planrev"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

const (
	prDoc1 = "phase-1-core.md"
	prDoc2 = "phase-2-ui.md"

	prLandLine = "- [ ] [LAND] The phase's PR is merged into main."

	prReadme = `# Alpha

**Started:** 2026-12-18 · **Status:** active

Objective: ship Alpha.

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Core | ` + "`phase-1-core.md`" + ` | — |
| 2 | UI | ` + "`phase-2-ui.md`" + ` | — |
`

	prDoc1Body = `# Phase 1 — Core of Alpha

## Acceptance criteria

- [ ] The core exists.
` + prLandLine + `

## Completion Report
`

	prDoc2Body = `# Phase 2 — UI of Alpha

## Acceptance criteria

- [ ] The UI exists.

## Completion Report
`
)

// prTwoPhases gives the merged plan 001-alpha two independent phases on the
// default branch (phase 1 with a [LAND] criterion) and brings the operator's
// checkout up to date — the plan as the daemon then indexes it.
func prTwoPhases(w *planStateWorld) {
	w.t.Helper()
	dir := filepath.Join(w.mate, "specs", psMergedID)
	psWrite(w.t, filepath.Join(dir, "README.md"), prReadme)
	psWrite(w.t, filepath.Join(dir, prDoc1), prDoc1Body)
	psWrite(w.t, filepath.Join(dir, prDoc2), prDoc2Body)
	psGit(w.t, w.mate, "add", "-A")
	psGit(w.t, w.mate, "commit", "-q", "-m", "plan 001-alpha: two phases")
	psGit(w.t, w.mate, "push", "-q", "origin", "main")
	psGit(w.t, w.code, "pull", "-q", "--ff-only", "origin", "main")
}

// prMergedWorld is the world with branch mode on and 001-alpha in two phases.
func prMergedWorld(t *testing.T) *planStateWorld {
	t.Helper()
	w := newPlanStateWorld(t, "1", prTwoPhases)
	if got := w.epic(psMergedID)["planState"]; got != "merged" {
		t.Fatalf("fixture: %s planState = %v, want merged", psMergedID, got)
	}
	return w
}

// prDo sends one JSON request to the API and decodes the answer loosely.
func (w *planStateWorld) prDo(method, path string, body any) (int, map[string]any) {
	w.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			w.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, w.srv.URL+path, rd)
	if err != nil {
		w.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{"raw": string(raw)}
	}
	return resp.StatusCode, out
}

func prDocsPath(task int64, rel string) string {
	return fmt.Sprintf("/api/epics/%d/docs?path=%s", task, url.QueryEscape(rel))
}

// prGetDoc is GET /api/epics/{task}/docs?path=rel → content, origin.
func (w *planStateWorld) prGetDoc(task int64, rel string) (string, string) {
	w.t.Helper()
	status, body := w.prDo(http.MethodGet, prDocsPath(task, rel), nil)
	if status != http.StatusOK {
		w.t.Fatalf("GET docs %s = %d %v", rel, status, body)
	}
	content, _ := body["content"].(string)
	origin, _ := body["origin"].(string)
	return content, origin
}

// prRunPhase starts phase seq of task through the phase-run route.
func (w *planStateWorld) prRunPhase(task int64, seq int) (int, map[string]any) {
	w.t.Helper()
	return w.prDo(http.MethodPost, fmt.Sprintf("/api/epics/%d/phases/%d/run", task, w.phaseID(task, seq)), nil)
}

// prAttachRuns wires a phase-run service that cuts real worktrees of the
// operator's checkout (a merged plan's phase runs on a branch of it) and runs
// the stub executor r.
func (w *planStateWorld) prAttachRuns(r *phaseStubRunner, sync bool) *phaserun.Service {
	w.t.Helper()
	mgr := &worktree.Manager{Git: worktree.ExecGit{}, Root: filepath.Join(w.base, "worktrees")}
	return attachPhaseRunWt(w.t, w.db, r, sync, mgr)
}

// prOverlayFile is rel in the plan's overlay dir.
func (w *planStateWorld) prOverlayFile(id, rel string) string {
	w.t.Helper()
	home, err := planhome.Resolve(w.code)
	if err != nil {
		w.t.Fatal(err)
	}
	return filepath.Join(planstate.OverlayDir(home, id), rel)
}

// prCheckoutUntouched fails when a tracked file of the operator's checkout
// changed: the default branch is never written to directly.
func (w *planStateWorld) prCheckoutUntouched() {
	w.t.Helper()
	if st := psGit(w.t, w.code, "status", "--porcelain", "--untracked-files=no"); st != "" {
		w.t.Errorf("the operator's checkout of the default branch was written to:\n%s", st)
	}
}

func prCheckoutDoc(t *testing.T, w *planStateWorld, id, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(w.code, "specs", id, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func prLineIndex(t *testing.T, doc, line string) int {
	t.Helper()
	for i, l := range strings.Split(doc, "\n") {
		if l == line {
			return i
		}
	}
	t.Fatalf("fixture: %q is not a line of the doc", line)
	return -1
}

// ─── merged plan: the answer to a phase decision ───────────────────────────

// SC-21: the operator's answer to a decision of a merged plan's phase is a
// commit on that phase's run branch — the doc on the branch carries the D-n
// line, the commit touches the phase doc alone, the checkout of the default
// branch is not written to, and the doc endpoint serves the answer back.
func TestPlanRecord_SC21_DecisionAnswerIsCommittedOnTheRunBranch(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	p1 := w.phaseID(task, 1)
	branch, _ := w.pdsRunBranch(p1, false)
	before := psGit(t, w.code, "rev-parse", branch)

	d, created, err := store.UpsertStopDecision(w.db, task, p1, "the run touched a protected path",
		phaserun.GuardOptions, "{}", "2026-12-20T09:00:00Z")
	if err != nil || !created {
		t.Fatalf("raise decision: created=%v err=%v", created, err)
	}
	status, body := w.prDo(http.MethodPost,
		fmt.Sprintf("/api/epics/%d/phases/%d/decisions/%s", task, p1, d.DecisionID), map[string]any{"option": "reject"})
	if status != http.StatusOK {
		t.Fatalf("answer = %d %v, want 200", status, body)
	}

	rel := "specs/" + psMergedID + "/" + prDoc1
	after := psGit(t, w.code, "rev-parse", branch)
	if after == before {
		t.Fatalf("the run branch %s did not move: the answer was not committed on it", branch)
	}
	if n := psGit(t, w.code, "rev-list", "--count", before+".."+after); n != "1" {
		t.Errorf("the answer added %s commit(s) to %s, want 1", n, branch)
	}
	if files := psGit(t, w.code, "diff-tree", "--no-commit-id", "--name-only", "-r", after); files != rel {
		t.Errorf("the answer's commit touches %q, want only %s", files, rel)
	}
	onBranch := psGit(t, w.code, "show", after+":"+rel)
	if !strings.Contains(onBranch, "**"+d.DecisionID+"**") || !strings.Contains(onBranch, "reject") {
		t.Errorf("the doc on %s carries no answered %s line:\n%s", branch, d.DecisionID, onBranch)
	}
	if strings.Contains(prCheckoutDoc(t, w, psMergedID, prDoc1), "**"+d.DecisionID+"**") {
		t.Error("the answer was written into the checkout of the default branch")
	}
	w.prCheckoutUntouched()

	content, origin := w.prGetDoc(task, prDoc1)
	if origin != planstate.OriginBranch || !strings.Contains(content, "**"+d.DecisionID+"**") {
		t.Errorf("GET docs after the answer = origin %q:\n%s\nwant the run branch's doc with the answer", origin, content)
	}
}

// ─── merged plan: revision, [LAND] tick, dashboard edit ────────────────────

// SC-21: an edit made on the dashboard (PUT docs) of a merged plan's phase doc
// goes to the plan's overlay, not into the checkout, and is served back at once.
func TestPlanRecord_SC21_DashboardEditGoesToTheOverlayAndIsServedBack(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	edited := prDoc1Body + "\nA note the operator added on the dashboard.\n"

	if status, body := w.prDo(http.MethodPut, prDocsPath(task, prDoc1), map[string]any{"content": edited}); status != http.StatusOK {
		t.Fatalf("PUT docs = %d %v, want 200", status, body)
	}

	if got := prCheckoutDoc(t, w, psMergedID, prDoc1); got != prDoc1Body {
		t.Errorf("the checkout's doc changed:\n%s", got)
	}
	w.prCheckoutUntouched()
	if raw, err := os.ReadFile(w.prOverlayFile(psMergedID, prDoc1)); err != nil || string(raw) != edited {
		t.Errorf("overlay copy = %q, %v; want the edit", raw, err)
	}
	if content, origin := w.prGetDoc(task, prDoc1); origin != planstate.OriginOverlay || content != edited {
		t.Errorf("GET docs after the edit = origin %q:\n%s\nwant origin %q and the edit", origin, content, planstate.OriginOverlay)
	}
}

// SC-21: the [LAND] tick of a merged plan's phase goes to the overlay and is
// served back at once; the checkout keeps the unticked line.
func TestPlanRecord_SC21_LandTickGoesToTheOverlayAndIsServedBack(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	line := prLineIndex(t, prDoc1Body, prLandLine)
	ticked := strings.Replace(prLandLine, "- [ ] ", "- [x] ", 1)

	if status, body := w.prDo(http.MethodPatch, prDocsPath(task, prDoc1), map[string]any{"line": line, "done": true}); status != http.StatusOK {
		t.Fatalf("PATCH docs (tick [LAND]) = %d %v, want 200", status, body)
	}

	if got := prCheckoutDoc(t, w, psMergedID, prDoc1); got != prDoc1Body {
		t.Errorf("the checkout's doc changed:\n%s", got)
	}
	w.prCheckoutUntouched()
	if raw, err := os.ReadFile(w.prOverlayFile(psMergedID, prDoc1)); err != nil || !strings.Contains(string(raw), ticked) {
		t.Errorf("overlay copy = %q, %v; want the [LAND] line ticked", raw, err)
	}
	if content, origin := w.prGetDoc(task, prDoc1); origin != planstate.OriginOverlay || !strings.Contains(content, ticked) {
		t.Errorf("GET docs after the tick = origin %q:\n%s\nwant origin %q with the [LAND] line ticked", origin, content, planstate.OriginOverlay)
	}
}

// A merge first seen by POST …/landing/refresh, not by the background poller,
// ticks [LAND] in the plan's overlay too: a tick written into the mirror is
// gone at its next sync, and the phases that depend on this one never start.
func TestPlanRecord_MergeSeenByARefreshTicksLandInTheOverlay(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	p1 := w.phaseID(task, 1)
	if _, err := w.db.Exec(`UPDATE epic_phases SET run_state = 'done', landing_state = 'pr_open', pr_url = ?,
		pr_number = 77, pr_provider = 'github' WHERE id = ?`, landTestPRURL, p1); err != nil {
		t.Fatal(err)
	}
	useFakeLandStatus(t, &repoprovider.FakeExec{Out: map[string]string{
		"git remote": "git@github.com:acme/widgets.git\n",
		"gh pr":      ghPRView("MERGED", "2026-12-20T11:00:00Z", "APPROVED", ghCheckOK),
	}})
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })

	status, body := w.prDo(http.MethodPost, fmt.Sprintf("/api/epics/%d/phases/%d/landing/refresh", task, p1), nil)
	if status != http.StatusOK || body["state"] != landingMerged {
		t.Fatalf("refresh = %d %v, want 200 merged", status, body)
	}

	ticked := strings.Replace(prLandLine, "[ ]", "[x]", 1)
	raw, err := os.ReadFile(w.prOverlayFile(psMergedID, prDoc1))
	if err != nil {
		t.Fatalf("the [LAND] tick did not reach the plan's overlay: %v", err)
	}
	if !strings.Contains(string(raw), ticked) {
		t.Errorf("the overlay's doc has no ticked [LAND] line:\n%s", raw)
	}
	if content, origin := w.prGetDoc(task, prDoc1); origin != planstate.OriginOverlay || !strings.Contains(content, ticked) {
		t.Errorf("GET docs after the merge = origin %q:\n%s\nwant the overlay's ticked doc", origin, content)
	}
	w.prCheckoutUntouched()
	if !strings.Contains(logged.String(), "ticked 1 [LAND] criteria in the plan's record") {
		t.Errorf("the refresh's tick was not logged:\n%s", logged.String())
	}
}

// SC-21: an applied revision of a merged plan's phase doc goes to the overlay
// and is served back at once.
func TestPlanRecord_SC21_AppliedRevisionGoesToTheOverlayAndIsServedBack(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	svc := planning.NewService(w.db, &planStubRunner{})
	AttachPlanning(svc)
	t.Cleanup(func() { AttachPlanning(nil) })

	var planDir string
	if err := w.db.QueryRow(`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`, task).Scan(&planDir); err != nil {
		t.Fatalf("plan dir of %s: %v", psMergedID, err)
	}
	revised := strings.Replace(prDoc1Body, "- [ ] The core exists.", "- [ ] The core exists and is documented.", 1)
	id := stageRevisionRow(t, w.db, task, planDir, []planrev.File{{
		DocPath:  prDoc1,
		Action:   planrev.ActionUpdate,
		BaseHash: planrev.Sha256Hex([]byte(prDoc1Body)),
		Proposed: revised,
	}})

	if status, body := w.prDo(http.MethodPost, fmt.Sprintf("/api/revisions/%d/apply", id), nil); status != http.StatusOK || body["status"] != "applied" {
		t.Fatalf("apply revision = %d %v, want 200 applied", status, body)
	}

	if got := prCheckoutDoc(t, w, psMergedID, prDoc1); got != prDoc1Body {
		t.Errorf("the checkout's doc changed:\n%s", got)
	}
	w.prCheckoutUntouched()
	if raw, err := os.ReadFile(w.prOverlayFile(psMergedID, prDoc1)); err != nil || string(raw) != revised {
		t.Errorf("overlay copy = %q, %v; want the revision", raw, err)
	}
	if content, origin := w.prGetDoc(task, prDoc1); origin != planstate.OriginOverlay || content != revised {
		t.Errorf("GET docs after the revision = origin %q:\n%s\nwant origin %q and the revision", origin, content, planstate.OriginOverlay)
	}
}

// ─── merged plan: the two refusals ─────────────────────────────────────────

// SC-21: a phase whose document has an edit not merged yet does not start —
// 409 plan-record-unmerged — and another phase of the same plan does.
func TestPlanRecord_SC21_UnmergedDocEditHoldsOnlyItsOwnPhase(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	edited := prDoc1Body + "\nA clarification made on the dashboard.\n"
	if status, body := w.prDo(http.MethodPut, prDocsPath(task, prDoc1), map[string]any{"content": edited}); status != http.StatusOK {
		t.Fatalf("PUT docs = %d %v, want 200", status, body)
	}
	w.prAttachRuns(&phaseStubRunner{}, true)

	status, body := w.prRunPhase(task, 1)
	if status != http.StatusConflict || body["code"] != "plan-record-unmerged" {
		t.Errorf("run phase 1 with an unmerged edit of its doc = %d %v, want 409 plan-record-unmerged", status, body)
	} else if msg, _ := body["error"].(string); strings.TrimSpace(msg) == "" {
		t.Errorf("the refusal carries no message: %v", body)
	}

	if status, body := w.prRunPhase(task, 2); status != http.StatusAccepted {
		t.Errorf("run phase 2 (its doc has no pending edit) = %d %v, want 202", status, body)
	}
}

// SC-21: the document of a merged plan's phase that is running is read-only
// to the dashboard: an edit is refused 409 plan-tracked-readonly and nothing
// is written anywhere.
func TestPlanRecord_SC21_EditOfARunningPhasesDocIsRefusedReadonly(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	p1 := w.phaseID(task, 1)
	r := &phaseStubRunner{block: make(chan struct{})}
	svc := w.prAttachRuns(r, false)
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		close(r.block)
		deadline := time.Now().Add(15 * time.Second)
		for svc.InFlight(p1) && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
	}
	t.Cleanup(release)

	if status, body := w.prRunPhase(task, 1); status != http.StatusAccepted {
		t.Fatalf("fixture: run phase 1 = %d %v, want 202", status, body)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !svc.ExecutorInFlight(p1) {
		if time.Now().After(deadline) {
			t.Fatal("fixture: phase 1's executor never started")
		}
		time.Sleep(5 * time.Millisecond)
	}

	status, body := w.prDo(http.MethodPut, prDocsPath(task, prDoc1), map[string]any{"content": prDoc1Body + "\nedited mid-run\n"})
	if status != http.StatusConflict || body["code"] != "plan-tracked-readonly" {
		t.Errorf("PUT the doc of a running phase = %d %v, want 409 plan-tracked-readonly", status, body)
	}
	if _, err := os.Stat(w.prOverlayFile(psMergedID, prDoc1)); err == nil {
		t.Error("the refused edit reached the overlay")
	}
	if got := prCheckoutDoc(t, w, psMergedID, prDoc1); strings.Contains(got, "edited mid-run") {
		t.Error("the refused edit reached the checkout")
	}
}

// The executor has exited, the verifier still holds the run: the doc stays
// read-only — an edit now would start the record from a text the daemon is
// about to change on the run branch, and would hold a fix round — but the
// refusal says what is being waited for instead of "running". Once the run has
// let go, the same tick is accepted.
func TestPlanRecord_TickWhileVerifyingIsRefusedWithWhatItWaitsFor(t *testing.T) {
	w := prMergedWorld(t)
	task := w.taskID(psMergedID)
	p1 := w.phaseID(task, 1)
	svc := w.prAttachRuns(&phaseStubRunner{}, false)
	if _, err := w.db.Exec(`UPDATE epic_phases SET verify_mode='strict' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	v := &blockingVerifier{entered: make(chan struct{}), release: make(chan struct{})}
	svc.Verify = v
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		close(v.release)
		deadline := time.Now().Add(15 * time.Second)
		for svc.InFlight(p1) {
			if time.Now().After(deadline) {
				t.Error("the run never released its slot")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	t.Cleanup(release)

	if status, body := w.prRunPhase(task, 1); status != http.StatusAccepted {
		t.Fatalf("fixture: run phase 1 = %d %v, want 202", status, body)
	}
	select {
	case <-v.entered:
	case <-time.After(15 * time.Second):
		t.Fatal("fixture: the verify stage never started")
	}

	line := -1
	for i, l := range strings.Split(prDoc1Body, "\n") {
		if strings.HasPrefix(l, "- [ ] ") {
			line = i
			break
		}
	}
	if line < 0 {
		t.Fatal("fixture: the doc has no open criterion")
	}
	for name, req := range map[string]struct {
		method string
		body   map[string]any
	}{
		"tick": {http.MethodPatch, map[string]any{"line": line, "done": true}},
		"mark": {http.MethodPatch, map[string]any{"line": line, "class": "MANUAL"}},
		"edit": {http.MethodPut, map[string]any{"content": prDoc1Body + "\nedited mid-verify\n"}},
	} {
		status, body := w.prDo(req.method, prDocsPath(task, prDoc1), req.body)
		if status != http.StatusConflict || body["code"] != "plan-tracked-readonly" {
			t.Errorf("%s while verifying = %d %v, want 409 plan-tracked-readonly", name, status, body)
		}
		msg, _ := body["error"].(string)
		if !strings.Contains(msg, "review and verification") || strings.Contains(msg, "is running on its branch") {
			t.Errorf("%s while verifying says %q, want it to name the review and verification", name, msg)
		}
	}
	if _, err := os.Stat(w.prOverlayFile(psMergedID, prDoc1)); err == nil {
		t.Error("a refused edit reached the overlay")
	}

	release()
	if status, body := w.prDo(http.MethodPatch, prDocsPath(task, prDoc1), map[string]any{"line": line, "done": true}); status != http.StatusOK {
		t.Errorf("tick after the run let go = %d %v, want 200", status, body)
	}
}

// ─── local plan: compatibility ─────────────────────────────────────────────

// SC-21 (compatibility): with plan branch mode at its default — on — a local
// plan's writes go to its dir in the working tree as they always did: an
// edit and a tick land in the checkout's draft, nothing goes to an overlay.
func TestPlanRecord_SC21_LocalPlanWritesStayInTheWorkdir(t *testing.T) {
	w := newPlanStateWorld(t, "", nil) // SWARMERY_PLAN_BRANCH_MODE unset: its default
	if got := w.epic(psDraftID)["planState"]; got != "local" {
		t.Fatalf("%s planState = %v with the setting at its default, want local (plan branch mode is on by default)", psDraftID, got)
	}
	task := w.taskID(psDraftID)
	draft := filepath.Join(w.code, "specs", psDraftID, prDoc1)
	raw, err := os.ReadFile(draft)
	if err != nil {
		t.Fatal(err)
	}
	edited := string(raw) + "\nA local edit.\n"

	if status, body := w.prDo(http.MethodPut, prDocsPath(task, prDoc1), map[string]any{"content": edited}); status != http.StatusOK {
		t.Fatalf("PUT docs of a local plan = %d %v, want 200", status, body)
	}
	if got, _ := os.ReadFile(draft); string(got) != edited {
		t.Errorf("the draft in the working tree = %q, want the edit", got)
	}
	if content, _ := w.prGetDoc(task, prDoc1); content != edited {
		t.Errorf("GET docs = %q, want the working tree's edit", content)
	}

	line := prLineIndex(t, edited, "- [ ] The core exists.")
	if status, body := w.prDo(http.MethodPatch, prDocsPath(task, prDoc1), map[string]any{"line": line, "done": true}); status != http.StatusOK {
		t.Fatalf("PATCH docs of a local plan = %d %v, want 200", status, body)
	}
	if got, _ := os.ReadFile(draft); !strings.Contains(string(got), "- [x] The core exists.") {
		t.Errorf("the tick did not land in the working tree's draft:\n%s", got)
	}
	if _, err := os.Stat(w.prOverlayFile(psDraftID, prDoc1)); err == nil {
		t.Error("a local plan's write reached an overlay")
	}
}
