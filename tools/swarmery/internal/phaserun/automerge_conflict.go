package phaserun

// The autopilot merge and a stack of phases.
//
// A dependent phase starts before its dependency merges, on top of the
// dependency's run branch (base.go). The autopilot merge (landpoll, automerge.go)
// then lands the dependency while the dependent's branch still carries its
// commits. Two things follow, and *Service answers both for the merge pass
// (landpoll.AutoMergeHooks):
//
//   - StackedOn: whether another run branch of the plan is built on the head
//     about to be merged. A squash would put that head's content on the base and
//     none of its commits, and the dependent's change request would then conflict
//     in every file the dependency added and the dependent edited — so the pass
//     merges such a phase with a merge commit instead.
//   - RaiseMergeConflict: a merge the host refused for a conflict becomes a
//     decision on the phase. No later tick can clear a conflict, and nothing the
//     autopilot may do resolves one: how the two lines combine is the operator's
//     call. The open decision holds the merge; the answer lets the pass try
//     again, and a conflict that is still there asks again.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// MergeConflictOptionRetry is the daemon's own answer to a merge-conflict
// decision: the operator resolved the conflict, and the merge is tried again.
const MergeConflictOptionRetry = "retry-merge"

// ErrNoGit: the service has no git seam, so it cannot tell what is built on a
// commit. The daemon always wires one.
var ErrNoGit = errors.New("phase runs have no git seam")

// maxMergeConflictDetail bounds the host's answer quoted in the decision.
const maxMergeConflictDetail = 240

// StackedOn reports whether the run branch of another phase of the same plan,
// not yet merged, is built on this phase's work (landpoll.AutoMergeHooks):
//
//   - its tip is headSHA itself (a run that was just cut from it) or a
//     descendant of it; or
//   - it shares with headSHA a commit this phase's run made — the two branches
//     meet past the commit this run started from (epic_phases.run_start_point).
//     That is a dependent cut from this branch before a later fix round moved
//     the head on: it carries the earlier commits all the same.
//
// Any phase of the plan counts, not only a direct dependent — a branch two
// steps up the stack carries the same commits.
//
// Only branches in the repository this phase's run resolved to are measured (a
// multi-repo plan's other repositories hold other history), and only branches
// that still exist. ErrNoGit without a git seam: the merge pass then waits
// rather than pick a method on a guess.
func (s *Service) StackedOn(phaseID int64, headSHA string) (bool, error) {
	headSHA = strings.TrimSpace(headSHA)
	if s.DB == nil {
		return false, ErrPhaseNotFound
	}
	if s.Git == nil {
		return false, ErrNoGit
	}
	if headSHA == "" {
		return false, nil
	}
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return false, err
	}
	root, err := s.runRoot(info)
	if err != nil {
		return false, err
	}
	info.RepoRoot = root
	var startPoint string
	if err := s.DB.QueryRow(`SELECT COALESCE(run_start_point, '') FROM epic_phases WHERE id = ?`, phaseID).Scan(&startPoint); err != nil {
		return false, fmt.Errorf("stacked on: phase %d: %w", phaseID, err)
	}
	startPoint = strings.TrimSpace(startPoint)

	type other struct{ branch, repo string }
	var others []other
	rows, err := s.DB.Query(`
		SELECT COALESCE(run_branch, ''), COALESCE(repo, '') FROM epic_phases
		 WHERE workspace_task_id = ? AND id <> ?
		   AND COALESCE(run_branch, '') <> ''
		   AND COALESCE(landing_state, '') <> ?
		   AND COALESCE(doc_status, '') <> 'skipped'
		 ORDER BY id`, info.WorkspaceTaskID, phaseID, landingMerged)
	if err != nil {
		return false, fmt.Errorf("stacked on: phase %d: %w", phaseID, err)
	}
	for rows.Next() {
		var o other
		if err := rows.Scan(&o.branch, &o.repo); err != nil {
			rows.Close()
			return false, fmt.Errorf("stacked on: phase %d: %w", phaseID, err)
		}
		others = append(others, o)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, fmt.Errorf("stacked on: phase %d: %w", phaseID, err)
	}
	rows.Close()

	// Measured only once the cursor is closed: resolving a repository reads the
	// project registry, and the store runs one connection (depRunBranches).
	for _, o := range others {
		if o.branch == info.RunBranch || !s.sameRepo(info, o.repo) {
			continue
		}
		tip, exists, err := branchTip(s.Git, root, o.branch)
		if err != nil {
			return false, fmt.Errorf("stacked on: phase %d: %w", phaseID, err)
		}
		if !exists {
			continue
		}
		if tip == headSHA {
			return true, nil
		}
		anc, err := isAncestor(s.Git, root, headSHA, tip)
		if err != nil {
			return false, fmt.Errorf("stacked on: phase %d: %w", phaseID, err)
		}
		if anc {
			return true, nil
		}
		shared, err := sharesRunCommits(s.Git, root, headSHA, tip, startPoint)
		if err != nil {
			return false, fmt.Errorf("stacked on: phase %d: %w", phaseID, err)
		}
		if shared {
			return true, nil
		}
	}
	return false, nil
}

