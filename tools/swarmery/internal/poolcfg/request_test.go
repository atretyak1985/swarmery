package poolcfg_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// Snapshot.Request and Snapshot.Limits (shared-resource-pool Phase 7): what an
// engine asks the pool for, and what the pool reads at every admission.

// With nothing stored and no env, every kind inherits the default share and is
// told exactly the landed per-session budget — 16 CPUs / 48 GB. With
// lease.enabled defaulting to true (Phase 4, heavy-command-lease) the built-in
// session cap is LeaseDefaultMaxSessions (6, phase-5-pressure-gate), so the
// inherited share is max(1, 14/6) = 2 workers, 36864/6 = 6144 MB, 30m. The
// default/phase/verify kinds no longer RESERVE that worker share at admission
// — the lease hands workers out at run time instead — while BudgetWorkers
// (what the session is told) is unchanged.
func TestRequestEveryKindDefaults(t *testing.T) {
	snap := poolcfg.Resolve(m16x48, nil, nil)
	for _, kind := range poolcfg.Kinds {
		t.Run(kind, func(t *testing.T) {
			req := snap.Request(kind, nil)
			// Workers: the inherited default share, except for tdd, whose built-in
			// default is one worker because its suite runs alone
			// (poolcfg.kindWorkerDefaults). Memory is inherited by every kind.
			workers := 2
			if kind == poolcfg.KindTDD {
				workers = 1
			}
			shareWorkers := workers
			if kind == poolcfg.KindDefault || kind == poolcfg.KindPhase || kind == poolcfg.KindVerify {
				shareWorkers = 0
			}
			want := runcore.Request{
				Kind: kind, Share: runcore.Share{Workers: shareWorkers, MemMB: 6144}, CountsCap: true,
				BudgetWorkers: workers, BudgetMemMB: 6144, CmdTimeout: 30 * time.Minute,
				Source: "profile:" + kind,
			}
			assertRequest(t, req, want)
		})
	}
}

// A kind's stored profile is what it reserves; a profile of 0 workers reserves
// none and is still told one worker (README A-5: the budget floor).
func TestRequestStoredProfilesAndFloor(t *testing.T) {
	snap := poolcfg.Resolve(m16x48, map[string]string{
		poolcfg.ProfileWorkersKey(poolcfg.KindOrchestrator): "0",
		poolcfg.ProfileMemKey(poolcfg.KindOrchestrator):     "1024",
		poolcfg.ProfileWorkersKey(poolcfg.KindPhase):        "5",
		poolcfg.ProfileMemKey(poolcfg.KindPhase):            "8192",
	}, nil)

	assertRequest(t, snap.Request(poolcfg.KindOrchestrator, nil), runcore.Request{
		Kind: poolcfg.KindOrchestrator, Share: runcore.Share{Workers: 0, MemMB: 1024}, CountsCap: true,
		BudgetWorkers: 1, BudgetMemMB: 1024, CmdTimeout: 30 * time.Minute,
		Source: "profile:orchestrator",
	})
	// phase is lease-managed: it still reserves 0 workers (the lease governs
	// them at run time) even with 5 stored, though the session is still TOLD 5.
	assertRequest(t, snap.Request(poolcfg.KindPhase, nil), runcore.Request{
		Kind: poolcfg.KindPhase, Share: runcore.Share{Workers: 0, MemMB: 8192}, CountsCap: true,
		BudgetWorkers: 5, BudgetMemMB: 8192, CmdTimeout: 30 * time.Minute,
		Source: "profile:phase",
	})
	// A kind with nothing stored still inherits the default share; verify is
	// also lease-managed, so its share reserves 0 workers.
	assertRequest(t, snap.Request(poolcfg.KindVerify, nil), runcore.Request{
		Kind: poolcfg.KindVerify, Share: runcore.Share{Workers: 0, MemMB: 6144}, CountsCap: true,
		BudgetWorkers: 2, BudgetMemMB: 6144, CmdTimeout: 30 * time.Minute,
		Source: "profile:verify",
	})
	// "" is the default kind; an unknown kind keeps its name and draws the
	// default share. Neither "" nor an unknown kind is lease-managed by name
	// (only default/phase/verify are), so "routine" still reserves it in full.
	if req := snap.Request("", nil); req.Kind != poolcfg.KindDefault || req.Source != "profile:default" {
		t.Errorf(`Request("") = kind %q source %q, want default`, req.Kind, req.Source)
	}
	if req := snap.Request("routine", nil); req.Kind != "routine" || req.Share != (runcore.Share{Workers: 2, MemMB: 6144}) {
		t.Errorf(`Request("routine") = %+v, want kind routine with the default share`, req)
	}
}

