package poolcfg_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// precedenceCase is one key's stored value, env raw value and the effective
// text each one resolves to on m16x48.
type precedenceCase struct {
	stored, storedEff string
	env, envEff       string // env "" = the key has no env form
}

var precedence = map[string]precedenceCase{
	"sessions.max":                 {"6", "6", "3", "3"},
	"pool.workers":                 {"10", "10", "12", "12"},
	"pool.mem_mb":                  {"20000", "20000", "30000", "30000"},
	"cmd.timeout":                  {"45m0s", "45m0s", "1h", "1h0m0s"},
	"override.max_workers":         {"5", "5", "", ""},
	"override.max_mem_mb":          {"4096", "4096", "", ""},
	"lease.enabled":                {"false", "false", "false", "false"},
	"profile.default.workers":      {"2", "2", "5", "5"},
	"profile.default.mem_mb":       {"4096", "4096", "8192", "8192"},
	"profile.phase.workers":        {"2", "2", "", ""},
	"profile.phase.mem_mb":         {"2048", "2048", "", ""},
	"profile.orchestrator.workers": {"0", "0", "", ""},
	"profile.orchestrator.mem_mb":  {"1024", "1024", "", ""},
	"profile.verify.workers":       {"1", "1", "", ""},
	"profile.verify.mem_mb":        {"3072", "3072", "", ""},
	"profile.planning.workers":     {"0", "0", "", ""},
	"profile.planning.mem_mb":      {"512", "512", "", ""},
	"profile.tdd.workers":          {"2", "2", "", ""},
	"profile.tdd.mem_mb":           {"2048", "2048", "", ""},
	"pressure.enabled":             {"false", "false", "false", "false"},
	"pressure.load_factor":         {"2", "2", "3", "3"},
	"pressure.min_free_mb":         {"2048", "2048", "8192", "8192"},
}

// TestPrecedencePerKey: for every key, stored beats env, env beats default,
// and Value.Source says which. Keys without an env form ignore every env var.
func TestPrecedencePerKey(t *testing.T) {
	if len(precedence) != len(poolcfg.Keys()) {
		t.Fatalf("precedence table covers %d keys, the set has %d", len(precedence), len(poolcfg.Keys()))
	}
	allEnv := map[string]string{}
	for _, k := range poolcfg.Keys() {
		if ev, _ := poolcfg.EnvVar(k); ev != "" {
			allEnv[ev] = precedence[k].env
		}
	}
	for _, key := range poolcfg.Keys() {
		c := precedence[key]
		envVar, _ := poolcfg.EnvVar(key)
		t.Run(key, func(t *testing.T) {
			// default
			v, ok := poolcfg.Resolve(m16x48, nil, nil).Value(key)
			if !ok || v.Source != poolcfg.SourceDefault || v.Stored != nil {
				t.Errorf("nothing set: %+v, want source default", v)
			}
			// env beats default (only this key's env var set)
			if envVar != "" {
				v, _ = poolcfg.Resolve(m16x48, nil, envOf(map[string]string{envVar: c.env})).Value(key)
				if v.Source != poolcfg.SourceEnv || v.Effective != c.envEff || v.EnvVar != envVar {
					t.Errorf("env only: %+v, want env %s", v, c.envEff)
				}
			}
			// with every env var set, a key without an env form stays default
			v, _ = poolcfg.Resolve(m16x48, nil, envOf(allEnv)).Value(key)
			if envVar == "" && v.Source != poolcfg.SourceDefault {
				t.Errorf("no env form, env set: source %s, want default", v.Source)
			}
			// stored beats env
			v, _ = poolcfg.Resolve(m16x48, map[string]string{key: c.stored}, envOf(allEnv)).Value(key)
			if v.Source != poolcfg.SourceStored || v.Effective != c.storedEff || v.Stored == nil || *v.Stored != c.stored {
				t.Errorf("stored + env: %+v, want stored %s", v, c.storedEff)
			}
		})
	}
}

// TestPrecedenceThroughResolver: the same order end to end — Set beats env,
// Unset hands the key back to env.
func TestPrecedenceThroughResolver(t *testing.T) {
	r := newResolver(t, openDB(t), m16x48, map[string]string{"SWARMERY_MAX_RUNS": "3"})
	if v, _ := r.Effective().Value("sessions.max"); v.Source != "env" || v.Effective != "3" {
		t.Fatalf("env: %+v", v)
	}
	if err := r.Set("sessions.max", "6", "api"); err != nil {
		t.Fatal(err)
	}
	if s := r.Effective(); s.MaxSessions != 6 {
		t.Errorf("after Set: MaxSessions = %d, want 6", s.MaxSessions)
	}
	if err := r.Unset("sessions.max", "api"); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.Effective().Value("sessions.max"); v.Source != "env" || v.Effective != "3" {
		t.Errorf("after Unset: %+v, want env 3", v)
	}
}

