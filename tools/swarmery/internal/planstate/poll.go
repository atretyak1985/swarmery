package planstate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskmove"
)

// Poller follows the open plan PRs (plan_prs state open) on the code host. The
// daemon's change-request poller (internal/repoprovider/landpoll) runs it on
// every tick:
//
//   - merged → the mirror is refreshed, the plan's stored paths move to it,
//     the branch's working copy and local branch go;
//   - closed without merging → the plan returns to the operator's checkout
//     (copied back when the checkout no longer has it) and reads local again;
//   - still open → Renumber, in case the default branch took its number;
//
// and then the merged plans' records (pollRecords): a record PR merged or
// closed, an overlay due to be flushed.
//
// Every pass is a no-op with SWARMERY_PLAN_BRANCH_MODE off.
type Poller struct {
	DB *sql.DB
	// Provider builds the code host provider of a repository (production:
	// repoprovider.Detect + providers.Factory). nil → the pass does nothing.
	Provider func(ctx context.Context, repoDir string) (repoprovider.Provider, error)
	// DataDir is the daemon's data dir; "" → $HOME/.swarmery.
	DataDir string
	// Publish announces that a plan's state changed (production: the api's
	// plan_updated publisher). nil → none.
	Publish func(taskID int64)
	Logf    func(format string, args ...any)
	Now     func() time.Time
}

func (p *Poller) deps(prov repoprovider.Provider) Deps {
	return Deps{DB: p.DB, Provider: prov, DataDir: p.DataDir, Now: p.Now, Logf: p.Logf}
}

func (p *Poller) logf(format string, args ...any) {
	if p.Logf != nil {
		p.Logf(format, args...)
	}
}

func (p *Poller) publish(taskID int64) {
	if p.Publish != nil && taskID > 0 {
		p.Publish(taskID)
	}
}

// homeOfRepo is the plans home of a repository root a plan_prs row names.
func homeOfRepo(repo string) planhome.Home {
	return planhome.Home{ProjectPath: repo, RepoRoot: repo, SpecsDir: filepath.Join(repo, "specs")}
}

// PollPlanPRs reads every open plan PR once. checked counts the PRs read,
// changed the ones whose plan moved (merged, closed, renumbered).
func (p *Poller) PollPlanPRs(ctx context.Context) (checked, changed int, err error) {
	if p == nil || p.DB == nil || p.Provider == nil || !BranchMode() {
		return 0, 0, nil
	}
	rows, err := openRows(ctx, p.DB)
	if err != nil {
		return 0, 0, err
	}
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return checked, changed, err
		}
		checked++
		moved, err := p.pollOne(ctx, r)
		if err != nil {
			p.logf("planstate: plan PR of %s (%s): %v", r.planID, r.branch, err)
		}
		if moved {
			changed++
			p.publish(r.taskID)
		}
		if _, err := p.DB.ExecContext(ctx, `UPDATE plan_prs SET checked_at = ? WHERE id = ?`,
			ts(p.deps(nil).now()), r.id); err != nil {
			return checked, changed, fmt.Errorf("planstate: stamp plan PR %d: %w", r.id, err)
		}
	}
	rc, rch := p.pollRecords(ctx)
	return checked + rc, changed + rch, nil
}

// pollRecords is the record pass of a tick (SC-21), for every project that
// keeps plans in specs/: an open record PR the host reports merged refreshes
// the mirror and prunes from the overlay what the default branch now holds;
// one reported closed is marked so (the next flush takes a new branch); and an
// overlay last written SWARMERY_PLAN_RECORD_FLUSH_SECONDS ago (0 = never on
// its own) and not flushed since is flushed. Failures are logged.
func (p *Poller) pollRecords(ctx context.Context) (checked, changed int) {
	for _, h := range p.recordHomes(ctx) {
		for _, id := range recordIDs(h) {
			if ctx.Err() != nil {
				return checked, changed
			}
			c, ch := p.pollRecord(ctx, h, id)
			checked += c
			changed += ch
		}
	}
	return checked, changed
}

