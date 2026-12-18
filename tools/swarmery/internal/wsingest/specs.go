package wsingest

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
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
	return s.indexSpecs(ws, wsIdx, dirs, now, warn), specsDir
}

// scanProjectSpecs is the specs walk for a known project (a projects row) that
// no workspace namespace covered this pass. Only a project whose specs/ holds
// at least one plan gets a workspace row — through upsertWorkspace, keyed by
// slug like every other — so the walk files plans without registering every
// checkout telemetry has seen. Returns nil when nothing was indexed.
func (s *Scanner) scanProjectSpecs(pr projectRow, wsRoot string, wsIdx int, seen map[string]bool,
	now time.Time, warn func(string, ...any)) (*workspace, []taskCard, string) {
	specsDir, dirs := specsPlanDirs(pr.path, "project "+pr.slug, seen, warn)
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
	return ws, s.indexSpecs(ws, wsIdx, dirs, now, warn), specsDir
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
// phases (the plan dir IS the task dir — no plan/ subdir).
func (s *Scanner) indexSpecs(ws *workspace, wsIdx int, dirs []string,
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
		s.scanArtifacts(taskID, dir, warn)
		s.scanPlanDir(taskID, dir, warn)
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
