package phaserun

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Skip a phase (SC-17): the operator says a phase is no longer needed. The doc's
// header `Status:` becomes `Skipped`, a `- **D-n** (skip) — <reason> → skipped`
// line is appended under its `## Decisions`, and an already-decided D-n row
// (source 'stop' — migration 0122's CHECK allows no other — guard_json
// `{"skip":true,…}`) records it. The run branch is not touched: a skipped
// phase's leftover branch stays visible as an orphan, as any other does.
//
// What happens to the phases that depend on it is the operator's answer to D-5,
// asked at skip time:
//
//   - release   — the dependents may start without it: the skip row records
//     `dependents: release` and phasegate.DependencySatisfied admits them
//     (SkipReleasedSQL);
//   - skip-too  — every dependent, transitively, is skipped with it, carrying
//     the same line, all in one write under the docs' locks.
//
// A phase with no (unskipped) dependents needs no answer. ReopenSkipped undoes a
// skip: `Status: Pending` and a `(skip) … → reopened` line.

// Skip answers and limits.
const (
	// SkipReasonMax bounds the operator's reason, in runes.
	SkipReasonMax = 500
	// skipSource is the doc line's source tuple: `- **D-n** (skip) — …`.
	skipSource = "skip"
	// skipAnswer / reopenAnswer are the decision rows' answers.
	skipAnswer   = "skipped"
	reopenAnswer = "reopened"
)

// Skip refusals. The api maps each onto its status and code.
var (
	ErrSkipReasonRequired = errors.New("a skip needs a reason")
	ErrSkipReasonTooLong  = fmt.Errorf("the reason is longer than %d characters", SkipReasonMax)
	ErrSkipBadDependents  = fmt.Errorf("dependents must be %q or %q", phasegate.SkipDependentsRelease, phasegate.SkipDependentsSkipToo)
	ErrSkipPhaseNotFound  = errors.New("phase not found")
	ErrSkipPhaseRunning   = errors.New("the phase is running")
	ErrSkipNotSkipped     = errors.New("the phase is not skipped")
)

// SkipDependent is one phase a skip concerns: a dependent the operator must
// decide about, or a phase the skip flipped.
type SkipDependent struct {
	PhaseID int64  `json:"phaseId"`
	Seq     int    `json:"seq"`
	Name    string `json:"name"`
}

// SkipDependentsRequiredError: the phase has dependents and the request did not
// say what happens to them (D-5 asks at skip time).
type SkipDependentsRequiredError struct {
	Dependents []SkipDependent
}

func (e *SkipDependentsRequiredError) Error() string {
	return fmt.Sprintf("%d phase(s) depend on this one — say whether to release them or skip them too", len(e.Dependents))
}

// SkipRequest is one skip.
type SkipRequest struct {
	TaskID, PhaseID int64
	Reason          string
	// Dependents is "" | phasegate.SkipDependentsRelease | phasegate.SkipDependentsSkipToo.
	Dependents string
	// InFlight reports whether the run service holds a phase's slot; nil reads
	// run_state alone.
	InFlight func(phaseID int64) bool
}

// SkipResult is what a skip did.
type SkipResult struct {
	// Decision is the skip's D-n row; nil when the phase was already skipped.
	Decision *store.Decision
	// Skipped are the phases this skip flipped, the addressed one first.
	Skipped []SkipDependent
	// AlreadySkipped: the doc already read `Status: Skipped`; nothing was written.
	AlreadySkipped bool
}

// skipPhaseRow is one sibling phase as the skip reads it.
type skipPhaseRow struct {
	SkipDependent
	docPath   string
	dependsOn []int
	docStatus string
	runState  string
}

