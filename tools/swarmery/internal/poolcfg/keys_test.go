package poolcfg

import (
	"slices"
	"testing"
)

func TestKeysClosedSet(t *testing.T) {
	want := []string{
		"sessions.max", "pool.workers", "pool.mem_mb", "cmd.timeout",
		"override.max_workers", "override.max_mem_mb",
		"profile.default.workers", "profile.default.mem_mb",
		"profile.phase.workers", "profile.phase.mem_mb",
		"profile.orchestrator.workers", "profile.orchestrator.mem_mb",
		"profile.verify.workers", "profile.verify.mem_mb",
		"profile.planning.workers", "profile.planning.mem_mb",
	}
	if got := Keys(); !slices.Equal(got, want) {
		t.Fatalf("Keys() = %v\nwant %v", got, want)
	}
	for _, k := range want {
		if !Known(k) {
			t.Errorf("Known(%q) = false", k)
		}
	}
	for _, k := range []string{"", "pool", "profile.default", "profile.other.workers", "sessions.MAX"} {
		if Known(k) {
			t.Errorf("Known(%q) = true", k)
		}
	}
}

func TestEnvForms(t *testing.T) {
	want := map[string]string{
		KeySessionsMax:                      "SWARMERY_MAX_RUNS",
		KeyPoolWorkers:                      "SWARMERY_POOL_WORKERS",
		KeyPoolMemMB:                        "SWARMERY_POOL_MEM_MB",
		KeyCmdTimeout:                       "SWARMERY_CMD_TIMEOUT",
		ProfileWorkersKey(KindDefault):      "SWARMERY_TEST_WORKERS",
		ProfileMemKey(KindDefault):          "SWARMERY_SESSION_MEM_MB",
		KeyOverrideMaxWorkers:               "",
		KeyOverrideMaxMemMB:                 "",
		ProfileWorkersKey(KindPhase):        "",
		ProfileMemKey(KindOrchestrator):     "",
		ProfileWorkersKey(KindVerify):       "",
		ProfileMemKey(KindPlanning):         "",
		ProfileWorkersKey(KindPlanning):     "",
		ProfileMemKey(KindVerify):           "",
		ProfileMemKey(KindPhase):            "",
		ProfileWorkersKey(KindOrchestrator): "",
	}
	for k, env := range want {
		if got := EnvVar(k); got != env {
			t.Errorf("EnvVar(%s) = %q, want %q", k, got, env)
		}
	}
}

func TestOffOnlyWhereAllowed(t *testing.T) {
	m := Machine{NumCPU: 16, RAMMB: 49152}
	offOK := map[string]bool{
		KeyCmdTimeout:                  true,
		ProfileWorkersKey(KindDefault): true,
		ProfileMemKey(KindDefault):     true,
	}
	for _, k := range Keys() {
		got, err := Validate(m, k, "OFF")
		if offOK[k] {
			if err != nil || got != "off" {
				t.Errorf("Validate(%s, OFF) = %q, %v; want off", k, got, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("Validate(%s, off) accepted", k)
		}
	}
}
