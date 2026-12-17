package dispatch

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskdir"
)

// projectPathOf reads projects.path — the project root a card's service data
// now lives under.
func projectPathOf(t *testing.T, db *sql.DB, projectID int64) string {
	t.Helper()
	var p string
	if err := db.QueryRow(`SELECT path FROM projects WHERE id=?`, projectID).Scan(&p); err != nil {
		t.Fatalf("project %d path: %v", projectID, err)
	}
	return p
}

// realPath resolves symlinks so a /var vs /private/var tempdir spelling cannot
// make two names of one dir compare unequal.
func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatalf("resolve %s: %v", p, err)
	}
	return r
}

// assertUnderServiceWorking fails unless dir is
// <project>/.swarmery/workspace/working/YYYY/MM/DD/card-<id>.
func assertUnderServiceWorking(t *testing.T, project, dir, wantLeaf string) {
	t.Helper()
	if dir == "" {
		t.Fatal("tasks.workspace_dir is empty — nothing joins the card to its micro-plan")
	}
	base := filepath.Join(realPath(t, project), ".swarmery", "workspace", "working")
	got := realPath(t, dir)
	rel, err := filepath.Rel(base, got)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatalf("micro-plan landed outside the project's service tree.\n got: %q\nwant under: %q", got, base)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 4 || len(parts[0]) != 4 || len(parts[1]) != 2 || len(parts[2]) != 2 {
		t.Fatalf("micro-plan path under the service tree = %q, want YYYY/MM/DD/%s", rel, wantLeaf)
	}
	if parts[3] != wantLeaf {
		t.Fatalf("micro-plan leaf = %q, want %q", parts[3], wantLeaf)
	}
}

// SC-14: a new board card's micro-plan is created in
// <project>/.swarmery/workspace/working/…/card-<id>/, with its phase doc in it.
func TestMintMicroPlan_SC14_LandsInTheProjectServiceTree(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	dir := workspaceDirOf(t, s, id)
	assertUnderServiceWorking(t, projectPathOf(t, db, 1), dir, "card-t-42")
	if _, err := os.Stat(taskdir.PhaseDocPath(dir)); err != nil {
		t.Fatalf("the micro-plan's phase doc is missing: %v", err)
	}
}

// SC-14: the separate workspace tree is no longer written for a new card — the
// configured workspace root stays exactly as empty as it started.
func TestMintMicroPlan_SC14_WritesNothingUnderTheWorkspaceRoot(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	if dir := workspaceDirOf(t, s, id); dir == "" {
		t.Fatal("no micro-plan was minted at all")
	}
	entries, err := os.ReadDir(s.WorkspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("the workspace root was written to for a new card: %v", names)
	}
}

// SC-14: "new cards write there at once" — even a project that still has a
// legacy workspace namespace carved for it gets its NEW card's micro-plan in
// its own service tree, not in the old namespace.
func TestMintMicroPlan_SC14_PrefersTheServiceTreeOverALegacyCarvedWorkspace(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	legacy := filepath.Join(s.WorkspaceRoot, "carved-by-onboarding")
	carveWorkspace(t, db, "carved-by-onboarding", legacy, 1)

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	dir := workspaceDirOf(t, s, id)
	if strings.HasPrefix(dir, legacy+string(filepath.Separator)) {
		t.Fatalf("new card's micro-plan minted into the legacy workspace namespace: %q", dir)
	}
	assertUnderServiceWorking(t, projectPathOf(t, db, 1), dir, "card-t-42")
}
