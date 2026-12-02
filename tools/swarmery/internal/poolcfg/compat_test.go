package poolcfg_test

import (
	"database/sql"
	"strconv"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// TestEnvNamesMatchRuncore pins poolcfg's copies of the env names and defaults
// to runcore's (poolcfg must not import runcore, so they are duplicated).
func TestEnvNamesMatchRuncore(t *testing.T) {
	pairs := [][2]string{
		{poolcfg.EnvMaxRuns, runcore.MaxRunsEnv},
		{poolcfg.EnvTestWorkers, runcore.TestBudgetEnv},
		{poolcfg.EnvSessionMem, runcore.SessionMemEnv},
		{poolcfg.EnvCmdTimeout, runcore.CmdTimeoutEnv},
	}
	for _, p := range pairs {
		if p[0] != p[1] {
			t.Errorf("poolcfg env %q != runcore %q", p[0], p[1])
		}
	}
	if poolcfg.DefaultMaxSessions != runcore.DefaultMaxRuns || poolcfg.DefaultCmdTimeout != runcore.DefaultCmdTimeout {
		t.Error("poolcfg defaults drifted from runcore")
	}
}

// TestCompatibilityGrid: with nothing stored and no pool env, every kind's
// share equals the landed test-worker-budget functions — workers for 1..128
// CPUs × 1..16 runs, memory for 4/16/48/128 GB × 1..16 runs — and the
// command timeout equals runcore.CmdTimeout. Also through a real Resolver.
func TestCompatibilityGrid(t *testing.T) {
	db, err := store.Open(t.TempDir() + "/compat.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rams := []int{4 << 10, 16 << 10, 48 << 10, 128 << 10}
	for runs := 1; runs <= 16; runs++ {
		env := map[string]string{poolcfg.EnvMaxRuns: strconv.Itoa(runs)}
		getenv := func(k string) string { return env[k] }
		for cpus := 1; cpus <= 128; cpus++ {
			ram := rams[cpus%len(rams)]
			r, err := poolcfg.New(db, poolcfg.Machine{NumCPU: cpus, RAMMB: ram}, getenv)
			if err != nil {
				t.Fatal(err)
			}
			s := r.Effective()
			wantW, _ := runcore.TestWorkerBudget(cpus, runs, "")
			for _, k := range poolcfg.Kinds {
				if got := s.Share(k).Workers; got != wantW {
					t.Fatalf("cpus=%d runs=%d kind=%s workers %d, runcore %d", cpus, runs, k, got, wantW)
				}
			}
			if s.PoolWorkers < wantW*runs || s.MaxSessions != runs {
				t.Fatalf("cpus=%d runs=%d pool %d cannot admit %d × %d", cpus, runs, s.PoolWorkers, runs, wantW)
			}
		}
		for _, ram := range rams {
			s := poolcfgSnapshot(t, db, poolcfg.Machine{NumCPU: 16, RAMMB: ram}, getenv)
			wantM, off := runcore.SessionMemBudgetMB(ram, runs, "")
			for _, k := range poolcfg.Kinds {
				if got := s.Share(k).MemMB; got != wantM || s.MemOff != off {
					t.Fatalf("ram=%d runs=%d kind=%s mem %d off=%v, runcore %d off=%v", ram, runs, k, got, s.MemOff, wantM, off)
				}
			}
		}
	}
	// The explicit env forms keep runcore's meaning too.
	for _, raw := range []string{"", "7", "off", "junk", "-2"} {
		env := map[string]string{poolcfg.EnvTestWorkers: raw, poolcfg.EnvSessionMem: raw}
		s := poolcfgSnapshot(t, db, poolcfg.Machine{NumCPU: 16, RAMMB: 48 << 10}, func(k string) string { return env[k] })
		w, wOff := runcore.TestWorkerBudget(16, 4, raw)
		mb, mOff := runcore.SessionMemBudgetMB(48<<10, 4, raw)
		if s.Share(poolcfg.KindDefault) != (poolcfg.Profile{Workers: w, MemMB: mb}) || s.WorkersOff != wOff || s.MemOff != mOff {
			t.Errorf("raw %q: %+v off=%v/%v, runcore %d/%d off=%v/%v", raw, s.Share(poolcfg.KindDefault), s.WorkersOff, s.MemOff, w, mb, wOff, mOff)
		}
	}
	for _, raw := range []string{"", "10s", "2h", "off", "junk", "0s", "-1m"} {
		s := poolcfgSnapshot(t, db, poolcfg.Machine{NumCPU: 16, RAMMB: 48 << 10}, func(k string) string {
			if k == poolcfg.EnvCmdTimeout {
				return raw
			}
			return ""
		})
		d, off := runcore.CmdTimeout(raw)
		if (s.CmdTimeoutOff != off) || (!off && s.CmdTimeout != d) {
			t.Errorf("cmd timeout %q: %s off=%v, runcore %s off=%v", raw, s.CmdTimeout, s.CmdTimeoutOff, d, off)
		}
	}
	// Unknown RAM: runcore's memory rule is off, and so is the snapshot's.
	_, off := runcore.SessionMemBudgetMB(0, 4, "")
	if s := poolcfgSnapshot(t, db, poolcfg.Machine{NumCPU: 16}, func(string) string { return "" }); s.MemOff != off {
		t.Errorf("unknown RAM: MemOff %v, runcore off %v", s.MemOff, off)
	}
}

// poolcfgSnapshot resolves m under getenv with nothing stored in db.
func poolcfgSnapshot(t *testing.T, db *sql.DB, m poolcfg.Machine, getenv func(string) string) poolcfg.Snapshot {
	t.Helper()
	r, err := poolcfg.New(db, m, getenv)
	if err != nil {
		t.Fatal(err)
	}
	return r.Effective()
}
