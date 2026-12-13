package phaserun

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// followUpDoc is a merged phase's doc: two auto criteria (already ticked, the
// work merged), one [MANUAL] and one [LAND], plus a guard with an allow list —
// the bloomblum 12.12.2026 shape (criteria ticked, PR merged, verdict FAIL).
const followUpPhaseDoc = "# Phase 2 — Line-item CRUD\nStatus: In progress\n" +
	"**Repo:** `/repo/p` · **Depends on:** 1\n**Verify:** normal\n**Review:** on\n**Effort:** high\n\n" +
	"## Acceptance Criteria\n\n" +
	"- [x] the API returns 201 on create\n" +
	"- [x] the API returns 404 on an unknown id\n" +
	"- [x] [MANUAL] spot check the staging dashboard\n" +
	"- [x] [LAND] phase PR merged into main\n\n" +
	"## Guard\n\n```yaml\nkind: guard\nprotected_paths:\n  - \"**/*_test.go\"\nstop_if:\n  - criterion impossible\n" +
	"allow:\n  - \"pkg/a_test.go\"\n```\n\n## Completion Report\n\nShipped.\n"

const followUpReadme = "# Order line items\n\n## Phases\n\n" +
	"| # | Phase | Doc | Depends on | Repo |\n" +
	"|---|-------|-----|------------|------|\n" +
	"| 1 | Schema | `phase-1-schema.md` | — | /repo/p |\n" +
	"| 2 | Line-item CRUD | `phase-2-line-item-crud.md` | 1 | /repo/p |\n" +
	"\nCritical path: 1 → 2.\n"

const followUpManifest = `{
  "task": "order-line-items",
  "source": "planner",
  "planner": "planner",
  "phases": [
    { "id": 1, "file": "phase-1-schema.md", "title": "Schema", "repos": ["/repo/p"], "depends_on": [],
      "parallel_group": null, "kind": "implementation", "manual_legs": false },
    { "id": 2, "file": "phase-2-line-item-crud.md", "title": "Line-item CRUD", "repos": ["/repo/p"], "depends_on": [1],
      "parallel_group": null, "kind": "implementation", "manual_legs": false }
  ]
}
`

