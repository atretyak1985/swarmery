package verify

import (
	"context"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// A verification whose test command the session budget stopped (bloomblum
// phases 63, 69, 79: exit 144 under a 9216 MB budget) used to read as a bare
// "could not conclude". The verdict now names the cap, the budget and the remedy.
func TestVerifierMemoryCapNamedInVerdict(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{out: "jest exited with code 144 before finishing\nVERDICT: INCONCLUSIVE"}, stubTrees{hash: "m1"})
	s.LimitEvents = func(uuid string) []procbudget.Event {
		return []procbudget.Event{{
			Limit: procbudget.LimitMemory, Observed: 9800, Budget: 9216, Unit: "MB",
			Command: "pnpm turbo run test",
			Rerun:   procbudget.Rerun(procbudget.LimitMemory, "pnpm turbo run test", 2, 0, 0, 9216),
		}}
	}
	id := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if got := verdictOf(t, db, id); got != "inconclusive" {
		t.Fatalf("verdict = %q, want inconclusive", got)
	}
	detail := detailOf(t, db, id)
	if !strings.HasPrefix(detail, ClassMemoryCap+":") {
		t.Fatalf("detail = %q, want it to start %q", detail, ClassMemoryCap+":")
	}
	for _, w := range []string{"9216 MB", "rerun one package at a time", "SWARMERY_VERIFY_MEM_MB"} {
		if !strings.Contains(detail, w) {
			t.Errorf("detail = %q, want it to carry %q", detail, w)
		}
	}
}

func TestVerifierWorkerCapNamedInVerdict(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{out: "vendor jest was stopped\nVERDICT: INCONCLUSIVE"}, stubTrees{hash: "w1"})
	s.LimitEvents = func(uuid string) []procbudget.Event {
		return []procbudget.Event{{
			Limit: procbudget.LimitWorkers, Observed: 2, Budget: 1, Unit: "workers",
			Command: "pnpm --filter vendor test",
			Rerun:   procbudget.Rerun(procbudget.LimitWorkers, "pnpm --filter vendor test", 1, 0, 0, 0),
		}}
	}
	id := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	detail := detailOf(t, db, id)
	if !strings.HasPrefix(detail, ClassWorkerCap+":") {
		t.Fatalf("detail = %q, want it to start %q", detail, ClassWorkerCap+":")
	}
	for _, w := range []string{"2 workers", "budget of 1", "--concurrency=1"} {
		if !strings.Contains(detail, w) {
			t.Errorf("detail = %q, want it to carry %q", detail, w)
		}
	}
}

// No event recorded but the transcript shows exit 144 under a memory budget:
// the fallback still names the cap with the grant's budget.
func TestVerifierMemoryCapFallsBackToExit144(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{out: "npm test: Exit code 144\nVERDICT: INCONCLUSIVE"}, stubTrees{hash: "m2"})
	s.LimitEvents = func(string) []procbudget.Event { return nil }
	s.Getenv = func(k string) string {
		if k == runcore.VerifyMemEnv {
			return "8192"
		}
		return ""
	}
	id := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	detail := detailOf(t, db, id)
	if !strings.HasPrefix(detail, ClassMemoryCap+":") || !strings.Contains(detail, "8192 MB") {
		t.Fatalf("detail = %q, want %s with the 8192 MB budget", detail, ClassMemoryCap)
	}
}

// A pass or fail is never rewritten by a limit event: the verifier concluded.
func TestLimitEventDoesNotOverrideAConclusion(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{out: "VERDICT: PASS"}, stubTrees{hash: "m3"})
	s.LimitEvents = func(string) []procbudget.Event {
		return []procbudget.Event{{Limit: procbudget.LimitMemory, Observed: 2, Budget: 1, Unit: "MB"}}
	}
	id := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if got := verdictOf(t, db, id); got != "pass" {
		t.Fatalf("verdict = %q, want pass", got)
	}
}

// SWARMERY_VERIFY_MEM_MB gives a verification its own memory budget: a phase
// stage's grant (derived from the phase's reservation) is copied with the
// verify budget; the executor's grant is not touched.
func TestVerifyMemEnvOverridesTheVerificationBudgetOnly(t *testing.T) {
	s := newTestService(t, testDB(t), &stubRunner{}, stubTrees{})
	env := map[string]string{runcore.VerifyMemEnv: "12288"}
	s.Getenv = func(k string) string { return env[k] }
	phaseGrant := &runcore.Grant{Key: "phase:7", BudgetMemMB: 9216, BudgetWorkers: 2}
	g, untrack := s.runGrant(Target{Key: "phase:7", Grant: phaseGrant}, "u1")
	defer untrack()
	if g == nil || g.BudgetMemMB != 12288 {
		t.Fatalf("verification grant = %+v, want BudgetMemMB 12288", g)
	}
	if phaseGrant.BudgetMemMB != 9216 {
		t.Fatalf("executor grant changed to %d MB, want the session budget 9216 kept", phaseGrant.BudgetMemMB)
	}

	delete(env, runcore.VerifyMemEnv)
	g, _ = s.runGrant(Target{Key: "phase:7", Grant: phaseGrant}, "u2")
	if g.BudgetMemMB != 9216 {
		t.Fatalf("unset %s: grant = %d MB, want the session budget 9216", runcore.VerifyMemEnv, g.BudgetMemMB)
	}

	env[runcore.VerifyMemEnv] = "off"
	g, _ = s.runGrant(Target{Key: "phase:7", Grant: phaseGrant}, "u3")
	if g.BudgetMemMB != 0 {
		t.Fatalf("off: grant = %d MB, want 0 (rule off)", g.BudgetMemMB)
	}
}
