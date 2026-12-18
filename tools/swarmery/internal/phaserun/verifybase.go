package phaserun

// Verification base and run-branch recovery — what "Verify again" needs when a
// finished phase's git state has moved on since the run recorded it.
//
// The real-world drifts behind it:
//
//   - The recorded run_start_point is stale. The run was cut from a local base
//     branch that was never pulled, and the executor then merged the upstream
//     base into the run branch to resolve conflicts. run_start_point...branch
//     then spans every PR merged upstream in between (416 files against a
//     150-file bound), so the verifier answers `inconclusive` forever.
//     effectiveVerifyBase moves the base forward to the newest base commit the
//     branch merged in, which is what the phase's own work sits on.
//
//   - The local run branch is gone. Landing deletes swarm/phase-<id> once its PR
//     merges, but the remote copy survives. "Verify again" refused with
//     no-run-branch, which the dashboard showed far from the button, so the click
//     looked dead. restoreRunBranch recreates the local branch from the remote
//     copy — a pure ref creation, nothing is overwritten.
//
//   - The run branch was FAST-FORWARDED onto a moved base. The run was cut from
//     a base that lacked a dependency landed on the remote minutes earlier; the
//     executor fetched and ran `git merge --ff-only` before its first commit. A
//     fast-forward leaves no merge commit, so the dependency's squash commit
//     reads as the run's own first commit: the test-first check failed a run
//     whose real first commit held only tests, and the review diff carried the
//     dependency's files. fastForwardedBase moves the base to where the branch
//     leaves the base line.
//
//   - The run was cut from a branch the base line does not hold. The main
//     checkout sat on a local branch one unpushed commit ahead of the default
//     branch, the dependency landed on the remote a minute earlier, and the
//     executor merged the remote base line in before its first commit. The
//     start point is not an ancestor of what was merged in, so the base stayed
//     put and the churn check charged the run with every test the dependency
//     had renamed. mergedInBase moves the base to the merge commit itself
//     (cleanBaseMerge).
//
//   - Neither copy survives. A host that squash-merges and deletes the PR's head
//     branch leaves no remote copy, and the squash commit is not the run's
//     history (the red commit the test-first check reads is not on it). So
//     DeleteRunBranch keeps a landed phase's tip under LandedArchiveRef before
//     it deletes the branch, and restoreRunBranch falls back to that archive.

import (
	"fmt"
	"log"
	"strconv"
	"strings"
)

// effectiveVerifyBase returns the diff base a verifier should grade branch
// against: start itself, unless the run branch took in a newer commit of the
// same base line after it was cut — by a merge (mergedInBase) or by a
// fast-forward or rebase (fastForwardedBase). Every git failure and every
// unparsable answer falls back to start: an unmeasurable history is no reason
// to move the base, and start is what the verifier used before this existed.
func (s *Service) effectiveVerifyBase(dir, start, branch string) string {
	if s.Git == nil || dir == "" || start == "" || branch == "" {
		return start
	}
	// One read decides whether there is a history to measure at all: a branch
	// that does not resolve costs this single call and keeps start.
	out, err := s.Git.Run(dir, "rev-parse", "--verify", "--quiet", branch+"^{commit}")
	tip := strings.TrimSpace(out)
	if err != nil || tip == "" {
		return start
	}
	return s.fastForwardedBase(dir, s.mergedInBase(dir, start, branch), branch, tip)
}

// mergedInBase returns start, unless the branch's first-parent history (since
// start) contains a two-parent merge whose merged-in side
//
//   - descends from start (it is the same base line, moved forward), and
//   - holds none of the branch's own first-parent commits (it is the base the
//     work was merged ONTO, not a side branch of the phase's own work).
//
// The newest such merged-in commit wins.
//
// A run cut from a branch the base line does not hold (a local commit that was
// never pushed, an unlanded dependency's tip) fails the first test: what it
// merged in does not descend from start. The base then moves to the merge
// commit itself, when cleanBaseMerge says the merge is the base line arriving
// and nothing else.
func (s *Service) mergedInBase(dir, start, branch string) string {
	rng := start + ".." + branch
	merges, err := s.Git.Run(dir, "rev-list", "--first-parent", "--merges", "--parents", rng)
	if err != nil {
		return start
	}
	var candidates [][]string // <merge> <first parent> <merged-in>, newest first, as rev-list prints them
	for _, line := range strings.Split(strings.TrimSpace(merges), "\n") {
		if f := strings.Fields(line); len(f) == 3 { // octopus skipped
			candidates = append(candidates, f)
		}
	}
	if len(candidates) == 0 {
		return start
	}
	own, ok := s.ownCommitCount(dir, rng)
	if !ok || own == 0 {
		return start
	}
	var baseLine []string // read once, and only when a candidate needs it
	for _, f := range candidates {
		merge, first, c := f[0], f[1], f[2]
		if _, err := s.Git.Run(dir, "merge-base", "--is-ancestor", start, c); err == nil {
			if n, ok := s.ownCommitCount(dir, c+".."+branch); !ok || n != own {
				continue // the merged-in side already holds some of the phase's own commits
			}
			return c
		}
		if baseLine == nil {
			baseLine = append(s.baseLineRefs(dir, branch), s.defaultRef(dir))
		}
		if s.cleanBaseMerge(dir, merge, first, c, branch, own, baseLine) {
			return merge
		}
	}
	return start
}

