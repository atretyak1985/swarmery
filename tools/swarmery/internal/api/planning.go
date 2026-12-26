package api

// Planning Mode endpoints (fusion phase 8): turn a rough idea into a structured
// plan. POST /api/projects/{id}/planning spawns a headless planner run (through
// internal/planning) in the project directory; GET returns its live status. The
// planner asks clarifying questions as reply TEXT (the phase-8 spike proved
// AskUserQuestion does NOT fire the permission hook under `claude -p`) which the
// Planning page surfaces from the ingested transcript; the user answers via the
// EXISTING session-resume chat (POST /api/sessions/{id}/message), and the run
// writes a plan into the private workspace that wsingest surfaces as a workspace
// task row to activate into board tasks.
//
// The service is attached once at daemon startup (AttachPlanning) — the same
// package-var idiom as dispatchSvc/approvalsSvc — so httptest handlers built with
// &Handler{DB: db} stay hermetic (planningSvc nil ⇒ endpoints 503, no spawn).
// Writes carry the D4 requireLocalOrigin hardening; the POST also 409s when a
// run is already active for the project.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/plancritic"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// planningSvc is attached once at daemon startup (nil ⇒ planning endpoints 503
// and the notify adapter is never wired).
var planningSvc *planning.Service

// planningBusStop tears down the wizard's ingest-bus subscription (set by
// AttachPlanning when both the service and the bus are attached).
var planningBusStop func()

// AttachPlanning wires the planning service into the api layer and gives it the
// api-owned session_updated emitter, keyed by project: on a planner-run edge the
// adapter resolves the in-flight session row (once ingest/the hook mints it) and
// republishes it over the FROZEN session_updated frame — no new WS type. The
// emitter closes over the SERVICE (never the planningSvc package var) so a
// run-goroutine Notify firing during a test's AttachPlanning(nil) teardown does
// not race the package-var write. Called from cmd/swarmery after the service is
// constructed. Left nil in unit tests so board/session writes never trigger a
// real headless spawn.
func AttachPlanning(s *planning.Service) {
	if planningBusStop != nil {
		planningBusStop()
		planningBusStop = nil
	}
	if s != nil {
		s.Notify = func(projectID int64) {
			// The planner session's numeric row is minted by ingest AFTER spawn,
			// so at the start edge there may be no row yet — then this is a no-op
			// and the page's reconcile poll (60s WS net + its own settle poll)
			// catches up. Reads the in-flight uuid from the service snapshot.
			if st := s.Snapshot(projectID); st.SessionID != nil {
				publishSessionUpdated(*st.SessionID)
			}
		}
		// The wizard's "process alive" seam: the raw-fallback parse and the
		// stale-generating reconcile must not fire while a `claude -r` resume
		// is mid-flight for the planner session (resume.go's map).
		s.ResumeInFlight = resumeInFlight
		if b := wsBus.Load(); b != nil {
			planningBusStop = watchPlanningTurns(s, b)
		}
	}
	planningSvc = s
}

// watchPlanningTurns subscribes the planning service to the ingest bus so new
// transcript turns advance the wizard (phase-2 ingest hook).
//
// Deliberately NOT the ws.go fan-out the phase doc sketched: buildWSMessage
// runs once per CONNECTED WebSocket client, so with zero dashboards open the
// wizard would never advance and with N dashboards every turn would be parsed
// N times. A dedicated subscription is the one consumer that runs exactly once
// regardless of clients. Only session_started/session_updated are consumed —
// every ingest batch that appends turns publishes exactly one such frame
// (ingest.Pipeline.tailOne), so the per-event event_appended frames carry no
// extra signal for the wizard and are skipped wholesale.
func watchPlanningTurns(s *planning.Service, bus *ingest.Bus) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			ch, unsub := bus.Subscribe(wsSubscriberBuffer)
			consumePlanningNotes(ctx, s, ch)
			unsub()
			// Channel closed as a laggard (buffer overflow) → resubscribe.
			// Missed frames self-heal: OnSessionTurns recomputes from the
			// LATEST turn only, and the snapshot's stale-generating reconcile
			// covers a lost exit edge.
		}
	}()
	return func() { cancel(); <-done }
}

