package runcore

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// poolWith builds a pool whose live limits are whatever *lim holds at the time of
// each admission — the shape Phase 7 wires with a settings snapshot.
func poolWith(lim *Limits) *Slots {
	s := NewSlots(1)
	s.SetLimits(func() Limits { return *lim })
	return s
}

func req(key string, workers, mem int) Request {
	return Request{Key: key, UUID: "u-" + key, Kind: "phase", Share: Share{Workers: workers, MemMB: mem}, CountsCap: true, Source: "profile"}
}

func mustReserve(t *testing.T, s *Slots, r Request) (Grant, func()) {
	t.Helper()
	g, release, err := s.Reserve(r)
	if err != nil {
		t.Fatalf("Reserve(%s): %v", r.Key, err)
	}
	return g, release
}

func noSlot(t *testing.T, err error) *NoSlotError {
	t.Helper()
	if !errors.Is(err, ErrNoSlot) {
		t.Fatalf("err = %v, want ErrNoSlot", err)
	}
	var ns *NoSlotError
	if !errors.As(err, &ns) {
		t.Fatalf("err = %v, want *NoSlotError", err)
	}
	return ns
}

func TestPool_ReserveRecordsTheGrantAndReleaseFreesIt(t *testing.T) {
	lim := Limits{MaxSessions: 4, Workers: 10, MemMB: 1000}
	s := poolWith(&lim)
	r := req("phaserun:1", 3, 400)
	r.BudgetWorkers, r.BudgetMemMB, r.CmdTimeout = 3, 400, time.Minute
	r.Requested = &Share{Workers: 3, MemMB: 400}
	g, release := mustReserve(t, s, r)
	if g.Key != "phaserun:1" || g.Kind != "phase" || g.Share != (Share{3, 400}) || !g.CountsCap ||
		g.BudgetWorkers != 3 || g.BudgetMemMB != 400 || g.CmdTimeout != time.Minute || g.Source != "profile" ||
		g.AdmittedAt.IsZero() || g.LedgerID != 0 || g.Requested == nil || *g.Requested != (Share{3, 400}) {
		t.Errorf("grant = %+v", g)
	}
	// The grant is detached: mutating the caller's Requested changes nothing held.
	r.Requested.Workers = 99
	if held, ok := s.GrantOf("phaserun:1"); !ok || held.Requested.Workers != 3 {
		t.Errorf("GrantOf = %+v, %v — the held grant aliases the request", held, ok)
	}
	u := s.Usage()
	if u.Sessions != 1 || u.Workers != 3 || u.MemMB != 400 || len(u.Holders) != 1 {
		t.Fatalf("usage = %+v", u)
	}
	h := u.Holders[0]
	if h.Kind != "phase" || h.Workers != 3 || h.MemMB != 400 || !h.CountsCap || h.Engine != "phaserun" || h.ID != 1 {
		t.Errorf("holder = %+v", h)
	}
	release()
	if u := s.Usage(); u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("usage after release = %+v, want empty", u)
	}
	if _, ok := s.GrantOf("phaserun:1"); ok {
		t.Error("GrantOf found a released grant")
	}
}

