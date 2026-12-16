package srctree

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// Entry is one child of a listed directory.
type Entry struct {
	Name    string `json:"name"`
	Type    string `json:"type"` // dir | file | symlink
	Size    int64  `json:"size"`
	Ignored bool   `json:"ignored"`
	Secret  bool   `json:"secret"`
	// Status is the file's change state (see Status), nil when unchanged;
	// HasChanges marks a directory with a changed path below it.
	Status     *string `json:"status"`
	HasChanges bool    `json:"hasChanges"`
}

// checkIgnoreTimeout bounds the one git call a listing makes.
const checkIgnoreTimeout = 10 * time.Second

// List returns one directory level of rootPath at rel: .git skipped, dirs
// first then everything else, each group by case-insensitive name. Ignored
// comes from one `git check-ignore` batch in the nearest repository at or
// above the directory (within the root); no repository → nothing ignored.
// st (may be nil) fills Status and HasChanges, and adds each deleted direct
// child as a phantom file entry with Status "deleted".
func List(rootPath, rel string, sec *SecretMatcher, st *Status) ([]Entry, error) {
	abs, err := Resolve(rootPath, rel)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, ErrNotDir
	}
	ents, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}

	realRoot := evalOr(rootPath)
	resolvedRel, _ := within(realRoot, abs)
	cleanIn, _ := cleanRel(rel)

	out := make([]Entry, 0, len(ents))
	for _, de := range ents {
		name := de.Name()
		if isGitName(name) {
			continue
		}
		e := Entry{Name: name}
		switch {
		case de.Type()&os.ModeSymlink != 0:
			e.Type = "symlink"
		case de.IsDir():
			e.Type = "dir"
		default:
			e.Type = "file"
			if info, err := de.Info(); err == nil {
				e.Size = info.Size()
			}
		}
		e.Secret = sec.Match(filepath.Join(resolvedRel, name)) ||
			(cleanIn != resolvedRel && sec.Match(filepath.Join(cleanIn, name)))
		if e.Type == "dir" {
			e.HasChanges = st.HasChangesUnder(filepath.Join(resolvedRel, name))
		} else {
			e.Status = st.Of(filepath.Join(resolvedRel, name))
		}
		out = append(out, e)
	}

	present := make(map[string]bool, len(out))
	for _, e := range out {
		present[e.Name] = true
	}
	for _, name := range st.Deleted(resolvedRel) {
		if present[name] || isGitName(name) {
			continue
		}
		deleted := StatusDeleted
		out = append(out, Entry{
			Name:   name,
			Type:   "file",
			Secret: sec.Match(filepath.Join(resolvedRel, name)),
			Status: &deleted,
		})
	}

	if repo := nearestRepo(realRoot, abs); repo != "" && len(out) > 0 {
		ignored := checkIgnored(repo, abs, out)
		for i := range out {
			out[i].Ignored = ignored[out[i].Name]
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		di, dj := out[i].Type == "dir", out[j].Type == "dir"
		if di != dj {
			return di
		}
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// nearestRepo walks from dir up to root (inclusive) and returns the first
// directory holding a .git entry, or "".
func nearestRepo(root, dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if isRepo(d) {
			return d
		}
		if d == root {
			return ""
		}
		if _, ok := within(root, d); !ok || filepath.Dir(d) == d {
			return ""
		}
	}
}

// checkIgnored asks git, in one call, which of dir's entries the repository
// ignores. A git failure is logged and reported as "nothing ignored" — the
// flag is a hint, never worth failing the listing for.
func checkIgnored(repo, dir string, es []Entry) map[string]bool {
	byPath := make(map[string]string, len(es))
	var in bytes.Buffer
	for _, e := range es {
		p, err := filepath.Rel(repo, filepath.Join(dir, e.Name))
		if err != nil {
			continue
		}
		p = filepath.ToSlash(p)
		byPath[p] = e.Name
		in.WriteString(p)
		in.WriteByte(0)
	}

	ctx, cancel := context.WithTimeout(context.Background(), checkIgnoreTimeout)
	defer cancel()
	cmd := spawncount.CommandContext(ctx, "srctree.checkignore", "git", "-C", repo, "check-ignore", "--stdin", "-z")
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	cmd.Stdin = &in
	outb, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1 {
			return nil // exit 1: none of the paths is ignored
		}
		log.Printf("srctree: check-ignore %s: %v", repo, err)
		return nil
	}
	res := map[string]bool{}
	for _, p := range bytes.Split(outb, []byte{0}) {
		if name, ok := byPath[string(p)]; ok {
			res[name] = true
		}
	}
	return res
}