// The override replaces the profile, is recorded as Requested (a copy the
// caller cannot rewrite afterwards) and marks the source phase-doc; the floor
// applies to it too.
func TestRequestOverride(t *testing.T) {
	snap := poolcfg.Resolve(m16x48, nil, nil)
	over := runcore.Share{Workers: 6, MemMB: 16384}
	req := snap.Request(poolcfg.KindPhase, &over)
	// phase is lease-managed: the share reserved at admission is 0 regardless
	// of what the phase document asked for; Requested still carries the ask.
	assertRequest(t, req, runcore.Request{
		Kind: poolcfg.KindPhase, Share: runcore.Share{Workers: 0, MemMB: 16384}, CountsCap: true,
		BudgetWorkers: 6, BudgetMemMB: 16384, CmdTimeout: 30 * time.Minute,
		Requested: &runcore.Share{Workers: 6, MemMB: 16384}, Source: poolcfg.SourcePhaseDoc,
	})
	over.Workers = 99
	if req.Requested.Workers != 6 {
		t.Errorf("Requested follows the caller's variable: %d, want 6", req.Requested.Workers)
	}

	zero := runcore.Share{Workers: 0, MemMB: 512}
	req = snap.Request(poolcfg.KindPhase, &zero)
	if req.Share.Workers != 0 || req.BudgetWorkers != 1 || req.BudgetMemMB != 512 {
		t.Errorf("override of 0 workers: share %+v budget %d/%d, want 0 reserved, 1 worker, 512 MB",
			req.Share, req.BudgetWorkers, req.BudgetMemMB)
	}
	neg := runcore.Share{Workers: -3, MemMB: -1}
	req = snap.Request(poolcfg.KindPhase, &neg)
	if req.Share != (runcore.Share{}) || req.BudgetWorkers != 1 || req.BudgetMemMB != 0 {
		t.Errorf("negative override: share %+v budget %d/%d, want nothing reserved, 1 worker, 0 MB",
			req.Share, req.BudgetWorkers, req.BudgetMemMB)
	}
}

// The worker rule off (SWARMERY_TEST_WORKERS=off): no kind reserves a worker
// or is told one — an override included — while memory is untouched.
func TestRequestWorkersOff(t *testing.T) {
	snap := poolcfg.Resolve(m16x48, nil, envOf(map[string]string{poolcfg.EnvTestWorkers: "off"}))
	over := runcore.Share{Workers: 6, MemMB: 4096}
	for _, kind := range poolcfg.Kinds {
		req := snap.Request(kind, nil)
		if req.Share.Workers != 0 || req.BudgetWorkers != 0 {
			t.Errorf("%s: workers %d / budget %d, want 0/0 with the rule off", kind, req.Share.Workers, req.BudgetWorkers)
		}
		if req.Share.MemMB != 6144 || req.BudgetMemMB != 6144 {
			t.Errorf("%s: memory %d / budget %d, want 6144/6144", kind, req.Share.MemMB, req.BudgetMemMB)
		}
	}
	req := snap.Request(poolcfg.KindPhase, &over)
	if req.Share != (runcore.Share{Workers: 0, MemMB: 4096}) || req.BudgetWorkers != 0 || req.Requested.Workers != 6 {
		t.Errorf("override with the worker rule off: %+v, want 0 workers reserved and told, the request kept", req)
	}
	if lim := snap.Limits(); !lim.WorkersOff || lim.DefaultShare.Workers != 0 {
		t.Errorf("Limits = %+v, want WorkersOff and no default worker share", lim)
	}
}

