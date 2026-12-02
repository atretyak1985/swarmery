package runcore

import (
	"errors"
	"math"
	"testing"
)

// An oversized share must be refused, never wrap the admission sum negative and
// get admitted (review M1, srp Phase 4).
func TestReserve_OversizedShareCannotOverflow(t *testing.T) {
	s := NewSlots(8)
	s.SetLimits(func() Limits { return Limits{MaxSessions: 8, Workers: 14, MemMB: 36864} })
	_, rel, err := s.Reserve(Request{Key: "phaserun:1", Share: Share{Workers: 1, MemMB: 1}, CountsCap: true})
	if err != nil {
		t.Fatalf("first reserve: %v", err)
	}
	defer rel()
	for _, sh := range []Share{{Workers: math.MaxInt, MemMB: 1}, {Workers: 1, MemMB: math.MaxInt}} {
		_, _, err := s.Reserve(Request{Key: "phaserun:2", Share: sh, CountsCap: true})
		var ns *NoSlotError
		if !errors.As(err, &ns) {
			t.Fatalf("share %+v admitted (err=%v), want refusal", sh, err)
		}
	}
	// A huge share recorded with the check off is clamped, so turning the check
	// back on still refuses instead of admitting past a wrapped sum.
	s.SetLimits(func() Limits { return Limits{MaxSessions: 8, Workers: 14, MemMB: 36864, WorkersOff: true} })
	_, rel2, err := s.Reserve(Request{Key: "phaserun:3", Share: Share{Workers: math.MaxInt}, CountsCap: true})
	if err != nil {
		t.Fatalf("reserve with workers off: %v", err)
	}
	defer rel2()
	_, _, err = s.Reserve(Request{Key: "phaserun:4", Share: Share{Workers: math.MaxInt}, CountsCap: true})
	if err != nil {
		t.Fatalf("second reserve with workers off: %v", err)
	}
	s.SetLimits(func() Limits { return Limits{MaxSessions: 8, Workers: 14, MemMB: 36864} })
	if _, _, err := s.Reserve(Request{Key: "phaserun:5", Share: Share{Workers: 1}, CountsCap: true}); err == nil {
		t.Fatal("admitted a worker share while the pool is over-reserved")
	}
}

// A sessions refusal names only cap-counted holders; a workers refusal only
// holders with a worker share (review L1, SC-17).
func TestRefusalHolders_OnlyThoseHoldingTheResource(t *testing.T) {
	s := NewSlots(1)
	s.SetLimits(func() Limits { return Limits{MaxSessions: 1, Workers: 4, MemMB: 4096} })
	_, r1, err := s.Reserve(Request{Key: "dispatch:1", Share: Share{Workers: 0, MemMB: 100}, CountsCap: true})
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	_, r2, err := s.Reserve(Request{Key: "verify:2", Share: Share{Workers: 4, MemMB: 100}, CountsCap: false})
	if err != nil {
		t.Fatal(err)
	}
	defer r2()
	_, _, err = s.Reserve(Request{Key: "phaserun:3", Share: Share{Workers: 1}, CountsCap: true})
	var ns *NoSlotError
	if !errors.As(err, &ns) || ns.Resource != ResourceSessions {
		t.Fatalf("want sessions refusal, got %v", err)
	}
	if len(ns.Holders) != 1 || ns.Holders[0].Key != "dispatch:1" {
		t.Fatalf("sessions holders = %+v, want only dispatch:1", ns.Holders)
	}
	_, _, err = s.Reserve(Request{Key: "verify:4", Share: Share{Workers: 1}, CountsCap: false})
	if !errors.As(err, &ns) || ns.Resource != ResourceWorkers {
		t.Fatalf("want workers refusal, got %v", err)
	}
	if len(ns.Holders) != 1 || ns.Holders[0].Key != "verify:2" {
		t.Fatalf("workers holders = %+v, want only verify:2", ns.Holders)
	}
}
