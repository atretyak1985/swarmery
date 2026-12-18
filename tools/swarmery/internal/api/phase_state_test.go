package api

// Handler tests for the phase state endpoints (phase_state.go). The close half
// runs against the landing fixture's REAL temp repo: what it guards is a force
// delete, so the guard is exercised against git, not a script of it.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// landOnlyDoc is a finished phase whose only open criterion is the merge.
const landOnlyDoc = `# Phase 2 — Line-item CRUD

## Acceptance Criteria
- [x] POST creates a line item
- [ ] [LAND] PR merged into main

## Completion Report
Shipped the CRUD handlers.
`

// landOnly turns the landing fixture's phase into a finished run with only its
// [LAND] criterion open — the shape the close action is for.
func (f *phaseLandingFixture) landOnly(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(f.docPath, []byte(landOnlyDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE epic_phases SET checkboxes_total = 2, checkboxes_done = 1,
		criteria_land_open = 1, run_ended_at = '2026-10-09T01:00:00Z' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
}

// attachClose wires what the close route needs: a live-shaped phase-run service
// over the fixture's repo (its own slot registry) and the git seam.
func (f *phaseLandingFixture) attachClose(t *testing.T) *phaserun.Service {
	t.Helper()
	prevSvc, prevGit := phaserunSvc, phasediagGit
	svc := &phaserun.Service{
		DB:       f.db,
		Wt:       &worktree.Manager{Git: worktree.ExecGit{}, Root: t.TempDir()},
		RepoRoot: func(string, ...string) (string, error) { return f.repo, nil },
		Slots:    runcore.NewSlots(0),
	}
	phaserunSvc, phasediagGit = svc, worktree.ExecGit{}
	t.Cleanup(func() { phaserunSvc, phasediagGit = prevSvc, prevGit })
	return svc
}

// squash lands the run branch on main as one new commit, as a squash-merged PR.
func (f *phaseLandingFixture) squash(t *testing.T) {
	t.Helper()
	gitFixture(t, f.repo, "merge", "-q", "--squash", landTestBranch)
	gitFixture(t, f.repo, "commit", "-qm", "squash: line items (#1)")
}

func (f *phaseLandingFixture) state(t *testing.T, phaseID int64) (*http.Response, map[string]any) {
	t.Helper()
	return landingJSON(t, http.MethodGet, f.url(phaseID, "state"), "")
}

func (f *phaseLandingFixture) close(t *testing.T) (*http.Response, map[string]any) {
	t.Helper()
	return landingJSON(t, http.MethodPost, f.url(f.phaseID, "close"), "")
}

func branchExists(t *testing.T, repo, branch string) bool {
	t.Helper()
	out := gitFixture(t, repo, "branch", "--list", branch)
	return strings.TrimSpace(out) != ""
}

// blockerCode reads body.blocker.code, and next.id ("" when next is null).
func blockerAndNext(t *testing.T, body map[string]any) (code, next string, enabled bool) {
	t.Helper()
	b, ok := body["blocker"].(map[string]any)
	if !ok {
		t.Fatalf("no blocker object: %v", body)
	}
	code, _ = b["code"].(string)
	if n, ok := body["next"].(map[string]any); ok {
		next, _ = n["id"].(string)
		enabled, _ = n["enabled"].(bool)
	}
	return code, next, enabled
}

func TestPhaseState_GET200Shape(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	f.landOnly(t)

	// Without the git seam the database half still answers.
	resp, body := f.state(t, f.phaseID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	for _, key := range []string{"blocker", "next", "others", "story", "checks"} {
		if _, ok := body[key]; !ok {
			t.Errorf("body has no %q: %v", key, body)
		}
	}
	if others, ok := body["others"].([]any); !ok {
		t.Errorf("others = %#v, want an array", body["others"])
	} else if len(others) != 0 {
		t.Errorf("others = %v, want []", others)
	}
	code, next, enabled := blockerAndNext(t, body)
	if code != "not-pushed" || next != "push-pr" || !enabled {
		t.Errorf("state = %s/%s enabled=%v, want not-pushed/push-pr enabled", code, next, enabled)
	}
	story, _ := body["story"].(map[string]any)
	if story["criteriaTotal"] != float64(2) || story["runOutcome"] == nil {
		t.Errorf("story = %v", story)
	}
	checks, _ := body["checks"].(map[string]any)
	if checks["verifyVerdict"] != "pass" {
		t.Errorf("checks = %v", checks)
	}

	// With git attached the same phase reads the same — the branch is not landed.
	f.attachClose(t)
	_, body = f.state(t, f.phaseID)
	if code, next, _ := blockerAndNext(t, body); code != "not-pushed" || next != "push-pr" {
		t.Errorf("with git: %s/%s, want not-pushed/push-pr", code, next)
	}
	// …and once the work is squashed onto main, the next step is to close.
	f.squash(t)
	_, body = f.state(t, f.phaseID)
	if code, next, enabled := blockerAndNext(t, body); code != "already-landed" || next != "close-phase" || !enabled {
		t.Errorf("after squash: %s/%s enabled=%v, want already-landed/close-phase", code, next, enabled)
	}
}

// TestPhaseState_ChecksCarryVerifyAcceptance: an accepted inconclusive verdict
// (bloomblum 13.12.2026) must show up in GET …/state's checks, not just in the
// plan list's completion gate — the operator's reason for accepting it lives
// nowhere else a client can read it from.
func TestPhaseState_ChecksCarryVerifyAcceptance(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	f.landOnly(t)
	if _, err := f.db.Exec(`UPDATE epic_phases SET verify_mode = 'normal', verify_verdict = 'inconclusive',
		verify_accepted_at = '2026-12-13T09:00:00Z', verify_accept_reason = 'env flaky' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	_, body := f.state(t, f.phaseID)
	checks, _ := body["checks"].(map[string]any)
	if checks["verifyVerdict"] != "inconclusive" || checks["verifyAcceptedAt"] != "2026-12-13T09:00:00Z" ||
		checks["verifyAcceptReason"] != "env flaky" {
		t.Errorf("checks = %v", checks)
	}
}

func TestPhaseState_GET404(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	if resp, body := f.state(t, 99999); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown phase: status = %d, want 404 (body %v)", resp.StatusCode, body)
	}
	// A real phase addressed through another epic is not found either.
	url := fmt.Sprintf("%s/api/epics/%d/phases/%d/state", f.srv, f.taskID+1, f.phaseID)
	if resp, body := landingJSON(t, http.MethodGet, url, ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("foreign epic: status = %d, want 404 (body %v)", resp.StatusCode, body)
	}
}

func TestPhaseClose_409NotLanded(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	f.landOnly(t)
	f.attachClose(t)

	resp, body := f.close(t)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeNotLanded {
		t.Fatalf("status = %d code = %v, want 409 %s (body %v)", resp.StatusCode, body["code"], codeNotLanded, body)
	}
	if body["branch"] != landTestBranch || body["base"] != "main" {
		t.Errorf("body = %v, want the branch and the base it was measured against", body)
	}
	if !branchExists(t, f.repo, landTestBranch) {
		t.Error("an unlanded run branch was deleted")
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want none", got)
	}
}

func TestPhaseClose_200MergedAndLandTicked(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	f.landOnly(t)
	f.attachClose(t)
	f.squash(t)

	resp, body := f.close(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if code, next, _ := blockerAndNext(t, body); code != "done" || next != "" || body["next"] != nil {
		t.Errorf("state = %s/%s (next %v), want done with next null", code, next, body["next"])
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingMerged {
		t.Errorf("landing_state = %q, want merged", got)
	}
	if branchExists(t, f.repo, landTestBranch) {
		t.Error("the run branch survived the close")
	}
	doc, err := os.ReadFile(f.docPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "- [x] [LAND] PR merged into main") {
		t.Errorf("[LAND] not ticked:\n%s", doc)
	}
	if !strings.Contains(string(doc), "- [x] POST creates a line item") {
		t.Errorf("the doc lost its executable criterion:\n%s", doc)
	}
}

func TestPhaseClose_409RefusalsLeaveTheBranch(t *testing.T) {
	t.Run("not-closable", func(t *testing.T) {
		// An executable criterion is still open: the landed branch stands in a
		// retry's way (branch-conflict), and settle would refuse the phase.
		f := newPhaseLandingFixture(t, "done")
		f.attachClose(t)
		f.squash(t)
		resp, body := f.close(t)
		if resp.StatusCode != http.StatusConflict || body["code"] != codeNotClosable || body["blocker"] != "branch-conflict" {
			t.Fatalf("status = %d body %v, want 409 not-closable (branch-conflict)", resp.StatusCode, body)
		}
		if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
			t.Errorf("landing_state = %q, want none", got)
		}
		if !branchExists(t, f.repo, landTestBranch) {
			t.Error("the branch was deleted on a refusal")
		}
	})
	t.Run("remote-branch-exists", func(t *testing.T) {
		f := newPhaseLandingFixture(t, "done")
		f.landOnly(t)
		f.attachClose(t)
		f.squash(t)
		tip := strings.TrimSpace(gitFixture(t, f.repo, "rev-parse", landTestBranch))
		gitFixture(t, f.repo, "update-ref", "refs/remotes/origin/"+landTestBranch, tip)
		resp, body := f.close(t)
		if resp.StatusCode != http.StatusConflict || body["code"] != codeRemoteBranchExists {
			t.Fatalf("status = %d body %v, want 409 remote-branch-exists", resp.StatusCode, body)
		}
		if !branchExists(t, f.repo, landTestBranch) {
			t.Error("the branch was deleted on a refusal")
		}
	})
	t.Run("already-running", func(t *testing.T) {
		f := newPhaseLandingFixture(t, "done")
		f.landOnly(t)
		svc := f.attachClose(t)
		f.squash(t)
		release, err := svc.Slots.TryAcquire(runcore.SlotKey(phaserun.Engine, f.phaseID), "uuid", func() {})
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		resp, body := f.close(t)
		if resp.StatusCode != http.StatusConflict || body["code"] != codeAlreadyRunning {
			t.Fatalf("status = %d body %v, want 409 already-running", resp.StatusCode, body)
		}
		// The state agrees: the slot is held past the run's terminal stamp, so
		// the close waits for the settle.
		_, st := f.state(t, f.phaseID)
		next, _ := st["next"].(map[string]any)
		wait, _ := next["waitingFor"].(map[string]any)
		if next["id"] != "close-phase" || next["enabled"] != false || wait["code"] != "settling" {
			t.Errorf("state during settle: next = %v", next)
		}
	})
	t.Run("not attached", func(t *testing.T) {
		f := newPhaseLandingFixture(t, "done") // phaserunSvc is nil
		resp, _ := f.close(t)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want 503", resp.StatusCode)
		}
	})
}

// SC-9: a waiting phase names each dependency it waits on together with that
// dependency's own blocker and next action — params.deps[] of the deps blocker.
// D-3: a dependency with only [MANUAL] left open is not waited on at all.
func TestPhaseState_DepsCarryTheirOwnNextAction(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, p2 := fixturePhaseIDs(t, db, taskID)
	url := fmt.Sprintf("%s/api/epics/%d/phases/%d/state", srv.URL, taskID, p2)

	// epicFixture's phase 1 is 1/2 ticked and never ran.
	resp, body := landingJSON(t, http.MethodGet, url, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d (body %v)", resp.StatusCode, body)
	}
	code, next, enabled := blockerAndNext(t, body)
	if code != "deps" || next != "wait" || enabled {
		t.Fatalf("state = %s/%s enabled=%v, want deps/wait disabled", code, next, enabled)
	}
	params, _ := body["blocker"].(map[string]any)["params"].(map[string]any)
	deps, ok := params["deps"].([]any)
	if !ok || len(deps) != 1 {
		t.Fatalf("params.deps = %#v, want one dependency", params["deps"])
	}
	dep, _ := deps[0].(map[string]any)
	want := map[string]any{
		"seq":     float64(1),
		"name":    "Phase 1 — Schema",
		"code":    "not-started",
		"next":    "run",
		"kind":    "dep-incomplete",
		"phaseId": float64(p1),
	}
	for k, v := range want {
		if dep[k] != v {
			t.Errorf("deps[0].%s = %#v, want %#v (dep %v)", k, dep[k], v, dep)
		}
	}

	// Only a [MANUAL] hand check left on phase 1: phase 2 no longer waits.
	if _, err := db.Exec(`UPDATE epic_phases SET criteria_manual_open = 1 WHERE id = ?`, p1); err != nil {
		t.Fatal(err)
	}
	_, body = landingJSON(t, http.MethodGet, url, "")
	if code, next, enabled := blockerAndNext(t, body); code != "not-started" || next != "run" || !enabled {
		t.Errorf("only [MANUAL] open on the dependency: %s/%s enabled=%v, want not-started/run", code, next, enabled)
	}
}

// stubRemoteDelete replaces the origin delete with one that drops the
// remote-tracking ref, as a real `git push origin --delete` does on success.
// It returns the branches it was asked to delete.
func (f *phaseLandingFixture) stubRemoteDelete(t *testing.T, fail error) *[]string {
	t.Helper()
	var asked []string
	prev := deleteRemoteRunBranch
	deleteRemoteRunBranch = func(_ context.Context, repoDir, _ string, branch string) error {
		asked = append(asked, branch)
		if fail != nil {
			return fail
		}
		gitFixture(t, repoDir, "update-ref", "-d", "refs/remotes/origin/"+branch)
		return nil
	}
	t.Cleanup(func() { deleteRemoteRunBranch = prev })
	return &asked
}

// A phase that only checked things leaves a run branch with no change of its
// own, and once its worktree is reclaimed that branch survives only as
// origin/<branch>. It can never get a change request, so its state must offer
// the close — not a push or an "open PR" that fails on the missing local ref.
func TestPhaseState_PushedOnlyBranchWithNoChangesOffersClose(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	f.landOnly(t)
	f.attachClose(t)
	if _, err := f.db.Exec(`UPDATE epic_phases SET landing_state = 'pushed' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	main := strings.TrimSpace(gitFixture(t, f.repo, "rev-parse", "main"))
	gitFixture(t, f.repo, "update-ref", "refs/remotes/origin/"+landTestBranch, main)
	gitFixture(t, f.repo, "branch", "-D", landTestBranch)

	_, body := f.state(t, f.phaseID)
	code, next, enabled := blockerAndNext(t, body)
	if code != "already-landed" || next != "close-phase" || !enabled {
		t.Fatalf("state = %s/%s enabled=%v, want already-landed/close-phase (body %v)", code, next, enabled, body)
	}
	params, _ := body["blocker"].(map[string]any)["params"].(map[string]any)
	if params["noChanges"] != true || params["remoteBranch"] != true {
		t.Errorf("params = %v, want noChanges and remoteBranch", params)
	}

	asked := f.stubRemoteDelete(t, nil)
	resp, body := f.close(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("close status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if code, _, _ := blockerAndNext(t, body); code != "done" {
		t.Errorf("after close: %s, want done", code)
	}
	if len(*asked) != 1 || (*asked)[0] != landTestBranch {
		t.Errorf("remote deletes = %v, want [%s]", *asked, landTestBranch)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingMerged {
		t.Errorf("landing_state = %q, want merged", got)
	}
	doc, err := os.ReadFile(f.docPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "- [x] [LAND] PR merged into main") {
		t.Errorf("[LAND] not ticked:\n%s", doc)
	}
}

// Work that landed by a squash still says so (no noChanges), and its close
// removes origin's copy of the branch along with the local one.
func TestPhaseClose_DeletesLandedRemoteBranch(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	f.landOnly(t)
	f.attachClose(t)
	f.squash(t)
	tip := strings.TrimSpace(gitFixture(t, f.repo, "rev-parse", landTestBranch))
	gitFixture(t, f.repo, "update-ref", "refs/remotes/origin/"+landTestBranch, tip)

	_, body := f.state(t, f.phaseID)
	params, _ := body["blocker"].(map[string]any)["params"].(map[string]any)
	if _, has := params["noChanges"]; has || params["remoteBranch"] != true {
		t.Errorf("params = %v, want remoteBranch without noChanges", params)
	}

	asked := f.stubRemoteDelete(t, nil)
	resp, body := f.close(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if len(*asked) != 1 || branchExists(t, f.repo, landTestBranch) {
		t.Errorf("remote deletes = %v, local branch left = %v", *asked, branchExists(t, f.repo, landTestBranch))
	}
}

// origin's copy is never deleted on the local branch's word: when it is ahead
// with changes the default branch lacks, the close refuses and deletes nothing.
func TestPhaseClose_409RemoteBranchAheadIsLeftAlone(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	f.landOnly(t)
	f.attachClose(t)
	f.squash(t)
	gitFixture(t, f.repo, "checkout", "-q", "-b", "ahead", landTestBranch)
	if err := os.WriteFile(filepath.Join(f.repo, "extra.txt"), []byte("unlanded\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, f.repo, "add", "-A")
	gitFixture(t, f.repo, "commit", "-qm", "pushed later")
	gitFixture(t, f.repo, "update-ref", "refs/remotes/origin/"+landTestBranch, "ahead")
	gitFixture(t, f.repo, "checkout", "-q", "main")

	asked := f.stubRemoteDelete(t, nil)
	resp, body := f.close(t)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeRemoteBranchExists {
		t.Fatalf("status = %d body %v, want 409 remote-branch-exists", resp.StatusCode, body)
	}
	if len(*asked) != 0 || !branchExists(t, f.repo, landTestBranch) {
		t.Errorf("remote deletes = %v, local branch left = %v — nothing may be deleted", *asked, branchExists(t, f.repo, landTestBranch))
	}
}

// A delete the host refuses leaves the phase open and says how to do it by hand.
func TestPhaseClose_409RemoteDeleteFailedCarriesTheCommand(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	f.landOnly(t)
	f.attachClose(t)
	f.squash(t)
	tip := strings.TrimSpace(gitFixture(t, f.repo, "rev-parse", landTestBranch))
	gitFixture(t, f.repo, "update-ref", "refs/remotes/origin/"+landTestBranch, tip)

	f.stubRemoteDelete(t, errors.New("remote: protected branch"))
	resp, body := f.close(t)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeRemoteBranchExists {
		t.Fatalf("status = %d body %v, want 409 remote-branch-exists", resp.StatusCode, body)
	}
	hint, _ := body["hint"].(string)
	if !strings.Contains(hint, "push origin --delete") || !strings.Contains(hint, landTestBranch) {
		t.Errorf("hint = %q, want the delete command", hint)
	}
	if !branchExists(t, f.repo, landTestBranch) {
		t.Error("the local branch was deleted although the phase stayed open")
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want none", got)
	}
}