// The memory rule off — by env, or because RAM is unknown — reserves and tells
// no memory; the worker share is untouched.
func TestRequestMemOff(t *testing.T) {
	cases := map[string]poolcfg.Snapshot{
		"env off":     poolcfg.Resolve(m16x48, nil, envOf(map[string]string{poolcfg.EnvSessionMem: "off"})),
		"unknown RAM": poolcfg.Resolve(poolcfg.Machine{NumCPU: 16}, nil, nil),
	}
	for name, snap := range cases {
		t.Run(name, func(t *testing.T) {
			over := runcore.Share{Workers: 2, MemMB: 4096}
			for _, req := range []runcore.Request{snap.Request(poolcfg.KindPhase, nil), snap.Request(poolcfg.KindPhase, &over)} {
				if req.Share.MemMB != 0 || req.BudgetMemMB != 0 {
					t.Errorf("memory %d / budget %d, want 0/0 with the rule off", req.Share.MemMB, req.BudgetMemMB)
				}
				// phase is lease-managed, so Share.Workers is 0 regardless of the
				// memory rule (Phase 4, heavy-command-lease); BudgetWorkers — what
				// the memory-off rule actually leaves untouched — must still be set.
				if req.BudgetWorkers == 0 {
					t.Errorf("budget workers %d, want the worker budget untouched", req.BudgetWorkers)
				}
			}
			if lim := snap.Limits(); !lim.MemOff || lim.DefaultShare.MemMB != 0 {
				t.Errorf("Limits = %+v, want MemOff and no default memory share", lim)
			}
		})
	}
}

// The command limit: the snapshot's value, 0 when off.
func TestRequestCmdTimeout(t *testing.T) {
	if req := poolcfg.Resolve(m16x48, nil, envOf(map[string]string{poolcfg.EnvCmdTimeout: "off"})).Request(poolcfg.KindDefault, nil); req.CmdTimeout != 0 {
		t.Errorf("CmdTimeout = %s with the rule off, want 0", req.CmdTimeout)
	}
	if req := poolcfg.Resolve(m16x48, map[string]string{poolcfg.KeyCmdTimeout: "45m0s"}, nil).Request(poolcfg.KindVerify, nil); req.CmdTimeout != 45*time.Minute {
		t.Errorf("CmdTimeout = %s, want the stored 45m", req.CmdTimeout)
	}
}

// Limits is the snapshot in runcore's shape.
// DefaultShare.Workers is 0 with lease.enabled defaulting to true (Phase 4,
// heavy-command-lease): the default kind is lease-managed, so TryAcquire and
// a ledger-less Adopt reserve no worker share for it either. MaxSessions is
// LeaseDefaultMaxSessions (6, phase-5-pressure-gate) with the lease on and
// nothing stored.
func TestLimits(t *testing.T) {
	got := poolcfg.Resolve(m16x48, nil, nil).Limits()
	want := runcore.Limits{MaxSessions: 6, Workers: 14, MemMB: 36864, DefaultShare: runcore.Share{Workers: 0, MemMB: 6144}}
	if got != want {
		t.Errorf("Limits = %+v, want %+v", got, want)
	}
	got = poolcfg.Resolve(m16x48, map[string]string{
		poolcfg.KeySessionsMax: "5", poolcfg.KeyPoolWorkers: "12", poolcfg.KeyPoolMemMB: "30000",
	}, nil).Limits()
	want = runcore.Limits{MaxSessions: 5, Workers: 12, MemMB: 30000, DefaultShare: runcore.Share{Workers: 0, MemMB: 6000}}
	if got != want {
		t.Errorf("stored Limits = %+v, want %+v", got, want)
	}
	// With lease.enabled stored false, the default share reserves in full
	// again — the pre-Phase-4 behaviour, restorable by the operator.
	got = poolcfg.Resolve(m16x48, map[string]string{poolcfg.KeyLeaseEnabled: "false"}, nil).Limits()
	want = runcore.Limits{MaxSessions: 4, Workers: 14, MemMB: 36864, DefaultShare: runcore.Share{Workers: 3, MemMB: 9216}}
	if got != want {
		t.Errorf("lease.enabled=false Limits = %+v, want %+v", got, want)
	}
}

