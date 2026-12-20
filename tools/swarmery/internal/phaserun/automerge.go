package phaserun

// The phaserun side of the autopilot merge (plan 099, AD-5, AD-7, SC-6).
//
// The landing poller (internal/repoprovider/landpoll, automerge.go) merges a
// pr_open phase of a plan whose autopilot switch is on once every gate is green.
// It cannot import this package, so it asks through landpoll.AutoMergeHooks,
// which *Service satisfies with the methods below:
//
//   - AutopilotOn: the plan's switch (store.PlanAutopilotEnabled);
//   - PhaseGreen: verify, review and test-first each pass or off — the holds
//     come from phasegate.Check, the one completion gate, and green adds the two
//     things that gate deliberately leaves out: a verify FAIL (decision D5 keeps
//     it "complete" there) and the review verdict itself;
//   - RunLive: a run, re-verification or review holds the phase's slot;
//   - OpenDecisions: decisions on the phase still waiting for an answer;
//   - HeadSHA: the local run branch's tip — the commit the run produced and the
//     gates judged, which the merge is pinned to (a remote head that moved past
//     it makes the host refuse the merge);
//   - RecordMerge / RecordAutoMerge: the `(auto: merge)` D-n of the phase.

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// autoMergeSource is the doc line's source tuple: `- **D-n** (auto: merge) — …`.
const autoMergeSource = "auto: merge"

// reviewOn is the epic_phases.review_mode value of a phase that asked for the
// review stage (wsingest.ReviewOn).
const reviewOn = wsingest.ReviewOn

// AutopilotOn reports whether the plan's autopilot switch is on
// (landpoll.AutoMergeHooks).
func (s *Service) AutopilotOn(taskID int64) (bool, error) {
	if s.DB == nil {
		return false, nil
	}
	return store.PlanAutopilotEnabled(s.DB, taskID)
}

// phaseGreenSQL reads one phase's gate columns: the phasegate.Input fields of
// the verify, test-first and review conditions, plus the review stage's own
// mode and latest verdict.
const phaseGreenSQL = `
	SELECT COALESCE(e.verify_mode, ''), COALESCE(e.verify_verdict, ''), e.verify_accepted_at IS NOT NULL,
	       COALESCE(e.tdd_mode, 'off'), COALESCE(e.tdd_verdict, ''), ` + phasegate.TDDDecisionSQL + `,
	       ` + phasegate.ReviewHoldSQL + `, COALESCE(e.legacy_review, 0), ` + phasegate.ReviewDecisionSQL + `,
	       COALESCE(e.review_mode, 'off'),
	       COALESCE((SELECT r.verdict FROM phase_reviews r
	                  WHERE r.scope = 'phase' AND r.phase_id = e.id
	                  ORDER BY r.id DESC LIMIT 1), '')
	  FROM epic_phases e
	 WHERE e.id = ?`

// PhaseGreen reports whether the phase's verify, review and test-first gates are
// each pass or off, and when not, why — every gate that is not, joined with
// "; " (landpoll.AutoMergeHooks). ErrPhaseNotFound for an unknown phase.
//
// The holds are phasegate.Check's, over the phase's gate columns with the
// criteria counted as met and the closure conditions off (this is the merge
// question, not the completion one), and Dispatched forced on: a phase that
// asked for a verdict and carries none is pending, and pending is never green
// (AD-7), whoever worked the phase. On top of those holds, two refusals Check
// leaves out by design: a verify FAIL, and a review stage that is on without a
// passed review (an operator's accept-as-is of the review decision counts, as it
// does for the gate).
func (s *Service) PhaseGreen(phaseID int64) (green bool, why string, err error) {
	if s.DB == nil {
		return false, "", ErrPhaseNotFound
	}
	var (
		in                   phasegate.Input
		tddDecision          string
		reviewDecision       string
		reviewMode, reviewed string
	)
	err = s.DB.QueryRow(phaseGreenSQL, phaseID).Scan(&in.VerifyMode, &in.VerifyVerdict, &in.VerifyAccepted,
		&in.TDDMode, &in.TDDVerdict, &tddDecision, &in.ReviewHold, &in.LegacyReview, &reviewDecision,
		&reviewMode, &reviewed)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, "", ErrPhaseNotFound
		}
		return false, "", fmt.Errorf("phase green: phase %d: %w", phaseID, err)
	}
	in.TDDDecisionOpen, in.TDDAccepted = phasegate.ParseTDDDecision(tddDecision)
	in.ReviewDecisionOpen, in.ReviewAccepted = phasegate.ParseReviewDecision(reviewDecision)
	in.CriteriaDone, in.CriteriaTotal = 1, 1
	in.Dispatched = true
	return phaseGreen(in, reviewMode, reviewed)
}

