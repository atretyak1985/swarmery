package onboard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func baseConfig(t *testing.T) Config {
	t.Helper()
	root := t.TempDir()
	return Config{
		Slug:          "acme-app",
		ProjectDir:    filepath.Join(root, "project"),
		WorkspaceRoot: filepath.Join(root, "workspace"),
	}
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("invalid JSON in %s: %v", path, err)
	}
	return out
}

func TestRunCreatesSettingsProjectAndWorkspace(t *testing.T) {
	cfg := baseConfig(t)
	cfg.Packs = []string{"web-pack"}

	res, err := Run(cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Steps) == 0 {
		t.Fatal("expected step log, got none")
	}

	settings := readJSON(t, filepath.Join(cfg.ProjectDir, ".claude", "settings.json"))
	enabled, ok := settings["enabledPlugins"].(map[string]any)
	if !ok {
		t.Fatalf("enabledPlugins missing/wrong type: %#v", settings["enabledPlugins"])
	}
	if enabled["core@swarmery"] != true {
		t.Error("core@swarmery not enabled")
	}
	if enabled["web-pack@swarmery"] != true {
		t.Error("web-pack@swarmery not enabled")
	}
	env := settings["env"].(map[string]any)
	if env["AGENT_PROJECT"] != "acme-app" {
		t.Errorf("AGENT_PROJECT = %v, want acme-app", env["AGENT_PROJECT"])
	}
	if env["AGENT_WORKSPACE_ROOT"] != cfg.WorkspaceRoot {
		t.Errorf("AGENT_WORKSPACE_ROOT = %v, want %v", env["AGENT_WORKSPACE_ROOT"], cfg.WorkspaceRoot)
	}

	// The statusline is opt-in: a default onboard must neither wire the
	// settings key nor deploy the scripts.
	if _, ok := settings["statusLine"]; ok {
		t.Error("statusLine wired without --statusline-src (must be opt-in)")
	}
	if _, err := os.Stat(filepath.Join(cfg.ProjectDir, ".claude", "statusline")); !os.IsNotExist(err) {
		t.Error(".claude/statusline deployed without --statusline-src (must be opt-in)")
	}

	project := readJSON(t, filepath.Join(cfg.ProjectDir, ".claude", "project.json"))
	if project["name"] != "acme-app" {
		t.Errorf("project name = %v, want acme-app", project["name"])
	}
	packs, ok := project["enabledPacks"].([]any)
	if !ok || len(packs) != 1 || packs[0] != "web-pack" {
		t.Errorf("enabledPacks = %#v, want [web-pack]", project["enabledPacks"])
	}

	// Service tree, inside the project (SC-14).
	for _, sub := range []string{"wiki", "workspace/working", "workspace/archive", "workspace/sessions", "workspace/logs", "workspace/metrics"} {
		p := filepath.Join(cfg.ProjectDir, ".swarmery", sub)
		if info, err := os.Stat(p); err != nil || !info.IsDir() {
			t.Errorf("expected service dir %s", p)
		}
	}
	// Neither the frozen plans/ tree (issue #188) nor specs/ (plans live in the
	// project's own specs/ now) is scaffolded in the service tree.
	for _, sub := range []string{"plans", "specs"} {
		if _, err := os.Stat(filepath.Join(cfg.ProjectDir, ".swarmery", "workspace", sub)); !os.IsNotExist(err) {
			t.Errorf("workspace/%s must not be scaffolded", sub)
		}
	}
	// Nothing lands under the separate workspace root any more — no namespace,
	// no overlay pin.
	if _, err := os.Stat(cfg.WorkspaceRoot); !os.IsNotExist(err) {
		t.Errorf("onboarding wrote the workspace root %s (err=%v)", cfg.WorkspaceRoot, err)
	}
}

