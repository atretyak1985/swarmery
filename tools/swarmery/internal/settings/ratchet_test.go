package settings_test

// The ratchet: every SWARMERY_* token the daemon's non-test Go code names must
// have a registry entry, and every registry entry must still be named by some
// code. A new knob added without a line in spec.go fails here, naming the token
// and the file that reads it; a knob deleted from the code without its entry
// fails here too, so the registry (and the docs generated from it) never list
// a setting nothing reads.
//
// It scans the same text the plan's inventory grep does
// (`grep -rhoE 'SWARMERY_[A-Z0-9_]+' cmd internal --include=*.go
// --exclude=*_test.go`), comments included: a token a comment names is a
// setting someone documented, and the registry is where its documentation
// belongs. The registry's own package and its doc generator are skipped — they
// name every token by construction and would satisfy the stale check alone.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

var tokenRE = regexp.MustCompile(`SWARMERY_[A-Z0-9_]+`)

// scanRoots are walked relative to this package's directory.
var scanRoots = []string{"../../cmd", "../../internal"}

// skipDirs name every token by construction.
var skipDirs = []string{"../../internal/settings", "../../cmd/settingsdoc"}

// codeTokens returns token → first file that names it.
func codeTokens(t *testing.T) map[string]string {
	t.Helper()
	skip := make(map[string]bool, len(skipDirs))
	for _, d := range skipDirs {
		skip[filepath.Clean(d)] = true
	}
	out := map[string]string{}
	for _, root := range scanRoots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if skip[filepath.Clean(path)] {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			// retired.go names variables nothing reads any more, to report them.
			if filepath.Base(path) == "retired.go" {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, tok := range tokenRE.FindAllString(string(b), -1) {
				if _, seen := out[tok]; !seen {
					out[tok] = path
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	if len(out) < 100 {
		t.Fatalf("found only %d SWARMERY_* tokens under %v — the walk is broken, not the registry", len(out), scanRoots)
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestRatchet_EveryTokenRegistered fails naming each token the code reads with
// no exact registry entry. A family prefix (SWARMERY_LINT_) does not excuse a
// literal member (SWARMERY_LINT_MIN_DOCS_SECTION): a name the code spells out is a knob
// of its own and gets its own line.
func TestRatchet_EveryTokenRegistered(t *testing.T) {
	exact := map[string]bool{}
	for _, s := range settings.All() {
		exact[s.Env] = true
	}
	tokens := codeTokens(t)
	for _, tok := range sortedKeys(tokens) {
		if !exact[tok] {
			t.Errorf("%s (read in %s) has no entry in internal/settings/spec.go — register it", tok, tokens[tok])
			continue
		}
		if _, ok := settings.Lookup(tok); !ok {
			t.Errorf("Lookup(%q) misses an entry All() returns", tok)
		}
	}
}

// TestRatchet_NoStaleEntries fails naming each registry entry no code names.
func TestRatchet_NoStaleEntries(t *testing.T) {
	tokens := codeTokens(t)
	for _, s := range settings.All() {
		if s.Scope != settings.ScopeMachine {
			continue
		}
		if _, ok := tokens[s.Env]; !ok {
			t.Errorf("%s is registered but no non-test code under %v names it — delete the entry", s.Env, scanRoots)
		}
	}
}

// TestRatchet_SpecsWellFormed pins the closed vocabularies of every field, so
// the UI and the generated docs never meet a value they cannot render.
func TestRatchet_SpecsWellFormed(t *testing.T) {
	kinds := []string{settings.KindDaemon, settings.KindChild, settings.KindFamily, settings.KindDev}
	reloads := []string{settings.ReloadLive, settings.ReloadRestart}
	types := settings.Types()
	groups := settings.Groups()
	seen := map[string]bool{}
	for _, s := range settings.All() {
		if !strings.HasPrefix(s.Env, "SWARMERY_") {
			t.Errorf("%q: machine specs are SWARMERY_* names", s.Env)
		}
		if seen[s.Env] {
			t.Errorf("%s: registered twice", s.Env)
		}
		seen[s.Env] = true
		if s.Scope != settings.ScopeMachine {
			t.Errorf("%s: Scope = %q, want %q for every SWARMERY_* spec", s.Env, s.Scope, settings.ScopeMachine)
		}
		if !slices.Contains(kinds, s.Kind) {
			t.Errorf("%s: Kind = %q, want one of %v", s.Env, s.Kind, kinds)
		}
		if !slices.Contains(reloads, s.Reload) {
			t.Errorf("%s: Reload = %q, want one of %v", s.Env, s.Reload, reloads)
		}
		if !slices.Contains(types, s.Type) {
			t.Errorf("%s: Type = %q, want one of %v", s.Env, s.Type, types)
		}
		if !slices.Contains(groups, s.Group) {
			t.Errorf("%s: Group = %q, want one of %v", s.Env, s.Group, groups)
		}
		if strings.TrimSpace(s.Description) == "" {
			t.Errorf("%s: empty Description", s.Env)
		}
		if (s.Type == settings.TypeEnum) != (len(s.Enum) > 0) {
			t.Errorf("%s: Type %q with Enum %v — an enum lists its values, nothing else does", s.Env, s.Type, s.Enum)
		}
		if s.Kind == settings.KindFamily && !strings.HasSuffix(s.Env, "_") {
			t.Errorf("%s: a family spec is a prefix ending in _", s.Env)
		}
		if s.Kind != settings.KindDaemon && s.Editable {
			t.Errorf("%s: Kind %q is never editable from the dashboard", s.Env, s.Kind)
		}
		if s.Secret && s.Editable {
			t.Errorf("%s: a secret is never editable from the dashboard", s.Env)
		}
		if s.PoolKey != "" && s.Editable {
			t.Errorf("%s: owned by poolcfg (%s) — edited on Settings → Resources, not here", s.Env, s.PoolKey)
		}
	}
}

// TestRatchet_FamilyLookup: a dynamic member of a family resolves to the family
// spec, and an exact entry wins over its family.
func TestRatchet_FamilyLookup(t *testing.T) {
	s, ok := settings.Lookup("SWARMERY_LINT_SOMERULE")
	if !ok || s.Env != "SWARMERY_LINT_" || s.Kind != settings.KindFamily {
		t.Errorf("Lookup(SWARMERY_LINT_SOMERULE) = %+v, %v; want the SWARMERY_LINT_ family", s, ok)
	}
	s, ok = settings.Lookup("SWARMERY_LINT_MIN_DOCS_SECTION")
	if !ok || s.Env != "SWARMERY_LINT_MIN_DOCS_SECTION" {
		t.Errorf("Lookup(SWARMERY_LINT_MIN_DOCS_SECTION) = %+v, %v; want its own entry", s, ok)
	}
	if _, ok := settings.Lookup("SWARMERY_NOPE_X"); ok {
		t.Error("Lookup(SWARMERY_NOPE_X) hit: an unregistered name must miss")
	}
}

// TestRatchet_PoolKeys: every daemon env variable poolcfg falls back to is
// registered with that poolcfg key, so the Daemon page links to Resources.
func TestRatchet_PoolKeys(t *testing.T) {
	n := 0
	for _, k := range poolcfg.Keys() {
		env, err := poolcfg.EnvVar(k)
		if err != nil {
			t.Fatalf("poolcfg.EnvVar(%q): %v", k, err)
		}
		if env == "" {
			continue
		}
		n++
		s, ok := settings.Lookup(env)
		if !ok {
			t.Errorf("%s (poolcfg %s) is not registered", env, k)
			continue
		}
		if s.PoolKey != k {
			t.Errorf("%s: PoolKey = %q, want %q", env, s.PoolKey, k)
		}
	}
	if n == 0 {
		t.Fatal("poolcfg names no env variables: nothing checked")
	}
	for _, s := range settings.All() {
		if s.PoolKey == "" {
			continue
		}
		if env, err := poolcfg.EnvVar(s.PoolKey); err != nil || env != s.Env {
			t.Errorf("%s: PoolKey %q is not the poolcfg key that falls back to it (EnvVar = %q, %v)", s.Env, s.PoolKey, env, err)
		}
	}
}
