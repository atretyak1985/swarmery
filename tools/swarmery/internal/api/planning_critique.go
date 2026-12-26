package api

// The plan critic at the review stop of the staged wizard's plan stage (plan
// 101): a fresh, read-only session's answer to "what is weakest in this plan".
//
//	GET  /api/projects/{id}/planning/critique → {critique: null | {…}}
//	POST /api/projects/{id}/planning/critique → 202, a new run ("run again")
//
// The first close of the plan stage starts one on its own (AttachPlanCritic
// wires planning.Service.StageClosed); POST …/planning/stage/return sends
// chosen points back (planning.go). The critic blocks nothing: approve, return
// and the wizard's cancel only cancel a running one after their own state
// change succeeded (AD-6).

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/plancritic"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
)

// planCriticSvc is attached once at daemon startup (nil ⇒ the critique routes
// 503 and no critic ever starts).
var planCriticSvc *plancritic.Service

// AttachPlanCritic wires the critic into the api layer and into the planning
// service's StageClosed seam: the first close of a wizard's plan stage starts
// one critic when SWARMERY_PLANNING_CRITIC is on. Its Notify republishes the
// planner session, the event the wizard page already listens to. Called from
// cmd/swarmery after AttachPlanning; AttachPlanCritic(p, nil) detaches.
func AttachPlanCritic(p *planning.Service, c *plancritic.Service) {
	if c != nil && c.Notify == nil {
		db := c.DB
		c.Notify = func(wizardID int64) {
			var sid int64
			if err := db.QueryRow(`SELECT se.id FROM planning_sessions w
				JOIN sessions se ON se.session_uuid = w.session_uuid WHERE w.id = ?`, wizardID).Scan(&sid); err == nil {
				publishSessionUpdated(sid)
			}
		}
	}
	if p != nil {
		if c == nil {
			p.StageClosed = nil
		} else {
			p.StageClosed = func(sc planning.StageClose) { autoStartCritique(c, sc) }
		}
	}
	planCriticSvc = c
}

// autoStartCritique starts the critic for a closed stage when it is the plan
// stage, the setting is on and the wizard has no critique yet. The row check,
// not memory, keeps a returned and rewritten plan (and a daemon restart) from
// starting another (AD-2).
func autoStartCritique(c *plancritic.Service, sc planning.StageClose) {
	if sc.Stage != planning.StagePlan || !plancritic.AutoStartEnabled() {
		return
	}
	has, err := c.HasCritique(sc.WizardID)
	if err != nil {
		log.Printf("warning: plancritic: wizard=%d: %v", sc.WizardID, err)
		return
	}
	if has {
		return
	}
	if _, err := c.Start(sc.WizardID); err != nil && !errors.Is(err, plancritic.ErrRunning) {
		log.Printf("warning: plancritic: start wizard=%d: %v", sc.WizardID, err)
	}
}

// critiqueWizard is the project's newest wizard as the critique routes need it.
type critiqueWizard struct {
	id      int64
	status  string
	stage   string
	planDir string
}

