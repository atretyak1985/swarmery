package runcore

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// livePool is a pool whose limits the test moves between admissions — the same
// seam the daemon's settings snapshot will drive.
type livePool struct {
	*Slots
	mu  sync.Mutex
	lim Limits
}

func newLivePool(lim Limits) *livePool {
	p := &livePool{Slots: NewSlots(4), lim: lim}
	p.SetLimits(func() Limits {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.lim
	})
	return p
}

func (p *livePool) set(lim Limits) {
	p.mu.Lock()
	p.lim = lim
	p.mu.Unlock()
}

func shareReq(key string, workers, memMB int) Request {
	return Request{Key: key, Kind: "phaserun", Share: Share{Workers: workers, MemMB: memMB}, CountsCap: true}
}

func mustReserve(t *testing.T, s *Slots, req Request) (Grant, func()) {
	t.Helper()
	g, release, err := s.Reserve(req)
	if err != nil {
		t.Fatalf("Reserve(%s): %v", req.Key, err)
	}
	if release == nil {
		t.Fatalf("Reserve(%s) admitted without a release", req.Key)
	}
	return g, release
}

func asNoSlot(t *testing.T, err error) *NoSlotError {
	t.Helper()
	if !errors.Is(err, ErrNoSlot) {
		t.Fatalf("err = %v, want ErrNoSlot", err)
	}
	var e *NoSlotError
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want a *NoSlotError", err)
	}
	return e
}

func wantUsage(t *testing.T, s *Slots, sessions, workers, memMB, holders int) {
	t.Helper()
	u := s.Usage()
	if u.Sessions != sessions || u.Workers != workers || u.MemMB != memMB || len(u.Holders) != holders {
		t.Fatalf("usage = sessions %d, workers %d, memMB %d, holders %d; want %d, %d, %d, %d",
			u.Sessions, u.Workers, u.MemMB, len(u.Holders), sessions, workers, memMB, holders)
	}
}

// Each resource is reserved by an admission and handed back by its release.
func TestReserve_ReservesAndReleasesEveryResource(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 3, Workers: 10, MemMB: 4096})
	_, relA := mustReserve(t, p.Slots, shareReq("phaserun:1", 2, 1024))
	_, relB := mustReserve(t, p.Slots, shareReq("planrun:2", 3, 2048))
	wantUsage(t, p.Slots, 2, 5, 3072, 2)

	relA()
	wantUsage(t, p.Slots, 1, 3, 2048, 1)
	relB()
	wantUsage(t, p.Slots, 0, 0, 0, 0)
	if p.Count() != 0 {
		t.Errorf("Count = %d after every release, want 0", p.Count())
	}
}

// The grant is the request minus its cancel hook, plus when it was admitted.
func TestReserve_GrantCarriesTheRequest(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 2, Workers: 8, MemMB: 4096})
	requested := &Share{Workers: 6, MemMB: 3000}
	req := Request{
		Key: "phaserun:7", UUID: "u-7", Kind: "phaserun", Share: Share{Workers: 4, MemMB: 2048},
		CountsCap: true, BudgetWorkers: 4, BudgetMemMB: 2048, CmdTimeout: 90 * time.Second,
		Requested: requested, Source: "recorded", Cancel: func() {},
	}
	before := time.Now()
	g, release := mustReserve(t, p.Slots, req)
	defer release()

	want := Grant{
		Key: "phaserun:7", UUID: "u-7", Kind: "phaserun", Share: Share{Workers: 4, MemMB: 2048},
		CountsCap: true, BudgetWorkers: 4, BudgetMemMB: 2048, CmdTimeout: 90 * time.Second,
		Requested: &Share{Workers: 6, MemMB: 3000}, Source: "recorded", AdmittedAt: g.AdmittedAt,
	}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("grant = %+v\nwant    %+v", g, want)
	}
	if g.AdmittedAt.Before(before) {
		t.Errorf("AdmittedAt = %v, before the call at %v", g.AdmittedAt, before)
	}
	if g.LedgerID != 0 {
		t.Errorf("LedgerID = %d, want 0 until a ledger writes one", g.LedgerID)
	}
	got, ok := p.GrantOf("phaserun:7")
	if !ok || !reflect.DeepEqual(got, g) {
		t.Errorf("GrantOf = %+v, %v; want the grant Reserve returned", got, ok)
	}

	// The recorded Requested is the pool's own copy: neither the caller's pointer
	// nor a grant handed out can rewrite it.
	requested.Workers = 99
	g.Requested.Workers = 98
	got.Requested.MemMB = 1
	if again, _ := p.GrantOf("phaserun:7"); *again.Requested != (Share{Workers: 6, MemMB: 3000}) {
		t.Errorf("recorded Requested = %+v, want the value at admission", *again.Requested)
	}
}

