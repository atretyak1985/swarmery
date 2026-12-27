package api

// Plan state and plan PRs (SC-17, SC-18) — the HTTP side of internal/planstate,
// all of it behind SWARMERY_PLAN_BRANCH_MODE (planstate.BranchMode):
//
//   - GET /api/epics carries planState / planIgnored / planPr on every plan kept
//     in a project's specs/ (attachPlanStates), from a short-lived per-repo
//     cache: /api/epics is the dashboard's hottest read, and one plan's state
//     costs several git reads;
//   - a phase (or a whole-plan run) of a plan under review is refused 409
//     plan-unmerged (refusePlanUnmerged) — its work must not build on a plan
//     the default branch does not have yet. A local plan runs by borrowing, as
//     it always did;
//   - approving the wizard's third stage with {"openPr": true} sends the plan
//     for review (approvePlanningStage → planPROpener), and
//     POST /api/epics/{taskId}/plan-pr is the retry of that;
//   - POST /api/epics/{taskId}/plan-pr/merge merges the PR of a plan under
//     review — the operator's click on the button that stands where "Run plan"
//     will be;
//   - POST /api/epics/{taskId}/plan-mirror/refresh fetches origin and moves the
//     mirror of the default branch.
//
// With the setting off none of it exists: no field, the routes 404, and
// phases start exactly as before.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// codePlanPRFailed: sending the plan for review failed — no provider, no
// origin, a refused push, a refused PR. The plan stays local; the body's
// planPr carries the error the plan header shows beside its retry.
const codePlanPRFailed = "plan-pr-failed"

// codePlanPRMergeFailed: the plan's PR was not merged — not under review, CI not
// green, edits not pushed, or the host refused. The plan stays under review.
const codePlanPRMergeFailed = "plan-pr-merge-failed"

// planPRTimeout bounds one plan PR attempt (a fetch, a push, a PR create).
const planPRTimeout = 3 * time.Minute

// planPRDTO is what the dashboard knows about a plan's trip to review: its
// state (local | pr-open | merged), its branch and PR once it has them, and
// the last failure ("" when none).
type planPRDTO struct {
	State  string  `json:"state"`
	Branch string  `json:"branch"`
	Number *int    `json:"number"`
	URL    *string `json:"url"`
	Error  *string `json:"error"`
}

func planPRFromInfo(info planstate.Info, err error) *planPRDTO {
	d := &planPRDTO{State: string(info.State), Branch: info.Branch}
	if d.State == "" {
		d.State = string(planstate.Local)
	}
	if info.PRNumber > 0 {
		n := info.PRNumber
		d.Number = &n
	}
	if info.PRURL != "" {
		u := info.PRURL
		d.URL = &u
	}
	msg := info.Error
	if err != nil {
		msg = err.Error()
	}
	if msg != "" {
		d.Error = &msg
	}
	return d
}

// planPROpener sends plan planID of h for review. A package var so the API
// tests stand in for the code host; production resolves the project's
// provider the way the phase land does and calls planstate.OpenPlanPR.
var planPROpener = func(ctx context.Context, db *sql.DB, h planhome.Home, planID string) (planstate.Info, error) {
	provider, det, err := landProvider(ctx, h.RepoRoot, repoprovider.LoadConfig(h.ProjectPath))
	if err != nil {
		return planstate.Info{State: planstate.Local}, err
	}
	if provider == nil {
		return planstate.Info{State: planstate.Local}, fmt.Errorf(
			"the host of this repository's origin (%s) is not a recognised code host — set vcs.provider in .claude/project.json",
			det.Remote.Host)
	}
	return planstate.OpenPlanPRWith(ctx, h, planID, planstate.Deps{DB: db, Provider: provider})
}

