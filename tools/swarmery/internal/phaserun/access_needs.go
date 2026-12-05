package phaserun

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// Access needs (phase-state-one-place, phase 7). An access-error stop names what
// a HUMAN has to do before a re-run can get further — log in, check something the
// sandbox cannot reach, wait for a change elsewhere to merge — as the block's
// `needs:` list (mdfence.StopNeed). The list rides on the stop decision's
// guard_json (StopPayload.Needs), so no column was added.
//
// The operator marks each need done (MarkNeed; an operator-check needs a note
// saying what they saw); landpoll marks an external need done itself once the
// change request its ref names merged (MarkNeedByProvider). The mark that closes
// the last need answers the decision `access-restored` through the same writer a
// manual answer uses (writeStopAnswer): the `D-n` line lists what was done, and
// the next run's prompt carries it as `Decision D-n: …`. Nothing starts on its
// own — retry becomes the phase's next action and the operator presses it.
//
// The executor never receives the operator's credentials, and the daemon never
// runs a need's command: it is text the operator runs themself.

// Who closed a need (AccessNeed.DoneBy).
const (
	NeedDoneByOperator = "operator"
	NeedDoneByProvider = "provider"
)

// MaxNeedNoteLen bounds an operator-check's note, in characters.
const MaxNeedNoteLen = 4000

// Access-need errors, mapped to HTTP by the API.
var (
	// ErrNeedNotFound: the decision carries no need at that index (404).
	ErrNeedNotFound = errors.New("access need not found")
	// ErrNeedNoteRequired: an operator-check marked done without a note (400).
	ErrNeedNoteRequired = errors.New("an operator-check needs a note saying what you saw")
	// ErrNeedNoteTooLong: the note is longer than MaxNeedNoteLen (400).
	ErrNeedNoteTooLong = errors.New("note is too long")
	// ErrDecisionClosed: the decision was already answered, so an open need on it
	// can no longer be marked (409).
	ErrDecisionClosed = errors.New("the decision is already answered")
)

// MarkNeed marks need index of the stop decision decisionID (phase phaseID of
// plan taskID) done by the operator, with note — required, non-empty, for an
// operator-check. Idempotent: a need already done is left as it is (200, no
// change). When the mark closes the decision's last open need the decision is
// answered access-restored. Returns the decision as it stands after the mark.
//
// ErrDecisionNotFound: no such decision on this phase. ErrNeedNotFound: not a
// stop decision, or no need at index. ErrDecisionClosed: the decision was
// answered while this need was still open. ErrNeedNoteRequired /
// ErrNeedNoteTooLong: the note.
func MarkNeed(db *sql.DB, taskID, phaseID int64, decisionID string, index int, note string, now time.Time) (store.Decision, error) {
	answerMu.Lock()
	defer answerMu.Unlock()
	d, err := store.GetTaskDecision(db, taskID, decisionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (d.PhaseID == nil || *d.PhaseID != phaseID)) {
		return store.Decision{}, ErrDecisionNotFound
	}
	if err != nil {
		return store.Decision{}, err
	}
	if d.Source != store.DecisionSourceStop {
		return store.Decision{}, ErrNeedNotFound
	}
	return markNeed(db, d, index, note, NeedDoneByOperator, now)
}

