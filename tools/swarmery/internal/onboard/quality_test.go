package onboard

import (
	"os"
	"path/filepath"
	"testing"
)

// D-1: a NEWLY onboarded project starts with `"quality": {"level": "auto"}` in
// its project.json skeleton. An existing project.json is never given one — not
// by attach (kept or restored from its backup), not by a pack toggle — so a
// project that predates the setting keeps behaving exactly as it did.
func TestNewProjectGetsQualityAuto(t *testing.T) {
	cfg := baseConfig(t)
	if _, err := Run(cfg); err != nil {
		t.Fatalf("Run: %v", err)
	}
	project := readJSON(t, filepath.Join(cfg.ProjectDir, ".claude", "project.json"))
	q, ok := project["quality"].(map[string]any)
	if !ok {
		t.Fatalf("quality = %#v, want an object in a new project's skeleton", project["quality"])
	}
	if q["level"] != "auto" {
		t.Fatalf("quality.level = %#v, want auto", q["level"])
	}
}

func TestAttachExistingProjectGainsNoQuality(t *testing.T) {
	dir := t.TempDir()
	claude := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	pj := filepath.Join(claude, "project.json")
	current := `{"name": "demo", "enabledPacks": ["iot-pack"]}`
	if err := os.WriteFile(pj, []byte(current), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Attach(AttachConfig{ProjectDir: dir, WorkspaceRoot: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if _, has := readJSON(t, pj)["quality"]; has {
		t.Fatal("attach added a quality key to an existing project.json")
	}
	if _, err := TogglePlugin(dir, "web-pack", true); err != nil {
		t.Fatal(err)
	}
	if _, has := readJSON(t, pj)["quality"]; has {
		t.Fatal("a pack toggle added a quality key to an existing project.json")
	}
}

func TestAttachRestoredProjectGainsNoQuality(t *testing.T) {
	dir := t.TempDir()
	claude := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	pj := filepath.Join(claude, "project.json")
	if err := os.WriteFile(pj+".bak", []byte(`{"name": "demo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Attach(AttachConfig{ProjectDir: dir, WorkspaceRoot: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if _, has := readJSON(t, pj)["quality"]; has {
		t.Fatal("a project.json restored from its backup gained a quality key")
	}
}