// newestCritiqueWizard reads the project's newest wizard (nil when none).
func newestCritiqueWizard(db *sql.DB, projectID int64) (*critiqueWizard, error) {
	var w critiqueWizard
	err := db.QueryRow(`SELECT id, status, COALESCE(stage, ''), COALESCE(plan_dir, '')
		FROM planning_sessions WHERE project_id = ? ORDER BY id DESC LIMIT 1`, projectID).
		Scan(&w.id, &w.status, &w.stage, &w.planDir)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

// cancelCritiqueOf cancels the running critic of the wizard with the planner
// session uuid, if there is one.
func cancelCritiqueOf(db *sql.DB, uuid string) {
	c := planCriticSvc
	if c == nil || uuid == "" {
		return
	}
	var id int64
	if err := db.QueryRow(`SELECT id FROM planning_sessions WHERE session_uuid = ?`, uuid).Scan(&id); err != nil {
		return
	}
	c.Cancel(id)
}

// cancelCritiqueOfProject cancels the running critic of the project's newest
// wizard, if there is one.
func cancelCritiqueOfProject(db *sql.DB, projectID int64) {
	c := planCriticSvc
	if c == nil {
		return
	}
	if w, err := newestCritiqueWizard(db, projectID); err == nil && w != nil {
		c.Cancel(w.id)
	}
}

// critiquePointWire is one point with its 1-based number and whether it can be
// sent back at the plan stage (AD-8: a point about a spec-stage file cannot).
type critiquePointWire struct {
	plancritic.Point
	Number     int  `json:"number"`
	Returnable bool `json:"returnable"`
}

// critiqueWire is the critique part of GET …/planning/critique.
type critiqueWire struct {
	Status      string              `json:"status"`
	Points      []critiquePointWire `json:"points"`
	NotChecked  string              `json:"notChecked"`
	RawReply    string              `json:"rawReply"`
	Detail      string              `json:"detail"`
	Stale       bool                `json:"stale"`
	Taken       []int               `json:"taken"`
	SessionUUID string              `json:"sessionUuid"`
	StartedAt   string              `json:"startedAt"`
	FinishedAt  *string             `json:"finishedAt"`
}

func toCritiqueWire(v plancritic.View) critiqueWire {
	d := critiqueWire{
		Status:      v.Status,
		Points:      make([]critiquePointWire, 0, len(v.Points)),
		NotChecked:  v.NotChecked,
		RawReply:    v.RawReply,
		Detail:      v.Detail,
		Stale:       v.Stale,
		Taken:       v.Taken,
		SessionUUID: v.SessionUUID,
		StartedAt:   v.CreatedAt,
	}
	if d.Taken == nil {
		d.Taken = []int{}
	}
	if v.FinishedAt != "" {
		f := v.FinishedAt
		d.FinishedAt = &f
	}
	for i, p := range v.Points {
		if p.Evidence == nil {
			p.Evidence = []string{}
		}
		d.Points = append(d.Points, critiquePointWire{Point: p, Number: i + 1, Returnable: pointReturnable(p.File, v.PlanDir)})
	}
	return d
}

// pointReturnable is false when file names a file the spec stage writes
// (planning.StageFiles(StageSpec)): the return message forbids the plan stage
// to change it, so the operator fixes it by hand (AD-8). file is relative to
// the plan dir; an absolute path inside planDir and a path relative to the
// project root that runs through the plan dir are read the same way.
func pointReturnable(file, planDir string) bool {
	f := strings.TrimSpace(filepath.ToSlash(file))
	if f == "" {
		return true
	}
	dir := filepath.ToSlash(filepath.Clean(planDir))
	if planDir != "" && strings.HasPrefix(f, dir+"/") {
		f = strings.TrimPrefix(f, dir+"/")
	} else if planDir != "" {
		if i := strings.Index(f, "/"+path.Base(dir)+"/"); i >= 0 {
			f = f[i+len(path.Base(dir))+2:]
		} else if strings.HasPrefix(f, path.Base(dir)+"/") {
			f = strings.TrimPrefix(f, path.Base(dir)+"/")
		}
	}
	f = strings.TrimPrefix(path.Clean(f), "./")
	for _, s := range planning.StageFiles(planning.StageSpec) {
		if f == s || (strings.HasSuffix(s, "/") && strings.HasPrefix(f, s)) {
			return false
		}
	}
	return true
}

// GET /api/projects/{id}/planning/critique → {critique: null} or {critique:
// {status, points, notChecked, rawReply, detail, stale, taken, sessionUuid,
// startedAt, finishedAt}} for the project's newest wizard. A read never starts
// a critic. 503 when the critic is not attached.
func (h *Handler) getPlanningCritique(w http.ResponseWriter, r *http.Request) {
	c := planCriticSvc
	if c == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "plan critic not attached")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid project id")
		return
	}
	wz, err := newestCritiqueWizard(h.DB, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if wz == nil {
		writeJSON(w, map[string]any{"critique": nil}, nil)
		return
	}
	v, err := c.Latest(wz.id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if v == nil {
		writeJSON(w, map[string]any{"critique": nil}, nil)
		return
	}
	writeJSON(w, map[string]any{"critique": toCritiqueWire(*v)}, nil)
}

// POST /api/projects/{id}/planning/critique (no body) → 202 {critique} for a
// new run of the critic ("run again"; works with SWARMERY_PLANNING_CRITIC off).
// requireLocalOrigin. 404 no wizard; 409 outside awaiting_review on the plan
// stage, or while a critic runs; 503 when not attached.
func (h *Handler) runPlanningCritique(w http.ResponseWriter, r *http.Request) {
	c := planCriticSvc
	if c == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "plan critic not attached")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid project id")
		return
	}
	wz, err := newestCritiqueWizard(h.DB, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if wz == nil {
		writeClientErr(w, http.StatusNotFound, "no planning session for this project")
		return
	}
	if wz.status != planning.StatusAwaitingReview || wz.stage != string(planning.StagePlan) {
		writeClientErr(w, http.StatusConflict, "the critic reads a plan only at the review stop of the plan stage")
		return
	}
	row, err := c.Start(wz.id)
	switch {
	case errors.Is(err, plancritic.ErrRunning):
		writeClientErr(w, http.StatusConflict, "a critic is already running for this plan")
		return
	case errors.Is(err, plancritic.ErrNoPlanDir):
		writeClientErr(w, http.StatusConflict, "the wizard has no plan dir yet")
		return
	case errors.Is(err, plancritic.ErrWizardNotFound):
		writeClientErr(w, http.StatusNotFound, "no planning session for this project")
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]any{"critique": toCritiqueWire(plancritic.View{Row: row})})
}

