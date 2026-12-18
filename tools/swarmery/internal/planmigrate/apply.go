package planmigrate

import (
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
)

// Report is what an Apply did.
type Report struct {
	Moves   []Move // the planned list; Done marks the ones that moved
	Moved   int
	Skipped int
	// Conflicts counts service files left in the old tree because the target
	// already held a file of that name (the target's copy is kept).
	Conflicts int
	// Gitignored lists the projects whose .gitignore got the .swarmery/ entry.
	Gitignored []string
	// Warnings are problems that did not stop a move (a .gitignore that could
	// not be written, say).
	Warnings []string
}

// Apply runs Plan and moves every entry it does not skip, one at a time. The
// first failure stops the run: that entry is rolled back — nothing it created
// is left, the database is as it was — while the entries before it stay moved
// (each one is whole); the error names it. Running Apply again continues: a
// moved entry is skipped as already-migrated.
func Apply(db *sql.DB, o Options) (Report, error) {
	moves, err := Plan(db, o)
	if err != nil {
		return Report{}, err
	}
	rep := Report{Moves: moves}
	touched := map[string]bool{}
	for i := range rep.Moves {
		m := &rep.Moves[i]
		if m.Skip != "" {
			rep.Skipped++
			continue
		}
		var err error
		switch m.Kind {
		case KindPlan:
			err = applyPlan(db, m)
		case KindCard:
			err = applyCard(db, m)
		default:
			err = applyService(m)
		}
		if err != nil {
			return rep, fmt.Errorf("planmigrate: %s %s (%s): %w", m.Kind, m.OldID, m.OldDir, err)
		}
		m.Done = true
		rep.Moved++
		rep.Conflicts += m.Conflicts
		if m.Kind != KindPlan || m.AtticDir != "" {
			touched[m.ProjectPath] = true
		}
	}
	// The service tree is never part of the project's history: once something
	// landed there, make sure git ignores it.
	projects := make([]string, 0, len(touched))
	for p := range touched {
		projects = append(projects, p)
	}
	sort.Strings(projects)
	for _, p := range projects {
		appended, err := planhome.EnsureIgnoredReport(p)
		if err != nil {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s: .gitignore: %v", p, err))
			continue
		}
		if appended {
			rep.Gitignored = append(rep.Gitignored, p)
		}
	}
	return rep, nil
}

// applyPlan moves one plan: plan/ → specs/NNN-slug/ (README headed), the rest
// of the task dir → attic, then the database and the marker in one step.
func applyPlan(db *sql.DB, m *Move) (err error) {
	var undo undoLog
	defer func() {
		if err != nil {
			undo.run()
		}
	}()
	archivedAt := archiveTime(m.OldDir)
	err = stageDir(&undo, filepath.Join(m.OldDir, "plan"), m.NewDir, skipBackups, func(tmp string) error {
		return headReadme(filepath.Join(tmp, "README.md"), m.Started, m.Status, m.Archived, archivedAt)
	})
	if err != nil {
		return err
	}
	if m.AtticDir != "" {
		if err = stageDir(&undo, m.OldDir, m.AtticDir, skipPlanAndMarker(m.OldDir), nil); err != nil {
			return err
		}
	}
	return commit(db, &undo, m, func(tx *sql.Tx) error {
		for _, old := range m.oldDirs() {
			if err := rewritePaths(tx, filepath.Join(old, "plan"), m.NewDir, true); err != nil {
				return err
			}
			if err := rewriteExact(tx, old, m.NewDir); err != nil {
				return err
			}
			if m.AtticDir != "" {
				if err := rewritePaths(tx, old, m.AtticDir, false); err != nil {
					return err
				}
			}
		}
		return renameTask(tx, m)
	})
}

// applyCard moves one card dir whole into the service tree; its id stays.
func applyCard(db *sql.DB, m *Move) (err error) {
	var undo undoLog
	defer func() {
		if err != nil {
			undo.run()
		}
	}()
	if err = stageDir(&undo, m.OldDir, m.NewDir, skipMarker(m.OldDir), nil); err != nil {
		return err
	}
	return commit(db, &undo, m, func(tx *sql.Tx) error {
		for _, old := range m.oldDirs() {
			if err := rewritePaths(tx, old, m.NewDir, true); err != nil {
				return err
			}
		}
		return nil
	})
}

