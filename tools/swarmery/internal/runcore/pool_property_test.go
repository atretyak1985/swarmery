package runcore

import (
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// The pool's property test: seeded random sequences of every operation that
// changes the pool, each checked against a plain model after EVERY step.
//
// Seed policy: sequence i runs with seed poolPropertyBaseSeed+i, so CI replays
// the same sequences every time — a failure is a bug, never bad luck — and a
// failure prints its seed. Replay one sequence with
//
//	go test ./internal/runcore -run TestPool_Property -args -pool.seed=<seed>
//
// and widen the search locally with -args -pool.runs=<n> -pool.base=<seed>.
const (
	poolPropertyRuns     = 2000
	poolPropertyBaseSeed = 20261203
)

var (
	poolSeedFlag = flag.Uint64("pool.seed", 0, "replay ONE pool property-test sequence by its seed (0 = the full seed range)")
	poolRunsFlag = flag.Int("pool.runs", poolPropertyRuns, "how many seeded sequences the pool property test runs")
	poolBaseFlag = flag.Uint64("pool.base", poolPropertyBaseSeed, "first seed of the pool property test's range")
)

func TestPool_Property(t *testing.T) {
	if *poolSeedFlag != 0 {
		if err := runPoolSequence(*poolSeedFlag); err != nil {
			t.Fatalf("seed %d: %v", *poolSeedFlag, err)
		}
		return
	}
	runs := *poolRunsFlag
	if runs < poolPropertyRuns {
		t.Logf("-pool.runs=%d is below the contract's %d sequences", runs, poolPropertyRuns)
	}
	for i := range runs {
		seed := *poolBaseFlag + uint64(i)
		if err := runPoolSequence(seed); err != nil {
			t.Fatalf("seed %d (replay: go test ./internal/runcore -run TestPool_Property -args -pool.seed=%d):\n%v", seed, seed, err)
		}
	}
	t.Logf("%d seeded sequences (seeds %d..%d), invariant held after every step", runs, *poolBaseFlag, *poolBaseFlag+uint64(runs)-1)
}

// modelGrant is the model's view of one held key.
type modelGrant struct {
	gen       int // which issued release owns it
	share     Share
	countsCap bool
}

type issuedRelease struct {
	key     string
	gen     int
	release func()
	called  bool
}

// poolModel is the pool's specification in its plainest form: a map and three
// sums computed by walking it.
type poolModel struct {
	held   map[string]modelGrant
	lim    Limits // as handed to the pool, NOT normalised
	gen    int
	issued []*issuedRelease
}

func (m *poolModel) normalised() Limits {
	l := m.lim
	l.MaxSessions = max(0, l.MaxSessions)
	l.Workers = max(0, l.Workers)
	l.MemMB = max(0, l.MemMB)
	l.DefaultShare = Share{Workers: max(0, l.DefaultShare.Workers), MemMB: max(0, l.DefaultShare.MemMB)}
	return l
}

func (m *poolModel) sums() (sessions, workers, memMB int) {
	for _, g := range m.held {
		if g.countsCap {
			sessions++
		}
		workers += g.share.Workers
		memMB += g.share.MemMB
	}
	return
}

// expect is what Reserve(req) must answer: "" for an admission, "busy", or the
// short resource with its numbers.
func (m *poolModel) expect(req Request) (outcome string, limit, reserved, requested int) {
	if _, held := m.held[req.Key]; held {
		return "busy", 0, 0, 0
	}
	lim := m.normalised()
	sh := Share{Workers: max(0, req.Share.Workers), MemMB: max(0, req.Share.MemMB)}
	sessions, workers, memMB := m.sums()
	switch {
	case req.CountsCap && sessions+1 > lim.MaxSessions:
		return ResourceSessions, lim.MaxSessions, sessions, 1
	case !lim.WorkersOff && workers+sh.Workers > lim.Workers:
		return ResourceWorkers, lim.Workers, workers, sh.Workers
	case !lim.MemOff && memMB+sh.MemMB > lim.MemMB:
		return ResourceMemory, lim.MemMB, memMB, sh.MemMB
	}
	return "", 0, 0, 0
}

func (m *poolModel) issue(key string, share Share, countsCap bool, release func()) {
	m.gen++
	m.held[key] = modelGrant{gen: m.gen, share: share, countsCap: countsCap}
	m.issued = append(m.issued, &issuedRelease{key: key, gen: m.gen, release: release})
}

func (m *poolModel) callRelease(r *issuedRelease) {
	r.release()
	r.called = true
	if g, ok := m.held[r.key]; ok && g.gen == r.gen {
		delete(m.held, r.key)
	}
}

func randomLimits(rng *rand.Rand) Limits {
	l := Limits{
		MaxSessions: rng.IntN(6),
		Workers:     rng.IntN(13),
		MemMB:       rng.IntN(17) * 512,
		WorkersOff:  rng.IntN(4) == 0,
		MemOff:      rng.IntN(4) == 0,
		DefaultShare: Share{
			Workers: rng.IntN(4),
			MemMB:   rng.IntN(5) * 256,
		},
	}
	if rng.IntN(20) == 0 { // a broken limits source: must clamp, never confuse the sums
		l.Workers, l.DefaultShare.MemMB = -1, -256
	}
	return l
}

func randomShare(rng *rand.Rand) Share {
	sh := Share{Workers: rng.IntN(6), MemMB: rng.IntN(9) * 512}
	if rng.IntN(25) == 0 {
		sh.Workers = -2 // a caller's arithmetic slip reads as zero
	}
	return sh
}

// runPoolSequence drives one seeded sequence and returns a description of the
// first broken property, with the operation log leading up to it.
func runPoolSequence(seed uint64) error {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	m := &poolModel{held: map[string]modelGrant{}, lim: randomLimits(rng)}
	s := NewSlots(4)
	s.SetLimits(func() Limits { return m.lim })

	var log []string
	fail := func(format string, args ...any) error {
		start := max(0, len(log)-12)
		return fmt.Errorf("%s\nlast operations:\n  %s", fmt.Sprintf(format, args...), strings.Join(log[start:], "\n  "))
	}
	// A small key space, so duplicates and re-acquired keys are frequent.
	key := func() string {
		return SlotKey([]string{"dispatch", "phaserun", "planrun"}[rng.IntN(3)], int64(rng.IntN(4)))
	}

	steps := 40 + rng.IntN(120)
	for step := range steps {
		switch op := rng.IntN(100); {
		case op < 45: // Reserve
			req := Request{Key: key(), Kind: "k", Share: randomShare(rng), CountsCap: rng.IntN(5) != 0, UUID: fmt.Sprintf("u%d", step)}
			want, wLimit, wReserved, wRequested := m.expect(req)
			lim := m.normalised()
			log = append(log, fmt.Sprintf("%d Reserve %s share=%+v countsCap=%v limits=%+v → want %q", step, req.Key, req.Share, req.CountsCap, lim, want))
			g, release, err := s.Reserve(req)
			switch want {
			case "":
				if err != nil {
					return fail("Reserve refused an admission the model fits: %v", err)
				}
				if g.Share != (Share{Workers: max(0, req.Share.Workers), MemMB: max(0, req.Share.MemMB)}) {
					return fail("grant share %+v, want the clamped request share", g.Share)
				}
				m.issue(req.Key, g.Share, req.CountsCap, release)
				// The admission invariant: never above the limit read for it.
				u := s.Usage()
				if req.CountsCap && u.Sessions > lim.MaxSessions {
					return fail("admission left sessions %d > %d", u.Sessions, lim.MaxSessions)
				}
				if !lim.WorkersOff && u.Workers > lim.Workers {
					return fail("admission left workers %d > %d", u.Workers, lim.Workers)
				}
				if !lim.MemOff && u.MemMB > lim.MemMB {
					return fail("admission left memMB %d > %d", u.MemMB, lim.MemMB)
				}
			case "busy":
				if !errors.Is(err, ErrBusy) || errors.Is(err, ErrNoSlot) || release != nil {
					return fail("duplicate key: err = %v, want ErrBusy only", err)
				}
			default:
				var e *NoSlotError
				if !errors.As(err, &e) || release != nil {
					return fail("err = %v, want a *NoSlotError for %s", err, want)
				}
				if e.Resource != want || e.Limit != wLimit || e.Reserved != wReserved ||
					e.Requested != wRequested || e.Free != max(0, wLimit-wReserved) || e.Max != lim.MaxSessions {
					return fail("refusal %+v, want %s limit=%d reserved=%d requested=%d", *e, want, wLimit, wReserved, wRequested)
				}
				if len(e.Holders) != len(m.held) {
					return fail("refusal names %d holders, model holds %d", len(e.Holders), len(m.held))
				}
				if r := s.Usage().Refusals; len(r) == 0 || r[0].Key != req.Key || r[0].Resource != want {
					return fail("newest refusal = %+v, want %s/%s", r, req.Key, want)
				}
			}

		case op < 65: // release a live grant's closure
			var live []*issuedRelease
			for _, r := range m.issued {
				if !r.called {
					live = append(live, r)
				}
			}
			if len(live) == 0 {
				continue
			}
			r := live[rng.IntN(len(live))]
			log = append(log, fmt.Sprintf("%d release %s gen=%d", step, r.key, r.gen))
			m.callRelease(r)

		case op < 75: // double / stale release: a closure that already ran
			var done []*issuedRelease
			for _, r := range m.issued {
				if r.called {
					done = append(done, r)
				}
			}
			if len(done) == 0 {
				continue
			}
			r := done[rng.IntN(len(done))]
			log = append(log, fmt.Sprintf("%d double-release %s gen=%d", step, r.key, r.gen))
			m.callRelease(r)

		case op < 83: // Adopt — ignores every limit
			k := key()
			_, held := m.held[k]
			log = append(log, fmt.Sprintf("%d Adopt %s (held=%v)", step, k, held))
			release, ok := s.Adopt(k, "orphan", nil)
			if ok == held {
				return fail("Adopt(%s) = %v with the key held=%v", k, ok, held)
			}
			if ok {
				g, _ := s.GrantOf(k)
				if g.Source != SourceAdoptedDefault || g.Share != m.normalised().DefaultShare || !g.CountsCap {
					return fail("adopted grant %+v, want the default share from adopted-default", g)
				}
				m.issue(k, g.Share, true, release)
			}

		case op < 87: // Release by key — dispatch's shape
			k := key()
			_, held := m.held[k]
			log = append(log, fmt.Sprintf("%d Release(%s) (held=%v)", step, k, held))
			if got := s.Release(k); got != held {
				return fail("Release(%s) = %v, model held=%v", k, got, held)
			}
			delete(m.held, k)

		case op < 90: // BindUUID never touches the accounting
			k := key()
			_, held := m.held[k]
			if got := s.BindUUID(k, "bound"); got != held {
				return fail("BindUUID(%s) = %v, model held=%v", k, got, held)
			}

		default: // live limit change
			m.lim = randomLimits(rng)
			log = append(log, fmt.Sprintf("%d limits → %+v", step, m.lim))
		}

		if err := checkPoolAgainstModel(s, m); err != nil {
			return fail("after step %d: %v", step, err)
		}
	}

	// Release every closure ever issued (stale ones included): the pool must end
	// empty, however the sequence left it.
	for _, r := range m.issued {
		m.callRelease(r)
	}
	if err := checkPoolAgainstModel(s, m); err != nil {
		return fail("after releasing everything: %v", err)
	}
	if u := s.Usage(); u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 || s.Count() != 0 {
		return fail("pool not empty after every grant was released: %+v", u)
	}
	return nil
}

// checkPoolAgainstModel is the step invariant: the pool's sums equal the model's,
// equal the sum over its own holders, and the holders are exactly the model's.
func checkPoolAgainstModel(s *Slots, m *poolModel) error {
	u := s.Usage()
	sessions, workers, memMB := m.sums()
	if u.Sessions != sessions || u.Workers != workers || u.MemMB != memMB {
		return fmt.Errorf("usage (%d, %d, %d) != model (%d, %d, %d)", u.Sessions, u.Workers, u.MemMB, sessions, workers, memMB)
	}
	if u.Limits != m.normalised() {
		return fmt.Errorf("usage limits %+v != the source's, normalised %+v", u.Limits, m.normalised())
	}
	if len(u.Holders) != len(m.held) || s.Count() != len(m.held) {
		return fmt.Errorf("%d holders, Count %d; model holds %d", len(u.Holders), s.Count(), len(m.held))
	}
	var hs, hw, hm int
	for _, h := range u.Holders {
		g, ok := m.held[h.Key]
		if !ok {
			return fmt.Errorf("pool holds %s, the model does not", h.Key)
		}
		if h.Workers != g.share.Workers || h.MemMB != g.share.MemMB || h.CountsCap != g.countsCap {
			return fmt.Errorf("holder %+v, model %+v", h, g)
		}
		if h.CountsCap {
			hs++
		}
		hw += h.Workers
		hm += h.MemMB
	}
	if hs != u.Sessions || hw != u.Workers || hm != u.MemMB {
		return fmt.Errorf("usage sums (%d, %d, %d) != sum over holders (%d, %d, %d)", u.Sessions, u.Workers, u.MemMB, hs, hw, hm)
	}
	if len(u.Refusals) > RefusalRingSize {
		return fmt.Errorf("refusal ring holds %d > %d", len(u.Refusals), RefusalRingSize)
	}
	return nil
}
