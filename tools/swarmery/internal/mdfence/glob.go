package mdfence

// Guard glob matching — how a guard block's `protected_paths` and `allow:`
// globs are read against a repo-relative path. It lives here, beside the guard
// block's parser, so both readers agree on one dialect: the phase run's
// post-run check (internal/phaserun/guardcheck.go) and the plan-side lint that
// warns when a phase's guard protects the files the phase itself has to change
// (internal/wsingest, guard_protects_own_files). Pure.

import (
	"path"
	"strings"
)

// guardGlobMeta are the characters that make an allow entry a glob.
const guardGlobMeta = "*?[]{}"

// GitGlob is a protected glob in git's `:(glob)` dialect: a directory glob
// (`dir/`, `dir/**`) protects everything under it, as the hook reads it.
func GitGlob(g string) string {
	g = strings.TrimPrefix(strings.TrimSpace(g), "./")
	if strings.HasSuffix(g, "/") {
		return g + "**"
	}
	return g
}

// GuardGlobMatch reports whether the repo-relative path p falls under the
// protected glob — the matching the post-run guard check asks git for, done in
// Go for a path that need not exist: the glob in GitGlob's spelling, read in
// git's `:(glob,icase)` dialect. `*`, `?` and `[…]` stay inside one path
// segment, a `**` segment matches zero or more whole segments (a trailing one at
// least one: `dir/**` is everything under dir), and letter case is ignored. A
// malformed glob matches nothing.
func GuardGlobMatch(glob, p string) bool {
	g := strings.ToLower(GitGlob(glob))
	if g == "" || p == "" {
		return false
	}
	return globSegsMatch(strings.Split(g, "/"), strings.Split(strings.ToLower(p), "/"))
}

func globSegsMatch(g, p []string) bool {
	for len(g) > 0 {
		if g[0] == "**" {
			if len(g) == 1 {
				return len(p) > 0
			}
			for i := 0; i <= len(p); i++ {
				if globSegsMatch(g[1:], p[i:]) {
					return true
				}
			}
			return false
		}
		if len(p) == 0 {
			return false
		}
		if ok, err := path.Match(g[0], p[0]); err != nil || !ok {
			return false
		}
		g, p = g[1:], p[1:]
	}
	return len(p) == 0
}

// GuardAllowed reports whether the repo-relative path p is released by an
// `allow:` entry. An entry without glob characters — every entry the daemon
// writes, since it writes only vetted literal file paths — releases exactly
// that one path (letter case ignored, as the hook's nocasematch does), never
// what lies under it. An entry with glob characters or a trailing `/` can only
// have been written into the doc by hand; it keeps the glob reading
// GuardGlobMatch gives a protected glob.
func GuardAllowed(allow []string, p string) bool {
	for _, a := range allow {
		a = strings.TrimPrefix(strings.TrimSpace(a), "./")
		if a == "" {
			continue
		}
		if !strings.ContainsAny(a, guardGlobMeta) && !strings.HasSuffix(a, "/") {
			if strings.EqualFold(a, p) {
				return true
			}
			continue
		}
		if GuardGlobMatch(a, p) {
			return true
		}
	}
	return false
}
