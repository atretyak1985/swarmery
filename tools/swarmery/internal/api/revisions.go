package api

// Plan revisions over HTTP (plan-revision phase 3): start a revise wizard,
// list a task's revisions, render one revision's live diffs, and decide it —
// Apply (the one irreversible step, internal/planrev.Apply) or Reject.
//
// Attach discipline matches internal/api/planning.go: the endpoints serve 503
// until AttachPlanning wires the planning service (serve --no-ingest, bare
// test handlers). The apply rescan is a second, independent attachment
// (AttachRevisionRescan) — nil ⇒ no-op, tests stay hermetic.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/corrections"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planrev"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

// revisionRescan, when attached, pokes the SAME wsingest scan pass that
// converges plan-doc writes (cmd/swarmery/main.go wires it to the workspace
// scanner) so the Plans page never renders a half-applied plan.
var revisionRescan func(planDir string)

// AttachRevisionRescan wires the post-apply rescan callback. nil detaches
// (tests); planrev.Apply treats nil as a no-op.
func AttachRevisionRescan(fn func(planDir string)) { revisionRescan = fn }

// revisionRelend, when attached, refreshes the lent copy of every doc an applied
// revision wrote in any phase worktree that still holds one
// (phaserun.Service.RelendDocs, wired by cmd/swarmery/main.go), so a leftover
// worktree never keeps the pre-revision doc. nil ⇒ no-op.
var revisionRelend func(docPaths []string) int

// AttachRevisionRelend wires the post-apply re-lend callback. nil detaches.
func AttachRevisionRelend(fn func(docPaths []string) int) { revisionRelend = fn }

// relendRevision hands revisionRelend the absolute paths revision id wrote:
// created, updated and renamed docs (a deleted one has nothing to lend).
func (h *Handler) relendRevision(id int64) {
	if revisionRelend == nil {
		return
	}
	rev, err := planrev.Get(h.DB, id)
	if err != nil || rev == nil {
		return
	}
	var docs []string
	for _, f := range rev.Files {
		if f.Action != planrev.ActionDelete {
			docs = append(docs, filepath.Join(rev.PlanDir, f.DocPath))
		}
	}
	if len(docs) > 0 {
		revisionRelend(docs)
	}
}

// maxRevisionReasonLen bounds the operator's reason (prose, not a spec).
const maxRevisionReasonLen = 8000

// revisionFileDTO is the list-endpoint file shape: what changes, never the
// content — the detail endpoint renders diffs.
type revisionFileDTO struct {
	DocPath    string `json:"docPath"`
	Action     string `json:"action"`
	RenameFrom string `json:"renameFrom,omitempty"`
}

// revisionDTO is the wire shape of one revision (list + detail).
type revisionDTO struct {
	ID             int64             `json:"id"`
	Status         string            `json:"status"`
	Origin         string            `json:"origin"`
	Reason         string            `json:"reason"`
	TriggerPhaseID *int64            `json:"triggerPhaseId,omitempty"`
	SessionUUID    string            `json:"sessionUuid,omitempty"`
	Error          string            `json:"error,omitempty"`
	CreatedAt      string            `json:"createdAt"`
	DecidedAt      string            `json:"decidedAt,omitempty"`
	DecidedBy      string            `json:"decidedBy,omitempty"`
	Files          []revisionFileDTO `json:"files"`
}

func toRevisionDTO(r planrev.Revision) revisionDTO {
	files := make([]revisionFileDTO, 0, len(r.Files))
	for _, f := range r.Files {
		files = append(files, revisionFileDTO{DocPath: f.DocPath, Action: f.Action, RenameFrom: f.RenameFrom})
	}
	return revisionDTO{
		ID: r.ID, Status: r.Status, Origin: r.Origin, Reason: r.Reason,
		TriggerPhaseID: r.TriggerPhaseID, SessionUUID: r.SessionUUID, Error: r.Error,
		CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt, DecidedBy: r.DecidedBy,
		Files: files,
	}
}

// parseRevisionIDParam parses {revisionId}; writes a 400 on failure.
func parseRevisionIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("revisionId"), 10, 64)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid revision id")
		return 0, false
	}
	return id, true
}

