package api

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

// The phase payload carries the TDD check's churn list (quality-gates phase 13)
// under tddDetail.churn: the edited hunks of tests that existed before the run.
func TestEpicPayloadTDDDetailCarriesChurn(t *testing.T) {
	srv, db, taskID, phases := findingsFixture(t)
	p1 := phases[1]
	v := tddcheck.Verdict{Verdict: tddcheck.VerdictPass, Pass: true, Churn: []tddcheck.ChurnEntry{
		{File: "web/src/old.test.ts", Line: 5, Kind: tddcheck.ChurnChanged, Old: "expect(x).toBe(4)", New: "expect(x).toBe(5)"},
	}}
	if _, err := db.Exec(`UPDATE epic_phases SET tdd_mode = 'on', tdd_verdict = ?, tdd_detail = ? WHERE id = ?`,
		v.Verdict, phaserun.TDDDetailJSON(v), p1); err != nil {
		t.Fatal(err)
	}
	type churn struct {
		File string `json:"file"`
		Line int    `json:"line"`
		Kind string `json:"kind"`
		Old  string `json:"old"`
		New  string `json:"new"`
	}
	var epics []struct {
		TaskID int64 `json:"taskId"`
		Phases []struct {
			ID        int64 `json:"id"`
			TDDDetail *struct {
				Churn []churn `json:"churn"`
			} `json:"tddDetail"`
		} `json:"phases"`
	}
	getJSON(t, srv.URL+"/api/epics", &epics)
	for _, e := range epics {
		for _, p := range e.Phases {
			if e.TaskID != taskID || p.ID != p1 {
				continue
			}
			if p.TDDDetail == nil || len(p.TDDDetail.Churn) != 1 {
				t.Fatalf("tddDetail = %+v, want one churn entry", p.TDDDetail)
			}
			want := churn{File: "web/src/old.test.ts", Line: 5, Kind: "changed", Old: "expect(x).toBe(4)", New: "expect(x).toBe(5)"}
			if got := p.TDDDetail.Churn[0]; got != want {
				t.Fatalf("churn[0] = %+v, want %+v", got, want)
			}
			return
		}
	}
	t.Fatal("phase not in the payload")
}