// Every refusal names the short resource with the numbers to act on, and the
// holders carry their shares.
func TestReserve_RefusalNamesTheShortResource(t *testing.T) {
	for _, tc := range []struct {
		name    string
		lim     Limits
		hold    Request
		ask     Request
		want    NoSlotError // Holders checked separately
		message string
	}{
		{
			name:    "sessions",
			lim:     Limits{MaxSessions: 1, Workers: 10, MemMB: 4096},
			hold:    shareReq("dispatch:1", 2, 512),
			ask:     shareReq("phaserun:7", 1, 256),
			want:    NoSlotError{Max: 1, Resource: ResourceSessions, Limit: 1, Reserved: 1, Free: 0, Requested: 1},
			message: "no free run slot: sessions 1/1 reserved, 0 free, 1 requested (dispatch:1)",
		},
		{
			name:    "workers",
			lim:     Limits{MaxSessions: 4, Workers: 14, MemOff: true},
			hold:    shareReq("planrun:3", 12, 0),
			ask:     shareReq("phaserun:7", 3, 0),
			want:    NoSlotError{Max: 4, Resource: ResourceWorkers, Limit: 14, Reserved: 12, Free: 2, Requested: 3},
			message: "no free run slot: workers 12/14 reserved, 2 free, 3 requested (planrun:3)",
		},
		{
			name:    "memory",
			lim:     Limits{MaxSessions: 4, Workers: 10, MemMB: 4096},
			hold:    shareReq("planrun:3", 1, 3000),
			ask:     shareReq("phaserun:7", 1, 2000),
			want:    NoSlotError{Max: 4, Resource: ResourceMemory, Limit: 4096, Reserved: 3000, Free: 1096, Requested: 2000},
			message: "no free run slot: memory 3000/4096 reserved, 1096 free, 2000 requested (planrun:3)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newLivePool(tc.lim)
			mustReserve(t, p.Slots, tc.hold)

			g, release, err := p.Reserve(tc.ask)
			e := asNoSlot(t, err)
			if release != nil || g != (Grant{}) {
				t.Errorf("a refusal returned a grant (%+v) or a release", g)
			}
			got := *e
			got.Holders = nil
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("refusal = %+v\nwant      %+v", got, tc.want)
			}
			if len(e.Holders) != 1 {
				t.Fatalf("holders = %+v, want the one grant", e.Holders)
			}
			h := e.Holders[0]
			if h.Key != tc.hold.Key || h.Kind != tc.hold.Kind || h.Workers != tc.hold.Share.Workers ||
				h.MemMB != tc.hold.Share.MemMB || !h.CountsCap {
				t.Errorf("holder = %+v, want %s carrying its share %+v", h, tc.hold.Key, tc.hold.Share)
			}
			if msg := err.Error(); msg != tc.message {
				t.Errorf("message = %q\nwant      %q", msg, tc.message)
			}
			// A refusal records nothing but the refusal ring.
			if p.IsActive(tc.ask.Key) || p.Count() != 1 {
				t.Errorf("refused request left state behind: active=%v count=%d", p.IsActive(tc.ask.Key), p.Count())
			}
			if _, ok := p.GrantOf(tc.ask.Key); ok {
				t.Error("GrantOf found a grant for a refused request")
			}
			if r := p.Usage().Refusals; len(r) != 1 || r[0].Resource != tc.want.Resource || r[0].Key != tc.ask.Key {
				t.Errorf("refusal ring = %+v, want one %s refusal of %s", r, tc.want.Resource, tc.ask.Key)
			}
		})
	}
}

