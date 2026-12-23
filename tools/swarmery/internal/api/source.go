package api

// Source browser: GET /api/projects/{id}/source/{roots,tree,file,diff}.
//
// Operator-only reads (requireDashboardSession). A root is addressed by the id
// srctree.Roots gives it — never by a client path — and every path below it
// goes through srctree.Resolve. Secret files are listed by name and refused
// by content and by diff. Change status is read from git locally (cached a
// few seconds per root); only an explicit ?refresh=1 reaches the network.

import (
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/srctree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wtjanitor"
)

// sourceWorktrees lists a repository's worktrees for srctree.Roots.
var sourceWorktrees srctree.WorktreeLister = wtjanitor.RepoGit{}

// sourceStatus caches each root's git change state between tree polls.
var sourceStatus = srctree.NewStatusCache(3 * time.Second)

const codeSecretFile = "secret_file"

type sourceRootsDTO struct {
	Roots []srctree.Root `json:"roots"`
}

type sourceTreeDTO struct {
	Root    string          `json:"root"`
	Path    string          `json:"path"`
	Entries []srctree.Entry `json:"entries"`
}

type sourceDiffDTO struct {
	Root      string `json:"root"`
	Path      string `json:"path"`
	Patch     string `json:"patch"`
	Truncated bool   `json:"truncated"`
}

type sourceFileDTO struct {
	Root string `json:"root"`
	Path string `json:"path"`
	srctree.File
}

// sourceProjectPath resolves the project id to its path. A row miss writes
// 404; other DB errors write 500.
func (h *Handler) sourceProjectPath(w http.ResponseWriter, id string) (string, bool) {
	var projectPath string
	err := h.DB.QueryRow(`SELECT path FROM projects WHERE `+projectMatchExpr(""),
		scopeArgs(id)...).Scan(&projectPath)
	if errors.Is(err, sql.ErrNoRows) {
		writeClientErr(w, http.StatusNotFound, "project not found")
		return "", false
	}
	if err != nil {
		writeErr(w, err)
		return "", false
	}
	return filepath.Clean(projectPath), true
}

// sourceRoots lists the project's browsable roots, or writes the error.
func (h *Handler) sourceRootsFor(w http.ResponseWriter, projectPath string) ([]srctree.Root, bool) {
	roots, err := srctree.Roots(projectPath, sourceWorktrees)
	if errors.Is(err, fs.ErrNotExist) {
		writeClientErr(w, http.StatusNotFound, "project directory not found")
		return nil, false
	}
	if err != nil {
		writeErr(w, err)
		return nil, false
	}
	return roots, true
}

// sourceRoot resolves ?root=<id> for the project in the path, writing the
// answer itself when it cannot.
func (h *Handler) sourceRoot(w http.ResponseWriter, r *http.Request) (string, srctree.Root, bool) {
	proj, root, _, ok := h.sourceRootIn(w, r)
	return proj, root, ok
}

// sourceRootIn is sourceRoot that also returns every root of the project.
func (h *Handler) sourceRootIn(w http.ResponseWriter, r *http.Request) (string, srctree.Root, []srctree.Root, bool) {
	proj, ok := h.sourceProjectPath(w, r.PathValue("id"))
	if !ok {
		return "", srctree.Root{}, nil, false
	}
	id := r.URL.Query().Get("root")
	if id == "" {
		writeClientErr(w, http.StatusBadRequest, "root is required")
		return "", srctree.Root{}, nil, false
	}
	roots, ok := h.sourceRootsFor(w, proj)
	if !ok {
		return "", srctree.Root{}, nil, false
	}
	for _, rt := range roots {
		if rt.ID == id {
			return proj, rt, roots, true
		}
	}
	writeClientErr(w, http.StatusNotFound, "root not found")
	return "", srctree.Root{}, nil, false
}

// sourceRepos are the repositories a Kind=project root's status merges: the
// main checkouts of the project's roots that lie inside the project
// directory. Other kinds read their own checkout and need none.
func sourceRepos(root srctree.Root, roots []srctree.Root) []string {
	if root.Kind != srctree.KindProject {
		return nil
	}
	var repos []string
	for _, rt := range roots {
		if rt.Kind != srctree.KindCheckout {
			continue
		}
		if rel, err := filepath.Rel(root.Path, rt.Path); err == nil && rel != ".." &&
			!filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			repos = append(repos, rt.Path)
		}
	}
	return repos
}

// sourceRootStatus is root's change state, or nil when git cannot say: the
// listing is still worth serving without its marks. ?refresh=1 first fetches
// a worktree's base (the only network call) and drops the cached state.
func sourceRootStatus(r *http.Request, root srctree.Root, roots []srctree.Root) *srctree.Status {
	if r.URL.Query().Get("refresh") == "1" {
		if root.Kind == srctree.KindWorktree {
			if err := srctree.RefreshBase(root.Path); err != nil {
				log.Printf("api: source refresh base %s: %v", root.Path, err)
			}
		}
		sourceStatus.Invalidate(root.ID)
	}
	st, err := sourceStatus.Get(root, sourceRepos(root, roots))
	if err != nil {
		log.Printf("api: source status %s: %v", root.Path, err)
		return nil
	}
	return st
}

