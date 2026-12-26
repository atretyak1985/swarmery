package api

// The dashboard's writes of a plan kept in specs/ and the plan's record
// (phase 14, SC-21) — the HTTP side of planstate.WriteTarget and the record:
//
//   - PUT/PATCH /api/epics/{taskId}/docs and an applied revision of a merged
//     plan go to the plan's overlay, never into the mirror or the operator's
//     checkout of the default branch, and the doc endpoint serves them back at
//     once (origin "overlay"); a plan under review writes its plan branch's
//     working copy and commits there; a local plan writes its dir as it
//     always did;
//   - the document of a merged plan's phase that is running on its branch is
//     the run's: an edit is refused 409 plan-tracked-readonly;
//   - a phase whose document has an edit the default branch does not have yet
//     does not start: 409 plan-record-unmerged (phaserun's admission, mapped in
//     writePhaseStartRefusal);
//   - GET /api/epics/{taskId}/plan-record lists the files waiting and the
//     record PR, POST …/plan-record/flush sends them (the plan header's
//     "Send edits"); the change-request poller sends them on its own
//     SWARMERY_PLAN_RECORD_FLUSH_SECONDS after the last write.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// Wire codes of the record (runconflict.go's family).
const (
	// codePlanRecordUnmerged: the phase's document has an edit the default
	// branch does not have yet — in the plan's overlay, or on its record branch
	// whose PR is not merged. The body names the `doc` and, once sent, the
	// record `branch`, `prUrl` and `prNumber`. The fix is sending the plan's
	// edits and merging their PR.
	codePlanRecordUnmerged = "plan-record-unmerged"
	// codePlanTrackedReadonly: an edit of the document of a merged plan's phase
	// that is running on its branch — the run owns the file until it ends.
	codePlanTrackedReadonly = "plan-tracked-readonly"
	// codePlanRecordFlushFailed: sending the plan's edits failed (no provider,
	// a refused push, a refused PR); the body's planRecord carries the error.
	codePlanRecordFlushFailed = "plan-record-flush-failed"
)

// planRecordDTO is what the dashboard knows about a merged plan's record: the
// files waiting for the default branch, and the record branch and PR.
type planRecordDTO struct {
	Pending []string `json:"pending"`
	Branch  string   `json:"branch"`
	State   string   `json:"state"`
	Number  *int     `json:"number"`
	URL     *string  `json:"url"`
	Error   *string  `json:"error"`
}

func planRecordFromStatus(s planstate.RecordStatus, err error) *planRecordDTO {
	d := &planRecordDTO{Pending: s.Pending, Branch: s.Branch, State: s.State}
	if d.Pending == nil {
		d.Pending = []string{}
	}
	if s.PRNumber > 0 {
		n := s.PRNumber
		d.Number = &n
	}
	if s.PRURL != "" {
		u := s.PRURL
		d.URL = &u
	}
	msg := s.Error
	if err != nil {
		msg = err.Error()
	}
	if msg != "" {
		d.Error = &msg
	}
	return d
}

// planRecordFlusher sends plan planID's edits. A package var so the API tests
// stand in for the code host; production resolves the project's provider the
// way the phase land does.
var planRecordFlusher = func(ctx context.Context, db *sql.DB, h planhome.Home, planID string) (planstate.RecordStatus, error) {
	provider, err := planHostProvider(ctx, h)
	if err != nil {
		return planstate.RecordStatus{}, err
	}
	return planstate.FlushRecord(ctx, h, planID, planstate.Deps{DB: db, Provider: provider, Logf: log.Printf})
}

// planHostProvider is the code host provider of h's repository, or an error
// naming the setting that fixes an unrecognised host.
func planHostProvider(ctx context.Context, h planhome.Home) (repoprovider.Provider, error) {
	provider, det, err := landProvider(ctx, h.RepoRoot, repoprovider.LoadConfig(h.ProjectPath))
	if err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, fmt.Errorf(
			"the host of this repository's origin (%s) is not a recognised code host — set vcs.provider in .claude/project.json",
			det.Remote.Host)
	}
	return provider, nil
}

// ─── routing a dashboard write ─────────────────────────────────────────────

// planDocWrite is where one dashboard write of a plan doc goes. routed=false:
// the doc is written where it lies (the setting off, a plan not in specs/, a
// local plan, a state git cannot tell).
type planDocWrite struct {
	routed bool
	home   planhome.Home
	info   planstate.Info
	target planstate.Target
	rel    string
	planID string
	dir    string // the plan dir the task's artifact names
	// settling, set with planstate.ErrTrackedReadonly: the phase's executor is
	// done and the run's own checks still hold the doc.
	settling bool
}