// The checks run sessions → workers → memory, and the FIRST short one is named.
func TestReserve_ReportsTheFirstShortResourceInOrder(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 1, Workers: 2, MemMB: 100})
	mustReserve(t, p.Slots, shareReq("dispatch:1", 2, 100))

	_, _, err := p.Reserve(shareReq("phaserun:2", 1, 1))
	if e := asNoSlot(t, err); e.Resource != ResourceSessions {
		t.Errorf("all three short: resource = %q, want sessions", e.Resource)
	}
	p.set(Limits{MaxSessions: 5, Workers: 2, MemMB: 100})
	_, _, err = p.Reserve(shareReq("phaserun:2", 1, 1))
	if e := asNoSlot(t, err); e.Resource != ResourceWorkers {
		t.Errorf("workers and memory short: resource = %q, want workers", e.Resource)
	}
}

// Over-subscribed (an adoption, a lowered limit): Free reads 0, never negative,
// and even a zero-share request is refused — admitting it would leave the sum
// above the limit read for that admission.
func TestReserve_OverSubscribedFreeIsZero(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 4, Workers: 2, MemMB: 1024, DefaultShare: Share{Workers: 4, MemMB: 512}})
	if _, ok := p.Adopt("planrun:1", "u", nil); !ok {
		t.Fatal("Adopt refused")
	}
	_, _, err := p.Reserve(Request{Key: "review:2", Kind: "review"})
	e := asNoSlot(t, err)
	if e.Resource != ResourceWorkers || e.Reserved != 4 || e.Limit != 2 || e.Free != 0 || e.Requested != 0 {
		t.Errorf("refusal = %+v, want workers 4/2 reserved, 0 free, 0 requested", *e)
	}
}

// A double release frees nothing twice, and a stale release never evicts the run
// that re-acquired the key — the generation check, now guarding shares too.
func TestReserve_DoubleReleaseAndReacquiredKey(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 2, Workers: 10, MemMB: 1000})
	_, first := mustReserve(t, p.Slots, shareReq("phaserun:1", 2, 100))
	first()
	first()
	wantUsage(t, p.Slots, 0, 0, 0, 0)

	req := shareReq("phaserun:1", 5, 300)
	req.UUID = "second"
	_, second := mustReserve(t, p.Slots, req)
	first() // stale: must leave the second run alone
	wantUsage(t, p.Slots, 1, 5, 300, 1)
	if uuid, _ := p.UUID("phaserun:1"); uuid != "second" {
		t.Errorf("uuid = %q, want the second run's", uuid)
	}
	second()
	second()
	wantUsage(t, p.Slots, 0, 0, 0, 0)
}

// CountsCap=false takes no session from the cap but still draws workers/memory.
func TestReserve_CountsCapFalseIsNotASession(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 1, Workers: 10, MemMB: 4096})
	mustReserve(t, p.Slots, shareReq("dispatch:1", 1, 512))

	side := shareReq("review:2", 2, 1024)
	side.CountsCap = false
	mustReserve(t, p.Slots, side)
	wantUsage(t, p.Slots, 1, 3, 1536, 2)
	if p.Count() != 2 {
		t.Errorf("Count = %d, want 2 — Count is every run in flight", p.Count())
	}
	for _, h := range p.Snapshot() {
		if want := h.Key == "dispatch:1"; h.CountsCap != want {
			t.Errorf("holder %s CountsCap = %v, want %v", h.Key, h.CountsCap, want)
		}
	}
	// The cap is still full for a run that does count.
	_, _, err := p.Reserve(shareReq("phaserun:3", 0, 0))
	if e := asNoSlot(t, err); e.Resource != ResourceSessions || e.Reserved != 1 {
		t.Errorf("refusal = %+v, want sessions with 1 reserved", *e)
	}
	// …and a non-counting run is still held to the workers limit.
	side2 := shareReq("review:4", 8, 0)
	side2.CountsCap = false
	_, _, err = p.Reserve(side2)
	if e := asNoSlot(t, err); e.Resource != ResourceWorkers {
		t.Errorf("refusal = %+v, want workers", *e)
	}
}

