package landpoll

// The autopilot merge pass (plan 099, AD-5, AD-7, D-1, SC-6).
//
// On a plan whose autopilot switch is on, the daemon merges a phase's change
// request itself — and only when every gate holds: verify, review and test-first
// each pass or off, the change request open, not a draft and its CI success or
// none, no run holding the phase's slot, no decision open on the phase, and a
// head commit to pin the merge to. Pending is never green; anything red or still
// running leaves the phase as it is, and the next tick looks again. The merge is
// pinned to the head the gates judged (MergeRequest.HeadSHA: `gh pr merge
// --match-head-commit`, `glab mr merge --sha`), never forced, never with admin
// rights, and recorded through AutoMergeHooks.RecordMerge as an `(auto: merge)`
// decision line in the phase doc.
//
// The method follows the stack. A dependent phase starts before its dependency
// merges, on top of the dependency's run branch (phaserun/base.go). A squash of
// that dependency puts its content on the base and none of its commits, so the
// dependent's change request — which still carries those commits — conflicts
// in every file the dependency added and the dependent edited. So a phase that
// another run branch is built on (AutoMergeHooks.StackedOn) is merged with a
// merge commit, which keeps its commits in the base's history and the
// dependent's change request clean; a phase nothing is built on is squashed, as
// before.
//
// The pass judges only a status read in the same tick (RunOnce) or the same
// click (RefreshOne): a stored status from an earlier tick may predate a push.
// It never writes landing_state — store remains its one writer, and the next
// status read flips the phase to merged as it does for a merge made by hand. A
// refused merge stores nothing but, for a conflict or the host's merge rules,
// the refusal on landing_error (the phase page shows it); every refusal is
// logged once per phase and cause, and the merge is tried again on the next
// tick.
//
// A conflict is the exception to "tried again": no later tick can clear it, so
// it is handed to the operator as a decision on the phase
// (AutoMergeHooks.RaiseMergeConflict). The open decision holds the merge
// (MergeReady), and the operator's answer lets the next tick try once more.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// AutoMergeHooks is the phaserun side of the autopilot merge pass (production:
// *phaserun.Service). An interface so this package does not import phaserun.
type AutoMergeHooks interface {
	// AutopilotOn reports whether the plan's autopilot switch is on.
	AutopilotOn(taskID int64) (bool, error)
	// PhaseGreen reports whether the phase's verify, review and test-first
	// gates are each pass or off, and why not when they are not.
	PhaseGreen(phaseID int64) (green bool, why string, err error)
	// RunLive reports whether a run, re-verification or review holds the
	// phase's slot.
	RunLive(phaseID int64) bool
	// OpenDecisions counts the phase's decisions still waiting for an answer.
	OpenDecisions(phaseID int64) (int, error)
	// HeadSHA is the commit the gates judged — the one the merge is pinned to;
	// "" when there is none.
	HeadSHA(phaseID int64) (string, error)
	// RecordMerge records the merge as an `(auto: merge)` decision of the phase.
	RecordMerge(phaseID int64, headSHA string) error
	// StackedOn reports whether the run branch of another phase of the plan,
	// not yet merged, is built on headSHA — a phase whose merge must keep its
	// commits (a merge commit, not a squash).
	StackedOn(phaseID int64, headSHA string) (bool, error)
	// RaiseMergeConflict opens the operator's decision for a merge the host
	// refused because the change request conflicts with its base; detail is the
	// host's redacted answer.
	RaiseMergeConflict(phaseID int64, detail string) error
}

// MergeMethod is the method the pass merges a phase with: a merge commit when
// another run branch is built on the phase's head, a squash otherwise. Pure.
func MergeMethod(stackedOn bool) string {
	if stackedOn {
		return repoprovider.MergeCommit
	}
	return repoprovider.MergeSquash
}

// MergeInput is everything MergeReady judges, for one phase with an open change
// request.
type MergeInput struct {
	// Autopilot: the plan's autopilot switch is on.
	Autopilot bool
	// Status is the change request's status, read in this tick.
	Status repoprovider.ChangeStatus
	// Green / GreenReason: AutoMergeHooks.PhaseGreen.
	Green       bool
	GreenReason string
	// RunLive: a run holds the phase's slot.
	RunLive bool
	// OpenDecisions: decisions on the phase waiting for an answer.
	OpenDecisions int
	// HeadSHA: the commit the merge would be pinned to.
	HeadSHA string
}

