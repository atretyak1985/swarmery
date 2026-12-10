// Package poolcfg owns the session-pool settings: a closed key set, the
// resolver that answers "what value is in force right now, and where does it
// come from" (stored > daemon env > built-in default), bounds validation, the
// change log and the machine-computed recommended preset.
//
// The engines read the settings through the snapshot, never through this
// package's store: Snapshot.Limits is what the daemon's run pool
// (runcore.Slots.SetLimits) reads at every admission, and Snapshot.Request is
// the request builder each engine is handed. This package imports runcore for
// those two shapes only; runcore never imports it. The env variable names below
// mirror runcore's constants and the tests pin them against runcore.
package poolcfg

import (
	"errors"
	"fmt"
)

// The fixed keys.
const (
	KeySessionsMax        = "sessions.max"
	KeyPoolWorkers        = "pool.workers"
	KeyPoolMemMB          = "pool.mem_mb"
	KeyCmdTimeout         = "cmd.timeout"
	KeyOverrideMaxWorkers = "override.max_workers"
	KeyOverrideMaxMemMB   = "override.max_mem_mb"
	// KeyLeaseEnabled (Phase 4, heavy-command-lease): while true (the default),
	// the default/phase/verify kinds reserve 0 workers AT ADMISSION — the
	// heavy-command lease hands them out while a command actually runs instead.
	// The TDD kind is unaffected: it keeps its one reserved worker, because it is
	// built to run alone, not to share.
	KeyLeaseEnabled = "lease.enabled"
	// Pressure gate keys (Phase 5, pressure-gate): the admission-time "is
	// there room right now?" check beside the fixed session/worker/memory
	// limits above. KeyPressureEnabled on by default; KeyPressureLoadFactor
	// and KeyPressureMinFreeMB size it.
	KeyPressureEnabled    = "pressure.enabled"
	KeyPressureLoadFactor = "pressure.load_factor"
	KeyPressureMinFreeMB  = "pressure.min_free_mb"
)

// Kinds are the session kinds that carry a share profile. "default" is the
// share every other kind inherits when it has no stored value of its own.
const (
	KindDefault      = "default"
	KindPhase        = "phase"
	KindOrchestrator = "orchestrator"
	KindVerify       = "verify"
	KindPlanning     = "planning"
	// KindTDD is the deterministic test-first check (internal/tddcheck): not a
	// Claude session at all, but a project's own test suites run twice in a temp
	// worktree. It carries a profile for the same reason the engines do — the runs
	// are real work on the machine and must be admitted, not merely started — and
	// it is the one kind whose worker share does NOT inherit the default
	// (kindWorkerDefaults): the check's value is that it runs one suite at a time.
	KindTDD = "tdd"
)

// Kinds lists the profile kinds in display order, default first.
var Kinds = []string{KindDefault, KindPhase, KindOrchestrator, KindVerify, KindPlanning, KindTDD}

// kindWorkerDefaults overrides the share a kind INHERITS from the default
// profile when it stores nothing of its own.
//
// It exists for exactly one kind so far. Every other kind's share is a guess at
// how much of the machine one session of that sort deserves, and inheriting the
// default is a reasonable guess. The TDD check is not a guess: it runs a
// project's whole suite, twice, and the single worker is the point — two suites
// at once on one machine is how a green suite goes red for reasons that have
// nothing to do with the phase being checked.
var kindWorkerDefaults = map[string]int{KindTDD: 1}

// ProfileWorkersKey is "profile.<kind>.workers".
func ProfileWorkersKey(kind string) string { return "profile." + kind + ".workers" }

// ProfileMemKey is "profile.<kind>.mem_mb".
func ProfileMemKey(kind string) string { return "profile." + kind + ".mem_mb" }

// The daemon env variables a key falls back to. Meaning unchanged from
// runcore (slots.go MaxRunsEnv, testbudget.go TestBudgetEnv / SessionMemEnv /
// CmdTimeoutEnv); the two POOL variables are new and optional.
const (
	EnvMaxRuns      = "SWARMERY_MAX_RUNS"
	EnvTestWorkers  = "SWARMERY_TEST_WORKERS"
	EnvSessionMem   = "SWARMERY_SESSION_MEM_MB"
	EnvCmdTimeout   = "SWARMERY_CMD_TIMEOUT"
	EnvPoolWorkers  = "SWARMERY_POOL_WORKERS"
	EnvPoolMemMB    = "SWARMERY_POOL_MEM_MB"
	EnvLeaseEnabled = "SWARMERY_LEASE_ENABLED"

	EnvPressureEnabled    = "SWARMERY_PRESSURE_ENABLED"
	EnvPressureLoadFactor = "SWARMERY_PRESSURE_LOAD_FACTOR"
	EnvPressureMinFreeMB  = "SWARMERY_PRESSURE_MIN_FREE_MB"
)