// SC-24 at the unit level: across the env forms test-worker-budget accepts, the
// default request carries exactly the numbers runcore.ResolveSessionBudget
// resolves for the same env and machine — the budget every spawn had before
// grants existed.
func TestRequestMatchesLandedBudget(t *testing.T) {
	machines := []poolcfg.Machine{m16x48, m4x16, {NumCPU: 2, RAMMB: 8192}, {NumCPU: 16}}
	envs := []map[string]string{
		nil,
		{poolcfg.EnvMaxRuns: "2"},
		{poolcfg.EnvMaxRuns: "8"},
		{poolcfg.EnvTestWorkers: "8"},
		{poolcfg.EnvTestWorkers: "off"},
		{poolcfg.EnvSessionMem: "2048"},
		{poolcfg.EnvSessionMem: "off"},
		{poolcfg.EnvCmdTimeout: "10m"},
		{poolcfg.EnvCmdTimeout: "off"},
		{poolcfg.EnvMaxRuns: "3", poolcfg.EnvTestWorkers: "2", poolcfg.EnvSessionMem: "4096", poolcfg.EnvCmdTimeout: "1h"},
	}
	for _, m := range machines {
		for _, env := range envs {
			name := strconv.Itoa(m.NumCPU) + "cpu/" + strconv.Itoa(m.RAMMB) + "MB/" + fmtEnv(env)
			t.Run(name, func(t *testing.T) {
				snap := poolcfg.Resolve(m, nil, envOf(env))
				maxRuns := landedMaxRuns(env[poolcfg.EnvMaxRuns])
				landed := runcore.ResolveSessionBudget(envOf(env), m.NumCPU, maxRuns, m.RAMMB)
				req := snap.Request(poolcfg.KindDefault, nil)
				if req.BudgetWorkers != landed.Workers || req.BudgetMemMB != landed.MemMB || req.CmdTimeout != landed.Timeout {
					t.Errorf("request budget %d w / %d MB / %s, landed %d w / %d MB / %s",
						req.BudgetWorkers, req.BudgetMemMB, req.CmdTimeout, landed.Workers, landed.MemMB, landed.Timeout)
				}
				if lim := snap.Limits(); lim.MaxSessions != maxRuns {
					t.Errorf("MaxSessions = %d, want the landed %s reading %d", lim.MaxSessions, poolcfg.EnvMaxRuns, maxRuns)
				}
			})
		}
	}
}

func fmtEnv(env map[string]string) string {
	if len(env) == 0 {
		return "no-env"
	}
	out := ""
	for _, k := range []string{poolcfg.EnvMaxRuns, poolcfg.EnvTestWorkers, poolcfg.EnvSessionMem, poolcfg.EnvCmdTimeout} {
		if v, ok := env[k]; ok {
			out += k + "=" + v + ","
		}
	}
	return out
}

// comparableRequest is runcore.Request without its Cancel hook and with
// Requested by value, so two requests compare with ==.
type comparableRequest struct {
	Key, UUID, Kind string
	Share           runcore.Share
	CountsCap       bool
	BudgetWorkers   int
	BudgetMemMB     int
	CmdTimeout      time.Duration
	HasRequested    bool
	Requested       runcore.Share
	Source          string
}

func asComparable(r runcore.Request) comparableRequest {
	c := comparableRequest{Key: r.Key, UUID: r.UUID, Kind: r.Kind, Share: r.Share, CountsCap: r.CountsCap,
		BudgetWorkers: r.BudgetWorkers, BudgetMemMB: r.BudgetMemMB, CmdTimeout: r.CmdTimeout, Source: r.Source}
	if r.Requested != nil {
		c.HasRequested, c.Requested = true, *r.Requested
	}
	return c
}

func assertRequest(t *testing.T, got, want runcore.Request) {
	t.Helper()
	if got.Key != "" || got.UUID != "" || got.Cancel != nil {
		t.Errorf("Request filled the caller's fields: key %q uuid %q cancel set %v", got.Key, got.UUID, got.Cancel != nil)
	}
	if g, w := asComparable(got), asComparable(want); g != w {
		t.Errorf("Request =\n  %+v\nwant\n  %+v", g, w)
	}
}

// landedMaxRuns is sessions.max as poolcfg resolves it with nothing stored: a
// positive SWARMERY_MAX_RUNS wins, else LeaseDefaultMaxSessions — the
// phase-5-pressure-gate built-in default while lease.enabled is on (its
// zero-value default).
func landedMaxRuns(raw string) int {
	if n, err := strconv.Atoi(raw); err == nil && n > 0 {
		return n
	}
	return poolcfg.LeaseDefaultMaxSessions
}
