package settings_test

import (
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
)

// SC-8 (plan 101, AD-10): one live, editable switch turns the plan critic's
// automatic start off; with nothing set it is on, and docs/settings.md lists it.
func TestPlanningCriticSetting_SC8(t *testing.T) {
	const env = "SWARMERY_PLANNING_CRITIC"
	spec, ok := settings.Lookup(env)
	if !ok {
		t.Fatalf("%s is not a registered setting", env)
	}
	if spec.Type != settings.TypeBool || spec.Kind != settings.KindDaemon {
		t.Errorf("%s: type=%q kind=%q, want a daemon bool", env, spec.Type, spec.Kind)
	}
	if spec.Default != "true" {
		t.Errorf("%s Default = %q, want %q", env, spec.Default, "true")
	}
	if spec.Reload != settings.ReloadLive || !spec.Editable {
		t.Errorf("%s: reload=%q editable=%v, want live and editable (no restart)", env, spec.Reload, spec.Editable)
	}
	settingstest.UnsetEnv(t, env)
	settings.SetDefault(nil)
	if !settings.Bool(env) {
		t.Errorf("settings.Bool(%s) with nothing set = false, want on by default", env)
	}
	doc, err := os.ReadFile("../../docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "| `"+env+"` |") {
		t.Errorf("docs/settings.md has no row for %s", env)
	}
}