// critiquePointsHeader introduces the chosen points in the return remark.
const critiquePointsHeader = "Points from an independent reading of the plan, chosen by the operator:"

// chosenCritique validates the critique points of a stage return against the
// project's newest wizard and its newest critique. It returns the points in
// the order chosen and the critique's id, or the HTTP status and message of
// the refusal (status 0 = accepted).
func chosenCritique(db *sql.DB, projectID int64, nums []int) (points []plancritic.Point, critiqueID int64, status int, msg string) {
	wz, err := newestCritiqueWizard(db, projectID)
	if err != nil {
		return nil, 0, http.StatusInternalServerError, "could not read the planning session"
	}
	if wz == nil {
		return nil, 0, http.StatusNotFound, "no planning session for this project"
	}
	if wz.status != planning.StatusAwaitingReview {
		return nil, 0, http.StatusConflict, "planning session is not awaiting a stage review"
	}
	if wz.stage != string(planning.StagePlan) {
		return nil, 0, http.StatusBadRequest, "critique points can be sent back only at the plan stage"
	}
	c := planCriticSvc
	if c == nil {
		return nil, 0, http.StatusBadRequest, "there is no critique to take points from"
	}
	v, err := c.Latest(wz.id)
	if err != nil {
		return nil, 0, http.StatusInternalServerError, "could not read the critique"
	}
	if v == nil || v.Status != plancritic.StatusDone || len(v.Points) == 0 {
		return nil, 0, http.StatusBadRequest, "there is no finished critique to take points from"
	}
	seen := map[int]bool{}
	for _, n := range nums {
		if n < 1 || n > len(v.Points) {
			return nil, 0, http.StatusBadRequest, fmt.Sprintf("the critique has no point %d", n)
		}
		if seen[n] {
			return nil, 0, http.StatusBadRequest, fmt.Sprintf("point %d is chosen twice", n)
		}
		seen[n] = true
		p := v.Points[n-1]
		if !pointReturnable(p.File, v.PlanDir) {
			return nil, 0, http.StatusBadRequest, fmt.Sprintf("point %d is about %s, a file of the spec stage: fix it by hand in the Edit view", n, p.File)
		}
		points = append(points, p)
	}
	return points, v.ID, 0, ""
}

// fenceRun is a run of three or more backticks: inside the return remark it
// would close the fence BuildStageReturnMessage wraps the remark in.
var fenceRun = regexp.MustCompile("`{3,}")

// neutraliseFences replaces every backtick of a fence run with a single quote.
func neutraliseFences(s string) string {
	return fenceRun.ReplaceAllStringFunc(s, func(m string) string { return strings.Repeat("'", len(m)) })
}

// composeReturnRemark is the operator's remark followed by the chosen points:
// for each what is wrong, the evidence and the change (AD-7). The points'
// fences are neutralised; the operator's own text is left as typed.
func composeReturnRemark(remark string, nums []int, points []plancritic.Point) string {
	if len(points) == 0 {
		return remark
	}
	var b strings.Builder
	if remark != "" {
		b.WriteString(remark)
		b.WriteString("\n\n")
	}
	b.WriteString(critiquePointsHeader)
	b.WriteString("\n")
	for i, p := range points {
		fmt.Fprintf(&b, "\n%d. %s\n", nums[i], neutraliseFences(strings.TrimSpace(p.What)))
		if len(p.Evidence) > 0 {
			b.WriteString("Evidence:\n")
			for _, e := range p.Evidence {
				fmt.Fprintf(&b, "- %s\n", neutraliseFences(strings.TrimSpace(e)))
			}
		}
		if c := strings.TrimSpace(p.Change); c != "" {
			fmt.Fprintf(&b, "Change: %s\n", neutraliseFences(c))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
