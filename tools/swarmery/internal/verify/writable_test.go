package verify

import (
	"context"
	"strings"
	"testing"
)

// The test-writer stage (internal/phaserun/testwriter.go) spawns through this
// runner with Writable set: on its explicit allow-list the edit tools are no
// longer denied — a deny rule beats any allow rule, so leaving them would make
// every Write(<glob>) rule dead — and its own denials still travel as the one
// flag. Its effort is the executor's, not the verifier's knob.
func TestClaudeRunner_WritableAllowListLiftsTheEditDenial(t *testing.T) {
	clearPermissionKnobs(t)
	fakeClaudeRunner(t, `echo "$@" > "$PWD/args.txt"; exit 0`)

	cwd := t.TempDir()
	if _, err := (ClaudeRunner{}).Run(context.Background(), RunSpec{
		Prompt: "write tests", SessionUUID: "u-tw", Cwd: cwd, Writable: true, Effort: "high",
		AllowedTools:    []string{"Read", "Write(**/*_test.go)", "Edit(**/*_test.go)", "Bash(go test*)"},
		DisallowedTools: []string{"Read(./.swarmery/plan/**)"},
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	argv := readArgs(t, cwd)
	for _, want := range []string{"--permission-mode dontAsk", "Write(**/*_test.go)", "Edit(**/*_test.go)",
		"--disallowedTools Read(./.swarmery/plan/**)", "--effort high"} {
		if !strings.Contains(argv, want) {
			t.Errorf("argv %q lacks %q", argv, want)
		}
	}
	if strings.Contains(argv, "Edit,Write,MultiEdit,NotebookEdit") {
		t.Errorf("argv %q still denies the edit tools to a writable spawn", argv)
	}
}

// Writable without an allow-list is ignored: lifting the denial on the open
// fallback mode would hand bypassPermissions every edit tool.
func TestClaudeRunner_WritableWithoutAllowListStaysReadOnly(t *testing.T) {
	clearPermissionKnobs(t)
	fakeClaudeRunner(t, `echo "$@" > "$PWD/args.txt"; exit 0`)

	cwd := t.TempDir()
	if _, err := (ClaudeRunner{}).Run(context.Background(), RunSpec{
		Prompt: "x", SessionUUID: "u-tw2", Cwd: cwd, Writable: true,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if argv := readArgs(t, cwd); !strings.Contains(argv, "--disallowedTools Edit,Write,MultiEdit,NotebookEdit") {
		t.Errorf("argv %q dropped the edit denial without an allow-list", argv)
	}
}
