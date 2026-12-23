package srctree

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

var (
	// ErrEscape: the path leaves its root (a `..` segment, a symlink pointing
	// out) or reaches into a .git directory.
	ErrEscape = errors.New("path escapes root")
	// ErrAbsolute: the client sent an absolute path; only root-relative ones
	// are accepted.
	ErrAbsolute = errors.New("absolute path")
	// ErrSecret: the file matches the project's secret globs; its name may be
	// shown, its content never.
	ErrSecret = errors.New("secret file")
	// ErrSymlinkEscape is the symlink flavour of ErrEscape: the path is
	// textually inside the root but resolves outside it. errors.Is(err,
	// ErrEscape) holds for it too.
	ErrSymlinkEscape = fmt.Errorf("%w: through a symlink", ErrEscape)
	// ErrNotDir: List was pointed at something that is not a directory.
	ErrNotDir = errors.New("not a directory")
	// ErrNotFile: ReadFile was pointed at something that is not a regular file.
	ErrNotFile = errors.New("not a regular file")
)

// cleanRel normalises a client path into a root-relative, slash-free-of-dots
// form ("" for the root itself), refusing absolute paths, `..` and `.git`.
func cleanRel(rel string) (string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", ErrEscape
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return "", ErrAbsolute
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." {
		return "", nil
	}
	if hasForbiddenSegment(clean) {
		return "", ErrEscape
	}
	return clean, nil
}

// hasForbiddenSegment reports a `..` or `.git` path segment. The .git test
// ignores case: on a case-insensitive filesystem ".GIT" opens the same
// directory.
func hasForbiddenSegment(p string) bool {
	for _, seg := range strings.Split(p, string(filepath.Separator)) {
		if seg == ".." || isGitName(seg) {
			return true
		}
	}
	return false
}

// isGitName reports a .git entry name in any case.
func isGitName(name string) bool {
	return strings.EqualFold(name, ".git")
}

// Resolve maps a client-supplied relative path onto an absolute path inside
// rootPath, with every symlink resolved. The result is rootPath itself or
// lies under it (both sides compared after EvalSymlinks, so a macOS
// /var → /private/var root still works). A missing path yields an error for
// which errors.Is(err, fs.ErrNotExist) holds.
func Resolve(rootPath, rel string) (string, error) {
	clean, err := cleanRel(rel)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(filepath.Join(realRoot, clean))
	if err != nil {
		return "", err
	}
	inner, ok := within(realRoot, real)
	if !ok {
		return "", ErrSymlinkEscape
	}
	// A symlink inside the root may still point into a .git directory.
	if hasForbiddenSegment(inner) {
		return "", ErrEscape
	}
	return real, nil
}

// ResolveDeleted is Resolve for a path that may be gone from disk: its nearest
// existing ancestor is resolved and confined, and the missing rest is joined
// onto it. Without this a path through a symlink out of the root, naming a file
// that is missing there, would look merely deleted (fs.ErrNotExist).
func ResolveDeleted(rootPath, rel string) (string, error) {
	clean, err := cleanRel(rel)
	if err != nil {
		return "", err
	}
	missing := ""
	for {
		abs, err := Resolve(rootPath, clean)
		if err == nil {
			return filepath.Join(abs, missing), nil
		}
		if !errors.Is(err, fs.ErrNotExist) || clean == "" {
			return "", err
		}
		missing = filepath.Join(filepath.Base(clean), missing)
		if clean = filepath.Dir(clean); clean == "." {
			clean = ""
		}
	}
}

// within reports whether p is root or below it, and p's path relative to root
// ("" for root itself). Both must already be symlink-resolved.
func within(root, p string) (string, bool) {
	r, err := filepath.Rel(root, p)
	if err != nil {
		return "", false
	}
	if r == "." {
		return "", true
	}
	if r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", false
	}
	return r, true
}
