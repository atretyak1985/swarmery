package phaserun

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
)

func TestSandboxForReadsTheFirstBlock(t *testing.T) {
	dir := t.TempDir()
	file := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	none := file("none.json", `{"name":"x"}`)
	on := file("on.json", `{"sandbox":{"enabled":true,"allowedDomains":["proxy.golang.org"]}}`)
	off := file("off.json", `{"sandbox":{"enabled":false}}`)
	bad := file("bad.json", `{"sandbox":{"enabled":"yes"}}`)

	if sb, err := sandboxFor([]string{filepath.Join(dir, "absent.json"), none, on}); err != nil || sb == nil || sb.AllowedDomains[0] != "proxy.golang.org" {
		t.Fatalf("on: %+v %v", sb, err)
	}
	if sb, err := sandboxFor([]string{off, on}); err != nil || sb != nil {
		t.Fatalf("off: %+v %v", sb, err)
	}
	if _, err := sandboxFor([]string{bad, on}); !errors.Is(err, ErrSandboxInvalid) {
		t.Fatalf("bad: %v", err)
	}
}

func TestClaudeRunner_Start_Sandbox(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	argFile := filepath.Join(t.TempDir(), "args")
	fakeClaude(t, argFile, "", 0)
	spec := RunSpec{Prompt: "p", SessionUUID: "u-sb", Cwd: t.TempDir(),
		Sandbox: &runsettings.Sandbox{Enabled: true}}
	if _, err := r0().Start(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(argFile)
	_, rest, ok := strings.Cut(string(raw), "--settings\n")
	if !ok {
		t.Fatalf("no --settings in %s", raw)
	}
	path, _, _ := strings.Cut(rest, "\n")
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), `"strictAllowlist": true`) {
		t.Fatalf("settings %s: %s %v", path, b, err)
	}

	// A settings file the sandbox cannot be added to: no process at all.
	if err := os.Remove(argFile); err != nil {
		t.Fatal(err)
	}
	spec.SettingsFile = filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(spec.SettingsFile, []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r0().Start(context.Background(), spec); err == nil {
		t.Fatal("the run started without its sandbox")
	}
	if _, err := os.Stat(argFile); err == nil {
		t.Fatal("claude was spawned")
	}
}