// WorkersOff / MemOff skip that check entirely, but the share is still recorded.
func TestReserve_OffFlagsSkipThatCheck(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 4, WorkersOff: true, MemOff: true})
	mustReserve(t, p.Slots, shareReq("phaserun:1", 8, 8192))
	wantUsage(t, p.Slots, 1, 8, 8192, 1)

	p.set(Limits{MaxSessions: 4, WorkersOff: false, MemOff: true})
	_, _, err := p.Reserve(shareReq("phaserun:2", 1, 0))
	if e := asNoSlot(t, err); e.Resource != ResourceWorkers {
		t.Errorf("workers on: refusal = %+v, want workers", *e)
	}

	p.set(Limits{MaxSessions: 4, WorkersOff: true, MemOff: false})
	_, _, err = p.Reserve(shareReq("phaserun:2", 100, 1))
	if e := asNoSlot(t, err); e.Resource != ResourceMemory {
		t.Errorf("memory on: refusal = %+v, want memory (workers is off)", *e)
	}
}

// The duplicate refusal is unchanged: ErrBusy, checked before any limit, never
// an ErrNoSlot, never in the refusal ring.
func TestReserve_DuplicateKeyIsErrBusy(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 1, Workers: 1, MemMB: 1})
	mustReserve(t, p.Slots, shareReq("phaserun:1", 1, 1))

	_, release, err := p.Reserve(shareReq("phaserun:1", 0, 0))
	if !errors.Is(err, ErrBusy) || errors.Is(err, ErrNoSlot) || release != nil {
		t.Fatalf("err = %v, want ErrBusy (and not ErrNoSlot) — duplicate is checked first", err)
	}
	if _, err := p.TryAcquire("phaserun:1", "u", nil); !errors.Is(err, ErrBusy) {
		t.Errorf("TryAcquire err = %v, want ErrBusy", err)
	}
	if p.CanAdmit(shareReq("phaserun:1", 0, 0)) {
		t.Error("CanAdmit admitted a duplicate key")
	}
	if r := p.Usage().Refusals; len(r) != 0 {
		t.Errorf("refusal ring = %+v, want empty — a duplicate is not a short resource", r)
	}
}

// Adopt ignores every limit and records the default share, labelled as such.
func TestAdopt_IgnoresEveryLimit(t *testing.T) {
	def := Share{Workers: 2, MemMB: 512}
	p := newLivePool(Limits{MaxSessions: 1, Workers: 2, MemMB: 512, DefaultShare: def})
	mustReserve(t, p.Slots, shareReq("dispatch:1", 2, 512))

	cancelled := false
	release, ok := p.Adopt("phaserun:2", "u-orphan", func() { cancelled = true })
	if !ok {
		t.Fatal("Adopt refused a run that is already executing")
	}
	g, ok := p.GrantOf("phaserun:2")
	if !ok {
		t.Fatal("adopted run has no grant")
	}
	if g.Kind != KindDefault || g.Source != SourceAdoptedDefault || g.Share != def || !g.CountsCap || g.UUID != "u-orphan" {
		t.Errorf("adopted grant = %+v, want kind default, source adopted-default, the default share", g)
	}
	wantUsage(t, p.Slots, 2, 4, 1024, 2) // over every limit at once
	if _, _, err := p.Reserve(shareReq("phaserun:3", 0, 0)); !errors.Is(err, ErrNoSlot) {
		t.Errorf("err = %v, want ErrNoSlot while over-subscribed", err)
	}
	if _, ok := p.Adopt("phaserun:2", "u-again", nil); ok {
		t.Error("Adopt accepted a duplicate key")
	}
	if !p.Cancel("phaserun:2") || !cancelled {
		t.Error("the adopted run's cancel hook was not kept")
	}
	release()
	wantUsage(t, p.Slots, 1, 2, 512, 1)
}