// MergeReady reports whether the pass may merge: every condition holds. When
// one does not, ok is false and why names the first that fails. Pure.
func MergeReady(in MergeInput) (ok bool, why string) {
	switch {
	case !in.Autopilot:
		return false, "the plan's autopilot is off"
	case in.Status.State != repoprovider.StateOpen:
		state := strings.TrimSpace(in.Status.State)
		if state == "" {
			state = "not read"
		}
		return false, "the change request is " + state + ", not open"
	case in.Status.Draft:
		return false, "the change request is a draft"
	}
	switch in.Status.CI {
	case repoprovider.CISuccess, repoprovider.CINone:
	case repoprovider.CIFailure:
		return false, "CI failed"
	case repoprovider.CIPending:
		return false, "CI is still running"
	default:
		return false, fmt.Sprintf("CI status is unknown (%q)", in.Status.CI)
	}
	switch {
	case !in.Green:
		why := strings.TrimSpace(in.GreenReason)
		if why == "" {
			why = "no reason given"
		}
		return false, "the phase's gates are not green: " + why
	case in.RunLive:
		return false, "a run holds the phase's slot"
	case in.OpenDecisions > 0:
		return false, fmt.Sprintf("%d decision(s) open on the phase", in.OpenDecisions)
	case strings.TrimSpace(in.HeadSHA) == "":
		return false, "there is no judged head commit to pin the merge to"
	}
	return true, ""
}

// landing_error codes of a merge the host refused (stamped like a failed status
// read's: "<code>: <redacted detail>").
const (
	CodeMergeConflict = "merge-conflict"
	CodeMergeBlocked  = "merge-blocked"
)

// DefaultAutoMergeMax caps the phases one pass judges.
const DefaultAutoMergeMax = DefaultCleanupMax

// autoMergeWhere selects the pass's candidates over selectColumns: a change
// request open, a plan not archived whose autopilot switch is on.
const autoMergeWhere = `
	  JOIN plan_autopilot a ON a.workspace_task_id = e.workspace_task_id AND a.enabled = 1
	 WHERE e.landing_state = ? AND t.archived_at IS NULL`

// noteFresh records r's status for the merge pass when it was read successfully
// in this tick and the phase is still pr_open after the read.
func noteFresh(fresh map[int64]repoprovider.ChangeStatus, r phaseRow, res pollResult) {
	if res.readErr == nil && res.state == StatePROpen && res.status.State != "" {
		fresh[r.phaseID] = res.status
	}
}

// autoMergePass judges, and merges when ready, up to DefaultAutoMergeMax pr_open
// phases of autopilot plans whose status was read in this tick (fresh). merged
// counts the merges the host accepted; err is a store failure or ctx ending.
func (p *Poller) autoMergePass(ctx context.Context, fresh map[int64]repoprovider.ChangeStatus, dets map[string]detection) (merged int, err error) {
	if p.AutoMerge == nil || len(fresh) == 0 {
		return 0, nil
	}
	ids := make([]string, 0, len(fresh))
	args := []any{StatePROpen}
	for id := range fresh {
		ids = append(ids, "?")
		args = append(args, id)
	}
	args = append(args, DefaultAutoMergeMax)
	rows, err := p.selectRows(ctx, "autopilot merge candidates", selectColumns+autoMergeWhere+`
		   AND e.id IN (`+strings.Join(ids, ", ")+`)
		 ORDER BY e.id
		 LIMIT ?`, args...)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return merged, err
		}
		ok, err := p.autoMergeOne(ctx, r, fresh[r.phaseID], dets)
		if err != nil {
			return merged, err
		}
		if ok {
			merged++
		}
	}
	return merged, nil
}

