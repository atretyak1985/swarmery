package runcore

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
)

// Seed policy: run i uses seed propBaseSeed+i, so every run is reproducible and a
// failure prints the one seed to replay with runPoolSequence(seed).
const (
	propRuns     = 2000
	propSteps    = 60
	propBaseSeed = int64(20261202)
	propKeys     = 8
)

// SC-4: over thousands of random sequences of Reserve / TryAcquire / release /
// double release / release by key / Adopt / limit change, a successful admission
// never leaves a checked sum above the limit read for it, the pool's sums always
// equal the sums over live grants, every decision matches a reference model, and
// the pool is empty once every grant is released.
func TestPool_PropertyInvariantHoldsOverRandomSequences(t *testing.T) {
	for i := range propRuns {
		seed := propBaseSeed + int64(i)
		if err := runPoolSequence(seed); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
}

type modelGrant struct {
	share   Share
	capped  bool
	release func()
}

type poolModel struct {
	live map[string]modelGrant
}

func (m poolModel) sums() reserved {
	var r reserved
	for _, g := range m.live {
		if g.capped {
			r.sessions++
		}
		r.workers += g.share.Workers
		r.memMB += g.share.MemMB
	}
	return r
}

// expect is the reference decision: "" admits, otherwise the short resource.
func (m poolModel) expect(share Share, capped bool, lim Limits) string {
	sum := m.sums()
	switch {
	case capped && sum.sessions+1 > lim.MaxSessions:
		return ResourceSessions
	case !lim.WorkersOff && sum.workers+share.Workers > lim.Workers:
		return ResourceWorkers
	case !lim.MemOff && sum.memMB+share.MemMB > lim.MemMB:
		return ResourceMemory
	}
	return ""
}

func randomLimits(rng *rand.Rand) Limits {
	return Limits{
		MaxSessions:  rng.IntN(6),
		Workers:      rng.IntN(17),
		MemMB:        rng.IntN(9) * 500,
		WorkersOff:   rng.IntN(5) == 0,
		MemOff:       rng.IntN(5) == 0,
		DefaultShare: Share{Workers: rng.IntN(5) - 1, MemMB: rng.IntN(5)*250 - 250},
	}
}

func clampShare(sh Share) Share {
	return Share{Workers: max(0, sh.Workers), MemMB: max(0, sh.MemMB)}
}

func runPoolSequence(seed int64) error {
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))
	lim := randomLimits(rng)
	s := NewSlots(1)
	s.SetLimits(func() Limits { return lim })
	m := poolModel{live: map[string]modelGrant{}}
	var stale []func()

	for step := range propSteps {
		key := SlotKey("phaserun", int64(rng.IntN(propKeys)))
		op := rng.IntN(100)
		switch {
		case op < 40: // Reserve, or TryAcquire (the default share)
			viaTry := rng.IntN(5) == 0
			share := Share{Workers: rng.IntN(7) - 1, MemMB: rng.IntN(9)*250 - 250}
			capped := rng.IntN(5) != 0
			if viaTry {
				share, capped = lim.DefaultShare, true
			}
			share = clampShare(share)
			r := Request{Key: key, Kind: "phase", Share: share, CountsCap: capped}
			_, held := m.live[key]
			want := m.expect(share, capped, lim)
			if can := s.CanAdmit(r); can != (!held && want == "") {
				return fmt.Errorf("step %d: CanAdmit(%s %+v capped=%v) = %v, model says held=%v short=%q", step, key, share, capped, can, held, want)
			}
			var (
				release func()
				err     error
			)
			if viaTry {
				release, err = s.TryAcquire(key, "u", nil)
			} else {
				_, release, err = s.Reserve(r)
			}
			switch {
			case held:
				if !errors.Is(err, ErrBusy) {
					return fmt.Errorf("step %d: duplicate %s: err = %v, want ErrBusy", step, key, err)
				}
			case want != "":
				var ns *NoSlotError
				if !errors.As(err, &ns) || ns.Resource != want {
					return fmt.Errorf("step %d: %s %+v under %+v: err = %v, want %s short", step, key, share, lim, err, want)
				}
			default:
				if err != nil {
					return fmt.Errorf("step %d: %s %+v under %+v sums %+v: refused %v, model admits", step, key, share, lim, m.sums(), err)
				}
				m.live[key] = modelGrant{share: share, capped: capped, release: release}
				// The invariant: an admission never leaves a checked sum above the limit
				// read for it.
				u := s.Usage()
				if capped && u.Sessions > lim.MaxSessions {
					return fmt.Errorf("step %d: sessions %d > %d after admitting %s", step, u.Sessions, lim.MaxSessions, key)
				}
				if !lim.WorkersOff && u.Workers > lim.Workers {
					return fmt.Errorf("step %d: workers %d > %d after admitting %s", step, u.Workers, lim.Workers, key)
				}
				if !lim.MemOff && u.MemMB > lim.MemMB {
					return fmt.Errorf("step %d: memory %d > %d after admitting %s", step, u.MemMB, lim.MemMB, key)
				}
			}
		case op < 60: // release a live grant through its closure
			if g, ok := m.live[key]; ok {
				g.release()
				delete(m.live, key)
				stale = append(stale, g.release)
			}
		case op < 65: // release by key
			_, held := m.live[key]
			if got := s.Release(key); got != held {
				return fmt.Errorf("step %d: Release(%s) = %v, model held=%v", step, key, got, held)
			}
			if g, ok := m.live[key]; ok {
				stale = append(stale, g.release)
				delete(m.live, key)
			}
		case op < 75: // double release — must never touch a later grant on the key
			if len(stale) > 0 {
				stale[rng.IntN(len(stale))]()
			}
		case op < 85: // Adopt ignores every limit
			_, held := m.live[key]
			release, ok := s.Adopt(key, "u", nil)
			if ok == held {
				return fmt.Errorf("step %d: Adopt(%s) ok=%v, model held=%v", step, key, ok, held)
			}
			if ok {
				m.live[key] = modelGrant{share: clampShare(lim.DefaultShare), capped: true, release: release}
			}
		default: // live limit change: held grants are untouched
			lim = randomLimits(rng)
		}
		if err := checkSums(s, m); err != nil {
			return fmt.Errorf("step %d: %w", step, err)
		}
	}

	for _, g := range m.live {
		g.release()
	}
	for _, rel := range stale {
		rel()
	}
	if u := s.Usage(); u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 || s.Count() != 0 {
		return fmt.Errorf("pool not empty after releasing everything: %+v", u)
	}
	return nil
}

// checkSums asserts the pool's sums and holders equal the model's live grants.
func checkSums(s *Slots, m poolModel) error {
	u := s.Usage()
	want := m.sums()
	if u.Sessions != want.sessions || u.Workers != want.workers || u.MemMB != want.memMB {
		return fmt.Errorf("usage %d/%d/%d, live grants sum to %+v", u.Sessions, u.Workers, u.MemMB, want)
	}
	if len(u.Holders) != len(m.live) {
		return fmt.Errorf("%d holders, model has %d", len(u.Holders), len(m.live))
	}
	for _, h := range u.Holders {
		g, ok := m.live[h.Key]
		if !ok || h.Workers != g.share.Workers || h.MemMB != g.share.MemMB || h.CountsCap != g.capped {
			return fmt.Errorf("holder %+v, model %+v (present=%v)", h, g, ok)
		}
	}
	return nil
}
