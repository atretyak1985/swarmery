package poolcfg

import (
	"maps"
	"strconv"
	"testing"
)

// TestRecommendedThisMachine is profiles.md's check: 16 cores / 48 GB / cap 4.
func TestRecommendedThisMachine(t *testing.T) {
	got := Recommended(m16, 4)
	want := map[string]string{
		KeySessionsMax:                      "5",
		KeyPoolWorkers:                      "14",
		KeyPoolMemMB:                        "36864",
		ProfileWorkersKey(KindDefault):      "3",
		ProfileMemKey(KindDefault):          "8960",
		ProfileWorkersKey(KindPhase):        "3",
		ProfileMemKey(KindPhase):            "8960",
		ProfileWorkersKey(KindOrchestrator): "0",
		ProfileMemKey(KindOrchestrator):     "1024",
		ProfileWorkersKey(KindPlanning):     "0",
		ProfileMemKey(KindPlanning):         "1024",
		ProfileWorkersKey(KindVerify):       "3",
		ProfileMemKey(KindVerify):           "9216",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("Recommended(16c/48GB, 4) =\n%v\nwant\n%v", got, want)
	}
	// One orchestrator and four phase runs fit both resources.
	atoi := func(k string) int { n, _ := strconv.Atoi(got[k]); return n }
	w := atoi(ProfileWorkersKey(KindOrchestrator)) + 4*atoi(ProfileWorkersKey(KindPhase))
	mb := atoi(ProfileMemKey(KindOrchestrator)) + 4*atoi(ProfileMemKey(KindPhase))
	if w > atoi(KeyPoolWorkers) || mb > atoi(KeyPoolMemMB) {
		t.Errorf("1 orchestrator + 4 phases = %d workers / %d MB, pool %s / %s", w, mb, got[KeyPoolWorkers], got[KeyPoolMemMB])
	}
	if LightKindMemMB != 1024 || LightKindWorkers != 0 {
		t.Error("light-kind constants moved without new evidence")
	}
}

// TestRecommendedValidates: every value passes Validate and the preset applies
// (cross-field rule included) on the small, this and the large machine.
func TestRecommendedValidates(t *testing.T) {
	for _, m := range []Machine{{NumCPU: 2, RAMMB: 4096}, m16, {NumCPU: 128, RAMMB: 512 << 10}} {
		rec := Recommended(m, 4)
		if len(rec) != 13 {
			t.Errorf("%+v: %d keys, want 13", m, len(rec))
		}
		for k, v := range rec {
			if canon, err := Validate(m, k, v); err != nil || canon != v {
				t.Errorf("%+v: %s = %s: %q, %v", m, k, v, canon, err)
			}
		}
		r := newTestResolver(t, m, nil)
		if err := r.ApplyRecommended(); err != nil {
			t.Errorf("%+v: apply: %v", m, err)
		}
		if s := r.Effective(); len(s.Warnings) != 0 {
			t.Errorf("%+v: warnings after preset: %v", m, s.Warnings)
		}
	}
	small := Recommended(Machine{NumCPU: 2, RAMMB: 4096}, 4)
	if small[ProfileWorkersKey(KindPhase)] != "1" || small[ProfileMemKey(KindPhase)] != "512" || small[KeyPoolWorkers] != "1" {
		t.Errorf("2c/4GB preset: %v", small)
	}
}

// TestRecommendedCap: the cap comes from the env or the default, never from a
// stored sessions.max, and is bounded at 64.
func TestRecommendedCap(t *testing.T) {
	if got := Recommended(m16, 0)[KeySessionsMax]; got != "5" {
		t.Errorf("cap 0 → %s, want the default's 5", got)
	}
	if got := Recommended(m16, 64)[KeySessionsMax]; got != "64" {
		t.Errorf("cap 64 → %s", got)
	}
	r := newTestResolver(t, m16, map[string]string{EnvMaxRuns: "2"})
	if err := r.Set(KeySessionsMax, "9", OriginAPI); err != nil {
		t.Fatal(err)
	}
	rec := r.Recommended()
	if rec[KeySessionsMax] != "3" || rec[ProfileWorkersKey(KindPhase)] != "7" {
		t.Errorf("env cap 2: %v", rec)
	}
}

func TestRecommendedUnknownRAM(t *testing.T) {
	rec := Recommended(Machine{NumCPU: 8}, 4)
	for _, k := range Kinds {
		if _, ok := rec[ProfileMemKey(k)]; ok {
			t.Errorf("memory key %s in a preset for unknown RAM", ProfileMemKey(k))
		}
	}
	if _, ok := rec[KeyPoolMemMB]; ok || rec[KeyPoolWorkers] != "6" {
		t.Errorf("unknown RAM preset: %v", rec)
	}
}
