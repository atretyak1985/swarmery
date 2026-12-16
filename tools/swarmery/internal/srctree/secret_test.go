package srctree

import (
	"path/filepath"
	"testing"
)

// SC-12: the fixed minimum plus every Read(<glob>) deny rule of the project's
// settings.json / settings.local.json.
func TestSecretMatcher_MinimumAndDenyRules_SC12(t *testing.T) {
	proj := realDir(t)
	writeFile(t, filepath.Join(proj, ".claude", "settings.json"), `{
	  "permissions": {"deny": ["Read(./config/creds.json)", "Bash(rm -rf *)", "Edit(./x)"]}
	}`)
	writeFile(t, filepath.Join(proj, ".claude", "settings.local.json"), `{
	  "permissions": {"deny": ["Read(private/**)", "Read"]}
	}`)
	m := LoadSecretMatcher(proj)

	for _, rel := range []string{
		".env",
		"apps/x/.env",
		"apps/x/.env.local",
		".env.production",
		"secrets/a/b",
		"certs/server.pem",
		"deep/a/b/tls.key",
		"home/.ssh/id_rsa",
		"id_rsa.pub",
		"config/creds.json",
		"./config/creds.json",
		"private/notes/a.md",
	} {
		if !m.Match(rel) {
			t.Errorf("Match(%q) = false, want true", rel)
		}
	}
	for _, rel := range []string{
		"src/main.go",
		"env.go",
		".envrc",
		"config/app.json",
		"x", // Edit(./x) is not a Read rule
		"README.md",
	} {
		if m.Match(rel) {
			t.Errorf("Match(%q) = true, want false", rel)
		}
	}
}

// SC-12: a broken settings file falls back to the minimum, never to nothing.
func TestSecretMatcher_CorruptJSONKeepsMinimum_SC12(t *testing.T) {
	proj := realDir(t)
	writeFile(t, filepath.Join(proj, ".claude", "settings.json"), `{ not json`)
	m := LoadSecretMatcher(proj)
	if !m.Match(".env") || !m.Match("secrets/x") {
		t.Fatal("minimum lost on corrupt settings")
	}
	if m.Match("config/creds.json") {
		t.Fatal("no deny rules were readable, config/creds.json must not match")
	}
}

func TestSecretMatcher_NoSettings(t *testing.T) {
	m := LoadSecretMatcher(filepath.Join(realDir(t), "absent"))
	if !m.Match(".env") || m.Match("main.go") {
		t.Fatal("matcher without settings must hold exactly the minimum")
	}
}

// A root below the project (a nested repo checkout) matches deny rules
// written relative to the project as well as root-relative ones.
func TestSecretMatcher_ForRootUnderProject_SC12(t *testing.T) {
	proj := realDir(t)
	writeFile(t, filepath.Join(proj, ".claude", "settings.json"),
		`{"permissions":{"deny":["Read(./repoA/config/creds.json)"]}}`)
	m := LoadSecretMatcher(proj).ForRoot(filepath.Join(proj, "repoA"))
	if !m.Match("config/creds.json") {
		t.Fatal("project-relative deny rule not applied inside a nested root")
	}
	if !m.Match(".env") {
		t.Fatal("minimum lost in ForRoot")
	}
	outside := LoadSecretMatcher(proj).ForRoot(realDir(t))
	if outside.Match("config/creds.json") {
		t.Fatal("a root outside the project has no project-relative prefix")
	}
}
