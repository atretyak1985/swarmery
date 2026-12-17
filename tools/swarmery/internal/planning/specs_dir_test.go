package planning

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// SC-13: the specs prompt names the exact flat dir with the issued number,
// says the number is fixed, requires the **Started:** row, and drops the
// workspace shape and the plan/ leaf.
func TestBuildPromptWith_SC13_SpecsDirShape(t *testing.T) {
	for _, stages := range []bool{false, true} {
		p := BuildPromptWith("idea", "/ws-root", PromptOptions{
			SpecsDir: "/repo/specs", Number: 4, Today: "2026-12-17", Stages: stages,
		})
		requireAll(t, "specs prompt", p,
			"/repo/specs/004-<slug>/README.md",
			"already issued",
			"**Started:** 2026-12-17 · **Status:** active",
			"Write ONLY inside your plan dir",
		)
		for _, gone := range []string{"workspace/working", "plan/README.md", "plan/spec.md", "/ws-root"} {
			if strings.Contains(p, gone) {
				t.Errorf("stages=%v: specs prompt still says %q", stages, gone)
			}
		}
	}
}

// The date is the planner's to fill when the caller passes none.
func TestBuildPromptWith_SpecsTodayPlaceholder(t *testing.T) {
	p := BuildPromptWith("idea", "", PromptOptions{SpecsDir: "/repo/specs", Number: 12})
	requireAll(t, "specs prompt", p, "/repo/specs/012-<slug>/", "**Started:** "+todayPlaceholder)
}

// SC-13: the spec stage of a wizard holding a reservation names the reserved
// dir; stages of a flat specs/ dir point at README.md, not plan/README.md.
func TestBuildStageMessageIn_SC13_SpecsTarget(t *testing.T) {
	msg := BuildStageMessageIn(StageSpec, "", "/repo/specs/004-<slug>")
	requireAll(t, "spec stage", msg, "Plan dir: /repo/specs/004-<slug>/", "already issued")

	plan := BuildStageMessageIn(StagePlan, "/repo/specs/004-dark-mode", "")
	if strings.Contains(plan, "plan/README.md") {
		t.Errorf("plan stage of a flat dir still names plan/README.md:\n%s", plan)
	}
	if !strings.Contains(plan, "section into README.md") {
		t.Errorf("plan stage of a flat dir does not name README.md:\n%s", plan)
	}
	if got, want := BuildStageMessageIn(StagePlan, tStagePlanDir, ""), BuildStageMessage(StagePlan, tStagePlanDir); got != want {
		t.Error("a workspace plan dir must keep the stage message byte for byte")
	}
}

// SC-13: the reservation decides what a wizard may save — its own number
// directly under specs/, nothing else — and what it may write.
func TestPlanDirAccepted_SC13_Reservation(t *testing.T) {
	s, _, db, repo := specsFixture(t)
	uuid, err := s.Start(1, "add dark mode", "", "")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	row, err := s.wizardByUUID(uuid)
	if err != nil || row == nil {
		t.Fatalf("wizard row: %v %v", row, err)
	}
	specs := filepath.Join(repo, "specs")
	for dir, want := range map[string]bool{
		filepath.Join(specs, "002-foo"):                                    true,
		filepath.Join(specs, "002-foo") + "/":                              true,
		filepath.Join(specs, "005-foo"):                                    false,
		filepath.Join(specs, "002-foo", "plan"):                            false,
		specs + "/x/../002-foo":                                            false,
		"/ws/acme/workspace/working/2026/12/17/foo/plan":                   false,
		filepath.Join(filepath.Dir(repo), "elsewhere", "specs", "002-foo"): false,
		"": false,
	} {
		if got := s.planDirAccepted(row, dir); got != want {
			t.Errorf("planDirAccepted(%q) = %v, want %v", dir, got, want)
		}
	}
	if got := s.WritableDirs(uuid); !reflect.DeepEqual(got, []string{specs}) {
		t.Errorf("WritableDirs = %q, want the specs dir only", got)
	}
	_ = db
}

// A wizard with no reservation — started before plans moved into specs/, or
// carried across a daemon restart — still saves the workspace shape, or a flat
// dir of any number under its project's specs/.
func TestPlanDirAccepted_NoReservationKeepsTheWorkspaceShape(t *testing.T) {
	s, _, db, repo := specsFixture(t)
	insertWizardRow(t, db, "uuid-before", StatusProceeding)
	row, err := s.wizardByUUID("uuid-before")
	if err != nil || row == nil {
		t.Fatalf("wizard row: %v %v", row, err)
	}
	for dir, want := range map[string]bool{
		"/ws/acme/workspace/working/2026/12/17/foo/plan": true,
		filepath.Join(repo, "specs", "007-foo"):          true,
		filepath.Join(repo, "specs", "007-foo", "plan"):  false,
		"/ws/acme/workspace/plans/foo/plan":              false,
	} {
		if got := s.planDirAccepted(row, dir); got != want {
			t.Errorf("planDirAccepted(%q) = %v, want %v", dir, got, want)
		}
	}
	got := s.WritableDirs("uuid-before")
	want := []string{filepath.Join(repo, "specs"), s.WorkspaceRoot}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("WritableDirs = %q, want %q", got, want)
	}
}

