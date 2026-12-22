package planhome

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Home is where one project keeps its plans.
type Home struct {
	ProjectPath string // project root
	RepoRoot    string // git repository that holds specs/
	SpecsDir    string // RepoRoot + "/specs"
}

// ErrNoHome: the project root is not a git repository and names no plansRepo.
// That is the ordinary state of a project that has never kept plans in its own
// tree, so callers skip it quietly.
var ErrNoHome = errors.New("project has no plans home")

// settingName is the .claude/project.json key that names the plans repository
// of a multi-repo project. Every configuration error names it, so the operator
// knows which line to fix.
const settingName = "plansRepo"

// Resolve finds the plans home of the project rooted at projectPath:
//
//  1. projectPath/.git exists (a dir, or a file in a linked worktree) → the
//     project root is the repository;
//  2. otherwise plansRepo from <projectPath>/.claude/project.json — a relative
//     path that, symlinks resolved, stays under the project root and holds .git;
//  3. otherwise ErrNoHome.
//
// A plansRepo that is absolute, climbs out of the project, or names a dir with
// no .git is an error naming the setting, never a silent ErrNoHome: the
// operator asked for a home and should hear why there is none.
func Resolve(projectPath string) (Home, error) {
	if projectPath == "" {
		return Home{}, ErrNoHome
	}
	root := filepath.Clean(projectPath)
	if exists(filepath.Join(root, ".git")) {
		return newHome(root, root), nil
	}

	rel, err := readPlansRepo(root)
	if err != nil {
		return Home{}, err
	}
	if rel == "" {
		return Home{}, ErrNoHome
	}
	repo, err := confine(root, rel)
	if err != nil {
		return Home{}, err
	}
	return newHome(root, repo), nil
}

// SpecsDir is Resolve reduced to the one path most callers need.
func SpecsDir(projectPath string) (string, error) {
	h, err := Resolve(projectPath)
	if err != nil {
		return "", err
	}
	return h.SpecsDir, nil
}

func newHome(project, repo string) Home {
	return Home{ProjectPath: project, RepoRoot: repo, SpecsDir: filepath.Join(repo, "specs")}
}

// readPlansRepo returns the trimmed plansRepo value, "" when the file or the
// key is absent.
func readPlansRepo(root string) (string, error) {
	path := filepath.Join(root, ".claude", "project.json")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("%s: read %s: %w", settingName, path, err)
	}
	var cfg struct {
		PlansRepo *string `json:"plansRepo"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", fmt.Errorf("%s: parse %s: %w", settingName, path, err)
	}
	if cfg.PlansRepo == nil {
		return "", nil
	}
	return strings.TrimSpace(*cfg.PlansRepo), nil
}

// confine turns the plansRepo value into an absolute repository path inside
// root, the same symlink confinement internal/repopath applies to Repo cells:
// lexical check first (no absolute path, no ".." escape), then the resolved
// path must still sit under the resolved root, so a symlink cannot smuggle the
// home out of the project.
func confine(root, rel string) (string, error) {
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "~") {
		return "", fmt.Errorf("%s %q: must be a path relative to the project root", settingName, rel)
	}
	clean := filepath.Clean(rel)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s %q: leaves the project root", settingName, rel)
	}
	candidate := filepath.Join(root, clean)

	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("%s %q: resolve project root: %w", settingName, rel, err)
	}
	realRepo, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("%s %q: %w", settingName, rel, err)
	}
	if !within(realRoot, realRepo) {
		return "", fmt.Errorf("%s %q: resolves to %s, outside the project root", settingName, rel, realRepo)
	}
	if !exists(filepath.Join(realRepo, ".git")) {
		return "", fmt.Errorf("%s %q: %s is not a git repository", settingName, rel, candidate)
	}
	return candidate, nil
}

// within reports whether p is root or a path below it.
func within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return r == "." || (r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)))
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// dirNameRe is the plan dir shape: a number of at least three digits, a dash,
// and a lower-case kebab slug.
var dirNameRe = regexp.MustCompile(`^(\d{3,})-([a-z0-9][a-z0-9-]*)$`)

// ParseDirName splits a plan dir name "NNN-slug" into its number and slug.
// Anything else under specs/ — constitution.md, a stray dir — is ok=false.
func ParseDirName(name string) (num int, slug string, ok bool) {
	m := dirNameRe.FindStringSubmatch(name)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, "", false
	}
	return n, m[2], true
}

// ErrLinkedPlan: a plan dir of specs/ is reached through a symlink.
var ErrLinkedPlan = errors.New("plan dir is a symlink")

// CheckPlanDir refuses, with ErrLinkedPlan, a specs/NNN-slug plan dir that is
// itself a symlink or sits in a symlinked specs/. A repository can commit
// either link, and every path check below a plan dir takes that dir as its
// root, so a link here would make a dir outside the repository the root the
// daemon reads and writes in. Links above specs/ are the machine's or the
// operator's (a symlinked home, macOS /var) and stay allowed, as does any dir
// not laid out as specs/NNN-slug. A missing dir is no error: it is the caller's
// question.
func CheckPlanDir(dir string) error {
	dir = filepath.Clean(dir)
	specs := filepath.Dir(dir)
	if _, _, ok := ParseDirName(filepath.Base(dir)); !ok || filepath.Base(specs) != "specs" {
		return nil
	}
	for _, p := range []string{specs, dir} {
		fi, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrLinkedPlan, p)
		}
	}
	return nil
}

// DirName is the inverse of ParseDirName: the number zero-padded to three digits.
func DirName(num int, slug string) string {
	return fmt.Sprintf("%03d-%s", num, slug)
}
