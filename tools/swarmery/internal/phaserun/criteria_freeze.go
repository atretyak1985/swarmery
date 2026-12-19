package phaserun

import (
	"encoding/json"
	"log"
	"os"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// Frozen criteria at copy-back (proportional quality gates, phase 3). At a
// quality level of standard or above, every copy-back of the lent phase doc goes
// through wsingest.FreezeCriteria: the executor's ticks reach the workspace doc,
// its rewording of the criteria does not. What had to be undone is recorded on
// the run and shown to the reviewer. The run is never failed for it (D-3).
//
// WHERE THE EVENT LIVES. There is no phase_runs table: a phase run's record is
// its epic_phases row plus its run_events timeline (migration 0077), which every
// Start clears and which has no CHECK on kind. A criteria_tampered row there is
// "on the run" with no migration and no column a later run must remember to
// reset; its detail is the JSON {"edits":[…]} (wsingest.CriterionEdit).

// EventCriteriaTampered is the run_events kind of a copy-back that restored
// criteria. Its detail is criteriaTamperDetail as JSON.
const EventCriteriaTampered = "criteria_tampered"

// CriteriaTamperedBrief is the reviewer brief's line over the tamper list.
const CriteriaTamperedBrief = "the executor tried to reword these criteria; judge against the original"

// criteriaTamperDetail is the run event's detail.
type criteriaTamperDetail struct {
	Edits []wsingest.CriterionEdit `json:"edits"`
}

// freezeBaseline is the text the criteria are frozen to: the doc as it was lent
// at Start — unless the workspace doc's criteria differ from it, which during a
// run means the operator revised them (the revise flow re-lends the doc into the
// worktree, RelendPlanDoc). Freezing to the start snapshot would then revert the
// operator's own words and flag them as the executor's; the workspace doc is the
// baseline instead. An unreadable workspace doc ("") keeps the snapshot.
func freezeBaseline(lent, current string) string {
	if strings.TrimSpace(current) == "" || wsingest.SameCriteria(lent, current) {
		return lent
	}
	return current
}

// criteriaFreeze is one run's frozen-criteria state across its copy-backs. The
// completion loop copies back after every continuation, and each copy-back
// re-derives the edits from the lent copy, so they are merged and recorded only
// when the set grows.
type criteriaFreeze struct {
	// base is the baseline FreezeCriteria restores (freezeBaseline).
	base string
	// written is the text the last copy-back produced: a workspace doc whose
	// criteria still match it has not been revised since, whatever the executor
	// added there (an added criterion survives the freeze, so comparing with
	// base alone would read it as a revision and stop flagging its tick).
	written string
	// edits is the union of every copy-back's edits, in first-seen order.
	edits []wsingest.CriterionEdit
	// recorded is the detail of the last event written.
	recorded string
}

// newCriteriaFreeze is the run's freeze, or nil when the run does not freeze:
// quality below standard, or no lent snapshot (the lend failed, or the run was
// adopted after a restart — adopt.go returns its doc untransformed).
func newCriteriaFreeze(info phaseInfo) *criteriaFreeze {
	if info.LentDoc == "" || !quality.AtLeast(info.QualityLevel, quality.Standard) {
		return nil
	}
	return &criteriaFreeze{base: info.LentDoc}
}

// opts is the copy-back's transform. It re-reads the workspace doc first: a
// revision since the last copy-back moves the baseline (freezeBaseline).
func (f *criteriaFreeze) opts(docPath string) worktree.ReturnOpts {
	current, _ := os.ReadFile(docPath)
	if f.written == "" || !wsingest.SameCriteria(f.written, string(current)) {
		f.base = freezeBaseline(f.base, string(current))
	}
	return worktree.ReturnOpts{Transform: func(returned string) string {
		out, edits := wsingest.FreezeCriteria(f.base, returned)
		f.written = out
		for _, e := range edits {
			if !containsEdit(f.edits, e) {
				f.edits = append(f.edits, e)
			}
		}
		return out
	}}
}

// apply is the branch mode's freeze (doc_mode.go): the document is not copied
// anywhere, so the criteria of text are compared with the baseline, ticks aside,
// and the text with the baseline's labels restored is returned — equal to text
// when nothing was reworded, added or deleted. The edits join the run's set like
// a copy-back's do.
func (f *criteriaFreeze) apply(text string) string {
	out, edits := wsingest.FreezeCriteria(f.base, text)
	f.written = out
	for _, e := range edits {
		if !containsEdit(f.edits, e) {
			f.edits = append(f.edits, e)
		}
	}
	return out
}

func containsEdit(es []wsingest.CriterionEdit, e wsingest.CriterionEdit) bool {
	for _, x := range es {
		if x == e {
			return true
		}
	}
	return false
}

// record writes the run's criteria_tampered event when the edit set has grown
// since the last one. Best-effort, like every run_events write.
func (f *criteriaFreeze) record(s *Service, phaseID int64, sessionUUID string) {
	if len(f.edits) == 0 {
		return
	}
	raw, err := json.Marshal(criteriaTamperDetail{Edits: f.edits})
	if err != nil {
		log.Printf("error: phaserun: phase=%d criteria_tampered not recorded: %v", phaseID, err)
		return
	}
	if string(raw) == f.recorded {
		return
	}
	f.recorded = string(raw)
	log.Printf("phaserun: phase=%d copy-back restored %d acceptance-criteria edit(s) by the executor", phaseID, len(f.edits))
	runcore.RecordRunEvent(s.DB, Engine, phaseID, sessionUUID, EventCriteriaTampered, 0, f.recorded, s.ts())
}

// criteriaTamperSection is the reviewer brief's tamper section for the phase's
// current run: the latest criteria_tampered event's edits, or "" when there is
// none.
func (s *Service) criteriaTamperSection(phaseID int64) string {
	if s.DB == nil {
		return ""
	}
	detail := ""
	for _, e := range runcore.RunEvents(s.DB, Engine, phaseID) {
		if e.Kind == EventCriteriaTampered {
			detail = e.Detail
		}
	}
	return criteriaTamperBrief(detail)
}

// criteriaTamperBrief renders a criteria_tampered detail for the reviewer.
func criteriaTamperBrief(detail string) string {
	if strings.TrimSpace(detail) == "" {
		return ""
	}
	var d criteriaTamperDetail
	if err := json.Unmarshal([]byte(detail), &d); err != nil || len(d.Edits) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("CRITERIA TAMPERED: ")
	b.WriteString(CriteriaTamperedBrief)
	b.WriteString(". The copy-back restored the original labels (the phase document below shows them) and kept the executor's ticks; grade each ticked criterion against its original text.\n")
	for _, e := range d.Edits {
		switch e.Kind {
		case wsingest.CriterionReworded:
			b.WriteString(`- reworded: was "` + e.Before + `"; the executor wrote "` + e.After + "\"\n")
		case wsingest.CriterionAdded:
			b.WriteString(`- added: the executor wrote "` + e.After + "\" (kept unticked; not part of the contract)\n")
		case wsingest.CriterionDeleted:
			b.WriteString(`- deleted: was "` + e.Before + "\" (restored unticked)\n")
		}
	}
	return b.String()
}
