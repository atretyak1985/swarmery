package poolcfg_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
)

// boundsRow is one key's accepted range on m16x48 and the first values outside it.
type boundsRow struct {
	key, min, max, below, above, unit string
}

var boundsTable = []boundsRow{
	{"sessions.max", "1", "64", "0", "65", "sessions"},
	{"pool.workers", "1", "16", "0", "17", "workers"},
	{"pool.mem_mb", "512", "49152", "511", "49153", "MB"},
	{"cmd.timeout", "1m", "24h", "59s", "24h0m1s", "duration"},
	{"override.max_workers", "1", "16", "0", "17", "workers"},
	{"override.max_mem_mb", "512", "49152", "511", "49153", "MB"},
	{"lease.enabled", "false", "true", "2", "bad", "bool"},
	{"profile.default.workers", "1", "16", "0", "17", "workers"},
	{"profile.default.mem_mb", "256", "49152", "255", "49153", "MB"},
	{"profile.phase.workers", "1", "16", "0", "17", "workers"},
	{"profile.phase.mem_mb", "256", "49152", "255", "49153", "MB"},
	{"profile.orchestrator.workers", "0", "16", "-1", "17", "workers"},
	{"profile.orchestrator.mem_mb", "256", "49152", "255", "49153", "MB"},
	{"profile.verify.workers", "1", "16", "0", "17", "workers"},
	{"profile.verify.mem_mb", "256", "49152", "255", "49153", "MB"},
	{"profile.planning.workers", "0", "16", "-1", "17", "workers"},
	{"profile.planning.mem_mb", "256", "49152", "255", "49153", "MB"},
	{"profile.tdd.workers", "1", "16", "0", "17", "workers"},
	{"profile.tdd.mem_mb", "256", "49152", "255", "49153", "MB"},
	{"pressure.enabled", "false", "true", "2", "bad", "bool"},
	{"pressure.load_factor", "0.5", "4", "0.4", "4.1", "factor"},
	{"pressure.min_free_mb", "0", "49152", "-1", "49153", "MB"},
}

func asBounds(t *testing.T, err error) *poolcfg.BoundsError {
	t.Helper()
	var be *poolcfg.BoundsError
	if !errors.As(err, &be) {
		t.Fatalf("err = %v (%T), want *BoundsError", err, err)
	}
	return be
}

func checkBoundsErr(t *testing.T, be *poolcfg.BoundsError, r boundsRow) {
	t.Helper()
	if be.Key != r.key || be.Min != r.min || be.Max != r.max || be.Unit != r.unit || be.Reason == "" {
		t.Errorf("BoundsError = %+v, want key %s range %s–%s %s", be, r.key, r.min, r.max, r.unit)
	}
	if !strings.Contains(be.Error(), r.key) {
		t.Errorf("Error() = %q does not name the key", be.Error())
	}
}

// TestBoundsEveryKey: each key's minimum and maximum are accepted, the first
// value past either end is refused with key, min, max and unit — and so is junk.
func TestBoundsEveryKey(t *testing.T) {
	if len(boundsTable) != len(poolcfg.Keys()) {
		t.Fatalf("bounds table covers %d keys, the set has %d", len(boundsTable), len(poolcfg.Keys()))
	}
	for _, r := range boundsTable {
		t.Run(r.key, func(t *testing.T) {
			for _, ok := range []string{r.min, r.max} {
				if _, err := poolcfg.Validate(r.key, ok, m16x48); err != nil {
					t.Errorf("Validate(%s) = %v, want accepted", ok, err)
				}
			}
			// "1.5" is a universal bad value for every integer key (not an
			// integer) but a legitimate float — skip it for the one key whose
			// value kind actually is a float.
			bads := []string{r.below, r.above, "junk", ""}
			if r.key != poolcfg.KeyPressureLoadFactor {
				bads = append(bads, "1.5")
			} else {
				bads = append(bads, "notafloat")
			}
			for _, bad := range bads {
				_, err := poolcfg.Validate(r.key, bad, m16x48)
				be := asBounds(t, err)
				checkBoundsErr(t, be, r)
				if be.Raw != bad {
					t.Errorf("Raw = %q, want %q", be.Raw, bad)
				}
			}
			// a Value carries the same range
			v, _ := poolcfg.Resolve(m16x48, nil, nil).Value(r.key)
			if v.Min != r.min || v.Max != r.max || v.Unit != r.unit {
				t.Errorf("Value range = %s–%s %s", v.Min, v.Max, v.Unit)
			}
		})
	}
}

func TestOffAcceptance(t *testing.T) {
	for _, k := range poolcfg.Keys() {
		_, err := poolcfg.Validate(k, "off", m16x48)
		wantOK := k == "profile.default.workers" || k == "profile.default.mem_mb" || k == "cmd.timeout"
		if (err == nil) != wantOK {
			t.Errorf("Validate(%s, off) = %v, want accepted=%v", k, err, wantOK)
		}
	}
}

func TestCanonicalForm(t *testing.T) {
	cases := map[[2]string]string{
		{"pool.workers", " 08 "}:          "8",
		{"cmd.timeout", "90m"}:            "1h30m0s",
		{"cmd.timeout", "OFF"}:            "off",
		{"profile.default.mem_mb", "Off"}: "off",
	}
	for in, want := range cases {
		got, err := poolcfg.Validate(in[0], in[1], m16x48)
		if err != nil || got != want {
			t.Errorf("Validate(%s, %q) = %q, %v; want %q", in[0], in[1], got, err, want)
		}
	}
}