// phaseGreen is PhaseGreen's rule over the loaded columns. Pure.
func phaseGreen(in phasegate.Input, reviewMode, reviewVerdict string) (bool, string, error) {
	var reasons []string
	if in.VerificationRequired() && strings.EqualFold(in.VerifyVerdict, phasegate.VerdictFail) {
		reasons = append(reasons, "verify: the verification failed (verify: "+in.VerifyMode+")")
	}
	if strings.EqualFold(strings.TrimSpace(reviewMode), reviewOn) && !in.ReviewAccepted {
		switch v := strings.ToLower(strings.TrimSpace(reviewVerdict)); v {
		case phasegate.VerdictPass:
		case "":
			reasons = append(reasons, "review: the phase asked for a review and none is recorded yet")
		default:
			reasons = append(reasons, "review: the latest review is "+v)
		}
	}
	reasons = append(reasons, phasegate.Check(in).Reasons...)
	if len(reasons) > 0 {
		return false, strings.Join(reasons, "; "), nil
	}
	return true, "", nil
}

// RunLive reports whether a run, re-verification or review holds the phase's
// slot (landpoll.AutoMergeHooks). A service without a run registry cannot tell,
// and answers true: nothing is merged on a guess.
func (s *Service) RunLive(phaseID int64) bool {
	if s.Slots == nil {
		return true
	}
	return s.Slots.IsActive(s.slotKey(phaseID))
}

// OpenDecisions counts the phase's decisions still waiting for an answer
// (status undecided) (landpoll.AutoMergeHooks).
func (s *Service) OpenDecisions(phaseID int64) (int, error) {
	if s.DB == nil {
		return 0, ErrPhaseNotFound
	}
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM phase_decisions WHERE phase_id = ? AND status = ?`,
		phaseID, store.DecisionUndecided).Scan(&n)
	return n, err
}

// HeadSHA is the tip of the phase's stamped run branch in the repository its run
// resolved to — the commit the run produced and the gates judged
// (landpoll.AutoMergeHooks). "" with a nil error when the local branch is gone:
// there is then no judged head, and the merge pass refuses to merge.
// ErrNoWorktrees without a worktree manager that can read a branch tip,
// ErrNoRunBranch when none is stamped.
func (s *Service) HeadSHA(phaseID int64) (string, error) {
	tipper, ok := s.Wt.(branchTipper)
	if !ok {
		return "", ErrNoWorktrees
	}
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return "", err
	}
	if info.RunBranch == "" {
		return "", ErrNoRunBranch
	}
	root, err := s.runRoot(info)
	if err != nil {
		return "", err
	}
	return tipper.BranchTip(root, info.RunBranch)
}

// RecordMerge is RecordAutoMerge under the name landpoll.AutoMergeHooks asks for.
func (s *Service) RecordMerge(phaseID int64, headSHA string) error {
	return s.RecordAutoMerge(phaseID, headSHA)
}

// RecordAutoMerge records the autopilot's merge of the phase's change request at
// headSHA: a decided `(auto: merge)` D-n under the phase doc's `## Decisions`,
// naming the change request and the head the merge was pinned to. The row is
// minted first (the doc line needs its number) and taken back out when the doc
// write fails, so no D-n exists that the doc never names — autoLand's shape. The
// doc is written where its plan's state says (a merged plan's goes to the plan's
// record, as the merge's [LAND] tick does).
func (s *Service) RecordAutoMerge(phaseID int64, headSHA string) error {
	if s.DB == nil {
		return ErrPhaseNotFound
	}
	var (
		taskID         int64
		docPath, prURL string
	)
	err := s.DB.QueryRow(`SELECT workspace_task_id, COALESCE(doc_path, ''), COALESCE(pr_url, '') FROM epic_phases WHERE id = ?`,
		phaseID).Scan(&taskID, &docPath, &prURL)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPhaseNotFound
		}
		return fmt.Errorf("record auto merge: phase %d: %w", phaseID, err)
	}
	if docPath == "" {
		return fmt.Errorf("record auto merge: phase %d has no doc", phaseID)
	}
	question := autoMergeQuestion(prURL)
	answer := "merged at " + strings.TrimSpace(headSHA)
	var minted *store.Decision
	err = rewritePlanDoc(s.DB, phaseID, docPath, planstate.WriterLand,
		fmt.Sprintf("docs(specs): record phase %d merged by the autopilot", phaseSeq(s.DB, phaseID)),
		func(body string) (string, error) {
			d, err := store.InsertAutoDecision(s.DB, taskID, phaseID, question, answer, s.ts())
			if err != nil {
				return "", fmt.Errorf("record the decision: %w", err)
			}
			minted = &d
			return wsingest.AppendPhaseDecision(body, wsingest.FormatPhaseDecisionLine(d.Seq, autoMergeSource, question, answer)), nil
		})
	if err != nil {
		if minted != nil {
			if derr := store.DeleteDecision(s.DB, minted.ID); derr != nil {
				log.Printf("warning: phaserun: phase=%d auto-merge %s left without its doc line: %v", phaseID, minted.DecisionID, derr)
			}
		}
		return fmt.Errorf("record auto merge: phase %d: %w", phaseID, err)
	}
	log.Printf("phaserun: phase=%d autopilot merge recorded as %s at %s", phaseID, minted.DecisionID, headSHA)
	return nil
}

// autoMergeQuestion is the merge decision's question: what was merged and on
// which grounds.
func autoMergeQuestion(prURL string) string {
	what := "the phase's change request"
	if u := strings.TrimSpace(prURL); u != "" {
		what = "change request " + u
	}
	return "autopilot merged " + what + " — verify, review, test-first and CI green"
}
