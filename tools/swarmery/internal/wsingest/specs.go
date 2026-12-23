package wsingest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskmove"
)

// scanSpecs indexes the plans a project keeps in its own tree:
// <RepoRoot>/specs/NNN-slug/ (planhome.Resolve on the workspace's codePath).
// Each such dir is one task whose external id is the dir name, filed under the
// SAME workspace row as the namespace's legacy cards — upsertTask's
// (workspace, external id) key, no second key. The zone comes from the
// README's **Status:** row, not from where the dir sits: archiving a specs/
// plan never moves it.
//
// Files in specs/ itself (constitution.md, …) and dirs of any other shape are
// skipped. A project with no plans home is skipped without a word — that is
// the ordinary state of most projects, and this runs on every pass. seen holds
// the specs dirs already walked this pass, so two namespaces mapped to one
// checkout index its plans once.
//
// Returns the indexed cards and the specs dir walked ("" when none), which
// the caller adds to the watch list.
func (s *Scanner) scanSpecs(ws *workspace, wsIdx int, seen map[string]bool,
	now time.Time, warn func(string, ...any)) ([]taskCard, string) {
	specsDir, dirs := specsPlanDirs(ws.codePath, "workspace "+ws.slug, seen, warn)
	if specsDir == "" {
		return nil, ""
	}
	dirs, merged := s.planSources(ws.codePath, dirs, warn)
	return s.indexSpecs(ws, wsIdx, dirs, merged, now, warn), specsDir
}

// scanProjectSpecs is the specs walk for a known project (a projects row) that
// no workspace namespace covered this pass. Only a project whose specs/ holds
// at least one plan gets a workspace row — through upsertWorkspace, keyed by
// slug like every other — so the walk files plans without registering every
// checkout telemetry has seen. Returns nil when nothing was indexed.
func (s *Scanner) scanProjectSpecs(pr projectRow, wsRoot string, wsIdx int, seen map[string]bool,
	now time.Time, warn func(string, ...any)) (*workspace, []taskCard, string) {
	specsDir, dirs := specsPlanDirs(pr.path, "project "+pr.slug, seen, warn)
	var merged map[string]*mergedPlan
	if specsDir != "" {
		dirs, merged = s.planSources(pr.path, dirs, warn)
	}
	if specsDir == "" || len(dirs) == 0 {
		return nil, nil, specsDir
	}
	slug, err := s.projectWorkspaceSlug(pr)
	if err != nil {
		warn("project %s: workspace slug: %v", pr.slug, err)
		return nil, nil, specsDir
	}
	ws := &workspace{
		slug:        slug,
		rootPath:    filepath.Join(wsRoot, slug),
		codePath:    pr.path,
		displayName: pr.name,
		projectID:   sql.NullInt64{Int64: pr.id, Valid: true},
	}
	if err := s.upsertWorkspace(ws, now); err != nil {
		warn("project %s: workspace upsert failed: %v", pr.slug, err)
		return nil, nil, specsDir
	}
	return ws, s.indexSpecs(ws, wsIdx, dirs, merged, now, warn), specsDir
}