func TestPool_RefusalPerResourceNamesNumbersAndHolders(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		lim                              Limits
		held                             []Request
		ask                              Request
		resource                         string
		limit, reserved, free, requested int
		inMsg                            []string
	}{
		{
			name:     "sessions",
			lim:      Limits{MaxSessions: 2, Workers: 100, MemMB: 100},
			held:     []Request{req("dispatch:7", 1, 1), req("planrun:3", 1, 1)},
			ask:      req("phaserun:9", 1, 1),
			resource: ResourceSessions, limit: 2, reserved: 2, free: 0, requested: 1,
			inMsg: []string{"sessions 2/2 reserved, 0 free, 1 requested", "dispatch:7", "planrun:3"},
		},
		{
			name:     "workers",
			lim:      Limits{MaxSessions: 10, Workers: 14, MemMB: 100000},
			held:     []Request{req("phaserun:7", 8, 10), req("planrun:2", 4, 10)},
			ask:      req("phaserun:8", 3, 10),
			resource: ResourceWorkers, limit: 14, reserved: 12, free: 2, requested: 3,
			inMsg: []string{"workers 12/14 reserved, 2 free, 3 requested", "phaserun:7=8", "planrun:2=4"},
		},
		{
			name:     "memory",
			lim:      Limits{MaxSessions: 10, Workers: 100, MemMB: 1000},
			held:     []Request{req("phaserun:1", 1, 700)},
			ask:      req("phaserun:2", 1, 400),
			resource: ResourceMemory, limit: 1000, reserved: 700, free: 300, requested: 400,
			inMsg: []string{"memory 700/1000 reserved, 300 free, 400 requested", "phaserun:1=700MB"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lim := tc.lim
			s := poolWith(&lim)
			for _, h := range tc.held {
				mustReserve(t, s, h)
			}
			before := s.Usage()
			_, release, err := s.Reserve(tc.ask)
			if release != nil {
				t.Error("a refused Reserve returned a release")
			}
			ns := noSlot(t, err)
			if ns.Resource != tc.resource || ns.Limit != tc.limit || ns.Reserved != tc.reserved ||
				ns.Free != tc.free || ns.Requested != tc.requested || ns.Max != tc.lim.MaxSessions {
				t.Errorf("refusal = %+v", ns)
			}
			if len(ns.Holders) != len(tc.held) {
				t.Fatalf("holders = %+v", ns.Holders)
			}
			for i, h := range ns.Holders {
				want := tc.held[i]
				if h.Key != want.Key || h.Workers != want.Share.Workers || h.MemMB != want.Share.MemMB || h.Kind != want.Kind {
					t.Errorf("holder %d = %+v, want the share of %s", i, h, want.Key)
				}
			}
			for _, sub := range tc.inMsg {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("message %q does not contain %q", err.Error(), sub)
				}
			}
			// Nothing recorded but the refusal.
			after := s.Usage()
			if after.Sessions != before.Sessions || after.Workers != before.Workers || after.MemMB != before.MemMB ||
				len(after.Holders) != len(before.Holders) || s.IsActive(tc.ask.Key) {
				t.Errorf("refusal left state behind: before %+v after %+v", before, after)
			}
			if len(after.Refusals) != 1 || after.Refusals[0].Resource != tc.resource || after.Refusals[0].Key != tc.ask.Key ||
				after.Refusals[0].Free != tc.free || after.Refusals[0].Requested != tc.requested || after.Refusals[0].Kind != "phase" {
				t.Errorf("refusals = %+v", after.Refusals)
			}
		})
	}
}

// Sessions are checked first, then workers, then memory: the FIRST short resource
// is the one reported.
func TestPool_RefusalOrderReportsTheFirstShortResource(t *testing.T) {
	lim := Limits{MaxSessions: 1, Workers: 1, MemMB: 1}
	s := poolWith(&lim)
	mustReserve(t, s, req("a:1", 1, 1))
	if ns := noSlot(t, func() error { _, _, err := s.Reserve(req("a:2", 1, 1)); return err }()); ns.Resource != ResourceSessions {
		t.Errorf("resource = %s, want sessions", ns.Resource)
	}
	r := req("a:3", 1, 1)
	r.CountsCap = false
	if ns := noSlot(t, func() error { _, _, err := s.Reserve(r); return err }()); ns.Resource != ResourceWorkers {
		t.Errorf("resource = %s, want workers", ns.Resource)
	}
	r = req("a:4", 0, 1)
	r.CountsCap = false
	if ns := noSlot(t, func() error { _, _, err := s.Reserve(r); return err }()); ns.Resource != ResourceMemory {
		t.Errorf("resource = %s, want memory", ns.Resource)
	}
}

func TestPool_DoubleReleaseAndReacquiredKeyAreHarmless(t *testing.T) {
	lim := Limits{MaxSessions: 4, Workers: 10, MemMB: 100}
	s := poolWith(&lim)
	_, first := mustReserve(t, s, req("phaserun:1", 4, 40))
	first()
	first()
	if u := s.Usage(); u.Workers != 0 || u.Sessions != 0 {
		t.Fatalf("usage after double release = %+v", u)
	}
	_, second := mustReserve(t, s, req("phaserun:1", 6, 60))
	first() // the stale release must not evict the later grant
	g, ok := s.GrantOf("phaserun:1")
	if !ok || g.Share.Workers != 6 {
		t.Fatalf("GrantOf = %+v, %v — a stale release evicted the re-acquired key", g, ok)
	}
	if u := s.Usage(); u.Workers != 6 || u.MemMB != 60 || u.Sessions != 1 {
		t.Errorf("usage = %+v", u)
	}
	second()
	second()
	if u := s.Usage(); u.Workers != 0 || len(u.Holders) != 0 {
		t.Errorf("usage = %+v, want empty", u)
	}
}

