package runcore

// The pressure gate (phase-5-pressure-gate): admission's real-time "is there
// room right now?" check, beside the fixed session/worker/memory limits pool.go
// already enforces. Those limits answer "would admitting this push a reserved
// sum over its budget"; this gate answers a different question — "is the
// machine, right now, already too busy to take on one more process tree" —
// from the host sampler's own readings, not from what the pool has reserved.

import (
	"fmt"
	"sync"
	"time"
)

// PressureStaleAfter bounds how old a host sample may be before a check
// ignores it and fails open. A sampler that has stopped ticking must never
// turn into a silent admission freeze.
const PressureStaleAfter = 30 * time.Second

// pressureHysteresisFactor is how far below the threshold load must fall
// before a tripped gate admits again: 0.9 × load_factor × NumCPU, so
// admission does not flap once load sits right at the edge.
const pressureHysteresisFactor = 0.9

// PressureSample is the host reading a pressure check judges admission
// against — hoststat.Snapshot's fields shaped down to what this gate needs,
// so this package does not import hoststat.
type PressureSample struct {
	At         time.Time
	Load1      float64
	NumCPU     int
	RAMAvailMB int
}

// PressureLimits is the pressure gate's configuration, read fresh at every
// check (poolcfg.Snapshot.Pressure mirrors the three stored keys).
type PressureLimits struct {
	Enabled    bool
	LoadFactor float64
	MinFreeMB  int
}

// NewPressureGate builds the hook Slots.SetPressure wires: sample is the
// latest host reading (wrap hoststat.Sampler.Latest), limits reads the
// pressure settings fresh, now is time.Now in production (injected so tests
// control staleness without a real clock).
//
// Fails open — admits — when the gate is disabled, no sample has been taken
// yet, or the sample is older than PressureStaleAfter: a technicality must
// never block real work.
//
// Hysteresis: once a check refuses for load, the gate stays tripped — the
// NEXT check refuses again unless load1 has fallen to
// pressureHysteresisFactor × load_factor × NumCPU, even if it dips back
// under the plain threshold in between. RAM has no hysteresis of its own: it
// is not the resource that flaps under load, and any refusal (load or RAM)
// trips the same gate, so a RAM-caused refusal also raises the load bar for
// the next check until the gate clears.
func NewPressureGate(
	sample func() (PressureSample, bool),
	limits func() PressureLimits,
	now func() time.Time,
) func() (ok bool, reason string, free, want int) {
	if now == nil {
		now = time.Now
	}
	var (
		mu      sync.Mutex
		tripped bool
	)
	return func() (bool, string, int, int) {
		lim := limits()
		if !lim.Enabled {
			return true, "", 0, 0
		}
		snap, ok := sample()
		if !ok || now().Sub(snap.At) > PressureStaleAfter {
			return true, "", 0, 0
		}

		cpus := snap.NumCPU
		if cpus < 1 {
			cpus = 1
		}
		threshold := lim.LoadFactor * float64(cpus)

		mu.Lock()
		wasTripped := tripped
		mu.Unlock()
		loadCeiling := threshold
		if wasTripped {
			loadCeiling = threshold * pressureHysteresisFactor
		}

		loadOK := snap.Load1 <= loadCeiling
		ramOK := snap.RAMAvailMB >= lim.MinFreeMB
		admit := loadOK && ramOK

		mu.Lock()
		tripped = !admit
		mu.Unlock()

		if admit {
			return true, "", 0, 0
		}
		if !loadOK {
			return false, fmt.Sprintf("machine busy (load %.1f/%.1f)", snap.Load1, threshold), 0, 0
		}
		return false, fmt.Sprintf("machine busy (%dMB free, need %dMB)", snap.RAMAvailMB, lim.MinFreeMB),
			snap.RAMAvailMB, lim.MinFreeMB
	}
}
