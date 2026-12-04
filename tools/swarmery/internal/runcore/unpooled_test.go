package runcore

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// Sessions outside the three engines (shared-resource-pool plan, Phase 9, D-1
// three-engines-inherit): a phase's stages derive their grant from the phase's
// reservation and reserve nothing; every other daemon session carries an
// unpooled grant, listed in Usage().Unpooled and never part of the sums.

func TestGrantDerive_BudgetIsTheSmallerPerResource(t *testing.T) {
	parent := Grant{
		Key: "phaserun:7", UUID: "parent-uuid", Kind: "phase",
		Share: Share{Workers: 6, MemMB: 8000}, CountsCap: true,
		BudgetWorkers: 6, BudgetMemMB: 8000, CmdTimeout: 30 * time.Minute,
		Requested: &Share{Workers: 6, MemMB: 8000}, Source: "profile:phase", LedgerID: 42,
	}
	cases := []struct {
		name         string
		parentW      int
		parentM      int
		profile      Share
		wantW, wantM int
	}{
		{"profile smaller", 6, 8000, Share{Workers: 2, MemMB: 3000}, 2, 3000},
		{"parent smaller", 6, 8000, Share{Workers: 9, MemMB: 12000}, 6, 8000},
		{"mixed", 6, 8000, Share{Workers: 9, MemMB: 3000}, 6, 3000},
		{"profile rule off reads as unbounded", 6, 8000, Share{}, 6, 8000},
		{"parent rule off reads as unbounded", 0, 0, Share{Workers: 2, MemMB: 3000}, 2, 3000},
		{"both off stays off", 0, 0, Share{}, 0, 0},
		{"negative profile reads as off", 6, 8000, Share{Workers: -1, MemMB: -5}, 6, 8000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := parent
			p.BudgetWorkers, p.BudgetMemMB = tc.parentW, tc.parentM
			before := time.Now()
			g := p.Derive("verify", "stage-uuid", tc.profile)
			if g.BudgetWorkers != tc.wantW || g.BudgetMemMB != tc.wantM {
				t.Errorf("budget = %d/%d, want %d/%d", g.BudgetWorkers, g.BudgetMemMB, tc.wantW, tc.wantM)
			}
			if g.Share != (Share{}) || g.CountsCap {
				t.Errorf("derived grant reserves %+v (countsCap %v), want nothing", g.Share, g.CountsCap)
			}
			if g.Key != "phaserun:7" || g.UUID != "stage-uuid" || g.Kind != "verify" ||
				g.Source != "derived:phaserun:7" || g.CmdTimeout != 30*time.Minute {
				t.Errorf("derived grant = %+v", g)
			}
			if g.LedgerID != 0 || g.Requested != nil {
				t.Errorf("derived grant carries the parent's ledger row %d / requested %v, want none", g.LedgerID, g.Requested)
			}
			if g.AdmittedAt.Before(before) {
				t.Errorf("AdmittedAt %v is before the derive", g.AdmittedAt)
			}
		})
	}
	// Never larger than the parent wherever the parent bounds a resource.
	for w := 0; w <= 8; w++ {
		for _, m := range []int{0, 1, 7999, 8000, 9000} {
			g := parent.Derive("verify", "", Share{Workers: w, MemMB: m})
			if g.BudgetWorkers > parent.BudgetWorkers || g.BudgetMemMB > parent.BudgetMemMB {
				t.Fatalf("Derive(%d,%d) = %d/%d, larger than the parent's %d/%d",
					w, m, g.BudgetWorkers, g.BudgetMemMB, parent.BudgetWorkers, parent.BudgetMemMB)
			}
		}
	}
}

// Deriving reserves nothing: the pool's sums, holders and the parent's grant are
// exactly what they were before.
func TestGrantDerive_ReservesNothingAndLeavesTheParentUnchanged(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 2, Workers: 6, MemMB: 6000, DefaultShare: Share{Workers: 3, MemMB: 3000}})
	parent, release := mustReserve(t, p.Slots, Request{
		Key: "phaserun:1", Kind: "phase", Share: Share{Workers: 3, MemMB: 3000}, CountsCap: true,
		BudgetWorkers: 3, BudgetMemMB: 3000,
	})
	defer release()
	before := p.Usage()

	g := parent.Derive("verify", "u", Share{Workers: 1, MemMB: 1000})
	_ = g

	after := p.Usage()
	if after.Sessions != before.Sessions || after.Workers != before.Workers || after.MemMB != before.MemMB ||
		len(after.Holders) != 1 || len(after.Unpooled) != 0 {
		t.Errorf("usage moved: before %+v, after %+v", before, after)
	}
	held, ok := p.GrantOf("phaserun:1")
	if !ok || held.Share != parent.Share || held.BudgetWorkers != 3 || held.Kind != "phase" {
		t.Errorf("parent grant after derive = %+v (held %v), want unchanged %+v", held, ok, parent)
	}
}