// followUpFixture is a real store with phase 2 (merged, FAIL verdict) and its
// plan's README + manifest on disk.
func followUpFixture(t *testing.T) (db *sql.DB, taskID, p2 int64, docPath string) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "followup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	planDir := t.TempDir()
	docPath = filepath.Join(planDir, "phase-2-line-item-crud.md")
	mustWriteDoc(t, docPath, followUpPhaseDoc)
	mustWriteDoc(t, filepath.Join(planDir, "README.md"), followUpReadme)
	mustWriteDoc(t, filepath.Join(planDir, "manifest.json"), followUpManifest)

	if _, err := db.Exec(`INSERT INTO projects(id, path, slug, first_seen) VALUES(1,'/repo/p','p','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	res, err := db.Exec(`INSERT INTO tasks (project_id, title, prompt, status, created_at, started_at, source, external_id)
		VALUES (1,'Order line items','goal','running','2026-12-01T00:00:00Z','2026-12-01T00:00:00Z','workspace','2026-12-01-order-line-items')`)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ = res.LastInsertId()
	res, err = db.Exec(`INSERT INTO epic_phases
		(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done,
		 run_state, landing_state, pr_number, verify_mode, verify_verdict, verify_detail)
		VALUES (?, 2, 'Phase 2 — Line-item CRUD', ?, '[1]', 4, 4, 'done', 'merged', 84, 'normal', 'fail', 'checkout bug')`,
		taskID, docPath)
	if err != nil {
		t.Fatal(err)
	}
	p2, _ = res.LastInsertId()
	return db, taskID, p2, docPath
}

func readFollowUpFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// SC: CreateFollowUp moves the named open criteria into a new phase doc with a
// [LAND] line of its own, extends the README and manifest, notes the source
// doc, and marks it done with verdict superseded-by-follow-up so a dependent's
// gate releases.
func TestCreateFollowUp_MovesCriteriaAndReleasesSourcePhase(t *testing.T) {
	db, taskID, p2, docPath := followUpFixture(t)
	dir := filepath.Dir(docPath)

	res, err := CreateFollowUp(db, p2, []int{0, 1}, "verify came back FAIL after the merge", time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("CreateFollowUp: %v", err)
	}
	if res.Seq != 3 || res.DocName != "phase-3-line-item-crud-follow-up.md" || res.TaskID != taskID {
		t.Fatalf("result = %+v, want seq 3 / phase-3-line-item-crud-follow-up.md / task %d", res, taskID)
	}
	wantMoved := []string{"the API returns 201 on create", "the API returns 404 on an unknown id"}
	if !reflect.DeepEqual(res.Moved, wantMoved) {
		t.Fatalf("Moved = %q, want %q", res.Moved, wantMoved)
	}

	newDoc := readFollowUpFile(t, filepath.Join(dir, "phase-3-line-item-crud-follow-up.md"))
	for _, want := range []string{
		"# Phase 3 — Line-item CRUD (follow-up)\nStatus: Pending\n**Repo:** `/repo/p` · **Depends on:** 2\n",
		"**Verify:** normal\n**Review:** on\n**Effort:** high\n",
		"- [ ] the API returns 201 on create\n- [ ] the API returns 404 on an unknown id\n- [ ] [LAND] phase PR merged into main\n",
	} {
		if !strings.Contains(newDoc, want) {
			t.Errorf("new doc lacks %q:\n%s", want, newDoc)
		}
	}
	if !strings.HasSuffix(newDoc, "## Completion Report\n") {
		t.Errorf("new doc does not end in an empty Completion Report:\n%s", newDoc)
	}

	rows, err := wsingest.ParsePlanTable(readFollowUpFile(t, filepath.Join(dir, "README.md")))
	if err != nil || len(rows) != 3 {
		t.Fatalf("README rows = %+v, %v", rows, err)
	}
	want := wsingest.PlanPhase{Seq: 3, Name: "Line-item CRUD (follow-up)", Doc: "phase-3-line-item-crud-follow-up.md",
		DependsOn: []int{2}, Repo: "/repo/p"}
	if !reflect.DeepEqual(rows[2], want) {
		t.Errorf("README row = %+v, want %+v", rows[2], want)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil || !json.Valid(raw) {
		t.Fatalf("manifest is not valid JSON (%v):\n%s", err, raw)
	}
	var m struct {
		Phases []struct {
			ID        int    `json:"id"`
			File      string `json:"file"`
			DependsOn []int  `json:"depends_on"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Phases) != 3 {
		t.Fatalf("manifest phases = %+v, %v", m.Phases, err)
	}
	if p := m.Phases[2]; p.ID != 3 || p.File != "phase-3-line-item-crud-follow-up.md" || !reflect.DeepEqual(p.DependsOn, []int{2}) {
		t.Errorf("manifest entry = %+v", p)
	}

	src := readFollowUpFile(t, docPath)
	if !strings.Contains(src, "Status: Done") {
		t.Errorf("source doc status not set to Done:\n%s", src)
	}
	if !strings.Contains(src, "phase 3") || !strings.Contains(src, "verify came back FAIL after the merge") {
		t.Errorf("source doc has no note of the follow-up:\n%s", src)
	}
	// Still carries the ticked criteria and the guard — nothing removed from an
	// already-landed doc.
	if !strings.Contains(src, "- [x] the API returns 201 on create") || !strings.Contains(src, "allow:\n  - \"pkg/a_test.go\"") {
		t.Errorf("source doc lost its own content:\n%s", src)
	}

	var docStatus, verdict, detail string
	if err := db.QueryRow(`SELECT doc_status, verify_verdict, verify_detail FROM epic_phases WHERE id = ?`, p2).
		Scan(&docStatus, &verdict, &detail); err != nil {
		t.Fatal(err)
	}
	if docStatus != "done" || verdict != "superseded-by-follow-up" || !strings.Contains(detail, "phase 3") {
		t.Errorf("source row = doc_status=%q verdict=%q detail=%q, want done/superseded-by-follow-up/mentioning phase 3",
			docStatus, verdict, detail)
	}
}

// An unknown criterion index is a 400-shaped error (ErrFollowUpBadIndex), and
// nothing is written.
func TestCreateFollowUp_UnknownIndexRefused(t *testing.T) {
	db, _, p2, docPath := followUpFixture(t)
	before := readFollowUpFile(t, docPath)

	if _, err := CreateFollowUp(db, p2, []int{99}, "oops", time.Now()); !errors.Is(err, ErrFollowUpBadIndex) {
		t.Fatalf("err = %v, want ErrFollowUpBadIndex", err)
	}
	if got := readFollowUpFile(t, docPath); got != before {
		t.Errorf("a refused follow-up changed the source doc")
	}
	dir := filepath.Dir(docPath)
	if _, err := os.Stat(filepath.Join(dir, "phase-3-line-item-crud-follow-up.md")); err == nil {
		t.Errorf("a refused follow-up still created the new phase doc")
	}
}

// No criteria named is ErrFollowUpNoCriteria.
func TestCreateFollowUp_NoCriteriaRefused(t *testing.T) {
	db, _, p2, _ := followUpFixture(t)
	if _, err := CreateFollowUp(db, p2, nil, "oops", time.Now()); !errors.Is(err, ErrFollowUpNoCriteria) {
		t.Fatalf("err = %v, want ErrFollowUpNoCriteria", err)
	}
}

// An unknown phase id is ErrFollowUpPhaseNotFound.
func TestCreateFollowUp_PhaseNotFound(t *testing.T) {
	db, _, _, _ := followUpFixture(t)
	if _, err := CreateFollowUp(db, 404, []int{0}, "oops", time.Now()); !errors.Is(err, ErrFollowUpPhaseNotFound) {
		t.Fatalf("err = %v, want ErrFollowUpPhaseNotFound", err)
	}
}
