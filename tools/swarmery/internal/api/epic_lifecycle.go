// Plan lifecycle endpoint (plans-page-lifecycle phase 1):
//
//	POST /api/epics/{taskId}/lifecycle  {"action": pause|resume|archive|restore}
//
// The lifecycle is implemented as FILE operations on the workspace — the same
// operations a human (or agent-work.sh complete) would perform by hand — so
// the workspace repo stays the single source of truth and the wsingest
// scanner converges on the result:
//
//   - pause / resume  rewrite the task-card README.md status line in place
//     (backup under <taskDir>/.backups/<ts>/ first, like the plan-doc editor);
//   - archive         sets the README to done, fills the completion date, and
//     moves the task dir working/YYYY/MM/DD/ → archive/YYYY/MM/DD/ (date
//     segment preserved so external_id stays stable), pruning now-empty
//     working/ date parents — mirroring agent-work.sh cmd_complete. INDEX.md
//     is NOT touched (owned by agent-work.sh index);
//   - restore         is the exact reverse move + README active + date reset.
//
// A plan kept in the project's own specs/NNN-slug/ dir is the exception: its
// zone is the `**Status:**` row of its README (planhome.Header), so every
// action rewrites that row alone — archive and restore move nothing.
//
// After every action the tasks row (and the plan artifact/doc paths on a
// move) is updated directly so the API answer is immediately consistent, then
// plan_updated is published; the next watcher/periodic scan converges on the
// file state (idempotent upsert keyed on workspace_id+external_id). If a zone
// move or the row tx fails mid-action, the files can briefly lead the DB and
// a retry may 500 on resolveEpicDirs until the watcher-triggered rescan
// (~1 s) reconverges — transient by design, not a bug.
//
// Responses: 200 {"status": <new derived planStatus>}; 400 unknown action /
// bad id; 404 unknown or non-workspace task / no plan dir; 409 invalid
// transition (pause/resume/archive on an archived task, restore on a
// non-archived one), and 409 plan-dir-gone for any action but archive on a
// plan whose dir was deleted from disk (lifecyclePlanDirGone).

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

var (
	// The task-card README status line — the canonical `- **Status**: active`
	// (agent-work.sh init, taskdir.cardReadme, the core SessionStart hooks) or
	// the legacy `- **Статус**: active`. The replace touches the value only:
	// whatever trails it (` · **Ціль**: …`) survives and the label is kept as found.
	cardStatusRe = regexp.MustCompile(`(?mi)^(\s*-\s+\*\*(?:Статус|Status)\*\*:\s*)(\S+)`)
	// The completion-date field, empty (`**Завершено**: —`) and filled forms.
	doneDateEmptyRe  = regexp.MustCompile(`(\*\*Завершено\*\*:\s*)—`)
	doneDateFilledRe = regexp.MustCompile(`(\*\*Завершено\*\*:\s*)\d{4}-\d{2}-\d{2}`)
	// First markdown H1 — the insertion anchor for cards without a status line.
	cardH1Re = regexp.MustCompile(`(?m)^#\s+.+$`)
)

