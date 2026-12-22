package runsettings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
)

func TestSources(t *testing.T) {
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
		"guard options":                    {user: `{"pluginConfigs":{"guard-pack@swarmery":{}}}`, project: project, want: ""},
		"other plugin's options":           {user: `{"pluginConfigs":{"swarmery-link@swarmery":{}}}`, project: project, want: ProjectSources},
		"env":                              {user: `{"env":{"A":"b"}}`, project: project, want: ""},
		"apiKeyHelper":                     {user: `{"apiKeyHelper":"x"}`, project: project, want: ""},
		"deny rules":                       {user: `{"permissions":{"deny":["Read(x)"]}}`, project: project, want: ""},
		"PreToolUse hook":                  {user: `{"hooks":{"PreToolUse":[]}}`, project: project, want: ""},
		"unreadable user settings":         {user: `{broken`, project: project, want: ""},
		"empty env and deny are no reason": {user: `{"env":{},"permissions":{"deny":[],"allow":["Read"]}}`, want: ProjectSources},
	} {
		t.Run(name, func(t *testing.T) {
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
			if got := Sources(claudeacct.Resolution{Account: "work", ConfigDir: config}, cwd, lent); got != tc.want {
				t.Errorf("Sources = %q, want %q", got, tc.want)
			}
		})
	}
}

// The default account is ~/.claude; an unbound project follows the daemon's own
// CLAUDE_CONFIG_DIR, and one bound to `default` does not.
func TestSourcesConfigDir(t *testing.T) {
	home, inherited := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", inherited)
	if err := os.WriteFile(filepath.Join(inherited, "settings.json"), []byte(`{"env":{"A":"b"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Sources(claudeacct.Resolution{}, t.TempDir(), ""); got != "" {
		t.Errorf("unbound: Sources = %q, want all tiers", got)
	}
	if got := Sources(claudeacct.Resolution{Account: "default"}, t.TempDir(), ""); got != ProjectSources {
		t.Errorf("default account: Sources = %q, want %q", got, ProjectSources)
	}
}
