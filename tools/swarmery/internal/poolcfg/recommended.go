package poolcfg

import "strconv"

// Light kinds (orchestrator, planning) run no tests: they reserve no worker and
// a small memory share. LightKindMemMB is Phase 1's fallback (unmeasured: no
// sample of either kind was available); revise it when evidence exists.
const (
	LightKindWorkers = 0
	LightKindMemMB   = 1024
	// minProfileMemMB is the floor of a computed memory share — the lower bound
	// validate.go puts on every profile.*.mem_mb.
	minProfileMemMB = 256
	maxSessionsCap  = 64
)

// Recommended is the preset for m when sessionCap heavy sessions should fit
// beside one light one (plan evidence/profiles.md "Preset formulas"):
//
//	pool.workers  = max(1, NumCPU − 2)          pool.mem_mb = floor(RAM × 0.75)
//	light kinds   = 0 workers, LightKindMemMB   (orchestrator, planning)
//	phase/default = max(1, floor((pool.workers − light.workers) / cap)),
//	                max(256, floor((pool.mem_mb − light.mem_mb) / cap))
//	verify        = the equal share: max(1, floor(pool.workers / cap)),
//	                max(256, floor(pool.mem_mb / cap))
//	sessions.max  = cap + 1 (at most 64)
//
// sessionCap is the cap from the env or the default, never a stored one, so a
// preset applied twice is a no-op instead of growing the cap each time. The
// pool sizes are part of the preset: left to the compatibility floor, a stored
// default share × the raised cap would lift the pool past the machine again.
// With total RAM unknown the memory keys are left out (the memory rule stays
// as the env or the default has it). Every value passes Validate on m.
func Recommended(m Machine, sessionCap int) map[string]string {
	if sessionCap <= 0 {
		sessionCap = DefaultMaxSessions
	}
	poolW := m.baseWorkers()
	heavyW := max(1, (poolW-LightKindWorkers)/sessionCap)
	verifyW := max(1, poolW/sessionCap)

	out := map[string]string{
		KeySessionsMax: strconv.Itoa(min(maxSessionsCap, sessionCap+1)),
		KeyPoolWorkers: strconv.Itoa(poolW),
	}
	for _, k := range Kinds {
		w := heavyW
		switch k {
		case KindOrchestrator, KindPlanning:
			w = LightKindWorkers
		case KindVerify:
			w = verifyW
		}
		out[ProfileWorkersKey(k)] = strconv.Itoa(w)
	}

	poolM := m.baseMemMB()
	if poolM <= 0 {
		return out
	}
	lightM := max(minProfileMemMB, min(LightKindMemMB, poolM))
	heavyM := max(minProfileMemMB, (poolM-lightM)/sessionCap)
	verifyM := max(minProfileMemMB, poolM/sessionCap)
	out[KeyPoolMemMB] = strconv.Itoa(poolM)
	for _, k := range Kinds {
		mb := heavyM
		switch k {
		case KindOrchestrator, KindPlanning:
			mb = lightM
		case KindVerify:
			mb = verifyM
		}
		out[ProfileMemKey(k)] = strconv.Itoa(mb)
	}
	return out
}
