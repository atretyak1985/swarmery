package routines

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// Routines under the pool's D-1 answer (three-engines-inherit,
// shared-resource-pool Phase 9): an ai-prompt step's session stays OUTSIDE the
// pool — admission is still MaxConcurrent and the per-routine single flight —
// but it is told the "default" profile's budget through an unpooled grant and
// is listed under Usage().Unpooled while the runner runs.

var routinesPoolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 49152}

var (
	rLandedWorkers, _ = runcore.TestWorkerBudget(routinesPoolMachine.NumCPU, poolcfg.LeaseDefaultMaxSessions, "")
	rLandedMemMB, _   = runcore.SessionMemBudgetMB(routinesPoolMachine.RAMMB, poolcfg.LeaseDefaultMaxSessions, "")
	rLandedTimeout, _ = runcore.CmdTimeout("")
)

func wireRoutinesPool(t *testing.T, s *Service) *poolcfg.Resolver {
	t.Helper()
	res, err := poolcfg.New(s.DB, routinesPoolMachine, func(string) string { return "" })
	if err != nil {
		t.Fatalf("poolcfg.New: %v", err)
	}
	slots := runcore.NewSlots(runcore.DefaultMaxRuns)
	slots.SetLimits(func() runcore.Limits { return res.Effective().Limits() })
	s.Slots = slots
	s.Requests = func(kind string, override *runcore.Share) runcore.Request {
		return res.Effective().Request(kind, override)
	}
	return res
}

// grantedStub is a GrantedRunner: it records each grant and what the pool
// showed while it ran, then answers out/err.
type grantedStub struct {
	stubRunner
	slots   *runcore.Slots
	mu2     sync.Mutex
	grants  []*runcore.Grant
	usages  []runcore.Usage
	granted int // RunGranted calls
}

func (g *grantedStub) RunGranted(ctx context.Context, cwd, prompt, model string, grant *runcore.Grant) (string, error) {
	g.mu2.Lock()
	g.granted++
	g.grants = append(g.grants, grant)
	g.usages = append(g.usages, g.slots.Usage())
	g.mu2.Unlock()
	return g.Run(ctx, cwd, prompt, model)
}

func aiRoutine(t *testing.T, s *Service, steps ...Step) Routine {
	t.Helper()
	if len(steps) == 0 {
		steps = []Step{{Type: StepAIPrompt, Name: "ask", Prompt: "summarise"}}
	}
	return mustCreate(t, s, CreateParams{Name: "ai", TimeoutSec: 60, Steps: steps})
}

func assertRoutinesPoolEmpty(t *testing.T, s *Service) {
	t.Helper()
	if u := s.Slots.Usage(); len(u.Unpooled) != 0 || len(u.Holders) != 0 || u.Workers != 0 || u.MemMB != 0 {
		t.Errorf("pool after the routine: %+v, want empty", u)
	}
}

func TestPool_AIPromptCarriesTheDefaultProfileUnpooled(t *testing.T) {
	g := &grantedStub{stubRunner: stubRunner{out: "done"}}
	s, _ := newTestSvc(t, g, &stubTasks{})
	wireRoutinesPool(t, s)
	g.slots = s.Slots
	r := aiRoutine(t, s)

	run, _ := runInline(t, s, r, "manual")
	if run.Status != "ok" {
		t.Fatalf("run status = %q, want ok", run.Status)
	}
	if g.granted != 1 || g.callCount() != 1 {
		t.Fatalf("RunGranted calls = %d, Run calls = %d, want 1 and 1", g.granted, g.callCount())
	}
	gr := g.grants[0]
	key := "routines:" + r.ID
	if gr == nil || gr.Kind != poolcfg.KindDefault || gr.Source != "unpooled:default" || gr.Key != key {
		t.Fatalf("grant = %+v, want an unpooled default grant under %s", gr, key)
	}
	if gr.Share != (runcore.Share{}) || gr.CountsCap {
		t.Errorf("grant reserves %+v (countsCap %v), want nothing", gr.Share, gr.CountsCap)
	}
	if gr.BudgetWorkers != rLandedWorkers || gr.BudgetMemMB != rLandedMemMB || gr.CmdTimeout != rLandedTimeout {
		t.Errorf("budget = %d/%d/%s, want the default profile %d/%d/%s",
			gr.BudgetWorkers, gr.BudgetMemMB, gr.CmdTimeout, rLandedWorkers, rLandedMemMB, rLandedTimeout)
	}
	u := g.usages[0]
	if u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("reserved while the step ran: %+v, want nothing", u)
	}
	if len(u.Unpooled) != 1 || u.Unpooled[0].Key != key {
		t.Errorf("unpooled while the step ran = %+v, want exactly this routine", u.Unpooled)
	}
	assertRoutinesPoolEmpty(t, s)
}