// The ring keeps the last RefusalRingSize refusals, newest first.
func TestRefusalRing_KeepsTheNewestTwenty(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 0, WorkersOff: true, MemOff: true})
	for i := range 25 {
		req := shareReq(SlotKey("phaserun", int64(i)), 0, 0)
		req.Kind = "k" + strconv.Itoa(i)
		if _, _, err := p.Reserve(req); !errors.Is(err, ErrNoSlot) {
			t.Fatalf("Reserve %d: err = %v, want ErrNoSlot", i, err)
		}
	}
	ring := p.Usage().Refusals
	if len(ring) != RefusalRingSize {
		t.Fatalf("ring holds %d, want %d", len(ring), RefusalRingSize)
	}
	for j, r := range ring {
		i := 24 - j
		if r.Key != SlotKey("phaserun", int64(i)) || r.Kind != "k"+strconv.Itoa(i) {
			t.Errorf("ring[%d] = %s/%s, want phaserun:%d (newest first)", j, r.Key, r.Kind, i)
		}
		if r.Resource != ResourceSessions || r.Free != 0 || r.Requested != 1 || r.At.IsZero() {
			t.Errorf("ring[%d] = %+v, want a timed sessions refusal, 0 free, 1 requested", j, r)
		}
		if j > 0 && r.At.After(ring[j-1].At) {
			t.Errorf("ring[%d] is newer than ring[%d]", j, j-1)
		}
	}
	// Usage hands out a copy.
	ring[0].Key = "mutated"
	if p.Usage().Refusals[0].Key == "mutated" {
		t.Error("Usage returned the pool's own refusal slice")
	}
}

// CanAdmit runs the same checks as Reserve and records nothing at all.
func TestCanAdmit_SameChecksRecordsNothing(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 2, Workers: 4, MemMB: 1024})
	mustReserve(t, p.Slots, shareReq("dispatch:1", 3, 512))

	if !p.CanAdmit(shareReq("phaserun:2", 1, 512)) {
		t.Error("CanAdmit refused a request that fits exactly")
	}
	if p.CanAdmit(shareReq("phaserun:2", 2, 0)) {
		t.Error("CanAdmit admitted past the workers limit")
	}
	if p.CanAdmit(shareReq("phaserun:2", 0, 513)) {
		t.Error("CanAdmit admitted past the memory limit")
	}
	mustReserve(t, p.Slots, shareReq("planrun:3", 0, 0))
	if p.CanAdmit(shareReq("phaserun:2", 0, 0)) {
		t.Error("CanAdmit admitted past the session cap")
	}
	side := shareReq("review:4", 1, 0)
	side.CountsCap = false
	if !p.CanAdmit(side) {
		t.Error("CanAdmit counted a CountsCap=false request against the session cap")
	}
	u := p.Usage()
	if len(u.Refusals) != 0 || len(u.Holders) != 2 {
		t.Errorf("CanAdmit left state behind: %d refusals, %d holders", len(u.Refusals), len(u.Holders))
	}
}

// BindUUID attaches a uuid learned after admission; GrantOf and every status
// view see it.
func TestBindUUID(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 2, WorkersOff: true, MemOff: true})
	mustReserve(t, p.Slots, shareReq("dispatch:1", 0, 0))

	if !p.BindUUID("dispatch:1", "u-late") {
		t.Fatal("BindUUID reported the key not held")
	}
	if g, _ := p.GrantOf("dispatch:1"); g.UUID != "u-late" {
		t.Errorf("GrantOf uuid = %q, want u-late", g.UUID)
	}
	if uuid, _ := p.UUID("dispatch:1"); uuid != "u-late" {
		t.Errorf("UUID = %q, want u-late", uuid)
	}
	if h := p.Snapshot(); h[0].UUID != "u-late" {
		t.Errorf("snapshot uuid = %q, want u-late", h[0].UUID)
	}
	if p.BindUUID("dispatch:404", "u") {
		t.Error("BindUUID reported success for a key nobody holds")
	}
	if _, ok := p.GrantOf("dispatch:404"); ok {
		t.Error("GrantOf found a grant for a key nobody holds")
	}
}

// TryAcquire is Reserve with the default kind, the cap and the DefaultShare in
// force at that moment.
func TestTryAcquire_ReservesTheDefaultShare(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 3, Workers: 4, MemMB: 1024, DefaultShare: Share{Workers: 3, MemMB: 256}})
	if _, err := p.TryAcquire("dispatch:1", "u1", nil); err != nil {
		t.Fatal(err)
	}
	g, _ := p.GrantOf("dispatch:1")
	if g.Kind != KindDefault || g.Source != SourceDefault || !g.CountsCap || g.Share != (Share{Workers: 3, MemMB: 256}) {
		t.Errorf("grant = %+v, want kind default, source default, CountsCap, the default share", g)
	}
	_, err := p.TryAcquire("dispatch:2", "u2", nil)
	if e := asNoSlot(t, err); e.Resource != ResourceWorkers || e.Requested != 3 {
		t.Errorf("refusal = %+v, want workers with 3 requested", *e)
	}
}

