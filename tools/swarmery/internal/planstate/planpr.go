package planstate

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider/credstore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskmove"
)

var (
	// ErrNoProvider: no code host provider to push and open the PR with.
	ErrNoProvider = errors.New("planstate: no code host provider for this repository")
	// ErrNoOrigin: the repository has no origin to send the plan to.
	ErrNoOrigin = errors.New("planstate: the repository has no origin remote")
	// ErrIgnored: git ignores the plan's dir; such a plan stays local.
	ErrIgnored = errors.New("planstate: git ignores this plan, so it stays local")
	// ErrMerged: the plan is already in the default branch.
	ErrMerged = errors.New("planstate: the plan is already in the default branch")
	// ErrNotAPlan: the id is not a NNN-slug plan dir name.
	ErrNotAPlan = errors.New("planstate: not a plan id")
	// ErrNoDraft: the plan's dir holds no file to send.
	ErrNoDraft = errors.New("planstate: the plan's dir holds no file to send")
	// ErrBranchTaken: the host already has a branch of the name the plan's
	// branch would get, and it is not this plan's.
	ErrBranchTaken = errors.New("planstate: the host already has this plan branch")
)

// atticRel is where a draft that reached its plan branch leaves the operator's
// checkout to, under the repository root: kept, never deleted, and out of the
// way of the operator's next `git pull`.
const atticRel = ".swarmery/workspace/attic/plan-drafts"

// OpenPlanPR sends the local plan planID of h for review, through provider p:
//
//  1. a number the default branch (or another plan's branch on the host) took
//     meanwhile moves the plan to the next free one (SC-18): the plan's task
//     gets the new id and keeps the old one as an alias;
//  2. a working copy <data>/mirrors/<hash>-plan-<id> on a new branch plan/<id>
//     cut from origin/<default>;
//  3. the plan's files copied into it and committed as one commit
//     `docs(specs): add plan <id>` — the author is the repository's own git
//     identity, the commit carries nothing else;
//  4. the branch pushed (a failed push leaves everything as it was: the draft
//     in place, the plan local, the error recorded);
//  5. the draft moved out of the operator's checkout into
//     .swarmery/workspace/attic/plan-drafts/<id>-<time>/ — only when every
//     file of it is untracked and byte-identical to the commit, so nothing the
//     operator edited meanwhile is lost — and the stored paths of the plan
//     moved to the working copy;
//  6. the change request opened through the provider (a failed one keeps the
//     pushed branch and records the error; a retry only opens the PR).
//
// The working copy lives while the PR is open. A plan already under review is
// answered as it is; an ignored or merged plan is refused.
func OpenPlanPR(ctx context.Context, db *sql.DB, h planhome.Home, planID string, p repoprovider.Provider) (Info, error) {
	return OpenPlanPRWith(ctx, h, planID, Deps{DB: db, Provider: p})
}

