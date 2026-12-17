package settings_test

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
)

// SC-3, SC-4: the staged wizard — and with it the spec and plan stage
// prompts — is what a planner gets by default: SWARMERY_PLANNING_STAGES is
// registered with Default "true", and with nothing set it reads as on.
func TestPlanningStagesDefaultOn_SC3_SC4(t *testing.T) {
	const env = "SWARMERY_PLANNING_STAGES"
	spec, ok := settings.Lookup(env)
	if !ok {
		t.Fatalf("%s is not a registered setting", env)
	}
	if spec.Default != "true" {
		t.Errorf("%s Default = %q, want %q", env, spec.Default, "true")
	}
	settingstest.UnsetEnv(t, env)
	settings.SetDefault(nil)
	if !settings.Bool(env) {
		t.Errorf("settings.Bool(%s) with nothing set = false, want on by default", env)
	}
}
