// Package poolcfg is the settings store of the shared resource pool: a closed
// set of keys, the value in force for each (stored > env > default), bounds
// validation, a change log and a machine-computed recommended preset.
//
// The daemon's run pool reads its limits from Snapshot.Limits and every
// engine's admission from Snapshot.Request; with no row stored the resolved
// values are exactly what runcore's session budget computes (the compatibility
// floor, README A-3).
//
// The package imports runcore for the pool's types (Limits, Share, Request) and
// no engine; runcore must never import it back. The env names below mirror
// runcore's constants and a test pins them together.
package poolcfg

import (
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// Session kinds with a share profile — runcore's names, the ones the engines
// admit under.
const (
	KindDefault      = runcore.KindDefault
	KindPhase        = runcore.KindPhase
	KindOrchestrator = runcore.KindOrchestrator
	KindVerify       = runcore.KindVerify
	KindPlanning     = runcore.KindPlanning
)

// Kinds lists every kind in display order; KindDefault first.
var Kinds = []string{KindDefault, KindPhase, KindOrchestrator, KindVerify, KindPlanning}

// The scalar keys.
const (
	KeySessionsMax        = "sessions.max"
	KeyPoolWorkers        = "pool.workers"
	KeyPoolMemMB          = "pool.mem_mb"
	KeyCmdTimeout         = "cmd.timeout"
	KeyOverrideMaxWorkers = "override.max_workers"
	KeyOverrideMaxMemMB   = "override.max_mem_mb"
)

// ProfileWorkersKey is "profile.<kind>.workers".
func ProfileWorkersKey(kind string) string { return "profile." + kind + ".workers" }

// ProfileMemKey is "profile.<kind>.mem_mb".
func ProfileMemKey(kind string) string { return "profile." + kind + ".mem_mb" }

// Env variables, with the meaning runcore gives them (runcore.MaxRunsEnv,
// TestBudgetEnv, SessionMemEnv, CmdTimeoutEnv); the pool ones are new.
const (
	EnvMaxRuns     = "SWARMERY_MAX_RUNS"
	EnvTestWorkers = "SWARMERY_TEST_WORKERS"
	EnvSessionMem  = "SWARMERY_SESSION_MEM_MB"
	EnvCmdTimeout  = "SWARMERY_CMD_TIMEOUT"
	EnvPoolWorkers = "SWARMERY_POOL_WORKERS"
	EnvPoolMem     = "SWARMERY_POOL_MEM_MB"
)

// Built-in defaults.
const (
	// DefaultMaxSessions mirrors runcore.DefaultMaxRuns.
	DefaultMaxSessions = 4
	// DefaultCmdTimeout mirrors runcore.DefaultCmdTimeout.
	DefaultCmdTimeout = 30 * time.Minute
	// ReservedCPUs stay out of the worker pool (runcore's reservedCPUs).
	ReservedCPUs = 2
	// poolMemNum/poolMemDen: the memory pool is floor(RAM × 3/4), the same
	// fraction runcore.SessionMemBudgetMB divides.
	poolMemNum = 3
	poolMemDen = 4
)

// Units, as a Value and a BoundsError carry them.
const (
	UnitSessions = "sessions"
	UnitWorkers  = "workers"
	UnitMB       = "MB"
	UnitDuration = "duration"
)

// Origins of a change.
const (
	OriginAPI    = "api"
	OriginPreset = "preset"
)

// Sources of an effective value.
const (
	SourceStored  = "stored"
	SourceEnv     = "env"
	SourceDefault = "default"
)

type valueType int

const (
	typeCount valueType = iota
	typeDuration
)

// keySpec is one key of the closed set: its env form, unit, type, whether
// "off" is a value, and its bounds on a given machine.
type keySpec struct {
	key    string
	envVar string
	unit   string
	typ    valueType
	offOK  bool
	bounds func(Machine) (lo, hi int64)
}

func cpuBounds(lo int64) func(Machine) (int64, int64) {
	return func(m Machine) (int64, int64) { return lo, int64(max(1, m.NumCPU)) }
}

func memBounds(lo int64) func(Machine) (int64, int64) {
	return func(m Machine) (int64, int64) { return lo, m.memCeilingMB() }
}

func fixedBounds(lo, hi int64) func(Machine) (int64, int64) {
	return func(Machine) (int64, int64) { return lo, hi }
}

// specs is the closed key set, in display order.
var specs = buildSpecs()

var specByKey = func() map[string]keySpec {
	out := make(map[string]keySpec, len(specs))
	for _, s := range specs {
		out[s.key] = s
	}
	return out
}()

func buildSpecs() []keySpec {
	out := []keySpec{
		{key: KeySessionsMax, envVar: EnvMaxRuns, unit: UnitSessions, typ: typeCount, bounds: fixedBounds(1, 64)},
		{key: KeyPoolWorkers, envVar: EnvPoolWorkers, unit: UnitWorkers, typ: typeCount, bounds: cpuBounds(1)},
		{key: KeyPoolMemMB, envVar: EnvPoolMem, unit: UnitMB, typ: typeCount, bounds: memBounds(512)},
		{key: KeyCmdTimeout, envVar: EnvCmdTimeout, unit: UnitDuration, typ: typeDuration, offOK: true,
			bounds: fixedBounds(int64(time.Minute), int64(24*time.Hour))},
		{key: KeyOverrideMaxWorkers, unit: UnitWorkers, typ: typeCount, bounds: cpuBounds(1)},
		{key: KeyOverrideMaxMemMB, unit: UnitMB, typ: typeCount, bounds: memBounds(512)},
	}
	for _, k := range Kinds {
		w := keySpec{key: ProfileWorkersKey(k), unit: UnitWorkers, typ: typeCount, bounds: cpuBounds(1)}
		m := keySpec{key: ProfileMemKey(k), unit: UnitMB, typ: typeCount, bounds: memBounds(256)}
		switch k {
		case KindDefault:
			w.envVar, w.offOK = EnvTestWorkers, true
			m.envVar, m.offOK = EnvSessionMem, true
		case KindOrchestrator, KindPlanning:
			// Kinds that do not run tests may reserve no worker at all.
			w.bounds = cpuBounds(0)
		}
		out = append(out, w, m)
	}
	return out
}

// Keys returns every key of the closed set, in display order.
func Keys() []string {
	out := make([]string, len(specs))
	for i, s := range specs {
		out[i] = s.key
	}
	return out
}

// Known reports whether key is in the closed set.
func Known(key string) bool {
	_, ok := specByKey[key]
	return ok
}

// EnvVar is key's env variable, "" when the key has no env form.
func EnvVar(key string) string { return specByKey[key].envVar }