// SkipPhase skips req.PhaseID (see the file comment). Refusals, all before any
// write: ErrSkipReasonRequired / ErrSkipReasonTooLong / ErrSkipBadDependents,
// ErrSkipPhaseNotFound, ErrSkipPhaseRunning (the phase — or, for skip-too, a
// dependent — is running), *SkipDependentsRequiredError. A second skip of a
// skipped phase is a no-op (AlreadySkipped).
func SkipPhase(db *sql.DB, req SkipRequest, now time.Time) (SkipResult, error) {
	reason, err := skipReason(req.Reason)
	if err != nil {
		return SkipResult{}, err
	}
	mode := strings.ToLower(strings.TrimSpace(req.Dependents))
	if mode != "" && mode != phasegate.SkipDependentsRelease && mode != phasegate.SkipDependentsSkipToo {
		return SkipResult{}, ErrSkipBadDependents
	}
	phases, err := loadSkipPhases(db, req.TaskID)
	if err != nil {
		return SkipResult{}, err
	}
	target, ok := findSkipPhase(phases, req.PhaseID)
	if !ok {
		return SkipResult{}, ErrSkipPhaseNotFound
	}
	if skipRunning(target, req.InFlight) {
		return SkipResult{}, fmt.Errorf("%w: phase %d", ErrSkipPhaseRunning, target.Seq)
	}
	if docSkipped(target.docPath) {
		return SkipResult{AlreadySkipped: true, Skipped: []SkipDependent{}}, nil
	}

	direct := dependentsOf(phases, target.Seq, false)
	if len(direct) == 0 {
		mode = "" // nothing to release or skip: the answer would record nothing
	} else if mode == "" {
		deps := make([]SkipDependent, len(direct))
		for i, d := range direct {
			deps[i] = d.SkipDependent
		}
		return SkipResult{}, &SkipDependentsRequiredError{Dependents: deps}
	}
	set := []skipPhaseRow{target}
	if mode == phasegate.SkipDependentsSkipToo {
		set = append(set, dependentsOf(phases, target.Seq, true)...)
	}
	for _, p := range set[1:] {
		if skipRunning(p, req.InFlight) {
			return SkipResult{}, fmt.Errorf("%w: dependent phase %d", ErrSkipPhaseRunning, p.Seq)
		}
	}

	// Every doc of the set under its lock, taken in path order: the only other
	// multi-lock holder (answerSplitOff) takes one phase doc and then the README
	// and manifest, which this never takes, so no order can deadlock.
	paths := make([]string, 0, len(set))
	for _, p := range set {
		paths = append(paths, p.docPath)
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	for _, p := range paths {
		unlock := lockDoc(p)
		defer unlock()
	}

	bodies := make(map[string]string, len(paths))
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return SkipResult{}, fmt.Errorf("read phase doc: %w", err)
		}
		bodies[p] = string(b)
	}
	// Re-read under the lock: a concurrent skip may have won.
	if wsingest.DocStatusOf(bodies[target.docPath]) == wsingest.DocStatusSkipped {
		return SkipResult{AlreadySkipped: true, Skipped: []SkipDependent{}}, nil
	}

	ids := make([]int64, 0, len(set))
	for _, p := range set {
		ids = append(ids, p.PhaseID)
	}
	guard, err := json.Marshal(map[string]any{"skip": true, "dependents": mode, "phases": ids})
	if err != nil {
		return SkipResult{}, err
	}
	question := reason
	if mode != "" {
		question += " · dependents=" + mode
	}
	ts := now.UTC().Format(time.RFC3339)
	d, err := store.InsertDecidedDecision(db, req.TaskID, req.PhaseID, question, skipAnswer, string(guard), ts)
	if err != nil {
		return SkipResult{}, fmt.Errorf("record the skip: %w", err)
	}
	line := wsingest.FormatPhaseDecisionLine(d.Seq, skipSource, question, skipAnswer)

	// Dependents first, the addressed phase last: its doc is the one that says
	// the skip happened, so it never shows it before the rest is written. A
	// failed write puts every earlier doc back and takes the row out again.
	written := []string{}
	undo := func() {
		for _, p := range written {
			if err := wsingest.WriteDocAtomic(p, bodies[p]); err != nil {
				log.Printf("warning: phaserun: skip %s: restoring %s: %v", d.DecisionID, p, err)
			}
		}
		if err := store.DeleteDecision(db, d.ID); err != nil {
			log.Printf("warning: phaserun: skip %s left without its doc lines: %v", d.DecisionID, err)
		}
	}
	order := append(slices.Clone(set[1:]), target)
	flipped := []SkipDependent{target.SkipDependent}
	for _, p := range order {
		if slices.Contains(written, p.docPath) {
			continue
		}
		body := bodies[p.docPath]
		if p.PhaseID != target.PhaseID && wsingest.DocStatusOf(body) == wsingest.DocStatusSkipped {
			continue // skipped since the rows were read
		}
		doc := wsingest.AppendPhaseDecision(wsingest.SetDocStatus(body, "Skipped"), line)
		if err := wsingest.WriteDocAtomic(p.docPath, doc); err != nil {
			undo()
			return SkipResult{}, fmt.Errorf("write phase doc: %w", err)
		}
		written = append(written, p.docPath)
		if p.PhaseID != target.PhaseID {
			flipped = append(flipped, p.SkipDependent)
		}
	}
	// The watcher re-derives doc_status from the docs on its next scan; stamping
	// it now lets the state the caller reads next already say skipped.
	for _, p := range set {
		if !slices.Contains(written, p.docPath) {
			continue
		}
		if _, err := db.Exec(`UPDATE epic_phases SET doc_status = ? WHERE id = ?`, phasegate.DocStatusSkipped, p.PhaseID); err != nil {
			log.Printf("warning: phaserun: skip %s: doc_status of phase %d not stamped: %v", d.DecisionID, p.PhaseID, err)
		}
	}
	log.Printf("phaserun: phase=%d skipped as %s (dependents=%q, %d phase(s)): %s",
		req.PhaseID, d.DecisionID, mode, len(flipped), reason)
	return SkipResult{Decision: &d, Skipped: flipped}, nil
}

