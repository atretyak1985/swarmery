package planmigrate_test

// What the move keeps beyond the files: the task row and its phases (ids and
// run state), the card ids, the header row, and the read-only, repeatable dry
// run. Built on the same fixture as migrate_test.go.

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planmigrate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskdir"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

type phaseState struct {
	id       int64
	runState string
	branch   string
	verdict  string
}

func (f *fixture) taskID(t *testing.T, externalID string) int64 {
	t.Helper()
	var id int64
	if err := f.db.QueryRow(`SELECT id FROM tasks WHERE external_id = ?`, externalID).Scan(&id); err != nil {
		t.Fatalf("task %s: %v", externalID, err)
	}
	return id
}

func (f *fixture) phaseStates(t *testing.T, taskID int64) []phaseState {
	t.Helper()
	rows, err := f.db.Query(`SELECT id, run_state, COALESCE(run_branch, ''), COALESCE(verify_verdict, '')
		FROM epic_phases WHERE workspace_task_id = ? ORDER BY id`, taskID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []phaseState
	for rows.Next() {
		var p phaseState
		if err := rows.Scan(&p.id, &p.runState, &p.branch, &p.verdict); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

// SC-15: the task is renamed in place — same row, new external id — so its
// phases keep their ids and run state through the move and the next scan, and
// every phase doc path now points into specs/.
func TestApplyRenamesTaskInPlaceAndKeepsPhaseState(t *testing.T) {
	f := newFixture(t)
	ids := map[string]int64{}
	before := map[string][]phaseState{}
	for _, p := range allPlans {
		id := f.taskID(t, p.oldID())
		ids[p.slug] = id
		if _, err := f.db.Exec(`UPDATE epic_phases SET run_state = 'done', run_branch = 'swarm/phase-' || id,
			verify_verdict = 'pass' WHERE workspace_task_id = ?`, id); err != nil {
			t.Fatal(err)
		}
		before[p.slug] = f.phaseStates(t, id)
	}

	f.apply(t)
	f.scan(t, wsingest.Config{WorkspaceRoot: f.root})

	for _, p := range allPlans {
		dir := f.migratedDir(t, p)
		newID := filepath.Base(dir)
		if got := f.taskID(t, newID); got != ids[p.slug] {
			t.Errorf("%s: task %s is row %d, want the renamed row %d", p.oldID(), newID, got, ids[p.slug])
		}
		if n := f.count(t, `SELECT COUNT(*) FROM tasks WHERE external_id IN (?, ?)`, newID, p.oldID()); n != 1 {
			t.Errorf("%s: %d task rows carry the old or the new id, want 1", p.oldID(), n)
		}
		if got := f.phaseStates(t, ids[p.slug]); !reflect.DeepEqual(got, before[p.slug]) {
			t.Errorf("%s: phase rows changed in the move\n got: %+v\nwant: %+v", p.oldID(), got, before[p.slug])
		}
		if n := f.count(t, `SELECT COUNT(*) FROM epic_phases WHERE workspace_task_id = ? AND doc_path NOT LIKE ?`,
			ids[p.slug], dir+"/%"); n != 0 {
			t.Errorf("%s: %d phase doc paths still point outside %s", p.oldID(), n, dir)
		}
	}
}

// SC-16: with the old workspace gone and no workspace root set, the rescan
// files every moved plan under the task row it had — no second row per plan.
func TestScanWithoutWorkspaceKeepsTheRenamedTaskRows(t *testing.T) {
	f := newFixture(t)
	ids := map[string]int64{}
	for _, p := range allPlans {
		ids[p.slug] = f.taskID(t, p.oldID())
	}
	f.apply(t)
	newIDs := map[string]string{}
	for _, p := range allPlans {
		newIDs[p.slug] = filepath.Base(f.migratedDir(t, p))
	}

	if err := os.RemoveAll(f.root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENT_WORKSPACE_ROOT", "")
	t.Setenv("SWARMERY_WORKSPACE_ROOT", "")
	f.scan(t, wsingest.Config{})
	f.scan(t, wsingest.Config{})

	for _, p := range allPlans {
		if n := f.count(t, `SELECT COUNT(*) FROM tasks WHERE external_id = ?`, newIDs[p.slug]); n != 1 {
			t.Errorf("%s: %d task rows, want the one renamed row", newIDs[p.slug], n)
		}
		if got := f.taskID(t, newIDs[p.slug]); got != ids[p.slug] {
			t.Errorf("%s: indexed as row %d, want the renamed row %d", newIDs[p.slug], got, ids[p.slug])
		}
	}
}

// SC-15: the README gets `**Started:** <date> · **Status:** <status>` under its
// H1 and nothing else changes; the archived plan reads archived.
func TestApplyHeadsReadmeWithStartedAndStatus(t *testing.T) {
	f := newFixture(t)
	src := map[string]string{}
	for _, p := range allPlans {
		src[p.slug] = readFile(t, filepath.Join(f.taskDir(p), "plan", planReadme))
	}

	f.apply(t)

	for _, p := range allPlans {
		status := "active"
		if p.zone == "archive" {
			status = "archived"
		}
		row := "**Started:** " + p.date + " · **Status:** " + status
		got := readFile(t, filepath.Join(f.migratedDir(t, p), planReadme))
		if !strings.HasPrefix(got, "# "+p.title+"\n\n"+row+"\n\n") {
			t.Errorf("%s README does not open with its H1 and %q:\n%s", p.slug, row, got)
		}
		if back := strings.Replace(got, "\n\n"+row, "", 1); back != src[p.slug] {
			t.Errorf("%s README changed beyond the header row:\n got: %q\nwant: %q", p.slug, back, src[p.slug])
		}
	}
	// The rest of the task dir — the card README — waits in the attic.
	attic := filepath.Join(f.code, ".swarmery", "workspace", "attic", alpha.oldID(), "README.md")
	if got, want := readFile(t, attic), readFile(t, filepath.Join(f.taskDir(alpha), "README.md")); got != want {
		t.Errorf("attic copy of the card README differs:\n got: %q\nwant: %q", got, want)
	}
}

// SC-15: Plan writes nothing — files or database — and two calls list the same
// moves, numbered by start date.
func TestPlanIsReadOnlyAndRepeatable(t *testing.T) {
	f := newFixture(t)
	files := snapshot(t, f.root, f.code)
	db := dumpTables(t, f.db)

	a, err := planmigrate.Plan(f.db, f.options())
	if err != nil {
		t.Fatal(err)
	}
	b, err := planmigrate.Plan(f.db, f.options())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("two Plan calls differ:\n%+v\n%+v", a, b)
	}
	if diff := snapshotDiff(files, snapshot(t, f.root, f.code)); diff != "" {
		t.Errorf("Plan changed files:\n%s", diff)
	}
	if got := dumpTables(t, f.db); got != db {
		t.Errorf("Plan changed the database")
	}
	got := map[string]string{}
	for _, m := range a {
		if m.Kind == planmigrate.KindPlan {
			got[m.OldID] = m.NewID
		}
	}
	want := map[string]string{zulu.oldID(): "001-zulu", alpha.oldID(): "002-alpha",
		mike.oldID(): "003-mike", kilo.oldID(): "004-kilo"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan numbers = %v, want %v", got, want)
	}
}

// SC-15: a card dir moves whole into the project's service tree with its id,
// its task row and phase rows follow it, and the next scan finds it there.
func TestApplyMovesCardIntoServiceTreeKeepingItsID(t *testing.T) {
	f := newFixture(t)
	old, err := taskdir.MintMicroPlanIn(f.ns, taskdir.Card{ExternalID: "T-9", Title: "Fix the thing", Prompt: "fix it"},
		time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	f.scan(t, wsingest.Config{WorkspaceRoot: f.root})
	cardID := "2026-05-01-" + filepath.Base(old)
	id := f.taskID(t, cardID)
	if _, err := f.db.Exec(`UPDATE tasks SET workspace_dir = ? WHERE id = ?`, old, id); err != nil {
		t.Fatal(err)
	}
	phases := f.phaseStates(t, id)
	if len(phases) == 0 {
		t.Fatal("fixture: the card has no indexed phase")
	}

	moves, err := planmigrate.Plan(f.db, f.options())
	if err != nil {
		t.Fatal(err)
	}
	var card *planmigrate.Move
	for i := range moves {
		if moves[i].OldID == cardID {
			card = &moves[i]
		}
	}
	if card == nil || card.Kind != planmigrate.KindCard || card.NewID != cardID || card.Skip != "" {
		t.Fatalf("card move = %+v, want kind card keeping id %s", card, cardID)
	}

	f.apply(t)
	f.scan(t, wsingest.Config{WorkspaceRoot: f.root})

	moved := filepath.Join(f.code, ".swarmery", "workspace", "working", "2026", "05", "01", filepath.Base(old))
	if _, err := os.Stat(filepath.Join(moved, "plan", "README.md")); err != nil {
		t.Fatalf("card not in the service tree: %v", err)
	}
	if !markerAtOrAbove(old, f.root) {
		t.Error("the old card dir has no .migrated marker")
	}
	if n := f.count(t, `SELECT COUNT(*) FROM tasks WHERE external_id = ?`, cardID); n != 1 {
		t.Errorf("card %s has %d task rows, want 1", cardID, n)
	}
	var dir string
	if err := f.db.QueryRow(`SELECT workspace_dir FROM tasks WHERE id = ?`, id).Scan(&dir); err != nil || dir != moved {
		t.Errorf("tasks.workspace_dir = %q (%v), want %q", dir, err, moved)
	}
	if got := f.phaseStates(t, id); !reflect.DeepEqual(got, phases) {
		t.Errorf("card phases changed\n got: %+v\nwant: %+v", got, phases)
	}
	if n := aliasRowsNaming(t, f.db, cardID); n != 0 {
		t.Errorf("a card keeps its id and needs no alias; task_aliases has %d row(s)", n)
	}
}
