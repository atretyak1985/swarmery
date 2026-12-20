package phaserun

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Copy-back merge (proportional quality gates, phase 15). The executor edits a
// copy of the phase doc lent into its worktree; every copy-back used to write
// that copy over the workspace doc whole, erasing what the operator — or the
// daemon, answering a decision during a continuation — wrote there meanwhile.
//
// A run now keeps the text both sides last agreed on (docReturn.base): the doc
// as it was lent, then what each copy-back took from the lent copy. While the
// workspace doc still equals it the copy-back is byte for byte what it always
// was. Once it moved, the copy-back is wsingest.MergeReturned: per section, each
// side's change survives. When both sides changed the same section differently,
// nothing is written, the returned text is kept under <db dir>/returns/, and the
// operator answers a doc-conflict decision: take-run or keep-workspace.
//
// The base lives in the run's memory only. A run adopted after a daemon restart
// (adopt.go) has none and returns its doc the way it always did.

// Doc-conflict decision options, in the order the operator sees them.
const (
	// DocConflictOptionTakeRun writes the run's returned text over the
	// workspace doc.
	DocConflictOptionTakeRun = "take-run"
	// DocConflictOptionKeepWorkspace discards the returned text; its ticks are
	// applied where a criterion's label matches.
	DocConflictOptionKeepWorkspace = "keep-workspace"
)

// DocConflictOptions are the option ids a doc-conflict decision offers.
var DocConflictOptions = []string{DocConflictOptionTakeRun, DocConflictOptionKeepWorkspace}

// docConflictSource is the doc line's source tuple of a doc-conflict answer.
const docConflictSource = "stop: doc-conflict"

// EventDocMerge is the run_events kind of a copy-back that had to merge: its
// detail is the wsingest.MergeResult as JSON (outcome merged or conflict, the
// conflicting sections, the dropped criteria).
const EventDocMerge = "doc_merge"

// docConflictRecord is a doc-conflict decision's guard_json. DocConflict comes
// first so the marker reads exactly as store.DecisionDocConflictMarker.
type docConflictRecord struct {
	DocConflict bool     `json:"docConflict"`
	Sections    []string `json:"sections"`
	// Returned is the file the run's returned text was saved to; "" when it
	// could not be saved (take-run is then refused).
	Returned string `json:"returned"`
	Session  string `json:"session,omitempty"`
}

// docReturn is one run's copy-back state across its copy-backs.
type docReturn struct {
	// base is what the workspace doc and the lent copy last agreed on; "" when
	// unknown (the lend failed), which keeps today's copy-back.
	base string
}

// copyBack returns the lent doc under the doc's lock (worktree.ReturnPlanDocWith)
// with the run's freeze transform and the merge, and reports whether it
// conflicted. Called by returnDocNow.
func (s *Service) copyBack(phaseID int64, info phaseInfo, sessionUUID, wtPath, docRel string, freeze *criteriaFreeze, dr *docReturn) (conflict bool) {
	unlock := lockDoc(info.DocPath)
	defer unlock()
	opts := worktree.ReturnOpts{}
	if freeze != nil {
		opts = freeze.opts(info.DocPath)
	}
	// What the copy-back took from the lent copy, after the freeze: the next
	// copy-back's base. Wrapping Transform keeps the text byte for byte.
	returned, read := "", false
	inner := opts.Transform
	opts.Transform = func(text string) string {
		if inner != nil {
			text = inner(text)
		}
		returned, read = text, true
		return text
	}
	var res wsingest.MergeResult
	merged := false
	if dr.base != "" {
		opts.Base = dr.base
		opts.Merge = func(base, workspace, ret string) (string, bool) {
			out, r := wsingest.MergeReturned(base, workspace, ret)
			res, merged = r, true
			return out, r.Outcome != wsingest.MergeConflict
		}
	}
	what := fmt.Sprintf("phaserun phase=%d", phaseID)
	_, err := worktree.ReturnPlanDocLoggedWith(what, wtPath, docRel, info.DocPath, opts)
	if freeze != nil {
		freeze.record(s, phaseID, sessionUUID)
	}
	switch {
	case errors.Is(err, worktree.ErrDocConflict):
		log.Printf("warning: phaserun: phase=%d copy-back conflict in %s: the workspace doc is left as it is",
			phaseID, strings.Join(res.Conflicts, ", "))
		s.recordDocMerge(phaseID, sessionUUID, res)
		s.raiseDocConflict(phaseID, info, sessionUUID, returned, res)
		return true
	case err == nil && read:
		// Not the doc the copy-back wrote: a merged write also holds the
		// workspace's edits, which the lent copy never saw — measured against
		// it, the next copy-back would read them as the executor deleting them.
		dr.base = returned
		if merged {
			log.Printf("phaserun: phase=%d copy-back merged with edits made during the run (dropped criteria: %v)",
				phaseID, res.Dropped)
			s.recordDocMerge(phaseID, sessionUUID, res)
		}
	}
	return false
}

// recordDocMerge writes the copy-back's merge outcome on the run. Best-effort.
func (s *Service) recordDocMerge(phaseID int64, sessionUUID string, res wsingest.MergeResult) {
	raw, err := json.Marshal(res)
	if err != nil {
		return
	}
	runcore.RecordRunEvent(s.DB, Engine, phaseID, sessionUUID, EventDocMerge, 0, string(raw), s.ts())
}

// docConflictQuestion is the decision's question for the conflicting sections.
func docConflictQuestion(sections []string) string {
	return "The phase doc was edited during the run in the same section" + plural2(len(sections)) + " as the run's copy: " +
		strings.Join(sections, ", ") + ". Take the run's doc (your edits there are lost) or keep the workspace doc " +
		"(the run's criteria ticks are applied where the labels match)?"
}