// epicLifecycle — POST /api/epics/{taskId}/lifecycle. requireLocalOrigin.
func (h *Handler) epicLifecycle(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parseTaskIDParam(w, r)
	if !ok {
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	switch req.Action {
	case "pause", "resume", "archive", "restore":
	default:
		writeClientErr(w, http.StatusBadRequest,
			"action must be one of pause, resume, archive, restore")
		return
	}

	// The task must be a workspace task (an epic lives in the workspace repo).
	var archivedAt sql.NullString
	err := h.DB.QueryRow(
		`SELECT archived_at FROM tasks WHERE id = ? AND source = 'workspace'`,
		taskID).Scan(&archivedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeClientErr(w, http.StatusNotFound, "workspace task not found")
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	archived := archivedAt.Valid

	// Transition guards: an archived plan accepts only restore; restore
	// requires an archived plan.
	if req.Action == "restore" && !archived {
		writeClientErr(w, http.StatusConflict, "task is not archived")
		return
	}
	if req.Action != "restore" && archived {
		writeClientErr(w, http.StatusConflict, "task is archived — restore it first")
		return
	}

	// Resolve the task dir from the plan artifact (symlink-resolved, like
	// resolvePlanDoc): plan dir per task_artifacts, task dir = its parent.
	planDir, taskDir, err := h.resolveEpicDirs(taskID)
	if errors.Is(err, sql.ErrNoRows) {
		writeClientErr(w, http.StatusNotFound, "no plan directory for this task")
		return
	}
	if errors.Is(err, errPlanDirGone) {
		h.lifecyclePlanDirGone(w, taskID, planDir, req.Action)
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}

	// A specs/NNN-slug/ plan carries its zone in the README's **Status:** row:
	// every action rewrites that row and nothing moves. One whose plans home
	// no longer resolves is refused, never handed to the workspace branch.
	specs, err := h.specsPlan(taskID, planDir)
	if err != nil {
		writeClientErr(w, http.StatusConflict, err.Error())
		return
	}
	if specs {
		err = h.lifecycleSpecs(taskID, planDir, req.Action)
	} else {
		if !inWorkspaceZone(taskDir) {
			writeClientErr(w, http.StatusConflict,
				"plan directory is neither a specs/ plan nor under a workspace working/ or archive/ zone")
			return
		}
		err = h.lifecycleWorkspace(taskID, taskDir, planDir, req.Action)
	}
	if err != nil {
		writeErr(w, err)
		return
	}

	status, err := h.derivedPlanStatus(taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	publishPlanUpdated(taskID)
	writeJSON(w, map[string]string{"status": status}, nil)
}

// lifecycleWorkspace runs one action on a workspace-layout task: the card
// README under taskDir, zone moves for archive/restore.
func (h *Handler) lifecycleWorkspace(taskID int64, taskDir, planDir, action string) error {
	var err error
	switch action {
	case "pause":
		err = h.lifecycleSetStatus(taskID, taskDir, "paused", "paused")
	case "resume":
		err = h.lifecycleSetStatus(taskID, taskDir, "active", "running")
	case "archive":
		err = h.lifecycleArchive(taskID, taskDir, planDir)
	case "restore":
		err = h.lifecycleRestore(taskID, taskDir, planDir)
	}
	return err
}

// specsPlan reports whether planDir is a specs/NNN-slug/ plan of the task's
// project. The shape decides: a workspace-layout plan dir is always
// <task>/plan, so a plan dir named NNN-slug is a specs plan. Its parent must
// then be the SpecsDir planhome resolves for the checkout the scanner indexed
// it from (the workspace's code_path, else the project path); when that lookup
// fails or names another dir the answer is an error — the plan is refused, so
// no write lands in a dir the workspace branch does not own.
func (h *Handler) specsPlan(taskID int64, planDir string) (bool, error) {
	if _, _, ok := planhome.ParseDirName(filepath.Base(planDir)); !ok {
		return false, nil
	}
	var codePath string
	if err := h.DB.QueryRow(`
		SELECT COALESCE(NULLIF(w.code_path, ''), p.path, '')
		  FROM tasks t
		  LEFT JOIN workspaces w ON w.id = t.workspace_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE t.id = ?`, taskID).Scan(&codePath); err != nil {
		return true, fmt.Errorf("specs plan %s: project lookup: %w", filepath.Base(planDir), err)
	}
	if codePath == "" {
		return true, fmt.Errorf("specs plan %s: the task has no project checkout", filepath.Base(planDir))
	}
	specsDir, err := planhome.SpecsDir(codePath)
	if err != nil {
		return true, fmt.Errorf("specs plan %s: plans home of %s: %w", filepath.Base(planDir), codePath, err)
	}
	if !samePath(filepath.Dir(planDir), specsDir) && !h.branchModePlanDir(codePath, planDir) {
		return true, fmt.Errorf("specs plan %s: %s is not the project's plans home %s",
			filepath.Base(planDir), filepath.Dir(planDir), specsDir)
	}
	return true, nil
}

// branchModePlanDir reports whether planDir is where plan branch mode reads
// the plan of codePath's plans home from now: the mirror of the default branch
// (merged) or its plan branch's working copy (pr-open). The lifecycle then
// routes its README edit (setSpecsStatusRouted) instead of writing there.
func (h *Handler) branchModePlanDir(codePath, planDir string) bool {
	if !planstate.BranchMode() || !planstate.UnderMirrors(planDir) {
		return false
	}
	home, err := planhome.Resolve(codePath)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), planPRTimeout)
	defer cancel()
	info, err := planstate.Resolve(ctx, home, filepath.Base(planDir), planstate.Deps{DB: h.DB})
	return err == nil && info.Dir != "" && samePath(info.Dir, planDir)
}

// inWorkspaceZone reports whether taskDir has the workspace card layout
// <ns>/workspace/{working,archive}/YYYY/MM/DD/<slug> — the only place the
// workspace branch's README rewrites and zone moves may write.
func inWorkspaceZone(taskDir string) bool {
	zoneRoot := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(taskDir))))
	zone := filepath.Base(zoneRoot)
	return (zone == "working" || zone == "archive") && filepath.Base(filepath.Dir(zoneRoot)) == "workspace"
}

