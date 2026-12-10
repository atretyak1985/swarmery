package phaserun

// The SC ↔ test trace (internal/sctrace, migration 0147, SC-7).
//
// Two entry points, one per way a phase can prove its `**Covers:**` ids:
//
//   - specTraceTested runs right after the test-first check stamps its verdict
//     (tddCheck — so a rerun-check refreshes it too). The tags are read from the
//     check's own red commit: a tag there is backed by suites that failed red and
//     passed green, which is the only thing allowed to read `verified`.
//   - specTraceUntested runs for a `**TDD:** off` phase that finished: with no
//     red commit to read, a tagged test file the run CHANGED is `partial` — a
//     claim with a test behind it, never a proof.
//
// Both are no-ops below effective quality standard: at `off` nothing is
// computed, so the Spec tab stays exactly what it was. Neither ever fails a
// run — the trace is a reading, and a reading that could not be taken is logged
// and left absent rather than written as `none`.

import (
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/sctrace"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// specTraceTested traces the phase's Covers ids against the red commit the
// test-first check just judged. A verdict reached before the history was read
// (no red commit) is skipped: it says nothing about any test.
func (s *Service) specTraceTested(phaseID int64, info phaseInfo, v tddcheck.Verdict, suites []tddcheck.Suite) {
	if v.RedCommit == "" {
		return
	}
	taskID, covers, ok := s.traceTarget(phaseID)
	if !ok {
		return
	}
	tests := testFiles(v.RedFiles, suites)
	tags := sctrace.Tags(info.RepoRoot, v.RedCommit, tests, s.Git)
	s.writeTrace(phaseID, taskID, covers, tags, v.Verdict, true)
}

// specTraceUntested traces a finished `**TDD:** off` run: the test files it
// changed (base..branch), read at the branch, give `partial` for each Covers id
// they mention and `none` for the rest.
func (s *Service) specTraceUntested(phaseID int64, info phaseInfo, acq worktree.Acquired, endState string) {
	if info.TDDMode == TDDOn || endState != "done" || acq.Branch == "" || info.RepoRoot == "" {
		return
	}
	taskID, covers, ok := s.traceTarget(phaseID)
	if !ok {
		return
	}
	base := s.verifyBaseFor(phaseID, info.RepoRoot, acq.StartPoint, acq.Branch)
	rng := acq.Branch
	if base != "" {
		rng = base + ".." + acq.Branch
	}
	out, err := s.Git.Run(info.RepoRoot, "diff", "--name-only", rng)
	if err != nil {
		log.Printf("warning: phaserun: phase=%d spec trace skipped, the run's changed files are unreadable: %v", phaseID, err)
		return
	}
	var changed []string
	for _, line := range strings.Split(out, "\n") {
		if f := strings.TrimSpace(line); f != "" {
			changed = append(changed, f)
		}
	}
	tests := testFiles(changed, tddcheck.Suites(projectJSONPaths(info)...))
	tags := sctrace.Tags(info.RepoRoot, acq.Branch, tests, s.Git)
	s.writeTrace(phaseID, taskID, covers, tags, "", false)
}

// traceTarget answers whether this phase is traced at all — git wired, quality
// at least standard, a Covers declaration — and the plan and ids to trace.
func (s *Service) traceTarget(phaseID int64) (taskID int64, covers []string, ok bool) {
	if s.Git == nil {
		return 0, nil, false
	}
	if !quality.AtLeast(quality.Level(s.qualityLevelOf(phaseID)), quality.Standard) {
		return 0, nil, false
	}
	var js string
	if err := s.DB.QueryRow(`SELECT workspace_task_id, COALESCE(covers, '[]') FROM epic_phases WHERE id = ?`, phaseID).
		Scan(&taskID, &js); err != nil {
		log.Printf("warning: phaserun: phase=%d spec trace skipped, the phase row is unreadable: %v", phaseID, err)
		return 0, nil, false
	}
	if err := json.Unmarshal([]byte(js), &covers); err != nil || len(covers) == 0 {
		return 0, nil, false
	}
	return taskID, covers, true
}

// writeTrace upserts one row per Covers id, merged so a later phase never
// downgrades what an earlier one proved.
func (s *Service) writeTrace(phaseID, taskID int64, covers []string, tags map[string][]string, verdict string, tddOn bool) {
	now := s.clock().UTC().Format(time.RFC3339)
	for _, cid := range covers {
		tests := tags[cid]
		next := sctrace.Trace{State: sctrace.State(len(tests) > 0, verdict, tddOn), Tests: tests, PhaseID: phaseID}
		if err := sctrace.Upsert(s.DB, taskID, cid, next, now); err != nil {
			log.Printf("error: phaserun: phase=%d could not write the spec trace for %s: %v", phaseID, cid, err)
		}
	}
}

// testFiles keeps the paths that are tests: the project's declared suites
// decide when it has any, sctrace.LooksLikeTest when it has none — a tag in a
// non-test file is never a test proving anything.
func testFiles(files []string, suites []tddcheck.Suite) []string {
	var out []string
	for _, f := range files {
		if isTestFile(f, suites) {
			out = append(out, f)
		}
	}
	return out
}

func isTestFile(f string, suites []tddcheck.Suite) bool {
	if len(suites) == 0 {
		return sctrace.LooksLikeTest(f)
	}
	for _, s := range suites {
		if s.Matches(f) {
			return true
		}
	}
	return false
}
