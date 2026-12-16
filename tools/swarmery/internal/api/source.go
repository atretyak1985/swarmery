package api

// Source browser: GET /api/projects/{id}/source/{roots,tree,file}.
//
// Operator-only reads (requireDashboardSession). A root is addressed by the id
// srctree.Roots gives it — never by a client path — and every path below it
// goes through srctree.Resolve. Secret files are listed by name and refused
// by content.

import (
	"database/sql"
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/srctree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wtjanitor"
)

// sourceWorktrees lists a repository's worktrees for srctree.Roots.
var sourceWorktrees srctree.WorktreeLister = wtjanitor.RepoGit{}

const codeSecretFile = "secret_file"

type sourceRootsDTO struct {
	Roots []srctree.Root `json:"roots"`
}

type sourceTreeDTO struct {
	Root    string          `json:"root"`
	Path    string          `json:"path"`
	Entries []srctree.Entry `json:"entries"`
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
	proj, ok := h.sourceProjectPath(w, r.PathValue("id"))
	if !ok {
		return "", srctree.Root{}, false
	}
	id := r.URL.Query().Get("root")
	if id == "" {
		writeClientErr(w, http.StatusBadRequest, "root is required")
		return "", srctree.Root{}, false
	}
	roots, ok := h.sourceRootsFor(w, proj)
	if !ok {
		return "", srctree.Root{}, false
	}
	for _, rt := range roots {
		if rt.ID == id {
			return proj, rt, true
		}
	}
	writeClientErr(w, http.StatusNotFound, "root not found")
	return "", srctree.Root{}, false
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

// GET /api/projects/{id}/source/tree?root=<id>&path=<rel>
func (h *Handler) sourceTree(w http.ResponseWriter, r *http.Request) {
	proj, root, ok := h.sourceRoot(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	sec := srctree.LoadSecretMatcher(proj).ForRoot(root.Path)
	entries, err := srctree.List(root.Path, rel, sec)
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
