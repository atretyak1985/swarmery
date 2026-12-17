package planning

import (
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// specsGit runs git in dir with a neutral identity and no user/system config.
func specsGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

// specsWritePlan creates <repo>/specs/<name>/README.md on disk, as the planner
// would when it saves a plan.
func specsWritePlan(t *testing.T, repo, name string) string {
	t.Helper()
	dir := filepath.Join(repo, "specs", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// specsFixture: project 1 points at a single-repo project (its root is a git
// repository on main) whose specs/ already holds 001-existing, so the next
// free number is 002. The service spawns inline and mints a fresh uuid per
// Start; the old workspace tree is still configured, so a plan written there
// can be told apart from one written into the project.
func specsFixture(t *testing.T) (s *Service, r *stubRunner, db *sql.DB, repo string) {
	t.Helper()
	db = testDB(t)
	repo, err := filepath.EvalSymlinks(t.TempDir()) // macOS /var → /private/var
	if err != nil {
		t.Fatal(err)
	}
	specsGit(t, repo, "init", "-q", "-b", "main")
	specsWritePlan(t, repo, "001-existing")
	specsGit(t, repo, "add", "specs")
	specsGit(t, repo, "commit", "-q", "-m", "plan 001")
	if _, err := db.Exec(`UPDATE projects SET path = ? WHERE id = 1`, repo); err != nil {
		t.Fatal(err)
	}

	r = &stubRunner{}
	s = NewService(db, r)
	s.Go = func(fn func()) { fn() }
	n := 0
	s.UUID = func() string { n++; return fmt.Sprintf("uuid-specs-%d", n) }
	s.WorkspaceRoot = filepath.Join(t.TempDir(), "ws")
	return s, r, db, repo
}

// specsSaved lands an assistant turn carrying "PLAN SAVED: <dir>" for the
// session and advances the wizard on it.
func specsSaved(t *testing.T, s *Service, db *sql.DB, sessionID int64, uuid, dir string) {
	t.Helper()
	insertSessionRow(t, db, sessionID, uuid)
	insertAssistantTurn(t, db, sessionID, 1, "Plan written.\nPLAN SAVED: "+dir+"\n")
	s.OnSessionTurns(uuid)
}

// SC-13: the planner is told to write into the project's specs/ under the
// number reserved for it — one past the largest plan already there.
func TestSpecsPlan_SC13_PromptNamesTheReservedNumber(t *testing.T) {
	s, r, _, _ := specsFixture(t)
	if _, err := s.Start(1, "add dark mode", "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if p := r.lastSpec().Prompt; !strings.Contains(p, "specs/002-") {
		t.Errorf("prompt does not name specs/002-<slug>; prompt:\n%s", p)
	}
}

// SC-13: two plans created one after the other never share a number.
func TestSpecsPlan_SC13_TwoPlansInARowGetDifferentNumbers(t *testing.T) {
	s, r, db, repo := specsFixture(t)

	uuid1, err := s.Start(1, "first idea", "", "")
	if err != nil {
		t.Fatalf("Start #1: %v", err)
	}
	if p := r.lastSpec().Prompt; !strings.Contains(p, "specs/002-") {
		t.Fatalf("first prompt does not name specs/002-<slug>; prompt:\n%s", p)
	}
	dir1 := specsWritePlan(t, repo, "002-first-idea")
	specsSaved(t, s, db, 101, uuid1, dir1)
	if status, _, _, _ := wizardState(t, db, uuid1); status != StatusDone {
		t.Fatalf("first wizard status = %q, want done", status)
	}

	if _, err := s.Start(1, "second idea", "", ""); err != nil {
		t.Fatalf("Start #2: %v", err)
	}
	p2 := r.lastSpec().Prompt
	if strings.Contains(p2, "specs/002-") {
		t.Errorf("second prompt reuses number 002; prompt:\n%s", p2)
	}
	if !strings.Contains(p2, "specs/003-") {
		t.Errorf("second prompt does not name specs/003-<slug>; prompt:\n%s", p2)
	}
}

// SC-13: a PLAN SAVED path that is the flat specs/NNN-slug dir with the
// reserved number completes the wizard and is recorded as its plan dir.
func TestSpecsPlan_SC13_PlanSavedReservedFlatDirIsDone(t *testing.T) {
	s, _, db, repo := specsFixture(t)
	uuid, err := s.Start(1, "add dark mode", "", "")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	dir := specsWritePlan(t, repo, "002-dark-mode")
	specsSaved(t, s, db, 101, uuid, dir)

	status, _, _, planDir := wizardState(t, db, uuid)
	if status != StatusDone {
		t.Fatalf("status = %q, want done", status)
	}
	if !planDir.Valid || filepath.Clean(planDir.String) != dir {
		t.Errorf("plan_dir = %v, want %q", planDir, dir)
	}
}

// SC-13: PLAN SAVED paths that are not the flat specs/NNN-slug dir with the
// reserved number never complete the wizard — a number the session did not
// reserve, a nested plan/ leaf, or the old private-workspace shape.
func TestSpecsPlan_SC13_PlanSavedOtherShapesAreNotDone(t *testing.T) {
	cases := map[string]func(repo, ws string) string{
		"unreserved-number": func(repo, _ string) string {
			return filepath.Join(repo, "specs", "005-dark-mode")
		},
		"nested-plan-leaf": func(repo, _ string) string {
			return filepath.Join(repo, "specs", "002-dark-mode", "plan")
		},
		"old-workspace-shape": func(_, ws string) string {
			return filepath.Join(ws, "acme", "workspace", "working", "2026", "12", "17", "dark-mode", "plan")
		},
	}
	for name, pathOf := range cases {
		t.Run(name, func(t *testing.T) {
			s, _, db, repo := specsFixture(t)
			uuid, err := s.Start(1, "add dark mode", "", "")
			if err != nil {
				t.Fatalf("Start: %v", err)
			}
			dir := pathOf(repo, s.WorkspaceRoot)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# plan\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			specsSaved(t, s, db, 101, uuid, dir)

			status, _, _, planDir := wizardState(t, db, uuid)
			if status == StatusDone {
				t.Errorf("status = done for PLAN SAVED %q, want the wizard left open", dir)
			}
			if planDir.Valid && planDir.String != "" {
				t.Errorf("plan_dir = %q, want unset", planDir.String)
			}
		})
	}
}

// SC-13: a plan-mode run may write the reserved specs/ dir of its project —
// on the first turn and on the resume that writes the plan.
func TestSpecsPlan_SC13_PlanRunMayWriteIntoSpecs(t *testing.T) {
	s, r, _, repo := specsFixture(t)
	uuid, err := s.Start(1, "add dark mode", "", "")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	target := filepath.Join(repo, "specs", "002-dark-mode")
	covers := func(dirs []string) bool {
		for _, w := range dirs {
			w = filepath.Clean(w)
			if specsWithin(w, target) && specsWithin(repo, w) {
				return true
			}
		}
		return false
	}
	if spec := r.lastSpec(); !covers(spec.WritableDirs) {
		t.Errorf("first-turn WritableDirs = %v, want one covering %s inside the project", spec.WritableDirs, target)
	}
	if dirs := s.WritableDirs(uuid); !covers(dirs) {
		t.Errorf("resume WritableDirs = %v, want one covering %s inside the project", dirs, target)
	}
}

// specsWithin reports whether p is root or below it.
func specsWithin(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