// POST /api/epics/{taskId}/revisions {reason, phaseId?} → 202 {sessionUuid}.
// requireLocalOrigin. 400 empty reason; 404 unknown task; 409 plan busy / a
// staged revision already open (body names it) / a planning session already
// active; 503 planning not attached. Origin (operator_revise vs
// phase_diagnosis) is selected by phaseId inside the planning service.
func (h *Handler) startRevision(w http.ResponseWriter, r *http.Request) {
	if planningSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason  string `json:"reason"`
		PhaseID *int64 `json:"phaseId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(body.Reason) > maxRevisionReasonLen {
		writeClientErr(w, http.StatusRequestEntityTooLarge, "reason too long")
		return
	}
	if strings.TrimSpace(body.Reason) == "" {
		writeClientErr(w, http.StatusBadRequest, "reason is required")
		return
	}

	uuid, err := planningSvc.StartRevise(taskID, body.Reason, body.PhaseID)
	switch {
	case errors.Is(err, planning.ErrTaskNotFound):
		writeClientErr(w, http.StatusNotFound, "workspace task not found")
		return
	case errors.Is(err, planning.ErrNoPlan):
		writeClientErr(w, http.StatusConflict, "task has no plan directory")
		return
	case errors.Is(err, planning.ErrNoPath):
		writeClientErr(w, http.StatusConflict, "project has no known path to plan in")
		return
	case errors.Is(err, planning.ErrPlanBusy):
		writeClientErr(w, http.StatusConflict, "plan has a running phase or an active plan run")
		return
	case errors.Is(err, planning.ErrRevisionOpen):
		// Name the open revision so the UI can offer "review it" instead of a
		// dead end.
		payload := map[string]any{"error": "a staged revision is already open for this plan"}
		if rev, rerr := planrev.LatestStaged(h.DB, taskID); rerr == nil && rev != nil {
			payload["revisionId"] = rev.ID
		}
		writeJSONStatus(w, http.StatusConflict, payload)
		return
	case errors.Is(err, planning.ErrActive):
		writeClientErr(w, http.StatusConflict, "a planning run is already active for this project")
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]string{"sessionUuid": uuid})
}

// GET /api/epics/{taskId}/revisions → 200 {revisions:[…]} newest first, file
// actions without content. 404 unknown task; 503 planning not attached.
func (h *Handler) listRevisions(w http.ResponseWriter, r *http.Request) {
	if planningSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	var one int
	err := h.DB.QueryRow(`SELECT 1 FROM tasks WHERE id = ? AND source = 'workspace'`, taskID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		writeClientErr(w, http.StatusNotFound, "workspace task not found")
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	revs, err := planrev.ListByTask(h.DB, taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	dtos := make([]revisionDTO, 0, len(revs))
	for _, rev := range revs {
		dtos = append(dtos, toRevisionDTO(rev))
	}
	writeJSON(w, map[string]any{"revisions": dtos}, nil)
}

// GET /api/revisions/{revisionId} → 200 {revision, files:[{docPath, action,
// renameFrom, stale, diff}]}. The per-file live diff + stale computation lives
// in planrev.LiveDiffs — one shared implementation for the handler and the e2e
// test. 404 unknown; 503 planning not attached.
func (h *Handler) getRevision(w http.ResponseWriter, r *http.Request) {
	if planningSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	id, ok := parseRevisionIDParam(w, r)
	if !ok {
		return
	}
	rev, err := planrev.Get(h.DB, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if rev == nil {
		writeClientErr(w, http.StatusNotFound, "revision not found")
		return
	}
	writeJSON(w, map[string]any{"revision": toRevisionDTO(*rev), "files": planrev.LiveDiffs(rev)}, nil)
}

// POST /api/revisions/{revisionId}/apply → 200 {status:"applied", files:N}.
// requireLocalOrigin. 409 on stale files (body lists every conflict), on a
// running target phase, and on a revision that is not staged; 404 unknown;
// 503 planning not attached.
func (h *Handler) applyRevision(w http.ResponseWriter, r *http.Request) {
	if planningSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	id, ok := parseRevisionIDParam(w, r)
	if !ok {
		return
	}
	// A specs/ plan's revision goes where its state says (plan_record.go): a
	// merged plan's into its overlay, a plan under review's into its plan
	// branch's working copy, committed there.
	route, err := h.routeRevision(r.Context(), id)
	if err != nil {
		writeConflict(w, codeRevisionRecordUnsupported, err.Error())
		return
	}
	n, err := planrev.ApplyIn(h.DB, id, time.Now, revisionRescan, route.dir)
	if err == nil {
		h.afterRoutedRevision(r.Context(), id, route)
	}
	var cerr *planrev.ConflictError
	switch {
	case errors.As(err, &cerr):
		writeJSONStatus(w, http.StatusConflict, map[string]any{
			"error":     "content changed on disk since staging",
			"conflicts": cerr.Conflicts,
		})
		return
	case errors.Is(err, planrev.ErrRevisionNotFound):
		writeClientErr(w, http.StatusNotFound, "revision not found")
		return
	case errors.Is(err, planrev.ErrNotStaged):
		writeClientErr(w, http.StatusConflict, "revision is not staged")
		return
	case errors.Is(err, planrev.ErrPhaseRunning):
		writeClientErr(w, http.StatusConflict, "a target phase is running — apply refused")
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	h.relendRevision(id)
	writeJSON(w, map[string]any{"status": "applied", "files": n}, nil)
}

// POST /api/revisions/{revisionId}/reject {note?} → 200 {status:"rejected"}.
// requireLocalOrigin. The note is appended to reason as "Rejected: …" and the
// decision is stamped decided_by='operator'. 409 when not staged; 404 unknown;
// 503 planning not attached.
func (h *Handler) rejectRevision(w http.ResponseWriter, r *http.Request) {
	if planningSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "planning not attached")
		return
	}
	id, ok := parseRevisionIDParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	rev, err := planrev.Get(h.DB, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if rev == nil {
		writeClientErr(w, http.StatusNotFound, "revision not found")
		return
	}
	now := time.Now()
	ts := now.UTC().Format(time.RFC3339)
	won, err := planrev.Decide(h.DB, id, planrev.StatusRejected, "operator", ts)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !won {
		writeClientErr(w, http.StatusConflict, "revision is not staged")
		return
	}
	note := strings.TrimSpace(body.Note)
	if note != "" {
		if _, err := h.DB.Exec(
			`UPDATE plan_revisions SET reason = reason || ? WHERE id = ?`,
			"\n\nRejected: "+note, id); err != nil {
			writeErr(w, err)
			return
		}
	}
	// The reject is the operator overriding a staged revision: one ledger row
	// (internal/corrections), `before` = what the revision set out to do, the
	// note = the operator's reason. Never fails the reject.
	corrections.Record(h.DB, corrections.Correction{
		Source: corrections.SourceRevisionReject,
		Ref:    "revision:" + strconv.FormatInt(id, 10),
		Before: rev.Reason,
		Reason: note,
	}, now)
	writeJSON(w, map[string]any{"status": "rejected"}, nil)
}

// codeRevisionRecordUnsupported: a revision of a merged plan that deletes or
// renames a file — its overlay carries whole files to the record branch, not
// removals, so such a revision is refused rather than half-applied.
const codeRevisionRecordUnsupported = "revision-record-unsupported"

// revisionRoute is where an applied revision writes. dir "" is the plan dir
// as it always was.
type revisionRoute struct {
	dir    string
	route  planDocWrite
	files  []string
	routed bool
}

// routeRevision asks planstate.WriteTarget where revision id's files go. A
// merged plan's overlay is seeded with the plan's current copy of every file
// the revision touches that it lacks, so the conflict check and the writes see
// what the dashboard showed. A merged plan's revision that deletes or renames
// a file is refused (an error).
func (h *Handler) routeRevision(ctx context.Context, id int64) (revisionRoute, error) {
	var out revisionRoute
	if !planstate.BranchMode() {
		return out, nil
	}
	rev, err := planrev.Get(h.DB, id)
	if err != nil || rev == nil || len(rev.Files) == 0 {
		return out, nil
	}
	p, ok, err := h.loadSpecsPlan(rev.WorkspaceTaskID)
	if err != nil || !ok {
		return out, nil
	}
	planID := filepath.Base(rev.PlanDir)
	info, err := planstate.Resolve(ctx, p.home, planID, planstate.Deps{DB: h.DB})
	if err != nil {
		return out, nil
	}
	if info.Dir == "" {
		info.Dir = rev.PlanDir
	}
	t, err := planstate.WriteTarget(ctx, p.home, info, planstate.Write{By: planstate.WriterRevision, RelPath: rev.Files[0].DocPath})
	if err != nil || t.Dest == planstate.DestWorkdir {
		return out, nil
	}
	out.routed = true
	out.route = planDocWrite{routed: true, home: p.home, info: info, target: t, planID: planID, dir: rev.PlanDir}
	for _, f := range rev.Files {
		out.files = append(out.files, f.DocPath)
	}
	if t.Dest != planstate.DestRecordBranch {
		return out, nil
	}
	for _, f := range rev.Files {
		if f.Action == planrev.ActionDelete || f.Action == planrev.ActionRename {
			return out, fmt.Errorf("plan %s is in the default branch: a revision there may update and create files, "+
				"but not delete or rename them (%s)", planID, f.DocPath)
		}
	}
	out.dir = t.Dir
	for _, f := range rev.Files {
		dst := filepath.Join(t.Dir, filepath.FromSlash(f.DocPath))
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		src, err := os.ReadFile(filepath.Join(rev.PlanDir, filepath.FromSlash(f.DocPath)))
		if err != nil {
			continue // a file the revision creates
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return out, err
		}
		if err := os.WriteFile(dst, src, 0o644); err != nil {
			return out, err
		}
	}
	return out, nil
}

// afterRoutedRevision finishes a routed revision: the record's last write
// stamped (the flush delay starts), or the plan branch's files committed.
func (h *Handler) afterRoutedRevision(ctx context.Context, id int64, rr revisionRoute) {
	if !rr.routed {
		return
	}
	r := rr.route
	switch r.target.Dest {
	case planstate.DestRecordBranch:
		if err := planstate.TouchRecord(r.home, r.planID); err != nil {
			log.Printf("warning: api: revision %d: record of %s: %v", id, r.planID, err)
		}
	case planstate.DestPlanBranch:
		deps := planstate.Deps{DB: h.DB, Logf: log.Printf}
		if prov, err := planHostProvider(ctx, r.home); err == nil {
			deps.Provider = prov
		}
		for _, f := range rr.files {
			if err := planstate.CommitPlanBranch(ctx, r.target.Dir, f, r.target.Branch,
				fmt.Sprintf("docs(specs): apply revision %d to plan %s", id, r.planID), deps); err != nil {
				log.Printf("warning: api: revision %d: %v", id, err)
			}
		}
	}
}
