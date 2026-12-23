package runsettings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
)

func TestProjectStackSources(t *testing.T) {
	const project = `{"enabledPlugins":{"core@swarmery":true,"guard-pack@swarmery":true}}`
	for name, tc := range map[string]struct {
		user, project, lent string
		want                string
	}{
		"no user settings":                 {project: project, want: ProjectSources},
		"personal plugins only":            {user: `{"model":"opus","enabledPlugins":{"superpowers@x":true},"hooks":{"Stop":[]}}`, want: ProjectSources},
		"guard stated by the project":      {user: `{"enabledPlugins":{"guard-pack@swarmery":true}}`, project: project, want: ProjectSources},
		"guard stated by the lent file":    {user: `{"enabledPlugins":{"core@swarmery":true}}`, lent: project, want: ProjectSources},
		"guard switched off by project":    {user: `{"enabledPlugins":{"core@swarmery":true}}`, project: `{"enabledPlugins":{"core@swarmery":false}}`, want: ProjectSources},
		"guard off for the user":           {user: `{"enabledPlugins":{"guard-pack@swarmery":false}}`, want: ProjectSources},
		"guard only the user enables":      {user: `{"enabledPlugins":{"guard-pack@swarmery":true}}`, project: `{"enabledPlugins":{"core@swarmery":true}}`, want: ""},
		"guard options":                    {user: `{"pluginConfigs":{"guard-pack@swarmery":{}}}`, project: project, want: ProjectSources},
		"unreadable lent file":             {user: `{"pluginConfigs":{"guard-pack@swarmery":{}}}`, project: project, lent: `{broken`, want: ""},
		"env":                              {user: `{"env":{"A":"b"}}`, project: project, want: ""},
		"env with only the subagent model": {user: `{"env":{"CLAUDE_CODE_SUBAGENT_MODEL":"m"}}`, project: project, want: ProjectSources},
		"env with the model and more":      {user: `{"env":{"CLAUDE_CODE_SUBAGENT_MODEL":"m","A":"b"}}`, project: project, want: ""},
		"apiKeyHelper":                     {user: `{"apiKeyHelper":"x"}`, project: project, want: ""},
		"deny rules":                       {user: `{"permissions":{"deny":["Read(x)"]}}`, project: project, want: ""},
		"PreToolUse hook":                  {user: `{"hooks":{"PreToolUse":[]}}`, project: project, want: ""},
		"unreadable user settings":         {user: `{broken`, project: project, want: ""},
		"empty env and deny are no reason": {user: `{"env":{},"permissions":{"deny":[],"allow":["Read"]}}`, want: ProjectSources},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(runDirEnv, t.TempDir())
			config, cwd := t.TempDir(), t.TempDir()
			put := func(path, body string) string {
				if body == "" {
					return ""
				}
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			put(filepath.Join(config, "settings.json"), tc.user)
			put(filepath.Join(cwd, ".claude", "settings.json"), tc.project)
			lent := put(filepath.Join(t.TempDir(), "lent.json"), tc.lent)
			if got := ProjectStack(claudeacct.Resolution{Account: "work", ConfigDir: config}, cwd, lent).Sources; got != tc.want {
				t.Errorf("Sources = %q, want %q", got, tc.want)
			}
		})
	}
}

// The default account is ~/.claude; an unbound project follows the daemon's own
// CLAUDE_CONFIG_DIR, and one bound to `default` does not.
func TestProjectStackConfigDir(t *testing.T) {
	home, inherited := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", inherited)
	if err := os.WriteFile(filepath.Join(inherited, "settings.json"), []byte(`{"env":{"A":"b"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ProjectStack(claudeacct.Resolution{}, t.TempDir(), "").Sources; got != "" {
		t.Errorf("unbound: Sources = %q, want all tiers", got)
	}
	if got := ProjectStack(claudeacct.Resolution{Account: "default"}, t.TempDir(), "").Sources; got != ProjectSources {
		t.Errorf("default account: Sources = %q, want %q", got, ProjectSources)
	}
}

// What leaves with the user tier and the run still needs is handed over: the
// user CLAUDE.md, the options of core, guard-pack and swarmery-link, and the
// subagent model.
func TestProjectStackCarriesInstructionsAndOptions(t *testing.T) {
	t.Setenv(runDirEnv, t.TempDir())
	config := t.TempDir()
	put := func(path, body string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	put(filepath.Join(config, "settings.json"),
		`{"env":{"CLAUDE_CODE_SUBAGENT_MODEL":"m"},"pluginConfigs":{"guard-pack@s":{"options":{"isolation":false}},"swarmery-link@s":{"options":{"control":true}},"other@x":{"options":{"key":"private"}}}}`)
	md := put(filepath.Join(config, "CLAUDE.md"), "Write to me@example.com about @missing/file.md\n")
	lent := put(filepath.Join(t.TempDir(), "lent.json"),
		`{"hooks":{"Stop":[]},"pluginConfigs":{"guard-pack@s":{"options":{"isolation":true}}}}`)
	res := claudeacct.Resolution{Account: "work", ConfigDir: config}

	got := ProjectStack(res, t.TempDir(), lent)
	if got.Sources != ProjectSources || got.PromptFile != md {
		t.Errorf("stack = %+v, want %q and the user CLAUDE.md", got, ProjectSources)
	}
	b, err := os.ReadFile(got.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	var file, want map[string]any
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	// The lent file wins where it speaks; another plugin's options stay out.
	if err := json.Unmarshal([]byte(`{"env":{"CLAUDE_CODE_SUBAGENT_MODEL":"m"},"hooks":{"Stop":[]},"pluginConfigs":{"guard-pack@s":{"options":{"isolation":true}},"swarmery-link@s":{"options":{"control":true}}}}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(file, want) {
		t.Errorf("settings = %s, want %v", b, want)
	}

	// Instructions one file cannot carry keep every tier, and the file as it was.
	all := Stack{SettingsFile: lent}
	put(filepath.Join(config, "extra.md"), "more")
	put(md, "Rules: @extra.md\n")
	if got := ProjectStack(res, t.TempDir(), lent); got != all {
		t.Errorf("import: stack = %+v, want %+v", got, all)
	}
	put(md, "Rules\n")
	put(filepath.Join(config, "rules", "go.md"), "more")
	if got := ProjectStack(res, t.TempDir(), lent); got != all {
		t.Errorf("rules dir: stack = %+v, want %+v", got, all)
	}
}

// A worktree under the home folder gets ~/.claude/CLAUDE.md from Claude Code
// itself; handing it over too sent it twice.
func TestProjectStackDoesNotSendInstructionsTwice(t *testing.T) {
	home := t.TempDir()
	config, inside := filepath.Join(home, ".claude"), filepath.Join(home, "wt", "p")
	for _, d := range []string{config, inside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	md := filepath.Join(config, "CLAUDE.md")
	if err := os.WriteFile(md, []byte("Rules\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := claudeacct.Resolution{Account: "work", ConfigDir: config}
	if got := ProjectStack(res, inside, ""); got.Sources != ProjectSources || got.PromptFile != "" {
		t.Errorf("under the home folder: stack = %+v, want no prompt file", got)
	}
	if got := ProjectStack(res, t.TempDir(), ""); got.PromptFile != md {
		t.Errorf("elsewhere: prompt file = %q, want %q", got.PromptFile, md)
	}
}