func TestUnpooledGrant_CarriesTheBudgetAndReservesNothing(t *testing.T) {
	req := Request{
		Key: "verify:task:12", UUID: "u-1", Kind: "verify",
		Share: Share{Workers: 3, MemMB: 9000}, CountsCap: true,
		BudgetWorkers: 3, BudgetMemMB: 9000, CmdTimeout: 20 * time.Minute,
		Source: "profile:verify",
	}
	g := UnpooledGrant(req)
	if g.Share != (Share{}) || g.CountsCap {
		t.Errorf("unpooled grant reserves %+v (countsCap %v), want nothing", g.Share, g.CountsCap)
	}
	if g.BudgetWorkers != 3 || g.BudgetMemMB != 9000 || g.CmdTimeout != 20*time.Minute {
		t.Errorf("budget = %d/%d/%s, want the request's 3/9000/20m", g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout)
	}
	if g.Key != req.Key || g.UUID != req.UUID || g.Kind != "verify" || g.Source != "unpooled:verify" {
		t.Errorf("grant = %+v", g)
	}
	if g.AdmittedAt.IsZero() || g.LedgerID != 0 {
		t.Errorf("AdmittedAt %v LedgerID %d", g.AdmittedAt, g.LedgerID)
	}
	if d := UnpooledGrant(Request{Key: "x:1"}); d.Kind != KindDefault || d.Source != "unpooled:default" {
		t.Errorf("kindless request → %+v, want kind default", d)
	}
	if n := UnpooledGrant(Request{BudgetWorkers: -2, BudgetMemMB: -1, CmdTimeout: -time.Second}); n.BudgetWorkers != 0 || n.BudgetMemMB != 0 || n.CmdTimeout != 0 {
		t.Errorf("negative budget → %+v, want off (0)", n)
	}
}

// Usage lists every tracked unpooled session with its budget, sorted, and never
// counts it: a full pool stays full, an empty one stays empty, and admission is
// decided exactly as if the unpooled sessions did not exist.
func TestTrackUnpooled_ListedInUsageNeverCounted(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 1, Workers: 3, MemMB: 3000, DefaultShare: Share{Workers: 3, MemMB: 3000}})

	verify := UnpooledGrant(Request{Key: "verify:task:2", UUID: "v", Kind: "verify", BudgetWorkers: 3, BudgetMemMB: 3000, CmdTimeout: time.Minute})
	// A caller that hands in a grant with a share must not sneak a reservation in.
	planning := UnpooledGrant(Request{Key: "planning:5", UUID: "p", Kind: "planning", BudgetWorkers: 1, BudgetMemMB: 512})
	planning.Share, planning.CountsCap = Share{Workers: 3, MemMB: 3000}, true
	untrackV := p.TrackUnpooled(verify)
	untrackP := p.TrackUnpooled(planning)
	untrackR := p.TrackUnpooled(UnpooledGrant(Request{Key: "routines:R-1", Kind: "default", BudgetWorkers: 2}))

	u := p.Usage()
	if u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("unpooled sessions counted: %+v", u)
	}
	if len(u.Unpooled) != 3 {
		t.Fatalf("Unpooled = %+v, want 3 entries", u.Unpooled)
	}
	keys := []string{u.Unpooled[0].Key, u.Unpooled[1].Key, u.Unpooled[2].Key}
	if strings.Join(keys, ",") != "planning:5,routines:R-1,verify:task:2" {
		t.Errorf("order = %v, want sorted by key", keys)
	}
	for _, g := range u.Unpooled {
		if g.Share != (Share{}) || g.CountsCap {
			t.Errorf("listed %s with share %+v countsCap %v, want none", g.Key, g.Share, g.CountsCap)
		}
	}
	if g := u.Unpooled[2]; g.BudgetWorkers != 3 || g.BudgetMemMB != 3000 || g.Kind != "verify" || g.Source != "unpooled:verify" || g.UUID != "v" {
		t.Errorf("verify entry = %+v", g)
	}

	// The whole pool is still free for the engines.
	_, release := mustReserve(t, p.Slots, Request{Key: "phaserun:1", Kind: "phase", Share: Share{Workers: 3, MemMB: 3000}, CountsCap: true})

	untrackP()
	untrackP() // idempotent
	if u := p.Usage(); len(u.Unpooled) != 2 || u.Unpooled[0].Key != "routines:R-1" {
		t.Errorf("after untrack: %+v", u.Unpooled)
	}
	untrackV()
	untrackR()
	release()
	if u := p.Usage(); len(u.Unpooled) != 0 || len(u.Holders) != 0 {
		t.Errorf("after everything ended: %+v", u)
	}
}

