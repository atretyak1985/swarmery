package srctree

import (
	"errors"
	"path/filepath"
	"testing"
)

// SC-12: on a case-insensitive filesystem (macOS APFS, Windows NTFS) ".ENV"
// opens the real .env, so a secret glob must match every case variant of the
// path, for the fixed minimum and for deny rules alike.
func TestSecretMatcher_CaseVariants_SC12(t *testing.T) {
	proj := realDir(t)
	writeFile(t, filepath.Join(proj, ".claude", "settings.json"),
		`{"permissions":{"deny":["Read(./config/creds.json)","Read(Private/**)"]}}`)
	m := LoadSecretMatcher(proj)

	for _, rel := range []string{
		".ENV",
		".Env",
		"apps/x/.ENV.LOCAL",
		"SECRETS/a/b",
		"apps/Secrets/token",
		"certs/SERVER.PEM",
		"deep/TLS.Key",
		"home/.ssh/ID_RSA",
		"CONFIG/creds.json",
		"config/CREDS.JSON",
		"Config/Creds.Json",
		"private/notes.md",
		"PRIVATE/notes.md",
	} {
		if !m.Match(rel) {
			t.Errorf("Match(%q) = false, want true", rel)
		}
	}
	for _, rel := range []string{"CONFIG/app.json", "ENV.go", "src/Main.go"} {
		if m.Match(rel) {
			t.Errorf("Match(%q) = true, want false", rel)
		}
	}

	// A nil matcher holds the minimum, case-insensitively too.
	var none *SecretMatcher
	if !none.Match(".ENV") {
		t.Error(`nil matcher: Match(".ENV") = false, want true`)
	}
}

// SC-6: ".GIT/config" names the git directory on a case-insensitive
// filesystem, so a .git segment is refused whatever its case.
func TestResolve_RefusesGitAnyCase_SC6(t *testing.T) {
	root := realDir(t)
	gitInit(t, root)
	for _, rel := range []string{".GIT/config", ".Git", "sub/.gIt/HEAD"} {
		if _, err := Resolve(root, rel); !errors.Is(err, ErrEscape) {
			t.Errorf("Resolve(%q) err = %v, want ErrEscape", rel, err)
		}
	}
}

// List skips the .git entry whatever case it is stored in.
func TestList_SkipsGitAnyCase(t *testing.T) {
	root := realDir(t)
	mkdir(t, filepath.Join(root, ".GIT"))
	writeFile(t, filepath.Join(root, "a.txt"), "a")
	entries, err := List(root, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name == ".GIT" {
			t.Errorf("List shows %q, want it skipped like .git", e.Name)
		}
	}
}
