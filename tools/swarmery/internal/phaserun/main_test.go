package phaserun

import (
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
)

// TestMain opts this package's tests out of the executor deny list, so the argv
// pins (runner_test.go) keep pinning the flags they were written for. The deny
// list itself is pinned by runner_deny_test.go, which sets the knob back to its
// default.
//
// It also clears every SWARMERY_ROUTE_* knob inherited from the environment.
// A phase verifier runs these tests from inside the daemon, whose process env
// carries the live routing mode (e.g. SWARMERY_ROUTE_PHASERUN=shadow plus a
// policy path); the route tests set exactly what they need via t.Setenv, so an
// inherited value only turns them red and the verdict inconclusive.
func TestMain(m *testing.M) {
	os.Setenv(claudeflags.AgentDenyEnv, "0")
	clearRouteEnv()
	os.Exit(m.Run())
}

// clearRouteEnv unsets every SWARMERY_ROUTE_* variable in the process env.
func clearRouteEnv() {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "SWARMERY_ROUTE_") {
			os.Unsetenv(name)
		}
	}
}