func TestPool_CountsCapFalseIsNotCountedAgainstTheCap(t *testing.T) {
	lim := Limits{MaxSessions: 1, Workers: 10, MemMB: 100}
	s := poolWith(&lim)
	mustReserve(t, s, req("dispatch:1", 1, 1))
	light := req("verify:2", 1, 1)
	light.CountsCap = false
	mustReserve(t, s, light)
	u := s.Usage()
	if u.Sessions != 1 || u.Workers != 2 || len(u.Holders) != 2 {
		t.Errorf("usage = %+v, want 1 capped session but both shares reserved", u)
	}
	// The cap is still full for a capped request.
	if _, _, err := s.Reserve(req("dispatch:3", 0, 0)); noSlot(t, err).Resource != ResourceSessions {
		t.Errorf("err = %v", err)
	}
}

func TestPool_OffFlagsSkipThatCheck(t *testing.T) {
	lim := Limits{MaxSessions: 10, Workers: 1, MemMB: 1, WorkersOff: true, MemOff: true}
	s := poolWith(&lim)
	mustReserve(t, s, req("a:1", 50, 5000))
	mustReserve(t, s, req("a:2", 50, 5000))
	if u := s.Usage(); u.Workers != 100 || u.MemMB != 10000 {
		t.Errorf("usage = %+v — an off resource is still recorded", u)
	}
	lim.WorkersOff = false
	if _, _, err := s.Reserve(req("a:3", 1, 0)); noSlot(t, err).Resource != ResourceWorkers {
		t.Errorf("err = %v, want workers once the check is on", err)
	}
	lim.WorkersOff, lim.MemOff = true, false
	if _, _, err := s.Reserve(req("a:4", 1, 1)); noSlot(t, err).Resource != ResourceMemory {
		t.Errorf("err = %v, want memory once the check is on", err)
	}
}

func TestPool_DuplicateKeyIsErrBusyNotARefusal(t *testing.T) {
	lim := Limits{MaxSessions: 1, Workers: 1, MemMB: 1}
	s := poolWith(&lim)
	mustReserve(t, s, req("phaserun:1", 1, 1))
	_, release, err := s.Reserve(req("phaserun:1", 0, 0))
	if !errors.Is(err, ErrBusy) || errors.Is(err, ErrNoSlot) || release != nil {
		t.Fatalf("err = %v, want ErrBusy only", err)
	}
	if u := s.Usage(); len(u.Refusals) != 0 {
		t.Errorf("a duplicate was recorded as a refusal: %+v", u.Refusals)
	}
	if s.CanAdmit(req("phaserun:1", 0, 0)) {
		t.Error("CanAdmit admitted a duplicate key")
	}
}

func TestPool_AdoptIgnoresEveryLimitAndRecordsTheDefaultShare(t *testing.T) {
	lim := Limits{MaxSessions: 1, Workers: 2, MemMB: 100, DefaultShare: Share{Workers: 2, MemMB: 100}}
	s := poolWith(&lim)
	mustReserve(t, s, req("dispatch:1", 2, 100))
	release, ok := s.Adopt("phaserun:2", "u2", nil)
	if !ok {
		t.Fatal("Adopt refused a running process because the pool is full")
	}
	g, ok := s.GrantOf("phaserun:2")
	if !ok || g.Source != SourceAdoptedDefault || g.Kind != KindDefault || g.Share != lim.DefaultShare || !g.CountsCap || g.UUID != "u2" {
		t.Errorf("adopted grant = %+v", g)
	}
	if u := s.Usage(); u.Sessions != 2 || u.Workers != 4 || u.MemMB != 200 {
		t.Errorf("usage = %+v, want over-subscribed", u)
	}
	if u := s.Usage(); len(u.Refusals) != 0 {
		t.Errorf("Adopt recorded a refusal: %+v", u.Refusals)
	}
	release()
	if s.IsActive("phaserun:2") {
		t.Error("adopted grant not released")
	}
}

