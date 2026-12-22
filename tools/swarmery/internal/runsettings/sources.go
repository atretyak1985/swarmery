package runsettings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
)

// ProjectSources switches the user settings tier off for a headless run: the
// operator's personal plugins, their skill listings and their SessionStart
// output cost every run about 8k tokens (measured 2026-12-22, issue #794).
const ProjectSources = "project,local"

// guardPlugins ship the hooks that hold an unattended run back (core's
// phase-guard and deploy guard, guard-pack's isolation). A run must not lose
// one because it was enabled for the user and not for the project.
var guardPlugins = [...]string{"core", "guard-pack"}

// Sources returns the setting sources a phase, plan or planner run in cwd should
// load: ProjectSources, or "" (all tiers) when the user tier of res's account
// holds something the run depends on — authentication or env, deny rules,
// PreToolUse hooks, or a guard plugin (or its options) that neither the
// checkout nor the lent settings file states. A user file that exists and
// cannot be read keeps the tier: unknown is not evidence that nothing is there.
func Sources(res claudeacct.Resolution, cwd, lent string) string {
	dir := res.ConfigDir
	if dir == "" && res.Account == "" {
		dir = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".claude")
	}
	user, err := readTier(filepath.Join(dir, "settings.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return ProjectSources
	}
	if err != nil || user.runDependsOn(cwd, lent) {
		return ""
	}
	return ProjectSources
}

// tier is the part of a settings file Sources reads. It never logs a value.
type tier struct {
	EnabledPlugins map[string]json.RawMessage `json:"enabledPlugins"`
	PluginConfigs  map[string]json.RawMessage `json:"pluginConfigs"`
	Env            map[string]json.RawMessage `json:"env"`
	Hooks          map[string]json.RawMessage `json:"hooks"`
	Permissions    struct {
		Deny []json.RawMessage `json:"deny"`
	} `json:"permissions"`
	APIKeyHelper        string `json:"apiKeyHelper"`
	AWSAuthRefresh      string `json:"awsAuthRefresh"`
	AWSCredentialExport string `json:"awsCredentialExport"`
	GCPAuthRefresh      string `json:"gcpAuthRefresh"`
}

func readTier(path string) (tier, error) {
	var t tier
	b, err := os.ReadFile(path)
	if err != nil {
		return t, err
	}
	return t, json.Unmarshal(b, &t)
}

func (user tier) runDependsOn(cwd, lent string) bool {
	if user.APIKeyHelper != "" || user.AWSAuthRefresh != "" || user.AWSCredentialExport != "" ||
		user.GCPAuthRefresh != "" || len(user.Env) > 0 || len(user.Permissions.Deny) > 0 {
		return true
	}
	if _, ok := user.Hooks["PreToolUse"]; ok {
		return true
	}
	stated := map[string]bool{}
	files := []string{
		filepath.Join(cwd, ".claude", "settings.json"),
		filepath.Join(cwd, ".claude", "settings.local.json"),
	}
	if lent != "" {
		files = append(files, lent)
	}
	for _, f := range files {
		if p, err := readTier(f); err == nil {
			for id := range p.EnabledPlugins {
				stated[id] = true // an explicit false is the project's own decision
			}
		}
	}
	for _, guard := range guardPlugins {
		for id := range user.PluginConfigs {
			if strings.HasPrefix(id, guard+"@") {
				return true
			}
		}
		for id, on := range user.EnabledPlugins {
			if strings.HasPrefix(id, guard+"@") && string(on) != "false" && !stated[id] {
				return true
			}
		}
	}
	return false
}