// sharesRunCommits reports whether head and tip meet at a commit made after
// startPoint — a commit of the run that started there, which tip therefore
// carries. False when startPoint is unknown (a run from before it was
// recorded), when the two have no common commit, and when they meet at
// startPoint or before it: two branches cut from the same base share only the
// base.
func sharesRunCommits(git worktree.Git, repoRoot, head, tip, startPoint string) (bool, error) {
	if startPoint == "" {
		return false, nil
	}
	out, err := git.Run(repoRoot, "merge-base", head, tip)
	if err != nil {
		if status, ok := exitStatus(err); ok && status == 1 {
			return false, nil
		}
		return false, fmt.Errorf("merge base of %s and %s: %w", head, tip, err)
	}
	base := strings.TrimSpace(out)
	if base == "" || base == startPoint {
		return false, nil
	}
	behind, err := isAncestor(git, repoRoot, base, startPoint)
	if err != nil {
		return false, err
	}
	return !behind, nil
}

// mergeConflictStop is the stop a refused merge raises: the question names the
// change request and what clears the conflict, and the one option says it is
// cleared.
func mergeConflictStop(prURL, runBranch, detail string) *mdfence.Stop {
	what := "запит на злиття цієї фази"
	if u := strings.TrimSpace(prURL); u != "" {
		what = "запит на злиття " + u
	}
	branch := "гілку фази"
	if b := strings.TrimSpace(runBranch); b != "" {
		branch = "гілку `" + b + "`"
	}
	reason := "Автопілот не зміг злити " + what + ": гілка фази конфліктує з базовою. " +
		"Влийте базову гілку в " + branch + " (merge, не rebase), розв'яжіть конфлікт і надішліть коміт — тоді дайте відповідь."
	if d := clipRunes(flatten(detail), maxMergeConflictDetail); d != "" {
		reason += " Відповідь хоста: " + d
	}
	return &mdfence.Stop{
		Trigger: mdfence.StopTriggerMergeConflict,
		Reason:  reason,
		Options: []mdfence.StopOption{{
			ID: MergeConflictOptionRetry, Label: "Конфлікт розв'язано — злити ще раз",
			Consequence: "автопілот спробує злити запит на наступному проході; якщо конфлікт лишився, питання з'явиться знову",
		}},
	}
}

// RaiseMergeConflict opens the operator's decision for a merge of the phase's
// change request that the host refused for a conflict (landpoll.AutoMergeHooks):
// a stop decision with the daemon's own merge-conflict trigger, which no
// autopilot may answer (autopilot.go — the trigger is not one of its own). While
// it is open the merge pass leaves the phase alone (OpenDecisions). A second
// refusal refreshes the same row; a phase with another decision open gets none.
func (s *Service) RaiseMergeConflict(phaseID int64, detail string) error {
	if s.DB == nil {
		return ErrPhaseNotFound
	}
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return err
	}
	var prURL string
	if err := s.DB.QueryRow(`SELECT COALESCE(pr_url, '') FROM epic_phases WHERE id = ?`, phaseID).Scan(&prURL); err != nil {
		return fmt.Errorf("raise merge conflict: phase %d: %w", phaseID, err)
	}
	// Another question already open on the phase holds the merge by itself, and
	// its row is not this one's to rewrite (UpsertStopDecision refreshes the
	// phase's open stop decision whatever it asks). The conflict is raised by the
	// refusal that follows its answer.
	var foreign int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM phase_decisions
		 WHERE phase_id = ? AND status = ? AND COALESCE(guard_json, '') NOT LIKE ?`,
		phaseID, store.DecisionUndecided, `%"trigger":"`+mdfence.StopTriggerMergeConflict+`"%`).Scan(&foreign); err != nil {
		return fmt.Errorf("raise merge conflict: phase %d: %w", phaseID, err)
	}
	if foreign > 0 {
		return nil
	}
	st := mergeConflictStop(prURL, info.RunBranch, detail)
	payload := &StopPayload{Trigger: st.Trigger, Reason: st.Reason, Options: st.Options}
	payload.Options = stopOptions(payload, GuardResult{})
	raw, err := json.Marshal(stopRecord{Stop: payload})
	if err != nil {
		return fmt.Errorf("raise merge conflict: phase %d: %w", phaseID, err)
	}
	d, created, err := store.UpsertStopDecision(s.DB, info.WorkspaceTaskID, phaseID, stopQuestion(st),
		(&mdfence.Stop{Options: payload.Options}).OptionIDs(), string(raw), s.ts())
	if err != nil {
		return fmt.Errorf("raise merge conflict: phase %d: %w", phaseID, err)
	}
	verb := "refreshed"
	if created {
		verb = "raised"
	}
	log.Printf("phaserun: phase=%d merge-conflict decision %s %s", phaseID, d.DecisionID, verb)
	s.notify(info.WorkspaceTaskID)
	return nil
}
