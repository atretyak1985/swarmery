package api

// Phase 13 — where the dashboard reads a phase document of a merged plan from
// (SC-19, SC-20): GET /api/epics/{taskId}/docs and the scanner read the same
// sources in the same order (planstate.PhaseDoc) and the endpoint names the one
// it answered from; the landing diff of a branch-mode run may carry its own
// phase document under specs/ and nothing else of the plan.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

const pdsDoc = "phase-1-core.md"

// pdsGet is GET /api/epics/{task}/docs?path=rel, decoded loosely so an absent
// field stays absent.
func (w *planStateWorld) pdsGet(task int64, rel string) map[string]any {
	w.t.Helper()
	resp, err := http.Get(fmt.Sprintf("%s/api/epics/%d/docs?path=%s", w.srv.URL, task, url.QueryEscape(rel)))
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("GET docs %s = %d", rel, resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		w.t.Fatal(err)
	}
	return body
}

// pdsRunBranch gives phase 1 of the merged plan a run branch whose phase doc
// has its criterion ticked, cut from the default branch in a worktree of the
// operator's checkout. keep leaves that worktree in place with one more,
// uncommitted edit of the doc. Returns the branch and the worktree.
func (w *planStateWorld) pdsRunBranch(phaseID int64, keep bool) (string, string) {
	w.t.Helper()
	branch := fmt.Sprintf("swarm/phase-%d", phaseID)
	wt := filepath.Join(w.base, "wt")
	rel := "specs/" + psMergedID + "/" + pdsDoc
	psGit(w.t, w.code, "worktree", "add", "-q", "-b", branch, wt, "origin/main")
	doc := filepath.Join(wt, filepath.FromSlash(rel))
	raw, err := os.ReadFile(doc)
	if err != nil {
		w.t.Fatal(err)
	}
	psWrite(w.t, doc, strings.Replace(string(raw), "- [ ] The core exists.", "- [x] The core exists.", 1))
	psGit(w.t, wt, "add", "--", rel)
	psGit(w.t, wt, "commit", "-q", "-m", "docs(specs): record phase 1 progress")
	if keep {
		psWrite(w.t, doc, strings.Replace(string(raw), "- [ ] The core exists.", "- [x] The core exists.", 1)+"live edit\n")
	} else {
		psGit(w.t, w.code, "worktree", "remove", "--force", wt)
	}
	if _, err := w.db.Exec(`UPDATE epic_phases SET run_branch = ? WHERE id = ?`, branch, phaseID); err != nil {
		w.t.Fatal(err)
	}
	return branch, wt
}

// SC-19: the phase doc endpoint answers with the run branch's content for a
// merged plan's phase that ran on a branch, and says so.
func TestPhaseDocSource_ServesTheRunBranchAndNamesIt(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	task := w.taskID(psMergedID)
	w.pdsRunBranch(w.phaseID(task, 1), false)

	body := w.pdsGet(task, pdsDoc)
	if body["origin"] != planstate.OriginBranch {
		t.Errorf("origin = %v, want %q", body["origin"], planstate.OriginBranch)
	}
	if c, _ := body["content"].(string); !strings.Contains(c, "- [x] The core exists.") {
		t.Errorf("content is not the run branch's:\n%s", c)
	}
}

// SC-19: while the run's worktree is alive, its file is the freshest copy.
func TestPhaseDocSource_ServesTheLiveWorktree(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	task := w.taskID(psMergedID)
	w.pdsRunBranch(w.phaseID(task, 1), true)

	body := w.pdsGet(task, pdsDoc)
	if body["origin"] != planstate.OriginWorktree {
		t.Errorf("origin = %v, want %q", body["origin"], planstate.OriginWorktree)
	}
	if c, _ := body["content"].(string); !strings.Contains(c, "live edit") {
		t.Errorf("content is not the live worktree's:\n%s", c)
	}
}

