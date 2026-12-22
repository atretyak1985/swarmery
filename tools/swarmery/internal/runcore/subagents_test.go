package runcore

import (
	"os"
	"slices"
	"testing"
)

func TestAgentRunEnvNamesTheSubagentModel(t *testing.T) {
	t.Setenv(subagentModelEnv, "") // restores the variable after the test
	os.Unsetenv(subagentModelEnv)
	want := subagentModelEnv + "=" + SubagentModel
	if got := AgentRunEnv(); !slices.Contains(got, want) {
		t.Errorf("AgentRunEnv() = %v, want %s in it", got, want)
	}
	t.Setenv(subagentModelEnv, "claude-opus-5-5")
	if got := AgentRunEnv(); slices.Contains(got, want) {
		t.Errorf("AgentRunEnv() = %v overrides the operator's own value", got)
	}
}
