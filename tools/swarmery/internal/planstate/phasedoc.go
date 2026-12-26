package planstate

// Where a phase document is read from (phase 13, SC-19, SC-20).
//
// A merged plan's phase runs on a branch of the plans home's own repository
// and edits its document there (the branch mode): until the phase's PR lands,
// the freshest copy of the document is in that run's worktree while the run
// lasts, then on its branch. A phase of a merged plan that runs in another
// repository is lent its document, and the returned copy is kept in the plan's
// overlay dir, because the mirror the plan is read from is read-only. PhaseDoc
// is the one order every reader of a phase document uses — the dashboard's doc
// endpoint and the scanner that counts a phase's ticks — so the two never
// disagree about what a phase has done.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
)

// The sources PhaseDoc answers from, in the order it tries them. Stable wire
// values: the doc endpoint returns them as `origin`.
const (
	OriginWorktree = "worktree"
	OriginBranch   = "branch"
	OriginOverlay  = "overlay"
	OriginMain     = "main"
)

// overlayDirName is the dir under the project's service workspace that holds
// the overlays, one dir per plan.
const overlayDirName = "plan-record"

// maxPhaseDocBytes caps a phase document read from a worktree or a branch: a
// phase doc is tens of kilobytes.
const maxPhaseDocBytes = 4 << 20

// OverlayDir is where the returned documents of a merged plan's lend-mode
// phases are kept: <project>/.swarmery/workspace/plan-record/<id>. Outside git
// until phase 14 carries its content into the plan's record branch.
func OverlayDir(h planhome.Home, planID string) string {
	return filepath.Join(planhome.ServiceWorkspace(h.ProjectPath), overlayDirName, planID)
}

// RunRef names the run whose copy of a phase document PhaseDoc may read.
type RunRef struct {
	// Repo is the repository that holds the run's branch; "" is the plans
	// home's repository.
	Repo string
	// Branch is the run's branch; "" when the phase has no run.
	Branch string
	// Worktree is the run's live worktree; "" lets PhaseDoc find the worktree
	// that has Branch checked out, if any.
	Worktree string
}

// PhaseDoc reads relPath — a file of the plan, relative to its dir — from the
// first of these that has it:
//
//  1. the run's live worktree (specs/<id>/<relPath> in it) — OriginWorktree;
//  2. the run's branch (`git cat-file blob <branch>:specs/<id>/<relPath>`) —
//     OriginBranch;
//  3. the plan's overlay dir (OverlayDir) — OriginOverlay;
//  4. the plan's own dir (info.Dir) — OriginMain.
//
// A run's copy (1, 2) gives way to the overlay once the default branch has held
// it (the phase landed, so the branch has nothing newer), or when the overlay's
// edit was made on top of that very copy.
//
// The run's copies (1, 2) and the overlay (3) are read for a merged plan only:
// a local plan's phases are lent and copied back into info.Dir, so a branch of
// theirs never carries the document's progress. A relPath that leaves the plan's
// dir is refused; a document none of the sources holds is an fs.ErrNotExist
// error.
func PhaseDoc(ctx context.Context, info Info, h planhome.Home, relPath string, run RunRef) (content []byte, origin string, err error) {
	if relPath == "" || filepath.IsAbs(relPath) || !filepath.IsLocal(relPath) {
		return nil, "", fmt.Errorf("planstate: %q is not a path inside the plan", relPath)
	}
	rel := filepath.Clean(relPath)
	if info.Dir == "" {
		return nil, "", fmt.Errorf("planstate: the plan has no dir to read %s from: %w", rel, fs.ErrNotExist)
	}
	planID := filepath.Base(info.Dir)
	if info.State == Merged {
		var overlay []byte
		hasOverlay := false
		if h.ProjectPath != "" {
			if b, err := readCapped(filepath.Join(OverlayDir(h, planID), rel)); err == nil {
				overlay, hasOverlay = b, true
			}
		}
		if b, from, ok := runDoc(ctx, h, planID, rel, run); ok {
			outranked := hasOverlay && readRecordState(h, planID).Bases[filepath.ToSlash(rel)].Sum == docSum(b)
			if !outranked && !landedDoc(ctx, h, planID, rel, run, b) {
				return b, from, nil
			}
		}
		if hasOverlay {
			return overlay, OriginOverlay, nil
		}
	}
	b, err := readCapped(filepath.Join(info.Dir, rel))
	if err != nil {
		return nil, "", err
	}
	return b, OriginMain, nil
}

