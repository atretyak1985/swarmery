package phaserun

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// answerHandOver answers a criterion-impossible stop `hand-over`: the operator
// takes the criteria the run could not close. Each stored criterion still open
// in the doc is marked [MANUAL] (one already carrying a class keeps it), so the
// phase's executable work is what is left and nothing has to run again for the
// stop's sake; then the `D-n` line — `(stop: criterion-impossible) — <reason> →
// hand-over: <a>; <b> (missing: <c>)` — records what was handed over and which
// stored criteria were no longer in the doc. The marks and the line are ONE
// rewrite of the doc under its lock — the lock is not reentrant, and two writes
// would let a reader see the marks with the decision still open. Then the row is
// stamped decided. A stop none of whose
// criteria is still open is refused (ErrDecisionBadOption): there is nothing
// left to hand over, and the decision stays open for another answer. The caller
// holds answerMu.
func answerHandOver(db *sql.DB, d store.Decision, rec stopRecord, docPath, note string, now time.Time) (store.Decision, error) {
	var answer string
	if err := rewriteDecisionDoc(db, phaseIDOf(d.PhaseID), docPath, func(body string) (string, error) {
		found, missing := matchStoredCriteria(body, rec.Stop.Criteria)
		if len(found) == 0 {
			return "", fmt.Errorf("%w %q: none of the stop's criteria is still open in the phase doc",
				ErrDecisionBadOption, mdfence.StopOptionHandOver)
		}
		doc := body
		handed := make([]string, 0, len(found))
		for _, c := range found {
			if c.Class == "" {
				marked, _, err := wsingest.MarkCriterionClassText(doc, c.Line+1, wsingest.ClassManual)
				if err != nil {
					return "", fmt.Errorf("hand-over: %w", err)
				}
				doc = marked
			}
			handed = append(handed, c.Stored)
		}
		answer = planAnswer(mdfence.StopOptionHandOver+": "+strings.Join(handed, "; "), missing, note)
		return stopAnswerDoc(doc, d, rec, mdfence.StopOptionHandOver, answer)
	}); err != nil {
		return store.Decision{}, err
	}
	return decideStop(db, d, answer, now)
}
