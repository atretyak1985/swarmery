package api

// Phase-run endpoints (interactive planning v2 phase 5): execute a plan phase
// directly from its phase doc — a headless claude run in an isolated worktree
// via internal/phaserun, state on epic_phases (run_state & co, migrations 0034 +
// 0041 run_checkboxes_before/run_ended_at + 0042 run_checkboxes_after).
// No `tasks` row and no board involvement; checkbox progress keeps flowing
// through wsingest as the executor edits the docs.
//
//	POST   /api/epics/{taskId}/phases/{phaseId}/run        → 202 {status, sessionUuid}
//	POST   /api/epics/{taskId}/phases/{phaseId}/run/cancel → 202 {status}
//	GET    /api/epics/{taskId}/phases/{phaseId}/diagnosis  → 200 phasediag.Diagnosis
//	DELETE /api/epics/{taskId}/phases/{phaseId}/branch     → 200 {deleted, branch}
//	DELETE /api/epics/{taskId}/orphan-branch?branch=…      → 200 {deleted, branch}
//
// The service is attached once at daemon startup (AttachPhaseRun) — the same
// package-var idiom as AttachPlanning/AttachDispatch — so httptest handlers
// built with &Handler{DB: db} stay hermetic (nil ⇒ endpoints 503, no spawn).
// Its Notify is wired to publishPlanUpdated, the SAME plan_updated frame
// wsingest's NotifyPlan uses, so the Plans page refetches on run edges.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// phaserunSvc is attached once at daemon startup (nil ⇒ phase-run endpoints
// 503 and no notify wiring).
var phaserunSvc *phaserun.Service

// phasediagGit is the git boundary for on-demand phase diagnosis, attached once at
// daemon startup (nil ⇒ the endpoint still answers, with branch-derived blockers
// omitted — phasediag.Diagnose degrades by contract). Same package-var idiom as
// phaserunSvc, so httptest handlers built with &Handler{DB: db} stay hermetic.
var phasediagGit worktree.Git

// phasediagOwn is the ownership seam that lets a diagnosis tell a leftover run
// branch apart from a run whose own worktree is still checked out on it. nil ⇒
// "cannot tell", and phasediag reports the blocking reading (branch-dirty), which
// is the safe direction. Same package-var idiom as phasediagGit.
var phasediagOwn phasediag.OwnCheckout

// phasediagStale is the seam that splits worktree-stale off own-worktree: the
// attached phase-run service's read-only StaleWorktree, so the diagnosis and the
// 409 describe a leftover worktree from the same code. nil when no service is
// attached — the diagnosis then keeps own-worktree.
func phasediagStale() phasediag.StaleCheck {
	if phaserunSvc == nil {
		return nil
	}
	return staleSeam{phaserunSvc}
}

// staleSeam adapts *phaserun.Service to phasediag.StaleCheck. A lookup that fails
// is "cannot tell", which keeps own-worktree: a diagnosis never fails on it.
type staleSeam struct{ svc *phaserun.Service }

func (s staleSeam) StaleWorktreeOf(phaseID int64) *phasediag.StaleWorktree {
	e, err := s.svc.StaleWorktree(phaseID)
	if err != nil || e == nil {
		return nil
	}
	return &phasediag.StaleWorktree{
		Path: e.Path, Branch: e.Branch, StackedOn: e.StackedOn, ForkPoint: e.ForkPoint,
		MissingTip: e.MissingTip, CommitsAhead: e.CommitsAhead, DirtyFiles: e.DirtyFiles,
	}
}

// AttachPhaseDiag wires the boundaries used by the diagnosis endpoint: the git
// seam every branch-derived blocker reads through, and the ownership probe that
// splits own-worktree from branch-dirty. Both may be nil; the endpoint degrades
// rather than guessing.
func AttachPhaseDiag(g worktree.Git, own phasediag.OwnCheckout) {
	phasediagGit = g
	phasediagOwn = own
}

