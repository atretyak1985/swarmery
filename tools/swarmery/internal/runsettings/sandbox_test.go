package runsettings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestSandboxFrom(t *testing.T) {
	cases := []struct {
		name, raw   string
		found, fail bool
	}{
		{"no block", `{"name":"x"}`, false, false},
		{"broken file without a block", `{"name":`, false, false},
		{"broken file with a block fails closed", `{"sandbox":{"enabled":true},`, true, true},
		{"wrong type fails closed", `{"sandbox":"on"}`, true, true},
		{"good", `{"sandbox":{"enabled":true,"allowedDomains":["*.npmjs.org"],"allowWrite":["~/.npm","/tmp/b"]}}`, true, false},
		{"home itself", `{"sandbox":{"enabled":true,"allowWrite":["~/"]}}`, true, true},
		{"root", `{"sandbox":{"enabled":true,"allowWrite":["/"]}}`, true, true},
		{"climbs out", `{"sandbox":{"enabled":true,"allowWrite":["~/a/../.."]}}`, true, true},
		{"relative", `{"sandbox":{"enabled":true,"allowWrite":["cache"]}}`, true, true},
		{"every host", `{"sandbox":{"enabled":true,"allowedDomains":["*"]}}`, true, true},
		{"a URL", `{"sandbox":{"enabled":true,"allowedDomains":["https://a.example"]}}`, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, found, err := SandboxFrom([]byte(c.raw))
			if found != c.found || (err != nil) != c.fail {
				t.Fatalf("found=%v err=%v", found, err)
			}
		})
	}
}

func TestWithSandboxKeepsTheRestOfTheFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	base := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(base, []byte(`{"enabledPlugins":{"core@swarmery":true},"permissions":{"deny":["Bash(rm *)"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := WithSandbox(base, Sandbox{Enabled: true, AllowedDomains: []string{"proxy.golang.org"}, AllowWrite: []string{"~/c"}, AllowLocalBinding: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got, want map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{
		"enabledPlugins":{"core@swarmery":true},
		"permissions":{"deny":["Bash(rm *)"],"blockWritesOutsideWorkingDirectories":true},
		"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"enableWeakerNetworkIsolation":false,
			"network":{"strictAllowlist":true,"allowedDomains":["proxy.golang.org"],"allowLocalBinding":true},
			"filesystem":{"allowWrite":["~/c"]}}}`), &want); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" { // the user's temp folder is added there
		fs := got["sandbox"].(map[string]any)["filesystem"].(map[string]any)
		fs["allowWrite"] = fs["allowWrite"].([]any)[:1]
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s", b)
	}
}

func TestWithSandboxRefusesAnUnreadableBase(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	base := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(base, []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if path, err := WithSandbox(base, Sandbox{Enabled: true}); err == nil {
		t.Fatalf("got %s, want an error", path)
	}
}