func TestPool_TryAcquireReservesTheDefaultShare(t *testing.T) {
	lim := Limits{MaxSessions: 4, Workers: 5, MemMB: 1000, DefaultShare: Share{Workers: 2, MemMB: 300}}
	s := poolWith(&lim)
	cancelled := false
	release, err := s.TryAcquire("dispatch:1", "u1", func() { cancelled = true })
	if err != nil {
		t.Fatal(err)
	}
	g, _ := s.GrantOf("dispatch:1")
	if g.Kind != KindDefault || g.Source != SourceDefault || g.Share != lim.DefaultShare || !g.CountsCap {
		t.Errorf("grant = %+v", g)
	}
	if _, err := s.TryAcquire("dispatch:2", "u2", nil); err != nil {
		t.Fatal(err)
	}
	// 4 of 5 workers held: a third default share no longer fits.
	if _, err := s.TryAcquire("dispatch:3", "u3", nil); noSlot(t, err).Resource != ResourceWorkers {
		t.Errorf("err = %v, want workers", err)
	}
	s.Cancel("dispatch:1")
	if !cancelled {
		t.Error("the stored cancel was not the one TryAcquire was given")
	}
	release()
}

func TestPool_CanAdmitRecordsNothing(t *testing.T) {
	lim := Limits{MaxSessions: 2, Workers: 4, MemMB: 100}
	s := poolWith(&lim)
	if !s.CanAdmit(req("a:1", 4, 100)) {
		t.Error("CanAdmit refused a request that fits")
	}
	if s.IsActive("a:1") {
		t.Error("CanAdmit recorded a grant")
	}
	mustReserve(t, s, req("a:1", 4, 100))
	if s.CanAdmit(req("a:2", 1, 0)) {
		t.Error("CanAdmit admitted past the worker pool")
	}
	if u := s.Usage(); len(u.Refusals) != 0 || len(u.Holders) != 1 {
		t.Errorf("CanAdmit recorded state: %+v", u)
	}
}

func TestPool_BindUUID(t *testing.T) {
	lim := Limits{MaxSessions: 2, WorkersOff: true, MemOff: true}
	s := poolWith(&lim)
	r := req("dispatch:1", 0, 0)
	r.UUID = ""
	mustReserve(t, s, r)
	if !s.BindUUID("dispatch:1", "late-uuid") {
		t.Fatal("BindUUID reported no holder")
	}
	if u, _ := s.UUID("dispatch:1"); u != "late-uuid" {
		t.Errorf("UUID = %q", u)
	}
	if g, _ := s.GrantOf("dispatch:1"); g.UUID != "late-uuid" {
		t.Errorf("grant uuid = %q", g.UUID)
	}
	if s.BindUUID("dispatch:404", "x") {
		t.Error("BindUUID bound an unknown key")
	}
}

func TestPool_NegativeShareIsClampedToZero(t *testing.T) {
	lim := Limits{MaxSessions: 4, Workers: 2, MemMB: 10}
	s := poolWith(&lim)
	mustReserve(t, s, req("a:1", -5, -5))
	mustReserve(t, s, req("a:2", 2, 10))
	if u := s.Usage(); u.Workers != 2 || u.MemMB != 10 {
		t.Errorf("usage = %+v — a negative share shrank a sum", u)
	}
	if _, _, err := s.Reserve(req("a:3", 1, 0)); !errors.Is(err, ErrNoSlot) {
		t.Errorf("err = %v, want refused (the pool is exactly full)", err)
	}
}

func TestPool_EmptyKindDefaults(t *testing.T) {
	lim := Limits{MaxSessions: 1, WorkersOff: true, MemOff: true}
	s := poolWith(&lim)
	r := req("a:1", 0, 0)
	r.Kind = ""
	if g, _ := mustReserve(t, s, r); g.Kind != KindDefault {
		t.Errorf("kind = %q, want %q", g.Kind, KindDefault)
	}
}

