package poolcfg

import (
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// machine16x48 is the Dec 1 machine: 16 CPUs, 48 GB.
var machine16x48 = Machine{NumCPU: 16, RAMMB: 48 << 10}

func noEnv(string) string { return "" }

// Snapshot.Request for every kind with nothing stored: each kind inherits the
// default share (A-3), the budget equals the share, the timeout is the default,
// and the source names the kind's profile.
func TestRequestEveryKindDefaults(t *testing.T) {
	s := resolve(machine16x48, nil, noEnv)
	for _, kind := range Kinds {
		r := s.Request(kind, nil)
		want := runcore.Request{
			Kind:          kind,
			Share:         runcore.Share{Workers: 3, MemMB: 9216},
			CountsCap:     true,
			BudgetWorkers: 3,
			BudgetMemMB:   9216,
			CmdTimeout:    30 * time.Minute,
			Source:        "profile:" + kind,
		}
		if r.Requested != nil {
			t.Errorf("%s: requested %+v, want nil without an override", kind, *r.Requested)
		}
		r.Requested = nil
		if r.Cancel != nil {
			t.Errorf("%s: request carries a cancel hook", kind)
		}
		r.Cancel, want.Cancel = nil, nil
		if r.Kind != want.Kind || r.Share != want.Share || r.CountsCap != want.CountsCap ||
			r.BudgetWorkers != want.BudgetWorkers || r.BudgetMemMB != want.BudgetMemMB ||
			r.CmdTimeout != want.CmdTimeout || r.Source != want.Source || r.Key != "" || r.UUID != "" {
			t.Errorf("%s: request %+v, want %+v", kind, r, want)
		}
	}
}

// Each kind reserves its own profile once one is stored, and the budget floor
// keeps a no-worker kind at one enforced worker (A-5) while reserving none.
func TestRequestKindProfilesAndWorkerFloor(t *testing.T) {
	stored := Recommended(machine16x48, 4)
	s := resolve(machine16x48, stored, noEnv)
	cases := map[string]struct {
		share   runcore.Share
		budgetW int
	}{
		KindDefault:      {runcore.Share{Workers: 3, MemMB: 8960}, 3},
		KindPhase:        {runcore.Share{Workers: 3, MemMB: 8960}, 3},
		KindOrchestrator: {runcore.Share{Workers: 0, MemMB: 1024}, 1},
		KindVerify:       {runcore.Share{Workers: 3, MemMB: 9216}, 3},
		KindPlanning:     {runcore.Share{Workers: 0, MemMB: 1024}, 1},
	}
	for kind, c := range cases {
		r := s.Request(kind, nil)
		if r.Share != c.share || r.BudgetWorkers != c.budgetW || r.BudgetMemMB != c.share.MemMB {
			t.Errorf("%s: share %+v budget %d/%d, want %+v budget %d/%d",
				kind, r.Share, r.BudgetWorkers, r.BudgetMemMB, c.share, c.budgetW, c.share.MemMB)
		}
		if r.Source != "profile:"+kind || !r.CountsCap || r.Kind != kind {
			t.Errorf("%s: source %q countsCap %v kind %q", kind, r.Source, r.CountsCap, r.Kind)
		}
	}
	// An unknown kind falls back to the default profile, under its own name.
	if r := s.Request("nosuch", nil); r.Share != cases[KindDefault].share || r.Kind != "nosuch" {
		t.Errorf("unknown kind: %+v", r)
	}
}

// An override replaces the profile's share, is recorded as Requested (a copy,
// not the caller's pointer) and is labelled as the phase document's.
func TestRequestOverride(t *testing.T) {
	s := resolve(machine16x48, nil, noEnv)
	ov := &runcore.Share{Workers: 6, MemMB: 16384}
	r := s.Request(KindPhase, ov)
	if r.Share != *ov || r.BudgetWorkers != 6 || r.BudgetMemMB != 16384 || r.Source != SourcePhaseDoc {
		t.Errorf("override: %+v", r)
	}
	if r.Requested == nil || *r.Requested != *ov {
		t.Fatalf("requested = %v, want %+v", r.Requested, *ov)
	}
	if r.Requested == ov {
		t.Error("requested aliases the caller's override")
	}
	// A zero-worker override still runs with one enforced worker.
	if r := s.Request(KindPhase, &runcore.Share{MemMB: 512}); r.Share.Workers != 0 || r.BudgetWorkers != 1 {
		t.Errorf("zero-worker override: %+v", r)
	}
}

// The Off flags: a resource whose rule is off reserves none of it and
// enforces none of it — and so does an override asking for it.
func TestRequestOffFlags(t *testing.T) {
	cases := []struct {
		name               string
		env                map[string]string
		wantW, wantM, budW int
		budM               int
		timeout            time.Duration
	}{
		{"workers off", map[string]string{EnvTestWorkers: "off"}, 0, 9216, 0, 9216, 30 * time.Minute},
		{"memory off", map[string]string{EnvSessionMem: "off"}, 3, 0, 3, 0, 30 * time.Minute},
		{"timeout off", map[string]string{EnvCmdTimeout: "off"}, 3, 9216, 3, 9216, 0},
		{"all off", map[string]string{EnvTestWorkers: "off", EnvSessionMem: "off", EnvCmdTimeout: "off"}, 0, 0, 0, 0, 0},
	}
	for _, c := range cases {
		s := resolve(machine16x48, nil, func(k string) string { return c.env[k] })
		for _, ov := range []*runcore.Share{nil, {Workers: 5, MemMB: 4096}} {
			r := s.Request(KindPhase, ov)
			wantW, wantM, budW, budM := c.wantW, c.wantM, c.budW, c.budM
			if ov != nil {
				if !s.WorkersOff {
					wantW, budW = 5, 5
				}
				if !s.MemOff {
					wantM, budM = 4096, 4096
				}
			}
			if r.Share.Workers != wantW || r.Share.MemMB != wantM || r.BudgetWorkers != budW || r.BudgetMemMB != budM || r.CmdTimeout != c.timeout {
				t.Errorf("%s (override %v): share %+v budget %d/%d timeout %s, want %d/%d budget %d/%d timeout %s",
					c.name, ov != nil, r.Share, r.BudgetWorkers, r.BudgetMemMB, r.CmdTimeout, wantW, wantM, budW, budM, c.timeout)
			}
		}
	}
}

// Limits mirrors the snapshot: cap, both pools, the Off flags and the default
// share, zeroed for a resource that is off.
func TestSnapshotLimits(t *testing.T) {
	s := resolve(machine16x48, nil, noEnv)
	want := runcore.Limits{MaxSessions: 4, Workers: 14, MemMB: 36864, DefaultShare: runcore.Share{Workers: 3, MemMB: 9216}}
	if got := s.Limits(); got != want {
		t.Errorf("limits %+v, want %+v", got, want)
	}
	off := resolve(machine16x48, nil, envOf(map[string]string{EnvTestWorkers: "off", EnvSessionMem: "off"}))
	got := off.Limits()
	if !got.WorkersOff || !got.MemOff || got.DefaultShare != (runcore.Share{}) {
		t.Errorf("off limits %+v", got)
	}
	// The preset: one more session, the machine's pools, the trimmed share.
	pre := resolve(machine16x48, Recommended(machine16x48, 4), noEnv).Limits()
	if pre.MaxSessions != 5 || pre.Workers != 14 || pre.MemMB != 36864 || pre.DefaultShare != (runcore.Share{Workers: 3, MemMB: 8960}) {
		t.Errorf("preset limits %+v", pre)
	}
}

// The compatibility link to the landed test-worker-budget functions: with
// nothing stored, the request's enforced budget is what runcore computes per
// spawn today.
func TestRequestBudgetMatchesLandedBudget(t *testing.T) {
	for _, m := range []Machine{machine16x48, {NumCPU: 4, RAMMB: 8 << 10}, {NumCPU: 64, RAMMB: 256 << 10}} {
		s := resolve(m, nil, noEnv)
		b := runcore.ResolveSessionBudget(noEnv, m.NumCPU, DefaultMaxSessions, m.RAMMB)
		r := s.Request(KindDefault, nil)
		if r.BudgetWorkers != b.Workers || r.BudgetMemMB != b.MemMB || r.CmdTimeout != b.Timeout {
			t.Errorf("%+v: request budget %d/%d/%s, landed %d/%d/%s", m, r.BudgetWorkers, r.BudgetMemMB, r.CmdTimeout, b.Workers, b.MemMB, b.Timeout)
		}
	}
}
