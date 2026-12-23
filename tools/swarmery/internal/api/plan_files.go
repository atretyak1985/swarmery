package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planfiles"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
)

// planFilesResponse is the body of GET /api/epics/{taskId}/files and
// GET /api/projects/{id}/planning/files.
type planFilesResponse struct {
	Files     []planfiles.Entry `json:"files"`
	Truncated bool              `json:"truncated"`
}

// getPlanFiles — GET /api/epics/{taskId}/files. Lists every file of the task's
// plan dir (sub-folders included) as plan-relative entries.
func (h *Handler) getPlanFiles(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	var planDir string
	err := h.DB.QueryRow(
		`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`, taskID).Scan(&planDir)
	if err != nil {
		writePlanDocErr(w, err)
		return
	}
	if err := planhome.CheckPlanDir(planDir); err != nil {
		writePlanDocErr(w, err)
		return
	}
	writePlanFiles(w, planDir)
}

func writePlanFiles(w http.ResponseWriter, planDir string) {
	entries, truncated, err := planfiles.List(planDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeClientErr(w, http.StatusNotFound, "plan directory not found")
			return
		}
		writeErr(w, err)
		return
	}
	writeJSON(w, planFilesResponse{Files: entries, Truncated: truncated}, nil)
}

// wizardPlanDir is the plan dir of the project's wizard session — its newest
// planning_sessions row (older rows are history). A plan_dir naming the task
// dir is taken to its plan/ leaf when that exists. sql.ErrNoRows when there is
// no session or it has no plan dir yet.
func (h *Handler) wizardPlanDir(projectID int64) (string, error) {
	var planDir string
	err := h.DB.QueryRow(
		`SELECT COALESCE(plan_dir, '') FROM planning_sessions WHERE project_id = ? ORDER BY id DESC LIMIT 1`,
		projectID).Scan(&planDir)
	if err != nil {
		return "", err
	}
	planDir = strings.TrimSpace(planDir)
	if planDir == "" {
		return "", sql.ErrNoRows
	}
	if filepath.Base(filepath.Clean(planDir)) != "plan" {
		// Lstat: a plan/ leaf that is a symlink is not taken.
		if fi, err := os.Lstat(filepath.Join(planDir, "plan")); err == nil && fi.IsDir() {
			planDir = filepath.Join(planDir, "plan")
		}
	}
	if err := checkWizardPlanDir(planDir); err != nil {
		return "", err
	}
	if fi, err := os.Stat(planDir); err != nil || !fi.IsDir() {
		return "", sql.ErrNoRows
	}
	return planDir, nil
}

// checkWizardPlanDir refuses, with planhome.ErrLinkedPlan, a wizard plan dir
// reached through a symlink the repository can commit: a linked specs/NNN-slug
// (planhome.CheckPlanDir) or a linked plan/ leaf.
func checkWizardPlanDir(planDir string) error {
	planDir = filepath.Clean(planDir)
	if filepath.Base(planDir) != "plan" {
		return planhome.CheckPlanDir(planDir)
	}
	if fi, err := os.Lstat(planDir); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", planhome.ErrLinkedPlan, planDir)
	}
	return planhome.CheckPlanDir(filepath.Dir(planDir))
}

func parseProjectIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid project id")
		return 0, false
	}
	return id, true
}

// getPlanningFiles — GET /api/projects/{id}/planning/files. The file list of
// the plan dir the project's wizard session is writing; 404 without one.
func (h *Handler) getPlanningFiles(w http.ResponseWriter, r *http.Request) {
	id, ok := parseProjectIDParam(w, r)
	if !ok {
		return
	}
	planDir, err := h.wizardPlanDir(id)
	if err != nil {
		writePlanningPlanErr(w, err)
		return
	}
	writePlanFiles(w, planDir)
}

// getPlanningDoc — GET /api/projects/{id}/planning/doc?path=. One file of the
// wizard session's plan dir; same confinement and codes as getPlanDoc.
func (h *Handler) getPlanningDoc(w http.ResponseWriter, r *http.Request) {
	id, ok := parseProjectIDParam(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if strings.TrimSpace(rel) == "" {
		writeClientErr(w, http.StatusBadRequest, "path query param required")
		return
	}
	planDir, err := h.wizardPlanDir(id)
	if err != nil {
		writePlanningPlanErr(w, err)
		return
	}
	path, err := planfiles.Resolve(planDir, rel)
	if err != nil {
		writePlanDocErr(w, err)
		return
	}
	writePlanDocBody(w, path, rel)
}

// putPlanningDoc — PUT /api/projects/{id}/planning/doc?path= {content}. The
// operator fixes a file of the staged wizard's plan by hand at a review stop.
// Only a markdown file that already exists in the plan dir, and only while the
// wizard waits in awaiting_review: any other status (a stage being written
// right now) answers 409, so a file never changes under the planner. The old
// bytes are backed up first, as on the epic docs PUT.
func (h *Handler) putPlanningDoc(w http.ResponseWriter, r *http.Request) {
	id, ok := parseProjectIDParam(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if strings.TrimSpace(rel) == "" {
		writeClientErr(w, http.StatusBadRequest, "path query param required")
		return
	}
	if !strings.EqualFold(filepath.Ext(rel), ".md") {
		writeClientErr(w, http.StatusBadRequest, "only .md files of the plan can be edited")
		return
	}
	var reqBody struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, planDocMaxBytes+4096)).Decode(&reqBody); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(reqBody.Content) > planDocMaxBytes {
		writeClientErr(w, http.StatusRequestEntityTooLarge, "doc too large")
		return
	}
	var status string
	if err := h.DB.QueryRow(
		`SELECT COALESCE(status, '') FROM planning_sessions WHERE project_id = ? ORDER BY id DESC LIMIT 1`,
		id).Scan(&status); err != nil {
		writePlanningPlanErr(w, err)
		return
	}
	if status != planning.StatusAwaitingReview {
		writeClientErr(w, http.StatusConflict, "the plan's files can be edited only while a stage waits for review")
		return
	}
	planDir, err := h.wizardPlanDir(id)
	if err != nil {
		writePlanningPlanErr(w, err)
		return
	}
	path, err := planfiles.Resolve(planDir, rel)
	if err != nil {
		writePlanDocErr(w, err)
		return
	}
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		writeClientErr(w, http.StatusNotFound, "doc not found")
		return
	}
	backup, err := writePlanDocFile(path, reqBody.Content)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, planDocResponse{Path: rel, Content: reqBody.Content, Backup: backup}, nil)
}

func writePlanningPlanErr(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeClientErr(w, http.StatusNotFound, "no planning session with a plan directory for this project")
		return
	}
	if errors.Is(err, planhome.ErrLinkedPlan) {
		writeClientErr(w, http.StatusBadRequest, "invalid path")
		return
	}
	writeErr(w, err)
}

// writePlanDocBody answers a resolved plan file read the way getPlanDoc always
// has: 404 when missing, else the planDocResponse.
func writePlanDocBody(w http.ResponseWriter, path, rel string) {
	body, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			writeClientErr(w, http.StatusNotFound, "doc not found")
			return
		}
		writeErr(w, err)
		return
	}
	writeJSON(w, planDocResponse{Path: rel, Content: string(body)}, nil)
}