// Max follows the live limits; SetLimits(nil) restores NewSlots's own.
func TestMax_FollowsTheLiveLimits(t *testing.T) {
	s := NewSlots(4)
	if got := s.Usage().Limits; got != (Limits{MaxSessions: 4, WorkersOff: true, MemOff: true}) {
		t.Errorf("NewSlots limits = %+v, want sessions only", got)
	}
	s.SetLimits(func() Limits { return Limits{MaxSessions: 7} })
	if got := s.Max(); got != 7 {
		t.Errorf("Max = %d after SetLimits, want 7", got)
	}
	s.SetLimits(nil)
	if got := s.Max(); got != 4 {
		t.Errorf("Max = %d after SetLimits(nil), want NewSlots's 4", got)
	}
}

// The limits function is called under the mutex, ONCE per admission and per
// Usage/Max, and never by the calls that do not admit. A slow one therefore
// costs one wait per admission — the contract SetLimits documents.
func TestSetLimits_SlowFuncIsCalledOncePerAdmission(t *testing.T) {
	var calls atomic.Int64
	s := NewSlots(4)
	s.SetLimits(func() Limits {
		calls.Add(1)
		time.Sleep(2 * time.Millisecond)
		return Limits{MaxSessions: 2, Workers: 4, MemMB: 1024}
	})
	step := func(name string, want int64, fn func()) {
		t.Helper()
		calls.Store(0)
		fn()
		if got := calls.Load(); got != want {
			t.Errorf("%s called the limits func %d times, want %d", name, got, want)
		}
	}
	var release func()
	step("Reserve", 1, func() { _, release, _ = s.Reserve(shareReq("phaserun:1", 1, 1)) })
	step("TryAcquire", 1, func() { _, _ = s.TryAcquire("dispatch:2", "u", nil) })
	step("refused Reserve", 1, func() { _, _, _ = s.Reserve(shareReq("phaserun:3", 1, 1)) })
	step("CanAdmit", 1, func() { s.CanAdmit(shareReq("phaserun:3", 1, 1)) })
	step("Adopt", 1, func() { s.Adopt("planrun:4", "u", nil) })
	step("Usage", 1, func() { s.Usage() })
	step("Max", 1, func() { s.Max() })
	step("non-admitting calls", 0, func() {
		s.GrantOf("phaserun:1")
		s.BindUUID("phaserun:1", "u")
		s.Snapshot()
		s.Count()
		s.CountEngine("phaserun")
		s.IsActive("phaserun:1")
		s.UUID("phaserun:1")
		s.Cancel("phaserun:1")
		release()
		s.Release("dispatch:2")
	})
}

// A limits source can make the pool stricter, never arithmetic-confused:
// negative limits and shares read as zero.
func TestLimits_NegativeValuesClampToZero(t *testing.T) {
	s := NewSlots(4)
	s.SetLimits(func() Limits {
		return Limits{MaxSessions: -1, Workers: -5, MemMB: -1, DefaultShare: Share{Workers: -2, MemMB: -3}}
	})
	if got := s.Usage().Limits; got != (Limits{}) {
		t.Errorf("limits = %+v, want every field clamped to 0", got)
	}
	side := Request{Key: "review:1", Share: Share{Workers: -3, MemMB: -3}}
	g, release := mustReserve(t, s, side)
	defer release()
	if g.Share != (Share{}) {
		t.Errorf("grant share = %+v, want a negative share recorded as zero", g.Share)
	}
	if _, err := s.TryAcquire("dispatch:2", "u", nil); !errors.Is(err, ErrNoSlot) {
		t.Errorf("err = %v, want ErrNoSlot under a clamped session cap of 0", err)
	}
}

