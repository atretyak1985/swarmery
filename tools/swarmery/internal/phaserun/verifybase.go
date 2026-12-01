package phaserun

// Verification base and run-branch recovery — what "Verify again" needs when a
// finished phase's git state has moved on since the run recorded it.
//
// Two real-world drifts, both seen on 2026-11-30 (bloomblum phase 36):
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

import (
	"fmt"
	"log"
	"strconv"
	"strings"
)

// effectiveVerifyBase returns the diff base a verifier should grade branch
// against: start itself, unless the branch's first-parent history (since start)
// contains a two-parent merge whose merged-in side
//
//   - descends from start (it is the same base line, moved forward), and
//   - holds none of the branch's own first-parent commits (it is the base the
//     work was merged ONTO, not a side branch of the phase's own work).
//
// The newest such merged-in commit wins. Every git failure and every unparsable
// answer falls back to start: an unmeasurable history is no reason to move the
// base, and start is what the verifier used before this existed.
func (s *Service) effectiveVerifyBase(dir, start, branch string) string {
	if s.Git == nil || dir == "" || start == "" || branch == "" {
		return start
	}
	rng := start + ".." + branch
	merges, err := s.Git.Run(dir, "rev-list", "--first-parent", "--merges", "--parents", rng)
	if err != nil {
		return start
	}
	var candidates []string // newest first, as rev-list prints them
	for _, line := range strings.Split(strings.TrimSpace(merges), "\n") {
		if f := strings.Fields(line); len(f) == 3 { // <merge> <first parent> <merged-in>; octopus skipped
			candidates = append(candidates, f[2])
		}
	}
	if len(candidates) == 0 {
		return start
	}
	own, ok := s.ownCommitCount(dir, rng)
	if !ok || own == 0 {
		return start
	}
	for _, c := range candidates {
		if _, err := s.Git.Run(dir, "merge-base", "--is-ancestor", start, c); err != nil {
			continue // not on start's line (or unreadable)
		}
		if n, ok := s.ownCommitCount(dir, c+".."+branch); !ok || n != own {
			continue // the merged-in side already holds some of the phase's own commits
		}
		return c
	}
	return start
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
		if len(matches) != 1 {
			return "", nil
		}
		preferred = matches[0]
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