// routePlanDocWrite asks planstate.WriteTarget where by's write of the plan
// doc at path (resolved by resolvePlanDocForWrite) goes. The refusal
// planstate.ErrTrackedReadonly is the only error a caller answers as itself.
func (h *Handler) routePlanDocWrite(ctx context.Context, taskID int64, path string, by planstate.Writer) (planDocWrite, error) {
	var out planDocWrite
	if !planstate.BranchMode() {
		return out, nil
	}
	p, ok, err := h.loadSpecsPlan(taskID)
	if err != nil || !ok {
		return out, nil
	}
	var planDir string
	if err := h.DB.QueryRow(`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`, taskID).Scan(&planDir); err != nil || planDir == "" {
		return out, nil
	}
	rel := planRel(planDir, path)
	if rel == "" {
		return out, nil
	}
	planID := filepath.Base(planDir)
	info, err := planstate.Resolve(ctx, p.home, planID, planstate.Deps{DB: h.DB})
	if err != nil {
		log.Printf("warning: api: plan %s state unreadable, its doc is written where it lies: %v", planID, err)
		return out, nil
	}
	if info.Dir == "" {
		info.Dir = planDir
	}
	w := planstate.Write{By: by, RelPath: rel}
	if phaseID, _, ok := h.phaseOfDoc(taskID, path); ok {
		var branch, state string
		_ = h.DB.QueryRow(`SELECT COALESCE(run_branch, ''), COALESCE(run_state, '') FROM epic_phases WHERE id = ?`, phaseID).
			Scan(&branch, &state)
		repo, err := (&phaserun.Service{DB: h.DB}).RunRoot(phaseID)
		if err != nil {
			repo = p.home.RepoRoot
		}
		w.Run = planstate.RunRef{Repo: repo, Branch: branch}
		// InFlight, not ExecutorInFlight: until the slot is free the daemon still
		// writes the doc on the run branch (the review block). An overlay copy made
		// now would start from a text about to change — the record would no longer
		// see that it awaits the phase's PR — and would hold a fix round's start.
		inFlight := phaserunSvc != nil && phaserunSvc.InFlight(phaseID)
		w.Running = state == "running" || inFlight
		out.settling = inFlight && !phaserunSvc.ExecutorInFlight(phaseID)
	}
	t, err := planstate.WriteTarget(ctx, p.home, info, w)
	if err != nil {
		return out, err
	}
	if t.Dest == planstate.DestWorkdir {
		return out, nil
	}
	return planDocWrite{routed: true, home: p.home, info: info, target: t, rel: rel, planID: planID, dir: planDir}, nil
}

// readRouted is the content a routed write starts from: the overlay's copy or
// the plan's own for the record, the working copy's file for a plan branch.
func (h *Handler) readRouted(r planDocWrite) ([]byte, error) {
	if r.target.Dest == planstate.DestRecordBranch {
		return planstate.RecordBase(context.Background(), r.home, r.info, r.rel, r.target.Run)
	}
	return os.ReadFile(filepath.Join(r.target.Dir, filepath.FromSlash(r.rel)))
}

// writeRouted writes content as r's file where r goes, and tells the scanner
// and the dashboard: the overlay (the record) or the plan branch's working
// copy, committed there and pushed when the host is known.
func (h *Handler) writeRouted(ctx context.Context, r planDocWrite, content []byte, message string) error {
	switch r.target.Dest {
	case planstate.DestRecordBranch:
		base, err := h.readRouted(r)
		if err != nil {
			base = nil // a new file starts from nothing
		}
		if err := planstate.WriteRecord(ctx, r.home, r.planID, r.rel, base, content, r.target.Run); err != nil {
			return err
		}
	case planstate.DestPlanBranch:
		p := filepath.Join(r.target.Dir, filepath.FromSlash(r.rel))
		if err := os.WriteFile(p, content, 0o644); err != nil {
			return err
		}
		deps := planstate.Deps{DB: h.DB, Logf: log.Printf}
		if prov, err := planHostProvider(ctx, r.home); err == nil {
			deps.Provider = prov
		}
		if err := planstate.CommitPlanBranch(ctx, r.target.Dir, r.rel, r.target.Branch, message, deps); err != nil {
			log.Printf("warning: api: plan %s: %v", r.planID, err)
		}
	default:
		return fmt.Errorf("api: a dashboard write cannot go to %s", r.target.Dest)
	}
	if revisionRescan != nil {
		revisionRescan(r.dir)
	}
	return nil
}

