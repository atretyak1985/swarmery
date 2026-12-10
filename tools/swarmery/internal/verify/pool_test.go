package verify

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// Task auto-verify under the pool's D-1 answer (three-engines-inherit,
// shared-resource-pool Phase 9): a board task's verifier stays OUTSIDE the pool.
// Its session is told the "verify" profile's budget through an unpooled grant,
// it is listed under Usage().Unpooled while it runs, it reserves nothing and is
// never refused by a full pool — its own cap (Cfg.Concurrency) is unchanged. A
// phase stage arrives with its own (derived) grant and is not listed.

var verifyPoolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 49152}

// The landed per-session numbers for verifyPoolMachine with four sessions and an
// empty env: the default profile every kind inherits when nothing is stored.
var (
	vLandedWorkers, _ = runcore.TestWorkerBudget(verifyPoolMachine.NumCPU, poolcfg.LeaseDefaultMaxSessions, "")
	vLandedMemMB, _   = runcore.SessionMemBudgetMB(verifyPoolMachine.RAMMB, poolcfg.LeaseDefaultMaxSessions, "")
	vLandedTimeout, _ = runcore.CmdTimeout("")
)

// wireVerifyPool gives s the daemon's wiring: a live-limits pool and the
// settings resolver's request builder (an empty env, nothing stored).
func wireVerifyPool(t *testing.T, s *Service) *poolcfg.Resolver {
	t.Helper()
	res, err := poolcfg.New(s.DB, verifyPoolMachine, func(string) string { return "" })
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

// seen is what one verifier spawn carried and what the pool showed meanwhile.
type seen struct {
	grant *runcore.Grant
	uuid  string
	usage runcore.Usage
}

// observingRunner records every spawn's grant and the pool at that moment, then
// answers through next (a canned Run or error per call).
type observingRunner struct {
	mu    sync.Mutex
	slots *runcore.Slots
	seen  []seen
	next  func(i int, spec RunSpec) (*Run, error)
}

func (o *observingRunner) Run(_ context.Context, spec RunSpec) (*Run, error) {
	o.mu.Lock()
	i := len(o.seen)
	o.seen = append(o.seen, seen{grant: spec.Grant, uuid: spec.SessionUUID, usage: o.slots.Usage()})
	next := o.next
	o.mu.Unlock()
	if next == nil {
		return &Run{Output: "VERDICT: PASS"}, nil
	}
	return next(i, spec)
}

func (o *observingRunner) spawns() []seen {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]seen(nil), o.seen...)
}

// assertUnpooledVerify: the spawn carried an unpooled "verify" grant with want's
// budget, was listed (alone) under the unpooled sessions, and nothing was reserved.
func assertUnpooledVerify(t *testing.T, sp seen, taskID int64, want runcore.Share) {
	t.Helper()
	g := sp.grant
	if g == nil {
		t.Fatal("the verifier spawned without a grant")
	}
	key := "verify:" + TaskKey(taskID)
	if g.Kind != poolcfg.KindVerify || g.Source != "unpooled:verify" || g.Key != key || g.UUID != sp.uuid {
		t.Errorf("grant = %+v, want unpooled verify under %s for uuid %s", *g, key, sp.uuid)
	}
	if g.Share != (runcore.Share{}) || g.CountsCap {
		t.Errorf("grant reserves %+v (countsCap %v), want nothing", g.Share, g.CountsCap)
	}
	if g.BudgetWorkers != want.Workers || g.BudgetMemMB != want.MemMB || g.CmdTimeout != vLandedTimeout {
		t.Errorf("budget = %d/%d/%s, want the verify profile %d/%d/%s",
			g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout, want.Workers, want.MemMB, vLandedTimeout)
	}
	u := sp.usage
	if len(u.Unpooled) != 1 || u.Unpooled[0].Key != key || u.Unpooled[0].UUID != sp.uuid || u.Unpooled[0].BudgetWorkers != want.Workers {
		t.Errorf("unpooled while it ran = %+v, want exactly this verifier", u.Unpooled)
	}
}