// GET /api/projects/{id}/source/roots
func (h *Handler) sourceRoots(w http.ResponseWriter, r *http.Request) {
	proj, ok := h.sourceProjectPath(w, r.PathValue("id"))
	if !ok {
		return
	}
	roots, ok := h.sourceRootsFor(w, proj)
	if !ok {
		return
	}
	writeJSON(w, sourceRootsDTO{Roots: roots}, nil)
}

// GET /api/projects/{id}/source/tree?root=<id>&path=<rel>[&refresh=1]
func (h *Handler) sourceTree(w http.ResponseWriter, r *http.Request) {
	proj, root, roots, ok := h.sourceRootIn(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	sec := srctree.LoadSecretMatcher(proj).ForRoot(root.Path)
	if _, err := srctree.Resolve(root.Path, rel); err != nil {
		writeSourceErr(w, err)
		return
	}
	st := sourceRootStatus(r, root, roots)
	entries, err := srctree.List(root.Path, rel, sec, st)
	if err != nil {
		writeSourceErr(w, err)
		return
	}
	writeJSON(w, sourceTreeDTO{Root: root.ID, Path: sourceRelOut(rel), Entries: entries}, nil)
}

// GET /api/projects/{id}/source/file?root=<id>&path=<rel>
func (h *Handler) sourceFile(w http.ResponseWriter, r *http.Request) {
	proj, root, ok := h.sourceRoot(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	sec := srctree.LoadSecretMatcher(proj).ForRoot(root.Path)

	abs, err := srctree.Resolve(root.Path, rel)
	if err != nil {
		// A missing secret is still a secret: answer as for an existing one,
		// so the response does not reveal whether it is there.
		if errors.Is(err, fs.ErrNotExist) && sec.Match(rel) {
			err = srctree.ErrSecret
		}
		writeSourceErr(w, err)
		return
	}
	// Both the path as asked and the path it resolves to (through an in-root
	// symlink) must be non-secret.
	if sec.Match(rel) || sec.Match(sourceResolvedRel(root.Path, abs)) {
		writeSourceErr(w, srctree.ErrSecret)
		return
	}
	f, err := srctree.ReadFile(abs)
	if err != nil {
		writeSourceErr(w, err)
		return
	}
	writeJSON(w, sourceFileDTO{Root: root.ID, Path: sourceRelOut(rel), File: f}, nil)
}

// GET /api/projects/{id}/source/diff?root=<id>&path=<rel>
func (h *Handler) sourceDiff(w http.ResponseWriter, r *http.Request) {
	proj, root, ok := h.sourceRoot(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	if sourceRelOut(rel) == "" {
		writeClientErr(w, http.StatusBadRequest, "path is required")
		return
	}
	sec := srctree.LoadSecretMatcher(proj).ForRoot(root.Path)
	// Checked before anything touches the disk, so a missing secret answers
	// like an existing one; then the in-root symlink target, as for /file.
	if sec.Match(rel) {
		writeSourceErr(w, srctree.ErrSecret)
		return
	}
	if abs, err := srctree.ResolveDeleted(root.Path, rel); err == nil && sec.Match(sourceResolvedRel(root.Path, abs)) {
		writeSourceErr(w, srctree.ErrSecret)
		return
	}
	patch, truncated, err := srctree.Diff(root, rel)
	if err != nil {
		writeSourceErr(w, err)
		return
	}
	writeJSON(w, sourceDiffDTO{Root: root.ID, Path: sourceRelOut(rel), Patch: patch, Truncated: truncated}, nil)
}

// sourceResolvedRel is abs relative to the (symlink-resolved) root, slashed.
func sourceResolvedRel(rootPath, abs string) string {
	realRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		realRoot = rootPath
	}
	rel, err := filepath.Rel(realRoot, abs)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

// sourceRelOut echoes the requested path in its cleaned, slashed form ("" for
// the root).
func sourceRelOut(rel string) string {
	c := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if c == "." {
		return ""
	}
	return c
}

// writeSourceErr maps srctree's errors onto the route's status codes. Error
// texts are fixed strings: an OS error would echo absolute paths.
func writeSourceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, srctree.ErrSecret):
		writeJSONStatus(w, http.StatusForbidden, map[string]string{
			"error": "secret file: content is not served",
			"code":  codeSecretFile,
		})
	case errors.Is(err, srctree.ErrSymlinkEscape):
		writeClientErr(w, http.StatusForbidden, "path resolves outside the root")
	case errors.Is(err, srctree.ErrAbsolute):
		writeClientErr(w, http.StatusBadRequest, "path must be relative to the root")
	case errors.Is(err, srctree.ErrEscape):
		writeClientErr(w, http.StatusBadRequest, "path escapes the root")
	case errors.Is(err, srctree.ErrNotDir):
		writeClientErr(w, http.StatusBadRequest, "not a directory")
	case errors.Is(err, srctree.ErrNotFile):
		writeClientErr(w, http.StatusBadRequest, "not a regular file")
	case errors.Is(err, fs.ErrNotExist):
		writeClientErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, fs.ErrPermission):
		writeClientErr(w, http.StatusForbidden, "permission denied")
	default:
		writeErr(w, err)
	}
}
