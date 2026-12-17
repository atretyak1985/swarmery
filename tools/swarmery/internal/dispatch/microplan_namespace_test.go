package dispatch

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// carveWorkspace registers a project's workspace namespace the way wsingest
// does — under the ONBOARDING slug, which is deliberately not the registry slug
// ('p') the test project carries.
func carveWorkspace(t *testing.T, db *sql.DB, slug, rootPath string, projectID int64) {
	t.Helper()
	carveWorkspaceAt(t, db, slug, rootPath, projectID, "2026-09-19T00:00:00Z")
}

// carveWorkspaceAt is carveWorkspace with an explicit last_scanned, creating the
// namespace dir on disk as onboarding does.
func carveWorkspaceAt(t *testing.T, db *sql.DB, slug, rootPath string, projectID int64, scanned string) {
	t.Helper()
	if err := os.MkdirAll(rootPath, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rootPath, err)
	}
	if _, err := db.Exec(
		`INSERT INTO workspaces(slug, root_path, project_id, last_scanned)
		 VALUES(?, ?, ?, ?)`, slug, rootPath, projectID, scanned); err != nil {
		t.Fatalf("carve workspace %s: %v", slug, err)
	}
}

// SC-14: the namespace onboarding carved for a project no longer decides where
// a NEW card goes — it only decides which EXISTING legacy micro-plan is reused.
// A carved project's new card lands in the service tree, and nothing is written
// into the carved namespace or into the <root>/<registry slug> tree beside it.
func TestMintMicroPlan_SC14_ACarvedNamespaceGetsNoNewMicroPlan(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	carved := filepath.Join(s.WorkspaceRoot, "carved-by-onboarding")
	carveWorkspace(t, db, "carved-by-onboarding", carved, 1)

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	assertUnderServiceWorking(t, projectPathOf(t, db, 1), workspaceDirOf(t, s, id), "card-t-42")
	if entries, err := os.ReadDir(carved); err != nil || len(entries) != 0 {
		t.Fatalf("the carved namespace was written to: %v %v", entries, err)
	}
	if _, err := os.Stat(filepath.Join(s.WorkspaceRoot, "p")); !os.IsNotExist(err) {
		t.Fatalf("a registry-slug tree was created under the workspace root: %v", err)
	}
}

// The regression the carved-namespace lookup exists for, in its SC-14 form.
// A card whose micro-plan already sits in the namespace onboarding carved must
// keep using THAT plan — not one under <root>/<registry slug>, which names a
// tree onboarding never created and which wsingest would index as a separate
// workspace and project, splitting the card from its plan.
func TestMintMicroPlan_UsesTheCarvedWorkspaceNotTheRegistrySlug(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	carved := filepath.Join(s.WorkspaceRoot, "carved-by-onboarding")
	carveWorkspace(t, db, "carved-by-onboarding", carved, 1)
	want := legacyCardDir(t, carved, "T-42", s.clock())
	legacyCardDir(t, filepath.Join(s.WorkspaceRoot, "p"), "T-42", s.clock())

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	dir := workspaceDirOf(t, s, id)
	if dir == "" {
		t.Fatal("tasks.workspace_dir is empty — nothing joins the card to its micro-plan")
	}
	if stray := filepath.Join(s.WorkspaceRoot, "p"); strings.HasPrefix(dir, stray+string(filepath.Separator)) {
		t.Fatalf("micro-plan taken from the registry-slug tree %q — the split is back", stray)
	}
	if dir != want {
		t.Fatalf("workspace_dir = %q, want the carved namespace's micro-plan %q", dir, want)
	}
}