// A NoSlotError built without the pool's evidence keeps the pre-pool wording.
func TestNoSlotError_HandBuiltKeepsThePrePoolWording(t *testing.T) {
	e := &NoSlotError{Max: 2, Holders: []SlotInfo{{Key: "dispatch:1"}, {Key: "planrun:2"}}}
	if got, want := e.Error(), "no free run slot: 2/2 in flight (dispatch:1, planrun:2)"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

// Raising a limit is seen by the very next Reserve: the request refused a moment
// ago is admitted unchanged.
func TestLiveLimits_RaiseAdmitsTheRetriedRequest(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after Limits
		hold, retry   Request
	}{
		{"sessions", Limits{MaxSessions: 1, WorkersOff: true, MemOff: true}, Limits{MaxSessions: 2, WorkersOff: true, MemOff: true},
			shareReq("dispatch:1", 0, 0), shareReq("phaserun:2", 0, 0)},
		{"workers", Limits{MaxSessions: 4, Workers: 4, MemOff: true}, Limits{MaxSessions: 4, Workers: 6, MemOff: true},
			shareReq("dispatch:1", 3, 0), shareReq("phaserun:2", 3, 0)},
		{"memory", Limits{MaxSessions: 4, WorkersOff: true, MemMB: 2048}, Limits{MaxSessions: 4, WorkersOff: true, MemMB: 4096},
			shareReq("dispatch:1", 0, 1500), shareReq("phaserun:2", 0, 1500)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newLivePool(tc.before)
			mustReserve(t, p.Slots, tc.hold)
			if _, _, err := p.Reserve(tc.retry); !errors.Is(err, ErrNoSlot) {
				t.Fatalf("before the raise: err = %v, want ErrNoSlot", err)
			}
			p.set(tc.after)
			mustReserve(t, p.Slots, tc.retry)
		})
	}
}

// Lowering a limit below what is held cancels nothing and evicts nothing; new
// admissions are refused until releases bring the sum back within it.
func TestLiveLimits_LowerCancelsNothingAndRefusesUntilItFits(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 4, Workers: 10, MemMB: 8192})
	var cancels atomic.Int64
	releases := make([]func(), 3)
	for i := range releases {
		req := shareReq(SlotKey("phaserun", int64(i)), 3, 2048)
		req.Cancel = func() { cancels.Add(1) }
		_, releases[i] = mustReserve(t, p.Slots, req)
	}

	p.set(Limits{MaxSessions: 1, Workers: 4, MemMB: 8192})
	wantUsage(t, p.Slots, 3, 9, 6144, 3) // held over both lowered limits, untouched
	for i := range releases {
		if !p.IsActive(SlotKey("phaserun", int64(i))) {
			t.Errorf("phaserun:%d was evicted by a lowered limit", i)
		}
	}
	side := shareReq("review:9", 1, 0)
	side.CountsCap = false // the session cap is not what this request waits on

	_, _, err := p.Reserve(side)
	if e := asNoSlot(t, err); e.Resource != ResourceWorkers || e.Reserved != 9 || e.Limit != 4 || e.Free != 0 {
		t.Fatalf("refusal = %+v, want workers 9/4 reserved, 0 free", *e)
	}
	releases[0]()
	if _, _, err := p.Reserve(side); !errors.Is(err, ErrNoSlot) { // 6 + 1 > 4
		t.Fatalf("after one release: err = %v, want still refused", err)
	}
	releases[1]()
	_, relSide := mustReserve(t, p.Slots, side) // 3 + 1 = 4 fits
	if _, _, err := p.Reserve(shareReq("phaserun:8", 0, 0)); !errors.Is(err, ErrNoSlot) {
		t.Errorf("err = %v, want the lowered session cap (1 held, limit 1) still refusing", err)
	}
	if n := cancels.Load(); n != 0 {
		t.Errorf("a lowered limit invoked %d cancel hooks, want 0", n)
	}
	relSide()
	releases[2]()
	wantUsage(t, p.Slots, 0, 0, 0, 0)
}

