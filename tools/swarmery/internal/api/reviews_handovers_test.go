package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"
)

// handoverCounts mirrors the handoversByCause object.
type handoverCounts struct {
	Spec       *int `json:"spec"`
	Executor   *int `json:"executor"`
	Incomplete *int `json:"incomplete"`
}

type handoversResp struct {
	HandoversByCause handoverCounts `json:"handoversByCause"`
	ByProject        []struct {
		ProjectSlug      string         `json:"projectSlug"`
		HandoversByCause handoverCounts `json:"handoversByCause"`
	} `json:"byProject"`
	ByPlan []struct {
		TaskID           int64          `json:"taskId"`
		PlanTitle        string         `json:"planTitle"`
		ProjectSlug      string         `json:"projectSlug"`
		HandoversByCause handoverCounts `json:"handoversByCause"`
	} `json:"byPlan"`
}

func getHandovers(t *testing.T, url string) (int, handoversResp) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out handoversResp
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("decode %s: %v\n%s", url, err, body)
		}
	}
	return resp.StatusCode, out
}

// wantCounts checks all three keys are present with the given values.
func wantCounts(t *testing.T, where string, c handoverCounts, spec, executor, incomplete int) {
	t.Helper()
	if c.Spec == nil || c.Executor == nil || c.Incomplete == nil {
		t.Fatalf("%s: handoversByCause = %+v, want all of spec, executor, incomplete present", where, c)
	}
	if *c.Spec != spec || *c.Executor != executor || *c.Incomplete != incomplete {
		t.Errorf("%s: spec/executor/incomplete = %d/%d/%d, want %d/%d/%d",
			where, *c.Spec, *c.Executor, *c.Incomplete, spec, executor, incomplete)
	}
}

// GET /api/reviews/handovers counts the review handovers by cause — overall, per
// project and per plan — with every cause key present even at zero.
func TestReviewHandoversByCause(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)

	// No handovers yet: the keys are there, at zero.
	code, empty := getHandovers(t, srv.URL+"/api/reviews/handovers")
	if code != http.StatusOK {
		t.Fatalf("GET /api/reviews/handovers = %d, want 200", code)
	}
	wantCounts(t, "empty", empty.HandoversByCause, 0, 0, 0)

	for _, cause := range []string{"spec", "spec", "executor"} {
		mustExecAPI(t, db, `INSERT INTO review_handovers (workspace_task_id, phase_id, round, cause, reason, created_at)
			VALUES (?, 1, 1, ?, 'why', '2026-12-09T00:00:00Z')`, taskID, cause)
	}

	code, got := getHandovers(t, srv.URL+"/api/reviews/handovers")
	if code != http.StatusOK {
		t.Fatalf("GET = %d", code)
	}
	wantCounts(t, "overall", got.HandoversByCause, 2, 1, 0)
	if len(got.ByProject) != 1 || got.ByProject[0].ProjectSlug != "p" {
		t.Fatalf("byProject = %+v, want one row for project p", got.ByProject)
	}
	wantCounts(t, "project p", got.ByProject[0].HandoversByCause, 2, 1, 0)
	if len(got.ByPlan) != 1 || got.ByPlan[0].TaskID != taskID || got.ByPlan[0].ProjectSlug != "p" {
		t.Fatalf("byPlan = %+v, want one row for task %d", got.ByPlan, taskID)
	}
	wantCounts(t, "plan", got.ByPlan[0].HandoversByCause, 2, 1, 0)

	// Filters: ?taskId= narrows to the plan, ?project= to the project.
	_, byTask := getHandovers(t, srv.URL+"/api/reviews/handovers?taskId="+strconv.FormatInt(taskID, 10))
	wantCounts(t, "taskId filter", byTask.HandoversByCause, 2, 1, 0)
	_, other := getHandovers(t, srv.URL+"/api/reviews/handovers?taskId="+strconv.FormatInt(taskID+100, 10))
	wantCounts(t, "other task", other.HandoversByCause, 0, 0, 0)
	_, byProject := getHandovers(t, srv.URL+"/api/reviews/handovers?project=p")
	wantCounts(t, "project filter", byProject.HandoversByCause, 2, 1, 0)
	_, nope := getHandovers(t, srv.URL+"/api/reviews/handovers?project=nope")
	wantCounts(t, "unknown project", nope.HandoversByCause, 0, 0, 0)

	if code, _ := getHandovers(t, srv.URL+"/api/reviews/handovers?taskId=x"); code != http.StatusBadRequest {
		t.Errorf("a bad taskId = %d, want 400", code)
	}
}