func (p *Poller) pollRecord(ctx context.Context, h planhome.Home, id string) (checked, changed int) {
	st := readRecordState(h, id)
	var prov repoprovider.Provider
	provider := func() repoprovider.Provider {
		if prov == nil {
			if pr, err := p.Provider(ctx, h.RepoRoot); err == nil {
				prov = pr
			}
		}
		return prov
	}
	if st.State == recordOpen && (st.PRURL != "" || st.PRNumber > 0) {
		if pr := provider(); pr != nil {
			checked++
			next := refreshRecordPR(ctx, h.RepoRoot, st, p.deps(pr))
			switch next.State {
			case recordMerged:
				if err := RefreshMirror(ctx, h, p.deps(nil)); err != nil && !errors.Is(err, ErrNoDefaultBranch) {
					p.logf("planstate: refresh the mirror after the record of %s merged: %v", id, err)
				}
				if err := PruneRecord(ctx, h, id, p.deps(nil)); err != nil {
					p.logf("planstate: prune the record of %s: %v", id, err)
				}
				fallthrough
			case recordClosed:
				unlock := lockRecord(h, id)
				cur := readRecordState(h, id)
				cur.State = next.State
				if err := writeRecordState(h, id, cur); err != nil {
					p.logf("planstate: record of %s: %v", id, err)
				}
				unlock()
				changed++
				p.publishPlan(ctx, h, id)
				st = cur
			}
		}
	}
	delay := RecordFlushDelay()
	if delay <= 0 || st.LastWrite == "" {
		return checked, changed
	}
	last, err := time.Parse(time.RFC3339Nano, st.LastWrite)
	if err != nil || p.deps(nil).now().Sub(last) < delay {
		return checked, changed
	}
	if flushed, err := time.Parse(time.RFC3339Nano, st.FlushedAt); err == nil && !last.After(flushed) {
		return checked, changed
	}
	pr := provider()
	if pr == nil {
		return checked, changed
	}
	checked++
	if _, err := FlushRecord(ctx, h, id, p.deps(pr)); err != nil {
		p.logf("planstate: flush the record of %s: %v", id, err)
		return checked, changed
	}
	changed++
	p.publishPlan(ctx, h, id)
	return checked, changed
}

// publishPlan announces plan id's task, when the store knows it.
func (p *Poller) publishPlan(ctx context.Context, h planhome.Home, id string) {
	if taskID, _, err := findTask(ctx, p.DB, filepath.Join(h.SpecsDir, id), id); err == nil {
		p.publish(taskID)
	}
}

// recordHomes is the plans home of every project that keeps plans in specs/,
// once per repository.
func (p *Poller) recordHomes(ctx context.Context) []planhome.Home {
	rows, err := p.DB.QueryContext(ctx, `SELECT DISTINCT p.path FROM projects p
		JOIN tasks t ON t.project_id = p.id
		JOIN task_artifacts a ON a.task_id = t.id AND a.kind = 'plan'
		WHERE a.path LIKE '%' || ? || '%'`, string(filepath.Separator)+"specs"+string(filepath.Separator))
	if err != nil {
		p.logf("planstate: list projects with plans: %v", err)
		return nil
	}
	var paths []string
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil && s != "" {
			paths = append(paths, s)
		}
	}
	rows.Close()
	seen := map[string]bool{}
	var out []planhome.Home
	for _, path := range paths {
		h, err := planhome.Resolve(path)
		if err != nil || h.RepoRoot == "" || seen[h.ProjectPath] {
			continue
		}
		seen[h.ProjectPath] = true
		out = append(out, h)
	}
	return out
}

// recordIDs lists the plans of h with an overlay dir or a record state.
func recordIDs(h planhome.Home) []string {
	entries, err := os.ReadDir(overlaysRoot(h))
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var ids []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() {
			name = strings.TrimSuffix(name, ".json")
			if name == e.Name() {
				continue
			}
		}
		if _, _, ok := planhome.ParseDirName(name); !ok || seen[name] {
			continue
		}
		seen[name] = true
		ids = append(ids, name)
	}
	return ids
}

func (p *Poller) pollOne(ctx context.Context, r prRow) (bool, error) {
	prov, err := p.Provider(ctx, r.repo)
	if err != nil {
		return false, err
	}
	if prov == nil {
		return false, ErrNoProvider
	}
	deps := p.deps(prov)
	h := homeOfRepo(r.repo)
	dir := r.repo
	if r.worktree != "" && isWorktree(r.worktree) {
		dir = r.worktree
	}
	st, err := prov.Status(ctx, targetFor(ctx, dir), repoprovider.ChangeRef{
		URL: r.prURL, Number: r.prNumber, Provider: repoprovider.Kind(r.provider),
	})
	if err != nil {
		return false, err
	}
	switch st.State {
	case repoprovider.StateMerged:
		return p.merged(ctx, h, r, deps)
	case repoprovider.StateClosed:
		return p.closed(ctx, h, r, deps)
	default:
		_, changed, err := Renumber(ctx, h, r.planID, deps)
		return changed, err
	}
}