// planPRMerger merges the PR of plan planID of h. A package var for the reason
// planPROpener is one.
var planPRMerger = func(ctx context.Context, db *sql.DB, h planhome.Home, planID string) (planstate.Info, error) {
	provider, err := PlanPRProvider(ctx, h.ProjectPath)
	if err != nil {
		return planstate.Info{State: planstate.PROpen}, err
	}
	if provider == nil {
		return planstate.Info{State: planstate.PROpen}, planstate.ErrNoProvider
	}
	return planstate.MergePlanPR(ctx, h, planID, planstate.Deps{DB: db, Provider: provider, Logf: log.Printf})
}

// PlanPRProvider is the code host provider of a repository for the daemon's
// plan PR poller (planstate.Poller.Provider) — the same detection the land
// flow uses. An unrecognised host is (nil, nil): its plan PRs are left alone.
func PlanPRProvider(ctx context.Context, repoDir string) (repoprovider.Provider, error) {
	provider, _, err := landProvider(ctx, repoDir, repoprovider.LoadConfig(repoDir))
	if err != nil {
		return nil, err
	}
	return provider, nil
}

// openPlanPR runs planPROpener for one plan and forgets the repo's cached
// states, so the next /api/epics reads the new one.
func (h *Handler) openPlanPR(ctx context.Context, home planhome.Home, planID string, taskID int64) (planstate.Info, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), planPRTimeout)
	defer cancel()
	info, err := planPROpener(ctx, h.DB, home, planID)
	forgetPlanStates(home.RepoRoot)
	if taskID > 0 {
		publishPlanUpdated(taskID)
	}
	return info, err
}

// specsPlan is a task that is a plan kept in a project's specs/.
type specsPlan struct {
	taskID      int64
	externalID  string
	projectPath string
	home        planhome.Home
}

// loadSpecsPlan resolves task id to a specs/ plan; ok=false (nil error) when
// the task is some other kind of plan, or its project has no plans home.
func (h *Handler) loadSpecsPlan(taskID int64) (specsPlan, bool, error) {
	var p specsPlan
	var planDir sql.NullString
	err := h.DB.QueryRow(`SELECT t.id, COALESCE(t.external_id, ''), COALESCE(pr.path, ''),
		       (SELECT path FROM task_artifacts WHERE task_id = t.id AND kind = 'plan')
		  FROM tasks t JOIN projects pr ON pr.id = t.project_id
		 WHERE t.id = ?`, taskID).Scan(&p.taskID, &p.externalID, &p.projectPath, &planDir)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return p, false, err
	}
	if !isSpecsPlan(p.externalID, planDir.String) || p.projectPath == "" {
		return p, false, nil
	}
	home, err := planhome.Resolve(p.projectPath)
	if err != nil {
		return p, false, nil
	}
	p.home = home
	return p, true, nil
}

// isSpecsPlan reports whether a task with that external id and plan dir is a
// plan kept in specs/: an NNN-slug id read from a specs/<id> dir (the
// checkout's, a plan branch's working copy's or the mirror's).
func isSpecsPlan(externalID, planDir string) bool {
	if _, _, ok := planhome.ParseDirName(externalID); !ok || planDir == "" {
		return false
	}
	return filepath.Base(filepath.Dir(filepath.Clean(planDir))) == "specs"
}

// refusePlanUnmerged answers 409 plan-unmerged when the plan of the task is
// under review, and reports whether it wrote the response. Nothing with the
// setting off, for a plan that is not in specs/, or when the state cannot be
// read (the run then starts as it always did).
func (h *Handler) refusePlanUnmerged(w http.ResponseWriter, ctx context.Context, taskID int64) bool {
	if !planstate.BranchMode() {
		return false
	}
	p, ok, err := h.loadSpecsPlan(taskID)
	if err != nil || !ok {
		return false
	}
	info, err := planstate.Resolve(ctx, p.home, p.externalID, planstate.Deps{DB: h.DB})
	if err != nil || info.State != planstate.PROpen {
		return false
	}
	fields := map[string]any{"branch": info.Branch, "planState": string(info.State)}
	if info.PRURL != "" {
		fields["prUrl"] = info.PRURL
	}
	if info.PRNumber > 0 {
		fields["prNumber"] = info.PRNumber
	}
	writeConflictFields(w, codePlanUnmerged,
		"this plan is under review on "+info.Branch+" and not in the default branch yet — "+
			"merge the plan's PR before running its phases", fields)
	return true
}