func plural2(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// returnsDir is where a conflicting copy-back's returned text is kept: the
// directory beside the daemon's database, or the temp dir for an in-memory one.
func (s *Service) returnsDir() string {
	dir := ""
	if s.DB != nil {
		var (
			seq        int
			name, file string
		)
		if err := s.DB.QueryRow(`PRAGMA database_list`).Scan(&seq, &name, &file); err == nil && file != "" {
			dir = filepath.Dir(file)
		}
	}
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "returns")
}

// saveReturned writes the run's returned text to
// <returnsDir>/phase-<id>-<session>.md, replacing an earlier one of the same run
// (a later conflicting copy-back holds the newer text).
func (s *Service) saveReturned(phaseID int64, sessionUUID, text string) (string, error) {
	dir := s.returnsDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	run := filepath.Base(strings.TrimSpace(sessionUUID))
	if run == "" || run == "." || run == string(filepath.Separator) {
		run = "run"
	}
	path := filepath.Join(dir, "phase-"+strconv.FormatInt(phaseID, 10)+"-"+run+".md")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// raiseDocConflict saves the returned text and opens (or refreshes) the phase's
// doc-conflict decision. Best-effort, like every decision the run raises.
func (s *Service) raiseDocConflict(phaseID int64, info phaseInfo, sessionUUID, returned string, res wsingest.MergeResult) {
	rec := docConflictRecord{DocConflict: true, Sections: res.Conflicts, Session: sessionUUID}
	if returned != "" {
		path, err := s.saveReturned(phaseID, sessionUUID, returned)
		if err != nil {
			log.Printf("error: phaserun: phase=%d the conflicting returned doc could not be saved: %v", phaseID, err)
		}
		rec.Returned = path
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		log.Printf("error: phaserun: phase=%d doc-conflict decision not recorded: %v", phaseID, err)
		return
	}
	d, created, err := store.UpsertDocConflictDecision(s.DB, info.WorkspaceTaskID, phaseID, docConflictQuestion(res.Conflicts),
		DocConflictOptions, string(raw), s.ts())
	if err != nil {
		log.Printf("error: phaserun: phase=%d doc-conflict decision not recorded: %v", phaseID, err)
		return
	}
	verb := "refreshed"
	if created {
		verb = "raised"
	}
	log.Printf("phaserun: phase=%d doc-conflict decision %s %s (returned text at %s): %s",
		phaseID, d.DecisionID, verb, rec.Returned, d.Question)
	s.notify(info.WorkspaceTaskID)
}

// AnswerDocConflictDecision records the operator's answer to a doc-conflict
// decision of phase phaseID, under answerMu and the doc's lock:
//
//   - take-run: the run's returned text is written over the workspace doc;
//   - keep-workspace: the workspace doc stays, with the returned copy's ticks
//     applied where a criterion's label matches (wsingest.ApplyReturnedTicks).
//
// Either way the `- **D-n** (stop: doc-conflict) — … → <option> — answered by
// the operator` line is appended under `## Decisions`, then the row is stamped
// decided. The doc is written before the row, as for every per-phase decision.
//
// Errors: ErrDecisionNotFound, ErrDecisionNotOpen, ErrDecisionBadOption, and a
// take-run whose returned text is gone (the decision stays open).
func AnswerDocConflictDecision(db *sql.DB, taskID, phaseID int64, decisionID string, ans GuardAnswer, now time.Time) (store.Decision, error) {
	answerMu.Lock()
	defer answerMu.Unlock()
	d, err := store.GetTaskDecision(db, taskID, decisionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (d.PhaseID == nil || *d.PhaseID != phaseID)) {
		return store.Decision{}, ErrDecisionNotFound
	}
	if err != nil {
		return store.Decision{}, err
	}
	if !store.IsDocConflictDecision(d) || d.Status != store.DecisionUndecided {
		return store.Decision{}, ErrDecisionNotOpen
	}
	opt := strings.TrimSpace(ans.Option)
	if !containsString(DocConflictOptions, opt) {
		return store.Decision{}, fmt.Errorf("%w %q (want %s)", ErrDecisionBadOption, ans.Option, strings.Join(DocConflictOptions, ", "))
	}
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ? AND workspace_task_id = ?`, phaseID, taskID).
		Scan(&docPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Decision{}, ErrDecisionNotFound
		}
		return store.Decision{}, err
	}
	var rec docConflictRecord
	_ = json.Unmarshal([]byte(d.GuardJSON), &rec)
	var returned []byte
	if rec.Returned != "" {
		returned, err = os.ReadFile(rec.Returned)
	}
	if opt == DocConflictOptionTakeRun && (rec.Returned == "" || err != nil || len(strings.TrimSpace(string(returned))) == 0) {
		return store.Decision{}, fmt.Errorf("the run's returned doc is not available (%q): take-run cannot be carried out", rec.Returned)
	}

	answer := opt + " — answered by the operator"
	if note := strings.Join(strings.Fields(ans.Note), " "); note != "" {
		answer += " — " + note
	}
	if err := rewriteDecisionDoc(db, phaseID, docPath, func(body string) (string, error) {
		doc := body
		switch opt {
		case DocConflictOptionTakeRun:
			doc = string(returned)
		case DocConflictOptionKeepWorkspace:
			if len(returned) > 0 {
				doc = wsingest.ApplyReturnedTicks(body, string(returned))
			}
		}
		return wsingest.AppendPhaseDecision(doc,
			wsingest.FormatPhaseDecisionLine(d.Seq, docConflictSource, d.Question, answer)), nil
	}); err != nil {
		return store.Decision{}, err
	}
	return decideStop(db, d, answer, now)
}
