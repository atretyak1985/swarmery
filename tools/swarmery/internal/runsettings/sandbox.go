package runsettings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
)

// Sandbox is the `sandbox` block of a project's .claude/project.json: the project
// asks for its phase runs to be held in by the operating system. The field names
// are Claude Code's own.
type Sandbox struct {
	Enabled bool `json:"enabled"`
	// AllowedDomains are the only hosts a command can reach.
	AllowedDomains []string `json:"allowedDomains"`
	// AllowWrite are the paths outside the worktree a command may write to:
	// absolute or ~/, typically the build and package caches.
	AllowWrite []string `json:"allowWrite"`
	// AllowLocalBinding lets a command on macOS listen on a port and reach
	// localhost: tests with a local server need it.
	AllowLocalBinding bool `json:"allowLocalBinding"`
	// EnableWeakerNetworkIsolation lets Go tools on macOS verify TLS certificates,
	// which module downloads need. It opens a system service that could carry data out.
	EnableWeakerNetworkIsolation bool `json:"enableWeakerNetworkIsolation"`
}

// SandboxFrom reads the block from a project.json. found is false when the file
// has none. A block that cannot be read is an error, never "no sandbox": the
// project asked to be held in, and a typo must not quietly let its runs out.
func SandboxFrom(raw []byte) (sb Sandbox, found bool, err error) {
	var doc struct {
		Sandbox *Sandbox `json:"sandbox"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		if strings.Contains(string(raw), `"sandbox"`) {
			return Sandbox{}, true, err
		}
		return Sandbox{}, false, nil
	}
	if doc.Sandbox == nil {
		return Sandbox{}, false, nil
	}
	return *doc.Sandbox, true, doc.Sandbox.validate()
}

func (sb Sandbox) validate() error {
	for _, p := range sb.AllowWrite {
		rest, home := strings.CutPrefix(p, "~/")
		clean := filepath.Clean("/" + rest)
		if (!home && !filepath.IsAbs(p)) || clean == "/" || strings.Contains(p, "..") {
			return fmt.Errorf("allowWrite %q: want a directory given as /path or ~/path, not the whole disk or home", p)
		}
	}
	for _, d := range sb.AllowedDomains {
		if d == "" || d == "*" || strings.ContainsAny(d, "/: ") {
			return fmt.Errorf("allowedDomains %q: want a host name such as registry.npmjs.org or *.example.com", d)
		}
	}
	return nil
}

// WithSandbox returns settingsFile ("" for none) with the sandbox added: shell
// commands write only inside the worktree, the temp folder and AllowWrite and
// reach only AllowedDomains, and the file tools refuse to write outside the
// worktree. Nothing can step out of it: a run in bypassPermissions could
// otherwise retry a refused command without the sandbox, or connect anywhere.
//
// It is a guard against mistakes and stray instructions, not a hard boundary:
// hooks, MCP servers and WebFetch run outside it, and most files stay readable.
//
// Unlike Compose it does return an error, and the caller must not start the run
// without the file.
func WithSandbox(settingsFile string, sb Sandbox) (string, error) {
	out := map[string]any{}
	if settingsFile != "" {
		root, reason := claudeacct.ReadTrustedSettings(settingsFile)
		if reason != "" {
			return "", fmt.Errorf("settings file %s: %s", settingsFile, reason)
		}
		for k, v := range root {
			out[k] = v
		}
	}
	permissions := map[string]any{}
	if stated, has := out["permissions"]; has {
		m, ok := stated.(map[string]any)
		if !ok {
			return "", fmt.Errorf("settings file %s: permissions is not an object", settingsFile)
		}
		for k, v := range m {
			permissions[k] = v
		}
	}
	permissions["blockWritesOutsideWorkingDirectories"] = true
	out["permissions"] = permissions
	allowWrite := append([]string{}, sb.AllowWrite...)
	if runtime.GOOS == "darwin" {
		// Claude Code gives a command its own $TMPDIR; Apple's git and compiler
		// wrappers still write a cache to the user's temp folder and fail without it.
		if tmp, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
			allowWrite = append(allowWrite, tmp)
		}
	}
	out["sandbox"] = map[string]any{
		"enabled":                      true,
		"failIfUnavailable":            true,
		"allowUnsandboxedCommands":     false,
		"enableWeakerNetworkIsolation": sb.EnableWeakerNetworkIsolation,
		"network": map[string]any{
			"strictAllowlist":   true,
			"allowedDomains":    append([]string{}, sb.AllowedDomains...),
			"allowLocalBinding": sb.AllowLocalBinding,
		},
		"filesystem": map[string]any{
			"allowWrite": allowWrite,
		},
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	path := write(append(b, '\n'))
	if path == "" {
		return "", errors.New("the settings file could not be written")
	}
	return path, nil
}