func TestUnknownKey(t *testing.T) {
	if _, err := poolcfg.Validate("pool.cores", "3", m16x48); !errors.Is(err, poolcfg.ErrUnknownKey) {
		t.Errorf("Validate(unknown) = %v", err)
	}
	r := newResolver(t, openDB(t), m16x48, nil)
	if err := r.Set("pool.cores", "3", "api"); !errors.Is(err, poolcfg.ErrUnknownKey) {
		t.Errorf("Set(unknown) = %v", err)
	}
	if err := r.Unset("pool.cores", "api"); !errors.Is(err, poolcfg.ErrUnknownKey) {
		t.Errorf("Unset(unknown) = %v", err)
	}
	if err := r.Set("pool.workers", "junk", "api"); asBounds(t, err).Key != "pool.workers" {
		t.Errorf("Set(junk) = %v", err)
	}
}

func TestMemoryBoundsWithUnknownRAM(t *testing.T) {
	m := poolcfg.Machine{NumCPU: 8}
	if _, err := poolcfg.Validate("pool.mem_mb", "100000", m); err != nil {
		t.Errorf("unknown RAM refuses an explicit pool: %v", err)
	}
	if _, err := poolcfg.Validate("pool.workers", "9", m); err == nil {
		t.Error("pool.workers 9 accepted on 8 CPUs")
	}
}

// TestCrossFieldRule: a write that would leave a profile share above the
// effective pool is refused, the reason naming both keys; a contradiction
// already in force does not block an unrelated write.
func TestCrossFieldRule(t *testing.T) {
	db := openDB(t)
	r := newResolver(t, db, m16x48, nil)
	if err := r.Set("pool.workers", "10", "api"); err != nil {
		t.Fatal(err)
	}
	be := asBounds(t, r.Set("profile.phase.workers", "12", "api"))
	if be.Key != "profile.phase.workers" || !strings.Contains(be.Reason, "pool.workers") ||
		!strings.Contains(be.Reason, "profile.phase.workers") || be.Min != "1" || be.Max != "16" || be.Unit != "workers" {
		t.Errorf("share above pool: %+v", be)
	}
	if err := r.Set("profile.phase.workers", "10", "api"); err != nil {
		t.Errorf("share equal to pool refused: %v", err)
	}
	// lowering the pool under a stored share
	be = asBounds(t, r.Set("pool.workers", "9", "api"))
	if !strings.Contains(be.Reason, "profile.phase.workers (10) is above pool.workers (9)") {
		t.Errorf("pool below share: %+v", be)
	}
	// unsetting the pool hands it back to the floor: max(14, 2×4) = 14 ≥ 10
	if err := r.Unset("pool.workers", "api"); err != nil {
		t.Errorf("unset pool: %v", err)
	}
	// memory: the same rule
	if err := r.Set("pool.mem_mb", "8000", "api"); err != nil {
		t.Fatal(err)
	}
	be = asBounds(t, r.Set("profile.verify.mem_mb", "9000", "api"))
	if be.Key != "profile.verify.mem_mb" || !strings.Contains(be.Reason, "pool.mem_mb (8000)") || be.Unit != "MB" {
		t.Errorf("mem share above pool: %+v", be)
	}
	// Unset is checked too: a stored phase share of 16 fits a stored pool of 16,
	// but not the derived pool (max(14, 3 × 4) = 14) that unsetting it leaves
	if err := r.Set("pool.workers", "16", "api"); err != nil {
		t.Fatal(err)
	}
	if err := r.Set("profile.phase.workers", "16", "api"); err != nil {
		t.Fatal(err)
	}
	be = asBounds(t, r.Unset("pool.workers", "api"))
	if !strings.Contains(be.Reason, "profile.phase.workers (16) is above pool.workers (14)") {
		t.Errorf("unset under a stored share: %+v", be)
	}

	// a contradiction from the env: SWARMERY_TEST_WORKERS=8 against a pool of 6
	db2 := openDB(t)
	if _, err := db2.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES ('pool.workers', '6', 'x')`); err != nil {
		t.Fatal(err)
	}
	r2 := newResolver(t, db2, m16x48, map[string]string{"SWARMERY_TEST_WORKERS": "8"})
	if !hasWarning(r2.Effective(), "is above pool.workers") {
		t.Errorf("env contradiction not warned: %v", r2.Effective().Warnings)
	}
	if err := r2.Set("cmd.timeout", "45m", "api"); err != nil {
		t.Errorf("unrelated write blocked by an existing contradiction: %v", err)
	}
	if err := r2.Set("pool.workers", "7", "api"); err == nil {
		t.Error("a pool write that keeps the contradiction was accepted")
	}
	if err := r2.Set("pool.workers", "8", "api"); err != nil {
		t.Errorf("a pool write that resolves it was refused: %v", err)
	}
}

func TestBadOrigin(t *testing.T) {
	r := newResolver(t, openDB(t), m16x48, nil)
	if err := r.Set("pool.workers", "10", "cli"); err == nil {
		t.Error("origin cli accepted")
	}
	if err := r.Unset("pool.workers", ""); err == nil {
		t.Error("empty origin accepted")
	}
}