// A stored default profile is what the routine session is told.
func TestPool_AIPromptFollowsAStoredDefaultProfile(t *testing.T) {
	g := &grantedStub{stubRunner: stubRunner{out: "done"}}
	s, _ := newTestSvc(t, g, &stubTasks{})
	res := wireRoutinesPool(t, s)
	g.slots = s.Slots
	if err := res.Set(poolcfg.ProfileWorkersKey(poolcfg.KindDefault), "2", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	if err := res.Set(poolcfg.ProfileMemKey(poolcfg.KindDefault), "2048", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	runInline(t, s, aiRoutine(t, s), "manual")
	if gr := g.grants[0]; gr.BudgetWorkers != 2 || gr.BudgetMemMB != 2048 {
		t.Errorf("budget = %d/%d, want the stored 2/2048", gr.BudgetWorkers, gr.BudgetMemMB)
	}
	assertRoutinesPoolEmpty(t, s)
}

// Every exit of the step ends the listing: output, a runner error, a step
// timeout — and a whole-run stop (the run context cancelled mid-step).
func TestPool_AIPromptUnlistedOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name string
		stub func() *grantedStub
		step Step
	}{
		{"output", func() *grantedStub { return &grantedStub{stubRunner: stubRunner{out: "ok"}} },
			Step{Type: StepAIPrompt, Name: "a", Prompt: "p"}},
		{"runner error", func() *grantedStub { return &grantedStub{stubRunner: stubRunner{err: errors.New("fork failed")}} },
			Step{Type: StepAIPrompt, Name: "a", Prompt: "p"}},
		{"step timeout", func() *grantedStub { return &grantedStub{stubRunner: stubRunner{blockCh: make(chan struct{})}} },
			Step{Type: StepAIPrompt, Name: "a", Prompt: "p", TimeoutSec: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := tc.stub()
			s, _ := newTestSvc(t, g, &stubTasks{})
			wireRoutinesPool(t, s)
			g.slots = s.Slots
			runInline(t, s, aiRoutine(t, s, tc.step), "manual")
			if g.granted != 1 || len(g.usages[0].Unpooled) != 1 {
				t.Errorf("granted %d, listed %+v while running — want 1 and one entry", g.granted, g.usages)
			}
			assertRoutinesPoolEmpty(t, s)
		})
	}

	t.Run("stop", func(t *testing.T) {
		g := &grantedStub{stubRunner: stubRunner{blockCh: make(chan struct{})}}
		s, _ := newTestSvc(t, g, &stubTasks{})
		wireRoutinesPool(t, s)
		g.slots = s.Slots
		r := aiRoutine(t, s)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { s.execRun(ctx, r, "manual"); close(done) }()
		deadline := time.Now().Add(30 * time.Second)
		for len(s.Slots.Usage().Unpooled) != 1 {
			if time.Now().After(deadline) {
				t.Fatal("the step never started")
			}
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
		<-done
		assertRoutinesPoolEmpty(t, s)
	})
}

// Command and create-task steps are not claude sessions: no grant, no listing.
func TestPool_NonAIStepsCarryNoGrant(t *testing.T) {
	g := &grantedStub{}
	s, _ := newTestSvc(t, g, &stubTasks{})
	wireRoutinesPool(t, s)
	g.slots = s.Slots
	pid := int64(1)
	seedProject(t, s.DB, pid, t.TempDir())
	r := mustCreate(t, s, CreateParams{Name: "mixed", TimeoutSec: 30, ProjectID: sql.NullInt64{Int64: pid, Valid: true},
		Steps: mkSteps(
			Step{Type: StepCommand, Name: "echo", Command: "echo hi"},
			Step{Type: StepCreateTask, Name: "card", TaskTitle: "t", TaskPrompt: "p"},
		)})
	runInline(t, s, r, "manual")
	if g.granted != 0 || g.callCount() != 0 {
		t.Errorf("non-ai steps reached the runner: granted %d, run %d", g.granted, g.callCount())
	}
	assertRoutinesPoolEmpty(t, s)
}

// A full pool never stops a routine: it reserves nothing. Its own cap
// (MaxConcurrent) is untouched.
func TestPool_AIPromptRunsBesideAFullPool(t *testing.T) {
	g := &grantedStub{stubRunner: stubRunner{out: "ok"}}
	s, _ := newTestSvc(t, g, &stubTasks{})
	wireRoutinesPool(t, s)
	g.slots = s.Slots
	var releases []func()
	for i := 0; i < runcore.DefaultMaxRuns; i++ {
		rel, err := s.Slots.TryAcquire(fmt.Sprintf("dispatch:%d", i), "", nil)
		if err != nil {
			t.Fatalf("fill %d: %v", i, err)
		}
		releases = append(releases, rel)
	}
	run, _ := runInline(t, s, aiRoutine(t, s), "manual")
	if run.Status != "ok" || g.granted != 1 {
		t.Errorf("routine beside a full pool: status %q, granted %d — want ok, 1", run.Status, g.granted)
	}
	for _, rel := range releases {
		rel()
	}
	assertRoutinesPoolEmpty(t, s)
	if cap(s.sem) != MaxConcurrent {
		t.Errorf("routine cap = %d, want MaxConcurrent %d (unchanged)", cap(s.sem), MaxConcurrent)
	}
}

// Without the seam, or with a runner that cannot take a budget, the step runs
// through Run exactly as before the pool, and nothing is listed.
func TestPool_AIPromptWithoutTheSeamOrAGrantedRunner(t *testing.T) {
	t.Run("no seam", func(t *testing.T) {
		g := &grantedStub{stubRunner: stubRunner{out: "ok"}}
		s, _ := newTestSvc(t, g, &stubTasks{})
		runInline(t, s, aiRoutine(t, s), "manual")
		if g.granted != 0 || g.callCount() != 1 {
			t.Errorf("granted %d, run %d — want 0 and 1", g.granted, g.callCount())
		}
	})
	t.Run("plain runner", func(t *testing.T) {
		r := &stubRunner{out: "ok"}
		s, _ := newTestSvc(t, r, &stubTasks{})
		wireRoutinesPool(t, s)
		runInline(t, s, aiRoutine(t, s), "manual")
		if r.callCount() != 1 {
			t.Errorf("run calls = %d, want 1", r.callCount())
		}
		assertRoutinesPoolEmpty(t, s)
	})
}

// The real runner tells the child its grant's budget; without a grant the
// child's environment carries no budget the runner added.
func TestClaudeRunnerRunGrantedSetsTheBudgetEnv(t *testing.T) {
	out := filepath.Join(t.TempDir(), "env.txt")
	fakeClaudeRunner(t, `env > "`+out+`"`)
	read := func() map[string]string {
		t.Helper()
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, line := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				m[k] = v
			}
		}
		return m
	}
	for _, k := range []string{runcore.TestBudgetEnv, runcore.SessionMemEnv, runcore.CmdTimeoutEnv} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}

	g := runcore.Grant{BudgetWorkers: 2, BudgetMemMB: 3072, CmdTimeout: 7 * time.Minute}
	if _, err := (ClaudeRunner{}).RunGranted(context.Background(), "", "p", "", &g); err != nil {
		t.Fatalf("RunGranted: %v", err)
	}
	env := read()
	if env[runcore.TestBudgetEnv] != "2" || env[runcore.SessionMemEnv] != "3072" || env[runcore.CmdTimeoutEnv] == "" {
		t.Errorf("granted child env: workers %q mem %q timeout %q, want 2 / 3072 / set",
			env[runcore.TestBudgetEnv], env[runcore.SessionMemEnv], env[runcore.CmdTimeoutEnv])
	}

	if _, err := (ClaudeRunner{}).Run(context.Background(), "", "p", ""); err != nil {
		t.Fatalf("Run: %v", err)
	}
	env = read()
	for _, k := range []string{runcore.TestBudgetEnv, runcore.SessionMemEnv, runcore.CmdTimeoutEnv} {
		if v, ok := env[k]; ok {
			t.Errorf("grant-less child has %s=%q, want it absent (no budget layer before grants)", k, v)
		}
	}
}