// ReopenRequest is one reopen of a skipped phase.
type ReopenRequest struct {
	TaskID, PhaseID int64
	Reason          string
	InFlight        func(phaseID int64) bool
}

// ReopenSkipped undoes a skip: `Status: Pending`, a `(skip) <reason> →
// reopened` line, a decided D-n row (`{"skip":true,"reopened":true}`, which also
// ends a `release` — SkipReleasedSQL reads the latest skip row). Phases skipped
// with it (skip-too) stay skipped: each is reopened on its own. Refusals:
// the reason ones, ErrSkipPhaseNotFound, ErrSkipPhaseRunning, ErrSkipNotSkipped.
func ReopenSkipped(db *sql.DB, req ReopenRequest, now time.Time) (store.Decision, error) {
	reason, err := skipReason(req.Reason)
	if err != nil {
		return store.Decision{}, err
	}
	phases, err := loadSkipPhases(db, req.TaskID)
	if err != nil {
		return store.Decision{}, err
	}
	target, ok := findSkipPhase(phases, req.PhaseID)
	if !ok {
		return store.Decision{}, ErrSkipPhaseNotFound
	}
	if skipRunning(target, req.InFlight) {
		return store.Decision{}, fmt.Errorf("%w: phase %d", ErrSkipPhaseRunning, target.Seq)
	}
	unlock := lockDoc(target.docPath)
	defer unlock()
	body, err := os.ReadFile(target.docPath)
	if err != nil {
		return store.Decision{}, fmt.Errorf("read phase doc: %w", err)
	}
	if wsingest.DocStatusOf(string(body)) != wsingest.DocStatusSkipped {
		return store.Decision{}, ErrSkipNotSkipped
	}
	ts := now.UTC().Format(time.RFC3339)
	d, err := store.InsertDecidedDecision(db, req.TaskID, req.PhaseID, reason, reopenAnswer,
		`{"skip":true,"reopened":true}`, ts)
	if err != nil {
		return store.Decision{}, fmt.Errorf("record the reopen: %w", err)
	}
	doc := wsingest.AppendPhaseDecision(wsingest.SetDocStatus(string(body), "Pending"),
		wsingest.FormatPhaseDecisionLine(d.Seq, skipSource, reason, reopenAnswer))
	if err := wsingest.WriteDocAtomic(target.docPath, doc); err != nil {
		if derr := store.DeleteDecision(db, d.ID); derr != nil {
			log.Printf("warning: phaserun: reopen %s left without its doc line: %v", d.DecisionID, derr)
		}
		return store.Decision{}, fmt.Errorf("write phase doc: %w", err)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET doc_status = 'pending' WHERE id = ?`, req.PhaseID); err != nil {
		log.Printf("warning: phaserun: reopen %s: doc_status of phase %d not stamped: %v", d.DecisionID, req.PhaseID, err)
	}
	log.Printf("phaserun: phase=%d skip reopened as %s: %s", req.PhaseID, d.DecisionID, reason)
	return d, nil
}

// IsSkipped reports whether the phase doc at path reads `Status: Skipped`.
func IsSkipped(path string) bool { return docSkipped(path) }

// skipReason is the operator's reason, trimmed and held to SkipReasonMax.
func skipReason(raw string) (string, error) {
	r := strings.TrimSpace(raw)
	switch {
	case r == "":
		return "", ErrSkipReasonRequired
	case len([]rune(r)) > SkipReasonMax:
		return "", ErrSkipReasonTooLong
	}
	return r, nil
}

// docSkipped reads the doc's own marker — the doc is the truth; the row's
// doc_status lags it by a watcher scan.
func docSkipped(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && wsingest.DocStatusOf(string(b)) == wsingest.DocStatusSkipped
}

func skipRunning(p skipPhaseRow, inFlight func(int64) bool) bool {
	return p.runState == "running" || (inFlight != nil && inFlight(p.PhaseID))
}

// loadSkipPhases reads the plan's phases, by seq.
func loadSkipPhases(db *sql.DB, taskID int64) ([]skipPhaseRow, error) {
	rows, err := db.Query(`
		SELECT id, seq, name, doc_path, COALESCE(depends_on, '[]'), COALESCE(doc_status, ''), COALESCE(run_state, '')
		  FROM epic_phases WHERE workspace_task_id = ? ORDER BY seq, id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []skipPhaseRow
	for rows.Next() {
		var (
			p    skipPhaseRow
			deps string
		)
		if err := rows.Scan(&p.PhaseID, &p.Seq, &p.Name, &p.docPath, &deps, &p.docStatus, &p.runState); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(deps), &p.dependsOn) != nil {
			p.dependsOn = nil // garbage depends_on ⇒ no edges (service.go's posture)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func findSkipPhase(phases []skipPhaseRow, id int64) (skipPhaseRow, bool) {
	for _, p := range phases {
		if p.PhaseID == id {
			return p, true
		}
	}
	return skipPhaseRow{}, false
}

// dependentsOf lists the phases that depend on seq and are not skipped already,
// by seq: the direct ones, or — transitive — every phase reachable through
// depends_on edges.
func dependentsOf(phases []skipPhaseRow, seq int, transitive bool) []skipPhaseRow {
	seen := map[int64]bool{}
	var out []skipPhaseRow
	frontier := []int{seq}
	visited := map[int]bool{seq: true}
	for len(frontier) > 0 {
		cur := frontier[0]
		frontier = frontier[1:]
		for _, p := range phases {
			if seen[p.PhaseID] || p.Seq == seq || !slices.Contains(p.dependsOn, cur) {
				continue
			}
			seen[p.PhaseID] = true
			if p.docStatus != phasegate.DocStatusSkipped && !docSkipped(p.docPath) {
				out = append(out, p)
			}
			if transitive && !visited[p.Seq] {
				visited[p.Seq] = true
				frontier = append(frontier, p.Seq)
			}
		}
	}
	slices.SortFunc(out, func(a, b skipPhaseRow) int { return a.Seq - b.Seq })
	return out
}