// cleanBaseMerge reports whether merge — a first-parent merge of the run branch
// whose merged-in side c does not descend from the run's start — is the base
// line arriving and nothing else, so the phase's own work is exactly what
// follows it:
//
//   - c is on the base line (an ancestor of one of baseLine) — a side branch of
//     the phase's own making is its work, not its base;
//   - every one of the phase's own commits comes after the merge;
//   - the merge's tree is what git makes of its two parents unaided — a
//     resolved conflict, or anything else edited into the merge, is the run's
//     own change and has to stay in the diff.
//
// Every git failure reads as no; a git without `merge-tree --write-tree`
// (< 2.38) therefore never moves the base this way.
func (s *Service) cleanBaseMerge(dir, merge, first, c, branch string, own int, baseLine []string) bool {
	onLine := false
	for _, ref := range baseLine {
		if ref == "" {
			continue
		}
		if _, err := s.Git.Run(dir, "merge-base", "--is-ancestor", c, ref); err == nil {
			onLine = true
			break
		}
	}
	if !onLine {
		return false
	}
	if n, ok := s.ownCommitCount(dir, merge+".."+branch); !ok || n != own {
		return false
	}
	unaided, err := s.Git.Run(dir, "merge-tree", "--write-tree", first, c)
	if err != nil {
		return false // a conflict (exit 1) or no such command
	}
	tree, err := s.Git.Run(dir, "rev-parse", "--verify", "--quiet", merge+"^{tree}")
	if err != nil {
		return false
	}
	tree, unaided = strings.TrimSpace(tree), strings.TrimSpace(unaided)
	return tree != "" && tree == unaided
}

// fastForwardedBase moves base forward to the commit where branch leaves the
// base line, when that commit is newer than base. It covers what mergedInBase
// cannot see: a branch fast-forwarded (or rebased) onto a base that moved after
// the run was cut has no merge commit, and base..branch then holds the base
// line's commits ahead of the phase's own.
//
// A base-line ref moves the base only when its merge base with the branch
//
//   - descends from base (the same line, further on — a stacked run's start is
//     a dependency tip the base line does not hold, and stays put), and
//   - is not the branch tip (a base line holding the whole branch says the work
//     landed, not where it started).
func (s *Service) fastForwardedBase(dir, base, branch, tip string) string {
	for _, ref := range s.baseLineRefs(dir, branch) {
		out, err := s.Git.Run(dir, "merge-base", ref, branch)
		fork := strings.TrimSpace(out)
		if err != nil || fork == "" || fork == base || fork == tip {
			continue
		}
		if _, err := s.Git.Run(dir, "merge-base", "--is-ancestor", base, fork); err != nil {
			continue
		}
		base = fork
	}
	return base
}

// baseLineRefs names the line the repository's work lands on, as seen from dir
// (the repo or any worktree of it): the branch the main checkout is on, then
// that branch's upstream when it has one. Empty when the main checkout is
// detached or sits on the run branch itself, and on any git failure.
func (s *Service) baseLineRefs(dir, branch string) []string {
	out, err := s.Git.Run(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil
	}
	// The first record is the main checkout; records are separated by a blank line.
	first, _, _ := strings.Cut(strings.TrimLeft(out, "\n"), "\n\n")
	local := ""
	for _, line := range strings.Split(first, "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "branch refs/heads/"); ok {
			local = name
		}
	}
	if local == "" || local == branch || strings.HasPrefix(local, "-") {
		return nil
	}
	refs := []string{"refs/heads/" + local}
	up, err := s.Git.Run(dir, "rev-parse", "--verify", "--quiet", "--symbolic-full-name", local+"@{upstream}")
	if up = strings.TrimSpace(up); err == nil && strings.HasPrefix(up, "refs/") {
		refs = append(refs, up)
	}
	return refs
}

// ownCommitCount counts the non-merge first-parent commits in rng.
func (s *Service) ownCommitCount(dir, rng string) (int, bool) {
	out, err := s.Git.Run(dir, "rev-list", "--count", "--first-parent", "--no-merges", rng)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	return n, err == nil
}