// SC-20: with no run branch the plan's own copy answers ("main"); a returned
// lend-mode copy in the overlay outranks it ("overlay").
func TestPhaseDocSource_OverlayOutranksMain(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	task := w.taskID(psMergedID)

	body := w.pdsGet(task, pdsDoc)
	if body["origin"] != planstate.OriginMain {
		t.Errorf("origin without a run = %v, want %q", body["origin"], planstate.OriginMain)
	}
	home, err := planhome.Resolve(w.code)
	if err != nil {
		t.Fatal(err)
	}
	psWrite(t, filepath.Join(planstate.OverlayDir(home, psMergedID), pdsDoc), "# returned copy\n\n- [x] The core exists.\n")
	body = w.pdsGet(task, pdsDoc)
	if body["origin"] != planstate.OriginOverlay || body["content"] != "# returned copy\n\n- [x] The core exists.\n" {
		t.Errorf("with an overlay copy = %v, want origin %q and the overlay's content", body, planstate.OriginOverlay)
	}
}

// SC-20: with the setting off nothing changes: the plan dir's file, no origin.
func TestPhaseDocSource_SettingOffKeepsTheOldAnswer(t *testing.T) {
	w := newPlanStateWorld(t, "0", nil)
	task := w.taskID(psMergedID)
	body := w.pdsGet(task, pdsDoc)
	if _, ok := body["origin"]; ok {
		t.Errorf("the setting is off, yet the answer names an origin: %v", body)
	}
	if c, _ := body["content"].(string); !strings.Contains(c, "- [ ] The core exists.") {
		t.Errorf("content = %q, want the checkout's doc", c)
	}
}

// SC-19: the scanner reads the merged plan's phase from the same place: a tick
// on the run branch reaches epic_phases before anything is merged.
func TestPhaseDocSource_ScannerCountsTheRunBranchTicks(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	task := w.taskID(psMergedID)
	phase := w.phaseID(task, 1)
	w.pdsRunBranch(phase, false)

	if _, err := wsingest.New(w.db, wsingest.Config{WorkspaceRoot: os.Getenv("SWARMERY_WORKSPACE_ROOT")}).Scan(); err != nil {
		t.Fatalf("rescan: %v", err)
	}
	var done, total int
	if err := w.db.QueryRow(`SELECT checkboxes_done, checkboxes_total FROM epic_phases WHERE id = ?`, phase).Scan(&done, &total); err != nil {
		t.Fatal(err)
	}
	if done != 1 || total != 1 {
		t.Errorf("phase 1 after the rescan = %d/%d ticked, want 1/1 from its run branch", done, total)
	}
}

// pdsLandingRepo is a repository whose main holds plan 090 and whose run
// branch changes the files named in edits.
func pdsLandingRepo(t *testing.T, edits ...string) (repo, branch string) {
	t.Helper()
	repo = t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	for _, f := range []string{"README.md", "phase-1-schema.md", "phase-2-ui.md"} {
		writeFileIn(t, repo, "specs/090-demo/"+f, "# "+f+"\n")
	}
	writeFileIn(t, repo, "pkg/a.go", "package pkg\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "init")
	branch = "swarm/phase-1"
	gitRun(t, repo, "checkout", "-q", "-b", branch)
	for _, f := range edits {
		writeFileIn(t, repo, f, "# edited "+f+"\n")
	}
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "work")
	gitRun(t, repo, "checkout", "-q", "main")
	return repo, branch
}

// SC-19: a branch-mode run's diff may carry its own phase document (and the
// final phase's SUMMARY.md) under specs/; every other file under specs/ is
// refused like a lent file. The lend mode (no own docs) keeps today's rule.
func TestPhaseDocSource_LandingDiffAllowsOnlyTheOwnDocUnderSpecs(t *testing.T) {
	own := "specs/090-demo/phase-1-schema.md"
	repo, branch := pdsLandingRepo(t, own, "specs/090-demo/README.md", "specs/090-demo/phase-2-ui.md",
		"specs/090-demo/SUMMARY.md", "pkg/a.go")

	got, err := lentFilesInDiff(repo, "main", branch, []string{own})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	want := []string{"specs/090-demo/README.md", "specs/090-demo/SUMMARY.md", "specs/090-demo/phase-2-ui.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("branch mode, phase 1 = %v, want %v", got, want)
	}

	got, err = lentFilesInDiff(repo, "main", branch, []string{own, "specs/090-demo/SUMMARY.md"})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	want = []string{"specs/090-demo/README.md", "specs/090-demo/phase-2-ui.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("branch mode, final phase = %v, want %v", got, want)
	}

	got, err = lentFilesInDiff(repo, "main", branch, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("lend mode = %v, want nothing refused (the rule is unchanged)", got)
	}
}