// runDoc is the run's own copy of rel: its live worktree's, else its branch's.
func runDoc(ctx context.Context, h planhome.Home, planID, rel string, run RunRef) (content []byte, origin string, ok bool) {
	if run.Branch == "" || strings.HasPrefix(run.Branch, "-") {
		return nil, "", false
	}
	repo := run.Repo
	if repo == "" {
		repo = h.RepoRoot
	}
	treeRel := path.Join("specs", planID, filepath.ToSlash(rel))
	wt := run.Worktree
	if wt == "" && repo != "" {
		wt = worktreeOf(ctx, repo, run.Branch)
	}
	if wt != "" {
		if b, err := readInTree(wt, treeRel); err == nil {
			return b, OriginWorktree, true
		}
	}
	if repo != "" {
		if b, ok := blobAt(ctx, repo, run.Branch, treeRel); ok {
			return b, OriginBranch, true
		}
	}
	return nil, "", false
}

// landedDoc reports whether content, the run's copy of rel, has reached the
// default branch (as last fetched): the default branch held exactly it at some
// commit since the run's branch was cut. A squash merge leaves no ancestry, so
// the content is what tells.
func landedDoc(ctx context.Context, h planhome.Home, planID, rel string, run RunRef, content []byte) bool {
	repo := run.Repo
	if repo == "" {
		repo = h.RepoRoot
	}
	ref, _, ok := defaultBranch(ctx, repo)
	if !ok {
		return false
	}
	base := ""
	for _, tip := range []string{"refs/heads/" + run.Branch, "refs/remotes/origin/" + run.Branch} {
		if out, err := git(ctx, repo, "merge-base", ref, tip); err == nil {
			base = strings.TrimSpace(out)
			break
		}
	}
	if base == "" {
		return false
	}
	treeRel := path.Join("specs", planID, filepath.ToSlash(rel))
	// The fork point itself counts: a copy equal to it has no edit of its own
	// (and after a merge commit the fork point is the branch's tip).
	revs := []string{base}
	if out, err := git(ctx, repo, "rev-list", base+".."+ref, "--", treeRel); err == nil {
		revs = append(revs, strings.Fields(out)...)
	}
	for _, rev := range revs {
		if b, ok := catBlob(ctx, repo, rev, treeRel); ok && bytes.Equal(b, content) {
			return true
		}
	}
	return false
}

// worktreeOf is the path of the worktree of repo that has branch checked out,
// or "" when none does (or git cannot say).
func worktreeOf(ctx context.Context, repo, branch string) string {
	out, err := git(ctx, repo, "worktree", "list", "--porcelain")
	if err != nil {
		return ""
	}
	want := "branch refs/heads/" + branch
	cur := ""
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "worktree "):
			cur = strings.TrimPrefix(line, "worktree ")
		case line == want && cur != "":
			return cur
		case line == "":
			cur = ""
		}
	}
	return ""
}

// blobAt is the file treeRel at the tip of branch in repo — the local branch,
// else origin's copy of it.
func blobAt(ctx context.Context, repo, branch, treeRel string) ([]byte, bool) {
	for _, ref := range []string{"refs/heads/" + branch, "refs/remotes/origin/" + branch} {
		out, err := git(ctx, repo, "cat-file", "blob", ref+":"+treeRel)
		if err == nil && len(out) <= maxPhaseDocBytes {
			return []byte(out), true
		}
	}
	return nil, false
}

// readInTree reads treeRel (slash-separated) under root, refusing a symlink on
// any component: a run's worktree is the executor's tree, and a link planted in
// it must never hand a reader the bytes of a file outside it.
func readInTree(root, treeRel string) ([]byte, error) {
	cur := root
	for _, part := range strings.Split(treeRel, "/") {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			return nil, err
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("planstate: %s is a symlink", cur)
		}
	}
	return readCapped(cur)
}

// readCapped reads a regular file of at most maxPhaseDocBytes.
func readCapped(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("planstate: %s is not a regular file", p)
	}
	var buf bytes.Buffer
	n, err := io.Copy(&buf, io.LimitReader(f, maxPhaseDocBytes+1))
	if err != nil {
		return nil, err
	}
	if n > maxPhaseDocBytes {
		return nil, errors.New("planstate: " + p + " is too large for a phase document")
	}
	return buf.Bytes(), nil
}
