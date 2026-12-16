package api

import (
	"database/sql"
	"log"
	"path/filepath"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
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
func (h *epicsReq) planDeclaresTDDSuites(taskID int64) bool {
	paths, err := h.planProjectJSONPaths(taskID)
	if err != nil {
		log.Printf("warning: epics: project of task %d unreadable for the tdd.suites lint: %v", taskID, err)
		return true
	}
	return len(tddcheck.Suites(paths...)) > 0
}

// planProjectQuality is the plan's project `quality.level` (quality.ProjectLevel)
// read from the same two project.json files planDeclaresTDDSuites reads — the
// input the planning-time lints' level gate (wsingest.LintPlanQuality) needs and
// a doc cannot know. An unreadable project reads as "no quality block": the
// phase's own `**Quality:**` row can still raise it.
func (h *epicsReq) planProjectQuality(taskID int64) (quality.Level, bool) {
	paths, err := h.planProjectJSONPaths(taskID)
	if err != nil {
		log.Printf("warning: epics: project of task %d unreadable for the quality lints: %v", taskID, err)
		return quality.Off, false
	}
	return quality.ProjectLevel(paths...)
}

// planRepoRoot is the plan's project repo root (projects.path) — what
// wsingest.LintVerifyPathMissing checks a Verify command's declared paths
// against. "" when the project is unreadable; the lint then makes itself a
// no-op rather than guessing.
func (h *epicsReq) planRepoRoot(taskID int64) (string, error) {
	var path sql.NullString
	err := h.rq().QueryRow(`
		SELECT p.path FROM tasks t JOIN projects p ON p.id = t.project_id WHERE t.id = ?`, taskID).Scan(&path)
	return path.String, err
}

// planProjectJSONPaths lists the plan's project .claude/project.json and its
// workspace overlay, in the order the run reads them.
func (h *epicsReq) planProjectJSONPaths(taskID int64) ([]string, error) {
	var path, wsRoot sql.NullString
	if err := h.rq().QueryRow(`
		SELECT p.path, w.root_path
		  FROM tasks t
		  JOIN projects p ON p.id = t.project_id
		  LEFT JOIN workspaces w ON w.project_id = p.id
		 WHERE t.id = ?`, taskID).Scan(&path, &wsRoot); err != nil {
		return nil, err
	}
	var paths []string
	if path.String != "" {
		paths = append(paths, filepath.Join(path.String, ".claude", "project.json"))
	}
	if wsRoot.String != "" {
		paths = append(paths, filepath.Join(wsRoot.String, "overlay", "project.json"))
	}
	return paths, nil
}