// Strip clears everything the landing check refuses, files under specs/
// included: an edited one goes back to the base's text, an added one is
// removed, and the phase's own document keeps the run's edit.
func TestPhaseDocSource_StripRestoresForeignSpecFiles(t *testing.T) {
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	own := "specs/090-demo/phase-1-schema.md"
	repo, branch := pdsLandingRepo(t, own, "specs/090-demo/README.md", "specs/091-other/README.md", "pkg/a.go")
	lent, err := lentFilesInDiff(repo, "main", branch, []string{own})
	if err != nil || len(lent) != 2 {
		t.Fatalf("lent before the strip = %v, %v; want the two foreign files", lent, err)
	}

	stripped, err := stripLentFiles(repo, "main", "", branch, lent)
	if err != nil || !stripped {
		t.Fatalf("stripLentFiles = %v, %v; want true", stripped, err)
	}
	out, _, err := gitReview(repo, "diff", "--name-only", "main..."+branch)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Fields(out), []string{"pkg/a.go", own}; !reflect.DeepEqual(got, want) {
		t.Errorf("diff after the strip = %v, want only the phase's own work %v", got, want)
	}
}

// A stacked run starts on its dependency's branch, so the dependency's own
// document is in the diff against the base. Reverting it here would undo the
// dependency's ticks once both land: strip leaves what the run started with.
func TestPhaseDocSource_StripKeepsWhatTheRunStartedWith(t *testing.T) {
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	depDoc := "specs/090-demo/phase-1-schema.md"
	repo, dep := pdsLandingRepo(t, depDoc)
	gitRun(t, repo, "checkout", "-q", "-b", "swarm/phase-2", dep)
	writeFileIn(t, repo, "specs/090-demo/README.md", "# edited by the run\n")
	gitRun(t, repo, "commit", "-q", "-am", "work")
	gitRun(t, repo, "checkout", "-q", "main")

	stripped, err := stripLentFiles(repo, "main", dep, "swarm/phase-2", []string{depDoc, "specs/090-demo/README.md"})
	if err != nil || !stripped {
		t.Fatalf("stripLentFiles = %v, %v; want true", stripped, err)
	}
	out, _, err := gitReview(repo, "diff", "--name-only", "main...swarm/phase-2")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Fields(out), []string{depDoc}; !reflect.DeepEqual(got, want) {
		t.Errorf("diff after the strip = %v, want the dependency's document kept: %v", got, want)
	}
}

// An optional phase may follow the one that closes the plan (plan 102: phase 5
// after the quality gate), so the highest seq alone does not say who writes
// SUMMARY.md: the phase whose document lists the file as its own work does too.
func TestPhaseDocSource_APhaseThatNamesTheSummaryOwnsIt(t *testing.T) {
	w := newPlanStateWorld(t, "1", nil)
	task := w.taskID(psMergedID)
	phase := w.phaseID(task, 1)
	if _, err := w.db.Exec(`INSERT INTO epic_phases (workspace_task_id, seq, name, doc_path, depends_on)
		VALUES (?, 2, 'Phase 2 — Optional', 'phase-2-optional.md', '[1]')`, task); err != nil {
		t.Fatal(err)
	}
	doc := filepath.Join(w.code, "specs", psMergedID, pdsDoc)
	raw, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	own, summary := "specs/"+psMergedID+"/"+pdsDoc, "specs/"+psMergedID+"/SUMMARY.md"
	target := landingTarget{TaskID: task, PhaseID: phase, Seq: 1, DocPath: doc}
	h := &Handler{DB: w.db}

	if got, want := h.branchDocOwnPaths(t.Context(), target, w.code), []string{own}; !reflect.DeepEqual(got, want) {
		t.Errorf("a phase that does not name the summary owns %v, want %v", got, want)
	}
	psWrite(t, doc, string(raw)+"\n## Files to Create\n\n- Create `"+summary+"`.\n")
	if got, want := h.branchDocOwnPaths(t.Context(), target, w.code), []string{own, summary}; !reflect.DeepEqual(got, want) {
		t.Errorf("a phase that names the summary owns %v, want %v", got, want)
	}
}