// TestCompatibilityGrid: with nothing stored the default shares are exactly
// the landed test-worker-budget functions, for every grid cell.
func TestCompatibilityGrid(t *testing.T) {
	for cpu := 1; cpu <= 128; cpu++ {
		for runs := 1; runs <= 16; runs++ {
			env := envOf(map[string]string{"SWARMERY_MAX_RUNS": fmt.Sprint(runs)})
			s := poolcfg.Resolve(poolcfg.Machine{NumCPU: cpu, RAMMB: 49152}, nil, env)
			want, off := runcore.TestWorkerBudget(cpu, runs, "")
			if off || s.WorkersOff {
				t.Fatalf("cpu=%d runs=%d: off", cpu, runs)
			}
			for _, k := range poolcfg.Kinds {
				// tdd is the one kind whose worker share is a fixed built-in (one
				// worker: its suite runs alone, poolcfg.kindWorkerDefaults), not the
				// inherited per-session budget this grid pins. It never ran before this
				// kind existed, so there is no behaviour to stay compatible with.
				if k == poolcfg.KindTDD {
					if got := s.Share(k).Workers; got != 1 {
						t.Fatalf("cpu=%d runs=%d kind=%s: workers %d, want the built-in 1", cpu, runs, k, got)
					}
					continue
				}
				if got := s.Share(k).Workers; got != want {
					t.Fatalf("cpu=%d runs=%d kind=%s: workers %d, runcore %d", cpu, runs, k, got, want)
				}
			}
			if s.MaxSessions != runs {
				t.Fatalf("cpu=%d runs=%d: MaxSessions %d", cpu, runs, s.MaxSessions)
			}
			if s.PoolWorkers < s.Share("default").Workers*runs || s.PoolWorkers < max(1, cpu-2) {
				t.Fatalf("cpu=%d runs=%d: pool %d below the floor", cpu, runs, s.PoolWorkers)
			}
		}
	}
	for _, gb := range []int{4, 16, 48, 128} {
		ram := gb * 1024
		for runs := 1; runs <= 16; runs++ {
			env := envOf(map[string]string{"SWARMERY_MAX_RUNS": fmt.Sprint(runs)})
			s := poolcfg.Resolve(poolcfg.Machine{NumCPU: 16, RAMMB: ram}, nil, env)
			want, off := runcore.SessionMemBudgetMB(ram, runs, "")
			if off || s.MemOff {
				t.Fatalf("ram=%d runs=%d: off", ram, runs)
			}
			for _, k := range poolcfg.Kinds {
				if got := s.Share(k).MemMB; got != want {
					t.Fatalf("ram=%d runs=%d kind=%s: mem %d, runcore %d", ram, runs, k, got, want)
				}
			}
		}
	}
}