// assertNothingLeft: no unpooled entry and nothing reserved — every exit path.
func assertNothingLeft(t *testing.T, slots *runcore.Slots) {
	t.Helper()
	u := slots.Usage()
	if len(u.Unpooled) != 0 || len(u.Holders) != 0 || u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 {
		t.Errorf("pool after the verifier ended: %+v, want empty", u)
	}
}

func TestPool_TaskVerifyCarriesTheVerifyProfileUnpooled(t *testing.T) {
	db := testDB(t)
	o := &observingRunner{}
	s := newTestService(t, db, o, stubTrees{hash: "tree-pool"})
	wireVerifyPool(t, s)
	o.slots = s.Slots
	id := insertTask(t, db, taskOpts{})

	if err := s.VerifyTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	sp := o.spawns()
	if len(sp) != 1 {
		t.Fatalf("spawns = %d, want 1", len(sp))
	}
	// Nothing stored: the verify profile is the default share — the landed numbers.
	assertUnpooledVerify(t, sp[0], id, runcore.Share{Workers: vLandedWorkers, MemMB: vLandedMemMB})
	if u := sp[0].usage; u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("reserved while the verifier ran: %+v, want nothing", u)
	}
	assertNothingLeft(t, s.Slots)
}

// A stored verify profile is what the session is told.
func TestPool_TaskVerifyFollowsAStoredProfile(t *testing.T) {
	db := testDB(t)
	o := &observingRunner{}
	s := newTestService(t, db, o, stubTrees{hash: "tree-pool"})
	res := wireVerifyPool(t, s)
	o.slots = s.Slots
	if err := res.Set(poolcfg.ProfileWorkersKey(poolcfg.KindVerify), "2", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	if err := res.Set(poolcfg.ProfileMemKey(poolcfg.KindVerify), "3072", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	id := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	assertUnpooledVerify(t, o.spawns()[0], id, runcore.Share{Workers: 2, MemMB: 3072})
	assertNothingLeft(t, s.Slots)
}

// Every exit path ends the listing: a verdict, a runner that never started, a
// timeout, an exit with no verdict line (and its one in-session retry, which
// carries the same grant), and an admission that never reached the spawn.
func TestPool_TaskVerifyUnlistedOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name   string
		trees  stubTrees
		next   func(i int, spec RunSpec) (*Run, error)
		spawns int
	}{
		{"verdict", stubTrees{hash: "t1"}, nil, 1},
		{"runner error", stubTrees{hash: "t2"}, func(int, RunSpec) (*Run, error) {
			return &Run{ExitCode: -1}, errors.New("fork: resource temporarily unavailable")
		}, 1},
		{"timeout", stubTrees{hash: "t3"}, func(int, RunSpec) (*Run, error) {
			return &Run{TimedOut: true, ExitCode: -1}, nil
		}, 1},
		{"no verdict, retried in session", stubTrees{hash: "t4"}, func(i int, _ RunSpec) (*Run, error) {
			if i == 0 {
				return &Run{Output: "I checked everything and it looks fine."}, nil
			}
			return &Run{Output: "VERDICT: PASS"}, nil
		}, 2},
		{"refused before the spawn (scope gate)", stubTrees{hash: "t5", diffFiles: 10_000}, nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t)
			o := &observingRunner{next: tc.next}
			s := newTestService(t, db, o, tc.trees)
			s.Cfg.MaxDiffFiles = 100
			wireVerifyPool(t, s)
			o.slots = s.Slots
			id := insertTask(t, db, taskOpts{})

			_ = s.VerifyTask(context.Background(), id)

			sp := o.spawns()
			if len(sp) != tc.spawns {
				t.Fatalf("spawns = %d, want %d", len(sp), tc.spawns)
			}
			for i := range sp {
				assertUnpooledVerify(t, sp[i], id, runcore.Share{Workers: vLandedWorkers, MemMB: vLandedMemMB})
			}
			if len(sp) == 2 && (sp[1].grant == nil || *sp[1].grant != *sp[0].grant) {
				t.Errorf("the retry carried %+v, want the first spawn's grant %+v", sp[1].grant, sp[0].grant)
			}
			assertNothingLeft(t, s.Slots)
		})
	}
}