// 64 goroutines admit and release with mixed shares against fixed limits while a
// reader asserts every Usage snapshot stays within them. Run under -race.
func TestPool_ConcurrentReserveReleaseStaysWithinLimits(t *testing.T) {
	lim := Limits{MaxSessions: 8, Workers: 14, MemMB: 8192}
	s := NewSlots(8)
	s.SetLimits(func() Limits { return lim })
	shares := []Share{{0, 0}, {1, 256}, {2, 1024}, {3, 512}, {4, 2048}}
	const goroutines, iterations = 64, 200

	stop := make(chan struct{})
	readerDone := make(chan struct{})
	var snapshots atomic.Int64
	go func() {
		defer close(readerDone)
		for {
			select {
			case <-stop:
				return
			default:
			}
			u := s.Usage()
			snapshots.Add(1)
			if u.Sessions > lim.MaxSessions || u.Workers > lim.Workers || u.MemMB > lim.MemMB {
				t.Errorf("snapshot over the limits: sessions %d/%d, workers %d/%d, memMB %d/%d",
					u.Sessions, lim.MaxSessions, u.Workers, lim.Workers, u.MemMB, lim.MemMB)
			}
			var sessions, workers, mem int
			for _, h := range u.Holders {
				if h.CountsCap {
					sessions++
				}
				workers += h.Workers
				mem += h.MemMB
			}
			if sessions != u.Sessions || workers != u.Workers || mem != u.MemMB {
				t.Errorf("snapshot sums (%d, %d, %d) differ from its holders (%d, %d, %d)",
					u.Sessions, u.Workers, u.MemMB, sessions, workers, mem)
			}
			runtime.Gosched()
		}
	}()

	var wg sync.WaitGroup
	var admitted, busy, noSlot atomic.Int64
	for g := range goroutines {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			rng := rand.New(rand.NewPCG(uint64(g), 0x5eed))
			for i := range iterations {
				key := SlotKey("phaserun", int64(g)) // its own key, re-acquired every round
				if i%10 == 0 {
					key = SlotKey("shared", int64(i%3)) // contended keys: ErrBusy and stale releases
				}
				uuid := strconv.Itoa(g) + "-" + strconv.Itoa(i)
				_, release, err := s.Reserve(Request{
					Key: key, UUID: uuid, Kind: "k", Share: shares[rng.IntN(len(shares))], CountsCap: rng.IntN(4) != 0,
				})
				switch {
				case err == nil:
					admitted.Add(1)
					runtime.Gosched()
					// Nobody may evict a held key: only its own release frees it.
					if got, ok := s.UUID(key); !ok || got != uuid {
						t.Errorf("%s held by %q, want %q — a release evicted a run it did not own", key, got, uuid)
					}
					release()
					if rng.IntN(4) == 0 {
						release() // double release, possibly after another goroutine re-acquired the key
					}
				case errors.Is(err, ErrBusy):
					busy.Add(1)
				case errors.Is(err, ErrNoSlot):
					noSlot.Add(1)
				default:
					t.Errorf("Reserve(%s): unexpected error %v", key, err)
				}
			}
		}(g)
	}
	wg.Wait()
	close(stop)
	<-readerDone

	if got := admitted.Load() + busy.Load() + noSlot.Load(); got != goroutines*iterations {
		t.Errorf("accounted for %d admissions, want %d", got, goroutines*iterations)
	}
	if admitted.Load() == 0 || snapshots.Load() == 0 {
		t.Errorf("admitted %d, snapshots %d — the test exercised nothing", admitted.Load(), snapshots.Load())
	}
	wantUsage(t, s, 0, 0, 0, 0)
	t.Logf("admitted %d, busy %d, refused %d, %d snapshots checked", admitted.Load(), busy.Load(), noSlot.Load(), snapshots.Load())
}

// The refusal message names every holder even when the list is long — an
// operator reading a log line must be able to see what holds the pool.
func TestNoSlotError_NamesEveryHolder(t *testing.T) {
	p := newLivePool(Limits{MaxSessions: 3, WorkersOff: true, MemOff: true})
	for _, k := range []string{"planrun:3", "dispatch:1", "phaserun:2"} {
		mustReserve(t, p.Slots, shareReq(k, 0, 0))
	}
	_, _, err := p.Reserve(shareReq("phaserun:9", 0, 0))
	if msg := err.Error(); !strings.HasSuffix(msg, "(dispatch:1, phaserun:2, planrun:3)") {
		t.Errorf("message %q does not list the holders sorted by key", msg)
	}
}
