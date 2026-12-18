package planmigrate_test

// SC-15: a plan whose phase doc says `Status: In progress` is being worked on,
// so it is left where it is (active-run) — even with no run of it in the
// database, the way a phase executed by hand leaves none. Options.HoldInProgress
// asks for that rule; `swarmery migrate-plans` sets it unless the operator
// passes --include-in-progress for rows left stale by work that ended.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planmigrate"
)

// inProgressRow is the bare header row every fixture plan's phase-2 doc carries.
const inProgressRow = "Status: In progress — task 2 of 4"

// setPhaseTwoStatus rewrites the plan's phase-2 header row to `Status: <status>`.
func (f *fixture) setPhaseTwoStatus(t *testing.T, p legacyPlan, status string) {
	t.Helper()
	path := filepath.Join(f.taskDir(p), "plan", phaseTwo)
	raw := readFile(t, path)
	if !strings.Contains(raw, inProgressRow) {
		t.Fatalf("fixture: %s has no %q row", path, inProgressRow)
	}
	writeFile(t, path, strings.Replace(raw, inProgressRow, "Status: "+status, 1))
}

func (f *fixture) holdOptions() planmigrate.Options {
	o := f.options()
	o.HoldInProgress = true
	return o
}

func planMoves(t *testing.T, f *fixture, o planmigrate.Options) map[string]planmigrate.Move {
	t.Helper()
	moves, err := planmigrate.Plan(f.db, o)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	out := map[string]planmigrate.Move{}
	for _, m := range moves {
		if m.Kind == planmigrate.KindPlan {
			out[m.OldID] = m
		}
	}
	return out
}

// SC-15: with no phase or plan run in the database, a phase doc's own
// `Status: In progress` row — bare or bold, phase-N or legacy step-NN doc —
// holds its plan as active-run and names the doc; a plan whose phases say Done
// and Pending moves, numbered as the first that does.
func TestPlanHoldsPlanWhosePhaseDocSaysInProgress(t *testing.T) {
	f := newFixture(t)
	f.setPhaseTwoStatus(t, alpha, "Pending")
	f.setPhaseTwoStatus(t, mike, "Done")
	writeFile(t, filepath.Join(f.taskDir(mike), "plan", "step-03-cleanup.md"),
		"# Step 3 — Cleanup\n\n**Status:** In progress\n\n- [ ] Old rows removed.\n")

	got := planMoves(t, f, f.holdOptions())

	if m := got[alpha.oldID()]; m.Skip != "" || m.NewID != "001-alpha" {
		t.Errorf("alpha (phases Done, Pending): Skip=%q NewID=%q, want it to move as 001-alpha", m.Skip, m.NewID)
	}
	for _, c := range []struct {
		p   legacyPlan
		doc string
	}{{kilo, phaseTwo}, {zulu, phaseTwo}, {mike, "step-03-cleanup.md"}} {
		m := got[c.p.oldID()]
		if m.Skip != planmigrate.SkipActiveRun {
			t.Errorf("%s: Skip=%q, want %q — %s says Status: In progress", c.p.oldID(), m.Skip, planmigrate.SkipActiveRun, c.doc)
			continue
		}
		if !strings.Contains(m.Reason, c.doc) || !strings.Contains(m.Reason, "In progress") {
			t.Errorf("%s: Reason=%q, want it to name %s and its In progress row", c.p.oldID(), m.Reason, c.doc)
		}
		if m.NewID != "" || m.NewDir != "" {
			t.Errorf("%s: a held plan got a target %q %q", c.p.oldID(), m.NewID, m.NewDir)
		}
	}
}

// SC-15: the plan's own README `**Status:** active` row and its spec are not
// phase docs — they never hold the plan.
func TestPlanIgnoresReadmeAndSpecStatusRows(t *testing.T) {
	f := newFixture(t)
	f.setPhaseTwoStatus(t, alpha, "Pending")
	readme := filepath.Join(f.taskDir(alpha), "plan", planReadme)
	raw := readFile(t, readme)
	h1, rest, _ := strings.Cut(raw, "\n")
	writeFile(t, readme, h1+"\n**Started:** 2026-02-05 · **Status:** active\n"+rest)
	writeFile(t, filepath.Join(f.taskDir(alpha), "plan", planSpec), "# Spec\nStatus: In progress\n\n- [ ] **SC-1** — x\n")

	if m := planMoves(t, f, f.holdOptions())[alpha.oldID()]; m.Skip != "" {
		t.Fatalf("alpha: Skip=%q (%s), want it to move — README and spec Status rows are not phase rows", m.Skip, m.Reason)
	}
}

// SC-15: Apply leaves a held plan untouched — no copy, no marker, no alias —
// while the plan beside it moves; without the option the row holds nothing.
func TestApplyWithHoldInProgressLeavesHeldPlanInPlace(t *testing.T) {
	f := newFixture(t)
	f.setPhaseTwoStatus(t, alpha, "Done")
	kiloBefore := snapshot(t, f.taskDir(kilo))

	rep, err := planmigrate.Apply(f.db, f.holdOptions())
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if got := f.specsPlans(t); len(got) != 1 || got[0] != "001-alpha" {
		t.Fatalf("specs/ plan dirs = %v, want [001-alpha] — kilo, mike and zulu say In progress", got)
	}
	if rep.Moved == 0 {
		t.Errorf("Report.Moved = 0, want alpha counted")
	}
	if diff := snapshotDiff(kiloBefore, snapshot(t, f.taskDir(kilo))); diff != "" {
		t.Errorf("the held plan's folder changed:\n%s", diff)
	}
	if markerAtOrAbove(f.taskDir(kilo), f.root) {
		t.Errorf("a .migrated marker covers the held plan %s", kilo.oldID())
	}
	if n := aliasRowsNaming(t, f.db, kilo.oldID()); n != 0 {
		t.Errorf("task_aliases has %d row(s) for the held plan %s, want none", n, kilo.oldID())
	}

	// The operator's override: the same rows, no hold — the rest move.
	if _, err := planmigrate.Apply(f.db, f.options()); err != nil {
		t.Fatalf("Apply without the hold: %v", err)
	}
	if got := f.specsPlans(t); len(got) != 4 {
		t.Errorf("specs/ plan dirs after the run without the hold = %v, want all four", got)
	}
}