// samePath compares two existing paths with symlinks resolved (macOS /var vs
// /private/var), falling back to the cleaned forms.
func samePath(a, b string) bool {
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// lifecycleSpecs runs one action on a specs/ plan: the README **Status:** row
// is rewritten (backup first, writePlanDocFile) and the tasks row updated —
// archive and restore move nothing, so no artifact or doc path changes either.
func (h *Handler) lifecycleSpecs(taskID int64, planDir, action string) error {
	var header, update string
	var args []any
	switch action {
	case "pause":
		header, update, args = planhome.StatusPaused,
			`UPDATE tasks SET status = 'paused' WHERE id = ?`, []any{taskID}
	case "resume":
		header, update, args = planhome.StatusActive,
			`UPDATE tasks SET status = 'running' WHERE id = ?`, []any{taskID}
	case "archive":
		now := time.Now().UTC().Format(boardTSFormat)
		header, update, args = planhome.StatusArchived,
			`UPDATE tasks SET status = 'done', archived_at = ?, finished_at = ? WHERE id = ?`,
			[]any{now, now, taskID}
	case "restore":
		header, update, args = planhome.StatusActive,
			`UPDATE tasks SET status = 'running', archived_at = NULL, finished_at = NULL WHERE id = ?`,
			[]any{taskID}
	default:
		return fmt.Errorf("unknown lifecycle action %q", action)
	}
	if err := h.setSpecsStatusRouted(taskID, planDir, header); err != nil {
		return err
	}
	_, err := h.DB.Exec(update, args...)
	return err
}

// setSpecsStatusRouted rewrites the README **Status:** row where
// planstate.WriteTarget sends the plan's edits: the record for a plan the
// default branch holds, the plan branch (committed there) for one under
// review, and the file where it lies otherwise (setSpecsStatus).
func (h *Handler) setSpecsStatusRouted(taskID int64, planDir, status string) error {
	ctx, cancel := context.WithTimeout(context.Background(), planPRTimeout)
	defer cancel()
	r, err := h.routePlanDocWrite(ctx, taskID, filepath.Join(planDir, "README.md"), planstate.WriterEdit)
	if err != nil {
		return err
	}
	if !r.routed {
		if planstate.UnderMirrors(planDir) {
			return fmt.Errorf("specs plan %s: its state is unreadable, and its mirror is never written", filepath.Base(planDir))
		}
		return setSpecsStatus(planDir, status)
	}
	raw, err := h.readRouted(r)
	if err != nil {
		return err
	}
	next := planhome.SetStatus(string(raw), status)
	if next == string(raw) {
		return nil
	}
	return h.writeRouted(ctx, r, []byte(next), "docs(specs): set plan "+r.planID+" status to "+status)
}

// setSpecsStatus rewrites the **Status:** row of <planDir>/README.md through
// planhome.SetStatus, backing the current file up first. A specs plan without
// a README was never indexed, so a missing file is an error here.
func setSpecsStatus(planDir, status string) error {
	readme := filepath.Join(planDir, "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil {
		return err
	}
	next := planhome.SetStatus(string(raw), status)
	if next == string(raw) {
		return nil
	}
	_, err = writePlanDocFile(readme, next)
	return err
}

// resolveEpicDirs returns the plan dir and its parent task dir for a
// workspace task. sql.ErrNoRows when the task has no plan artifact. The dir
// is validated via EvalSymlinks (it must exist and resolve — no dangling or
// looping links), but the RAW stored form is what the file operations and DB
// row rewrites use: task_artifacts/epic_phases hold the unresolved path the
// scanner wrote, and lifecycleUpdateRows' prefix REPLACE must match it
// byte-for-byte (e.g. macOS /var/… vs the resolved /private/var/…). There is
// no user-supplied path here to confine — the path comes from our own DB.
func (h *Handler) resolveEpicDirs(taskID int64) (planDir, taskDir string, err error) {
	var raw string
	err = h.DB.QueryRow(
		`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`,
		taskID).Scan(&raw)
	if err != nil {
		return "", "", err
	}
	if err := planhome.CheckPlanDir(raw); err != nil {
		return "", "", err
	}
	if _, err := os.Lstat(raw); errors.Is(err, os.ErrNotExist) {
		return raw, filepath.Dir(raw), errPlanDirGone
	}
	if _, err := filepath.EvalSymlinks(raw); err != nil {
		return "", "", fmt.Errorf("plan dir unresolvable: %w", err)
	}
	return raw, filepath.Dir(raw), nil
}

// errPlanDirGone: the plan dir task_artifacts names is not on disk any more.
// resolveEpicDirs still returns the stored paths with it.
var errPlanDirGone = errors.New("plan dir is gone")

// codePlanDirGone is the 409 code of a lifecycle action refused for it.
const codePlanDirGone = "plan-dir-gone"

// lifecyclePlanDirGone answers a lifecycle action on a plan whose dir was
// deleted from the checkout. The scanner never deletes a tasks row, so such a
// plan stays on the Plans list for good unless it can be archived: archive
// then stamps the row alone — there is no README to rewrite and nothing to
// move. Every other action needs the file it edits and is refused with a 409
// that names the dir. A plan read through the daemon's own mirror is refused
// too: a missing mirror dir is the mirror's state, not the operator's delete.
//
// Markdown stays the source of truth: when the dir comes back, the next scan
// reads its README and the row follows it again.
func (h *Handler) lifecyclePlanDirGone(w http.ResponseWriter, taskID int64, planDir, action string) {
	if action != "archive" || planstate.UnderMirrors(planDir) {
		writeConflictFields(w, codePlanDirGone,
			"the plan directory "+planDir+" no longer exists — bring it back to "+action+" the plan, or archive the plan",
			map[string]any{"planDir": planDir})
		return
	}
	now := time.Now().UTC().Format(boardTSFormat)
	if _, err := h.DB.Exec(
		`UPDATE tasks SET status = 'done', archived_at = ?, finished_at = ? WHERE id = ?`,
		now, now, taskID); err != nil {
		writeErr(w, err)
		return
	}
	status, err := h.derivedPlanStatus(taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	publishPlanUpdated(taskID)
	writeJSON(w, map[string]string{"status": status}, nil)
}

// lifecycleSetStatus rewrites the card README status (backup first) and
// updates the tasks row: pause → paused/paused, resume → active/running.
func (h *Handler) lifecycleSetStatus(taskID int64, taskDir, cardStatus, rowStatus string) error {
	if err := rewriteCardReadme(taskDir, func(text string) string {
		return upsertCardStatus(text, cardStatus)
	}); err != nil {
		return err
	}
	_, err := h.DB.Exec(`UPDATE tasks SET status = ? WHERE id = ?`, rowStatus, taskID)
	return err
}

// lifecycleArchive mirrors agent-work.sh cmd_complete: README → done + today's
// completion date, then the zone move working/ → archive/ with parent pruning,
// then the DB rows (tasks + the moved plan/doc paths).
func (h *Handler) lifecycleArchive(taskID int64, taskDir, planDir string) error {
	today := time.Now().UTC().Format("2006-01-02")
	if err := rewriteCardReadme(taskDir, func(text string) string {
		text = upsertCardStatus(text, "done")
		return doneDateEmptyRe.ReplaceAllString(text, "${1}"+today)
	}); err != nil {
		return err
	}
	newTaskDir, err := moveTaskZone(taskDir, "working", "archive")
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(boardTSFormat)
	return h.lifecycleUpdateRows(taskID, taskDir, newTaskDir, planDir, `
		UPDATE tasks SET status = 'done', archived_at = ?, finished_at = ? WHERE id = ?`,
		now, now, taskID)
}

// lifecycleRestore is the exact reverse: zone move archive/ → working/, README
// back to active with the completion date cleared, tasks row un-archived.
func (h *Handler) lifecycleRestore(taskID int64, taskDir, planDir string) error {
	newTaskDir, err := moveTaskZone(taskDir, "archive", "working")
	if err != nil {
		return err
	}
	if err := rewriteCardReadme(newTaskDir, func(text string) string {
		text = upsertCardStatus(text, "active")
		return doneDateFilledRe.ReplaceAllString(text, "${1}—")
	}); err != nil {
		return err
	}
	return h.lifecycleUpdateRows(taskID, taskDir, newTaskDir, planDir, `
		UPDATE tasks SET status = 'running', archived_at = NULL, finished_at = NULL WHERE id = ?`,
		taskID)
}

// lifecycleUpdateRows applies the tasks-row update plus the path rewrites a
// zone move requires (task_artifacts.path + epic_phases.doc_path) in one tx,
// so the doc/activate endpoints keep resolving without waiting for a rescan.
// A concurrently running scan pass may briefly overwrite this row; the
// watcher rescan converges it.
func (h *Handler) lifecycleUpdateRows(taskID int64, oldTaskDir, newTaskDir, oldPlanDir string,
	taskUpdate string, args ...any) error {
	newPlanDir := filepath.Join(newTaskDir, filepath.Base(oldPlanDir))
	tx, err := h.DB.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(taskUpdate, args...); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(
		`UPDATE task_artifacts SET path = ? WHERE task_id = ? AND kind = 'plan'`,
		newPlanDir, taskID); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(
		`UPDATE epic_phases SET doc_path = REPLACE(doc_path, ?, ?) WHERE workspace_task_id = ?`,
		oldTaskDir+string(os.PathSeparator), newTaskDir+string(os.PathSeparator),
		taskID); err != nil {
		tx.Rollback()
		return err
	}
	// plan_revisions stores the ABSOLUTE plan dir resolved at staging time
	// (diff + apply read live bytes through it) — a zone move that skipped it
	// would leave every revision of this task pointing into the pruned tree.
	if _, err := tx.Exec(
		`UPDATE plan_revisions SET plan_dir = REPLACE(plan_dir, ?, ?) WHERE workspace_task_id = ?`,
		oldTaskDir+string(os.PathSeparator), newTaskDir+string(os.PathSeparator),
		taskID); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// derivedPlanStatus recomputes the epic's planStatus from the fresh DB state
// (tasks row + checkbox rollup) — the lifecycle response body.
func (h *Handler) derivedPlanStatus(taskID int64) (string, error) {
	var status string
	var archivedAt sql.NullString
	if err := h.DB.QueryRow(
		`SELECT status, archived_at FROM tasks WHERE id = ?`, taskID).
		Scan(&status, &archivedAt); err != nil {
		return "", err
	}
	var done, total int
	if err := h.DB.QueryRow(`
		SELECT COALESCE(SUM(checkboxes_done),0), COALESCE(SUM(checkboxes_total),0)
		FROM epic_phases WHERE workspace_task_id = ?`, taskID).
		Scan(&done, &total); err != nil {
		return "", err
	}
	// The lifecycle response and the list must never disagree about the same plan,
	// so this walks the SAME completion gate the list does rather than deriving
	// "done" from the checkbox rollup alone.
	allComplete, err := h.phasesAllComplete(taskID)
	if err != nil {
		return "", err
	}
	working, err := h.planWorkingRow(taskID)
	if err != nil {
		return "", err
	}
	return planStatus(archivedAt.Valid, status, done, total, allComplete, working), nil
}

// phasesAllComplete reports whether every phase of a plan passes the completion
// gate (phasegate.Check). One row per phase rather than a clever SQL predicate:
// the gate is Go, and a SQL copy of it is exactly the second implementation this
// package is trying not to have.
func (h *Handler) phasesAllComplete(taskID int64) (bool, error) {
	closureRequired := phasegate.ClosureGateEnabled()
	rows, err := h.DB.Query(`
		SELECT e.checkboxes_done, e.checkboxes_total,
		       COALESCE(e.verify_mode,''), COALESCE(e.verify_verdict,''),
		       COALESCE(e.completion_report,''), e.run_ended_at IS NOT NULL,
		       e.run_started_at IS NOT NULL,
		       COALESCE(bt.board_column,''), bt.archived_at IS NOT NULL,
		       `+phasegate.ReviewHoldSQL+`, e.legacy_review, `+phasegate.ReviewDecisionSQL+`,
		       COALESCE(e.tdd_mode, 'off'), COALESCE(e.tdd_verdict, ''), `+phasegate.TDDDecisionSQL+`,
		       e.verify_accepted_at IS NOT NULL
		  FROM epic_phases e
		  LEFT JOIN tasks bt ON bt.id = e.activated_board_task_id
		 WHERE e.workspace_task_id = ?`, taskID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	all := true
	for rows.Next() {
		var (
			done, total         int
			verifyMode, verdict string
			report              string
			ran, dispatched     bool
			boardCol            string
			archived            bool
			reviewHold          string
			legacyReview        bool
			reviewDecision      string
			tddMode, tddVerdict string
			tddDecision         string
			verifyAccepted      bool
		)
		if err := rows.Scan(&done, &total, &verifyMode, &verdict, &report, &ran, &dispatched, &boardCol, &archived,
			&reviewHold, &legacyReview, &reviewDecision, &tddMode, &tddVerdict, &tddDecision, &verifyAccepted); err != nil {
			return false, err
		}
		in := phasegate.Input{
			CriteriaDone:     done,
			CriteriaTotal:    total,
			VerifyMode:       verifyMode,
			VerifyVerdict:    verdict,
			VerifyAccepted:   verifyAccepted,
			LegacyDone:       boardCol == "done" || archived,
			CompletionReport: report,
			Ran:              ran,
			Dispatched:       dispatched,
			ClosureRequired:  closureRequired,
			ReviewHold:       reviewHold,
			LegacyReview:     legacyReview,
			TDDMode:          tddMode,
			TDDVerdict:       tddVerdict,
		}
		in.ReviewDecisionOpen, in.ReviewAccepted = phasegate.ParseReviewDecision(reviewDecision)
		in.TDDDecisionOpen, in.TDDAccepted = phasegate.ParseTDDDecision(tddDecision)
		if phasegate.Check(in).HoldsPlanBack(in) {
			all = false
		}
	}
	return all, rows.Err()
}

// rewriteCardReadme applies edit to <taskDir>/README.md, backing the current
// file up under <taskDir>/.backups/<ts>/ first (writePlanDocFile — the same
// backup contract as the plan-doc editor). A missing README is created from
// the edit of an empty string (tolerant cards exist; parseCard must keep
// parsing ours afterwards).
func rewriteCardReadme(taskDir string, edit func(string) string) error {
	readme := filepath.Join(taskDir, "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	_, err = writePlanDocFile(readme, edit(string(raw)))
	return err
}

// upsertCardStatus sets the README status-line value, inserting a fresh
// `- **Status**: <v>` after the H1 (or at the top) when no status line exists.
// The inserted label is the canonical one every writer uses (agent-work.sh init,
// taskdir.cardReadme) and every reader accepts (the core SessionStart hooks,
// agent-work.sh, wsingest). An existing line keeps whichever label it has: a
// legacy **Статус** card is edited, never re-spelled.
func upsertCardStatus(text, status string) string {
	if cardStatusRe.MatchString(text) {
		return cardStatusRe.ReplaceAllString(text, "${1}"+status)
	}
	line := "- **Status**: " + status
	if loc := cardH1Re.FindStringIndex(text); loc != nil {
		return text[:loc[1]] + "\n\n" + line + text[loc[1]:]
	}
	return line + "\n" + text
}

// moveTaskZone renames <ws>/workspace/<from>/YYYY/MM/DD/<slug> to the
// mirrored path under <to>/ (date segment preserved — external_id stays
// stable) and prunes the now-empty DD → MM → YYYY parents left behind.
// Workspace layout only: a specs/NNN-slug/ plan never moves (lifecycleSpecs).
func moveTaskZone(taskDir, from, to string) (string, error) {
	// slug → DD → MM → YYYY → zone root.
	zoneRoot := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(taskDir))))
	if filepath.Base(zoneRoot) != from {
		return "", fmt.Errorf("task dir %s is not under a %s/ zone", taskDir, from)
	}
	rel, err := filepath.Rel(zoneRoot, taskDir) // YYYY/MM/DD/slug
	if err != nil {
		return "", err
	}
	dest := filepath.Join(filepath.Dir(zoneRoot), to, rel)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(taskDir, dest); err != nil {
		return "", err
	}
	// Prune empty date parents (os.Remove refuses non-empty dirs — that stop
	// condition IS the guard, mirroring agent-work.sh's rmdir chain).
	for p := filepath.Dir(taskDir); strings.HasPrefix(p, zoneRoot+string(os.PathSeparator)); p = filepath.Dir(p) {
		if err := os.Remove(p); err != nil {
			break
		}
	}
	return dest, nil
}
