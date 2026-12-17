package planfiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Entry is one file or directory of a plan dir.
type Entry struct {
	Path     string    `json:"path"` // plan-relative, "/"-separated
	Type     string    `json:"type"` // "file" | "dir"
	Size     int64     `json:"size"`
	ModTime  time.Time `json:"modTime"`
	Editable bool      `json:"editable"` // true only for *.md
}

// Resolve refusals.
var (
	ErrAbsolute = errors.New("absolute path")
	ErrEscape   = errors.New("path escapes plan dir")
	ErrKind     = errors.New("unsupported file type")
)

// Listing bounds: a plan dir with thousands of files (a stray node_modules) is
// cut short and reported as truncated.
const (
	MaxEntries = 500
	MaxDepth   = 4
)

// readableExts are the extensions Resolve serves.
var readableExts = map[string]bool{".md": true, ".json": true, ".yaml": true, ".yml": true, ".txt": true}

// Readable reports whether rel has an extension the plan file reader serves.
func Readable(rel string) bool {
	return readableExts[strings.ToLower(filepath.Ext(rel))]
}

// List walks planDir recursively. Names starting with "." are skipped (with
// their subtree), symlinks are listed as files of size 0 and never followed.
// Within each directory dirs come before files, each group ordered by name
// case-insensitively, and a dir's entry precedes its contents. More than
// MaxEntries entries, or a directory deeper than MaxDepth, sets truncated.
func List(planDir string) (entries []Entry, truncated bool, err error) {
	entries = []Entry{}
	var walk func(abs, rel string, depth int) error
	walk = func(abs, rel string, depth int) error {
		des, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		des = sortDirEntries(des)
		for _, de := range des {
			name := de.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if len(entries) >= MaxEntries {
				truncated = true
				return nil
			}
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			info, err := de.Info()
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue // vanished mid-walk
				}
				return err
			}
			if de.Type()&fs.ModeSymlink != 0 {
				entries = append(entries, Entry{Path: childRel, Type: "file", ModTime: info.ModTime(), Editable: isMarkdown(name)})
				continue
			}
			if de.IsDir() {
				entries = append(entries, Entry{Path: childRel, Type: "dir", ModTime: info.ModTime()})
				if depth+1 >= MaxDepth {
					if hasVisibleChild(filepath.Join(abs, name)) {
						truncated = true
					}
					continue
				}
				if err := walk(filepath.Join(abs, name), childRel, depth+1); err != nil {
					return err
				}
				if truncated && len(entries) >= MaxEntries {
					return nil
				}
				continue
			}
			entries = append(entries, Entry{Path: childRel, Type: "file", Size: info.Size(), ModTime: info.ModTime(), Editable: isMarkdown(name)})
		}
		return nil
	}
	if err := walk(planDir, "", 0); err != nil {
		return nil, false, err
	}
	return entries, truncated, nil
}

// sortDirEntries orders dirs first, then the rest, by case-insensitive name
// (the exact name breaks ties so the order is total). A symlink counts as a file.
func sortDirEntries(des []fs.DirEntry) []fs.DirEntry {
	isDir := func(d fs.DirEntry) bool { return d.IsDir() && d.Type()&fs.ModeSymlink == 0 }
	sort.SliceStable(des, func(i, j int) bool {
		di, dj := isDir(des[i]), isDir(des[j])
		if di != dj {
			return di
		}
		li, lj := strings.ToLower(des[i].Name()), strings.ToLower(des[j].Name())
		if li != lj {
			return li < lj
		}
		return des[i].Name() < des[j].Name()
	})
	return des
}

func hasVisibleChild(dir string) bool {
	des, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, de := range des {
		if !strings.HasPrefix(de.Name(), ".") {
			return true
		}
	}
	return false
}

func isMarkdown(name string) bool { return strings.EqualFold(filepath.Ext(name), ".md") }

// Resolve confines rel to planDir and returns the absolute path inside it.
//
//   - an absolute rel → ErrAbsolute;
//   - any ".." segment (before or after cleaning) → ErrEscape: a traversal is
//     refused, never clamped to a file that happens to sit inside the dir;
//   - planDir and the target are resolved through EvalSymlinks and the target
//     must lie strictly under the real plan dir → otherwise ErrEscape;
//   - an extension outside Readable → ErrKind.
//
// A missing file whose parent resolves inside the plan dir returns the path it
// would have together with an error wrapping fs.ErrNotExist, so a writer can
// still create it; a missing parent returns "" and fs.ErrNotExist.
func Resolve(planDir, rel string) (string, error) {
	if rel == "" {
		return "", ErrEscape
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) || filepath.VolumeName(rel) != "" {
		return "", ErrAbsolute
	}
	slashed := filepath.ToSlash(rel)
	for _, seg := range strings.Split(slashed, "/") {
		if seg == ".." {
			return "", ErrEscape
		}
	}
	clean := filepath.Clean(filepath.FromSlash(slashed))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrEscape
	}
	if !Readable(clean) {
		return "", ErrKind
	}
	root, err := filepath.EvalSymlinks(planDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, clean)
	parent, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("plan file %s: %w", rel, fs.ErrNotExist)
		}
		return "", err
	}
	if !within(root, parent) {
		return "", ErrEscape
	}
	final := filepath.Join(parent, filepath.Base(target))
	real, err := filepath.EvalSymlinks(final)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// A dangling symlink must not hand a writer a path that lands outside.
			if fi, lerr := os.Lstat(final); lerr == nil && fi.Mode()&fs.ModeSymlink != 0 {
				return "", ErrEscape
			}
			return final, fmt.Errorf("plan file %s: %w", rel, fs.ErrNotExist)
		}
		return "", err
	}
	if real == root || !within(root, real) {
		return "", ErrEscape
	}
	return final, nil
}

// within reports whether p is root or lies under it.
func within(root, p string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}
