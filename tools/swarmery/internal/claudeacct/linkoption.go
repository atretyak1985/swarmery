package claudeacct

// The swarmery-link mod's `control` option, switched on from the dashboard.
//
// Claude Code reads a plugin's options from USER settings (and --settings)
// only, so the option belongs in the settings.json of the config dir the
// session's account runs under. A machine with several accounts has one such
// file per account, and an option set in one is invisible to sessions of
// another — which is why the write is keyed by account, never by "~/.claude".

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
)

const (
	// linkPluginKey is the mod's key under pluginConfigs when it is installed
	// from the marketplace.
	linkPluginKey = "swarmery-link@swarmery"
	// linkControlOption is the option that starts the mod's command loop.
	linkControlOption = "control"
)

// EnableLinkControl sets pluginConfigs["swarmery-link@swarmery"].options.control
// to true in the user settings of account ("" is the default account) and
// returns the file it is set in. changed is false when it was already on, and
// then nothing is written. Every other key in the file is kept as it was.
//
// The write goes through the binding writer's own read and write halves: a
// symlink, an unparseable file or one the trusted loader would refuse is left
// untouched and reported, and the first rewrite keeps the original as .bak. A
// pluginConfigs entry of the wrong JSON type is refused rather than replaced.
func EnableLinkControl(account string) (path string, changed bool, err error) {
	account = strings.TrimSpace(account)
	if account == "" {
		account = ingest.DefaultAccount
	}
	dir, err := accountConfigDir(account)
	if err != nil {
		return "", false, err
	}
	path = filepath.Join(dir, "settings.json")
	raw, root, existed, err := readSettings(path)
	if err != nil {
		return path, false, err
	}
	options, err := childObject(root, path, "pluginConfigs", linkPluginKey, "options")
	if err != nil {
		return path, false, err
	}
	if on, _ := options[linkControlOption].(bool); on {
		return path, false, nil
	}
	options[linkControlOption] = true
	if err := writeSettings(path, raw, root, existed); err != nil {
		return path, false, err
	}
	return path, true, nil
}

// accountConfigDir is where account's config dir actually is: the directory
// discovery found for it, or the canonical location for one not found.
func accountConfigDir(account string) (string, error) {
	for _, a := range DiscoverWithDefault() {
		if a.Key == account {
			return a.ConfigDir, nil
		}
	}
	return ConfigDirFor(account)
}

// childObject walks root down keys, creating each missing object on the way,
// and returns the innermost one. A key that holds anything but an object is an
// error naming it: overwriting it would drop whatever the operator put there.
func childObject(root map[string]any, path string, keys ...string) (map[string]any, error) {
	cur := root
	for i, k := range keys {
		v, ok := cur[k]
		if !ok || v == nil {
			next := map[string]any{}
			cur[k] = next
			cur = next
			continue
		}
		next, isObject := v.(map[string]any)
		if !isObject {
			return nil, fmt.Errorf("%s: %s is not a JSON object — aborting without writing; fix it and retry",
				path, strings.Join(keys[:i+1], "."))
		}
		cur = next
	}
	return cur, nil
}
