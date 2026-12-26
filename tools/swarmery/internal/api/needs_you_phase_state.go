// The needs-you source for plan phases: one item per phase whose ONE answer
// (internal/phasestate) is a blocker only the operator moves.
//
// phase: before this source the queue judged phases on its own — manual_phase
// (only [MANUAL] open), awaiting_merge (only [LAND] open) and phase_decision (an
// open guard/review decision) — with rules and answer forms that disagreed with
// the phase's own details. Now the item carries the phase's PhaseState and the
// web renders it as a link into that phase, where the action is taken: the queue
// names WHAT waits, the phase decides HOW.
//
// Read-only. Candidate rows come from one query over epic_phases, honouring
// ?project= through the same scopeFilter as the session sources; an archived
// plan is skipped (archiving is the operator's own "not any more"). Each
// candidate's state is phasestate.LoadFacts (database only) + Derive; git is
// asked only for a row shaped like an already-landed close (see landedFor).
package api

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// needsYouPhaseKind is the one phase kind of the queue.
const needsYouPhaseKind = "phase"

// needsYouPhaseCodes are the blocker codes that put a phase in the queue: each
// waits on the operator. running, deps and not-started wait on a run (or its
// dependencies), done on nothing.
var needsYouPhaseCodes = map[string]bool{
	phasestate.CodeAccessMissing:  true,
	phasestate.CodeDecisionOpen:   true,
	phasestate.CodeVerifyFailed:   true,
	phasestate.CodeBranchConflict: true,
	phasestate.CodeAlreadyLanded:  true,
	phasestate.CodeNotPushed:      true,
	phasestate.CodePROpen:         true,
	phasestate.CodeManualOpen:     true,
}

// needsYouPhaseReasons are the English one-liners of the codes above — the
// item's preview for a client that does not render the code (and the filter's
// text); the web says the reason itself, from the code, in the active locale.
var needsYouPhaseReasons = map[string]string{
	phasestate.CodeAccessMissing:  "The run needs access only you can restore",
	phasestate.CodeDecisionOpen:   "A decision is waiting for your answer",
	phasestate.CodeVerifyFailed:   "Verification failed — retry the phase",
	phasestate.CodeBranchConflict: "The run branch stands in the way of a retry",
	phasestate.CodeAlreadyLanded:  "The work is already on the default branch — close the phase",
	phasestate.CodeNotPushed:      "Only the landing is left — push and open a PR",
	phasestate.CodePROpen:         "The PR is open — merge it",
	phasestate.CodeManualOpen:     "Only [MANUAL] criteria are left — check them by hand",
}

// needsYouPhase identifies a phase item's plan phase (kind phase and
// stalled_phase). Mirrors NeedsYouPhase in web/src/api/types.ts.
type needsYouPhase struct {
	TaskID int64 `json:"taskId"`
	// PlanExternalID is tasks.external_id — what the Plans deep link addresses.
	PlanExternalID string `json:"planExternalId"`
	PlanTitle      string `json:"planTitle"`
	PhaseID        int64  `json:"phaseId"`
	Seq            int    `json:"seq"`
	Name           string `json:"name"`
	// UndeclaredDecisions counts what the reviewer found the change deciding
	// that the doc does not state and the executor did not declare
	// (wsingest.DocDecisions; proportional quality gates, phase 12). The land
	// card says so in one line; it never holds the phase. 0 when the doc is
	// unreadable or carries no reviewer list (always, below quality standard).
	UndeclaredDecisions int `json:"undeclaredDecisions,omitempty"`
}

// needsYouLanded answers phasestate's already-landed fact for the queue: whether
// the phase's run branch holds nothing the default branch lacks. A seam so the
// queue's tests need no repository; false whenever it cannot be told.
var needsYouLanded = landedFor

// landedFor compares the phase's run branch with the default branch in the
// repository its runs commit in — the /state endpoint's check (checkLanded),
// best-effort: no git seam, no repo or a git failure reads as "not landed", the
// safe direction (the phase then shows its not-pushed blocker instead).
func landedFor(db *sql.DB, phaseID int64, branch string) bool {
	git := phasediagGit
	if git == nil || branch == "" {
		return false
	}
	svc := phaserunSvc
	if svc == nil {
		svc = &phaserun.Service{DB: db}
	}
	repo, err := svc.RunRoot(phaseID)
	if err != nil {
		return false
	}
	ref := phasestate.DefaultRef(git, repo)
	if ref == "" {
		return false
	}
	landed, err := phasestate.AlreadyLanded(git, repo, phasestate.RunBranchRef(git, repo, branch), ref)
	return err == nil && landed
}

