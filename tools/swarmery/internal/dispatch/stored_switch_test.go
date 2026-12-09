package dispatch

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
)

// TestStoredSwitch_MicroPlans: a stored switch reaches microPlansEnabled.
func TestStoredSwitch_MicroPlans(t *testing.T) {
	settingstest.Switch(t, microPlansEnv, microPlansEnabled)
}