// TestCompatibilityEnvForms: every env form of the three budget variables, and
// an unknown RAM, resolve as runcore.ResolveSessionBudget does.
func TestCompatibilityEnvForms(t *testing.T) {
	forms := []map[string]string{
		{},
		{"SWARMERY_TEST_WORKERS": "8"},
		{"SWARMERY_TEST_WORKERS": "off"},
		{"SWARMERY_TEST_WORKERS": "junk"},
		{"SWARMERY_TEST_WORKERS": "0"},
		{"SWARMERY_SESSION_MEM_MB": "4096"},
		{"SWARMERY_SESSION_MEM_MB": "OFF"},
		{"SWARMERY_SESSION_MEM_MB": "-3"},
		{"SWARMERY_CMD_TIMEOUT": "45m"},
		{"SWARMERY_CMD_TIMEOUT": "off"},
		{"SWARMERY_CMD_TIMEOUT": "soon"},
		{"SWARMERY_MAX_RUNS": "junk"},
		{"SWARMERY_MAX_RUNS": "2", "SWARMERY_TEST_WORKERS": "3", "SWARMERY_SESSION_MEM_MB": "2048"},
	}
	for _, ram := range []int{49152, 0} {
		for _, f := range forms {
			s := poolcfg.Resolve(poolcfg.Machine{NumCPU: 16, RAMMB: ram}, nil, envOf(f))
			runs := s.MaxSessions
			b := runcore.ResolveSessionBudget(envOf(f), 16, runs, ram)
			// An unusable SWARMERY_MAX_RUNS falls back to poolcfg's own built-in
			// default, not runcore.DefaultMaxRuns directly: with lease.enabled on
			// by default (nothing in these forms touches it) that is
			// LeaseDefaultMaxSessions (phase-5-pressure-gate), not runcore's 4.
			if f["SWARMERY_MAX_RUNS"] == "junk" && runs != poolcfg.LeaseDefaultMaxSessions {
				t.Errorf("%v: MaxSessions %d, want poolcfg default %d", f, runs, poolcfg.LeaseDefaultMaxSessions)
			}
			if got := s.Share("default").Workers; got != b.Workers {
				t.Errorf("ram=%d %v: workers %d, runcore %d", ram, f, got, b.Workers)
			}
			if s.WorkersOff != (b.Workers == 0) {
				t.Errorf("ram=%d %v: WorkersOff %v, runcore workers %d", ram, f, s.WorkersOff, b.Workers)
			}
			if got := s.Share("default").MemMB; got != b.MemMB {
				t.Errorf("ram=%d %v: mem %d, runcore %d", ram, f, got, b.MemMB)
			}
			if s.MemOff != (b.MemMB == 0) {
				t.Errorf("ram=%d %v: MemOff %v, runcore mem %d", ram, f, s.MemOff, b.MemMB)
			}
			if s.CmdTimeout != b.Timeout || s.CmdTimeoutOff != (b.Timeout == 0) {
				t.Errorf("ram=%d %v: timeout %s off=%v, runcore %s", ram, f, s.CmdTimeout, s.CmdTimeoutOff, b.Timeout)
			}
			if len(b.Warnings()) > 0 && len(s.Warnings) == 0 {
				t.Errorf("ram=%d %v: runcore warns %v, poolcfg is silent", ram, f, b.Warnings())
			}
		}
	}
}

