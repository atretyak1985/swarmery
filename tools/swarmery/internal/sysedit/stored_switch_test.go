package sysedit

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
)

// TestStoredSwitch_ReadOnly: a stored read-only switch reaches the kill switch
// with the meaning it was stored with — on refuses writes, off allows them.
func TestStoredSwitch_ReadOnly(t *testing.T) {
	settingstest.Switch(t, EnvReadOnly, readonly)
}
