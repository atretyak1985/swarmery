package phaserun

import (
	"log"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The criteria of a criterion-impossible stop (stop-hand-over-split plan, phase
// 1). The agent names them by text in its block's `criteria:`; the daemon pins
// them to the phase doc when it raises the decision (vetStopCriteria) and finds
// them again when the operator answers hand-over or split-off
// (matchStoredCriteria). Between the two the doc may change — a tick, an edit, a
// revision — so a criterion is found by its exact text, never by line number,
// and one that is gone is reported as missing, never guessed at.

// stopCopiedPrefixRe is what an agent may have copied in front of a criterion's
// text: the `- [ ] ` box and a class marker. The doc's own class decides.
var stopCopiedPrefixRe = regexp.MustCompile(`^(?:[-*]\s+\[[ xX]\]\s+)?(?:\[(?:LAND|MANUAL)\]\s+)?`)

// criterionKey is the form two criterion texts are compared in: one line, every
// whitespace run one space. The text itself is exact — emphasis and code marks
// included, as the doc writes them (wsingest Criterion.Label).
func criterionKey(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// vetStopCriteria pins an agent's `criteria:` to the phase doc at docPath: each
// text must name an open, unclassed criterion of the doc (the class marker the
// agent may have copied is ignored, the doc's own class decides); a text that
// names none, or only a ticked or [LAND]/[MANUAL] one, is dropped and reported
// unmatched (a `- [ ] ` box copied with the text is ignored too). When nothing survives — the agent named none, or none matched —
// the stop is about every open executable criterion of the doc. The criteria
// are returned as the doc writes them (criterionKey of the label), in the
// agent's order. An unreadable doc yields none, unmatched when the agent named
// any.
func vetStopCriteria(agent []string, docPath string) (criteria []string, unmatched bool) {
	body, err := os.ReadFile(docPath)
	if err != nil {
		log.Printf("warning: phaserun: the stop's criteria cannot be checked, the phase doc is unreadable: %v", err)
		return nil, len(agent) > 0
	}
	crits := wsingest.ListCriteria(string(body))
	used := make(map[int]bool, len(agent))
	for _, text := range agent {
		key := criterionKey(stopCopiedPrefixRe.ReplaceAllString(criterionKey(text), ""))
		found := -1
		for i, c := range crits {
			if !c.Done && c.Class == "" && !used[i] && criterionKey(c.Label) == key {
				found = i
				break
			}
		}
		if key == "" || found < 0 {
			unmatched = true
			continue
		}
		used[found] = true
		criteria = append(criteria, criterionKey(crits[found].Label))
	}
	if len(criteria) > 0 {
		return criteria, unmatched
	}
	for _, c := range crits {
		if k := criterionKey(c.Label); !c.Done && c.Class == "" && k != "" {
			criteria = append(criteria, k)
		}
	}
	return criteria, unmatched
}

// storedCriterion is a stop's stored criterion found again in the phase doc.
type storedCriterion struct {
	wsingest.Criterion
	// Stored is the text as the stop stored it.
	Stored string
}

// matchStoredCriteria finds a stop's stored criteria in the doc body as it is
// now: each the first unticked criterion, not already taken by an earlier one,
// whose text is the stored text — whatever class it carries now. found is in
// document order; missing are the stored texts with no such criterion (ticked,
// edited or removed since the stop), in stored order.
func matchStoredCriteria(body string, stored []string) (found []storedCriterion, missing []string) {
	crits := wsingest.ListCriteria(body)
	used := make(map[int]bool, len(stored))
	for _, s := range stored {
		key := criterionKey(s)
		hit := -1
		for i, c := range crits {
			if !c.Done && !used[i] && key != "" && criterionKey(c.Label) == key {
				hit = i
				break
			}
		}
		if hit < 0 {
			missing = append(missing, s)
			continue
		}
		used[hit] = true
		found = append(found, storedCriterion{Criterion: crits[hit], Stored: s})
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Line < found[j].Line })
	return found, missing
}

// planAnswer is how a hand-over or split-off answer is recorded: what was done,
// the stored criteria no longer in the doc, then the operator's note.
func planAnswer(head string, missing []string, note string) string {
	answer := head
	if len(missing) > 0 {
		answer += " (missing: " + strings.Join(missing, "; ") + ")"
	}
	if note != "" {
		answer += " — " + note
	}
	return answer
}
