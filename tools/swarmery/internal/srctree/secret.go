package srctree

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// minimumSecretGlobs is always in force, whatever the project's settings say.
// A glob without a slash matches a basename at any depth; one with a slash is
// anchored at the root, and `**` spans any number of segments (zero included
// when it leads, so "**/secrets/**" also covers a top-level secrets/).
var minimumSecretGlobs = []string{
	".env",
	".env.*",
	"**/secrets/**",
	"**/*.pem",
	"**/*.key",
	"**/id_rsa*",
}

// SecretMatcher decides which root-relative paths are secret: the fixed
// minimum plus every Read(<glob>) rule of the project's permissions.deny.
// The zero value and a nil *SecretMatcher both hold the minimum.
//
// Matching ignores case. On a case-insensitive filesystem (macOS APFS,
// Windows NTFS) ".ENV" opens the real .env, and the path a client asks for
// keeps the case it was asked in all the way to the open; a case-sensitive
// match there would serve the secret. On a case-sensitive filesystem the cost
// is only that a file differing from a secret glob by case alone is treated
// as secret too.
type SecretMatcher struct {
	globs   []string
	project string // the project the deny rules are relative to
	prefix  string // root's path relative to project ("" — root is project or outside it)
}

// LoadSecretMatcher builds the matcher for a project from
// <project>/.claude/settings.json and settings.local.json. A missing or
// unparseable file contributes nothing; the minimum always stays.
func LoadSecretMatcher(projectPath string) *SecretMatcher {
	m := &SecretMatcher{project: filepath.Clean(projectPath)}
	m.globs = append(m.globs, minimumSecretGlobs...)
	for _, name := range []string{"settings.json", "settings.local.json"} {
		for _, g := range readDenyGlobs(filepath.Join(projectPath, ".claude", name)) {
			m.globs = append(m.globs, foldCase(g))
		}
	}
	return m
}

// ForRoot returns a copy of m for paths relative to rootPath. When the root
// lies below the project (a nested repo checkout), each path is also tried in
// its project-relative form, so deny rules written against the project apply.
func (m *SecretMatcher) ForRoot(rootPath string) *SecretMatcher {
	if m == nil {
		m = &SecretMatcher{}
	}
	cp := *m
	cp.prefix = ""
	if m.project != "" {
		if inner, ok := within(evalOr(m.project), evalOr(rootPath)); ok && inner != "" {
			cp.prefix = foldCase(filepath.ToSlash(inner))
		}
	}
	return &cp
}

// Match reports whether the root-relative path rel is secret.
func (m *SecretMatcher) Match(rel string) bool {
	globs := minimumSecretGlobs
	prefix := ""
	if m != nil && len(m.globs) > 0 {
		globs, prefix = m.globs, m.prefix
	}
	p := foldCase(normRel(rel))
	if p == "" {
		return false
	}
	candidates := []string{p}
	if prefix != "" {
		candidates = append(candidates, prefix+"/"+p)
	}
	for _, c := range candidates {
		segs := strings.Split(c, "/")
		for _, g := range globs {
			if matchGlob(g, segs) {
				return true
			}
		}
	}
	return false
}

// foldCase is the one case folding both sides of a secret match go through.
// The minimum globs are already folded.
func foldCase(s string) string {
	return strings.ToLower(s)
}

func normRel(rel string) string {
	p := path.Clean(filepath.ToSlash(rel))
	p = strings.TrimLeft(p, "/")
	if p == "." {
		return ""
	}
	return p
}

// readDenyGlobs extracts the <glob> of every Read(<glob>) entry in a
// settings file's permissions.deny, normalised to a root-relative glob.
// Absolute (//…) and home (~/…) rules name nothing inside the project and
// are skipped; so is a bare Read.
func readDenyGlobs(file string) []string {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var s struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if json.Unmarshal(data, &s) != nil {
		return nil
	}
	var out []string
	for _, rule := range s.Permissions.Deny {
		rule = strings.TrimSpace(rule)
		if !strings.HasPrefix(rule, "Read(") || !strings.HasSuffix(rule, ")") {
			continue
		}
		g := strings.TrimSpace(rule[len("Read(") : len(rule)-1])
		if g == "" || strings.HasPrefix(g, "//") || strings.HasPrefix(g, "~") {
			continue
		}
		g = strings.TrimPrefix(g, "./")
		g = strings.TrimPrefix(g, "/")
		if strings.HasSuffix(g, "/") {
			g += "**"
		}
		if g == "" {
			continue
		}
		out = append(out, g)
	}
	return out
}

// matchGlob matches a slash-separated glob against a path's segments. A glob
// with no slash matches the last segment (a basename rule).
func matchGlob(glob string, segs []string) bool {
	if !strings.Contains(glob, "/") {
		ok, err := path.Match(glob, segs[len(segs)-1])
		return err == nil && ok
	}
	return matchSegs(strings.Split(glob, "/"), segs)
}

func matchSegs(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			if len(pat) == 1 {
				return len(name) > 0 // a trailing ** needs something inside
			}
			for i := 0; i <= len(name); i++ {
				if matchSegs(pat[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], name[0]); err != nil || !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}