func TestPool_RefusalRingKeepsTwentyNewestFirst(t *testing.T) {
	lim := Limits{MaxSessions: 0, WorkersOff: true, MemOff: true}
	s := poolWith(&lim)
	for i := range 25 {
		if _, _, err := s.Reserve(req(fmt.Sprintf("phaserun:%d", i), 0, 0)); !errors.Is(err, ErrNoSlot) {
			t.Fatalf("Reserve %d: %v", i, err)
		}
	}
	got := s.Usage().Refusals
	if len(got) != 20 {
		t.Fatalf("ring holds %d, want 20", len(got))
	}
	for i, r := range got {
		if want := fmt.Sprintf("phaserun:%d", 24-i); r.Key != want {
			t.Errorf("refusal %d = %s, want %s (newest first)", i, r.Key, want)
		}
		if r.At.IsZero() {
			t.Errorf("refusal %d has no time", i)
		}
	}
	// The snapshot is a copy.
	got[0].Key = "mutated"
	if s.Usage().Refusals[0].Key == "mutated" {
		t.Error("Usage returned the live ring")
	}
}

// SC-15: a raised limit is seen by the very next admission.
func TestPool_LiveLimitRaiseAdmitsTheRetriedRequest(t *testing.T) {
	for _, tc := range []struct {
		name  string
		raise func(*Limits)
	}{
		{"sessions", func(l *Limits) { l.MaxSessions = 2 }},
		{"workers", func(l *Limits) { l.Workers = 8 }},
		{"memory", func(l *Limits) { l.MemMB = 800 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lim := Limits{MaxSessions: 1, Workers: 4, MemMB: 400}
			s := poolWith(&lim)
			mustReserve(t, s, req("a:1", 4, 400))
			ask := req("a:2", 4, 400)
			if tc.name != "sessions" {
				lim.MaxSessions = 2 // only the resource under test is short
				ask = req("a:2", 0, 0)
				if tc.name == "workers" {
					ask.Share.Workers = 4
				} else {
					ask.Share.MemMB = 400
				}
			}
			if _, _, err := s.Reserve(ask); noSlot(t, err).Resource != tc.name {
				t.Fatalf("err = %v, want %s short", err, tc.name)
			}
			tc.raise(&lim)
			if tc.name == "sessions" {
				ask = req("a:2", 0, 0) // the session cap alone was raised
			}
			if _, _, err := s.Reserve(ask); err != nil {
				t.Errorf("retried Reserve after raising %s: %v", tc.name, err)
			}
		})
	}
}

// SC-16: lowering a limit below what is reserved signals nothing and removes
// nothing; admissions are refused until the reservations fit.
func TestPool_LiveLimitLowerCancelsNothingAndRefusesUntilItFits(t *testing.T) {
	lim := Limits{MaxSessions: 4, Workers: 12, MemMB: 1200}
	s := poolWith(&lim)
	var cancels atomic.Int32
	releases := make([]func(), 0, 3)
	for i := range 3 {
		r := req(fmt.Sprintf("phaserun:%d", i), 4, 400)
		r.Cancel = func() { cancels.Add(1) }
		_, rel := mustReserve(t, s, r)
		releases = append(releases, rel)
	}
	lim.Workers, lim.MemMB, lim.MaxSessions = 5, 500, 1

	if cancels.Load() != 0 {
		t.Fatal("lowering a limit invoked a cancel")
	}
	u := s.Usage()
	if len(u.Holders) != 3 || u.Workers != 12 || u.Sessions != 3 || u.Limits.Workers != 5 {
		t.Fatalf("usage = %+v, want every grant held over the lowered limit", u)
	}
	free := req("verify:9", 0, 0)
	free.CountsCap = false
	if _, _, err := s.Reserve(free); noSlot(t, err).Resource != ResourceWorkers {
		t.Errorf("err = %v — even a zero share must wait while the pool is over-reserved", err)
	}
	releases[0]()
	releases[1]() // workers 4/5, memory 400/500, sessions 1/1
	if _, _, err := s.Reserve(req("phaserun:7", 1, 100)); noSlot(t, err).Resource != ResourceSessions {
		t.Errorf("err = %v, want sessions", err)
	}
	if _, _, err := s.Reserve(free); err != nil {
		t.Errorf("uncapped zero share once the sums fit: %v", err)
	}
	lim.MaxSessions = 2
	if _, _, err := s.Reserve(req("phaserun:8", 1, 100)); err != nil {
		t.Errorf("Reserve once the reservations fit: %v", err)
	}
	if cancels.Load() != 0 {
		t.Errorf("%d cancels invoked", cancels.Load())
	}
}