// verifyBaseFor is effectiveVerifyBase with the move logged, so a verdict's
// base can be traced back to why it differs from run_start_point.
func (s *Service) verifyBaseFor(phaseID int64, dir, start, branch string) string {
	base := s.effectiveVerifyBase(dir, start, branch)
	if base != start {
		log.Printf("phaserun: phase=%d verify base moved %s -> %s (newest base merged into %s)",
			phaseID, shortSHA(start), shortSHA(base), branch)
	}
	return base
}

// restoreRunBranch recreates refs/heads/<branch> from a remote-tracking copy
// when the local branch is missing. origin is preferred; otherwise exactly one
// remote must carry it — two remotes with the branch would be a guess. Returns
// the restored tip, or "" when nothing was restored. It never touches an
// existing local branch: `git branch` refuses one.
func (s *Service) restoreRunBranch(repoRoot, branch string) (string, error) {
	if s.Git == nil || repoRoot == "" || branch == "" {
		return "", nil
	}
	out, err := s.Git.Run(repoRoot, "for-each-ref", "--format=%(refname)", "refs/remotes/")
	if err != nil {
		return "", fmt.Errorf("list remote branches: %w", err)
	}
	var matches []string
	preferred := ""
	for _, ref := range strings.Split(strings.TrimSpace(out), "\n") {
		ref = strings.TrimSpace(ref)
		rest, ok := strings.CutPrefix(ref, "refs/remotes/")
		if !ok {
			continue
		}
		remote, name, ok := strings.Cut(rest, "/")
		if !ok || name != branch {
			continue
		}
		matches = append(matches, ref)
		if remote == "origin" {
			preferred = ref
		}
	}
	if preferred == "" {
		if len(matches) == 1 {
			preferred = matches[0]
		} else if len(matches) == 0 && s.refResolves(repoRoot, LandedArchiveRef(branch)) {
			preferred = LandedArchiveRef(branch)
		} else {
			return "", nil
		}
	}
	if _, err := s.Git.Run(repoRoot, "branch", "--no-track", branch, preferred); err != nil {
		return "", fmt.Errorf("restore %s from %s: %w", branch, preferred, err)
	}
	tip := s.branchTip(repoRoot, branch)
	if tip != "" {
		log.Printf("phaserun: restored run branch %s from %s at %s", branch, preferred, shortSHA(tip))
	}
	return tip, nil
}

// LandedArchiveRef is where DeleteRunBranch keeps a landed phase's run-branch tip:
// outside refs/heads (no branch listing, no `git branch -D` sweep), yet a real
// ref, so gc keeps the commits and restoreRunBranch can recreate the branch.
func LandedArchiveRef(branch string) string { return "refs/swarmery/landed/" + branch }

// refResolves reports whether ref names a commit in repoRoot.
func (s *Service) refResolves(repoRoot, ref string) bool {
	if s.Git == nil {
		return false
	}
	_, err := s.Git.Run(repoRoot, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}

// archiveLandedTip keeps tip under LandedArchiveRef(branch) when the phase has
// landed, just before its run branch is deleted. Best effort for DeleteRunBranch:
// a failure is logged and the delete goes on — the archive is the net under a
// later grade, not a precondition of cleaning up. ReleaseMergedCheckout reads
// archived: it removes a checkout whose branch carries unpushed commits only
// once the tip is kept here.
func (s *Service) archiveLandedTip(phaseID int64, repoRoot, branch, tip string) (archived bool) {
	if s.Git == nil || tip == "" {
		return false
	}
	if !s.phaseLanded(phaseID) {
		return false
	}
	ref := LandedArchiveRef(branch)
	if _, err := s.Git.Run(repoRoot, "update-ref", ref, tip); err != nil {
		log.Printf("warning: phaserun: phase=%d landed archive %s: %v", phaseID, ref, err)
		return false
	}
	log.Printf("phaserun: kept landed run branch %s at %s as %s (phase=%d)", branch, shortSHA(tip), ref, phaseID)
	return true
}

// phaseLanded reports whether the phase's work reached the default branch
// (landing_state 'merged' or a stamped landed_at) — the same fact
// ReverifyEligible's Landed carries. A read failure is logged and reads false.
func (s *Service) phaseLanded(phaseID int64) bool {
	var landed bool
	if err := s.DB.QueryRow(`SELECT (COALESCE(landing_state, '') = 'merged' OR landed_at IS NOT NULL)
		FROM epic_phases WHERE id = ?`, phaseID).Scan(&landed); err != nil {
		log.Printf("warning: phaserun: phase=%d read landing: %v", phaseID, err)
		return false
	}
	return landed
}