// applyService copies one service entry into the service tree. A target dir
// that already exists (the daemon writes there since the service tree exists)
// is merged into: files it lacks are added, files it has are kept.
func applyService(m *Move) (err error) {
	var undo undoLog
	defer func() {
		if err != nil {
			undo.run()
		}
	}()
	fi, err := os.Lstat(m.OldDir)
	if err != nil {
		return err
	}
	switch {
	case !exists(m.NewDir) && fi.IsDir():
		err = stageDir(&undo, m.OldDir, m.NewDir, skipMarker(m.OldDir), nil)
	case !exists(m.NewDir):
		err = stageFile(&undo, m.OldDir, m.NewDir)
	case fi.IsDir() && isDir(m.NewDir):
		m.Conflicts, err = mergeTree(&undo, m.OldDir, m.NewDir, skipMarker(m.OldDir))
	default:
		m.Conflicts = 1 // a file in the way of a file (or a dir): keep the target's
	}
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return writeMarker(&undo, m.OldDir, m.NewDir)
	}
	return nil
}

// commit runs the database step of a move in one transaction and writes the
// old dir's marker before committing it: a marker that cannot be written
// rolls the transaction back, a commit that fails takes the marker away.
func commit(db *sql.DB, undo *undoLog, m *Move, step func(tx *sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if err := step(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := writeMarker(undo, m.OldDir, m.NewID); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		return err
	}
	return nil
}

func (m *Move) oldDirs() []string {
	out := []string{m.OldDir}
	for _, d := range m.oldDirsDB {
		if d != m.OldDir {
			out = append(out, d)
		}
	}
	return out
}

// ─── database ───────────────────────────────────────────────────────────────

// pathColumns are the columns that store an absolute path into a task dir —
// the dir itself, its plan/ dir, or a file under either. Every one of them is
// rewritten when the dir moves; a column left out would point at the old copy
// (or, for doc_path, which keys epic_phases and the review tables, make the
// next scan mint fresh rows and drop the old ones' state).
// columns_test.go fails when a migration adds a path column that is in
// neither this list nor notPlanPaths.
var pathColumns = []struct{ table, column string }{
	{"tasks", "workspace_dir"},        // a card's micro-plan dir
	{"task_artifacts", "path"},        // the plan dir; retro / ORCHESTRATION / agents.md files
	{"epic_phases", "doc_path"},       // each phase doc; with the task, the phase row's key
	{"plan_revisions", "plan_dir"},    // the plan dir a staged revision applies to
	{"planning_sessions", "plan_dir"}, // the dir the wizard saved
	{"phase_reopens", "doc_path"},     // the reopened phase's doc
	{"review_blocks", "doc_path"},     // review rounds, keyed by doc
	{"review_findings", "doc_path"},   // review findings, keyed by doc
	{"decision_evidence", "doc_path"}, // decision evidence, keyed by doc
}

// rewritePaths moves every stored path under old to the same place under new
// (old itself too when exact is set).
func rewritePaths(tx *sql.Tx, old, new string, exact bool) error {
	sep := string(filepath.Separator)
	oldSep, newSep := old+sep, new+sep
	for _, c := range pathColumns {
		q := fmt.Sprintf(`UPDATE %[1]s SET %[2]s = ? || substr(%[2]s, length(?) + 1)
			WHERE substr(%[2]s, 1, length(?)) = ?`, c.table, c.column)
		if _, err := tx.Exec(q, newSep, oldSep, oldSep, oldSep); err != nil {
			return fmt.Errorf("rewrite %s.%s: %w", c.table, c.column, err)
		}
	}
	if exact {
		return rewriteExact(tx, old, new)
	}
	return nil
}

// rewriteExact moves every stored path equal to old (with or without a
// trailing separator) to new.
func rewriteExact(tx *sql.Tx, old, new string) error {
	sep := string(filepath.Separator)
	for _, c := range pathColumns {
		q := fmt.Sprintf(`UPDATE %[1]s SET %[2]s = CASE WHEN %[2]s = ? THEN ? ELSE ? END
			WHERE %[2]s IN (?, ?)`, c.table, c.column)
		if _, err := tx.Exec(q, old, new, new+sep, old, old+sep); err != nil {
			return fmt.Errorf("rewrite %s.%s: %w", c.table, c.column, err)
		}
	}
	return nil
}

// renameTask gives the indexed task its new id in place — its id, phases,
// runs, decisions and revisions all stay — and records the old id as an alias.
func renameTask(tx *sql.Tx, m *Move) error {
	if m.taskID == 0 {
		return nil // never indexed: the next scan files the specs/ plan fresh
	}
	if _, err := tx.Exec(`UPDATE tasks SET external_id = ? WHERE id = ?`, m.NewID, m.taskID); err != nil {
		return fmt.Errorf("rename task %d to %s: %w", m.taskID, m.NewID, err)
	}
	if _, err := tx.Exec(`INSERT INTO task_aliases (workspace_id, alias, task_id, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(workspace_id, alias) DO UPDATE SET task_id = excluded.task_id, created_at = excluded.created_at`,
		m.workspaceID, m.OldID, m.taskID, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("record alias %s: %w", m.OldID, err)
	}
	// A session pinned to the plan by its external id follows the rename.
	if _, err := tx.Exec(`UPDATE session_plan SET task_id = ? WHERE task_id = ?`, m.NewID, m.OldID); err != nil {
		return fmt.Errorf("session_plan: %w", err)
	}
	return nil
}

// ─── the plan README ────────────────────────────────────────────────────────

var h1Re = regexp.MustCompile(`^#\s+\S`)

// headerLines is how far into README.md planhome looks for the header row.
const headerLines = 15

// headReadme gives a moved plan's README its header row —
// `**Started:** <date> · **Status:** <status>` right under the H1 — keeping
// every other byte. A README that already has a Started row only gets its
// Status value set. An archived plan's README keeps its archive date as its
// mtime: the scanner reads a specs/ plan's archive time from it.
func headReadme(path string, started time.Time, status string, archived bool, archivedAt time.Time) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(withHeader(string(raw), started, status)), fi.Mode().Perm()); err != nil {
		return err
	}
	if archived && !archivedAt.IsZero() {
		return os.Chtimes(path, archivedAt, archivedAt)
	}
	return nil
}

