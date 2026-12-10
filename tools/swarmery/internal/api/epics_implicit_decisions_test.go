package api

import (
	"os"
	"testing"
)

// Implicit decisions (proportional quality gates, phase 12): the phase payload
// carries the executor's declared decisions and the reviewer's found ones the
// executor did not declare. One declared + two found, one of them matching ⇒
// exactly one undeclared. At off both lists are empty.
func TestEpicPayloadUndeclaredDecisions(t *testing.T) {
	srv, db, taskID, phases := findingsFixture(t)
	p1 := phases[1]
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	type decision struct {
		What string `json:"what"`
		File string `json:"file"`
		Line int    `json:"line"`
	}
	load := func(level string) (declared, undeclared []decision) {
		t.Helper()
		doc := "# Phase 2 — Export\n**Quality:** " + level + "\n\n## Goal\n\nx\n\n## Out of scope\n\n- the importer\n\n" +
			"## Acceptance Criteria\n\n- [x] `make test` passes\n\n## Review\n\n" +
			"```yaml\nkind: review\nround: 1\nverdict: PASS\nfindings: []\nimplicit_decisions:\n" +
			"  - {what: \"an empty export returns 204\", file: src/export/handler.ts, line: 44}\n" +
			"  - {what: \"a missing bucket is created on first write\", file: src/export/writer.ts, line: 88}\n```\n\n" +
			"## Completion Report\n\nShipped.\n\n**Decisions not in the doc**\n" +
			"- an empty export returns 204, not an empty file — src/export/handler.ts:41\n"
		if err := os.WriteFile(docPath, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		var epics []struct {
			TaskID int64 `json:"taskId"`
			Phases []struct {
				ID                  int64       `json:"id"`
				DeclaredDecisions   *[]decision `json:"declaredDecisions"`
				UndeclaredDecisions *[]decision `json:"undeclaredDecisions"`
			} `json:"phases"`
		}
		getJSON(t, srv.URL+"/api/epics", &epics)
		for _, e := range epics {
			for _, p := range e.Phases {
				if e.TaskID == taskID && p.ID == p1 {
					if p.DeclaredDecisions == nil || p.UndeclaredDecisions == nil {
						t.Fatalf("level %s: a decisions list is null or absent", level)
					}
					return *p.DeclaredDecisions, *p.UndeclaredDecisions
				}
			}
		}
		t.Fatal("phase not in the payload")
		return nil, nil
	}

	declared, undeclared := load("standard")
	if len(declared) != 1 || declared[0].File != "src/export/handler.ts" || declared[0].Line != 41 {
		t.Errorf("standard: declared = %+v, want the handler.ts:41 line", declared)
	}
	if len(undeclared) != 1 || undeclared[0].File != "src/export/writer.ts" || undeclared[0].Line != 88 ||
		undeclared[0].What != "a missing bucket is created on first write" {
		t.Errorf("standard: undeclared = %+v, want exactly the writer.ts:88 item", undeclared)
	}

	if declared, undeclared := load("off"); len(declared) != 0 || len(undeclared) != 0 {
		t.Errorf("off: declared = %+v, undeclared = %+v; want both empty", declared, undeclared)
	}
}