// The limits function is called under the mutex, once per admission or Usage —
// a slow one stalls admissions but is never called more than that.
func TestPool_LimitsFunctionIsCalledOncePerCall(t *testing.T) {
	var calls atomic.Int32
	s := NewSlots(1)
	s.SetLimits(func() Limits {
		calls.Add(1)
		time.Sleep(2 * time.Millisecond)
		return Limits{MaxSessions: 1, Workers: 1, MemMB: 1, DefaultShare: Share{1, 1}}
	})
	for _, tc := range []struct {
		name string
		call func()
	}{
		{"Reserve", func() { _, _, _ = s.Reserve(req("a:1", 1, 1)) }},
		{"Reserve refused", func() { _, _, _ = s.Reserve(req("a:2", 1, 1)) }},
		{"CanAdmit", func() { s.CanAdmit(req("a:3", 1, 1)) }},
		{"TryAcquire", func() { _, _ = s.TryAcquire("a:4", "u", nil) }},
		{"Adopt", func() { _, _ = s.Adopt("a:5", "u", nil) }},
		{"Usage", func() { s.Usage() }},
		{"Max", func() { s.Max() }},
	} {
		calls.Store(0)
		tc.call()
		if got := calls.Load(); got != 1 {
			t.Errorf("%s called the limits function %d times, want 1", tc.name, got)
		}
	}
	// A nil function restores the constructor's limits.
	s.SetLimits(nil)
	if s.Max() != 1 || !s.Usage().Limits.WorkersOff {
		t.Errorf("SetLimits(nil) did not restore the base limits: %+v", s.Usage().Limits)
	}
}

// SC-4 under -race: 64 goroutines × 200 Reserve/release with mixed shares while a
// reader asserts every Usage() snapshot stays within the limits.
func TestPool_ConcurrentReserveNeverExceedsTheLimits(t *testing.T) {
	lim := Limits{MaxSessions: 8, Workers: 14, MemMB: 16000}
	s := NewSlots(1)
	s.SetLimits(func() Limits { return lim })

	var (
		workersWG sync.WaitGroup
		stop      = make(chan struct{})
		readerErr = make(chan string, 1)
		admitted  atomic.Int64
	)
	go func() {
		defer close(readerErr)
		for {
			select {
			case <-stop:
				return
			default:
			}
			u := s.Usage()
			if u.Sessions > lim.MaxSessions || u.Workers > lim.Workers || u.MemMB > lim.MemMB {
				readerErr <- fmt.Sprintf("snapshot over the limits: %+v", u)
				return
			}
		}
	}()

	shares := []Share{{0, 512}, {1, 1024}, {2, 2048}, {3, 4096}, {4, 3000}}
	for g := range 64 {
		workersWG.Add(1)
		go func(g int) {
			defer workersWG.Done()
			for i := range 200 {
				r := Request{
					Key:       SlotKey("phaserun", int64(g*1000+i)),
					Kind:      "phase",
					Share:     shares[(g+i)%len(shares)],
					CountsCap: (g+i)%7 != 0,
				}
				grant, release, err := s.Reserve(r)
				if err != nil {
					if !errors.Is(err, ErrNoSlot) {
						t.Errorf("Reserve: %v", err)
					}
					continue
				}
				admitted.Add(1)
				if grant.Share != r.Share {
					t.Errorf("grant share %+v, want %+v", grant.Share, r.Share)
				}
				release()
				release()
			}
		}(g)
	}
	workersWG.Wait()
	close(stop)
	if msg, ok := <-readerErr; ok {
		t.Fatal(msg)
	}
	if admitted.Load() == 0 {
		t.Error("no Reserve ever succeeded — the test proves nothing")
	}
	if u := s.Usage(); u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("pool not empty after every grant was released: %+v", u)
	}
}