// autoMergeRefreshed runs the merge pass over the status a refresh just read
// (RefreshOne) and, when the host accepted the merge, reads the change request
// again so the click answers with what the merge did. A re-read that fails
// leaves the click's own read standing (poll stamped the failure on the phase).
func (p *Poller) autoMergeRefreshed(ctx context.Context, phaseID int64, res pollResult, dets map[string]detection) (pollResult, error) {
	fresh := map[int64]repoprovider.ChangeStatus{}
	noteFresh(fresh, phaseRow{phaseID: phaseID}, res)
	merged, err := p.autoMergePass(ctx, fresh, dets)
	if err != nil || merged == 0 {
		return res, err
	}
	again, err := scanRow(p.DB.QueryRowContext(ctx, selectColumns+` WHERE e.id = ?`, phaseID))
	if err != nil {
		return res, fmt.Errorf("landpoll: reload phase %d after its merge: %w", phaseID, err)
	}
	if again.landingState != StatePROpen {
		return res, nil
	}
	after, err := p.poll(ctx, again, dets)
	if err != nil {
		return res, err
	}
	if after.readErr != nil {
		return res, nil
	}
	return after, nil
}

// autoMergeOne judges one candidate and merges it when MergeReady says so. The
// run slot and the open decisions are asked twice: once with the rest of the
// gate, and again immediately before the merge call, so a run or a question that
// arrives while the gate is read stops the merge. A hook that cannot answer
// skips the phase for this tick (logged once). merged is true only when the host
// accepted the merge; err is a store failure.
func (p *Poller) autoMergeOne(ctx context.Context, r phaseRow, st repoprovider.ChangeStatus, dets map[string]detection) (merged bool, err error) {
	h := p.AutoMerge
	in := MergeInput{Status: st}
	if in.Autopilot, err = h.AutopilotOn(r.taskID); err != nil {
		p.logMergeOnce(r, "autopilot-unreadable", "the autopilot switch could not be read: %v", err)
		return false, nil
	}
	in.RunLive = h.RunLive(r.phaseID)
	if in.OpenDecisions, err = h.OpenDecisions(r.phaseID); err != nil {
		p.logMergeOnce(r, "decisions-unreadable", "its open decisions could not be read: %v", err)
		return false, nil
	}
	if in.Green, in.GreenReason, err = h.PhaseGreen(r.phaseID); err != nil {
		p.logMergeOnce(r, "gates-unreadable", "its gates could not be read: %v", err)
		return false, nil
	}
	if in.HeadSHA, err = h.HeadSHA(r.phaseID); err != nil {
		p.logMergeOnce(r, "head-unreadable", "its head commit could not be read: %v", err)
		return false, nil
	}
	in.HeadSHA = strings.TrimSpace(in.HeadSHA)
	if ok, why := MergeReady(in); !ok {
		p.logMergeOnce(r, "wait/"+why, "the autopilot merge waits: %s", why)
		return false, nil
	}

	prov, target, kind, err := p.resolve(ctx, r, dets)
	if err != nil {
		code, detail := Classify(err)
		p.logMergeOnce(r, "resolve/"+code, "the autopilot merge could not reach the host: %s: %s", code, detail)
		return false, nil
	}
	// Read-before-merge: a run or a question that arrived since the gate was
	// read holds the merge.
	if h.RunLive(r.phaseID) {
		p.logMergeOnce(r, "race/run", "the autopilot merge waits: a run took the phase's slot")
		return false, nil
	}
	if n, err := h.OpenDecisions(r.phaseID); err != nil || n > 0 {
		p.logMergeOnce(r, "race/decision", "the autopilot merge waits: a decision opened on the phase")
		return false, nil
	}
	// Asked last, right before the merge: a dependent that was stacked on this
	// head a moment ago still decides the method.
	stacked, err := h.StackedOn(r.phaseID, in.HeadSHA)
	if err != nil {
		p.logMergeOnce(r, "stack-unreadable", "whether another phase is built on its branch could not be read: %v", err)
		return false, nil
	}
	method := MergeMethod(stacked)
	ref := repoprovider.ChangeRef{URL: r.url, Number: r.number, Provider: kind}
	if mergeErr := prov.Merge(ctx, target, ref, repoprovider.MergeRequest{HeadSHA: in.HeadSHA, Method: method}); mergeErr != nil {
		return false, p.mergeRefused(r, mergeErr)
	}
	p.logf("landpoll: phase %d (task %d) auto-merged %s at %s (%s)", r.phaseID, r.taskID, changeLabel(r), in.HeadSHA, method)
	if err := h.RecordMerge(r.phaseID, in.HeadSHA); err != nil {
		// The merge stands; only its doc line is missing. The operator sees the
		// merge on the host and in the phase's landing.
		p.logf("landpoll: phase %d (task %d) auto-merged at %s, but recording the merge failed: %v", r.phaseID, r.taskID, in.HeadSHA, err)
	}
	return true, nil
}