// projectWorkspaceSlug picks the workspace slug a namespace-less project's
// specs plans are filed under: the row already holding this checkout when
// there is one, else the project's registry slug, suffixed -2, -3, … while
// that slug belongs to a workspace of another checkout — a namespace's row is
// never taken over.
func (s *Scanner) projectWorkspaceSlug(pr projectRow) (string, error) {
	var slug string
	err := s.db.QueryRow(`SELECT slug FROM workspaces WHERE project_id = ? AND code_path = ?
		ORDER BY id LIMIT 1`, pr.id, pr.path).Scan(&slug)
	if err == nil {
		return slug, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	base := pr.slug
	if base == "" {
		base = filepath.Base(pr.path)
	}
	for n := 1; n < 100; n++ {
		cand := base
		if n > 1 {
			cand = fmt.Sprintf("%s-%d", base, n)
		}
		var code sql.NullString
		err := s.db.QueryRow(`SELECT code_path FROM workspaces WHERE slug = ?`, cand).Scan(&code)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && code.String == pr.path) {
			return cand, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no free workspace slug for %s", base)
}

// specsPlanDirs resolves the plans home of the checkout at codePath and lists
// its NNN-slug plan dirs, sorted. specsDir is "" when there is no home, no
// specs/ dir, or the dir was already walked this pass (it is then marked in
// seen). A plansRepo error is a warning naming who (label); ErrNoHome is not.
func specsPlanDirs(codePath, label string, seen map[string]bool,
	warn func(string, ...any)) (specsDir string, dirs []string) {
	if codePath == "" {
		return "", nil
	}
	home, err := planhome.Resolve(codePath)
	if errors.Is(err, planhome.ErrNoHome) {
		return "", nil
	}
	if err != nil {
		warn("%s: plans home: %v", label, err)
		return "", nil
	}
	if fi, err := os.Stat(home.SpecsDir); err != nil || !fi.IsDir() {
		return "", nil // a repo with no specs/ yet — nothing to index
	}
	key := normPath(home.SpecsDir)
	if seen[key] {
		return "", nil
	}
	seen[key] = true

	entries, err := os.ReadDir(home.SpecsDir)
	if err != nil {
		warn("%s: read %s: %v", label, home.SpecsDir, err)
		return home.SpecsDir, nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if _, _, ok := planhome.ParseDirName(e.Name()); ok {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		dir := filepath.Join(home.SpecsDir, name)
		if err := planhome.CheckPlanDir(dir); err != nil {
			warn("%s: plan not indexed: %v", label, err)
			continue
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "README.md")); err != nil {
			continue // no README.md: not a plan (yet)
		}
		dirs = append(dirs, dir)
	}
	return home.SpecsDir, dirs
}

// indexSpecs files each plan dir as a task under ws, then its artifacts and
// phases (the plan dir IS the task dir — no plan/ subdir). merged names the
// dirs of merged plans, whose phase docs are read from their runs.
func (s *Scanner) indexSpecs(ws *workspace, wsIdx int, dirs []string, merged map[string]*mergedPlan,
	now time.Time, warn func(string, ...any)) []taskCard {
	var out []taskCard
	for _, dir := range dirs {
		c, ok := parseSpecsCard(dir)
		if !ok {
			continue
		}
		taskID, err := s.upsertTask(ws, c, now)
		if err != nil {
			warn("specs plan %s: upsert failed: %v", c.externalID, err)
			continue
		}
		out = append(out, taskCard{taskID: taskID, card: c, wsIdx: wsIdx})
		s.followPlanMove(taskID, dir, warn)
		s.scanArtifacts(taskID, dir, warn)
		s.scanPlanDirFrom(taskID, dir, merged[dir], warn)
	}
	return out
}

// parseSpecsCard reads specs/NNN-slug/README.md into a card. ok=false when the
// README is missing — a dir mid-creation, not a plan to index as an empty one.
func parseSpecsCard(dir string) (card, bool) {
	readme := filepath.Join(dir, "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil {
		return card{}, false
	}
	text := string(raw)
	name := filepath.Base(dir)
	c := card{externalID: name, slug: name, dir: dir, title: name, status: "running", specs: true}
	if m := titleRe.FindStringSubmatch(text); m != nil {
		c.title = m[1]
	}
	if m := goalRe.FindStringSubmatch(text); m != nil {
		c.goal = m[1]
	}

	var mtime time.Time
	if fi, err := os.Stat(readme); err == nil {
		mtime = fi.ModTime().UTC()
	} else {
		mtime = time.Now().UTC()
	}
	h := planhome.ParseHeader(text)
	c.startedAt = h.Started
	if c.startedAt.IsZero() {
		c.startedAt = mtime
	}
	switch h.Status {
	case planhome.StatusArchived:
		c.archived = true
		c.status = "done"
		// The header carries no completion date; the README's last write is
		// when the **Status:** row flipped — the lifecycle archive writes it.
		when := mtime
		c.archivedAt = &when
	case planhome.StatusPaused:
		c.status = "paused"
	}
	return c, true
}

// planSourceTimeout bounds the git reads one project's plan sources cost.
const planSourceTimeout = 30 * time.Second

// planSources is where each plan of the checkout at codePath is read from.
// With SWARMERY_PLAN_BRANCH_MODE off it is dirs as they are: the checkout's
// specs/. With it on, each plan is read from the place its state names
// (planstate.Info.Dir) — a merged plan from the mirror of the default branch,
// whichever branch the checkout has checked out; a plan under review from its
// plan branch's working copy; a local one from the checkout — and the plans
// the checkout does not hold (merged by someone else and not pulled, or moved
// to their plan branch) are added. A repository without an origin, or a git
// read that fails, keeps dirs as they are. The second answer maps each merged
// plan's dir to its source, so its phase docs are read from their runs.
func (s *Scanner) planSources(codePath string, dirs []string, warn func(string, ...any)) ([]string, map[string]*mergedPlan) {
	if !planstate.BranchMode() {
		return dirs, nil
	}
	home, err := planhome.Resolve(codePath)
	if err != nil || !planstate.HasOrigin(context.Background(), home) {
		return dirs, nil // no host to ask: every plan is local
	}
	ctx, cancel := context.WithTimeout(context.Background(), planSourceTimeout)
	defer cancel()
	deps := planstate.Deps{DB: s.db}

	ids := map[string]bool{}
	for _, d := range dirs {
		ids[filepath.Base(d)] = true
	}
	if mirror, err := planstate.EnsureMirror(ctx, home, deps); err != nil {
		if !errors.Is(err, planstate.ErrNoDefaultBranch) {
			warn("plans home %s: mirror: %v", home.RepoRoot, err)
		}
	} else {
		for _, id := range planDirNames(filepath.Join(mirror, "specs")) {
			ids[id] = true
		}
	}
	for _, id := range s.openPlanPRIDs(home.RepoRoot) {
		ids[id] = true
	}
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	sort.Strings(list)
	infos, err := planstate.ResolveMany(ctx, home, list, deps)
	if err != nil {
		warn("plans home %s: plan states: %v", home.RepoRoot, err)
		return dirs, nil
	}
	out := make([]string, 0, len(list))
	merged := map[string]*mergedPlan{}
	for _, id := range list {
		dir := infos[id].Dir
		if err := planhome.CheckPlanDir(dir); err != nil {
			warn("plans home %s: plan not indexed: %v", home.RepoRoot, err)
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "README.md")); err != nil {
			continue // not held here (a teammate's plan branch), or not a plan yet
		}
		out = append(out, dir)
		if infos[id].State == planstate.Merged {
			merged[dir] = &mergedPlan{info: infos[id], home: home}
		}
	}
	return out, merged
}

// planDirNames lists the NNN-slug plan dirs (with a README.md) under specs.
func planDirNames(specs string) []string {
	entries, err := os.ReadDir(specs)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if _, _, ok := planhome.ParseDirName(e.Name()); !ok || !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(specs, e.Name(), "README.md")); err == nil {
			out = append(out, e.Name())
		}
	}
	return out
}