func withHeader(readme string, started time.Time, status string) string {
	if started.IsZero() || !planhome.ParseHeader(readme).Started.IsZero() {
		return planhome.SetStatus(readme, status)
	}
	row := "**Started:** " + started.Format("2006-01-02") + " · **Status:** " + status
	lines := strings.Split(readme, "\n")
	for i := 0; i < len(lines) && i < headerLines; i++ {
		if !h1Re.MatchString(lines[i]) {
			continue
		}
		out := make([]string, 0, len(lines)+3)
		out = append(out, lines[:i+1]...)
		out = append(out, "", row)
		if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			out = append(out, "")
		}
		out = append(out, lines[i+1:]...)
		return strings.Join(out, "\n")
	}
	return row + "\n\n" + readme
}

var (
	doneDateRe = regexp.MustCompile(`\*\*Завершено\*\*:\s*(\d{4}-\d{2}-\d{2})`)
	archDateRe = regexp.MustCompile(`ARCHIVED\s+(\d{4}-\d{2}-\d{2})`)
)

// archiveTime is when an archived task was finished, the way the scanner reads
// a legacy card: the card's completion date (end of that day), else its
// ARCHIVED date, else the plan README's mtime. Zero when none can be read.
func archiveTime(taskDir string) time.Time {
	if raw, err := os.ReadFile(filepath.Join(taskDir, "README.md")); err == nil {
		for _, re := range []*regexp.Regexp{doneDateRe, archDateRe} {
			if m := re.FindStringSubmatch(string(raw)); m != nil {
				if t, err := time.ParseInLocation("2006-01-02", m[1], time.UTC); err == nil {
					return t.Add(24*time.Hour - time.Second)
				}
			}
		}
	}
	if fi, err := os.Stat(filepath.Join(taskDir, "plan", "README.md")); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// ─── files ──────────────────────────────────────────────────────────────────

// undoLog is what a move created, undone newest first when it fails.
type undoLog []func()

func (u *undoLog) add(f func()) { *u = append(*u, f) }

func (u undoLog) run() {
	for i := len(u) - 1; i >= 0; i-- {
		u[i]()
	}
}

// mkdirTracked creates dir and its missing parents, logging each one it
// created so a failed move removes them again (only while still empty).
func mkdirTracked(u *undoLog, dir string) error {
	var missing []string
	for d := filepath.Clean(dir); !exists(d); d = filepath.Dir(d) {
		missing = append(missing, d)
		if filepath.Dir(d) == d {
			break
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i := len(missing) - 1; i >= 0; i-- {
		d := missing[i]
		u.add(func() { _ = os.Remove(d) })
	}
	return nil
}

// stageDir copies src into a temp dir beside dst, lets after adjust the copy,
// and renames it into place — dst appears whole or not at all.
func stageDir(u *undoLog, src, dst string, skip skipFunc, after func(tmp string) error) error {
	if exists(dst) {
		return fmt.Errorf("%s already exists", dst)
	}
	parent := filepath.Dir(dst)
	if err := mkdirTracked(u, parent); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".planmigrate-"+filepath.Base(dst)+"-")
	if err != nil {
		return err
	}
	u.add(func() { _ = os.RemoveAll(tmp) })
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if err := copyTree(src, tmp, skip); err != nil {
		return err
	}
	if after != nil {
		if err := after(tmp); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	u.add(func() { _ = os.RemoveAll(dst) })
	return nil
}

// stageFile is stageDir for a single file.
func stageFile(u *undoLog, src, dst string) error {
	parent := filepath.Dir(dst)
	if err := mkdirTracked(u, parent); err != nil {
		return err
	}
	f, err := os.CreateTemp(parent, ".planmigrate-"+filepath.Base(dst)+"-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	f.Close()
	u.add(func() { _ = os.Remove(tmp) })
	if err := copyEntry(src, tmp, true); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	u.add(func() { _ = os.Remove(dst) })
	return nil
}

// copyTree copies everything under src that skip lets through into dst (an
// existing dir): file contents, permissions and mtimes; symlinks as symlinks.
func copyTree(src, dst string, skip skipFunc) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == src {
			return nil
		}
		if skip != nil && skip(path, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.Mkdir(target, 0o755)
		}
		return copyEntry(path, target, false)
	})
}

// mergeTree copies what dst lacks from src, file by file, logging every dir
// and file it creates. Files dst already has are counted, never overwritten.
func mergeTree(u *undoLog, src, dst string, skip skipFunc) (conflicts int, err error) {
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == src {
			return nil
		}
		if skip != nil && skip(path, d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			if isDir(target) {
				return nil
			}
			if exists(target) {
				conflicts++
				return filepath.SkipDir
			}
			if err := os.Mkdir(target, 0o755); err != nil {
				return err
			}
			u.add(func() { _ = os.Remove(target) })
			return nil
		}
		if exists(target) {
			if !sameFile(path, target) {
				conflicts++
			}
			return nil
		}
		if err := copyEntry(path, target, false); err != nil {
			return err
		}
		u.add(func() { _ = os.Remove(target) })
		return nil
	})
	return conflicts, err
}

// copyEntry copies one file (or recreates one symlink) at dst, keeping the
// source's permission bits and modification time. overwrite lets it replace
// an existing dst (a temp file made for it); otherwise dst must not exist.
func copyEntry(src, dst string, overwrite bool) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		link, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if overwrite {
			_ = os.Remove(dst)
		}
		return os.Symlink(link, dst)
	}
	if !fi.Mode().IsRegular() {
		return nil // sockets, fifos: nothing a plan holds
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if overwrite {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	out, err := os.OpenFile(dst, flags, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Chmod(dst, fi.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dst, fi.ModTime(), fi.ModTime())
}

// writeMarker leaves the .migrated marker, naming where the entry went, in the
// old dir.
func writeMarker(u *undoLog, dir, newID string) error {
	path := filepath.Join(dir, planhome.MigratedMarker)
	if exists(path) {
		return fmt.Errorf("%s already exists", path)
	}
	if err := os.WriteFile(path, []byte(newID+"\n"), 0o644); err != nil {
		return err
	}
	u.add(func() { _ = os.Remove(path) })
	return nil
}
