package loadsim

import (
	"os"
	"testing"
)

// TestMain lets this test binary be a synthetic tree's sleeper (SpawnTree's
// default runs its own binary with SleeperEnv=1).
func TestMain(m *testing.M) {
	SleeperMain()
	os.Exit(m.Run())
}
