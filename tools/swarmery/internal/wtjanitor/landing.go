package wtjanitor

import (
	"fmt"
	"strings"
)

// awaitsLanding reports whether branch is the run branch of a plan phase whose
// work has not landed yet, so its LOCAL ref is still needed after the checkout
// is gone.
//
// hasOwnCommits cannot answer this. It asks whether deleting the branch would
// lose a commit, and it counts every other ref: once the branch is pushed, or
// another phase is stacked on it, the answer is "no" while the change request is
// still open. No commit is lost, but the name is: the autopilot merge pins the
// merge to the local tip (phaserun HeadSHA), and a push names the local branch.
//
// A phase awaits its landing when its state is pushed, pr_open or returned, or
// when its run is done and nothing was pushed yet. A merged phase does not, and
// neither does any phase of an archived plan: those branches are swept as before.
func (s *Service) awaitsLanding(branch string) (bool, error) {
	if s.DB == nil || strings.TrimSpace(branch) == "" {
		return false, nil
	}
	var waits bool
	err := s.DB.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM epic_phases e
			  JOIN tasks t ON t.id = e.workspace_task_id
			 WHERE e.run_branch = ? AND t.archived_at IS NULL
			   AND (e.landing_state IN ('pushed', 'pr_open', 'returned')
			        OR (e.landing_state = 'none' AND e.run_state = 'done')))`, branch).Scan(&waits)
	if err != nil {
		return false, fmt.Errorf("wtjanitor: landing of %s: %w", branch, err)
	}
	return waits, nil
}
