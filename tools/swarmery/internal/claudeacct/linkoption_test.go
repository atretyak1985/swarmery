package claudeacct

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return root
}

func linkControl(root map[string]any) any {
	pc, _ := root["pluginConfigs"].(map[string]any)
	entry, _ := pc[linkPluginKey].(map[string]any)
	options, _ := entry["options"].(map[string]any)
	return options[linkControlOption]
}

// The option lands in the NAMED account's settings file, beside what was there,
// and the default account's file is not touched.
func TestEnableLinkControlWritesTheAccountsOwnSettings(t *testing.T) {
	home := fakeHome(t)
	work := filepath.Join(home, ".claude-work")
	mkdirs(t, filepath.Join(work, "projects"), filepath.Join(home, ".claude", "projects"))
	settings := filepath.Join(work, "settings.json")
	writeAt(t, settings, `{"model":"opus","pluginConfigs":{"other@x":{"options":{"a":1}}}}`+"\n")

	path, changed, err := EnableLinkControl("work")
	if err != nil || !changed || path != settings {
		t.Fatalf("EnableLinkControl = %q, %v, %v; want %q, true, nil", path, changed, err, settings)
	}
	root := readJSON(t, settings)
	if linkControl(root) != true {
		t.Fatalf("control = %v, want true", linkControl(root))
	}
	if root["model"] != "opus" || root["pluginConfigs"].(map[string]any)["other@x"] == nil {
		t.Fatalf("other keys were not kept: %v", root)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("the default account's settings were written (%v)", err)
	}

	// A second call finds it on and rewrites nothing.
	before, _ := os.ReadFile(settings)
	if _, changed, err := EnableLinkControl("work"); err != nil || changed {
		t.Fatalf("second call: changed = %v, err = %v; want false, nil", changed, err)
	}
	if after, _ := os.ReadFile(settings); string(after) != string(before) {
		t.Fatal("the file was rewritten although the option was already on")
	}
}

// "" is the default account, and a missing settings file is created.
func TestEnableLinkControlDefaultAccountCreatesTheFile(t *testing.T) {
	home := fakeHome(t)
	path, changed, err := EnableLinkControl("")
	want := filepath.Join(home, ".claude", "settings.json")
	if err != nil || !changed || path != want {
		t.Fatalf("EnableLinkControl = %q, %v, %v; want %q, true, nil", path, changed, err, want)
	}
	if linkControl(readJSON(t, want)) != true {
		t.Fatal("control is not on in the created file")
	}
}

// An explicit false is flipped; a value of the wrong type is refused and the
// file is left byte-identical.
func TestEnableLinkControlFlipsFalseAndRefusesWrongType(t *testing.T) {
	home := fakeHome(t)
	settings := filepath.Join(home, ".claude", "settings.json")
	writeAt(t, settings, `{"pluginConfigs":{"swarmery-link@swarmery":{"options":{"control":false,"swarm":true}}}}`+"\n")
	if _, changed, err := EnableLinkControl("default"); err != nil || !changed {
		t.Fatalf("flip: changed = %v, err = %v", changed, err)
	}
	root := readJSON(t, settings)
	if linkControl(root) != true {
		t.Fatal("control was not flipped to true")
	}

	bad := `{"pluginConfigs":{"swarmery-link@swarmery":"oops"}}` + "\n"
	writeAt(t, settings, bad)
	_, changed, err := EnableLinkControl("default")
	if err == nil || changed || !strings.Contains(err.Error(), "pluginConfigs.swarmery-link@swarmery") {
		t.Fatalf("wrong type: changed = %v, err = %v; want an error naming the key", changed, err)
	}
	if after, _ := os.ReadFile(settings); string(after) != bad {
		t.Fatal("the file changed although the write was refused")
	}
}

func TestEnableLinkControlRefusesInvalidAccountAndSymlink(t *testing.T) {
	home := fakeHome(t)
	if _, _, err := EnableLinkControl("../etc"); err == nil {
		t.Fatal("an invalid account key was accepted")
	}
	target := filepath.Join(home, "elsewhere.json")
	writeAt(t, target, "{}\n")
	mkdirs(t, filepath.Join(home, ".claude"))
	if err := os.Symlink(target, filepath.Join(home, ".claude", "settings.json")); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := EnableLinkControl(""); err == nil || changed {
		t.Fatalf("symlinked settings: changed = %v, err = %v; want a refusal", changed, err)
	}
	if raw, _ := os.ReadFile(target); string(raw) != "{}\n" {
		t.Fatal("the write went through the symlink")
	}
}
