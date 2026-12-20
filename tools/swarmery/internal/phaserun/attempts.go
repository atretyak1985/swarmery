package phaserun

// Attempt history (proportional quality gates, phase 14, AD-14): a relaunch the
// operator answered — the test-first `relaunch`, phase 6's `raise-quality` —
// discards the run branch and its commits. Before it does, the branch tip is
// archived under refs/swarmery/attempts/phase-<id>/<n> and an entry is appended
// to the doc's `## Attempts` section with the outcome, the answer, the archived
// ref and the Completion Report the attempt had written. The fresh run starts
// from a clean slate; the plan no longer forgets the attempt was made.
//
// Refs are local history: never pushed, never pruned (a next-wave item).

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// ErrNoAttemptArchive: the worktree manager cannot archive a branch, so a
// relaunch — which would destroy the branch's commits with no record — is
// refused.
var ErrNoAttemptArchive = errors.New("the worktree manager cannot archive the run branch; relaunch refused")

// attemptArchiver is the optional part of the worktree manager the relaunch
// needs (*worktree.Manager implements it). Optional rather than a
// runcore.WorktreeManager method for the reason branchTipper gives.
type attemptArchiver interface {
	ArchiveRef(repoRoot, branch, ref string) (tip string, err error)
	ListRefs(repoRoot, prefix string) ([]string, error)
}

// attemptRefPrefix is the namespace of phase phaseID's archived attempts.
func attemptRefPrefix(phaseID int64) string {
	return fmt.Sprintf("refs/swarmery/attempts/phase-%d/", phaseID)
}

// attemptBy is who answers a relaunch: always the operator — nothing in the
// daemon answers one on its own.
const attemptBy = "operator"

// archiveAttempt archives the phase's run branch under the next free attempt
// ref and returns the attempt it describes (everything but Unticked and Report,
// which the doc rewrite fills). n is 1 + the highest attempt number among the
// phase's refs AND the doc's entries: the refs decide (a hand-edited doc can
// never make two attempts share a ref), the doc only keeps an attempt that had
// no branch from repeating a number.
//
// A phase with no recorded run branch, or whose branch git no longer has, gets
// an attempt with no Ref — "Commits: none". An archive git refuses is an error:
// the caller must not delete the branch.
func (s *Service) archiveAttempt(info phaseInfo, cause, decisionID, answer string) (wsingest.Attempt, error) {
	a := wsingest.Attempt{
		At: s.ts(), Outcome: cause, DecisionID: decisionID, Answer: answer, By: attemptBy,
	}
	arch, ok := s.Wt.(attemptArchiver)
	if !ok {
		return a, ErrNoAttemptArchive
	}
	if info.ProjectPath == "" {
		return a, ErrNoPath
	}
	root, err := s.runRoot(info)
	if err != nil {
		return a, err
	}
	prefix := attemptRefPrefix(info.ID)
	refs, err := arch.ListRefs(root, prefix)
	if err != nil {
		return a, fmt.Errorf("list attempt refs: %w", err)
	}
	high := 0
	for _, ref := range refs {
		if n, err := strconv.Atoi(strings.TrimPrefix(ref, prefix)); err == nil && n > high {
			high = n
		}
	}
	if body, err := os.ReadFile(info.DocPath); err == nil {
		for _, prev := range wsingest.ParseAttempts(string(body)) {
			if prev.N > high {
				high = prev.N
			}
		}
	}
	a.N = high + 1
	if info.RunBranch == "" {
		return a, nil
	}
	ref := prefix + strconv.Itoa(a.N)
	tip, err := arch.ArchiveRef(root, info.RunBranch, ref)
	if err != nil {
		return a, fmt.Errorf("archive run branch %s: %w", info.RunBranch, err)
	}
	if tip == "" {
		return a, nil // the branch is already gone: nothing to keep
	}
	a.Ref, a.Tip, a.Base = ref, tip, info.RunStartPoint
	return a, nil
}

// attemptOutcome is what an attempt entry says about why the run was
// discarded: the test-first verdict for a test-first decision, the review
// hand-over for a review one.
func (s *Service) attemptOutcome(phaseID int64, d store.Decision) string {
	if store.IsTDDDecision(d) {
		v, _ := s.stampedTDD(phaseID)
		out := "test-first " + v.Verdict
		if v.Check != "" || v.Class != "" {
			out += fmt.Sprintf(" — check %s, class %s", v.Check, v.Class)
		}
		if v.Reason != "" {
			out += ": " + v.Reason
		}
		return out
	}
	var (
		cause, reason string
		round         int
	)
	err := s.DB.QueryRow(`SELECT cause, reason, round FROM review_handovers WHERE phase_id = ? ORDER BY id DESC LIMIT 1`, phaseID).
		Scan(&cause, &reason, &round)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return "review failed after the automatic fix rounds"
	}
	out := fmt.Sprintf("review hand-over (%s, round %d)", cause, round)
	if reason != "" {
		out += ": " + reason
	}
	return out
}

// recordAttempt is the doc half of a relaunch, under the doc lock the caller
// holds: the attempt entry appended (the old Completion Report moved into it)
// and the executable criteria unticked, in ONE atomic write. The count of
// unticked criteria is taken after the report moved, so a `- [x]` line quoted
// from the report is neither counted nor flipped.
func recordAttempt(docPath string, a wsingest.Attempt) error {
	body, err := os.ReadFile(docPath)
	if err != nil {
		return fmt.Errorf("read phase doc: %w", err)
	}
	doc, err := attemptDoc(string(body), a)
	if err != nil {
		return err
	}
	if err := wsingest.WriteDocAtomic(docPath, doc); err != nil {
		return fmt.Errorf("write phase doc: %w", err)
	}
	return nil
}

// attemptDoc is recordAttempt's rewrite of a doc body: the attempt entry
// appended (the old Completion Report moved into it) and the executable
// criteria unticked. Pure.
func attemptDoc(body string, a wsingest.Attempt) (string, error) {
	probe, err := wsingest.AppendAttempt(body, a)
	if err != nil {
		return "", err
	}
	_, a.Unticked = wsingest.UntickExecutable(probe)
	doc, err := wsingest.AppendAttempt(body, a)
	if err != nil {
		return "", err
	}
	doc, _ = wsingest.UntickExecutable(doc)
	return doc, nil
}
