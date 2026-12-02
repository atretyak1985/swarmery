package poolcfg

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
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

func newTestResolver(t *testing.T, m Machine, env map[string]string) *Resolver {
	t.Helper()
	r, err := New(openDB(t), m, envOf(env))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func hasWarning(s Snapshot, sub string) bool {
	for _, w := range s.Warnings {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

func mustValue(t *testing.T, s Snapshot, key string) Value {
	t.Helper()
	v, ok := s.Value(key)
	if !ok {
		t.Fatalf("no value for %s", key)
	}
	return v
}

// TestPrecedenceEveryKey: for every key a stored value beats the env, the env
// beats the default, and Value.Source says which.
func TestPrecedenceEveryKey(t *testing.T) {
	type row struct{ stored, env, def string }
	rows := map[string]row{
		KeySessionsMax:                 {"6", "3", "4"},
		KeyPoolWorkers:                 {"10", "12", "14"},
		KeyPoolMemMB:                   {"20000", "30000", "36864"},
		KeyCmdTimeout:                  {"45m0s", "10m0s", "30m0s"},
		KeyOverrideMaxWorkers:          {"5", "", "14"},
		KeyOverrideMaxMemMB:            {"4096", "", "36864"},
		ProfileWorkersKey(KindDefault): {"2", "1", "3"},
		ProfileMemKey(KindDefault):     {"2048", "4096", "9216"},
	}
	for _, k := range Kinds[1:] {
		rows[ProfileWorkersKey(k)] = row{"2", "", "3"}
		rows[ProfileMemKey(k)] = row{"2048", "", "9216"}
	}
	for _, key := range Keys() {
		rw, ok := rows[key]
		if !ok {
			t.Fatalf("no row for %s", key)
		}
		t.Run(key, func(t *testing.T) {
			envVar := EnvVar(key)
			// default
			v := mustValue(t, resolve(m16, nil, envOf(nil)), key)
			if v.Effective != rw.def || v.Source != SourceDefault || v.Stored != nil || v.EnvVar != envVar {
				t.Errorf("default: %+v, want %s", v, rw.def)
			}
			// env beats default
			if envVar != "" {
				env := envOf(map[string]string{envVar: rw.env})
				v = mustValue(t, resolve(m16, nil, env), key)
				if v.Effective != rw.env || v.Source != SourceEnv {
					t.Errorf("env: %+v, want %s", v, rw.env)
				}
			}
			// stored beats env
			env := envOf(map[string]string{envVar: rw.env})
			v = mustValue(t, resolve(m16, map[string]string{key: rw.stored}, env), key)
			if v.Effective != rw.stored || v.Source != SourceStored || v.Stored == nil || *v.Stored != rw.stored {
				t.Errorf("stored: %+v, want %s", v, rw.stored)
			}
			if v.Min == "" || v.Max == "" || v.Unit == "" {
				t.Errorf("bounds missing: %+v", v)
			}
		})
	}
}

// TestFixedRows are the compatibility rows of the phase doc.
func TestFixedRows(t *testing.T) {
	s := resolve(m16, nil, envOf(nil))
	if s.MaxSessions != 4 || s.PoolWorkers != 14 || s.PoolMemMB != 36864 ||
		s.Share(KindDefault) != (Profile{3, 9216}) || len(s.Warnings) != 0 {
		t.Errorf("16 cpu / 48 GB: %+v", s)
	}
	for _, k := range Kinds {
		if s.Share(k) != (Profile{3, 9216}) {
			t.Errorf("kind %s does not inherit the default share: %+v", k, s.Share(k))
		}
	}
	if s.Share("unknown-kind") != s.Profiles[KindDefault] {
		t.Error("Share of an unknown kind is not the default")
	}
	if s.OverrideMaxWorkers != 14 || s.OverrideMaxMemMB != 36864 || s.CmdTimeout != 30*time.Minute {
		t.Errorf("overrides/timeout: %+v", s)
	}

	s = resolve(Machine{NumCPU: 4, RAMMB: 8192}, nil, envOf(nil))
	if s.Share(KindDefault).Workers != 1 || s.PoolWorkers != 4 || len(s.Warnings) != 0 {
		t.Errorf("4 cpu: share %d pool %d warnings %v", s.Share(KindDefault).Workers, s.PoolWorkers, s.Warnings)
	}

	s = resolve(m16, nil, envOf(map[string]string{EnvTestWorkers: "8"}))
	if s.Share(KindDefault).Workers != 8 || s.PoolWorkers != 32 || !hasWarning(s, "worker pool lifted to 32") {
		t.Errorf("SWARMERY_TEST_WORKERS=8: share %d pool %d warnings %v", s.Share(KindDefault).Workers, s.PoolWorkers, s.Warnings)
	}

	s = resolve(m16, map[string]string{KeyPoolWorkers: "10"}, envOf(nil))
	if s.Share(KindDefault).Workers != 2 || s.PoolWorkers != 10 {
		t.Errorf("stored pool.workers=10: share %d pool %d", s.Share(KindDefault).Workers, s.PoolWorkers)
	}

	// The memory twin of the floor, and a stored memory pool.
	s = resolve(m16, nil, envOf(map[string]string{EnvSessionMem: "16384"}))
	if s.PoolMemMB != 65536 || !hasWarning(s, "memory pool lifted to 65536") {
		t.Errorf("SWARMERY_SESSION_MEM_MB=16384: pool %d warnings %v", s.PoolMemMB, s.Warnings)
	}
	s = resolve(m16, map[string]string{KeyPoolMemMB: "20000"}, envOf(map[string]string{EnvSessionMem: "3000"}))
	if s.PoolMemMB != 20000 || s.Share(KindDefault).MemMB != 3000 {
		t.Errorf("stored pool.mem_mb + env share: %+v", s.Share(KindDefault))
	}
	s = resolve(m16, map[string]string{KeyPoolMemMB: "20000"}, envOf(nil))
	if s.Share(KindDefault).MemMB != 5000 {
		t.Errorf("stored pool.mem_mb=20000: share %d", s.Share(KindDefault).MemMB)
	}
}

// TestOffForms: "off" for the three keys that accept it switches the matching
// flag, from the env and from a stored value.
func TestOffForms(t *testing.T) {
	cases := []struct {
		key, env string
		flag     func(Snapshot) bool
	}{
		{ProfileWorkersKey(KindDefault), EnvTestWorkers, func(s Snapshot) bool { return s.WorkersOff }},
		{ProfileMemKey(KindDefault), EnvSessionMem, func(s Snapshot) bool { return s.MemOff }},
		{KeyCmdTimeout, EnvCmdTimeout, func(s Snapshot) bool { return s.CmdTimeoutOff }},
	}
	for _, c := range cases {
		if c.flag(resolve(m16, nil, envOf(nil))) {
			t.Errorf("%s: flag set by default", c.key)
		}
		fromEnv := resolve(m16, nil, envOf(map[string]string{c.env: "off"}))
		if !c.flag(fromEnv) || mustValue(t, fromEnv, c.key).Effective != "off" || mustValue(t, fromEnv, c.key).Source != SourceEnv {
			t.Errorf("%s: env off not honoured: %+v", c.key, mustValue(t, fromEnv, c.key))
		}
		r := newTestResolver(t, m16, nil)
		if err := r.Set(c.key, "off", OriginAPI); err != nil {
			t.Fatal(err)
		}
		stored := r.Effective()
		if !c.flag(stored) || mustValue(t, stored, c.key).Source != SourceStored {
			t.Errorf("%s: stored off not honoured", c.key)
		}
	}
	s := resolve(m16, nil, envOf(map[string]string{EnvTestWorkers: "off", EnvSessionMem: "off"}))
	if s.Share(KindPhase) != (Profile{}) || s.PoolWorkers != 14 || s.PoolMemMB != 36864 {
		t.Errorf("both off: share %+v pool %d/%d", s.Share(KindPhase), s.PoolWorkers, s.PoolMemMB)
	}
	if v := mustValue(t, s, ProfileWorkersKey(KindPhase)); v.Effective != "off" {
		t.Errorf("inherited share under off: %+v", v)
	}
	// An explicit pool keeps its size when the rule is off; an explicit kind
	// share keeps its value.
	s = resolve(m16, map[string]string{KeyPoolWorkers: "6", KeyPoolMemMB: "8000", ProfileWorkersKey(KindVerify): "2"},
		envOf(map[string]string{EnvTestWorkers: "off", EnvSessionMem: "off"}))
	if s.PoolWorkers != 6 || s.PoolMemMB != 8000 || s.Share(KindVerify).Workers != 2 || s.Share(KindDefault).Workers != 0 {
		t.Errorf("off with explicit pool: %+v", s)
	}
}

func TestUnusableInputs(t *testing.T) {
	s := resolve(m16, nil, envOf(map[string]string{
		EnvMaxRuns: "zero", EnvTestWorkers: "-1", EnvSessionMem: "lots", EnvCmdTimeout: "0s", EnvPoolWorkers: "off",
	}))
	if s.MaxSessions != 4 || s.Share(KindDefault) != (Profile{3, 9216}) || s.CmdTimeout != 30*time.Minute || s.PoolWorkers != 14 {
		t.Errorf("junk env did not fall back to defaults: %+v", s)
	}
	for _, env := range []string{EnvMaxRuns, EnvTestWorkers, EnvSessionMem, EnvCmdTimeout, EnvPoolWorkers} {
		n := 0
		for _, w := range s.Warnings {
			if strings.Contains(w, env+"=") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: %d warnings, want 1 (%v)", env, n, s.Warnings)
		}
	}
	// A hand-edited stored row below the minimum or unparsable is ignored.
	s = resolve(m16, map[string]string{KeySessionsMax: "0", KeyPoolWorkers: "many"}, envOf(map[string]string{EnvMaxRuns: "2"}))
	if s.MaxSessions != 2 || s.PoolWorkers != 14 || !hasWarning(s, `ignoring stored sessions.max = "0"`) || !hasWarning(s, `ignoring stored pool.workers = "many"`) {
		t.Errorf("bad stored rows: %+v", s)
	}
	if v := mustValue(t, s, KeySessionsMax); v.Source != SourceEnv || v.Stored == nil || *v.Stored != "0" {
		t.Errorf("bad stored row value: %+v", v)
	}
}

func TestUnknownRAM(t *testing.T) {
	m := Machine{NumCPU: 8}
	s := resolve(m, nil, envOf(nil))
	if !s.MemOff || s.PoolMemMB != 0 || !hasWarning(s, "total RAM unreadable") {
		t.Errorf("unknown RAM: %+v", s)
	}
	if v := mustValue(t, s, KeyPoolMemMB); v.Effective != "off" {
		t.Errorf("pool.mem_mb effective %q", v.Effective)
	}
	s = resolve(m, nil, envOf(map[string]string{EnvSessionMem: "2048"}))
	if s.MemOff || s.Share(KindDefault).MemMB != 2048 || s.PoolMemMB != 8192 {
		t.Errorf("unknown RAM + env share: %+v", s)
	}
	s = resolve(m, map[string]string{KeyPoolMemMB: "8000"}, envOf(nil))
	if s.MemOff || s.Share(KindDefault).MemMB != 2000 {
		t.Errorf("unknown RAM + stored pool: %+v", s)
	}
}

func TestDetect(t *testing.T) {
	m, err := Detect(func() (int, error) { return 49152, nil })
	if err != nil || m.RAMMB != 49152 || m.NumCPU < 1 {
		t.Errorf("Detect = %+v, %v", m, err)
	}
	m, err = Detect(func() (int, error) { return 0, sql.ErrConnDone })
	if err == nil || m.RAMMB != 0 {
		t.Errorf("failed read: %+v, %v", m, err)
	}
	if m, err = Detect(nil); err != nil || m.RAMMB != 0 {
		t.Errorf("nil reader: %+v, %v", m, err)
	}
}

// TestChangeLog: Set and Unset write one row each with old/new stored and
// effective values; a no-op write writes none; the log reads newest first.
func TestChangeLog(t *testing.T) {
	r := newTestResolver(t, m16, nil)
	steps := []func() error{
		func() error { return r.Set(KeySessionsMax, "5", OriginAPI) },
		func() error { return r.Set(KeySessionsMax, " 5", OriginAPI) }, // no-op
		func() error { return r.Unset(KeySessionsMax, OriginAPI) },
		func() error { return r.Unset(KeySessionsMax, OriginAPI) }, // no-op
		func() error { return r.Set(KeyCmdTimeout, "off", OriginAPI) },
	}
	for i, f := range steps {
		if err := f(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	log, err := r.Log(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 3 {
		t.Fatalf("log rows = %d, want 3: %+v", len(log), log)
	}
	str := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}
	want := []struct{ key, oldV, newV, oldE, newE string }{
		{KeyCmdTimeout, "<nil>", "off", "30m0s", "off"},
		{KeySessionsMax, "5", "<nil>", "5", "4"},
		{KeySessionsMax, "<nil>", "5", "4", "5"},
	}
	for i, w := range want {
		c := log[i]
		if c.Key != w.key || str(c.OldValue) != w.oldV || str(c.NewValue) != w.newV ||
			c.OldEffective != w.oldE || c.NewEffective != w.newE || c.Origin != OriginAPI || c.ChangedAt.IsZero() {
			t.Errorf("row %d = %+v (old %s new %s), want %+v", i, c, str(c.OldValue), str(c.NewValue), w)
		}
	}
	if log, _ := r.Log(1); len(log) != 1 || log[0].Key != KeyCmdTimeout {
		t.Errorf("Log(1) = %+v", log)
	}

	// A second resolver over the same database sees what was stored.
	r2, err := New(r.db, m16, envOf(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !r2.Effective().CmdTimeoutOff || r2.Effective().MaxSessions != 4 {
		t.Errorf("reload: %+v", r2.Effective())
	}
}

func TestApplyRecommendedLogsPerKey(t *testing.T) {
	r := newTestResolver(t, m16, nil)
	if err := r.Set(KeySessionsMax, "5", OriginAPI); err != nil { // already the preset's value
		t.Fatal(err)
	}
	if err := r.ApplyRecommended(); err != nil {
		t.Fatal(err)
	}
	log, err := r.Log(100)
	if err != nil {
		t.Fatal(err)
	}
	rec := r.Recommended()
	if len(log) != len(rec) { // len(rec)−1 preset rows + the api row
		t.Fatalf("log rows = %d, want %d", len(log), len(rec))
	}
	for _, c := range log[:len(log)-1] {
		if c.Origin != OriginPreset || c.NewValue == nil || *c.NewValue != rec[c.Key] || c.Key == KeySessionsMax {
			t.Errorf("preset row %+v", c)
		}
	}
	s := r.Effective()
	if s.MaxSessions != 5 || s.Share(KindPhase) != (Profile{3, 8960}) || s.Share(KindOrchestrator) != (Profile{0, 1024}) ||
		s.PoolWorkers != 14 || s.PoolMemMB != 36864 || len(s.Warnings) != 0 {
		t.Errorf("after preset: %+v", s)
	}
	// Applying it again changes nothing and logs nothing.
	if err := r.ApplyRecommended(); err != nil {
		t.Fatal(err)
	}
	if again, _ := r.Log(100); len(again) != len(log) {
		t.Errorf("second apply logged %d rows", len(again)-len(log))
	}
}

// TestWriteFailureKeepsSnapshot: a failed write leaves the snapshot and the
// stored map as they were; reads keep working without the database.
func TestWriteFailureKeepsSnapshot(t *testing.T) {
	db := openDB(t)
	r, err := New(db, m16, nil) // nil getenv = os.Getenv
	if err != nil {
		t.Fatal(err)
	}
	before := r.Effective()
	db.Close()
	if err := r.Set(KeySessionsMax, "7", OriginAPI); err == nil {
		t.Fatal("write on a closed database succeeded")
	}
	if err := r.ApplyRecommended(); err == nil {
		t.Fatal("preset on a closed database succeeded")
	}
	if got := r.Effective(); got.MaxSessions != before.MaxSessions {
		t.Errorf("snapshot moved after a failed write: %d", got.MaxSessions)
	}
	if _, ok := r.stored[KeySessionsMax]; ok {
		t.Error("stored map moved after a failed write")
	}
	if _, err := r.Log(5); err == nil {
		t.Error("Log on a closed database succeeded")
	}
	if r.Machine() != m16 {
		t.Errorf("Machine() = %+v", r.Machine())
	}
}

func TestNewErrors(t *testing.T) {
	if _, err := New(nil, m16, nil); err == nil {
		t.Error("nil db accepted")
	}
	db := openDB(t)
	if _, err := db.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES ('pool.cores', '4', 'x'), ('sessions.max', '6', 'x')`); err != nil {
		t.Fatal(err)
	}
	r, err := New(db, m16, envOf(nil))
	if err != nil {
		t.Fatal(err)
	}
	if s := r.Effective(); s.MaxSessions != 6 || !hasWarning(s, `unknown key "pool.cores"`) {
		t.Errorf("unknown stored key: %+v", s)
	}
	raw, err := sql.Open("sqlite", "file:"+t.TempDir()+"/empty.db")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := New(raw, m16, nil); err == nil {
		t.Error("New on an unmigrated database succeeded")
	}
}
