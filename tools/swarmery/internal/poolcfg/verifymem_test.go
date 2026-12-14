package poolcfg_test

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
)

// SWARMERY_VERIFY_MEM_MB is the env form of profile.verify.mem_mb: it sizes the
// verifier's session, and only the verifier's.
func TestVerifyMemEnvSizesTheVerifyProfileOnly(t *testing.T) {
	getenv := func(k string) string {
		if k == "SWARMERY_VERIFY_MEM_MB" {
			return "12288"
		}
		return ""
	}
	base := poolcfg.Resolve(m16x48, nil, nil)
	snap := poolcfg.Resolve(m16x48, nil, getenv)
	if got := snap.Profiles[poolcfg.KindVerify].MemMB; got != 12288 {
		t.Fatalf("verify profile = %d MB, want 12288", got)
	}
	for _, k := range []string{poolcfg.KindDefault, poolcfg.KindPhase, poolcfg.KindOrchestrator} {
		if got, want := snap.Profiles[k].MemMB, base.Profiles[k].MemMB; got != want {
			t.Errorf("%s profile = %d MB, want the session budget %d", k, got, want)
		}
	}
	if env, err := poolcfg.EnvVar(poolcfg.ProfileMemKey(poolcfg.KindVerify)); err != nil || env != "SWARMERY_VERIFY_MEM_MB" {
		t.Fatalf("EnvVar(profile.verify.mem_mb) = %q, %v", env, err)
	}
}
