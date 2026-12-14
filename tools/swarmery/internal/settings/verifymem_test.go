package settings_test

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

func TestRegistryListsVerifyMem(t *testing.T) {
	s, ok := settings.Lookup("SWARMERY_VERIFY_MEM_MB")
	if !ok {
		t.Fatal("SWARMERY_VERIFY_MEM_MB is not registered")
	}
	sess, _ := settings.Lookup("SWARMERY_SESSION_MEM_MB")
	if s.Type != sess.Type || s.Group != sess.Group || s.Kind != sess.Kind {
		t.Errorf("SWARMERY_VERIFY_MEM_MB = %+v, want the same type/group/kind as SWARMERY_SESSION_MEM_MB", s)
	}
	if s.PoolKey != "profile.verify.mem_mb" {
		t.Errorf("PoolKey = %q, want profile.verify.mem_mb", s.PoolKey)
	}
}
