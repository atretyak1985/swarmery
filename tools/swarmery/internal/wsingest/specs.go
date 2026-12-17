package wsingest

import (
	"errors"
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
	if ws.codePath == "" {
		return nil, ""
	}
	home, err := planhome.Resolve(ws.codePath)
	if errors.Is(err, planhome.ErrNoHome) {
		return nil, ""
	}
	if err != nil {
		warn("workspace %s: plans home: %v", ws.slug, err)
		return nil, ""
	}
	if fi, err := os.Stat(home.SpecsDir); err != nil || !fi.IsDir() {
		return nil, "" // a repo with no specs/ yet — nothing to index
	}
	key := normPath(home.SpecsDir)
	if seen[key] {
		return nil, ""
	}
	seen[key] = true

	entries, err := os.ReadDir(home.SpecsDir)
	if err != nil {
		warn("workspace %s: read %s: %v", ws.slug, home.SpecsDir, err)
		return nil, home.SpecsDir
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if _, _, ok := planhome.ParseDirName(e.Name()); ok {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	var out []taskCard
	for _, name := range names {
		dir := filepath.Join(home.SpecsDir, name)
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		c, ok := parseSpecsCard(dir)
		if !ok {
			continue // no README.md: not a plan (yet)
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
	return out, home.SpecsDir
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
