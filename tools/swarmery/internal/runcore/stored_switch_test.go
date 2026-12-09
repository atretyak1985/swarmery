package runcore

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
)

// TestStoredSwitch_ScrubVCSTokens: a stored switch reaches scrubVCSTokens with
// the meaning it was stored with — on strips the token, off keeps the env.
func TestStoredSwitch_ScrubVCSTokens(t *testing.T) {
	settingstest.Switch(t, ScrubVCSTokensEnv, func() bool {
		return len(scrubVCSTokens([]string{"GH_TOKEN=x"})) == 0
	})
}

// TestStoredSwitch_PreflightPing: a stored switch reaches preflightPingEnabled.
func TestStoredSwitch_PreflightPing(t *testing.T) {
	settingstest.Switch(t, PreflightPingEnv, preflightPingEnabled)
}