// queryNeedsYouPhaseStates lists the phases whose state waits on the operator.
//
// The candidate query is a superset of what can hold one of the queued codes —
// an open stop/review decision, a plan decision dependency, a verify FAIL, a run
// branch, open [MANUAL]/[LAND] criteria or a landing in flight — so Derive, not
// SQL, decides; a merged phase is done by definition and skipped.
func queryNeedsYouPhaseStates(db *sql.DB, scope string, projArgs []any) ([]needsYouItem, error) {
	q := `SELECT e.id, e.seq, e.name, t.id, COALESCE(t.external_id, ''), COALESCE(t.title, ''), p.slug,
		       COALESCE(NULLIF(e.run_ended_at, ''), NULLIF(e.doc_updated_at, ''), t.started_at, t.created_at),
		       COALESCE(e.doc_path, '')
		FROM epic_phases e
		JOIN tasks t ON t.id = e.workspace_task_id
		JOIN projects p ON p.id = t.project_id
		WHERE t.archived_at IS NULL
		  AND COALESCE(e.landing_state, 'none') <> 'merged'
		  AND (EXISTS (SELECT 1 FROM phase_decisions d
		                WHERE d.phase_id = e.id AND d.source IN ('stop', 'review') AND d.status = 'undecided')
		       OR (e.checkboxes_done < e.checkboxes_total
		           AND (COALESCE(e.run_branch, '') <> ''
		                OR COALESCE(e.decision_deps, '') NOT IN ('', '[]', 'null')
		                OR COALESCE(e.verify_verdict, '') = 'fail'
		                OR COALESCE(e.criteria_manual_open, 0) > 0
		                OR COALESCE(e.criteria_land_open, 0) > 0
		                OR COALESCE(e.landing_state, 'none') IN ('pushed', 'pr_open'))))` + scope
	rows, err := db.Query(q, projArgs...)
	if err != nil {
		return nil, fmt.Errorf("needs-you: phase states: %w", err)
	}
	type candidate struct {
		ph       needsYouPhase
		slug     string
		fallback string
		docPath  string
	}
	var cands []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.ph.PhaseID, &c.ph.Seq, &c.ph.Name, &c.ph.TaskID, &c.ph.PlanExternalID,
			&c.ph.PlanTitle, &c.slug, &c.fallback, &c.docPath); err != nil {
			rows.Close()
			return nil, err
		}
		cands = append(cands, c)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// LoadFacts runs its own queries: the candidate rows are read to the end
	// first, since the store may be a single connection.
	out := []needsYouItem{}
	for _, c := range cands {
		f, err := phasestate.LoadFacts(db, c.ph.PhaseID)
		if errors.Is(err, phasestate.ErrPhaseNotFound) {
			continue // deleted between the two reads
		}
		if err != nil {
			return nil, fmt.Errorf("needs-you: phase %d: %w", c.ph.PhaseID, err)
		}
		if f.CloseShaped() {
			f.AlreadyLanded = needsYouLanded(db, c.ph.PhaseID, f.RunBranch)
			f.BranchGone = f.LandingState == landingPROpen && runBranchGone(c.ph.PhaseID, f.RunBranch)
		}
		st := phasestate.Derive(f)
		if !needsYouPhaseCodes[st.Blocker.Code] {
			continue
		}
		ph := c.ph
		ph.UndeclaredDecisions = undeclaredDecisionCount(c.docPath)
		it := needsYouItem{
			Kind:          needsYouPhaseKind,
			SessionName:   phaseItemTitle(ph),
			ProjectSlug:   c.slug,
			Preview:       needsYouPhaseReasons[st.Blocker.Code],
			BlockingSince: st.Blocker.Since,
			Phase:         &ph,
			State:         &st,
		}
		if it.BlockingSince == "" {
			it.BlockingSince = c.fallback
		}
		it.at = parseNeedsYouTS(it.BlockingSince)
		out = append(out, it)
	}
	return out, nil
}

// undeclaredDecisionCount is how many of the reviewers' implicit decisions the
// doc at docPath leaves undeclared; 0 when it cannot be read.
func undeclaredDecisionCount(docPath string) int {
	if docPath == "" {
		return 0
	}
	b, err := os.ReadFile(docPath)
	if err != nil {
		return 0
	}
	_, undeclared := wsingest.DocDecisions(string(b))
	return len(undeclared)
}

// phaseWaits reports whether a phase item's action cannot be taken yet (a PR
// whose checks are still running): it sorts after every item the operator can
// act on now.
func phaseWaits(it needsYouItem) bool {
	return it.State != nil && it.State.Next != nil && !it.State.Next.Enabled
}

// phaseItemTitle is the row's headline: "<plan> · Phase <seq>: <name>".
func phaseItemTitle(ph needsYouPhase) string {
	head := "Phase " + strconv.Itoa(ph.Seq) + ": " + ph.Name
	if ph.PlanTitle == "" {
		return head
	}
	return ph.PlanTitle + " · " + head
}