// consumePlanningNotes drains one bus subscription until ctx cancels or the
// bus closes the channel (overflow). The id→uuid resolve is a PK point query
// and the service's own uuid lookup (UNIQUE index) rejects non-planner
// sessions — two microsecond SELECTs per session_updated frame. OnSessionTurns
// runs inline in this goroutine so per-session ordering is preserved.
func consumePlanningNotes(ctx context.Context, s *planning.Service, ch <-chan ingest.Notification) {
	for {
		select {
		case <-ctx.Done():
			return
		case n, ok := <-ch:
			if !ok {
				return
			}
			if n.Type != ingest.NoteSessionStarted && n.Type != ingest.NoteSessionUpdated {
				continue
			}
			var uuid string
			if err := s.DB.QueryRow(
				`SELECT session_uuid FROM sessions WHERE id = ?`, n.SessionID).Scan(&uuid); err != nil {
				continue // row vanished or not yet minted — nothing to parse
			}
			s.OnSessionTurns(uuid)
		}
	}
}

// GET /api/projects/{id}/planning — the extended wizard DTO for a project
// (phase 2): the legacy active/sessionUuid/sessionId/startedAt fields plus
// status, currentQuestion, runningPlan, rawReply, history, planDir. Field
// names are FROZEN (planning.WizardStatus — phase 3 mirrors them in TS).
// A project with no planning_sessions row gets the legacy idle shape
// (active:false, empty extended fields). 503 when the planning service is not
// attached (serve --no-ingest, or a test handler).
func (h *Handler) getPlanning(w http.ResponseWriter, r *http.Request) {
	if planningSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid project id")
		return
	}
	st, err := planningSvc.WizardSnapshot(id)
	if err != nil {
		writeJSON(w, st, err)
		return
	}
	writeJSON(w, wizardStatusDTO{WizardStatus: st, PlanPROffer: h.planPROffer(r.Context(), st)}, nil)
}

// wizardStatusDTO is the wizard's snapshot plus the plan PR offer of its third
// stop (plan_pr.go): true when SWARMERY_PLAN_BRANCH_MODE is on and the plan
// under review is a specs/ plan git does not ignore, still local, in a
// repository with an origin. Absent otherwise, so the stop shows no checkbox.
type wizardStatusDTO struct {
	planning.WizardStatus
	PlanPROffer bool `json:"planPrOffer,omitempty"`
}

// planPROffer reports whether the wizard's stop may offer to open the plan's
// PR: only at the third stage's review, for a specs/ plan that can be sent.
func (h *Handler) planPROffer(ctx context.Context, st planning.WizardStatus) bool {
	if !planstate.BranchMode() || st.Status != planning.StatusAwaitingReview ||
		st.Stage != string(planning.StagePhases) || st.PlanDir == nil {
		return false
	}
	home, id, ok := specsPlanOfDir(*st.PlanDir)
	if !ok || !planstate.HasOrigin(ctx, home) {
		return false
	}
	info, err := planstate.Resolve(ctx, home, id, planstate.Deps{DB: h.DB})
	return err == nil && !info.Ignored && info.State == planstate.Local
}

// specsPlanOfDir resolves a plan dir <repo>/specs/<id> to its plans home and
// id; ok=false for any other dir.
func specsPlanOfDir(dir string) (planhome.Home, string, bool) {
	dir = filepath.Clean(dir)
	id := filepath.Base(dir)
	if _, _, ok := planhome.ParseDirName(id); !ok || filepath.Base(filepath.Dir(dir)) != "specs" {
		return planhome.Home{}, "", false
	}
	home, err := planhome.Resolve(filepath.Dir(filepath.Dir(dir)))
	if err != nil || filepath.Clean(home.SpecsDir) != filepath.Dir(dir) {
		return planhome.Home{}, "", false
	}
	return home, id, true
}

