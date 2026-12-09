package settings_test

// Pins the settings-registry README's AD-3 and AD-4 lists.
//
// AD-3: keys that name binaries, executable paths or directories the daemon
// executes from or trusts, plus network trust and credentials, are read-only in
// the dashboard. Editing one from a browser tab would turn a dashboard session
// into code execution or a trust change, so they stay env-only.
//
// AD-4: secrets are never returned — the UI shows only "set" or "unset".

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// dangerous is the AD-3 list, suffixes after SWARMERY_.
var dangerous = []string{
	"CLAUDE_BIN",
	"BIN_DIR",
	"NODE_DIR",
	"LAUNCH_PATH",
	"SPAWN_PATH",
	"PROBE_PROMPTFOO_BIN",
	"PROBE_SCRIPT",
	"SECRETS_DIR",
	"CREDENTIALS_DIR",
	"TRUSTED_ORIGINS",
	"PORT",
	"ONBOARD_ROOTS",
	"PROJECTS_ROOT",
	"PROJECTS_ROOTS",
	"WORKSPACE_ROOT",
	"SETTINGS_OVERLAYS",
	"STATUSLINE_SRC",
	"GITHUB_CLIENT_ID",
	"GITLAB_CLIENT_ID",
	"NOTIFY_URL",
	"DECIDE_URL",
	"AGENT_DENY_RULES",
	"GUARDS",
}

// secrets is the AD-4 list, suffixes after SWARMERY_.
var secrets = []string{
	"NOTIFY_TELEGRAM_CHAT",
	"USAGE_OAUTH",
}

func TestDangerous_ReadOnly(t *testing.T) {
	for _, k := range dangerous {
		env := "SWARMERY_" + k
		s, ok := settings.Lookup(env)
		if !ok {
			t.Errorf("%s: not registered", env)
			continue
		}
		if s.Env != env {
			t.Errorf("%s: resolved to %s — the AD-3 list needs an exact entry", env, s.Env)
		}
		if s.Editable {
			t.Errorf("%s: Editable = true; AD-3 keys stay env-only", env)
		}
	}
}

func TestDangerous_Secrets(t *testing.T) {
	for _, k := range secrets {
		env := "SWARMERY_" + k
		s, ok := settings.Lookup(env)
		if !ok {
			t.Errorf("%s: not registered", env)
			continue
		}
		if !s.Secret {
			t.Errorf("%s: Secret = false; AD-4 secrets show only set/unset", env)
		}
		if s.Default != "" {
			t.Errorf("%s: a secret has no printable default, got %q", env, s.Default)
		}
	}
}