// SC-13: a number stays reserved while its wizard is open, even before the
// planner has written its dir; it is released once the wizard is cancelled.
func TestReserveNumber_SC13_HeldUntilTheWizardEnds(t *testing.T) {
	s, _, db, repo := specsFixture(t)
	first, err := s.Start(1, "first", "", "")
	if err != nil {
		t.Fatalf("Start #1: %v", err)
	}
	if r, _ := s.reservationOf(first); r.number != 2 {
		t.Fatalf("first reservation = %d, want 2", r.number)
	}
	// Another project's wizard on the same plans repo, while the first is open
	// and has written nothing yet.
	insertWizardRow(t, db, "uuid-other", StatusGenerating)
	home, _, err := plansHome(repo)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.reserveNumber("uuid-other", 2, home); err != nil || n != 3 {
		t.Errorf("second reservation = %d, %v; want 3 (2 is held by the open wizard)", n, err)
	}

	// The next Start on project 1 supersedes its first wizard, so 2 is no
	// longer held; 3 still is, and numbers only grow.
	third, err := s.Start(1, "third", "", "")
	if err != nil {
		t.Fatalf("Start #3: %v", err)
	}
	if r, _ := s.reservationOf(third); r.number != 4 {
		t.Errorf("third reservation = %d, want 4 (one past the held 3)", r.number)
	}
	if _, ok := s.reservationOf(first); ok {
		t.Error("the superseded wizard still holds its reservation")
	}

	// Every wizard finished: nothing is held, the next number comes from disk.
	if _, err := db.Exec(`UPDATE planning_sessions SET status = ?`, StatusCancelled); err != nil {
		t.Fatal(err)
	}
	if n, err := s.reserveNumber("uuid-later", 2, home); err != nil || n != 2 {
		t.Errorf("reservation after every wizard ended = %d, %v; want 2", n, err)
	}
	if _, ok := s.reservationOf("uuid-other"); ok {
		t.Error("the cancelled wizard still holds its reservation")
	}
}

// Start fetches the plans repo before it issues a number.
func TestStart_FetchesThePlansRepoFirst(t *testing.T) {
	s, _, _, repo := specsFixture(t)
	var fetched []string
	s.Fetch = func(root string) { fetched = append(fetched, root) }
	if _, err := s.Start(1, "idea", "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !reflect.DeepEqual(fetched, []string{repo}) {
		t.Errorf("fetched %q, want the plans repo %q once", fetched, repo)
	}
}

// SC-13: Start itself refuses a project on disk with no plans home — naming
// plansRepo — and a broken plansRepo, before a slot is taken or a wizard row
// written, so every caller (the wizard route, the retro-analysis route) gets
// the same refusal; a root that is not on this disk keeps the workspace prompt.
func TestStart_SC13_RefusesNoPlansHome(t *testing.T) {
	s, r, db, _ := specsFixture(t)
	bare := t.TempDir()
	if _, err := db.Exec(`UPDATE projects SET path = ? WHERE id = 1`, bare); err != nil {
		t.Fatal(err)
	}
	_, err := s.Start(1, "idea", "", "")
	if !errors.Is(err, ErrNoPlansHome) || !strings.Contains(err.Error(), "plansRepo") {
		t.Fatalf("no home: err = %v, want ErrNoPlansHome naming plansRepo", err)
	}
	if s.Snapshot(1).Active {
		t.Error("a refused Start left the project's slot taken")
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM planning_sessions`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Errorf("a refused Start wrote %d wizard rows", rows)
	}

	if err := os.MkdirAll(filepath.Join(bare, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bare, ".claude", "project.json"), []byte(`{"plansRepo":"../outside"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(1, "idea", "", ""); !errors.Is(err, ErrNoPlansHome) || !strings.Contains(err.Error(), "plansRepo") {
		t.Errorf("broken plansRepo: err = %v, want ErrNoPlansHome naming plansRepo", err)
	}
	if n := r.count(); n != 0 {
		t.Errorf("a refused Start spawned %d planner runs", n)
	}

	if _, err := db.Exec(`UPDATE projects SET path = '/repo/not-on-this-disk' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(1, "idea", "", ""); err != nil {
		t.Errorf("root not on disk: %v", err)
	}
}