// openPlanPRIDs lists the plans of repo whose newest plan_prs row is open —
// read from their plan branch's working copy, which the checkout no longer
// holds.
func (s *Scanner) openPlanPRIDs(repo string) []string {
	rows, err := s.db.Query(`SELECT p.plan_id FROM plan_prs p
		WHERE p.repo_root = ? AND p.state = 'open'
		  AND p.id = (SELECT MAX(q.id) FROM plan_prs q WHERE q.repo_root = p.repo_root AND q.plan_id = p.plan_id)`, repo)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

// followPlanMove moves what is stored about a specs plan to dir when the plan
// is now read from somewhere else than its last scan read it from — the
// checkout, its plan branch's working copy or the mirror (planSources). The
// phase rows are keyed by their doc's path: without the move the scan would
// file the plan's phases afresh and drop the old rows' runs, landings and
// reviews. Only moves between specs/ dirs are followed, and only with
// SWARMERY_PLAN_BRANCH_MODE on or out of a mirror (the setting was turned
// off): with the setting off from the start nothing here runs.
func (s *Scanner) followPlanMove(taskID int64, dir string, warn func(string, ...any)) {
	var old string
	if err := s.db.QueryRow(`SELECT path FROM task_artifacts WHERE task_id = ? AND kind = 'plan'`,
		taskID).Scan(&old); err != nil || old == "" || old == dir {
		return
	}
	if !planstate.BranchMode() && !planstate.UnderMirrors(old) {
		return
	}
	if filepath.Base(filepath.Dir(old)) != "specs" || filepath.Base(filepath.Dir(dir)) != "specs" ||
		filepath.Base(old) != filepath.Base(dir) {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		warn("specs plan task#%d: move: %v", taskID, err)
		return
	}
	if err := taskmove.RewritePaths(tx, old, dir, true); err != nil {
		tx.Rollback() //nolint:errcheck // the warning below names the failure
		warn("specs plan task#%d: move %s → %s: %v", taskID, old, dir, err)
		return
	}
	if err := tx.Commit(); err != nil {
		warn("specs plan task#%d: move: %v", taskID, err)
	}
}
