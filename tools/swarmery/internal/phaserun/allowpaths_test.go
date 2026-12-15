package phaserun

import (
	"errors"
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// appsGuardDoc protects a whole app tree, as bloomblum phase 65's doc did.
const appsGuardDoc = "# Phase 1 — Client pages\nStatus: Pending\n\n## Acceptance Criteria\n\n- [ ] a\n\n## Guard\n\n" +
	"```yaml\nkind: guard\nprotected_paths:\n  - \"apps/client/**\"\nstop_if:\n  - protected path\n```\n\n## Completion Report\n"

// raisePathlessStop raises a protected-path stop that names no `paths:` — the
// page the agent needs does not exist yet (bloomblum phase 65, 2026-12-12).
func raisePathlessStop(t *testing.T) (s *Service, taskID, p1 int64, docPath string) {
	t.Helper()
	s, _, _, taskID, p1, docPath = stopService(t)
	mustWriteDoc(t, docPath, appsGuardDoc)
	raw := guardJSONWithStop(t, GuardResult{HasGuard: true, ProtectedPaths: []string{"apps/client/**"}}, &StopPayload{
		Trigger: mdfence.StopTriggerProtectedPath, Reason: "the account page lives under apps/client and does not exist yet",
		Options: []mdfence.StopOption{{ID: GuardOptionAllow, Label: "Allow"}, {ID: "skip", Label: "Skip"}},
	})
	if _, _, err := store.UpsertStopDecision(s.DB, taskID, p1, "r", []string{GuardOptionAllow, "skip"}, raw, s.ts()); err != nil {
		t.Fatal(err)
	}
	return s, taskID, p1, docPath
}

func TestAllowOnPathlessStopNeedsPaths(t *testing.T) {
	s, taskID, p1, _ := raisePathlessStop(t)
	_, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: GuardOptionAllow}, answerAt(t))
	if !errors.Is(err, ErrAllowNeedsPaths) {
		t.Fatalf("allow without paths: %v, want ErrAllowNeedsPaths", err)
	}
	if d, _ := store.GetTaskDecision(s.DB, taskID, "D-1"); d.Status != store.DecisionUndecided {
		t.Fatalf("decision = %+v, want it still open", d)
	}
}

func TestAllowOnPathlessStopWritesTheOperatorsPaths(t *testing.T) {
	s, taskID, p1, docPath := raisePathlessStop(t)
	d, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1",
		GuardAnswer{Option: GuardOptionAllow, Paths: []string{"apps/client/src/app/**"}}, answerAt(t))
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != store.DecisionDecided {
		t.Fatalf("decision = %+v, want decided", d)
	}
	g, perr := mdfence.ParseGuard(readFileT(t, docPath))
	if perr != nil || !reflect.DeepEqual(g.Allow, []string{"apps/client/src/app/**"}) {
		t.Fatalf("allow = %q, %v", g.Allow, perr)
	}
	// What the next run's hook checks: the new page is allowed, the rest of the
	// app stays protected.
	if !mdfence.GuardAllowed(g.Allow, "apps/client/src/app/account/page.tsx") {
		t.Error("the allowed glob does not release a page under it")
	}
	if mdfence.GuardAllowed(g.Allow, "apps/client/src/lib/api.ts") {
		t.Error("the allow released a file outside the operator's glob")
	}
}

func TestAllowPathOutsideEveryProtectedGlobRefused(t *testing.T) {
	s, taskID, p1, docPath := raisePathlessStop(t)
	before := readFileT(t, docPath)
	for _, bad := range [][]string{{"docs/**"}, {"../etc/passwd"}, {"/abs/path"}, {".swarmery/plan/x.md"}, {""}} {
		_, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: GuardOptionAllow, Paths: bad}, answerAt(t))
		if !errors.Is(err, ErrDecisionBadOption) {
			t.Errorf("paths %q: %v, want ErrDecisionBadOption", bad, err)
		}
	}
	if readFileT(t, docPath) != before {
		t.Fatal("a refused allow changed the doc")
	}
}

// A guard decision whose refusals named no file it could release takes the
// operator's paths the same way.
func TestAllowOnPathlessGuardDecisionNeedsPaths(t *testing.T) {
	s, _, _, taskID, p1, docPath := stopService(t)
	mustWriteDoc(t, docPath, appsGuardDoc)
	guard := GuardResult{HasGuard: true, ProtectedPaths: []string{"apps/client/**"}, GuardBlocks: []GuardLogLine{{Malformed: true}}, GuardBlocksTotal: 1}
	if _, _, err := store.UpsertStopDecision(s.DB, taskID, p1, guardQuestion(guard), GuardOptions, guardJSON(guard), s.ts()); err != nil {
		t.Fatal(err)
	}
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: GuardOptionAllow}, answerAt(t)); !errors.Is(err, ErrAllowNeedsPaths) {
		t.Fatalf("allow without paths: %v, want ErrAllowNeedsPaths", err)
	}
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1",
		GuardAnswer{Option: GuardOptionAllow, Paths: []string{"apps/client/src/app/**"}}, answerAt(t)); err != nil {
		t.Fatal(err)
	}
	g, _ := mdfence.ParseGuard(readFileT(t, docPath))
	if !reflect.DeepEqual(g.Allow, []string{"apps/client/src/app/**"}) {
		t.Fatalf("allow = %q", g.Allow)
	}
}
