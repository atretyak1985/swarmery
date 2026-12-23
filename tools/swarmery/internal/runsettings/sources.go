package runsettings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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

// carriedOptions are the plugins whose user-level options still reach a run that
// skips the user tier: Claude Code reads pluginConfigs only there and from
// --settings, and these hold the operator's guard and dashboard choices.
var carriedOptions = [...]string{"core", "guard-pack", "swarmery-link"}

// carriedEnv is the one user-level variable a run can take along the same way: it
// picks a model and nothing else, so it is no reason to load the whole tier.
const carriedEnv = "CLAUDE_CODE_SUBAGENT_MODEL"

// Stack is which part of the operator's settings a run loads.
type Stack struct {
	Sources      string // --setting-sources; "" loads every tier
	SettingsFile string // --settings
	PromptFile   string // --append-system-prompt-file: the user CLAUDE.md, which leaves with the user tier
}

// ProjectStack decides the stack of a phase, plan or planner run in cwd, whose
// composed settings file is settingsFile ("" for none). The user tier of res's
// account is skipped, and its CLAUDE.md, carriedOptions and carriedEnv are handed
// over explicitly, unless the run depends on something else there: authentication
// or other env, deny rules, PreToolUse hooks, a guard plugin that neither the checkout
// nor settingsFile states, or instructions a single file cannot carry (rules,
// imports). A user file that exists and cannot be read keeps the tier: unknown
// is not evidence that nothing is there.
func ProjectStack(res claudeacct.Resolution, cwd, settingsFile string) Stack {
	all := Stack{SettingsFile: settingsFile}
	dir := res.ConfigDir
	if dir == "" && res.Account == "" {
		dir = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return all
		}
		dir = filepath.Join(home, ".claude")
	}
	prompt, ok := userInstructions(dir)
	if !ok {
		return all
	}
	if loadsAnyway(dir, cwd) {
		prompt = ""
	}
	user, err := readTier(filepath.Join(dir, "settings.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Stack{Sources: ProjectSources, SettingsFile: settingsFile, PromptFile: prompt}
	}
	if err != nil || user.runDependsOn(cwd, settingsFile) {
		return all
	}
	file, ok := user.carryOptions(settingsFile)
	if !ok {
		return all
	}
	return Stack{Sources: ProjectSources, SettingsFile: file, PromptFile: prompt}
}

// loadsAnyway reports whether Claude Code reads dir's CLAUDE.md in cwd without the
// user tier: it takes <parent>/.claude/CLAUDE.md of every folder above cwd as
// project instructions, so ~/.claude/CLAUDE.md reaches every run in a worktree
// under the home folder. Handing it over as well sent it twice (2026-12-23).
func loadsAnyway(dir, cwd string) bool {
	if filepath.Base(dir) != ".claude" {
		return false
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	rel, err := filepath.Rel(real(filepath.Dir(dir)), real(cwd))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// importRef matches an @path import of a CLAUDE.md, which Claude Code expands
// there and not in an appended system prompt.
var importRef = regexp.MustCompile(`(?m)(?:^|\s)@([^\s` + "`" + `]+)`)

// userInstructions returns the user CLAUDE.md in dir ("" when there is none or
// it is empty). ok is false when the instructions cannot travel as that one file.
func userInstructions(dir string) (path string, ok bool) {
	if rules, err := os.ReadDir(filepath.Join(dir, "rules")); len(rules) > 0 ||
		(err != nil && !errors.Is(err, fs.ErrNotExist)) {
		return "", false
	}
	path = filepath.Join(dir, "CLAUDE.md")
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", true
	}
	if err != nil {
		return "", false
	}
	for _, m := range importRef.FindAllStringSubmatch(string(b), -1) {
		ref := m[1]
		if rest, home := strings.CutPrefix(ref, "~/"); home {
			h, err := os.UserHomeDir()
			if err != nil {
				return "", false
			}
			ref = filepath.Join(h, rest)
		} else if !filepath.IsAbs(ref) {
			ref = filepath.Join(dir, ref)
		}
		if _, err := os.Stat(ref); err == nil {
			return "", false
		}
	}
	if strings.TrimSpace(string(b)) == "" {
		return "", true
	}
	return path, true
}

// carryOptions returns settingsFile with the user's carriedOptions and carriedEnv
// added where it states none of its own, or settingsFile itself when there is nothing
// to add. ok is false when the file cannot be read or written.
func (user tier) carryOptions(settingsFile string) (path string, ok bool) {
	out := map[string]any{}
	if settingsFile != "" {
		root, reason := claudeacct.ReadTrustedSettings(settingsFile)
		if reason != "" {
			return "", false
		}
		for k, v := range root {
			out[k] = v
		}
	}
	stated, isObject := out["pluginConfigs"].(map[string]any)
	if _, has := out["pluginConfigs"]; has && !isObject {
		return "", false
	}
	configs := make(map[string]any, len(stated)+len(carriedOptions))
	for id, v := range stated {
		configs[id] = v
	}
	for id, v := range user.PluginConfigs {
		if _, has := configs[id]; !has && isPlugin(id, carriedOptions[:]) {
			configs[id] = v
		}
	}
	env, isObject := out["env"].(map[string]any)
	if _, has := out["env"]; has && !isObject {
		return "", false
	}
	model, carryEnv := user.Env[carriedEnv]
	if _, has := env[carriedEnv]; has {
		carryEnv = false
	}
	if len(configs) == len(stated) && !carryEnv {
		return settingsFile, true
	}
	if len(configs) > 0 {
		out["pluginConfigs"] = configs
	}
	if carryEnv {
		merged := map[string]any{carriedEnv: model}
		for k, v := range env {
			merged[k] = v
		}
		out["env"] = merged
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", false
	}
	path = write(append(b, '\n'))
	return path, path != ""
}

// isPlugin reports whether id ("<plugin>@<marketplace>") names one of plugins.
func isPlugin(id string, plugins []string) bool {
	name, _, _ := strings.Cut(id, "@")
	return slices.Contains(plugins, name)
}

// tier is the part of a settings file ProjectStack reads. It never logs a value.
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

func (user tier) runDependsOn(cwd, settingsFile string) bool {
	for name := range user.Env {
		if name != carriedEnv {
			return true
		}
	}
	if user.APIKeyHelper != "" || user.AWSAuthRefresh != "" || user.AWSCredentialExport != "" ||
		user.GCPAuthRefresh != "" || len(user.Permissions.Deny) > 0 {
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
	if settingsFile != "" {
		files = append(files, settingsFile)
	}
	for _, f := range files {
		if p, err := readTier(f); err == nil {
			for id := range p.EnabledPlugins {
				stated[id] = true // an explicit false is the project's own decision
			}
		}
	}
	for id, on := range user.EnabledPlugins {
		if isPlugin(id, guardPlugins[:]) && string(on) != "false" && !stated[id] {
			return true
		}
	}
	return false
}