// A full pool never refuses a task verifier: it reserves nothing, so the three
// engines' admissions and its own are independent (D-1). Its cap is its own.
func TestPool_TaskVerifyRunsBesideAFullPool(t *testing.T) {
	db := testDB(t)
	o := &observingRunner{}
	s := newTestService(t, db, o, stubTrees{hash: "tree-full"})
	wireVerifyPool(t, s)
	o.slots = s.Slots
	var releases []func()
	for i := 0; ; i++ {
		rel, err := s.Slots.TryAcquire(fmt.Sprintf("dispatch:%d", i), "", nil)
		if err != nil {
			break
		}
		releases = append(releases, rel)
	}
	if len(releases) != poolcfg.LeaseDefaultMaxSessions {
		t.Fatalf("filled %d slots, want %d", len(releases), poolcfg.LeaseDefaultMaxSessions)
	}
	before := s.Slots.Usage()

	id := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if got := verdictOf(t, db, id); got != "pass" {
		t.Fatalf("verdict beside a full pool = %q, want pass", got)
	}
	during := o.spawns()[0].usage
	if during.Sessions != before.Sessions || during.Workers != before.Workers || during.MemMB != before.MemMB ||
		len(during.Holders) != len(before.Holders) || len(during.Refusals) != len(before.Refusals) {
		t.Errorf("the verifier moved the pool: before %+v, during %+v", before, during)
	}
	for _, rel := range releases {
		rel()
	}
	assertNothingLeft(t, s.Slots)
}

// A target with its own grant (a phase stage, derived from the phase's
// reservation) spawns on a copy stamped with the run's uuid and is NOT listed:
// its parent is already a holder.
func TestPool_StageTargetUsesItsGrantUnlisted(t *testing.T) {
	db := testDB(t)
	o := &observingRunner{}
	s := newTestService(t, db, o, stubTrees{hash: "tree-stage"})
	wireVerifyPool(t, s)
	o.slots = s.Slots
	derived := runcore.Grant{Key: "phaserun:9", Kind: poolcfg.KindVerify, BudgetWorkers: 1, BudgetMemMB: 1024,
		CmdTimeout: 7 * time.Minute, Source: "derived:phaserun:9"}

	err := s.VerifyTarget(context.Background(), Target{
		Key: PhaseKey(9), WorktreePath: "/wt/p/phase-9", Branch: "swarm/phase-9", StartPoint: "base0000",
		Title: "Phase 9", Prompt: "- [x] c", ProjectPath: "/repo/p", Strictness: StrictnessNormal,
		Grant: &derived,
		Stamp: func(Verdict, string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	sp := o.spawns()[0]
	want := derived
	want.UUID = sp.uuid
	if sp.grant == nil || *sp.grant != want {
		t.Errorf("stage spawn grant = %+v, want %+v", sp.grant, want)
	}
	if derived.UUID != "" {
		t.Error("the caller's grant was mutated; VerifyTarget must stamp a copy")
	}
	if len(sp.usage.Unpooled) != 0 {
		t.Errorf("a stage was listed as unpooled: %+v", sp.usage.Unpooled)
	}
}

// Without the Requests seam the verifier spawns grant-less: the landed
// per-spawn budget, exactly as before the pool.
func TestPool_TaskVerifyWithoutTheSeamHasNoGrant(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{out: "VERDICT: PASS"}
	s := newTestService(t, db, r, stubTrees{hash: "tree-legacy"})
	id := insertTask(t, db, taskOpts{})
	if err := s.VerifyTask(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if g := r.specs[0].Grant; g != nil {
		t.Errorf("Spec.Grant = %+v without the seam, want nil", g)
	}
}
