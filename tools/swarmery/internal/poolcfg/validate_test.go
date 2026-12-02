package poolcfg

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var m16 = Machine{NumCPU: 16, RAMMB: 49152}

// TestBoundsEveryKey: each key's minimum and maximum pass, one step outside
// either is refused with a *BoundsError carrying key, min, max and unit.
func TestBoundsEveryKey(t *testing.T) {
	want := map[string][2]string{
		KeySessionsMax:                      {"1", "64"},
		KeyPoolWorkers:                      {"1", "16"},
		KeyPoolMemMB:                        {"512", "49152"},
		KeyCmdTimeout:                       {"1m0s", "24h0m0s"},
		KeyOverrideMaxWorkers:               {"1", "16"},
		KeyOverrideMaxMemMB:                 {"512", "49152"},
		ProfileWorkersKey(KindDefault):      {"1", "16"},
		ProfileWorkersKey(KindPhase):        {"1", "16"},
		ProfileWorkersKey(KindVerify):       {"1", "16"},
		ProfileWorkersKey(KindOrchestrator): {"0", "16"},
		ProfileWorkersKey(KindPlanning):     {"0", "16"},
	}
	for _, k := range Kinds {
		want[ProfileMemKey(k)] = [2]string{"256", "49152"}
	}
	if len(want) != len(Keys()) {
		t.Fatalf("table covers %d keys, closed set has %d", len(want), len(Keys()))
	}
	for _, k := range Keys() {
		s := specByKey[k]
		lo, hi := s.bounds(m16)
		if got := [2]string{s.format(parsed{n: lo}), s.format(parsed{n: hi})}; got != want[k] {
			t.Errorf("%s bounds = %v, want %v", k, got, want[k])
		}
		step := int64(1)
		if s.typ == typeDuration {
			step = int64(time.Second)
		}
		for _, ok := range []int64{lo, hi} {
			raw := s.format(parsed{n: ok})
			if got, err := Validate(m16, k, raw); err != nil || got != raw {
				t.Errorf("Validate(%s, %s) = %q, %v", k, raw, got, err)
			}
		}
		for _, bad := range []int64{lo - step, hi + step} {
			raw := s.format(parsed{n: bad})
			_, err := Validate(m16, k, raw)
			var be *BoundsError
			if !errors.As(err, &be) {
				t.Errorf("Validate(%s, %s) = %v, want *BoundsError", k, raw, err)
				continue
			}
			if be.Key != k || be.Raw != raw || be.Min != want[k][0] || be.Max != want[k][1] || be.Unit == "" || be.Reason != "out of range" {
				t.Errorf("Validate(%s, %s) error = %+v", k, raw, be)
			}
			if msg := be.Error(); !strings.Contains(msg, k) || !strings.Contains(msg, be.Max) {
				t.Errorf("error text %q lacks key or max", msg)
			}
		}
	}
}

func TestValidateJunkAndUnknown(t *testing.T) {
	if _, err := Validate(m16, "pool.cores", "4"); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("unknown key: %v", err)
	}
	cases := map[string]string{
		KeySessionsMax:               "four",
		KeyPoolMemMB:                 "16g",
		KeyCmdTimeout:                "30",
		ProfileMemKey(KindPhase):     "",
		ProfileWorkersKey(KindPhase): "1.5",
	}
	for k, raw := range cases {
		_, err := Validate(m16, k, raw)
		var be *BoundsError
		if !errors.As(err, &be) || be.Key != k || be.Min == "" || be.Max == "" || be.Unit == "" || be.Reason == "out of range" {
			t.Errorf("Validate(%s, %q) = %v", k, raw, err)
		}
	}
	// A count past 32 bits is out of range, not malformed.
	if _, err := Validate(m16, KeyPoolMemMB, "99999999999"); err == nil {
		t.Error("Validate(pool.mem_mb, 99999999999) accepted")
	} else if be := (*BoundsError)(nil); !errors.As(err, &be) || be.Reason != "out of range" {
		t.Errorf("Validate(pool.mem_mb, 99999999999) = %v; want out of range", err)
	}
	// Canonical forms: whitespace, case and duration spelling normalise.
	for _, c := range []struct{ key, raw, want string }{
		{KeySessionsMax, " 05 ", "5"},
		{KeyCmdTimeout, "90m", "1h30m0s"},
		{KeyCmdTimeout, "Off", "off"},
	} {
		if got, err := Validate(m16, c.key, c.raw); err != nil || got != c.want {
			t.Errorf("Validate(%s, %q) = %q, %v; want %q", c.key, c.raw, got, err, c.want)
		}
	}
}