func TestRunIsIdempotentAndNeverOverwrites(t *testing.T) {
	cfg := baseConfig(t)
	if _, err := Run(cfg); err != nil {
		t.Fatalf("first Run: %v", err)
	}

	// Mutate settings.json — a second run must NOT clobber it.
	settingsPath := filepath.Join(cfg.ProjectDir, ".claude", "settings.json")
	sentinel := []byte(`{"hand":"edited"}`)
	if err := os.WriteFile(settingsPath, sentinel, 0o644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	// A file the operator left in the service tree survives a re-run.
	notePath := filepath.Join(cfg.ProjectDir, ".swarmery", "workspace", "logs", "note.md")
	if err := os.WriteFile(notePath, []byte("keep me"), 0o644); err != nil {
		t.Fatalf("write note: %v", err)
	}

	res, err := Run(cfg)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	got, _ := os.ReadFile(settingsPath)
	if string(got) != string(sentinel) {
		t.Errorf("second Run overwrote existing settings.json: %s", got)
	}
	if gotNote, _ := os.ReadFile(notePath); string(gotNote) != "keep me" {
		t.Errorf("second Run touched a file in the service tree: %q", gotNote)
	}
	// The step log should acknowledge the skip.
	var skipped bool
	for _, s := range res.Steps {
		if contains(s, "settings.json exists") {
			skipped = true
		}
	}
	if !skipped {
		t.Errorf("expected skip note in steps, got %v", res.Steps)
	}
}

func TestValidateRejectsBadInput(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
	}{
		{"empty slug", Config{ProjectDir: "/p", WorkspaceRoot: "/w"}},
		{"non-kebab slug", Config{Slug: "Acme_App", ProjectDir: "/p", WorkspaceRoot: "/w"}},
		{"unknown pack", Config{Slug: "acme", Packs: []string{"nope-pack"}, ProjectDir: "/p", WorkspaceRoot: "/w"}},
		{"missing project dir", Config{Slug: "acme", WorkspaceRoot: "/w"}},
		{"missing workspace root", Config{Slug: "acme", ProjectDir: "/p"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := Validate(tc.cfg); err == nil {
				t.Errorf("expected error for %s", tc.name)
			}
		})
	}
}

// Passing StatuslineSrc is the explicit opt-in: the scripts are deployed AND
// settings.json gains the statusLine wiring pointing at the deployed copy.
func TestRunStatuslineOptIn(t *testing.T) {
	cfg := baseConfig(t)
	cfg.StatuslineSrc = statuslineSrc(t)

	if _, err := Run(cfg); err != nil {
		t.Fatalf("Run: %v", err)
	}

	for _, name := range []string{"statusline.sh", "fetch-fable-usage.sh"} {
		if _, err := os.Stat(filepath.Join(cfg.ProjectDir, ".claude", "statusline", name)); err != nil {
			t.Errorf("%s not deployed: %v", name, err)
		}
	}
	settings := readJSON(t, filepath.Join(cfg.ProjectDir, ".claude", "settings.json"))
	sl, ok := settings["statusLine"].(map[string]any)
	if !ok {
		t.Fatalf("statusLine not wired: %#v", settings["statusLine"])
	}
	if cmd, _ := sl["command"].(string); !contains(cmd, "statusline/statusline.sh") {
		t.Errorf("statusLine.command = %v, want the deployed script", sl["command"])
	}
}

func TestRunEmptyPacksProducesEmptyArray(t *testing.T) {
	cfg := baseConfig(t)
	if _, err := Run(cfg); err != nil {
		t.Fatalf("Run: %v", err)
	}
	project := readJSON(t, filepath.Join(cfg.ProjectDir, ".claude", "project.json"))
	packs, ok := project["enabledPacks"].([]any)
	if !ok {
		t.Fatalf("enabledPacks not an array: %#v", project["enabledPacks"])
	}
	if len(packs) != 0 {
		t.Errorf("enabledPacks = %#v, want []", packs)
	}
}

// carveWorkspace needs the project dir; an empty one is refused rather than
// scaffolding .swarmery/ in the process cwd.
func TestCarveWorkspaceRequiresAProjectDir(t *testing.T) {
	if err := carveWorkspace(" ", &Result{}); err == nil {
		t.Fatal("expected carveWorkspace to refuse an empty project dir")
	}
}

// carveWorkspace reports a .gitignore change as a step, so the operator sees
// the edit to a tracked file; outside a repository there is none to report.
func TestCarveWorkspaceReportsTheGitignoreStep(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	res := &Result{}
	if err := carveWorkspace(dir, res); err != nil {
		t.Fatal(err)
	}
	var reported bool
	for _, s := range res.Steps {
		if contains(s, ".gitignore") {
			reported = true
		}
	}
	if !reported {
		t.Errorf("expected a .gitignore step, got %v", res.Steps)
	}

	plain := t.TempDir()
	res = &Result{}
	if err := carveWorkspace(plain, res); err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Steps {
		if contains(s, ".gitignore") {
			t.Errorf("a .gitignore step outside a repository: %v", res.Steps)
		}
	}
	if _, err := os.Stat(filepath.Join(plain, ".gitignore")); !os.IsNotExist(err) {
		t.Errorf(".gitignore written outside a repository: %v", err)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
