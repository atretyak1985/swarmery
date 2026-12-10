package runcore

import (
	"testing"
	"time"
)

func fixedNow(t time.Time) func() time.Time { return func() time.Time { return t } }

func busySample(at time.Time, load1 float64, numCPU, ramAvailMB int) func() (PressureSample, bool) {
	return func() (PressureSample, bool) {
		return PressureSample{At: at, Load1: load1, NumCPU: numCPU, RAMAvailMB: ramAvailMB}, true
	}
}

func fixedLimits(enabled bool, loadFactor float64, minFreeMB int) func() PressureLimits {
	return func() PressureLimits {
		return PressureLimits{Enabled: enabled, LoadFactor: loadFactor, MinFreeMB: minFreeMB}
	}
}

// TestPressureGateRefusesOverLoad: load1 above factor × NumCPU refuses, with
// a reason naming the load and the threshold.
func TestPressureGateRefusesOverLoad(t *testing.T) {
	now := time.Now()
	gate := NewPressureGate(busySample(now, 10, 4, 8192), fixedLimits(true, 1.5, 4096), fixedNow(now))
	ok, reason, free, want := gate()
	if ok {
		t.Fatal("load 10 > 1.5×4=6: expected a refusal")
	}
	if reason == "" {
		t.Error("refusal carries no reason")
	}
	if free != 0 || want != 0 {
		t.Errorf("a load refusal should carry no RAM numbers, got free=%d want=%d", free, want)
	}
}

// TestPressureGateRefusesOnLowRAM: RAM below the floor refuses even with load
// comfortably under the threshold, carrying the RAM numbers.
func TestPressureGateRefusesOnLowRAM(t *testing.T) {
	now := time.Now()
	gate := NewPressureGate(busySample(now, 1, 8, 1024), fixedLimits(true, 1.5, 4096), fixedNow(now))
	ok, reason, free, want := gate()
	if ok {
		t.Fatal("RAM 1024 < floor 4096: expected a refusal")
	}
	if reason == "" {
		t.Error("refusal carries no reason")
	}
	if free != 1024 || want != 4096 {
		t.Errorf("free=%d want=%d, want 1024/4096", free, want)
	}
}

// TestPressureGateAdmitsBelowThreshold: comfortable load and RAM admit.
func TestPressureGateAdmitsBelowThreshold(t *testing.T) {
	now := time.Now()
	gate := NewPressureGate(busySample(now, 2, 8, 8192), fixedLimits(true, 1.5, 4096), fixedNow(now))
	if ok, reason, _, _ := gate(); !ok {
		t.Fatalf("expected admission, got refused: %s", reason)
	}
}

// TestPressureGateHysteresis: once refused for load, the gate stays refused
// until load1 drops to 0.9 × threshold — not merely back under the plain
// threshold.
func TestPressureGateHysteresis(t *testing.T) {
	now := time.Now()
	var load float64
	sample := func() (PressureSample, bool) {
		return PressureSample{At: now, Load1: load, NumCPU: 4, RAMAvailMB: 8192}, true
	}
	gate := NewPressureGate(sample, fixedLimits(true, 1.5, 4096), fixedNow(now))
	// threshold = 1.5 × 4 = 6; hysteresis floor = 0.9 × 6 = 5.4
	load = 10
	if ok, _, _, _ := gate(); ok {
		t.Fatal("load 10 > 6: expected a refusal")
	}
	load = 5.9 // under the plain threshold, still above the hysteresis floor
	if ok, _, _, _ := gate(); ok {
		t.Fatal("tripped gate admitted again before load fell to 0.9×threshold")
	}
	load = 5.0 // at/under 5.4
	if ok, _, _, _ := gate(); !ok {
		t.Fatal("load fell to the hysteresis floor: expected admission")
	}
	load = 5.9 // back over the plain threshold but under 6: fine now the gate cleared
	if ok, _, _, _ := gate(); !ok {
		t.Fatal("gate cleared: load under the plain threshold should admit")
	}
}

// TestPressureGateFailOpenStale: a sample older than PressureStaleAfter is
// ignored and the gate admits.
func TestPressureGateFailOpenStale(t *testing.T) {
	sampleAt := time.Now().Add(-time.Hour)
	checkAt := sampleAt.Add(PressureStaleAfter + time.Second)
	gate := NewPressureGate(busySample(sampleAt, 999, 1, 0), fixedLimits(true, 1.5, 4096), fixedNow(checkAt))
	if ok, reason, _, _ := gate(); !ok {
		t.Fatalf("a stale sample must fail open, got refused: %s", reason)
	}
}

// TestPressureGateFailOpenNoSample: no sample yet admits.
func TestPressureGateFailOpenNoSample(t *testing.T) {
	gate := NewPressureGate(
		func() (PressureSample, bool) { return PressureSample{}, false },
		fixedLimits(true, 1.5, 4096), nil,
	)
	if ok, reason, _, _ := gate(); !ok {
		t.Fatalf("no sample must fail open, got refused: %s", reason)
	}
}

// TestPressureGateDisabled: pressure.enabled = false never refuses, however
// busy the sample.
func TestPressureGateDisabled(t *testing.T) {
	now := time.Now()
	gate := NewPressureGate(busySample(now, 999, 1, 0), fixedLimits(false, 1.5, 4096), fixedNow(now))
	if ok, reason, _, _ := gate(); !ok {
		t.Fatalf("pressure disabled must always admit, got refused: %s", reason)
	}
}

// TestSlotsPressureRefusal: Slots.TryAcquire refuses with resource "pressure"
// when the pressure hook says no, and admits once it says yes — never
// touching the key's single-flight or resource bookkeeping.
func TestSlotsPressureRefusal(t *testing.T) {
	s := NewSlots(4)
	busy := true
	s.SetPressure(func() (bool, string, int, int) {
		if busy {
			return false, "machine busy (load 41/24)", 0, 0
		}
		return true, "", 0, 0
	})

	_, err := s.TryAcquire("phase:1", "", nil)
	if err == nil {
		t.Fatal("expected the pressure hook to refuse admission")
	}
	var nse *NoSlotError
	if !errorsAsNoSlot(err, &nse) {
		t.Fatalf("err = %v, want *NoSlotError", err)
	}
	if nse.Resource != "pressure" {
		t.Errorf("Resource = %q, want %q", nse.Resource, "pressure")
	}
	if nse.Detail == "" {
		t.Error("NoSlotError carries no Detail")
	}
	u := s.Usage()
	if len(u.Refusals) != 1 || u.Refusals[0].Resource != "pressure" || u.Refusals[0].Detail == "" {
		t.Errorf("refusal ring = %+v", u.Refusals)
	}

	busy = false
	release, err := s.TryAcquire("phase:1", "", nil)
	if err != nil {
		t.Fatalf("expected admission once the pressure hook clears: %v", err)
	}
	release()
}

// TestSlotsPressureIgnoresNonCountingRequests: a grant that does not count
// against the session cap is never put through the pressure gate.
func TestSlotsPressureIgnoresNonCountingRequests(t *testing.T) {
	s := NewSlots(4)
	s.SetPressure(func() (bool, string, int, int) { return false, "machine busy", 0, 0 })
	_, _, err := s.Reserve(Request{Key: "verify:1", Kind: KindDefault, CountsCap: false})
	if err != nil {
		t.Fatalf("a non-counting request must bypass the pressure gate: %v", err)
	}
}

func errorsAsNoSlot(err error, target **NoSlotError) bool {
	nse, ok := err.(*NoSlotError)
	if !ok {
		return false
	}
	*target = nse
	return true
}
