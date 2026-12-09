package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The phase DTO carries the quality trio: the doc's `**Quality:**` row as
// written (qualityHeader), and the effective level and its source the run
// stamped (qualityLevel, qualitySource). A phase that never ran reads the
// column defaults — off / "" — never a missing key.
func TestEpicPhaseDTOCarriesQuality(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	mustExecEpics(t, db, `UPDATE epic_phases SET quality_header='strict — D-3 (migration)',
		quality_level='strict', quality_source='header' WHERE workspace_task_id=? AND seq=1`, taskID)

	resp, err := http.Get(srv.URL + "/api/epics?projectId=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw []struct {
		Phases []map[string]json.RawMessage `json:"phases"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 || len(raw[0].Phases) != 2 {
		t.Fatalf("raw epics = %+v", raw)
	}
	want := []map[string]string{
		{"qualityHeader": "strict — D-3 (migration)", "qualityLevel": "strict", "qualitySource": "header"},
		{"qualityHeader": "", "qualityLevel": "off", "qualitySource": ""},
	}
	for i, p := range raw[0].Phases {
		for k, w := range want[i] {
			v, ok := p[k]
			if !ok {
				t.Fatalf("phase %d: %s missing from the phase DTO", i+1, k)
			}
			var got string
			if err := json.Unmarshal(v, &got); err != nil {
				t.Fatalf("phase %d: %s = %s, want a string: %v", i+1, k, v, err)
			}
			if got != w {
				t.Errorf("phase %d: %s = %q, want %q", i+1, k, got, w)
			}
		}
	}
}
