package api

import "testing"

// A session's labels read as null until the classifier wrote them.
func TestSessionDecisionLabels(t *testing.T) {
	srv, db := testServerWithDB(t)

	var labels map[string]any
	getJSON(t, srv.URL+"/api/decisions/labels/nope", &labels)
	if v, ok := labels["labels"]; !ok || v != nil {
		t.Errorf("labels = %v, want null", labels)
	}
	if _, err := db.Exec(`INSERT INTO session_labels (session_uuid, task_type, outcome, failure_cause, labeled_at)
		VALUES ('s1', 'bugfix', 'shipped', 'none', '2026-09-23T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	getJSON(t, srv.URL+"/api/decisions/labels/s1", &labels)
	if l, _ := labels["labels"].(map[string]any); l["outcome"] != "shipped" {
		t.Errorf("labels = %v", labels)
	}
}
