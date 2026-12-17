package onboard

import (
	"os"
	"path/filepath"
	"testing"
)

// SC-14: attaching a never-onboarded dir scaffolds the same service tree as Run
// and writes nothing under the workspace root.
func TestAttach_SC14_CarvesTheServiceTreeNotTheWorkspaceRoot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-app")
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	wsRoot := t.TempDir()

	if _, err := Attach(AttachConfig{ProjectDir: dir, WorkspaceRoot: wsRoot}); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"working", "archive", "sessions", "logs", "metrics"} {
		if fi, err := os.Stat(filepath.Join(dir, ".swarmery", "workspace", sub)); err != nil || !fi.IsDir() {
			t.Errorf("service dir %s missing (err=%v)", sub, err)
		}
	}
	if entries, _ := os.ReadDir(wsRoot); len(entries) != 0 {
		t.Errorf("attach wrote under the workspace root: %v", entries)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil || string(raw) != ".swarmery/\n" {
		t.Errorf(".gitignore = %q (err=%v), want the .swarmery/ entry", raw, err)
	}
}
