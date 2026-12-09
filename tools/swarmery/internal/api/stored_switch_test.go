package api

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/sysedit"
)

// TestStoredSwitch_AutoProvision: a stored switch reaches autoProvisionEnabled.
func TestStoredSwitch_AutoProvision(t *testing.T) {
	settingstest.Switch(t, "SWARMERY_AUTOPROVISION", autoProvisionEnabled)
}

// TestStoredSwitch_MemoryReadOnly: a stored read-only switch reaches the memory
// editor's kill switch — on freezes it, off leaves it writable.
func TestStoredSwitch_MemoryReadOnly(t *testing.T) {
	settingstest.Switch(t, sysedit.EnvReadOnly, memoryReadOnly)
}
