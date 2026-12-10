package poolcfg_test

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
)

func strp(s string) *string { return &s }

func eqp(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// TestChangeLogSetUnset: Set and Unset write one row each with old and new
// stored and effective values; a no-op write writes none.
func TestChangeLogSetUnset(t *testing.T) {
	r := newResolver(t, openDB(t), m16x48, nil)
	steps := []struct {
		do   func() error
		rows int
	}{
		{func() error { return r.Set("pool.workers", "10", "api") }, 1},
		{func() error { return r.Set("pool.workers", "10", "api") }, 1},  // no-op
		{func() error { return r.Set("pool.workers", "010", "api") }, 1}, // canonical no-op
		{func() error { return r.Set("pool.workers", "12", "api") }, 2},
		{func() error { return r.Unset("pool.workers", "api") }, 3},
		{func() error { return r.Unset("pool.workers", "api") }, 3},     // nothing stored: no-op
		{func() error { return r.Set("pool.workers", "99", "api") }, 3}, // refused: no row
	}
	for i, s := range steps {
		err := s.do()
		if (err != nil) != (i == len(steps)-1) {
			t.Fatalf("step %d: err = %v", i, err)
		}
		log, err := r.Log(0)
		if err != nil {
			t.Fatal(err)
		}
		if len(log) != s.rows {
			t.Fatalf("step %d: %d log rows, want %d", i, len(log), s.rows)
		}
	}
	log, _ := r.Log(10)
	want := []poolcfg.Change{ // newest first
		{Key: "pool.workers", OldValue: strp("12"), NewValue: nil, OldEffective: "12", NewEffective: "14", Origin: "api"},
		{Key: "pool.workers", OldValue: strp("10"), NewValue: strp("12"), OldEffective: "10", NewEffective: "12", Origin: "api"},
		{Key: "pool.workers", OldValue: nil, NewValue: strp("10"), OldEffective: "14", NewEffective: "10", Origin: "api"},
	}
	for i, w := range want {
		g := log[i]
		if g.Key != w.Key || !eqp(g.OldValue, w.OldValue) || !eqp(g.NewValue, w.NewValue) ||
			g.OldEffective != w.OldEffective || g.NewEffective != w.NewEffective || g.Origin != w.Origin {
			t.Errorf("row %d = %+v (old %v new %v), want %+v", i, g, deref(g.OldValue), deref(g.NewValue), w)
		}
		if g.ChangedAt.IsZero() || g.ID == 0 {
			t.Errorf("row %d: id %d changed_at %v", i, g.ID, g.ChangedAt)
		}
	}
	if log[0].ID <= log[1].ID {
		t.Errorf("log not newest first: %d then %d", log[0].ID, log[1].ID)
	}
	if one, _ := r.Log(1); len(one) != 1 || one[0].ID != log[0].ID {
		t.Errorf("Log(1) = %+v", one)
	}
}

func deref(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// TestChangeLogEffectiveOfDerivedKey: the effective values logged are the ones
// in force, whatever their source — here an env value replaced by a stored one.
func TestChangeLogEffectiveOfDerivedKey(t *testing.T) {
	r := newResolver(t, openDB(t), m16x48, map[string]string{"SWARMERY_CMD_TIMEOUT": "off"})
	if err := r.Set("cmd.timeout", "45m", "api"); err != nil {
		t.Fatal(err)
	}
	log, _ := r.Log(5)
	if len(log) != 1 || log[0].OldEffective != "off" || log[0].NewEffective != "45m0s" || deref(log[0].NewValue) != "45m0s" {
		t.Errorf("log = %+v", log)
	}
}

func TestLogClosedDB(t *testing.T) {
	db := openDB(t)
	r := newResolver(t, db, m16x48, nil)
	db.Close()
	if _, err := r.Log(5); err == nil {
		t.Error("Log on a closed db succeeded")
	}
	if err := r.Set("pool.workers", "9", "api"); err == nil {
		t.Error("Set on a closed db succeeded")
	}
	if r.Effective().PoolWorkers != 14 {
		t.Errorf("a failed write republished the snapshot: pool %d", r.Effective().PoolWorkers)
	}
}

var extremeMachines = []poolcfg.Machine{
	{NumCPU: 2, RAMMB: 4096},
	{NumCPU: 16, RAMMB: 49152},
	{NumCPU: 128, RAMMB: 524288},
}

// TestRecommendedValidates: on the small, the reference and the huge machine
// the preset names sessions.max and all ten profile keys, and every value
// passes Validate.
func TestRecommendedValidates(t *testing.T) {
	need := []string{"sessions.max"}
	for _, k := range poolcfg.Kinds {
		need = append(need, poolcfg.ProfileWorkersKey(k), poolcfg.ProfileMemKey(k))
	}
	for _, m := range extremeMachines {
		for _, runs := range []string{"", "1", "64"} {
			snap := poolcfg.Resolve(m, nil, envOf(map[string]string{"SWARMERY_MAX_RUNS": runs}))
			rec := poolcfg.Recommend(m, snap)
			for _, k := range need {
				if _, ok := rec[k]; !ok {
					t.Errorf("%+v runs=%q: preset has no %s", m, runs, k)
				}
			}
			for k, v := range rec {
				if _, err := poolcfg.Validate(k, v, m); err != nil {
					t.Errorf("%+v runs=%q: %s=%s: %v", m, runs, k, v, err)
				}
			}
		}
	}
}

// TestRecommended16x48: lease.enabled defaults to true (Phase 4), so the
// preset uses the lease-sized sessions.max (phase-5-pressure-gate):
// clamp(floor(36864/4096), 2, 10) = 9. Workers stay the old per-session
// division (max(1, pool/sessions)); the lease zeroes them out at admission
// regardless of what the preset stores. Memory is an equal
// poolMemMB/sessions.max share across every kind.
func TestRecommended16x48(t *testing.T) {
	want := map[string]string{
		"sessions.max":                 "9",
		"pool.workers":                 "14",
		"pool.mem_mb":                  "36864",
		"profile.default.workers":      "1",
		"profile.default.mem_mb":       "4096",
		"profile.phase.workers":        "1",
		"profile.phase.mem_mb":         "4096",
		"profile.orchestrator.workers": "0",
		"profile.orchestrator.mem_mb":  "4096",
		"profile.verify.workers":       "1",
		"profile.verify.mem_mb":        "4096",
		"profile.planning.workers":     "0",
		"profile.planning.mem_mb":      "4096",
		// The TDD check: one worker by contract, the equal memory share.
		"profile.tdd.workers": "1",
		"profile.tdd.mem_mb":  "4096",
	}
	got := poolcfg.Recommend(m16x48, poolcfg.Resolve(m16x48, nil, nil))
	if len(got) != len(want) {
		t.Errorf("preset = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

// TestRecommendedLeaseSessions: the three machines the phase doc names,
// leases on — 48 GB → 36864/4096 = 9, ~16 GB → clamped down toward the
// floor of 2, 128 GiB → clamped at the ceiling of 10.
func TestRecommendedLeaseSessions(t *testing.T) {
	// m8x16 is not a clean binary 16 GiB: chosen so baseMemMB (0.75 × RAM)
	// lands just under the 2×4096 = 8192 MB boundary, giving floor() = 2
	// before the clamp even applies — the clamp exists for machines smaller
	// than this, not to force this one.
	m8x16 := poolcfg.Machine{NumCPU: 8, RAMMB: 16000}
	m32x128 := poolcfg.Machine{NumCPU: 32, RAMMB: 131072}
	cases := []struct {
		name string
		m    poolcfg.Machine
		want string
	}{
		{"16 cpu / 48 GB", m16x48, "9"},
		{"8 cpu / ~16 GB", m8x16, "2"},
		{"32 cpu / 128 GB", m32x128, "10"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := poolcfg.Recommend(c.m, poolcfg.Resolve(c.m, nil, nil))
			if got["sessions.max"] != c.want {
				t.Errorf("sessions.max = %q, want %q", got["sessions.max"], c.want)
			}
		})
	}
}

// TestRecommendedOldFormulaWithLeaseOff: with lease.enabled stored false the
// preset keeps the pre-phase-5 cap+1 formula and the pool-minus-light-kind
// memory shares, unaffected by the machine's RAM.
func TestRecommendedOldFormulaWithLeaseOff(t *testing.T) {
	stored := map[string]string{poolcfg.KeyLeaseEnabled: "false"}
	snap := poolcfg.Resolve(m16x48, stored, nil)
	got := poolcfg.Recommend(m16x48, snap)
	want := map[string]string{
		"sessions.max":                "5",
		"profile.default.workers":     "3",
		"profile.default.mem_mb":      "8960",
		"profile.orchestrator.mem_mb": "1024",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (lease off: old formula unchanged)", k, got[k], v)
		}
	}
}

// TestRecommendedIgnoresStoredCap: the preset divides by the env-level cap, so
// a stored sessions.max (the preset's own cap + 1 included) does not move it.
// This exercises the OLD (non-lease) formula specifically, so lease.enabled
// is stored false — with it on the preset would size sessions.max from RAM
// instead (TestRecommendedLeaseSessions covers that).
func TestRecommendedIgnoresStoredCap(t *testing.T) {
	stored := map[string]string{"sessions.max": "8", poolcfg.KeyLeaseEnabled: "false"}
	s := poolcfg.Resolve(m16x48, stored, envOf(map[string]string{"SWARMERY_MAX_RUNS": "3"}))
	if s.MaxSessions != 8 || s.EnvMaxSessions != 3 {
		t.Fatalf("MaxSessions %d EnvMaxSessions %d, want 8 / 3", s.MaxSessions, s.EnvMaxSessions)
	}
	if got := poolcfg.Recommend(m16x48, s); got["sessions.max"] != "4" || got["profile.phase.workers"] != "4" {
		t.Errorf("preset = %v, want sessions 4 and phase floor(14/3) = 4", got)
	}
	for _, junk := range []string{"", "junk"} {
		s = poolcfg.Resolve(m16x48, stored, envOf(map[string]string{"SWARMERY_MAX_RUNS": junk}))
		if s.EnvMaxSessions != 4 {
			t.Errorf("env %q: EnvMaxSessions %d, want 4", junk, s.EnvMaxSessions)
		}
	}
}

func TestRecommendedUnknownRAM(t *testing.T) {
	got := poolcfg.Recommend(poolcfg.Machine{NumCPU: 8}, poolcfg.Snapshot{MaxSessions: 4})
	for k := range got {
		if k == "pool.mem_mb" || k == "profile.phase.mem_mb" {
			t.Errorf("unknown RAM: preset carries %s", k)
		}
	}
	if got["profile.phase.workers"] != "1" || got["sessions.max"] != "5" {
		t.Errorf("unknown RAM preset = %v", got)
	}
}

// TestApplyRecommended: one transaction, origin preset, one log row per key
// that changed; on 16 CPUs / 48 GB the Dec 1 scenario fits both resources.
func TestApplyRecommended(t *testing.T) {
	for _, m := range extremeMachines {
		r := newResolver(t, openDB(t), m, nil)
		if err := r.ApplyRecommended(); err != nil {
			t.Fatalf("%+v: %v", m, err)
		}
		log, _ := r.Log(100)
		// 13 + the two profile.tdd keys the preset now names as well.
		if len(log) != 15 {
			t.Errorf("%+v: %d log rows, want 15", m, len(log))
		}
		for _, c := range log {
			if c.Origin != "preset" || c.OldValue != nil || c.NewValue == nil {
				t.Errorf("%+v: row %+v", m, c)
			}
		}
		if err := r.ApplyRecommended(); err != nil {
			t.Fatal(err)
		}
		if again, _ := r.Log(100); len(again) != len(log) {
			t.Errorf("%+v: re-apply logged %d rows", m, len(again)-len(log))
		}
	}

	r := newResolver(t, openDB(t), m16x48, nil)
	if err := r.Set("profile.verify.workers", "2", "api"); err != nil {
		t.Fatal(err)
	}
	if err := r.ApplyRecommended(); err != nil {
		t.Fatal(err)
	}
	s := r.Effective()
	// lease.enabled defaults to true: the preset sizes sessions.max from RAM
	// (phase-5-pressure-gate), 36864/4096 = 9 on this machine.
	if s.MaxSessions != 9 || s.PoolWorkers != 14 || s.PoolMemMB != 36864 || len(s.Warnings) != 0 {
		t.Errorf("after preset: cap %d pool %d/%d warnings %v", s.MaxSessions, s.PoolWorkers, s.PoolMemMB, s.Warnings)
	}
	orch, phase := s.Share("orchestrator"), s.Share("phase")
	if w := orch.Workers + 4*phase.Workers; w > s.PoolWorkers {
		t.Errorf("1 orchestrator + 4 phases = %d workers > pool %d", w, s.PoolWorkers)
	}
	if mb := orch.MemMB + 4*phase.MemMB; mb > s.PoolMemMB {
		t.Errorf("1 orchestrator + 4 phases = %d MB > pool %d", mb, s.PoolMemMB)
	}
	log, _ := r.Log(100)
	var verifyRow *poolcfg.Change
	for i := range log {
		if log[i].Key == "profile.verify.workers" && log[i].Origin == "preset" {
			verifyRow = &log[i]
		}
	}
	// The preset's own verify-worker formula with 9 sessions: max(1, 14/9) = 1.
	if verifyRow == nil || deref(verifyRow.OldValue) != "2" || deref(verifyRow.NewValue) != "1" ||
		verifyRow.OldEffective != "2" || verifyRow.NewEffective != "1" {
		t.Errorf("preset row for a key already stored = %+v", verifyRow)
	}
}
