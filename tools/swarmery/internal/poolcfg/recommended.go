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

// Recommend is the preset for machine m given the snapshot in force, following
// evidence/profiles.md "## Preset formulas" with cap = snap.EnvMaxSessions
// (SWARMERY_MAX_RUNS, else 4 — a stored sessions.max is ignored, because the
// preset itself stores cap + 1 and re-applying it must not drift):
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
func Recommend(m Machine, snap Snapshot) map[string]string {
	sessions := snap.EnvMaxSessions
	if sessions <= 0 {
		sessions = snap.MaxSessions
	}
	sessions = max(1, sessions)
	out := map[string]string{}
	put := func(key string, n int) {
		lo, hi := countBounds(key, m)
		out[key] = strconv.Itoa(min(max(n, lo), hi))
	}

	put(KeySessionsMax, sessions+1)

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
		heavyM := max(minShareMemMB, (poolM-lightKindMemMB)/sessions)
		put(ProfileMemKey(KindDefault), heavyM)
		put(ProfileMemKey(KindPhase), heavyM)
		put(ProfileMemKey(KindVerify), max(1, poolM/sessions))
		put(ProfileMemKey(KindOrchestrator), lightKindMemMB)
		put(ProfileMemKey(KindPlanning), lightKindMemMB)
		// Memory, unlike workers, is the equal share: a project's test suite is as
		// memory-hungry as anything else the pool admits.
		put(ProfileMemKey(KindTDD), max(1, poolM/sessions))
	}
	return out
}

// Recommended is Recommend for the resolver's machine and current snapshot.
func (r *Resolver) Recommended() map[string]string {
	return Recommend(r.m, r.Effective())
}