// OpenPlanPRWith is OpenPlanPR with every dependency named.
func OpenPlanPRWith(ctx context.Context, h planhome.Home, planID string, deps Deps) (Info, error) {
	if deps.Provider == nil {
		return Info{}, ErrNoProvider
	}
	num, slug, ok := planhome.ParseDirName(planID)
	if !ok {
		return Info{}, fmt.Errorf("%w: %q", ErrNotAPlan, planID)
	}
	if h.RepoRoot == "" {
		return Info{}, ErrNoOrigin
	}
	repo := h.RepoRoot
	unlock := lockRepo(repo)
	defer unlock()

	info, err := Resolve(ctx, h, planID, deps)
	if err != nil {
		return info, err
	}
	switch {
	case info.Ignored:
		return info, ErrIgnored
	case info.State == Merged:
		return info, ErrMerged
	case info.State == PROpen:
		return info, nil
	}
	if !hasOrigin(ctx, repo) {
		return info, ErrNoOrigin
	}
	if err := fetch(ctx, repo); err != nil {
		deps.logf("planstate: fetch before opening the PR of %s: %v", planID, err)
	}
	ref, baseName, ok := defaultBranch(ctx, repo)
	if !ok {
		return info, ErrNoDefaultBranch
	}
	base, err := revParse(ctx, repo, ref)
	if err != nil {
		return info, fmt.Errorf("planstate: resolve %s: %w", ref, err)
	}

	// A retry after a push that went through: the working copy holds the
	// pushed commit, only the change request is missing.
	if row, ok, err := latestRow(ctx, deps.DB, repo, planID); err != nil {
		return info, err
	} else if ok && row.state == rowFailed && row.worktree != "" && isWorktree(row.worktree) {
		return finishPR(ctx, row, baseName, deps)
	}

	draft := filepath.Join(h.SpecsDir, planID)
	files, err := draftFiles(ctx, repo, planID)
	if err != nil {
		return info, err
	}
	if len(files) == 0 {
		return info, fmt.Errorf("%w: %s", ErrNoDraft, draft)
	}
	taskID, wsID, err := findTask(ctx, deps.DB, draft, planID)
	if err != nil {
		return info, err
	}

	newID := planID
	taken, err := numberTaken(ctx, repo, ref, num, planID, true)
	if err != nil {
		return info, err
	}
	if taken {
		n, err := planhome.NextNumber(h)
		if err != nil {
			return info, fmt.Errorf("planstate: next free number: %w", err)
		}
		newID = planhome.DirName(n, slug)
	}
	branch := "plan/" + newID
	if refExists(ctx, repo, "refs/remotes/origin/"+branch) {
		return info, fmt.Errorf("%w: %s", ErrBranchTaken, branch)
	}

	wt := branchWorktreeDir(deps.dataDir(), repo, newID)
	removeWorktree(ctx, repo, wt, branch, deps)
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		return info, fmt.Errorf("planstate: %w", err)
	}
	if _, err := git(ctx, repo, "worktree", "add", "--quiet", "--no-track", "-b", branch, wt, base); err != nil {
		return info, fmt.Errorf("planstate: add the plan branch's working copy: %w", err)
	}
	row := prRow{taskID: taskID, repo: repo, planID: newID, branch: branch, state: rowOpening, worktree: wt}
	if row.id, err = insertRow(ctx, deps.DB, row, deps.now()); err != nil {
		removeWorktree(ctx, repo, wt, branch, deps)
		return info, err
	}
	// Nothing reached the host: back to exactly where it was.
	failLocal := func(err error) (Info, error) {
		removeWorktree(ctx, repo, wt, branch, deps)
		row.state, row.worktree, row.planID, row.err = rowFailed, "", planID, redact(err)
		if uerr := updateRow(ctx, deps.DB, row, deps.now()); uerr != nil {
			deps.logf("%v", uerr)
		}
		return Info{State: Local, Dir: draft, Error: row.err}, err
	}

	dst := filepath.Join(wt, "specs", newID)
	for _, rel := range files {
		if err := copyFile(filepath.Join(draft, rel), filepath.Join(dst, rel)); err != nil {
			return failLocal(fmt.Errorf("planstate: copy %s: %w", rel, err))
		}
	}
	if _, err := git(ctx, wt, "add", "--", "specs/"+newID); err != nil {
		return failLocal(fmt.Errorf("planstate: stage the plan: %w", err))
	}
	if _, err := git(ctx, wt, "commit", "--quiet", "-m", "docs(specs): add plan "+newID); err != nil {
		return failLocal(fmt.Errorf("planstate: commit the plan: %w", err))
	}
	if err := deps.Provider.Push(ctx, targetFor(ctx, wt), branch); err != nil {
		return failLocal(err)
	}

	// The plan lives on its branch now: its task follows it there.
	if err := movePlan(ctx, deps.DB, taskmove.Rename{TaskID: taskID, WorkspaceID: wsID, OldID: planID, NewID: newID, At: deps.now()},
		draft, dst); err != nil {
		deps.logf("planstate: %v", err)
	}
	attic, err := moveDraftToAttic(ctx, h, planID, wt, newID, files, deps)
	if err != nil {
		deps.logf("planstate: the draft of %s stays in the checkout: %v", planID, err)
	}
	row.attic = attic
	return finishPR(ctx, row, baseName, deps)
}