// refusePhasePlanUnmerged is refusePlanUnmerged for the plan of a phase.
func (h *Handler) refusePhasePlanUnmerged(w http.ResponseWriter, ctx context.Context, phaseID int64) bool {
	if !planstate.BranchMode() {
		return false
	}
	var taskID int64
	if err := h.DB.QueryRow(`SELECT workspace_task_id FROM epic_phases WHERE id = ?`, phaseID).Scan(&taskID); err != nil {
		return false
	}
	return h.refusePlanUnmerged(w, ctx, taskID)
}

// POST /api/epics/{taskId}/plan-pr → 200 {planPr} once the plan's PR is open;
// 422 {error, code: plan-pr-failed, planPr} when it could not be sent (the plan
// stays local, planPr.error says why); 409 for an ignored or merged plan; 404
// with the setting off, an unknown task, or a plan not kept in specs/.
// requireLocalOrigin.
func (h *Handler) postPlanPR(w http.ResponseWriter, r *http.Request) {
	if !planstate.BranchMode() {
		writeClientErr(w, http.StatusNotFound, "plan branch mode is off")
		return
	}
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	p, ok, err := h.loadSpecsPlan(taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !ok {
		writeClientErr(w, http.StatusNotFound, "not a plan kept in the project's specs/")
		return
	}
	info, err := h.openPlanPR(r.Context(), p.home, p.externalID, p.taskID)
	switch {
	case errors.Is(err, planstate.ErrIgnored), errors.Is(err, planstate.ErrMerged):
		writeConflictFields(w, codePlanPRFailed, err.Error(), map[string]any{"planPr": planPRFromInfo(info, err)})
	case err != nil:
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]any{
			"error": err.Error(), "code": codePlanPRFailed, "planPr": planPRFromInfo(info, err),
		})
	default:
		writeJSON(w, map[string]any{"planPr": planPRFromInfo(info, nil)}, nil)
	}
}

// POST /api/epics/{taskId}/plan-pr/merge → 200 {planPr} once the plan's PR is
// merged (planPr.state merged); 422 {error, code: plan-pr-merge-failed, planPr}
// when it was not, the plan staying as it was; 404 with the setting off, an
// unknown task, or a plan not kept in specs/. requireLocalOrigin.
func (h *Handler) mergePlanPR(w http.ResponseWriter, r *http.Request) {
	if !planstate.BranchMode() {
		writeClientErr(w, http.StatusNotFound, "plan branch mode is off")
		return
	}
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	p, ok, err := h.loadSpecsPlan(taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !ok {
		writeClientErr(w, http.StatusNotFound, "not a plan kept in the project's specs/")
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), planPRTimeout)
	defer cancel()
	info, err := planPRMerger(ctx, h.DB, p.home, p.externalID)
	forgetPlanStates(p.home.RepoRoot)
	publishPlanUpdated(p.taskID)
	if err != nil {
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]any{
			"error": err.Error(), "code": codePlanPRMergeFailed, "planPr": planPRFromInfo(info, err),
		})
		return
	}
	writeJSON(w, map[string]any{"planPr": planPRFromInfo(info, nil)}, nil)
}