// Origins of a write, as the change log records them.
const (
	OriginAPI    = "api"
	OriginPreset = "preset"
)

// Value sources, as Snapshot.Values reports them.
const (
	SourceStored  = "stored"
	SourceEnv     = "env"
	SourceDefault = "default"
)

// Units, as Snapshot.Values and BoundsError report them.
const (
	UnitSessions = "sessions"
	UnitWorkers  = "workers"
	UnitMB       = "MB"
	UnitDuration = "duration"
	UnitBool     = "bool"
	UnitFactor   = "factor"
)

// valueKind is how a key's raw text is parsed.
type valueKind int

const (
	kindCount    valueKind = iota // non-negative integer
	kindDuration                  // Go duration
	kindBool                      // true | false
	kindFloat                     // non-negative float (pressure.load_factor)
)

// keySpec is everything the package knows about one key.
type keySpec struct {
	Key    string
	EnvVar string // "" = no env form
	Unit   string
	kind   valueKind
	offOK  bool // "off" switches the rule off
}

// specs is the closed key set, in display order.
var specs = buildSpecs()

func buildSpecs() []keySpec {
	out := []keySpec{
		{Key: KeySessionsMax, EnvVar: EnvMaxRuns, Unit: UnitSessions},
		{Key: KeyPoolWorkers, EnvVar: EnvPoolWorkers, Unit: UnitWorkers},
		{Key: KeyPoolMemMB, EnvVar: EnvPoolMemMB, Unit: UnitMB},
		{Key: KeyCmdTimeout, EnvVar: EnvCmdTimeout, Unit: UnitDuration, kind: kindDuration, offOK: true},
		{Key: KeyOverrideMaxWorkers, Unit: UnitWorkers},
		{Key: KeyOverrideMaxMemMB, Unit: UnitMB},
		{Key: KeyLeaseEnabled, EnvVar: EnvLeaseEnabled, Unit: UnitBool, kind: kindBool},
		{Key: KeyPressureEnabled, EnvVar: EnvPressureEnabled, Unit: UnitBool, kind: kindBool},
		{Key: KeyPressureLoadFactor, EnvVar: EnvPressureLoadFactor, Unit: UnitFactor, kind: kindFloat},
		{Key: KeyPressureMinFreeMB, EnvVar: EnvPressureMinFreeMB, Unit: UnitMB},
	}
	for _, k := range Kinds {
		w := keySpec{Key: ProfileWorkersKey(k), Unit: UnitWorkers}
		m := keySpec{Key: ProfileMemKey(k), Unit: UnitMB}
		if k == KindDefault {
			w.EnvVar, w.offOK = EnvTestWorkers, true
			m.EnvVar, m.offOK = EnvSessionMem, true
		}
		out = append(out, w, m)
	}
	return out
}

var specIndex = func() map[string]keySpec {
	m := make(map[string]keySpec, len(specs))
	for _, s := range specs {
		m[s.Key] = s
	}
	return m
}()

// Keys returns the closed key set in display order.
func Keys() []string {
	out := make([]string, len(specs))
	for i, s := range specs {
		out[i] = s.Key
	}
	return out
}

// EnvVar returns the daemon env variable a key falls back to ("" for none).
func EnvVar(key string) (string, error) {
	s, ok := specIndex[key]
	if !ok {
		return "", &UnknownKeyError{Key: key}
	}
	return s.EnvVar, nil
}

func lookupSpec(key string) (keySpec, error) {
	s, ok := specIndex[key]
	if !ok {
		return keySpec{}, &UnknownKeyError{Key: key}
	}
	return s, nil
}

// ErrUnknownKey is matched by errors.Is on an UnknownKeyError.
var ErrUnknownKey = errors.New("unknown resource setting")

// UnknownKeyError is a key outside the closed set.
type UnknownKeyError struct{ Key string }

func (e *UnknownKeyError) Error() string { return fmt.Sprintf("%s: %q", ErrUnknownKey, e.Key) }

// Is makes errors.Is(err, ErrUnknownKey) true.
func (e *UnknownKeyError) Is(target error) bool { return target == ErrUnknownKey }
