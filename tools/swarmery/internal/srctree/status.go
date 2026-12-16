package srctree

import (
	"bytes"
	"log"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Change states a path can carry.
const (
	StatusAdded     = "added"
	StatusModified  = "modified"
	StatusDeleted   = "deleted"
	StatusUntracked = "untracked"
	StatusRenamed   = "renamed"
)

// Status is the git change state of one root, keyed by root-relative,
// slash-separated path. A nil *Status reports no changes.
type Status struct {
	byPath  map[string]string
	dirs    map[string]bool     // every ancestor directory of a changed path ("" included)
	deleted map[string][]string // parent dir → names of its deleted direct children
}

func newStatus(byPath map[string]string) *Status {
	s := &Status{byPath: byPath, dirs: map[string]bool{}, deleted: map[string][]string{}}
	for p, st := range byPath {
		dir := path.Dir(p)
		if dir == "." {
			dir = ""
		}
		if st == StatusDeleted {
			s.deleted[dir] = append(s.deleted[dir], path.Base(p))
		}
		for d := dir; ; d = path.Dir(d) {
			if d == "." {
				d = ""
			}
			if s.dirs[d] {
				break
			}
			s.dirs[d] = true
			if d == "" {
				break
			}
		}
	}
	for _, names := range s.deleted {
		sort.Strings(names)
	}
	return s
}

// statusKey normalises a root-relative path the way Status stores it.
func statusKey(rel string) string {
	k := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if k == "." || k == "/" {
		return ""
	}
	return strings.TrimPrefix(k, "./")
}

// Of is rel's change state, nil when unchanged.
func (s *Status) Of(rel string) *string {
	if s == nil {
		return nil
	}
	st, ok := s.byPath[statusKey(rel)]
	if !ok {
		return nil
	}
	return &st
}

// HasChangesUnder reports whether any path below relDir ("" — the root) has
// changed, deleted ones included.
func (s *Status) HasChangesUnder(relDir string) bool {
	if s == nil {
		return false
	}
	return s.dirs[statusKey(relDir)]
}

// Deleted names relDir's deleted direct children — files gone from disk the
// listing shows as phantom entries. Sorted.
func (s *Status) Deleted(relDir string) []string {
	if s == nil {
		return nil
	}
	return s.deleted[statusKey(relDir)]
}

// ComputeStatus reads root's change state from git, locally only.
//
//   - checkout: the uncommitted state against HEAD, untracked files included.
//   - worktree: everything the branch changed since it forked from LocalBase
//     (committed or not, compared against the working tree), plus untracked
//     files. No base → read like a checkout.
//   - project: each repository in repos read as a checkout, its paths
//     prefixed with the repo's path relative to the project. A repo that
//     fails is logged and left out.
func ComputeStatus(root Root, repos []string) (*Status, error) {
	if root.Kind != KindProject {
		m, err := repoStatus(root.Path, root.Kind == KindWorktree)
		if err != nil {
			return nil, err
		}
		return newStatus(m), nil
	}
	realRoot := evalOr(root.Path)
	all := map[string]string{}
	for _, repo := range repos {
		prefix, ok := within(realRoot, evalOr(repo))
		if !ok {
			continue
		}
		m, err := repoStatus(repo, false)
		if err != nil {
			log.Printf("srctree: status %s: %v", repo, err)
			continue
		}
		for p, st := range m {
			if prefix != "" {
				p = filepath.ToSlash(prefix) + "/" + p
			}
			all[p] = st
		}
	}
	return newStatus(all), nil
}

// repoStatus is one checkout's change map, repo-relative paths.
func repoStatus(dir string, againstBase bool) (map[string]string, error) {
	if againstBase {
		if base := LocalBase(dir); base != "" {
			if mb := mergeBase(dir, base); mb != "" {
				return branchStatus(dir, mb)
			}
		}
	}
	out, err := gitOutput(dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	parsePorcelainZ(out, m, false)
	return m, nil
}

// branchStatus is the working tree against the merge-base mb (which covers
// both the branch's commits and uncommitted edits to tracked files), plus the
// untracked files git status adds on top.
func branchStatus(dir, mb string) (map[string]string, error) {
	out, err := gitOutput(dir, "diff", "--name-status", "-z", "--find-renames", "--no-color", "--no-ext-diff", mb, "--")
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	parseNameStatusZ(out, m)
	st, err := gitOutput(dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	parsePorcelainZ(st, m, true)
	return m, nil
}

// parsePorcelainZ reads `git status --porcelain=v1 -z`: "XY path\0", with a
// second "\0orig" path after a rename or copy. untrackedOnly keeps "??"
// records alone.
func parsePorcelainZ(b []byte, into map[string]string, untrackedOnly bool) {
	recs := bytes.Split(b, []byte{0})
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if len(rec) < 4 {
			continue
		}
		x, y, p := rec[0], rec[1], string(rec[3:])
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			i++ // the original path follows; the new one is what is on disk
		}
		if untrackedOnly && !(x == '?' && y == '?') {
			continue
		}
		if st := porcelainState(x, y); st != "" {
			into[p] = st
		}
	}
}

func porcelainState(x, y byte) string {
	switch {
	case x == '?' && y == '?':
		return StatusUntracked
	case x == '!':
		return ""
	case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
		return StatusModified // unmerged
	case x == 'R' || y == 'R':
		return StatusRenamed
	case x == 'C' || y == 'C':
		return StatusAdded
	case x == 'A' && y == 'D':
		return "" // added to the index, then removed from disk: in neither HEAD nor the tree
	case x == 'D' || y == 'D':
		return StatusDeleted
	case x == 'A':
		return StatusAdded
	default:
		return StatusModified
	}
}

// parseNameStatusZ reads `git diff --name-status -z`: "S\0path\0", or
// "R<score>\0old\0new\0" / "C<score>\0old\0new\0".
func parseNameStatusZ(b []byte, into map[string]string) {
	recs := bytes.Split(b, []byte{0})
	for i := 0; i < len(recs); i++ {
		tok := recs[i]
		if len(tok) == 0 {
			continue
		}
		if i+1 >= len(recs) {
			return
		}
		p := string(recs[i+1])
		i++
		var st string
		switch tok[0] {
		case 'R', 'C':
			if i+1 >= len(recs) {
				return
			}
			p = string(recs[i+1])
			i++
			st = StatusRenamed
			if tok[0] == 'C' {
				st = StatusAdded
			}
		case 'A':
			st = StatusAdded
		case 'D':
			st = StatusDeleted
		default:
			st = StatusModified
		}
		into[p] = st
	}
}

// StatusCache keeps each root's Status for ttl, and only while the
// repositories' HEAD and index are the ones it was computed against.
type StatusCache struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[string]statusEntry
}