// AttachPhaseRun wires the phase-run service into the api layer and gives it
// the api-owned plan_updated emitter (keyed by workspace task id — the same
// frame wsingest publishes on checkbox rescans, so an open Plans page
// refetches on run edges with no new WS type). Called from cmd/swarmery after
// the service is constructed; left nil in unit tests so board/doc writes never
// trigger a real headless spawn.
func AttachPhaseRun(s *phaserun.Service) {
	if s != nil {
		s.Notify = publishPlanUpdated
	}
	phaserunSvc = s
}

// parsePhaseRunParams parses {taskId} + {phaseId} and verifies the phase
// belongs to that workspace task (a mismatched pair is a 404 — the route
// addresses a phase THROUGH its epic). Writes the error response itself.
func (h *Handler) parsePhaseRunParams(w http.ResponseWriter, r *http.Request) (phaseID int64, ok bool) {
	taskID, err := strconv.ParseInt(r.PathValue("taskId"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid task id")
		return 0, false
	}
	phaseID, err = strconv.ParseInt(r.PathValue("phaseId"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid phase id")
		return 0, false
	}
	var wsTaskID int64
	qerr := h.DB.QueryRow(
		`SELECT workspace_task_id FROM epic_phases WHERE id = ?`, phaseID).Scan(&wsTaskID)
	if errors.Is(qerr, sql.ErrNoRows) || (qerr == nil && wsTaskID != taskID) {
		writeClientErr(w, http.StatusNotFound, "phase not found")
		return 0, false
	}
	if qerr != nil {
		writeErr(w, qerr)
		return 0, false
	}
	return phaseID, true
}

// runPhase — POST /api/epics/{taskId}/phases/{phaseId}/run [{model?, effort?, force?}].
// requireLocalOrigin. 202 {status:"running", sessionUuid}; 400 unknown REQUEST
// model; 404 unknown phase; 409 already running / unmet deps (body names them) /
// dependencies on unmerged, diverged run branches (`deps-unmerged`, body names the
// branches) / a blocked phase nothing has changed for (`blocked-unchanged`, body
// carries the reason and when it lapses) / unreadable doc / an unknown
// `**Model:**` in the phase doc (body names the doc) / pathless project / any
// branch sentinel; 503 not attached.
// EVERY 409 carries a `code` (see runconflict.go) alongside its pre-existing
// fields, so the client discriminates on one stable value instead of sniffing
// which fields happen to be present.
//
// The body is OPTIONAL: `model` is a planning.Models short name or full ID that
// outranks BOTH the phase doc's `**Model:**` header and SWARMERY_PHASERUN_MODEL
// for this run, and an absent or empty body (every caller before this endpoint
// grew one) runs exactly as it always did — falling through the doc's declaration
// to the env knob (phaserun.resolveModel owns the four-rung ladder).
//
// `force` (default false) is the operator's "run it anyway" for ONE refusal: the
// `blocked-unchanged` 409. It overrides nothing else — a forced run still answers
// to every other gate above.
func (h *Handler) runPhase(w http.ResponseWriter, r *http.Request) {
	if phaserunSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached")
		return
	}
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	// An optional body, mirroring startPlanning's shape. io.EOF is what the decoder
	// reports for the no-body POST the run button has always sent, so it is not an
	// error here — only malformed JSON is.
	var body struct {
		Model  string `json:"model"`
		Effort string `json:"effort"`
		Force  bool   `json:"force"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if h.refusePhasePlanUnmerged(w, r.Context(), phaseID) {
		return
	}
	startPhaseRun(w, phaseID, phaserun.StartOptions{
		Model:  body.Model,
		Effort: body.Effort,
		Force:  body.Force,
	})
}

// startPhaseRun is THE phase-run start once the phase is resolved: the attached
// service's StartWith, its refusal mapped by writePhaseStartRefusal, and the 202
// {status, sessionUuid}. runPhase and the link's POST /api/link/plan/run both
// end here, so the terminal and the Plans page get the same answer for the same
// phase. The caller has already checked phaserunSvc is attached.
func startPhaseRun(w http.ResponseWriter, phaseID int64, opts phaserun.StartOptions) {
	uuid, err := phaserunSvc.StartWith(phaseID, opts)
	if err != nil {
		writePhaseStartRefusal(w, err)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]string{
		"status":      "running",
		"sessionUuid": uuid,
	})
}

// Codes a refusal carries when writePhaseStartRefusal's answer names none of its
// own (a 400/404 {error} or a 500): the HTTP status class, so a caller that only
// reads {code, message} still tells a bad request from a daemon failure.
const (
	codeStartBadRequest = "bad-request"
	codeStartNotFound   = "not-found"
	codeStartFailed     = "start-failed"
)

// phaseStartRefusal is writePhaseStartRefusal reduced to {code, message} for a
// surface that reports a refused start inside its own answer instead of as the
// HTTP response (answerPhaseDecision's rerun). It renders through the very same
// mapping into a buffer, so the two can never drift apart: code is the body's
// `code` (or the status class when the arm wrote none), message its sentence —
// `message` where the body has one (low_quota, account-breaker put the code in
// `error`), else `error`.
func phaseStartRefusal(err error) (code, message string) {
	rec := &jsonCapture{header: http.Header{}}
	writePhaseStartRefusal(rec, err)
	var body struct {
		Code    string `json:"code"`
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.body.Bytes(), &body)
	code, message = body.Code, body.Message
	if message == "" {
		message = body.Error
	}
	if message == "" {
		message = err.Error()
	}
	if code == "" {
		switch {
		case rec.status == http.StatusNotFound:
			code = codeStartNotFound
		case rec.status >= 400 && rec.status < 500:
			code = codeStartBadRequest
		default:
			code = codeStartFailed
		}
	}
	return code, message
}

// writePhaseStartRefusal renders a non-nil phaserun.StartWith error — the ONE
// mapping of a refused phase start onto its HTTP answer, shared by every surface
// that starts a phase run (runPhase, and landPhase's action "return") so the two
// can never drift apart. Anything it does not name is a 500.
func writePhaseStartRefusal(w http.ResponseWriter, err error) {
	var depsErr *phaserun.DepsUnmetError
	var unmergedErr *phaserun.DepsUnmergedError
	var blockedErr *phaserun.BlockedUnchangedError
	var dirtyErr *phaserun.BranchDirtyError
	var noSlot *runcore.NoSlotError
	var staleErr *phaserun.StaleWorktreeError
	var docModelErr *phaserun.DocModelError
	var docEffortErr *phaserun.DocEffortError
	var docResourcesErr *phaserun.DocResourcesError
	var manualOnlyErr *phaserun.ManualOnlyError
	var operatorOnlyErr *phaserun.OperatorOnlyError
	var earliestErr *phaserun.NotYetEarliestError
	var decisionErr *phaserun.DecisionUndecidedError
	// Start wraps the reclaim/acquire failures (fmt.Errorf("reclaim run branch:
	// %w", …)), so errors.Is still matches through the wrap. Resolved BEFORE the
	// switch and placed above the generic arm — an arm below `default` is
	// unreachable, which no body assertion would ever reveal.
	wtCode, wtMsg, isWtConflict := worktreeConflict(err)
	switch {
	// Rung 2 of the model ladder, and it MUST stay above the ErrUnknownModel arm
	// below: *DocModelError wraps that sentinel (so errors.Is keeps working for
	// anyone who only cares that the model was unknown), which means the 400 arm
	// would otherwise swallow it and answer with a message naming the closed set
	// instead of the DOCUMENT the author has to edit. Arm order is the whole
	// discrimination here — see worktreeConflict's note on unreachable arms.
	case errors.As(err, &docModelErr):
		writeConflictFields(w, codeDocModelUnknown, docModelErr.Error(), map[string]any{
			"doc":      docModelErr.Doc,
			"declared": docModelErr.Declared,
		})
	// The only 400 on this path, and the only REQUEST-model arm: the request named a
	// model outside planning.Models. Nothing was started — Start resolves before it
	// acquires or stamps anything.
	// The effort twin of the arm above, and placed beside it for the same reason:
	// a bad value in a DOCUMENT names the document, a bad value on the REQUEST
	// names the closed set. *DocEffortError wraps nothing, so arm order between
	// these two is free — they are kept adjacent for readability only.
	case errors.As(err, &docEffortErr):
		writeConflictFields(w, codeDocEffortUnknown, docEffortErr.Error(), map[string]any{
			"doc":      docEffortErr.Doc,
			"declared": docEffortErr.Declared,
		})
	// The `**Resources:**` twin: an unparseable row (field "") or a value outside
	// the daemon's bounds. Never clamped — the author edits the line.
	case errors.As(err, &docResourcesErr):
		writeConflictFields(w, codeDocResourcesInvalid, docResourcesErr.Error(), map[string]any{
			"doc":      docResourcesErr.Doc,
			"declared": docResourcesErr.Declared,
			"field":    docResourcesErr.Field,
			"value":    docResourcesErr.Value,
			"min":      docResourcesErr.Min,
			"max":      docResourcesErr.Max,
		})
	// The phase doc's own gates (phase-run outcomes plan, phase 3): a date that
	// has not come, and criteria only a human can close. Nothing was started.
	case errors.As(err, &earliestErr):
		writeConflictFields(w, codeNotYetEarliest, earliestErr.Error(), map[string]any{
			"earliest": earliestErr.Earliest,
			"hint":     hintNotYetEarliest,
		})
	// The decision hold (migration 0122): read-only like the doc gates above and,
	// like them, not lifted by force — the fix is to take the decision.
	// "holds" names each holding decision with its planning-turn link (the
	// "decide now" target; verify-not-trust phase 10).
	case errors.As(err, &decisionErr):
		holds := decisionErr.Refs
		if holds == nil {
			holds = []phasegate.HoldRef{}
		}
		writeConflictFields(w, codeDecisionUndecided, decisionErr.Error(), map[string]any{
			"decisions": decisionErr.Decisions,
			"detail":    decisionErr.Detail,
			"holds":     holds,
			"hint":      hintDecisionUndecided,
		})
	case errors.As(err, &operatorOnlyErr):
		writeConflictFields(w, codeOperatorCriteriaOnly, operatorOnlyErr.Error(), map[string]any{
			"criteria": operatorOnlyErr.Criteria,
			"hint":     hintOperatorOnly,
		})
	case errors.As(err, &manualOnlyErr):
		writeConflictFields(w, codeManualOnly, manualOnlyErr.Error(), map[string]any{
			"manualOpen": manualOnlyErr.ManualOpen,
			"hint":       hintManualOnly,
		})
	case errors.Is(err, planning.ErrUnknownEffort):
		writeClientErr(w, http.StatusBadRequest,
			"unknown effort: choose one of "+strings.Join(claudeflags.ValidEfforts(), ", "))
	case errors.Is(err, planning.ErrUnknownModel):
		writeClientErr(w, http.StatusBadRequest, "unknown model: choose one of opus, sonnet, fable")
	case errors.Is(err, phaserun.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case errors.Is(err, phaserun.ErrRunning):
		writeConflict(w, codeAlreadyRunning, "a run is already active for this phase")
	// The mirror of runPlan's phase-running arm: a whole-plan run is driving these
	// same docs from its own worktree, so a phase run started now would fight it.
	case errors.Is(err, phaserun.ErrPlanRunning):
		writeConflict(w, codePlanRunning,
			"a plan run is active for this plan — cancel it before running one phase")
	// The daemon-wide run budget is full. Purely transient and nothing was stamped,
	// so the body names the holders instead of blaming the phase.
	case errors.As(err, &noSlot):
		writeNoRunSlot(w, noSlot)
	// The run's account is below the quota floor. Transient like a full pool and
	// nothing was stamped — 429 with the reset time, not a 409.
	case errors.Is(err, runcore.ErrLowQuota):
		writeLowQuota(w, err)
	// The run's account cannot run (its circuit breaker is open). Nothing was
	// stamped; the body names the account, why, and when a quota opening resets.
	case errors.Is(err, runcore.ErrAccountBreaker):
		writeAccountBreaker(w, err)
	case errors.As(err, &depsErr):
		writeConflictFields(w, codeDepsUnmet, depsErr.Error(), map[string]any{
			"unmetDeps": depsErr.Unmet,
		})
	// The dependencies ARE complete — their work is on run branches that diverged
	// and were never merged, so no single commit holds all of it. Not deps-unmet:
	// nothing is unfinished, and the fix is a merge, so the body names the branches
	// and what they were measured against. Nothing was acquired or stamped.
	case errors.As(err, &unmergedErr):
		writeDepsUnmerged(w, unmergedErr.Error(), unmergedErr.Branches, unmergedErr.Base)
	// The last run ended blocked and nothing a re-run would see has changed. The
	// body says why it blocked, since when, and when the refusal lapses; the same
	// request with {"force": true} runs it anyway.
	case errors.As(err, &blockedErr):
		writeBlockedUnchanged(w, blockedErr.Error(), blockedErr.Reason, blockedErr.Since, blockedErr.RetryAfter)
	// Base resolution picked a dependency branch to start on, and the run could not
	// be given a worktree that contains it: a leftover worktree of this phase
	// predates the dependency's tip (or the manager cannot stack at all). Start
	// wraps the acquire failure, so errors.Is matches through the wrap; the message
	// names the worktree to finish or remove. Must stay above `case err != nil`.
	// A leftover worktree of the phase lacks the commit the run was to start on:
	// the same refusal, with the leftover's facts as data for the client to act on.
	// The other ErrCannotStack source (a manager that cannot stack) keeps the plain
	// body.
	case errors.As(err, &staleErr):
		writeStackRefusalFields(w, codeCannotStack, err.Error(), map[string]any{"worktree": staleErr})
	case errors.Is(err, phaserun.ErrCannotStack):
		writeStackRefusal(w, codeCannotStack, err.Error())
	// The commit the run was resolved to start on stopped resolving before the
	// worktree was cut. A retry resolves afresh.
	case errors.Is(err, worktree.ErrStartRefUnresolved):
		writeStackRefusal(w, codeStartRefUnresolved,
			"the dependency commit this run was to start from no longer resolves in the repository "+
				"(its branch was deleted or rewritten a moment ago) — run the phase again")
	// A branch-mode run (plan branch mode, a merged plan) whose worktree holds no
	// copy of the phase doc: the commit it starts from predates the plan.
	case errors.Is(err, phaserun.ErrPlanUnmerged):
		writeConflictFields(w, codePlanUnmerged, err.Error(), map[string]any{"planState": "merged"})
	// A branch-mode run whose document has an edit the default branch does not
	// have yet (plan_record.go): merging the plan's record PR is the fix.
	case errors.Is(err, planstate.ErrRecordUnmerged):
		fields := map[string]any{"planState": "merged"}
		var rec *planstate.RecordUnmergedError
		if errors.As(err, &rec) {
			fields["doc"] = rec.RelPath
			if rec.Branch != "" {
				fields["branch"] = rec.Branch
			}
			if rec.PRURL != "" {
				fields["prUrl"] = rec.PRURL
			}
			if rec.PRNumber > 0 {
				fields["prNumber"] = rec.PRNumber
			}
		}
		writeConflictFields(w, codePlanRecordUnmerged, err.Error(), fields)
	case errors.Is(err, phaserun.ErrNoDoc):
		writeConflict(w, codeDocUnreadable, "phase doc is unreadable")
	case errors.Is(err, phaserun.ErrNoPath):
		writeConflict(w, codeNoProjectPath, "project has no known path to run in")
	// The project asks for sandboxed runs in a way that cannot be read: the message
	// names the file and the entry.
	case errors.Is(err, phaserun.ErrSandboxInvalid):
		writeConflict(w, codeSandboxInvalid, err.Error())
	// The project path is not a checkout and the phase's declared repo did not
	// resolve to one. The wrapped repopath message lists every candidate that was
	// tried, so it is forwarded verbatim.
	// A declared repo that is a real checkout outside the project and not a
	// registered project. Checked BEFORE ErrNoRepoRoot, which it also wraps.
	case errors.Is(err, phaserun.ErrRepoOutsideProject):
		writeConflict(w, codeRepoOutsideProject, err.Error())
	case errors.Is(err, phaserun.ErrNoRepoRoot):
		writeConflict(w, codeNoRepoRoot, err.Error())
	// The leftover run branch holds commits a retry would collide with. Commit
	// SUBJECTS are deliberately absent here — the UI already fetches /diagnosis,
	// whose branch-dirty blocker carries them, and git ownership stays in phasediag.
	// `base` names what the count was measured against (empty when it could not be
	// named): "2 commits ahead" is only actionable once the user knows ahead of what.
	// Same four fields runPlan emits, so both run surfaces parse as one shape.
	case errors.As(err, &dirtyErr):
		// phase 13: this refusal used to leave the phase with no working action
		// at all — the run is refused, and the branch cannot be re-verified
		// either (that call answered from a stale cache). Re-verify now really
		// runs (reverify.go's Force), so naming it here gives the operator
		// something to click instead of a dead end.
		writeConflictFields(w, codeBranchDirty,
			dirtyErr.Error()+" — verify it instead: POST …/verify grades the branch as it stands, without touching it",
			map[string]any{
				"branch":       dirtyErr.Branch,
				"commitsAhead": dirtyErr.CommitsAhead,
				"base":         dirtyErr.Base,
			})
	case isWtConflict:
		writeConflict(w, wtCode, wtMsg)
	default:
		writeErr(w, err)
	}
}

// cancelPhaseRun — POST /api/epics/{taskId}/phases/{phaseId}/run/cancel.
// requireLocalOrigin. 202 when an in-flight run was cancelled (its goroutine
// stamps failed/cancelled); 409 nothing running; 503 not attached.
func (h *Handler) cancelPhaseRun(w http.ResponseWriter, r *http.Request) {
	if phaserunSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached")
		return
	}
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	if !phaserunSvc.Cancel(phaseID) {
		writeClientErr(w, http.StatusConflict, "no run is active for this phase")
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]string{"status": "cancelling"})
}

// phaseDiagnosis — GET /api/epics/{taskId}/phases/{phaseId}/diagnosis.
// 200 phasediag.Diagnosis; 404 unknown phase or a phase that does not belong to
// that epic. A read endpoint, so no requireLocalOrigin (matching the other GETs).
func (h *Handler) phaseDiagnosis(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	d, err := phasediag.DiagnoseWith(h.DB, phasediagGit, phasediagOwn, phasediagStale(), phaseID)
	switch {
	case errors.Is(err, phasediag.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case err != nil:
		writeErr(w, err)
	default:
		writeJSON(w, d, nil)
	}
}

// deletePhaseRunBranch — DELETE /api/epics/{taskId}/phases/{phaseId}/branch.
// requireLocalOrigin. The explicit user decision behind a 409 branch-dirty: force-
// deletes swarm/phase-<id> INCLUDING its commits. 200 {deleted, branch}; 409 (with a
// `code`) while a run is in flight, the branch is checked out / is HEAD / is outside
// the swarm namespace, or the project is pathless; 503 not attached.
//
// `deleted` is the service's `existed`, not a constant: worktree.DeleteBranch is
// idempotent, so a delete of an already-gone branch used to answer
// {deleted:true} and the modal cleared its dirty-branch banner on a no-op.
func (h *Handler) deletePhaseRunBranch(w http.ResponseWriter, r *http.Request) {
	if phaserunSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached")
		return
	}
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	branch, existed, err := phaserunSvc.DeleteRunBranch(phaseID)
	// Resolved before the switch and matched above the generic arm — see runPhase.
	wtCode, wtMsg, isWtConflict := worktreeConflict(err)
	switch {
	case errors.Is(err, phaserun.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case errors.Is(err, phaserun.ErrRunning):
		writeConflict(w, codeAlreadyRunning, "a run is active for this phase")
	case errors.Is(err, phaserun.ErrNoPath):
		writeConflict(w, codeNoProjectPath, "project has no known path")
	// A declared repo that is a real checkout outside the project and not a
	// registered project. Checked BEFORE ErrNoRepoRoot, which it also wraps.
	case errors.Is(err, phaserun.ErrRepoOutsideProject):
		writeConflict(w, codeRepoOutsideProject, err.Error())
	case errors.Is(err, phaserun.ErrNoRepoRoot):
		writeConflict(w, codeNoRepoRoot, err.Error())
	case errors.Is(err, phaserun.ErrNoRunBranch):
		writeConflict(w, codeNoRunBranch, "this phase has no recorded run branch")
	case isWtConflict:
		writeConflict(w, wtCode, wtMsg)
	case err != nil:
		writeErr(w, err)
	default:
		writeJSON(w, map[string]any{"deleted": existed, "branch": branch}, nil)
	}
}

// orphanBranchPattern is the ONE branch shape the orphan route accepts:
// swarm/phase-<id>, nothing else. The namespace guard in worktree.DeleteBranch
// would refuse the rest anyway, but a route that takes a branch NAME from the
// client validates it before spending a git call, and a 409 that names the rule
// beats a sentinel translated back into prose.
//
// The id is [1-9][0-9]* rather than [0-9]+ so the accepted shape is exactly
// strconv's canonical decimal form: no leading zeros, no bare 0. That makes
// rebuilding the name from the parsed id (see deleteOrphanBranch) an identity on
// everything this route accepts — swarm/phase-007 is refused instead of quietly
// resolving to swarm/phase-7, a DIFFERENT branch. Phase ids are SQLite rowids, so
// no reachable branch is excluded.
var orphanBranchPattern = regexp.MustCompile(`^swarm/phase-([1-9][0-9]*)$`)

// resolveOrphanBranch is the shared gate of the two orphan-branch actions
// (delete, land): the query's branch must be a canonical swarm/phase-<id> name
// whose id matches NO phase row, and the repo comes from the addressed epic's
// project, never from the client. On a refusal it has already written the
// response and returns ok=false.
func (h *Handler) resolveOrphanBranch(w http.ResponseWriter, r *http.Request) (int64, string, string, bool) {
	taskID, err := strconv.ParseInt(r.PathValue("taskId"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid task id")
		return 0, "", "", false
	}
	requested := strings.TrimSpace(r.URL.Query().Get("branch"))
	if requested == "" {
		writeClientErr(w, http.StatusBadRequest, "branch is required")
		return 0, "", "", false
	}
	m := orphanBranchPattern.FindStringSubmatch(requested)
	if m == nil {
		writeConflict(w, codeBranchRefused,
			"refusing to act on a branch outside the swarm/phase-<id> namespace")
		return 0, "", "", false
	}

	// Guard 2: the id must match no phase row AT ALL. Scoped to the whole table on
	// purpose — ids are global across epics, so an epic-scoped check would let this
	// route delete another plan's live run branch.
	//
	// The capture is converted to int64 rather than bound as the string it arrives
	// as. SQLite's INTEGER affinity would coerce '5' to 5 and the guard would work
	// either way, but a guard on a destructive route should not rest on an implicit
	// conversion: bound explicitly, "does this id have a row" cannot become "no row
	// matched because the types differed", which fails OPEN and deletes the branch.
	branchID, convErr := strconv.ParseInt(m[1], 10, 64)
	if convErr != nil {
		// Unreachable through orphanBranchPattern (^swarm/phase-([1-9][0-9]*)$),
		// EXCEPT for an id too large for int64 — which lands here rather than sliding
		// past the guard, since ParseInt returns the clamped MaxInt64 on range errors
		// and that id would very likely have no row.
		writeConflict(w, codeBranchRefused, "not a swarm/phase-<id> run branch")
		return 0, "", "", false
	}
	// From here on the branch name is REBUILT from the validated id instead of being
	// forwarded from the query string: the value that reaches `git branch -D` is
	// generated by this process, not client bytes, so no argv slot can carry
	// anything the pattern happened not to anticipate (CodeQL go/command-injection
	// flags the forwarded form, and the flag is a fair reading of the shape even
	// though the pattern already excluded leading dashes). The pattern's canonical
	// [1-9][0-9]* id makes this an identity: branch == requested, always.
	branch := runcore.PhaseBranch(branchID)

	var one int
	switch err := h.DB.QueryRow(
		`SELECT 1 FROM epic_phases WHERE id = ?`, branchID).Scan(&one); {
	case err == nil:
		writeConflict(w, codeBranchLivePhase,
			"that branch belongs to a live phase — act on it from that phase instead")
		return 0, "", "", false
	case !errors.Is(err, sql.ErrNoRows):
		writeErr(w, err)
		return 0, "", "", false
	}

	// The repo to operate in comes from the addressed epic's project, never from
	// the client.
	var projectPath sql.NullString
	err = h.DB.QueryRow(`
		SELECT p.path FROM tasks t JOIN projects p ON p.id = t.project_id
		 WHERE t.id = ?`, taskID).Scan(&projectPath)
	if errors.Is(err, sql.ErrNoRows) {
		writeClientErr(w, http.StatusNotFound, "epic not found")
		return 0, "", "", false
	}
	if err != nil {
		writeErr(w, err)
		return 0, "", "", false
	}
	if projectPath.String == "" {
		writeConflict(w, codeNoProjectPath, "project has no known path")
		return 0, "", "", false
	}
	return taskID, branch, projectPath.String, true
}

// deleteOrphanBranch — DELETE /api/epics/{taskId}/orphan-branch?branch=…
// requireLocalOrigin. Deletes a swarm/phase-<id> branch whose id matches NO
// epic_phases row: work stranded under a previous id generation, which the
// phase-scoped delete route structurally cannot reach because it derives the
// branch from a row that no longer exists.
//
// This is deliberately a SIBLING route rather than a `branch` parameter on the
// phase-scoped one. Keeping that route incapable of naming an arbitrary branch is
// the property phase 2's namespace guard was added to protect; widening it would
// hand every caller of a phase-addressed URL the ability to delete any branch the
// daemon can reach. So the client-supplied name is confined here, behind two
// guards it cannot talk its way past:
//
//  1. the name must match swarm/phase-<id> exactly;
//  2. the id must be absent from epic_phases — a LIVE phase's branch is refused,
//     even when that phase belongs to another epic (ids are global).
//
// Past those guards the name handed to git is REBUILT from the parsed id, so no
// byte of the request string reaches an argv slot; the request value survives only
// in the guard comparison and the echoed response.
//
// 200 {deleted, branch} where `deleted` reports whether the branch was actually
// there; 400 a missing/blank branch; 409 (with a `code`) for either guard or any
// worktree sentinel; 503 not attached.
func (h *Handler) deleteOrphanBranch(w http.ResponseWriter, r *http.Request) {
	if phaserunSvc == nil || phaserunSvc.Wt == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached")
		return
	}
	_, branch, projectPath, ok := h.resolveOrphanBranch(w, r)
	if !ok {
		return
	}

	existed, err := phaserunSvc.Wt.DeleteBranch(projectPath, branch)
	wtCode, wtMsg, isWtConflict := worktreeConflict(err)
	switch {
	case isWtConflict:
		writeConflict(w, wtCode, wtMsg)
	case err != nil:
		writeErr(w, err)
	default:
		writeJSON(w, map[string]any{"deleted": existed, "branch": branch}, nil)
	}
}
