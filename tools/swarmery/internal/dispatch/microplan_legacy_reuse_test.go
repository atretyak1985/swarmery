package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskdir"
)

// legacyCardDir pre-mints a card's micro-plan in a legacy namespace, as an
// earlier daemon would have.
func legacyCardDir(t *testing.T, ns, externalID string, day time.Time) string {
	t.Helper()
	dir, err := taskdir.MintMicroPlanIn(ns, taskdir.Card{ExternalID: externalID, Title: "old", Prompt: "p"}, day)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// SC-14: a card whose micro-plan already exists in the legacy workspace keeps
// using it — the migration moves it, dispatch does not fork a second copy.
func TestMintMicroPlan_SC14_ReusesAMicroPlanAlreadyInTheLegacyNamespace(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{}, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()
	carved := filepath.Join(s.WorkspaceRoot, "carved-by-onboarding")
	carveWorkspace(t, db, "carved-by-onboarding", carved, 1)
	existing := legacyCardDir(t, carved, "T-42", s.clock())

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	if got := workspaceDirOf(t, s, id); got != existing {
		t.Fatalf("workspace_dir = %q, want the existing legacy micro-plan %q", got, existing)
	}
	if _, err := os.Stat(filepath.Join(projectPathOf(t, db, 1), ".swarmery", "workspace")); !os.IsNotExist(err) {
		t.Fatalf("a service-tree copy was minted beside the legacy plan: %v", err)
	}
}

// SC-14: a card re-dispatched on a later day keeps the legacy micro-plan it
// recorded the first time, instead of starting a new one in the service tree.
func TestMintMicroPlan_SC14_ReusesTheRecordedLegacyDirFromAnEarlierDay(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{}, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()
	earlier := legacyCardDir(t, filepath.Join(s.WorkspaceRoot, "p"), "T-42", s.clock().Add(-72*time.Hour))

	id := insertTask(t, db, "T-42", taskOpts{})
	if _, err := db.Exec(`UPDATE tasks SET workspace_dir=? WHERE id=?`, earlier, id); err != nil {
		t.Fatal(err)
	}
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	if got := workspaceDirOf(t, s, id); got != earlier {
		t.Fatalf("workspace_dir = %q, want the recorded legacy dir %q", got, earlier)
	}
}

// SC-14: a recorded dir OUTSIDE the configured workspace root is not trusted —
// the card gets a fresh micro-plan in its service tree.
func TestMintMicroPlan_SC14_IgnoresARecordedDirOutsideTheWorkspaceRoot(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{}, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()
	outside := legacyCardDir(t, filepath.Join(t.TempDir(), "elsewhere"), "T-42", s.clock())

	id := insertTask(t, db, "T-42", taskOpts{})
	if _, err := db.Exec(`UPDATE tasks SET workspace_dir=? WHERE id=?`, outside, id); err != nil {
		t.Fatal(err)
	}
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	assertUnderServiceWorking(t, projectPathOf(t, db, 1), workspaceDirOf(t, s, id), "card-t-42")
}

// SC-14: the first mint into a git project keeps the service dir out of its
// history.
func TestMintMicroPlan_SC14_IgnoresTheServiceDirInGit(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{}, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	raw, err := os.ReadFile(filepath.Join(projectPathOf(t, db, 1), ".gitignore"))
	if err != nil {
		t.Fatalf("no .gitignore written: %v", err)
	}
	if !strings.Contains(string(raw), ".swarmery/\n") {
		t.Fatalf(".gitignore = %q, want a .swarmery/ line", raw)
	}
}

// SC-14: a service tree that cannot be written is a failed mint, which stays
// non-fatal — the run proceeds docless.
func TestMintMicroPlan_SC14_UnwritableServiceTreeIsNonFatal(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{root: t.TempDir()})
	s.WorkspaceRoot = t.TempDir()
	if err := os.WriteFile(filepath.Join(projectPathOf(t, db, 1), ".swarmery"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	id := insertTask(t, db, "T-42", taskOpts{})
	s.Schedule()
	waitFor(t, func() bool { return column(t, db, id) != "todo" })

	if got := workspaceDirOf(t, s, id); got != "" {
		t.Errorf("workspace_dir = %q, want empty after a failed mint", got)
	}
	if r.count() != 1 {
		t.Fatalf("runs = %d, want 1 — the run proceeds docless", r.count())
	}
}
