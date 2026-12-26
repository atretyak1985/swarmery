package plancritic

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

var update = flag.Bool("update", false, "rewrite testdata/prompt.golden")

// SC-2, SC-3: the prompt names the plan dir and the root, the five-point limit
// and the closing json block, and carries the daemon-API rule.
func TestPromptGolden(t *testing.T) {
	got := BuildPrompt("/repo/p", "/repo/p/specs/007-widget", 7777)
	golden := filepath.Join("testdata", "prompt.golden")
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if got != string(want) {
		t.Errorf("prompt drifted from %s (run with -update after a deliberate change)\n--- got ---\n%s", golden, got)
	}
	for _, s := range []string{
		"/repo/p/specs/007-widget",
		"/repo/p",
		"five",
		"```json",
		`"not_checked"`,
		"## In plain words",
		verify.DaemonAPINotice(7777),
	} {
		if !strings.Contains(string(want), s) {
			t.Errorf("golden prompt lacks %q", s)
		}
	}
}

// The port the prompt's daemon rule names follows the argument.
func TestPromptDaemonPort(t *testing.T) {
	if p := BuildPrompt("/r", "/r/specs/001-a", 9123); !strings.Contains(p, verify.DaemonAPINotice(9123)) {
		t.Error("prompt does not carry the daemon notice for port 9123")
	}
}