// SC-14: a project with no workspace row used to get its micro-plans under
// <root>/<registry slug>, so that spelling remains the legacy fallback: a plan
// already sitting there is reused.
func TestMintMicroPlan_FallsBackToRegistrySlugWhenNoWorkspaceMapped(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()
	existing := legacyCardDir(t, filepath.Join(s.WorkspaceRoot, "p"), "T-42", s.clock())

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	if got := workspaceDirOf(t, s, id); got != existing {
		t.Fatalf("workspace_dir = %q, want the existing registry-slug micro-plan %q", got, existing)
	}
}

// Coverage for workspaces.project_id having no uniqueness constraint (two
// workspace rows mapped to one project must still yield the card once, not
// fanned out) now lives on the workspaceOnePerProject fix itself:
// TestCandidates_TwoWorkspacesForOneProject_ListCardOnce in repo_root_test.go.

// When a project maps to two workspace rows, workspaceOnePerProject picks ONE
// for both runRoot (the repo overlay) and the legacy micro-plan lookup: the most
// recently scanned. The stale namespace here sorts first lexicographically, so
// the old MIN(root_path) rule would have picked it.
func TestMintMicroPlan_PrefersTheMostRecentlyScannedWorkspaceWhenProjectHasTwo(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	stale := filepath.Join(s.WorkspaceRoot, "a-stale")
	live := filepath.Join(s.WorkspaceRoot, "z-live")
	carveWorkspaceAt(t, db, "a-stale", stale, 1, "2026-01-01T00:00:00Z")
	carveWorkspaceAt(t, db, "z-live", live, 1, "2026-09-20T00:00:00Z")

	// The shared rule, observed where runRoot reads it.
	insertTask(t, db, "T-probe", taskOpts{})
	cands, err := s.candidates()
	if err != nil || len(cands) != 1 {
		t.Fatalf("candidates = %d (%v), want 1", len(cands), err)
	}
	if cands[0].WorkspaceRoot != live {
		t.Fatalf("candidate WorkspaceRoot (runRoot's input) = %q, want the live %q", cands[0].WorkspaceRoot, live)
	}
	if _, err := db.Exec(`DELETE FROM tasks`); err != nil {
		t.Fatal(err)
	}

	// Both namespaces hold a plan for the card: the live one is reused.
	legacyCardDir(t, stale, "T-42", s.clock())
	want := legacyCardDir(t, live, "T-42", s.clock())

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	if got := workspaceDirOf(t, s, id); got != want {
		t.Fatalf("workspace_dir = %q, want the live namespace's micro-plan %q", got, want)
	}
}

// workspaces.root_path comes straight from the DB; a mapping that points
// OUTSIDE the configured workspace root is never trusted, even when a plan for
// the card sits there — the card gets a fresh one in its service tree.
func TestMintMicroPlan_RefusesAWorkspaceOutsideTheRoot(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	outside := filepath.Join(t.TempDir(), "elsewhere")
	carveWorkspace(t, db, "elsewhere", outside, 1)
	legacyCardDir(t, outside, "T-42", s.clock())

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	dir := workspaceDirOf(t, s, id)
	if strings.HasPrefix(dir, outside+string(filepath.Separator)) {
		t.Fatalf("micro-plan reused outside the workspace root: %q", dir)
	}
	assertUnderServiceWorking(t, projectPathOf(t, db, 1), dir, "card-t-42")
}

// A mapped namespace that no longer exists on disk is not recreated from a DB
// row; the card's micro-plan goes to the service tree.
func TestMintMicroPlan_FallsBackWhenTheMappedWorkspaceIsGone(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	gone := filepath.Join(s.WorkspaceRoot, "removed-namespace")
	if _, err := db.Exec(
		`INSERT INTO workspaces(slug, root_path, project_id, last_scanned) VALUES('removed-namespace', ?, 1, '2026-09-19T00:00:00Z')`,
		gone); err != nil {
		t.Fatal(err)
	}

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	assertUnderServiceWorking(t, projectPathOf(t, db, 1), workspaceDirOf(t, s, id), "card-t-42")
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Fatalf("the removed namespace was recreated from its DB row: %v", err)
	}
}