// merged settles a plan whose PR merged: the mirror moves to the default
// branch that now holds it, the plan is read from there, and its branch's
// working copy goes. A mirror that does not hold the plan yet (the fetch
// failed) leaves the row open for the next pass.
func (p *Poller) merged(ctx context.Context, h planhome.Home, r prRow, deps Deps) (bool, error) {
	unlock := lockRepo(h.RepoRoot)
	defer unlock()
	if err := fetch(ctx, h.RepoRoot); err != nil {
		deps.logf("planstate: fetch after %s merged: %v", r.branch, err)
	}
	mirror, err := ensureMirror(ctx, h, deps)
	if err != nil {
		return false, err
	}
	to := filepath.Join(mirror, "specs", r.planID)
	if !fileExists(filepath.Join(to, "README.md")) {
		return false, fmt.Errorf("the mirror of the default branch has no specs/%s yet", r.planID)
	}
	if r.worktree != "" {
		if err := movePlan(ctx, deps.DB, taskmove.Rename{}, filepath.Join(r.worktree, "specs", r.planID), to); err != nil {
			return false, err
		}
		removeWorktree(ctx, h.RepoRoot, r.worktree, r.branch, deps)
	}
	r.state, r.worktree, r.err = rowMerged, "", ""
	return true, updateRow(ctx, deps.DB, r, deps.now())
}

// closed returns a plan whose PR was closed without merging to the operator's
// checkout: its files are copied back when the checkout has no such dir (one
// that is there is the operator's and stays as it is), its stored paths move
// back, and the branch's working copy goes. The local branch stays: it holds
// the only local copy of the commit.
func (p *Poller) closed(ctx context.Context, h planhome.Home, r prRow, deps Deps) (bool, error) {
	unlock := lockRepo(h.RepoRoot)
	defer unlock()
	back := filepath.Join(h.SpecsDir, r.planID)
	if r.worktree != "" {
		from := filepath.Join(r.worktree, "specs", r.planID)
		if _, err := os.Stat(back); errors.Is(err, os.ErrNotExist) {
			if err := copyTree(from, back); err != nil {
				return false, fmt.Errorf("return specs/%s to the checkout: %w", r.planID, err)
			}
		}
		if err := movePlan(ctx, deps.DB, taskmove.Rename{}, from, back); err != nil {
			return false, err
		}
		removeWorktree(ctx, h.RepoRoot, r.worktree, "", deps)
	}
	r.state, r.worktree = rowClosed, ""
	return true, updateRow(ctx, deps.DB, r, deps.now())
}

// PhaseMerged refreshes the mirror of the project a merged phase belongs to:
// the default branch moved, and merged plans are read from the mirror.
func (p *Poller) PhaseMerged(ctx context.Context, taskID int64) {
	if p == nil || p.DB == nil || !BranchMode() {
		return
	}
	var projectPath string
	if err := p.DB.QueryRowContext(ctx, `SELECT p.path FROM tasks t JOIN projects p ON p.id = t.project_id
		WHERE t.id = ?`, taskID).Scan(&projectPath); err != nil {
		return
	}
	h, err := planhome.Resolve(projectPath)
	if err != nil {
		return
	}
	if err := RefreshMirror(ctx, h, p.deps(nil)); err != nil && !errors.Is(err, ErrNoDefaultBranch) {
		p.logf("planstate: refresh the mirror of %s: %v", h.RepoRoot, err)
	}
}

// RefreshAll refreshes the mirror of every project that keeps plans in
// specs/ — the daemon's start. Best effort: a project it cannot refresh is
// logged and the scanner makes its mirror on its next pass.
func (p *Poller) RefreshAll(ctx context.Context) {
	if p == nil || p.DB == nil || !BranchMode() {
		return
	}
	rows, err := p.DB.QueryContext(ctx, `SELECT DISTINCT p.path FROM projects p
		JOIN tasks t ON t.project_id = p.id
		JOIN task_artifacts a ON a.task_id = t.id AND a.kind = 'plan'
		WHERE a.path LIKE '%' || ? || '%'`, string(filepath.Separator)+"specs"+string(filepath.Separator))
	if err != nil {
		p.logf("planstate: list projects with plans: %v", err)
		return
	}
	var paths []string
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil && s != "" {
			paths = append(paths, s)
		}
	}
	rows.Close()
	seen := map[string]bool{}
	for _, path := range paths {
		h, err := planhome.Resolve(path)
		if err != nil || seen[h.RepoRoot] {
			continue
		}
		seen[h.RepoRoot] = true
		if err := RefreshMirror(ctx, h, p.deps(nil)); err != nil && !errors.Is(err, ErrNoDefaultBranch) {
			p.logf("planstate: refresh the mirror of %s: %v", h.RepoRoot, err)
		}
	}
}

// copyTree copies the regular files under src to dst.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(p, filepath.Join(dst, rel))
	})
}