type statusEntry struct {
	key string
	at  time.Time
	st  *Status
}

// NewStatusCache makes a cache whose entries live at most ttl.
func NewStatusCache(ttl time.Duration) *StatusCache {
	return &StatusCache{ttl: ttl, entries: map[string]statusEntry{}}
}

// Get is root's Status, computed afresh when the cached one is older than the
// ttl or a repository's HEAD or index moved since.
func (c *StatusCache) Get(root Root, repos []string) (*Status, error) {
	key := statusCacheKey(root, repos)
	c.mu.Lock()
	e, ok := c.entries[root.ID]
	c.mu.Unlock()
	if ok && e.key == key && time.Since(e.at) < c.ttl {
		return e.st, nil
	}
	st, err := ComputeStatus(root, repos)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.entries[root.ID] = statusEntry{key: key, at: time.Now(), st: st}
	c.mu.Unlock()
	return st, nil
}

// Invalidate drops the cached Status of one root.
func (c *StatusCache) Invalidate(rootID string) {
	c.mu.Lock()
	delete(c.entries, rootID)
	c.mu.Unlock()
}

// statusCacheKey is root.ID plus, per repository, HEAD and the index's mtime.
func statusCacheKey(root Root, repos []string) string {
	dirs := repos
	if root.Kind != KindProject {
		dirs = []string{root.Path}
	}
	var b strings.Builder
	b.WriteString(root.ID)
	for _, d := range dirs {
		head, index := headAndIndex(d)
		b.WriteString("|" + d + "@" + head)
		if st, err := os.Stat(index); err == nil && index != "" {
			b.WriteString("#" + st.ModTime().Format(time.RFC3339Nano))
		}
	}
	return b.String()
}

// headAndIndex is the checkout's HEAD commit ("" when unborn) and the
// absolute path of its index file (a linked worktree has its own).
func headAndIndex(dir string) (head, index string) {
	out, err := gitOutput(dir, "rev-parse", "--git-path", "index", "HEAD")
	if err != nil {
		out, err = gitOutput(dir, "rev-parse", "--git-path", "index")
		if err != nil {
			return "", ""
		}
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	index = strings.TrimSpace(lines[0])
	if index != "" && !filepath.IsAbs(index) {
		index = filepath.Join(dir, index)
	}
	if len(lines) > 1 {
		head = strings.TrimSpace(lines[1])
	}
	return head, index
}
