package srctree

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
)

// MaxDiffBytes caps the patch Diff returns.
const MaxDiffBytes = 200 << 10

// Diff is the unified patch of one root-relative file, measured the way
// ComputeStatus measures it: a checkout against HEAD, a worktree against its
// merge-base with LocalBase (working tree included), an untracked file
// against nothing. A file whose state is unchanged has an empty patch, as
// does any file in a project root outside every repository. A patch longer
// than MaxDiffBytes is cut at a line end and reported truncated.
//
// rel is confined like Resolve's: absolute paths, `..` and .git are refused,
// and an existing path must resolve inside the root. A path missing from
// disk is allowed — a deleted file still has a diff. Secret checks are the
// caller's.
func Diff(root Root, rel string) (patch string, truncated bool, err error) {
	clean, err := cleanRel(rel)
	if err != nil {
		return "", false, err
	}
	if clean == "" {
		return "", false, ErrNotFile
	}
	if _, err := Resolve(root.Path, rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false, err
	}

	repo, against := root.Path, "HEAD"
	if root.Kind == KindProject {
		realRoot := evalOr(root.Path)
		repo = nearestRepo(realRoot, filepath.Join(realRoot, filepath.Dir(clean)))
		if repo == "" {
			return "", false, nil
		}
		clean, err = filepath.Rel(repo, filepath.Join(realRoot, clean))
		if err != nil {
			return "", false, err
		}
	}
	p := filepath.ToSlash(clean)

	untracked, err := gitOutput(repo, "ls-files", "-z", "--others", "--exclude-standard", "--", p)
	if err != nil {
		return "", false, err
	}
	var args []string
	if len(untracked) > 0 {
		args = []string{"diff", "--no-index", "--no-color", "--no-ext-diff", "--", "/dev/null", p}
	} else {
		if root.Kind == KindWorktree {
			if base := LocalBase(repo); base != "" {
				if mb := mergeBase(repo, base); mb != "" {
					against = mb
				}
			}
		}
		args = []string{"diff", "--no-color", "--no-ext-diff", against, "--", p}
	}

	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	w := &capWriter{max: MaxDiffBytes}
	if err := runGit(ctx, repo, w, args...); err != nil {
		var ee *exec.ExitError
		// --no-index exits 1 when the sides differ, which they always do here.
		if !(len(untracked) > 0 && errors.As(err, &ee) && ee.ExitCode() == 1) {
			return "", false, err
		}
	}
	out := w.buf
	if w.over {
		if i := bytes.LastIndexByte(out, '\n'); i >= 0 {
			out = out[:i+1]
		}
	}
	return string(out), w.over, nil
}

// capWriter keeps the first max bytes written to it and notes whether more
// arrived; the rest is drained so the writer never blocks git.
type capWriter struct {
	buf  []byte
	max  int
	over bool
}

func (w *capWriter) Write(p []byte) (int, error) {
	room := w.max - len(w.buf)
	if len(p) > room {
		if room > 0 {
			w.buf = append(w.buf, p[:room]...)
		}
		w.over = true
		return len(p), nil
	}
	w.buf = append(w.buf, p...)
	return len(p), nil
}