// Two unpooled sessions may share a key (a key is a label here, not a lock):
// each is listed, and each untrack removes only its own entry.
func TestTrackUnpooled_SameKeyTwice(t *testing.T) {
	s := NewSlots(4)
	a := s.TrackUnpooled(Grant{Key: "routines:R-1", UUID: "a"})
	b := s.TrackUnpooled(Grant{Key: "routines:R-1", UUID: "b"})
	if u := s.Usage().Unpooled; len(u) != 2 {
		t.Fatalf("Unpooled = %+v, want both", u)
	}
	a()
	if u := s.Usage().Unpooled; len(u) != 1 || u[0].UUID != "b" {
		t.Errorf("after a's untrack: %+v, want only b", u)
	}
	b()
	if u := s.Usage().Unpooled; len(u) != 0 {
		t.Errorf("after both: %+v", u)
	}
	if s.Usage().Unpooled == nil {
		t.Error("Unpooled is nil, want an empty list (the API renders [] not null)")
	}
}

// The list hands out copies: a caller mutating what Usage returned cannot
// rewrite what the pool tracks.
func TestTrackUnpooled_UsageReturnsCopies(t *testing.T) {
	s := NewSlots(4)
	g := Grant{Key: "verify:task:1", Requested: &Share{Workers: 2}}
	defer s.TrackUnpooled(g)()
	g.Requested.Workers = 99
	u := s.Usage().Unpooled
	if u[0].Requested == nil || u[0].Requested.Workers != 2 {
		t.Fatalf("tracked requested = %+v, want 2 (the caller's later write must not reach it)", u[0].Requested)
	}
	u[0].Requested.Workers = 77
	u[0].BudgetWorkers = 77
	if again := s.Usage().Unpooled[0]; again.Requested.Workers != 2 || again.BudgetWorkers != 0 {
		t.Errorf("a mutation of Usage's copy reached the pool: %+v", again)
	}
}

// Concurrent track/untrack against admissions: the race detector's test (-race
// in the phase's verify command) and the sums never move.
func TestTrackUnpooled_ConcurrentWithAdmissions(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 4, Workers: 8, MemMB: 8000, DefaultShare: Share{Workers: 2, MemMB: 2000}})
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				untrack := p.TrackUnpooled(UnpooledGrant(Request{Key: fmt.Sprintf("verify:%d", i), BudgetWorkers: 1}))
				if rel, err := p.TryAcquire(fmt.Sprintf("dispatch:%d", i), "", nil); err == nil {
					rel()
				}
				_ = p.Usage()
				untrack()
			}
		}(i)
	}
	wg.Wait()
	if u := p.Usage(); len(u.Unpooled) != 0 || len(u.Holders) != 0 || u.Workers != 0 {
		t.Errorf("after the storm: %+v", u)
	}
}

// GrantEnv tells a session built outside ClaudeRunner.Start the same budget a
// granted spawn gets; without a grant it changes nothing.
func TestGrantEnv(t *testing.T) {
	base := []string{"PATH=/usr/bin", TestBudgetEnv + "=8"}
	if got := GrantEnv(base, nil); strings.Join(got, "|") != strings.Join(base, "|") {
		t.Errorf("GrantEnv(nil) = %v, want env unchanged", got)
	}
	g := Grant{BudgetWorkers: 2, BudgetMemMB: 4096, CmdTimeout: 5 * time.Minute}
	env := GrantEnv(base, &g)
	if v := lookupEnv(env, TestBudgetEnv); v != "2" {
		t.Errorf("%s = %q, want the grant's 2 (the daemon's inherited 8 must not win)", TestBudgetEnv, v)
	}
	if v := lookupEnv(env, SessionMemEnv); v != "4096" {
		t.Errorf("%s = %q, want 4096", SessionMemEnv, v)
	}
	if v := lookupEnv(env, CmdTimeoutEnv); v == "" || v == "off" {
		t.Errorf("%s = %q, want the grant's 5m", CmdTimeoutEnv, v)
	}
}
