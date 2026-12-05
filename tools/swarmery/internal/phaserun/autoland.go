package phaserun

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The auto-[LAND] pass (decision D-4). A phase run may not push, open a PR or
// merge — the landing happens after it — so a criterion like "PR opened in main"
// written WITHOUT the `[LAND]` marker can never be ticked by the run, and the run
// ends blocked or partial over work that is in fact finished. When a run ends
// that way and EVERY criterion it left open and unmarked is worded as a landing
// step (wsingest.AutoLandable: LAND wording, no manual wording, no
// screenshot/design veto), the daemon marks those criteria `[LAND]` itself,
// records an `(auto: land)` D-n under the phase's `## Decisions`, and settles
// the run by the same rule every run is settled by. The operator reverts a mark
// from the Criteria tab (PATCH /docs {line, class:""}).
//
// "Every" is the safety bound: one ordinary open criterion means the run left
// real work, and the doc is not touched at all.

// autoLandAnswer is the answer the auto decision records.
const autoLandAnswer = "marked [LAND]"

// autoLandSource is the doc line's source tuple: `- **D-n** (auto: land) — …`.
const autoLandSource = "auto: land"

// autoLandCandidates returns the criteria the pass would mark in doc: every open
// criterion without a class marker, or nil unless there is at least one and
// each of them is AutoLandable. The wording is judged on the FULL line, not on
// ListCriteria's capped label, so a veto word past the cap still vetoes. Pure.
func autoLandCandidates(doc string) []wsingest.Criterion {
	lines := strings.Split(doc, "\n")
	var open []wsingest.Criterion
	for _, c := range wsingest.ListCriteria(doc) {
		if c.Done || c.Class != "" {
			continue
		}
		if c.Line >= len(lines) || !wsingest.AutoLandable(lines[c.Line]) {
			return nil
		}
		open = append(open, c)
	}
	return open
}

// autoLandQuestion is the decision's question: the labels it marked, in doc
// order.
func autoLandQuestion(cs []wsingest.Criterion) string {
	labels := make([]string, len(cs))
	for i, c := range cs {
		labels[i] = c.Text
	}
	return strings.Join(labels, "; ")
}

// autoLand runs the pass on the workspace phase doc at docPath, under the doc's
// lock: it mints the decided D-n row first (the doc line needs its number), then
// writes the marks and the decision line in ONE atomic write, and takes the row
// back out when that write fails, so no D-n exists the doc never names. Returns
// how many criteria it marked (0, nil when the doc does not qualify).
func (s *Service) autoLand(phaseID, taskID int64, docPath string) (int, error) {
	if docPath == "" || s.DB == nil {
		return 0, nil
	}
	unlock := lockDoc(docPath)
	defer unlock()
	body, err := os.ReadFile(docPath)
	if err != nil {
		return 0, fmt.Errorf("read phase doc: %w", err)
	}
	doc := string(body)
	cs := autoLandCandidates(doc)
	if len(cs) == 0 {
		return 0, nil
	}
	for _, c := range cs {
		// ListCriteria's Line is 0-based; the marker takes MarkCriterionClass's
		// 1-based address.
		out, _, merr := wsingest.MarkCriterionClassText(doc, c.Line+1, wsingest.ClassLand)
		if merr != nil {
			return 0, fmt.Errorf("mark line %d: %w", c.Line+1, merr)
		}
		doc = out
	}
	question := autoLandQuestion(cs)
	d, err := store.InsertAutoDecision(s.DB, taskID, phaseID, question, autoLandAnswer, s.ts())
	if err != nil {
		return 0, fmt.Errorf("record the decision: %w", err)
	}
	doc = wsingest.AppendPhaseDecision(doc, wsingest.FormatPhaseDecisionLine(d.Seq, autoLandSource, question, autoLandAnswer))
	if err := wsingest.WriteDocAtomic(docPath, doc); err != nil {
		if derr := store.DeleteDecision(s.DB, d.ID); derr != nil {
			log.Printf("warning: phaserun: phase=%d auto-[LAND] %s left without its doc line: %v", phaseID, d.DecisionID, derr)
		}
		return 0, fmt.Errorf("write phase doc: %w", err)
	}
	log.Printf("phaserun: phase=%d auto-marked %d landing-worded criteria [LAND] as %s: %s",
		phaseID, len(cs), d.DecisionID, question)
	return len(cs), nil
}

// endingOwnedByAgent reports whether the run's ending carries something the
// auto-[LAND] pass must not overrule, and names it:
//
//   - a `kind: stop` block (readable or not): the executor raised a structured
//     question for the operator. stopStage turns it into a decision only for a
//     run stamped `blocked`, so re-settling such a run `done` would swallow the
//     question — and the run stopped for a reason of its own, not for the PR it
//     may not open.
//   - a safeguard refusal (stop_reason=refusal): the platform declined the
//     request mid-work; ClassifyRunEnd ranks it above any tick count, and so
//     does this pass.
//
// A plain `PHASE BLOCKED: <reason>` line is NOT owned: "I may not open the PR" is
// exactly the ending the pass exists to answer.
func (s *Service) endingOwnedByAgent(uuid string) (why string, owned bool) {
	if uuid == "" || s.DB == nil {
		return "", false
	}
	st, err := mdfence.ParseStop(runcore.LastAssistantText(s.DB, uuid))
	if err != nil || st != nil {
		return "the run ended with a kind: stop block for the operator", true
	}
	if reason, refused := runcore.RefusalDetail(runcore.LastStopReason(s.DB, uuid), runcore.RefusalCategory(s.DB, uuid)); refused {
		return "the run ended on a " + reason, true
	}
	return "", false
}

// settleAutoLand is settle's last word on a run that ended blocked or partial:
// when the auto-[LAND] pass marks the doc, the run is classified again by the
// rule every run is (runcore.ClassifyEnd over the effective total) — the
// transcript is deliberately NOT re-read, because the blocked line it carries is
// exactly the "I cannot open the PR" the pass just answered. ok=false leaves the
// original ending standing: nothing qualified, the doc could not be read, or the
// pass failed (logged — a failed auto-mark must never turn an honest blocked
// run into a worse state).
func (s *Service) settleAutoLand(phaseID int64, info phaseInfo, uuid string) (state, detail string, ok bool) {
	n, err := s.autoLand(phaseID, info.WorkspaceTaskID, info.DocPath)
	if err != nil {
		log.Printf("warning: phaserun: phase=%d auto-[LAND] skipped: %v", phaseID, err)
		return "", "", false
	}
	if n == 0 {
		return "", "", false
	}
	c, readable := criteriaInDoc(info.DocPath)
	if !readable {
		return "", "", false
	}
	if end, _ := runcore.ClassifyEnd("", c.Done, c.Executable()); end != runcore.EndDone {
		return "", "", false
	}
	detail = c.classDetail()
	s.event(phaseID, uuid, runcore.EventDone, 0,
		fmt.Sprintf("%d landing-worded criteria auto-marked [LAND]; %s", n, detail))
	return "done", detail, true
}