// POST /api/projects/{id}/planning {idea, model?} → 202 {sessionUuid}.
// requireLocalOrigin. model is a planning.Models short name or full ID ("" or
// absent = the planner default). 400 invalid id / empty idea / unknown model;
// 404 unknown project; 409 a run is already active; 503 the service is not
// attached.
func (h *Handler) startPlanning(w http.ResponseWriter, r *http.Request) {
	if planningSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid project id")
		return
	}
	var body struct {
		Idea  string `json:"idea"`
		Model string `json:"model"`
		// Absent (or "") = the planner's own ladder. The dashboard sends NO key
		// for its "default" option rather than the word "default", because the
		// two are not the same request: claudeflags.NormalizeEffort folds
		// "default" to omission, and an omitted --effort is the CLI's xhigh.
		Effort string `json:"effort"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(body.Idea) > maxPlanningIdeaLen {
		writeClientErr(w, http.StatusRequestEntityTooLarge, "idea too long")
		return
	}
	if strings.TrimSpace(body.Idea) == "" {
		writeClientErr(w, http.StatusBadRequest, "idea is required")
		return
	}

	uuid, err := planningSvc.Start(id, body.Idea, body.Model, body.Effort)
	switch {
	case errors.Is(err, planning.ErrUnknownModel), errors.Is(err, planning.ErrUnknownEffort):
		writeClientErr(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, planning.ErrProjectNotFound):
		writeClientErr(w, http.StatusNotFound, "project not found")
		return
	case errors.Is(err, planning.ErrNoPath):
		writeClientErr(w, http.StatusConflict, "project has no known path to plan in")
		return
	case errors.Is(err, planning.ErrNoPlansHome):
		// A new plan goes into the project's specs/: nowhere to put it is a
		// refusal the operator fixes with plansRepo, named in the message.
		writeConflict(w, codePlansHomeMissing, err.Error())
		return
	case errors.Is(err, planning.ErrActive):
		writeJSONStatus(w, http.StatusConflict, map[string]any{
			"error":       "a planning run is already active for this project",
			"sessionUuid": planningSvc.Snapshot(id).SessionUUID,
		})
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]string{"sessionUuid": uuid})
}

// POST /api/projects/{id}/planning/cancel — abort the in-flight planner run.
// requireLocalOrigin. 409 when nothing is in flight; 503 when not attached.
func (h *Handler) cancelPlanning(w http.ResponseWriter, r *http.Request) {
	if planningSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid project id")
		return
	}
	if !planningSvc.Cancel(id) {
		writeClientErr(w, http.StatusConflict, "no planning run is active for this project")
		return
	}
	cancelCritiqueOfProject(h.DB, id)
	writeJSONStatus(w, http.StatusAccepted, map[string]any{"status": "cancelling", "projectId": id})
}

// maxPlanningIdeaLen bounds the idea payload in BYTES. The bound is technical,
// not editorial: the idea travels inside the planner prompt, and the prompt is
// ONE argv element of the spawned `claude -p` (see internal/runcore). Linux
// caps a single argument at 128 KiB (MAX_ARG_STRLEN); macOS caps the whole argv
// at 1 MiB. 100k leaves the prompt template and the rest of the argv room under
// the stricter of the two, so a whole spec document pastes in, while a payload
// that would make the spawn fail with E2BIG is refused up front instead.
const maxPlanningIdeaLen = 100_000

// maxRefineLen bounds refinement instructions (free-form prose, not a spec).
const maxRefineLen = 4000

// writeWizardErr maps the planning sentinels onto HTTP statuses. Returns true
// when it wrote a response (the handler must return).
func writeWizardErr(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, planning.ErrNoSession):
		writeClientErr(w, http.StatusNotFound, "no planning session for this project")
	case errors.Is(err, planning.ErrNotAwaiting):
		writeClientErr(w, http.StatusConflict, "planning session is not awaiting an answer")
	case errors.Is(err, planning.ErrWrongQuestion):
		writeClientErr(w, http.StatusConflict, "answer does not match the current question")
	case errors.Is(err, planning.ErrEmptyAnswer):
		writeClientErr(w, http.StatusBadRequest, "raw-fallback answer requires non-empty otherText")
	case errors.Is(err, planning.ErrNotInReview):
		writeClientErr(w, http.StatusConflict, "planning session is not awaiting a stage review")
	case errors.Is(err, planning.ErrEmptyRemark):
		writeClientErr(w, http.StatusBadRequest, "remark is required")
	default:
		writeErr(w, err)
	}
	return true
}

// spawnWizardResume is the shared back half of answer/refine/proceed: the
// service already moved the wizard to generating/proceeding and produced the
// resume text — resolve the ingested sessions row and hand it to startResume
// (the SAME single-flight map as the composer, so a wizard reply and a manual
// message can never interleave one transcript). EVERY failure path rolls the
// status back to awaiting_answer so the operator's action stays retryable —
// keyed by the wizard's session uuid, so a stale resume's late failure can
// never roll back a NEWER wizard the operator started meanwhile.
// wizardResumeOrigin is the derived resume origin with the wizard's own pins
// laid over it.
//
// The wizard's pinned MODEL rides along on every turn: the first spawn passed
// --model, and a resume without it would silently switch the interview to the
// account default mid-way. svc.Model is authoritative over what
// lookupResumeOrigin would read off the sessions row — the wizard's pin is what
// the interview AGREED to run as, while the sessions row only reports what the
// last turn happened to use — so it is set explicitly rather than derived.
//
// The wizard's DEPTH is pinned the same way and for the same reason. It is not a
// duplicate of the effort lookupResumeOrigin already filled: that one is the
// resume site's generic default (ResumeEffort), which knows nothing about this
// interview. svc.Effort is the depth the wizard was STARTED at, so it outranks
// it — and it is never "", so this can only ever replace one pinned value with a
// better-informed one, never fall back to omitting the flag (which would hand
// the turn the CLI's xhigh, the most expensive setting there is).
//
// Split out of spawnWizardResume so the pin ladder is assertable without
// spawning a process: what a resume WOULD carry is the whole claim.
func wizardResumeOrigin(db *sql.DB, svc *planning.Service, uuid string) resumeOrigin {
	o := lookupResumeOrigin(db, uuid)
	o.Model = svc.Model(uuid)
	o.Effort = svc.Effort(uuid)
	// The PROCEED turn writes the plan (or stages the revision): it gets the
	// first turn's least-privilege shape, Edit rule included.
	return withPlannerWritable(o, svc.WritableDirs(uuid))
}

func (h *Handler) spawnWizardResume(w http.ResponseWriter, svc *planning.Service, uuid, text, okStatus string) {
	var (
		sid     int64
		cwd     sql.NullString
		account sql.NullString
	)
	err := h.DB.QueryRow(`SELECT id, cwd, account FROM sessions WHERE session_uuid = ?`, uuid).Scan(&sid, &cwd, &account)
	if errors.Is(err, sql.ErrNoRows) {
		const msg = "planner session not ingested yet — retry in a moment"
		svc.RevertToAwaiting(uuid, msg)
		writeClientErr(w, http.StatusConflict, msg)
		return
	}
	if err != nil {
		svc.RevertToAwaiting(uuid, "could not read the planner session row: "+err.Error())
		writeErr(w, err)
		return
	}
	if strings.TrimSpace(cwd.String) == "" {
		const msg = "planner session has no known working directory to resume in"
		svc.RevertToAwaiting(uuid, msg)
		writeClientErr(w, http.StatusConflict, msg)
		return
	}
	wizardOrigin := wizardResumeOrigin(h.DB, svc, uuid)
	started, err := startResume(sid, uuid, cwd.String, account.String, text, wizardOrigin, func(runErr error) {
		// Runs after process exit, BEFORE the resume slot release. A failed or
		// timed-out resume rolls back so the wizard is answerable again, WITH the
		// process error as the reason — this is the one rollback the operator
		// cannot otherwise see: the POST already answered 202, so a bare revert
		// looks exactly like the planner asking the same question again.
		// On success nothing to do here: the post-release session_updated frame
		// reaches watchPlanningTurns, which re-parses with the slot free (the
		// path that also settles a raw-fallback reply ingested mid-run).
		if runErr != nil {
			svc.RevertToAwaiting(uuid, "the planner run failed ("+runErr.Error()+") — your reply was not delivered, retry it")
		}
	})
	if errors.Is(err, errResumeCwdGone) {
		msg := "the planner session's working directory (" + cwd.String + ") no longer exists — start a new planning session"
		svc.RevertToAwaiting(uuid, msg)
		writeClientErr(w, http.StatusConflict, msg)
		return
	}
	if err != nil {
		const msg = "claude executable not found (set SWARMERY_CLAUDE_BIN)"
		svc.RevertToAwaiting(uuid, msg)
		writeClientErr(w, http.StatusServiceUnavailable, msg)
		return
	}
	if !started {
		const msg = "a resume is already running for this session"
		svc.RevertToAwaiting(uuid, msg)
		writeClientErr(w, http.StatusConflict, msg)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]string{"status": okStatus})
}

// wizardProject parses the {id} path value shared by the wizard POSTs.
func wizardProject(w http.ResponseWriter, r *http.Request) (int64, *planning.Service, bool) {
	svc := planningSvc
	if svc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return 0, nil, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid project id")
		return 0, nil, false
	}
	return id, svc, true
}

// POST /api/projects/{id}/planning/answer {questionId, selectedOptionIds,
// otherText?} → 202 {status:"generating"}. requireLocalOrigin. 400 bad body /
// nothing selected; 404 no wizard; 409 not awaiting, wrong question, session
// not yet ingested, or a resume already in flight.
func (h *Handler) answerPlanning(w http.ResponseWriter, r *http.Request) {
	id, svc, ok := wizardProject(w, r)
	if !ok {
		return
	}
	var body struct {
		QuestionID        string   `json:"questionId"`
		SelectedOptionIDs []string `json:"selectedOptionIds"`
		OtherText         string   `json:"otherText"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	body.OtherText = strings.TrimSpace(body.OtherText)
	if len(body.SelectedOptionIDs) == 0 && body.OtherText == "" {
		writeClientErr(w, http.StatusBadRequest, "select at least one option or provide otherText")
		return
	}
	text, uuid, err := svc.Answer(id, body.QuestionID, body.SelectedOptionIDs, body.OtherText)
	if writeWizardErr(w, err) {
		return
	}
	h.spawnWizardResume(w, svc, uuid, text, "generating")
}

