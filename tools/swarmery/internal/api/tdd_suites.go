package api

import (
	"database/sql"
	"log"
	"path/filepath"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

// planDeclaresTDDSuites reports whether the plan's project declares any
// `tdd.suites` — the fact wsingest.LintTDDWithoutSuites needs and a doc cannot
// know. Read from the project's own .claude/project.json and its workspace
// overlay, two of the three places the run reads (phaserun.projectJSONPaths); the
// third, a phase's own sub-repository, is resolved only at run time. A project
// that declares its suites only there is linted although its run would be
// checked — advice that errs toward saying so.
//
// Best-effort like the other per-plan reads: an unreadable project reads as
// "declares suites", so a broken query never paints a lint on every phase.
func (h *Handler) planDeclaresTDDSuites(taskID int64) bool {
	var path, wsRoot sql.NullString
	if err := h.rdb().QueryRow(`
		SELECT p.path, w.root_path
		  FROM tasks t
		  JOIN projects p ON p.id = t.project_id
		  LEFT JOIN workspaces w ON w.project_id = p.id
		 WHERE t.id = ?`, taskID).Scan(&path, &wsRoot); err != nil {
		log.Printf("warning: epics: project of task %d unreadable for the tdd.suites lint: %v", taskID, err)
		return true
	}
	var paths []string
	if path.String != "" {
		paths = append(paths, filepath.Join(path.String, ".claude", "project.json"))
	}
	if wsRoot.String != "" {
		paths = append(paths, filepath.Join(wsRoot.String, "overlay", "project.json"))
	}
	return len(tddcheck.Suites(paths...)) > 0
}