// finishPR opens the change request of a pushed plan branch and records the
// answer.
func finishPR(ctx context.Context, row prRow, baseName string, deps Deps) (Info, error) {
	dir := filepath.Join(row.worktree, "specs", row.planID)
	title, body := planPRText(dir, row.planID, row.taskID)
	ref, err := repoprovider.OpenOrAdoptChangeRequest(ctx, deps.Provider, targetFor(ctx, row.worktree), repoprovider.ChangeRequest{
		Head:  row.branch,
		Base:  baseName,
		Title: title,
		Body:  body,
	})
	if err != nil {
		row.state, row.err = rowFailed, redact(err)
		if uerr := updateRow(ctx, deps.DB, row, deps.now()); uerr != nil {
			deps.logf("%v", uerr)
		}
		return Info{State: Local, Dir: dir, Branch: row.branch, Error: row.err}, err
	}
	row.state, row.err = rowOpen, ""
	row.prNumber, row.prURL, row.provider = ref.Number, ref.URL, string(ref.Provider)
	if err := updateRow(ctx, deps.DB, row, deps.now()); err != nil {
		return Info{}, err
	}
	return Info{State: PROpen, Dir: dir, Branch: row.branch, PRNumber: ref.Number, PRURL: ref.URL}, nil
}

// movePlan moves what the daemon stores about a plan from dir old to dir new,
// renaming its task when the id changed (r.OldID != r.NewID).
func movePlan(ctx context.Context, db *sql.DB, r taskmove.Rename, old, new string) error {
	if db == nil {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if r.OldID != r.NewID {
		if err := taskmove.RenameTask(tx, r); err != nil {
			tx.Rollback() //nolint:errcheck // the error below is the one to report
			return err
		}
	}
	if old != new {
		if err := taskmove.RewritePaths(tx, old, new, true); err != nil {
			tx.Rollback() //nolint:errcheck // the error below is the one to report
			return err
		}
	}
	return tx.Commit()
}

// findTask is the indexed task of the plan at dir (its 'plan' artifact), else
// the newest task carrying id; 0 when none is indexed.
func findTask(ctx context.Context, db *sql.DB, dir, id string) (taskID, wsID int64, err error) {
	if db == nil {
		return 0, 0, nil
	}
	err = db.QueryRowContext(ctx, `SELECT t.id, COALESCE(t.workspace_id, 0)
		FROM task_artifacts a JOIN tasks t ON t.id = a.task_id
		WHERE a.kind = 'plan' AND a.path IN (?, ?) ORDER BY t.id DESC LIMIT 1`,
		dir, dir+string(filepath.Separator)).Scan(&taskID, &wsID)
	if errors.Is(err, sql.ErrNoRows) {
		err = db.QueryRowContext(ctx, `SELECT id, COALESCE(workspace_id, 0) FROM tasks
			WHERE external_id = ? ORDER BY id DESC LIMIT 1`, id).Scan(&taskID, &wsID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("planstate: the task of %s: %w", id, err)
	}
	return taskID, wsID, nil
}

// draftFiles lists the files of specs/<id>/ git would track — committed or
// not, ignored ones left out — relative to the plan dir, sorted.
func draftFiles(ctx context.Context, repo, id string) ([]string, error) {
	prefix := "specs/" + id + "/"
	out, err := git(ctx, repo, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", prefix)
	if err != nil {
		return nil, fmt.Errorf("planstate: list the files of %s: %w", prefix, err)
	}
	seen := map[string]bool{}
	var files []string
	for _, p := range strings.Split(out, "\x00") {
		rel, ok := strings.CutPrefix(p, prefix)
		if !ok || rel == "" || seen[rel] {
			continue
		}
		fi, err := os.Lstat(filepath.Join(repo, filepath.FromSlash(p)))
		if err != nil || !fi.Mode().IsRegular() {
			continue // deleted on disk, or not a plain file
		}
		seen[rel] = true
		files = append(files, rel)
	}
	sort.Strings(files)
	return files, nil
}

// numberTaken reports whether plan number num is held by another plan: a
// specs/NNN-* dir of another name in the default branch (ref), or — when
// branches is set — in a plan/* branch on the host that is not the plan's own.
func numberTaken(ctx context.Context, repo, ref string, num int, planID string, branches bool) (bool, error) {
	holds := func(dirs []string) bool {
		for _, d := range dirs {
			if n, _, ok := planhome.ParseDirName(d); ok && n == num && d != planID {
				return true
			}
		}
		return false
	}
	dirs, err := planDirsInTree(ctx, repo, ref)
	if err != nil {
		return false, fmt.Errorf("planstate: read specs/ of %s: %w", ref, err)
	}
	if holds(dirs) || !branches {
		return holds(dirs), nil
	}
	others, err := remotePlanBranches(ctx, repo)
	if err != nil {
		return false, err
	}
	for name := range others {
		if name == planID {
			continue
		}
		if holds([]string{name}) {
			return true, nil
		}
		dirs, err := planDirsInTree(ctx, repo, "refs/remotes/origin/plan/"+name)
		if err != nil {
			continue // an unreadable branch takes no number
		}
		if holds(dirs) {
			return true, nil
		}
	}
	return false, nil
}

// moveDraftToAttic moves the draft specs/<id> out of the operator's checkout
// once its plan branch holds it: only when every file is untracked there and
// byte-identical to the commit at specs/<newID>/ of the working copy wt, so an
// edit made meanwhile is never lost. "" and nil when the draft stays for a
// reason that is not an error (a tracked file).
func moveDraftToAttic(ctx context.Context, h planhome.Home, id, wt, newID string, files []string, deps Deps) (string, error) {
	repo := h.RepoRoot
	draft := filepath.Join(h.SpecsDir, id)
	untracked, err := git(ctx, repo, "ls-files", "-z", "--others", "--exclude-standard", "--", "specs/"+id+"/")
	if err != nil {
		return "", err
	}
	isUntracked := map[string]bool{}
	for _, p := range strings.Split(untracked, "\x00") {
		if rel, ok := strings.CutPrefix(p, "specs/"+id+"/"); ok && rel != "" {
			isUntracked[rel] = true
		}
	}
	for _, rel := range files {
		if !isUntracked[rel] {
			return "", nil // tracked in the checkout: moving it would dirty the operator's branch
		}
	}

	committed, err := treeBlobs(ctx, wt, "HEAD", "specs/"+newID+"/")
	if err != nil {
		return "", err
	}
	if len(committed) != len(files) {
		return "", fmt.Errorf("the commit holds %d file(s), the draft %d", len(committed), len(files))
	}
	paths := make([]string, len(files))
	for i, rel := range files {
		paths[i] = filepath.Join(draft, rel)
	}
	hashes, err := gitIn(ctx, repo, []byte(strings.Join(paths, "\n")+"\n"), "hash-object", "--no-filters", "--stdin-paths")
	if err != nil {
		return "", err
	}
	got := strings.Fields(hashes)
	if len(got) != len(files) {
		return "", fmt.Errorf("hashed %d of %d draft files", len(got), len(files))
	}
	for i, rel := range files {
		if committed[rel] != got[i] {
			return "", fmt.Errorf("%s changed since it was committed", rel)
		}
	}

	root := filepath.Join(repo, filepath.FromSlash(atticRel))
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	// The attic ignores itself, so the moved draft never shows up in the
	// operator's `git status`.
	if ig := filepath.Join(root, ".gitignore"); !fileExists(ig) {
		if err := os.WriteFile(ig, []byte("*\n"), 0o644); err != nil {
			return "", err
		}
	}
	dst := filepath.Join(root, id+"-"+deps.now().UTC().Format("20060102T150405Z"))
	if err := os.Rename(draft, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// treeBlobs maps each file under prefix in rev's tree (relative to prefix) to
// its blob id.
func treeBlobs(ctx context.Context, dir, rev, prefix string) (map[string]string, error) {
	out, err := git(ctx, dir, "ls-tree", "-r", "-z", rev, "--", prefix)
	if err != nil {
		return nil, err
	}
	blobs := map[string]string{}
	for _, rec := range strings.Split(out, "\x00") {
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		f := strings.Fields(meta) // mode type sha
		if len(f) != 3 || f[1] != "blob" {
			continue
		}
		if rel, ok := strings.CutPrefix(p, prefix); ok && rel != "" {
			blobs[rel] = f[2]
		}
	}
	return blobs, nil
}

// removeWorktree drops the working copy wt and the local branch, best effort:
// what remains is a stale dir the next attempt clears again.
func removeWorktree(ctx context.Context, repo, wt, branch string, deps Deps) {
	if _, err := os.Stat(wt); err == nil {
		if _, err := git(ctx, repo, "worktree", "remove", "--force", wt); err != nil {
			if err := os.RemoveAll(wt); err != nil {
				deps.logf("planstate: remove %s: %v", wt, err)
			}
		}
	}
	_, _ = git(ctx, repo, "worktree", "prune")
	if branch != "" && refExists(ctx, repo, "refs/heads/"+branch) {
		if _, err := git(ctx, repo, "branch", "-D", branch); err != nil {
			deps.logf("planstate: delete branch %s: %v", branch, err)
		}
	}
}

// targetFor is the push/PR target of a checkout of the repository: its origin.
func targetFor(ctx context.Context, dir string) repoprovider.Target {
	t := repoprovider.Target{RepoDir: dir, RemoteName: repoprovider.DefaultRemote}
	if url, err := git(ctx, dir, "remote", "get-url", repoprovider.DefaultRemote); err == nil {
		if r, err := repoprovider.ParseRemote(strings.TrimSpace(url)); err == nil {
			t.Remote = r
		}
	}
	return t
}

var h1Re = regexp.MustCompile(`(?m)^#\s+(.+?)\s*$`)

// planPRText is the plan PR's title and body, from the plan's README: the
// title names the plan, the body carries the README's lead (everything above
// the phase table) and the plan's files, then the same trailer block phase PRs
// end with (Swarm-Plan instead of Swarm-Phase).
func planPRText(dir, id string, taskID int64) (title, body string) {
	readme, _ := os.ReadFile(filepath.Join(dir, "README.md"))
	text := string(readme)
	name := id
	if m := h1Re.FindStringSubmatch(text); m != nil {
		name = m[1]
	}
	title = fmt.Sprintf("Plan %s — %s", id, name)

	var lead []string
	sc := bufio.NewScanner(strings.NewReader(text))
	for first := true; sc.Scan(); {
		line := sc.Text()
		if first && strings.HasPrefix(line, "# ") {
			first = false
			continue
		}
		first = false
		if strings.HasPrefix(strings.TrimSpace(line), "|") || strings.HasPrefix(line, "## ") {
			break
		}
		lead = append(lead, line)
	}
	var b strings.Builder
	b.WriteString("## Plan\n\n")
	if s := strings.TrimSpace(strings.Join(lead, "\n")); s != "" {
		b.WriteString(s)
	} else {
		b.WriteString("_The plan's README has no lead._")
	}
	b.WriteString("\n\n## Files\n\n")
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		fmt.Fprintf(&b, "- `specs/%s/%s`\n", id, filepath.ToSlash(rel))
		return nil
	})
	b.WriteString("\n---\n\n")
	if taskID > 0 {
		fmt.Fprintf(&b, "Swarm-Plan: %d\n", taskID)
	}
	fmt.Fprintf(&b, "Plan: specs/%s/\n", id)
	return title, b.String()
}

// redact is an error's text with credentials scrubbed, for a row the
// dashboard shows.
func redact(err error) string {
	if err == nil {
		return ""
	}
	s := credstore.Redact(err.Error())
	if len(s) > 2000 {
		s = s[:2000] + "…"
	}
	return s
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