func hasWarning(s poolcfg.Snapshot, sub string) bool {
	for _, w := range s.Warnings {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

// TestFixedRows: the five rows the phase doc names, on the lease-on built-in
// session cap (LeaseDefaultMaxSessions = 6, phase-5-pressure-gate).
func TestFixedRows(t *testing.T) {
	t.Run("16 cpu / 48 GB", func(t *testing.T) {
		s := poolcfg.Resolve(m16x48, nil, nil)
		if s.MaxSessions != 6 || s.PoolWorkers != 14 || s.PoolMemMB != 36864 {
			t.Errorf("cap/pool = %d / %d / %d, want 6 / 14 / 36864", s.MaxSessions, s.PoolWorkers, s.PoolMemMB)
		}
		if d := s.Share("default"); d.Workers != 2 || d.MemMB != 6144 {
			t.Errorf("share = %+v, want 2 / 6144", d)
		}
		if len(s.Warnings) != 0 {
			t.Errorf("warnings = %v, want none", s.Warnings)
		}
		if s.OverrideMaxWorkers != 14 || s.OverrideMaxMemMB != 36864 || s.CmdTimeout != 30*time.Minute {
			t.Errorf("override/timeout = %d / %d / %s", s.OverrideMaxWorkers, s.OverrideMaxMemMB, s.CmdTimeout)
		}
	})
	t.Run("4 cpu", func(t *testing.T) {
		s := poolcfg.Resolve(m4x16, nil, nil)
		// base pool.workers is max(1, 4−2)=2; the share (max(1, 2/6)=1) × 6
		// sessions lifts the pool to 6 above the 4 CPUs — the same
		// compatibility floor TestFixedRows always exercised, just with a
		// bigger built-in session count now that the lease is on by default.
		if s.Share("default").Workers != 1 || s.PoolWorkers != 6 {
			t.Errorf("share/pool = %d / %d, want 1 / 6", s.Share("default").Workers, s.PoolWorkers)
		}
		if !hasWarning(s, "worker pool lifted to 6") {
			t.Errorf("warnings = %v, want the floor warning", s.Warnings)
		}
	})
	t.Run("SWARMERY_TEST_WORKERS=8 on 16 cpu", func(t *testing.T) {
		s := poolcfg.Resolve(m16x48, nil, envOf(map[string]string{"SWARMERY_TEST_WORKERS": "8"}))
		if s.Share("default").Workers != 8 || s.PoolWorkers != 48 {
			t.Errorf("share/pool = %d / %d, want 8 / 48", s.Share("default").Workers, s.PoolWorkers)
		}
		if !hasWarning(s, "worker pool lifted to 48") {
			t.Errorf("warnings = %v, want the floor warning", s.Warnings)
		}
	})
	t.Run("stored pool.workers=10", func(t *testing.T) {
		s := poolcfg.Resolve(m16x48, map[string]string{"pool.workers": "10"}, nil)
		if s.Share("default").Workers != 1 || s.PoolWorkers != 10 {
			t.Errorf("share/pool = %d / %d, want 1 / 10", s.Share("default").Workers, s.PoolWorkers)
		}
	})
	t.Run("memory floor above RAM", func(t *testing.T) {
		s := poolcfg.Resolve(m16x48, map[string]string{"profile.default.mem_mb": "20000"}, nil)
		if s.PoolMemMB != 120000 || !hasWarning(s, "memory pool lifted to 120000") {
			t.Errorf("pool mem %d warnings %v", s.PoolMemMB, s.Warnings)
		}
	})
	t.Run("stored pool.mem_mb", func(t *testing.T) {
		s := poolcfg.Resolve(m16x48, map[string]string{"pool.mem_mb": "20000"}, nil)
		if s.PoolMemMB != 20000 || s.Share("phase").MemMB != 3333 {
			t.Errorf("pool %d share %d, want 20000 / 3333", s.PoolMemMB, s.Share("phase").MemMB)
		}
	})
}

// TestOffForms: off for the three keys that accept it switches the matching
// flag, from env and from a stored value.
func TestOffForms(t *testing.T) {
	cases := []struct {
		key, env string
		flag     func(poolcfg.Snapshot) bool
		zero     func(poolcfg.Snapshot) int
	}{
		{"profile.default.workers", "SWARMERY_TEST_WORKERS",
			func(s poolcfg.Snapshot) bool { return s.WorkersOff }, func(s poolcfg.Snapshot) int { return s.Share("phase").Workers }},
		{"profile.default.mem_mb", "SWARMERY_SESSION_MEM_MB",
			func(s poolcfg.Snapshot) bool { return s.MemOff }, func(s poolcfg.Snapshot) int { return s.Share("verify").MemMB }},
		{"cmd.timeout", "SWARMERY_CMD_TIMEOUT",
			func(s poolcfg.Snapshot) bool { return s.CmdTimeoutOff }, func(s poolcfg.Snapshot) int { return int(s.CmdTimeout) }},
	}
	for _, c := range cases {
		for _, how := range []string{"env", "stored"} {
			var s poolcfg.Snapshot
			if how == "env" {
				s = poolcfg.Resolve(m16x48, nil, envOf(map[string]string{c.env: "off"}))
			} else {
				s = poolcfg.Resolve(m16x48, map[string]string{c.key: "off"}, nil)
			}
			if !c.flag(s) || c.zero(s) != 0 {
				t.Errorf("%s off via %s: flag=%v value=%d", c.key, how, c.flag(s), c.zero(s))
			}
			if v, _ := s.Value(c.key); v.Effective != "off" || v.Source != how {
				t.Errorf("%s off via %s: %+v", c.key, how, v)
			}
		}
	}
	// a kind with its own stored share keeps it while the default is off
	s := poolcfg.Resolve(m16x48, map[string]string{"profile.default.workers": "off", "profile.verify.workers": "2"}, nil)
	if s.Share("verify").Workers != 2 || s.Share("phase").Workers != 0 || s.PoolWorkers != 14 {
		t.Errorf("default off + verify stored: verify %d phase %d pool %d", s.Share("verify").Workers, s.Share("phase").Workers, s.PoolWorkers)
	}
	// stored off beats an env number, env off is ignored under a stored number
	s = poolcfg.Resolve(m16x48, map[string]string{"cmd.timeout": "10m0s"}, envOf(map[string]string{"SWARMERY_CMD_TIMEOUT": "off"}))
	if s.CmdTimeoutOff || s.CmdTimeout != 10*time.Minute {
		t.Errorf("stored 10m over env off: %s off=%v", s.CmdTimeout, s.CmdTimeoutOff)
	}
}

// TestUnknownRAM: a RAM read failure turns the derived memory rule off with a
// warning; an explicit share or pool turns it back on.
func TestUnknownRAM(t *testing.T) {
	m := poolcfg.Machine{NumCPU: 16}
	s := poolcfg.Resolve(m, nil, nil)
	if !s.MemOff || s.PoolMemMB != 0 || s.Share("phase").MemMB != 0 || !hasWarning(s, "total RAM unknown") {
		t.Errorf("unknown RAM: %+v", s)
	}
	if v, _ := s.Value("pool.mem_mb"); v.Effective != "off" || v.Max != fmt.Sprint(4<<20) {
		t.Errorf("pool.mem_mb value = %+v", v)
	}
	// Sessions default to LeaseDefaultMaxSessions (6) with the lease on
	// regardless of whether RAM is known — only the Recommend() preset
	// formula itself checks m.ramKnown() before using it.
	s = poolcfg.Resolve(m, nil, envOf(map[string]string{"SWARMERY_SESSION_MEM_MB": "4096"}))
	if s.MemOff || s.Share("default").MemMB != 4096 || s.PoolMemMB != 24576 {
		t.Errorf("unknown RAM + env share: off=%v share=%d pool=%d", s.MemOff, s.Share("default").MemMB, s.PoolMemMB)
	}
	s = poolcfg.Resolve(m, map[string]string{"pool.mem_mb": "8000"}, nil)
	if s.MemOff || s.Share("default").MemMB != 1333 {
		t.Errorf("unknown RAM + stored pool: off=%v share=%d", s.MemOff, s.Share("default").MemMB)
	}
}

// TestContradictionWarning: an env share above a stored pool is a warning,
// never a start-up failure.
func TestContradictionWarning(t *testing.T) {
	s := poolcfg.Resolve(m16x48, map[string]string{"pool.workers": "6"},
		envOf(map[string]string{"SWARMERY_TEST_WORKERS": "8"}))
	if s.PoolWorkers != 6 || s.Share("default").Workers != 8 {
		t.Fatalf("pool %d share %d", s.PoolWorkers, s.Share("default").Workers)
	}
	if !hasWarning(s, "profile.default.workers (8) is above pool.workers (6)") {
		t.Errorf("warnings = %v", s.Warnings)
	}
}

func TestShareUnknownKind(t *testing.T) {
	s := poolcfg.Resolve(m16x48, map[string]string{"profile.phase.workers": "5"}, nil)
	if s.Share("routine") != s.Share("default") || s.Share("phase").Workers != 5 {
		t.Errorf("Share(routine) = %+v, Share(phase) = %+v", s.Share("routine"), s.Share("phase"))
	}
	if _, ok := s.Value("no.such"); ok {
		t.Error("Value(no.such) ok = true")
	}
}

// TestResolverPersistsAndReloads: a value written survives a new Resolver on
// the same database; unknown and junk stored rows are ignored with a warning.
func TestResolverPersistsAndReloads(t *testing.T) {
	db := openDB(t)
	r := newResolver(t, db, m16x48, nil)
	if err := r.Set("pool.workers", "10", "api"); err != nil {
		t.Fatal(err)
	}
	if r.Machine() != m16x48 {
		t.Errorf("Machine() = %+v", r.Machine())
	}
	if _, err := db.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES
		('pool.cores', '3', 'x'), ('profile.phase.mem_mb', 'lots', 'x')`); err != nil {
		t.Fatal(err)
	}
	r2 := newResolver(t, db, m16x48, nil)
	s := r2.Effective()
	if s.PoolWorkers != 10 {
		t.Errorf("reloaded pool = %d, want 10", s.PoolWorkers)
	}
	if !hasWarning(s, `unknown stored setting "pool.cores"`) || !hasWarning(s, `unusable stored profile.phase.mem_mb="lots"`) {
		t.Errorf("warnings = %v", s.Warnings)
	}
	// load warnings survive a later write
	if err := r2.Set("sessions.max", "5", "api"); err != nil {
		t.Fatal(err)
	}
	if !hasWarning(r2.Effective(), "pool.cores") {
		t.Errorf("load warning lost after a write: %v", r2.Effective().Warnings)
	}
}

func TestNewErrors(t *testing.T) {
	if _, err := poolcfg.New(nil, m16x48, nil); err == nil {
		t.Error("New(nil db) succeeded")
	}
	db := openDB(t)
	db.Close()
	if _, err := poolcfg.New(db, m16x48, nil); err == nil {
		t.Error("New on a closed db succeeded")
	}
	r, err := poolcfg.New(openDB(t), m16x48, nil) // nil getenv = os.Getenv
	if err != nil || r.Effective().MaxSessions < 1 {
		t.Errorf("New with os.Getenv: %v", err)
	}
}

// TestEffectiveDuringWrites: reads are a published snapshot — safe while a
// writer republishes (run with -race).
func TestEffectiveDuringWrites(t *testing.T) {
	r := newResolver(t, openDB(t), m16x48, nil)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 1; i <= 20; i++ {
			if err := r.Set("sessions.max", fmt.Sprint(i), "api"); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for i := 0; i < 200; i++ {
		if s := r.Effective(); s.MaxSessions < 1 || len(s.Values) != len(poolcfg.Keys()) {
			t.Fatalf("torn snapshot: %+v", s)
		}
	}
	wg.Wait()
	if r.Effective().MaxSessions != 20 {
		t.Errorf("final MaxSessions = %d", r.Effective().MaxSessions)
	}
}