// TestUnknownRAMBounds: with RAM unknown an explicit memory value can still be
// written.
func TestUnknownRAMBounds(t *testing.T) {
	m := Machine{NumCPU: 8}
	if _, err := Validate(m, KeyPoolMemMB, "65536"); err != nil {
		t.Errorf("pool.mem_mb on unknown RAM: %v", err)
	}
}

func TestCrossFieldRule(t *testing.T) {
	r := newTestResolver(t, m16, nil)
	if err := r.Set(KeyPoolWorkers, "10", OriginAPI); err != nil {
		t.Fatal(err)
	}
	err := r.Set(ProfileWorkersKey(KindPhase), "12", OriginAPI)
	var be *BoundsError
	if !errors.As(err, &be) || be.Key != ProfileWorkersKey(KindPhase) || be.Raw != "12" ||
		!strings.Contains(be.Reason, "profile.phase.workers") || !strings.Contains(be.Reason, "pool.workers") {
		t.Fatalf("share above pool: %v", err)
	}
	if err := r.Set(ProfileWorkersKey(KindPhase), "10", OriginAPI); err != nil {
		t.Fatalf("share equal to pool: %v", err)
	}
	// Shrinking the pool under a stored share blames the pool key.
	err = r.Set(KeyPoolWorkers, "8", OriginAPI)
	if !errors.As(err, &be) || be.Key != KeyPoolWorkers || !strings.Contains(be.Reason, "profile.phase.workers") {
		t.Fatalf("pool below share: %v", err)
	}
	// So does an unset that drops the pool back to a smaller default.
	if err := r.Set(KeyPoolMemMB, "40000", OriginAPI); err != nil {
		t.Fatal(err)
	}
	if err := r.Set(ProfileMemKey(KindVerify), "38000", OriginAPI); err != nil {
		t.Fatal(err)
	}
	err = r.Unset(KeyPoolMemMB, OriginAPI)
	if !errors.As(err, &be) || be.Key != KeyPoolMemMB || !strings.Contains(be.Reason, "profile.verify.mem_mb") {
		t.Fatalf("unset under share: %v", err)
	}
	if got := r.Effective().PoolWorkers; got != 10 {
		t.Errorf("refused writes changed the snapshot: pool %d", got)
	}
}

// TestCrossFieldExistingContradiction: an env share above an env pool is a
// warning, and an unrelated write is still accepted.
func TestCrossFieldExistingContradiction(t *testing.T) {
	env := map[string]string{EnvPoolWorkers: "4", EnvTestWorkers: "6"}
	r := newTestResolver(t, m16, env)
	s := r.Effective()
	if !hasWarning(s, "contradictory settings: profile.default.workers (6) would exceed pool.workers (4)") {
		t.Errorf("warnings = %v", s.Warnings)
	}
	if err := r.Set(KeyCmdTimeout, "10m", OriginAPI); err != nil {
		t.Errorf("unrelated write refused: %v", err)
	}
	// A write that worsens the existing contradiction is refused, not exempted.
	var be *BoundsError
	if err := r.Set(ProfileWorkersKey(KindPhase), "16", OriginAPI); !errors.As(err, &be) {
		t.Errorf("worsening write accepted: %v", err)
	}
}

func TestOrigins(t *testing.T) {
	r := newTestResolver(t, m16, nil)
	if err := r.Set(KeySessionsMax, "5", "cli"); !errors.Is(err, ErrUnknownOrigin) {
		t.Errorf("Set origin cli: %v", err)
	}
	if err := r.Unset(KeySessionsMax, ""); !errors.Is(err, ErrUnknownOrigin) {
		t.Errorf("Unset empty origin: %v", err)
	}
	if err := r.Unset("nope", OriginAPI); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("Unset unknown key: %v", err)
	}
	if err := r.Set("nope", "1", OriginAPI); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("Set unknown key: %v", err)
	}
}