// originOf is the doc endpoint's origin for a routed write's answer.
func originOf(r planDocWrite) string {
	if r.target.Dest == planstate.DestRecordBranch {
		return planstate.OriginOverlay
	}
	return ""
}

// trackedReadonlyMsg is the text of the plan-tracked-readonly refusal of route;
// verb is what the operator tried ("edit", "tick").
func trackedReadonlyMsg(route planDocWrite, verb string) string {
	if route.settling {
		return "the phase's work is finished, but its review and verification still hold the document — " + verb + " it once they end"
	}
	return "this phase is running on its branch and owns its document until the run ends — " + verb + " it afterwards"
}

// writeTrackedReadonly answers the plan-tracked-readonly refusal of route.
func writeTrackedReadonly(w http.ResponseWriter, route planDocWrite) {
	writeConflict(w, codePlanTrackedReadonly, trackedReadonlyMsg(route, "edit"))
}

// ─── the record routes ─────────────────────────────────────────────────────

// recordPlan resolves the specs/ plan of the request's task; it writes the
// 404 (the setting off, an unknown task, a plan not kept in specs/) and
// returns ok=false.
func (h *Handler) recordPlan(w http.ResponseWriter, r *http.Request) (specsPlan, string, bool) {
	if !planstate.BranchMode() {
		writeClientErr(w, http.StatusNotFound, "plan branch mode is off")
		return specsPlan{}, "", false
	}
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return specsPlan{}, "", false
	}
	p, ok, err := h.loadSpecsPlan(taskID)
	if err != nil {
		writeErr(w, err)
		return specsPlan{}, "", false
	}
	if !ok {
		writeClientErr(w, http.StatusNotFound, "not a plan kept in the project's specs/")
		return specsPlan{}, "", false
	}
	var planDir string
	_ = h.DB.QueryRow(`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`, taskID).Scan(&planDir)
	id := p.externalID
	if planDir != "" {
		id = filepath.Base(planDir)
	}
	return p, id, true
}

// GET /api/epics/{taskId}/plan-record → 200 {planRecord}: the files of the
// plan waiting for the default branch and the record PR. 404 with the setting
// off or for a plan not kept in specs/.
func (h *Handler) getPlanRecord(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.recordPlan(w, r)
	if !ok {
		return
	}
	st, err := planstate.ReadRecord(r.Context(), p.home, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"planRecord": planRecordFromStatus(st, nil)}, nil)
}

// POST /api/epics/{taskId}/plan-record/flush → 200 {planRecord} once the
// plan's edits are on the record branch and its PR is open; 422 {error, code:
// plan-record-flush-failed, planRecord} when they could not be sent; 404 as
// GET. requireLocalOrigin.
func (h *Handler) flushPlanRecord(w http.ResponseWriter, r *http.Request) {
	p, id, ok := h.recordPlan(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), planPRTimeout)
	defer cancel()
	st, err := planRecordFlusher(ctx, h.DB, p.home, id)
	publishPlanUpdated(p.taskID)
	if err != nil {
		code := http.StatusUnprocessableEntity
		if errors.Is(err, planstate.ErrNoOrigin) || errors.Is(err, planstate.ErrNoDefaultBranch) {
			code = http.StatusConflict
		}
		writeJSONStatus(w, code, map[string]any{
			"error": err.Error(), "code": codePlanRecordFlushFailed, "planRecord": planRecordFromStatus(st, err),
		})
		return
	}
	writeJSON(w, map[string]any{"planRecord": planRecordFromStatus(st, nil)}, nil)
}

// attachPlanRecord fills planRecord on a merged plan that has a record (an
// overlay or a record branch). The git reads it costs run only for such a
// plan.
func attachPlanRecord(ctx context.Context, home planhome.Home, id string, out *epicDTO) {
	if !planstate.HasRecord(home, id) {
		return
	}
	st, err := planstate.ReadRecord(ctx, home, id)
	if err != nil {
		log.Printf("warning: api: plan %s record unreadable: %v", id, err)
		return
	}
	if len(st.Pending) == 0 && st.State != "open" && st.State != "pushed" {
		return
	}
	out.PlanRecord = planRecordFromStatus(st, nil)
}