// POST /api/projects/{id}/planning/refine {instructions} → 202
// {status:"generating"}. requireLocalOrigin. Same error matrix as answer.
func (h *Handler) refinePlanning(w http.ResponseWriter, r *http.Request) {
	id, svc, ok := wizardProject(w, r)
	if !ok {
		return
	}
	var body struct {
		Instructions string `json:"instructions"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	body.Instructions = strings.TrimSpace(body.Instructions)
	if body.Instructions == "" {
		writeClientErr(w, http.StatusBadRequest, "instructions are required")
		return
	}
	if len(body.Instructions) > maxRefineLen {
		writeClientErr(w, http.StatusBadRequest, "instructions too long (max 4000 chars)")
		return
	}
	text, uuid, err := svc.Refine(id, body.Instructions)
	if writeWizardErr(w, err) {
		return
	}
	h.spawnWizardResume(w, svc, uuid, text, "generating")
}

// POST /api/projects/{id}/planning/proceed (no body) → 202
// {status:"proceeding"}: end the interview, trigger PHASE B plan writing.
// requireLocalOrigin. 404/409 as answer.
func (h *Handler) proceedPlanning(w http.ResponseWriter, r *http.Request) {
	id, svc, ok := wizardProject(w, r)
	if !ok {
		return
	}
	text, uuid, err := svc.Proceed(id)
	if writeWizardErr(w, err) {
		return
	}
	h.spawnWizardResume(w, svc, uuid, text, "proceeding")
}

// POST /api/projects/{id}/planning/stage/approve (no body) → 202
// {status:"proceeding"} when the next stage starts (spec→plan→phases), 200
// {status:"done"} when the approved stage was the last one (no planner turn).
// requireLocalOrigin. 404 no wizard; 409 not awaiting_review, or the resume
// cannot start (same matrix as proceed).
//
// An optional body {"openPr": bool}: with SWARMERY_PLAN_BRANCH_MODE on and the
// last stage approved, true sends the approved specs/ plan for review
// (planPROpener) once the wizard is done. The answer then carries planPr — its
// state, branch and PR, or the error. A failed PR does not undo the approval:
// the wizard stays done, the plan local, and POST /api/epics/{taskId}/plan-pr
// retries. With the setting off the flag is ignored.
func (h *Handler) approvePlanningStage(w http.ResponseWriter, r *http.Request) {
	id, svc, ok := wizardProject(w, r)
	if !ok {
		return
	}
	var body struct {
		OpenPR bool `json:"openPr"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	a, err := svc.ApproveStageWith(id)
	if writeWizardErr(w, err) {
		return
	}
	// The critique was about the text the operator just decided on (AD-6).
	cancelCritiqueOf(h.DB, a.SessionUUID)
	if a.Done {
		out := map[string]any{"status": planning.StatusDone}
		if body.OpenPR && planstate.BranchMode() {
			if home, planID, ok := specsPlanOfDir(a.PlanDir); ok {
				info, err := h.openPlanPR(r.Context(), home, planID, h.taskOfPlanDir(a.PlanDir))
				if err != nil {
					log.Printf("planning: wizard uuid=%s: the plan PR of %s failed: %v", a.SessionUUID, planID, err)
				}
				out["planPr"] = planPRFromInfo(info, err)
			}
		}
		writeJSON(w, out, nil)
		return
	}
	h.spawnWizardResume(w, svc, a.SessionUUID, a.Text, planning.StatusProceeding)
}

// taskOfPlanDir is the indexed task whose plan dir is dir (0 when the scanner
// has not filed it yet).
func (h *Handler) taskOfPlanDir(dir string) int64 {
	var id int64
	_ = h.DB.QueryRow(`SELECT task_id FROM task_artifacts WHERE kind = 'plan' AND path = ? ORDER BY task_id DESC LIMIT 1`,
		filepath.Clean(dir)).Scan(&id)
	return id
}

// POST /api/projects/{id}/planning/stage/return {remark, critiquePoints?} → 202
// {status:"proceeding"}: the same stage runs again around the remark.
// critiquePoints are 1-based numbers of the newest critique's points; the
// server appends their text after the remark (AD-7) and, once the return
// succeeded, records them as taken (AD-9). requireLocalOrigin. 400 bad body,
// neither a remark nor a point, a too long remark, an unknown or repeated
// point, a point about a spec-stage file, or points outside the plan stage;
// 404 no wizard; 409 not awaiting_review (same matrix as proceed).
func (h *Handler) returnPlanningStage(w http.ResponseWriter, r *http.Request) {
	id, svc, ok := wizardProject(w, r)
	if !ok {
		return
	}
	var body struct {
		Remark         string `json:"remark"`
		CritiquePoints []int  `json:"critiquePoints"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	body.Remark = strings.TrimSpace(body.Remark)
	if body.Remark == "" && len(body.CritiquePoints) == 0 {
		writeClientErr(w, http.StatusBadRequest, "remark is required")
		return
	}
	if len(body.Remark) > maxRefineLen {
		writeClientErr(w, http.StatusBadRequest, "remark too long (max 4000 chars)")
		return
	}
	remark, critiqueID := body.Remark, int64(0)
	if len(body.CritiquePoints) > 0 {
		points, cid, status, msg := chosenCritique(h.DB, id, body.CritiquePoints)
		if status != 0 {
			writeClientErr(w, status, msg)
			return
		}
		remark, critiqueID = composeReturnRemark(body.Remark, body.CritiquePoints, points), cid
	}
	text, uuid, err := svc.ReturnStage(id, remark)
	if writeWizardErr(w, err) {
		return
	}
	cancelCritiqueOf(h.DB, uuid)
	if critiqueID != 0 {
		if err := plancritic.MarkTaken(h.DB, critiqueID, body.CritiquePoints); err != nil {
			log.Printf("warning: planning: wizard uuid=%s: record taken critique points: %v", uuid, err)
		}
	}
	h.spawnWizardResume(w, svc, uuid, text, planning.StatusProceeding)
}

// PATCH /api/planning/sessions/{id}/turns/{seq}/cost {cost, reason?} → 200
// {question}. requireLocalOrigin. Flips one interview question's cost-to-change
// (cheap | expensive) — answered or not, before or after PROCEED; after PROCEED
// the recorded D-n row and its README line follow. 400 bad ids / body / cost;
// 404 no such turn; 503 not attached.
func (h *Handler) patchPlanningTurnCost(w http.ResponseWriter, r *http.Request) {
	svc := planningSvc
	if svc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	sessionID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid planning session id")
		return
	}
	seq, err := strconv.Atoi(r.PathValue("seq"))
	if err != nil || seq <= 0 {
		writeClientErr(w, http.StatusBadRequest, "invalid turn seq")
		return
	}
	var body struct {
		Cost   string `json:"cost"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	q, err := svc.SetTurnCost(sessionID, seq, body.Cost, body.Reason)
	switch {
	case errors.Is(err, planning.ErrBadCost):
		writeClientErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, planning.ErrTurnNotFound):
		writeClientErr(w, http.StatusNotFound, err.Error())
	case err != nil:
		writeErr(w, err)
	default:
		writeJSON(w, map[string]any{"question": q}, nil)
	}
}

// epicDecisionsResponse is GET /api/epics/{taskId}/decisions. ProjectID lets the
// client link a decision to its planning session's page.
type epicDecisionsResponse struct {
	ProjectID int64            `json:"projectId"`
	Decisions []store.Decision `json:"decisions"`
}

// GET /api/epics/{taskId}/decisions → 200 {projectId, decisions:[…]} in D-n
// order (empty for a plan written before decision ids). 404 unknown task.
func (h *Handler) getEpicDecisions(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	var projectID int64
	err := h.DB.QueryRow(`SELECT project_id FROM tasks WHERE id = ? AND source = 'workspace'`, taskID).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		writeClientErr(w, http.StatusNotFound, "workspace task not found")
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	ds, err := store.ListTaskDecisions(h.DB, taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, epicDecisionsResponse{ProjectID: projectID, Decisions: ds}, nil)
}
