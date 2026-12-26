package api

// Where the dashboard reads a plan's documents from with plan branch mode on
// (phase 13, SC-19, SC-20): the order planstate.PhaseDoc defines — the run's
// live worktree, its branch, the plan's overlay, the plan's own dir — which is
// also the order the scanner counts a phase's ticks in, so the doc the operator
// opens and the progress the plan shows never disagree. The answer names the
// source it came from (`origin`). With the setting off, and for a plan that is
// not kept in specs/, nothing here runs and the plan dir's file answers as it
// always did.

import (
	"context"
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// planDocSource reads the plan file at docPath (resolved inside the plan dir
// of task taskID) through planstate.PhaseDoc. ok=false when the source order
// does not apply — the setting is off, the task is not a specs/ plan, or its
// plan dir is unknown — and the caller reads the file itself.
func (h *Handler) planDocSource(ctx context.Context, taskID int64, docPath string) (content []byte, origin string, ok bool, err error) {
	if !planstate.BranchMode() {
		return nil, "", false, nil
	}
	p, isSpecs, err := h.loadSpecsPlan(taskID)
	if err != nil || !isSpecs {
		return nil, "", false, nil
	}
	var planDir string
	if err := h.DB.QueryRow(`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`, taskID).Scan(&planDir); err != nil || planDir == "" {
		return nil, "", false, nil
	}
	rel := planRel(planDir, docPath)
	if rel == "" {
		return nil, "", false, nil
	}
	id := filepath.Base(planDir)
	info, found := cachedPlanStates(ctx, h.DB, p.home, []string{id})[id]
	if !found || info.Dir == "" {
		info.Dir = planDir
	}
	run := planstate.RunRef{Repo: p.home.RepoRoot}
	var branch sql.NullString
	if err := h.DB.QueryRow(`SELECT run_branch FROM epic_phases WHERE workspace_task_id = ? AND doc_path IN (?, ?)
		ORDER BY id DESC LIMIT 1`, taskID, docPath, filepath.Join(planDir, rel)).Scan(&branch); err == nil {
		run.Branch = branch.String
	}
	content, origin, err = planstate.PhaseDoc(ctx, info, p.home, rel, run)
	return content, origin, true, err
}

// planRel is docPath relative to planDir, either side's symlinks resolved
// (planfiles.Resolve answers with the resolved path, the stored plan dir is the
// path the scanner walked); "" when docPath is not inside planDir.
func planRel(planDir, docPath string) string {
	if rel, err := filepath.Rel(planDir, docPath); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	root, err := filepath.EvalSymlinks(planDir)
	if err != nil {
		return ""
	}
	if rel, err := filepath.Rel(root, docPath); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return ""
}

// branchDocOwnPaths are the files under specs/ the run branch of a branch-mode
// phase may carry (doc_mode.go in internal/phaserun): its own document, and the
// plan's SUMMARY.md when it is the plan's final phase or its document lists the
// file as its own work (wsingest.NamesPlanSummary). nil — the lend mode's
// rule, nothing under specs/ is judged — with the setting off, for a plan that
// is not a merged specs/ plan, and for a phase that runs in another repository.
func (h *Handler) branchDocOwnPaths(ctx context.Context, t landingTarget, repoDir string) []string {
	if !planstate.BranchMode() || t.DocPath == "" {
		return nil
	}
	p, isSpecs, err := h.loadSpecsPlan(t.TaskID)
	if err != nil || !isSpecs || p.home.RepoRoot == "" || !sameDir(p.home.RepoRoot, repoDir) {
		return nil
	}
	id := filepath.Base(filepath.Dir(t.DocPath))
	if filepath.Base(filepath.Dir(filepath.Dir(t.DocPath))) != "specs" {
		return nil
	}
	if info := cachedPlanStates(ctx, h.DB, p.home, []string{id})[id]; info.State != planstate.Merged {
		return nil
	}
	own := []string{path.Join("specs", id, filepath.Base(t.DocPath))}
	var max int
	err = h.DB.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM epic_phases WHERE workspace_task_id = ?`, t.TaskID).Scan(&max)
	final := err == nil && max > 0 && t.Seq == max
	doc, _ := os.ReadFile(t.DocPath) // unreadable: only the final phase owns the summary
	if final || wsingest.NamesPlanSummary(string(doc), id) {
		own = append(own, path.Join("specs", id, "SUMMARY.md"))
	}
	return own
}

// foreignSpecFiles are the names under specs/ that are not in own.
func foreignSpecFiles(names, own []string) []string {
	mine := map[string]bool{}
	for _, o := range own {
		mine[path.Clean(o)] = true
	}
	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, "specs/") && !mine[path.Clean(n)] {
			out = append(out, n)
		}
	}
	return out
}

// sameDir compares two directories with symlinks resolved where they resolve.
func sameDir(a, b string) bool {
	clean := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return a != "" && b != "" && clean(a) == clean(b)
}
