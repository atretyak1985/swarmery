package phaserun

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A phase run has no use for the account's claude.ai connectors, and they are
// both cost and reach: the child is told not to load them.
func TestStartKeepsConnectorsOut(t *testing.T) {
	const name = "ENABLE_CLAUDEAI_MCP_SERVERS"
	outFile := filepath.Join(t.TempDir(), "env.txt")
	script := filepath.Join(t.TempDir(), "fakeclaude.sh")
	body := "#!/bin/sh\nprintf '%s' \"${" + name + "-ABSENT}\" > \"" + outFile + "\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SWARMERY_CLAUDE_BIN", script)
	t.Setenv(name, "")
	os.Unsetenv(name)
	if _, err := r0().Start(context.Background(), RunSpec{Prompt: "p", SessionUUID: "u", Cwd: t.TempDir()}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "false" {
		t.Errorf("child saw %s=%q, want false", name, got)
	}
}
