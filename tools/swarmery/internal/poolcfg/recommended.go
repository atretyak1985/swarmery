package poolcfg

import "strconv"

// lightKindMemMB is the memory share of the kinds that run no tests
// (orchestrator, planning): roundUp256(ceil(p95 × 1.25)) when the probe measured
// n ≥ 30 samples, else this fallback. The Phase 1 probe (plan
// evidence/profiles.md, 2026-12-02) recorded n = 0 for both kinds, so the
// fallback is what ships.
const lightKindMemMB = 1024

// lightKindWorkers is the worker share light kinds reserve (A-4, A-5: still
// enforced at one worker by the engines).
const lightKindWorkers = 0

// tddKindWorkers is the worker share the deterministic TDD check reserves — one,
// matching kindWorkerDefaults, so applying the preset never contradicts the
// built-in default the resolver already gives this kind.
const tddKindWorkers = 1

// leaseSessionMemMB is the memory, in MB, the lease-enabled preset divides a
// machine's pool by to size sessions.max — the design's working figure for
// what one default/phase/verify session actually needs once the lease (not
// the pool) hands out its workers.
const leaseSessionMemMB = 4096

// Bounds of the lease-enabled sessions.max formula (phase-5-pressure-gate):
// a machine too small to run leaseSessionMinSessions comfortably still gets
// that many, and the preset never recommends more than
// leaseSessionMaxSessions regardless of how much RAM a machine reports.
const (
	leaseSessionMinSessions = 2
	leaseSessionMaxSessions = 10
)

// Recommend is the preset for machine m given the snapshot in force, following
// evidence/profiles.md "## Preset formulas" with cap = snap.EnvMaxSessions
// (SWARMERY_MAX_RUNS, else 4 — a stored sessions.max is ignored, because the
// preset itself stores its own session count and re-applying it must not
// drift):
//
//	pool.workers = max(1, NumCPU − 2); pool.mem_mb = floor(RAMMB × 0.75)
//	orchestrator, planning: 0 workers, lightKindMemMB
//	phase, default: max(1, floor((pool.workers − orch.workers) / cap)) workers,
//	                max(256, floor((pool.mem_mb − orch.mem_mb) / cap)) MB
//	verify: the equal share, max(1, floor(pool / cap))
//	sessions.max = cap + 1
//
// Every value is clamped into its key's bounds. The two pool keys are pinned
// too: with sessions.max raised to cap + 1 and no stored pool, the A-3
// compatibility floor (share × sessions.max) would lift the pool above the
// formula — 15 workers / 44800 MB instead of 14 / 36864 on 16 CPUs / 48 GB.
// With RAM unknown the memory keys are left out: there is no formula to apply.
//
// With snap.LeaseEnabled AND RAM known (phase-5-pressure-gate), sessions.max
// instead scales off the machine's memory pool rather than a fixed cap:
// clamp(floor(baseMemMB / leaseSessionMemMB), leaseSessionMinSessions,
// leaseSessionMaxSessions) — 48 GB → 36864 / 4096 = 9. This is safe to raise
// because admission now also checks the pressure gate (runcore.NewPressureGate)
// before it checks any of these fixed shares. The memory profile keys become
// an equal split of the pool across that many sessions — no "light kind"
// carve-out to subtract first, since with the lease sizing sessions this low
// there usually is no slack to carve out of. The worker-share formulas are
// unchanged: the heavy kinds' reserved worker count already collapses to 0 at
// admission while the lease is on (Snapshot.reservedWorkers), so the stored
// profile value only matters as the number the lease itself hands out while a
// command runs. With RAM unknown, or the lease off, the formula above
// (cap + 1, pool-minus-light-kind memory shares) is unchanged.
func Recommend(m Machine, snap Snapshot) map[string]string {
	out := map[string]string{}
	put := func(key string, n int) {
		lo, hi := countBounds(key, m)
		out[key] = strconv.Itoa(min(max(n, lo), hi))
	}

	leaseSessions := snap.LeaseEnabled && m.ramKnown()
	var sessions int
	if leaseSessions {
		sessions = min(max(m.baseMemMB()/leaseSessionMemMB, leaseSessionMinSessions), leaseSessionMaxSessions)
		put(KeySessionsMax, sessions)
	} else {
		sessions = snap.EnvMaxSessions
		if sessions <= 0 {
			sessions = snap.MaxSessions
		}
		sessions = max(1, sessions)
		put(KeySessionsMax, sessions+1)
	}

	poolW := m.baseWorkers()
	put(KeyPoolWorkers, poolW)
	heavyW := max(1, (poolW-lightKindWorkers)/sessions)
	put(ProfileWorkersKey(KindDefault), heavyW)
	put(ProfileWorkersKey(KindPhase), heavyW)
	put(ProfileWorkersKey(KindVerify), max(1, poolW/sessions))
	put(ProfileWorkersKey(KindOrchestrator), lightKindWorkers)
	put(ProfileWorkersKey(KindPlanning), lightKindWorkers)
	// The TDD check keeps its one worker under the preset too: the preset divides
	// the machine between CONCURRENT sessions, and this kind's whole contract is
	// that its suite runs alone (kindWorkerDefaults).
	put(ProfileWorkersKey(KindTDD), tddKindWorkers)

	if m.ramKnown() {
		poolM := m.baseMemMB()
		put(KeyPoolMemMB, poolM)
		if leaseSessions {
			equalM := max(1, poolM/sessions)
			put(ProfileMemKey(KindDefault), equalM)
			put(ProfileMemKey(KindPhase), equalM)
			put(ProfileMemKey(KindVerify), equalM)
			put(ProfileMemKey(KindOrchestrator), equalM)
			put(ProfileMemKey(KindPlanning), equalM)
			put(ProfileMemKey(KindTDD), equalM)
		} else {
			heavyM := max(minShareMemMB, (poolM-lightKindMemMB)/sessions)
			put(ProfileMemKey(KindDefault), heavyM)
			put(ProfileMemKey(KindPhase), heavyM)
			put(ProfileMemKey(KindVerify), max(1, poolM/sessions))
			put(ProfileMemKey(KindOrchestrator), lightKindMemMB)
			put(ProfileMemKey(KindPlanning), lightKindMemMB)
			// Memory, unlike workers, is the equal share: a project's test suite
			// is as memory-hungry as anything else the pool admits.
			put(ProfileMemKey(KindTDD), max(1, poolM/sessions))
		}
	}
	return out
}

// Recommended is Recommend for the resolver's machine and current snapshot.
func (r *Resolver) Recommended() map[string]string {
	return Recommend(r.m, r.Effective())
}