// mergeRefused handles a merge the host refused: logged once per phase and
// cause; a conflict or the host's merge rules are also stamped on landing_error
// — "<code>: <redacted detail>", the shape of a failed status read — so the
// phase page shows why the autopilot is not merging. A conflict also becomes
// the operator's decision (AutoMergeHooks.RaiseMergeConflict): a decision that
// could not be raised is logged, and the next tick's refusal raises it again.
// The error returned is a store failure.
func (p *Poller) mergeRefused(r phaseRow, mergeErr error) error {
	cause, detail := mergeCause(mergeErr)
	p.logMergeOnce(r, "refused/"+cause, "the host refused the autopilot merge (%s): %s", cause, detail)
	var code string
	switch {
	case errors.Is(mergeErr, repoprovider.ErrMergeConflict):
		code = CodeMergeConflict
	case errors.Is(mergeErr, repoprovider.ErrMergeBlocked):
		code = CodeMergeBlocked
	default:
		return nil
	}
	msg := code + ": " + detail
	out, err := p.DB.Exec(`UPDATE epic_phases SET landing_error = ? WHERE id = ? AND landing_state = ?`,
		msg, r.phaseID, StatePROpen)
	if err != nil {
		return fmt.Errorf("landpoll: stamp merge refusal on phase %d: %w", r.phaseID, err)
	}
	if n, _ := out.RowsAffected(); n > 0 && (!r.landingError.Valid || r.landingError.String != msg) {
		p.publish(r.taskID)
	}
	if code == CodeMergeConflict {
		if rerr := p.AutoMerge.RaiseMergeConflict(r.phaseID, detail); rerr != nil {
			p.logf("landpoll: phase %d (task %d): the merge conflict was not handed to the operator: %v", r.phaseID, r.taskID, rerr)
		}
	}
	return nil
}

// mergeCause names a refused merge for the log key: the ErrMerge* sentinel it
// carries, else Classify's code; detail is Classify's redacted detail.
func mergeCause(err error) (cause, detail string) {
	code, detail := Classify(err)
	for _, s := range []struct {
		err  error
		name string
	}{
		{repoprovider.ErrMergeConflict, CodeMergeConflict},
		{repoprovider.ErrMergeBlocked, CodeMergeBlocked},
		{repoprovider.ErrMergeHeadMoved, "merge-head-moved"},
		{repoprovider.ErrMergeDraft, "merge-draft"},
		{repoprovider.ErrMergeClosed, "merge-closed"},
	} {
		if errors.Is(err, s.err) {
			return s.name, detail
		}
	}
	return code, detail
}

// changeLabel names r's change request in a log line.
func changeLabel(r phaseRow) string {
	if r.url != "" {
		return r.url
	}
	return fmt.Sprintf("#%d", r.number)
}

// logMergeOnce logs a line about r's autopilot merge once per phase and key, so
// a phase that waits on the same thing for days logs it once, not every tick.
func (p *Poller) logMergeOnce(r phaseRow, key, format string, args ...any) {
	k := fmt.Sprintf("%d/%s", r.phaseID, key)
	p.mergeLogMu.Lock()
	if p.mergeLogged == nil {
		p.mergeLogged = map[string]struct{}{}
	}
	_, seen := p.mergeLogged[k]
	if !seen {
		p.mergeLogged[k] = struct{}{}
	}
	p.mergeLogMu.Unlock()
	if seen {
		return
	}
	p.logf("landpoll: phase %d (task %d): "+format, append([]any{r.phaseID, r.taskID}, args...)...)
}
