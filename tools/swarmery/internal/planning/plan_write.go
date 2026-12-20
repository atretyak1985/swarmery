package planning

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

// rewriteRoutedReadme applies edit to the README of the specs plan at planDir
// where planstate.WriteTarget sends the operator's edits with plan branch
// mode on: the record (overlay) for a plan the default branch holds, the plan
// branch's working copy (committed there) for one under review.
// handled=false: the README is written where it lies (the mode off, a plan
// not in specs/, a local plan). A plan read from the mirror whose state
// cannot be resolved is refused, never written in the mirror.
func (s *Service) rewriteRoutedReadme(taskID int64, planDir string, edit func([]byte) ([]byte, error), message string) (bool, error) {
	if !planstate.BranchMode() {
		return false, nil
	}
	id := filepath.Base(planDir)
	if _, _, ok := planhome.ParseDirName(id); !ok {
		return false, nil
	}
	refuse := func(err error) (bool, error) {
		if planstate.UnderMirrors(planDir) {
			return true, fmt.Errorf("planning: plan %s is read from the mirror and its state is unreadable: %w", id, err)
		}
		return false, nil
	}
	var codePath string
	if err := s.DB.QueryRow(`
		SELECT COALESCE(NULLIF(w.code_path, ''), p.path, '')
		  FROM tasks t
		  LEFT JOIN workspaces w ON w.id = t.workspace_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE t.id = ?`, taskID).Scan(&codePath); err != nil || codePath == "" {
		return refuse(fmt.Errorf("no project checkout for task %d", taskID))
	}
	home, err := planhome.Resolve(codePath)
	if err != nil {
		return refuse(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	info, err := planstate.Resolve(ctx, home, id, planstate.Deps{DB: s.DB})
	if err != nil {
		return refuse(err)
	}
	if info.Dir == "" {
		info.Dir = planDir
	}
	t, err := planstate.WriteTarget(ctx, home, info, planstate.Write{By: planstate.WriterEdit, RelPath: "README.md"})
	if err != nil {
		return true, err
	}
	if t.Dest == planstate.DestWorkdir {
		return false, nil
	}
	_, _, err = planstate.Rewrite(ctx, home, info, t, "README.md", edit, message, planstate.Deps{DB: s.DB, Logf: log.Printf})
	return true, err
}
