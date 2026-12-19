package wsingest

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

// mergedPlan is where a merged plan lives: its state (Dir is the mirror's copy
// of the default branch) and the plans home whose runs edit its phase docs.
type mergedPlan struct {
	info planstate.Info
	home planhome.Home
}

// branchDocTimeout bounds the git reads one merged plan's run branches cost.
const branchDocTimeout = 30 * time.Second

// branchDocs is how a merged plan's phase docs are read: a phase that ran on a
// branch edits its doc at specs/<id>/ in that branch, so its state is read
// where the run left it (planstate.PhaseDoc: live worktree, run branch, the
// overlay, then the default branch) instead of from the mirror, which only
// learns the ticks once the phase's PR is merged. Every other file, and every
// plan that is not merged, is read from disk (nil).
func (s *Scanner) branchDocs(taskID int64, src *mergedPlan) func(abs string) ([]byte, error) {
	if src == nil {
		return nil
	}
	runs := s.runBranches(taskID)
	if len(runs) == 0 {
		return nil
	}
	return func(abs string) ([]byte, error) {
		branch, ok := runs[abs]
		if !ok {
			return os.ReadFile(abs)
		}
		ctx, cancel := context.WithTimeout(context.Background(), branchDocTimeout)
		defer cancel()
		b, _, err := planstate.PhaseDoc(ctx, src.info, src.home, filepath.Base(abs),
			planstate.RunRef{Repo: src.home.RepoRoot, Branch: branch})
		if err != nil {
			return os.ReadFile(abs)
		}
		return b, nil
	}
}

// runBranches maps each phase doc of the task to the branch its run committed
// to, for the phases that have one.
func (s *Scanner) runBranches(taskID int64) map[string]string {
	rows, err := s.db.Query(`
		SELECT doc_path, run_branch FROM epic_phases
		WHERE workspace_task_id = ? AND COALESCE(run_branch, '') != '' AND COALESCE(doc_path, '') != ''`,
		taskID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var doc, branch string
		if rows.Scan(&doc, &branch) == nil {
			out[doc] = branch
		}
	}
	return out
}