// POST /api/epics/{taskId}/plan-mirror/refresh → 200 {mirror}: fetch origin
// and move the mirror of the default branch. 502 when the fetch or the mirror
// failed; 404 with the setting off or for a plan not kept in specs/.
// requireLocalOrigin.
func (h *Handler) refreshPlanMirror(w http.ResponseWriter, r *http.Request) {
	if !planstate.BranchMode() {
		writeClientErr(w, http.StatusNotFound, "plan branch mode is off")
		return
	}
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	p, ok, err := h.loadSpecsPlan(taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !ok {
		writeClientErr(w, http.StatusNotFound, "not a plan kept in the project's specs/")
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), planPRTimeout)
	defer cancel()
	if err := planstate.RefreshMirror(ctx, p.home, planstate.Deps{DB: h.DB}); err != nil {
		writeClientErr(w, http.StatusBadGateway, err.Error())
		return
	}
	forgetPlanStates(p.home.RepoRoot)
	publishPlanUpdated(taskID)
	writeJSON(w, map[string]any{"mirror": planstate.MirrorDir(planstate.DefaultDataDir(), p.home.RepoRoot)}, nil)
}

// ─── the epic DTO ───────────────────────────────────────────────────────────

// planStateTTL is how long one repo's plan states are reused by /api/epics. A
// plan PR opened from the dashboard forgets them at once; the poller's moves
// are seen within this window.
const planStateTTL = 15 * time.Second

type planStateEntry struct {
	at    time.Time
	infos map[string]planstate.Info
}

var (
	planStateMu    sync.Mutex
	planStateCache = map[string]planStateEntry{}
)

func forgetPlanStates(repo string) {
	planStateMu.Lock()
	delete(planStateCache, repo)
	planStateMu.Unlock()
}

// cachedPlanStates is ResolveMany for ids of home, reused for planStateTTL
// when every id is in the cached answer.
func cachedPlanStates(ctx context.Context, db *sql.DB, home planhome.Home, ids []string) map[string]planstate.Info {
	planStateMu.Lock()
	e, ok := planStateCache[home.RepoRoot]
	planStateMu.Unlock()
	if ok && time.Since(e.at) < planStateTTL {
		hit := true
		for _, id := range ids {
			if _, in := e.infos[id]; !in {
				hit = false
				break
			}
		}
		if hit {
			return e.infos
		}
	}
	infos, err := planstate.ResolveMany(ctx, home, ids, planstate.Deps{DB: db})
	if err != nil {
		return infos // every id still answers (local); not cached, so the next read retries
	}
	planStateMu.Lock()
	planStateCache[home.RepoRoot] = planStateEntry{at: time.Now(), infos: infos}
	planStateMu.Unlock()
	return infos
}

// attachPlanStates fills planState / planIgnored / planPr on every specs/ plan
// of out. Nothing with the setting off: the fields stay absent.
func (h *epicsReq) attachPlanStates(ctx context.Context, out []epicDTO) {
	if !planstate.BranchMode() {
		return
	}
	byProject := map[int64][]int{}
	for i := range out {
		if isSpecsPlan(out[i].ExternalID, out[i].PlanDir) {
			byProject[out[i].ProjectID] = append(byProject[out[i].ProjectID], i)
		}
	}
	for projectID, idx := range byProject {
		var path string
		if err := h.rq().QueryRow(`SELECT path FROM projects WHERE id = ?`, projectID).Scan(&path); err != nil {
			continue
		}
		home, err := planhome.Resolve(path)
		if err != nil {
			continue
		}
		ids := make([]string, 0, len(idx))
		for _, i := range idx {
			ids = append(ids, out[i].ExternalID)
		}
		infos := cachedPlanStates(ctx, h.rdb(), home, ids)
		for _, i := range idx {
			info, ok := infos[out[i].ExternalID]
			if !ok {
				continue
			}
			state := string(info.State)
			ignored := info.Ignored
			out[i].PlanState = &state
			out[i].PlanIgnored = &ignored
			if info.Branch != "" || info.PRNumber > 0 || info.PRURL != "" || info.Error != "" {
				out[i].PlanPR = planPRFromInfo(info, nil)
			}
			if info.State == planstate.Merged {
				attachPlanRecord(ctx, home, out[i].ExternalID, &out[i])
			}
		}
	}
}
