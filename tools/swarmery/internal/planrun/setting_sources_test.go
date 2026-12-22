package planrun

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An agent the operator picked may exist only in their user tier, and --agent
// dies on a name the session cannot see: that run keeps every tier.
func TestClaudeRunner_Start_PickedAgentKeepsTheUserTier(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	md := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(md), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(md, []byte("rules"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	for agent, trimmed := range map[string]bool{"tech-lead": true, "core:tech-lead": true, "my-agent": false} {
		argFile := filepath.Join(t.TempDir(), "args")
		fakeClaudeArgs(t, argFile)
		if _, err := (ClaudeRunner{Timeout: 30 * time.Second}).Start(context.Background(), RunSpec{
			Prompt: "run plan", SessionUUID: "u-agent", Cwd: t.TempDir(), Agent: agent,
		}); err != nil {
			t.Fatalf("%s: Start: %v", agent, err)
		}
		raw, err := os.ReadFile(argFile)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(raw), "--setting-sources\nproject,local\n"); got != trimmed {
			t.Errorf("%s: --setting-sources project,local passed = %v, want %v", agent, got, trimmed)
		}
		if got := strings.Contains(string(raw), "--append-system-prompt-file\n"+md+"\n"); got != trimmed {
			t.Errorf("%s: user CLAUDE.md handed over = %v, want %v", agent, got, trimmed)
		}
	}
}
