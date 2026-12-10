package poolcfg_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// Shared fixtures.
var (
	m16x48 = poolcfg.Machine{NumCPU: 16, RAMMB: 49152}
	m4x16  = poolcfg.Machine{NumCPU: 4, RAMMB: 16384}
)

func envOf(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/poolcfg.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func newResolver(t *testing.T, db *sql.DB, m poolcfg.Machine, env map[string]string) *poolcfg.Resolver {
	t.Helper()
	r, err := poolcfg.New(db, m, envOf(env))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestKeysClosedSet(t *testing.T) {
	want := []string{
		"sessions.max", "pool.workers", "pool.mem_mb", "cmd.timeout",
		"override.max_workers", "override.max_mem_mb", "lease.enabled",
		"pressure.enabled", "pressure.load_factor", "pressure.min_free_mb",
		"profile.default.workers", "profile.default.mem_mb",
		"profile.phase.workers", "profile.phase.mem_mb",
		"profile.orchestrator.workers", "profile.orchestrator.mem_mb",
		"profile.verify.workers", "profile.verify.mem_mb",
		"profile.planning.workers", "profile.planning.mem_mb",
		"profile.tdd.workers", "profile.tdd.mem_mb",
	}
	got := poolcfg.Keys()
	if len(got) != len(want) {
		t.Fatalf("Keys() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Keys()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestEnvMap(t *testing.T) {
	want := map[string]string{
		"sessions.max":            "SWARMERY_MAX_RUNS",
		"profile.default.workers": "SWARMERY_TEST_WORKERS",
		"profile.default.mem_mb":  "SWARMERY_SESSION_MEM_MB",
		"cmd.timeout":             "SWARMERY_CMD_TIMEOUT",
		"pool.workers":            "SWARMERY_POOL_WORKERS",
		"pool.mem_mb":             "SWARMERY_POOL_MEM_MB",
		"lease.enabled":           "SWARMERY_LEASE_ENABLED",
		"pressure.enabled":        "SWARMERY_PRESSURE_ENABLED",
		"pressure.load_factor":    "SWARMERY_PRESSURE_LOAD_FACTOR",
		"pressure.min_free_mb":    "SWARMERY_PRESSURE_MIN_FREE_MB",
	}
	for _, k := range poolcfg.Keys() {
		got, err := poolcfg.EnvVar(k)
		if err != nil {
			t.Fatal(err)
		}
		if got != want[k] {
			t.Errorf("EnvVar(%s) = %q, want %q", k, got, want[k])
		}
	}
	if _, err := poolcfg.EnvVar("pool.cores"); !errors.Is(err, poolcfg.ErrUnknownKey) {
		t.Errorf("EnvVar(unknown) err = %v, want ErrUnknownKey", err)
	}
}

// TestEnvNamesMatchRuncore pins the mirrored names and defaults against the
// landed test-worker-budget constants: meaning unchanged.
func TestEnvNamesMatchRuncore(t *testing.T) {
	pairs := [][2]string{
		{poolcfg.EnvMaxRuns, runcore.MaxRunsEnv},
		{poolcfg.EnvTestWorkers, runcore.TestBudgetEnv},
		{poolcfg.EnvSessionMem, runcore.SessionMemEnv},
		{poolcfg.EnvCmdTimeout, runcore.CmdTimeoutEnv},
	}
	for _, p := range pairs {
		if p[0] != p[1] {
			t.Errorf("env name %q != runcore %q", p[0], p[1])
		}
	}
	if poolcfg.DefaultMaxSessions != runcore.DefaultMaxRuns {
		t.Errorf("DefaultMaxSessions = %d, runcore.DefaultMaxRuns = %d", poolcfg.DefaultMaxSessions, runcore.DefaultMaxRuns)
	}
	if poolcfg.DefaultCmdTimeout != runcore.DefaultCmdTimeout {
		t.Errorf("DefaultCmdTimeout = %s, runcore = %s", poolcfg.DefaultCmdTimeout, runcore.DefaultCmdTimeout)
	}
}

func TestUnknownKeyError(t *testing.T) {
	err := error(&poolcfg.UnknownKeyError{Key: "x"})
	if !errors.Is(err, poolcfg.ErrUnknownKey) || err.Error() == "" {
		t.Errorf("UnknownKeyError: Is=%v msg=%q", errors.Is(err, poolcfg.ErrUnknownKey), err.Error())
	}
}

func TestDetectMachine(t *testing.T) {
	m := poolcfg.DetectMachine(func() (int, error) { return 8192, nil })
	if m.NumCPU < 1 || m.RAMMB != 8192 {
		t.Errorf("DetectMachine = %+v", m)
	}
	if m := poolcfg.DetectMachine(func() (int, error) { return 0, errors.New("no sysctl") }); m.RAMMB != 0 {
		t.Errorf("RAM read failure: RAMMB = %d, want 0 (unknown)", m.RAMMB)
	}
	if m := poolcfg.DetectMachine(nil); m.RAMMB != 0 {
		t.Errorf("nil reader: RAMMB = %d, want 0", m.RAMMB)
	}
	if m := poolcfg.DetectMachine(runcore.TotalRAMMB); m.NumCPU < 1 {
		t.Errorf("DetectMachine(runcore.TotalRAMMB) = %+v", m)
	}
}