// MarkNeedByProvider marks need index of the decision with row id decisionRowID
// done by the code host: landpoll read the change request ref names as merged.
// ref must still be that need's ref (the row may have been refreshed by a new
// stop since it was listed); changed is false when nothing was marked.
func MarkNeedByProvider(db *sql.DB, decisionRowID int64, index int, ref string, now time.Time) (changed bool, err error) {
	answerMu.Lock()
	defer answerMu.Unlock()
	d, err := store.GetDecision(db, decisionRowID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rec := decodeStopRecord(d.GuardJSON)
	if d.Source != store.DecisionSourceStop || d.Status != store.DecisionUndecided || rec.Stop == nil ||
		index < 0 || index >= len(rec.Stop.Needs) {
		return false, nil
	}
	n := rec.Stop.Needs[index]
	if n.Kind != mdfence.StopNeedExternal || n.Ref != ref || n.Done() {
		return false, nil
	}
	if _, err := markNeed(db, d, index, "", NeedDoneByProvider, now); err != nil {
		return false, err
	}
	return true, nil
}

// markNeed is MarkNeed's body for a loaded stop decision d. The caller holds
// answerMu. The need's done state is stored first (guarded on the decision still
// being undecided); then, when every need is done and the decision is still
// open, the decision is answered access-restored. A doc write that fails leaves
// the decision open with every need done — the next mark of any need (an
// idempotent one) answers it again.
func markNeed(db *sql.DB, d store.Decision, index int, note, by string, now time.Time) (store.Decision, error) {
	rec := decodeStopRecord(d.GuardJSON)
	if rec.Stop == nil || index < 0 || index >= len(rec.Stop.Needs) {
		return store.Decision{}, ErrNeedNotFound
	}
	if n := &rec.Stop.Needs[index]; !n.Done() {
		if d.Status != store.DecisionUndecided {
			return store.Decision{}, ErrDecisionClosed
		}
		if utf8.RuneCountInString(note) > MaxNeedNoteLen {
			return store.Decision{}, ErrNeedNoteTooLong
		}
		note = flatten(note)
		if by == NeedDoneByOperator && n.Kind == mdfence.StopNeedOperatorCheck && note == "" {
			return store.Decision{}, ErrNeedNoteRequired
		}
		n.DoneAt = now.UTC().Format(time.RFC3339)
		n.DoneBy = by
		n.Note = note
		raw, err := json.Marshal(rec)
		if err != nil {
			return store.Decision{}, err
		}
		res, err := db.Exec(`UPDATE phase_decisions SET guard_json = ? WHERE id = ? AND status = ?`,
			string(raw), d.ID, store.DecisionUndecided)
		if err != nil {
			return store.Decision{}, err
		}
		if k, err := res.RowsAffected(); err != nil {
			return store.Decision{}, err
		} else if k != 1 {
			return store.Decision{}, ErrDecisionClosed
		}
		d.GuardJSON = string(raw)
	}
	if d.Status != store.DecisionUndecided || !allNeedsDone(rec.Stop.Needs) {
		return store.GetDecision(db, d.ID)
	}
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ?`, d.PhaseID).Scan(&docPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Decision{}, ErrDecisionNotFound
		}
		return store.Decision{}, err
	}
	return writeStopAnswer(db, d, rec, docPath, mdfence.StopOptionAccessRestored, accessRestoredAnswer(rec.Stop.Needs), now)
}

// allNeedsDone reports whether needs is non-empty and every one is done.
func allNeedsDone(needs []AccessNeed) bool {
	if len(needs) == 0 {
		return false
	}
	for _, n := range needs {
		if !n.Done() {
			return false
		}
	}
	return true
}

// accessRestoredAnswer is the daemon's answer once every need is done:
//
//	access-restored: login «…» done; check «…»: <note>; external «…» merged
//
// — what the `D-n` line records and the next run's prompt repeats, so the
// executor learns what changed (the operator-check notes above all).
func accessRestoredAnswer(needs []AccessNeed) string {
	parts := make([]string, 0, len(needs))
	for _, n := range needs {
		label := "«" + flatten(n.Label) + "»"
		switch n.Kind {
		case mdfence.StopNeedLogin:
			parts = append(parts, "login "+label+" done")
		case mdfence.StopNeedOperatorCheck:
			p := "check " + label
			if n.Note != "" {
				p += ": " + flatten(n.Note)
			} else {
				p += " done"
			}
			parts = append(parts, p)
		case mdfence.StopNeedExternal:
			if n.DoneBy == NeedDoneByProvider {
				parts = append(parts, "external "+label+" merged")
			} else {
				parts = append(parts, "external "+label+" done")
			}
		default:
			parts = append(parts, n.Kind+" "+label+" done")
		}
	}
	return mdfence.StopOptionAccessRestored + ": " + strings.Join(parts, "; ")
}

// toAccessNeeds is the stored form of a block's vetted needs, all open.
func toAccessNeeds(needs []mdfence.StopNeed) []AccessNeed {
	if len(needs) == 0 {
		return nil
	}
	out := make([]AccessNeed, 0, len(needs))
	for _, n := range needs {
		out = append(out, AccessNeed{Kind: n.Kind, Label: n.Label, Command: n.Command, Ref: n.Ref})
	}
	return out
}

// carryNeeds is the needs a (re)raised stop decision stores: the block's, with
// the done state of the identical need (same kind, label, command and ref) on
// the phase's still-open stop decision carried over — the row UpsertStopDecision
// is about to refresh — so a re-run that stops on the same wall does not undo
// what the operator already marked. Best-effort: an unreadable row carries
// nothing.
func (s *Service) carryNeeds(taskID, phaseID int64, needs []mdfence.StopNeed) []AccessNeed {
	out := toAccessNeeds(needs)
	if len(out) == 0 {
		return out
	}
	var guardJSON string
	if err := s.DB.QueryRow(`SELECT COALESCE(guard_json, '{}') FROM phase_decisions
		 WHERE workspace_task_id = ? AND phase_id = ? AND source = ? AND status = ?
		 ORDER BY seq DESC, id DESC LIMIT 1`, taskID, phaseID, store.DecisionSourceStop, store.DecisionUndecided).
		Scan(&guardJSON); err != nil {
		return out
	}
	prev := StopFromJSON(guardJSON)
	if prev == nil {
		return out
	}
	for i := range out {
		for _, p := range prev.Needs {
			if p.Done() && p.Kind == out[i].Kind && p.Label == out[i].Label && p.Command == out[i].Command && p.Ref == out[i].Ref {
				out[i].DoneAt, out[i].DoneBy, out[i].Note = p.DoneAt, p.DoneBy, p.Note
				break
			}
		}
	}
	return out
}

// OpenNeed is one open external need landpoll may resolve: the decision row it
// rides on, the phase, the need's index and its change-request URL.
type OpenNeed struct {
	DecisionRowID int64
	TaskID        int64
	PhaseID       int64
	Index         int
	Ref           string
}

// OpenExternalNeeds lists the open external needs of every open stop decision
// whose phase is not running (a running executor edits its own doc; the
// auto-answer waits for it to finish). Rows are read to the end before decoding.
func OpenExternalNeeds(db *sql.DB) ([]OpenNeed, error) {
	rows, err := db.Query(`
		SELECT d.id, d.workspace_task_id, d.phase_id, COALESCE(d.guard_json, '{}')
		  FROM phase_decisions d
		  JOIN epic_phases e ON e.id = d.phase_id
		 WHERE d.source = ? AND d.status = ? AND COALESCE(e.run_state, '') <> 'running'
		 ORDER BY d.id`, store.DecisionSourceStop, store.DecisionUndecided)
	if err != nil {
		return nil, fmt.Errorf("phaserun: open access needs: %w", err)
	}
	type row struct {
		id, task, phase int64
		guard           string
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.task, &r.phase, &r.guard); err != nil {
			rows.Close()
			return nil, fmt.Errorf("phaserun: open access needs: %w", err)
		}
		all = append(all, r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []OpenNeed
	for _, r := range all {
		st := StopFromJSON(r.guard)
		if st == nil {
			continue
		}
		for i, n := range st.Needs {
			if n.Kind == mdfence.StopNeedExternal && !n.Done() && n.Ref != "" {
				out = append(out, OpenNeed{DecisionRowID: r.id, TaskID: r.task, PhaseID: r.phase, Index: i, Ref: n.Ref})
			}
		}
	}
	return out, nil
}
