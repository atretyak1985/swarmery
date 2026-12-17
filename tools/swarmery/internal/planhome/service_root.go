// Package planhome answers where a project's planning and service data live.
package planhome

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// ServiceDir is the hidden dir inside a project that holds the daemon's service
// data: card micro-plans, logs, metrics, session notes (workspace/) and the
// wiki. It is never part of the project's history — EnsureIgnored keeps it out.
const ServiceDir = ".swarmery"

// WorkspaceDir is the subtree of ServiceRoot that repeats the old workspace
// layout: working/YYYY/MM/DD/<slug>/, archive/…, sessions/, logs/, metrics/.
const WorkspaceDir = "workspace"

// MigratedMarker is the file the migration leaves in a legacy workspace dir
// (a namespace or a task dir) it has moved into a project's service tree; the
// scanner skips any dir that carries it, so a moved card is indexed once, from
// its new home.
const MigratedMarker = ".migrated"

// ignoreLine is the .gitignore entry EnsureIgnored appends.
const ignoreLine = ServiceDir + "/"

// ServiceRoot is a project's service namespace: <projectPath>/.swarmery. It
// plays the part <workspace root>/<slug> played for the separate workspace
// repo, so a caller that hands a namespace dir to taskdir.DirIn or
// taskdir.MintMicroPlanIn passes this and gets
// <projectPath>/.swarmery/workspace/working/… back.
//
// It depends on nothing but the path: every project has one, whether or not it
// is a git checkout and wherever its plans live. Callers always pass the
// project's registered path, never a process cwd — an agent worktree has no
// service tree and must not grow one.
func ServiceRoot(projectPath string) string {
	return filepath.Join(projectPath, ServiceDir)
}

// ServiceWorkspace is <projectPath>/.swarmery/workspace — the tree the scanner
// reads beside the legacy workspace.
func ServiceWorkspace(projectPath string) string {
	return filepath.Join(ServiceRoot(projectPath), WorkspaceDir)
}

// ignoreMu serializes the check-then-append in EnsureIgnored, so two callers in
// one daemon (a dispatch and an onboarding at the same moment) cannot both see
// "not ignored" and append the entry twice.
var ignoreMu sync.Mutex

// EnsureIgnored makes sure the project's .swarmery/ dir is ignored by git: when
// it is not, ".swarmery/" is appended on a line of its own to the .gitignore at
// the root of the repository that holds projectPath. Idempotent — a dir already
// ignored, by this entry or by a broader pattern, is left alone. A projectPath
// that is not inside a git repository (a multi-repo project root, say) is a
// no-op: there is no history for the dir to leak into.
func EnsureIgnored(projectPath string) error {
	_, err := EnsureIgnoredReport(projectPath)
	return err
}

// EnsureIgnoredReport is EnsureIgnored that also says whether it wrote the
// .gitignore, so a caller can show the operator the change to a tracked file.
func EnsureIgnoredReport(projectPath string) (appended bool, err error) {
	if strings.TrimSpace(projectPath) == "" {
		return false, fmt.Errorf("planhome: project path is required")
	}
	repo, ok := repoRoot(projectPath)
	if !ok {
		return false, nil
	}
	ignoreMu.Lock()
	defer ignoreMu.Unlock()

	ignored, known := gitCheckIgnored(projectPath)
	if !known {
		ignored = listedInGitignore(filepath.Join(repo, ".gitignore")) ||
			listedInGitignore(filepath.Join(projectPath, ".gitignore"))
	}
	if ignored {
		return false, nil
	}
	if err := appendIgnoreLine(filepath.Join(repo, ".gitignore")); err != nil {
		return false, err
	}
	return true, nil
}

// repoRoot walks up from dir to the first ancestor (dir included) holding a
// .git entry — a dir in a main checkout, a file in a linked worktree.
func repoRoot(dir string) (string, bool) {
	d := filepath.Clean(dir)
	if abs, err := filepath.Abs(d); err == nil {
		d = abs
	}
	for {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d, true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", false
		}
		d = parent
	}
}

// gitCheckIgnored asks git whether a path inside .swarmery/ is ignored, so every
// pattern source git honours (nested .gitignore files, .git/info/exclude, a
// global excludes file, broad patterns like ".*") counts. known is false when
// git could not answer (not installed, a .git it cannot read).
func gitCheckIgnored(projectPath string) (ignored, known bool) {
	cmd := exec.Command("git", "--no-optional-locks", "-C", projectPath, "check-ignore", "-q", ServiceDir+"/x")
	cmd.Env = gitEnv()
	err := cmd.Run()
	if err == nil {
		return true, true
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return false, true
	}
	return false, false
}

// gitEnv is the process environment without the variables that redirect git's
// repository discovery — set inside git hooks, they would make check-ignore
// answer for a different repository than the one at projectPath.
func gitEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		switch {
		case strings.HasPrefix(kv, "GIT_DIR="), strings.HasPrefix(kv, "GIT_WORK_TREE="),
			strings.HasPrefix(kv, "GIT_INDEX_FILE="), strings.HasPrefix(kv, "GIT_COMMON_DIR="):
			continue
		}
		out = append(out, kv)
	}
	return out
}

// listedInGitignore is the fallback when git cannot answer: a .gitignore line
// that names the dir itself counts, anything subtler is treated as absent (the
// worst case is one redundant line).
func listedInGitignore(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		line = strings.TrimPrefix(line, "/")
		line = strings.TrimSuffix(strings.TrimSuffix(line, "**"), "*")
		line = strings.TrimSuffix(line, "/")
		if line == ServiceDir {
			return true
		}
	}
	return false
}

// appendIgnoreLine appends ".swarmery/" to the file, on a line of its own even
// when the file's last line has no trailing newline. A missing file is created.
func appendIgnoreLine(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("planhome: read %s: %w", path, err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("planhome: open %s: %w", path, err)
	}
	line := ignoreLine + "\n"
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		line = "\n" + line
	}
	if _, err := f.WriteString(line); err != nil {
		_ = f.Close()
		return fmt.Errorf("planhome: append to %s: %w", path, err)
	}
	return f.Close()
}
