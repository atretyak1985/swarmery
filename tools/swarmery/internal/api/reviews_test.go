package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// reviewsFixture seeds phase_reviews on top of epicFixture: two phase-scope
// reviews of phase 1, one plan-scope review that is still unacked, and one that
// is acked. It returns the ids in insertion order.
func reviewsFixture(t *testing.T) (srvURL string, db *sql.DB, taskID, phase1 int64, ids []int64) {
	t.Helper()
	srv, db, taskID, _ := epicFixture(t)
	if err := db.QueryRow(`SELECT id FROM epic_phases WHERE workspace_task_id=? AND seq=1`, taskID).Scan(&phase1); err != nil {
		t.Fatal(err)
	}
	tid := strconv.FormatInt(taskID, 10)
	insert := func(scope string, phaseID any, runUUID, verdict, acked string) int64 {
		t.Helper()
		var a any
		if acked != "" {
			a = acked
		}
		res, err := db.Exec(`INSERT INTO phase_reviews
			(scope, phase_id, workspace_task_id, session_uuid, run_session_uuid, verdict, detail, findings,
			 fix_round, started_at, finished_at, acked_at)
			VALUES (?, ?, ?, 'rev-uuid', ?, ?, 'reasons', '- P1 a.go:1 — wrong', 0,
			        '2026-10-10T10:00:00Z', '2026-10-10T10:05:00Z', ?)`,
			scope, phaseID, tid, runUUID, verdict, a)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	ids = []int64{
		insert("phase", phase1, "run-1", "fail", ""),
		insert("phase", phase1, "run-2", "pass", ""),
		insert("plan", nil, "branchset:abc123", "fail", ""),
		insert("plan", nil, "branchset:def456", "pass", "2026-10-10T11:00:00Z"),
	}
	return srv.URL, db, taskID, phase1, ids
}

func getReviews(t *testing.T, url string) (int, []reviewDTO) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	if strings.TrimSpace(string(body)) == "null" {
		t.Fatalf("GET %s encoded null, want []", url)
	}
	var out []reviewDTO
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode %s: %v\n%s", url, err, body)
	}
	return resp.StatusCode, out
}

func TestListReviewsPlanUnacked(t *testing.T) {
	url, _, taskID, _, ids := reviewsFixture(t)

	code, got := getReviews(t, url+"/api/reviews?scope=plan&unacked=1")
	if code != http.StatusOK || len(got) != 1 {
		t.Fatalf("plan&unacked: status %d, %d rows, want 200 and 1", code, len(got))
	}
	r := got[0]
	if r.ID != ids[2] || r.Scope != "plan" || r.PhaseID != nil || r.TaskID != taskID || r.PlanTitle != "My Epic" || r.ProjectSlug != "p" {
		t.Errorf("plan review = %+v", r)
	}
	if r.BranchSetKey != "abc123" || r.RunSessionUUID != "" {
		t.Errorf("branchSetKey=%q runSessionUuid=%q, want the key without its prefix and no run uuid", r.BranchSetKey, r.RunSessionUUID)
	}
	if r.Verdict != "fail" || r.Findings == "" || r.AckedAt != nil || r.FinishedAt == nil || r.CostUSD != nil {
		t.Errorf("plan review fields = %+v", r)
	}

	// All plan reviews, newest first.
	_, got = getReviews(t, url+"/api/reviews?scope=plan")
	if len(got) != 2 || got[0].ID != ids[3] || got[1].ID != ids[2] {
		t.Errorf("plan reviews = %v, want ids [%d %d]", reviewIDs(got), ids[3], ids[2])
	}
	if got[0].AckedAt == nil {
		t.Error("the acked review has no ackedAt")
	}
	// No filter: everything, newest first.
	_, got = getReviews(t, url+"/api/reviews")
	if len(got) != 4 || got[0].ID != ids[3] {
		t.Errorf("all reviews = %v", reviewIDs(got))
	}
	// taskId filter: an unknown plan has none, and that is [] not null.
	_, got = getReviews(t, url+"/api/reviews?taskId=99999")
	if len(got) != 0 {
		t.Errorf("reviews of an unknown plan = %v", reviewIDs(got))
	}
	_, got = getReviews(t, fmt.Sprintf("%s/api/reviews?taskId=%d&limit=1", url, taskID))
	if len(got) != 1 || got[0].ID != ids[3] {
		t.Errorf("limit=1 = %v, want [%d]", reviewIDs(got), ids[3])
	}

	for _, bad := range []string{"scope=board", "unacked=maybe", "taskId=x", "limit=0"} {
		if code, _ := getReviews(t, url+"/api/reviews?"+bad); code != http.StatusBadRequest {
			t.Errorf("?%s: status %d, want 400", bad, code)
		}
	}
}

func TestAckReview(t *testing.T) {
	url, db, _, _, ids := reviewsFixture(t)
	ack := func(id string, origin string) (int, reviewDTO) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, url+"/api/reviews/"+id+"/ack", nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var d reviewDTO
		if resp.StatusCode == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
				t.Fatal(err)
			}
		}
		return resp.StatusCode, d
	}
	plan := strconv.FormatInt(ids[2], 10)

	code, d := ack(plan, "")
	if code != http.StatusOK || d.ID != ids[2] || d.AckedAt == nil {
		t.Fatalf("ack: status %d, %+v", code, d)
	}
	first := *d.AckedAt
	// Idempotent: the first acknowledgement's time stays.
	mustExecAPI(t, db, `UPDATE phase_reviews SET acked_at='2026-10-10T12:00:00Z' WHERE id=?`, ids[2])
	code, d = ack(plan, "")
	if code != http.StatusOK || d.AckedAt == nil || *d.AckedAt != "2026-10-10T12:00:00Z" {
		t.Errorf("second ack: status %d, ackedAt %v, want the stored time kept (first was %s)", code, d.AckedAt, first)
	}
	if _, got := getReviews(t, url+"/api/reviews?scope=plan&unacked=1"); len(got) != 0 {
		t.Errorf("unacked plan reviews after the ack = %v, want none", reviewIDs(got))
	}

	if code, _ := ack("424242", ""); code != http.StatusNotFound {
		t.Errorf("ack unknown: status %d, want 404", code)
	}
	if code, _ := ack("abc", ""); code != http.StatusBadRequest {
		t.Errorf("ack bad id: status %d, want 400", code)
	}
	if code, _ := ack(plan, "https://evil.example"); code != http.StatusForbidden {
		t.Errorf("cross-origin ack: status %d, want 403", code)
	}
}

func TestListPhaseReviews(t *testing.T) {
	url, db, taskID, phase1, ids := reviewsFixture(t)

	code, got := getReviews(t, fmt.Sprintf("%s/api/epics/%d/phases/%d/reviews", url, taskID, phase1))
	if code != http.StatusOK || len(got) != 2 {
		t.Fatalf("phase reviews: status %d, %d rows, want 200 and 2", code, len(got))
	}
	if got[0].ID != ids[1] || got[1].ID != ids[0] {
		t.Errorf("phase reviews = %v, want newest first [%d %d]", reviewIDs(got), ids[1], ids[0])
	}
	r := got[1]
	if r.Scope != "phase" || r.PhaseID == nil || *r.PhaseID != phase1 || r.PhaseName != "Phase 1 — Schema" ||
		r.RunSessionUUID != "run-1" || r.BranchSetKey != "" || r.Verdict != "fail" {
		t.Errorf("phase review = %+v", r)
	}

	// Phase 2 has none: [] not null.
	var phase2 int64
	if err := db.QueryRow(`SELECT id FROM epic_phases WHERE workspace_task_id=? AND seq=2`, taskID).Scan(&phase2); err != nil {
		t.Fatal(err)
	}
	if code, got := getReviews(t, fmt.Sprintf("%s/api/epics/%d/phases/%d/reviews", url, taskID, phase2)); code != http.StatusOK || len(got) != 0 {
		t.Errorf("phase 2 reviews: status %d, %v", code, reviewIDs(got))
	}
	// A phase outside the epic is 404.
	if code, _ := getReviews(t, fmt.Sprintf("%s/api/epics/%d/phases/%d/reviews", url, taskID+1, phase1)); code != http.StatusNotFound {
		t.Errorf("phase of another epic: status %d, want 404", code)
	}
}

// The epic payload carries each phase's reviews, newest first and without their
// findings, so the Plans page sees a review the moment recordReview notifies —
// and a phase with none carries [] (never null), like reopens.
func TestEpicPhasesCarryReviews(t *testing.T) {
	url, _, taskID, phase1, ids := reviewsFixture(t)

	resp, err := http.Get(url + "/api/epics?projectId=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var raw []struct {
		TaskID int64                        `json:"taskId"`
		Phases []map[string]json.RawMessage `json:"phases"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("decode epics: %v\n%s", err, body)
	}
	var epics []epicDTO
	if err := json.Unmarshal(body, &epics); err != nil {
		t.Fatal(err)
	}
	var epic *epicDTO
	for i := range epics {
		if epics[i].TaskID == taskID {
			epic = &epics[i]
		}
	}
	if epic == nil || len(epic.Phases) < 2 {
		t.Fatalf("epic %d with two phases not in %s", taskID, body)
	}
	for _, e := range raw {
		for _, p := range e.Phases {
			if r, ok := p["reviews"]; !ok || string(r) == "null" {
				t.Errorf("phase %s: reviews = %s, want an array", p["id"], r)
			}
		}
	}
	for _, p := range epic.Phases {
		switch p.ID {
		case phase1:
			if got := reviewIDs(p.Reviews); len(got) != 2 || got[0] != ids[1] || got[1] != ids[0] {
				t.Errorf("phase 1 reviews = %v, want newest first [%d %d] and no plan-scope rows", got, ids[1], ids[0])
				continue
			}
			r := p.Reviews[0]
			if r.Verdict != "pass" || r.Detail != "reasons" || r.FixRound != 0 || r.StartedAt == "" ||
				r.FinishedAt == nil || r.RunSessionUUID != "run-2" {
				t.Errorf("phase 1 latest review = %+v", r)
			}
			for _, r := range p.Reviews {
				if r.Findings != "" {
					t.Errorf("review %d carries its findings in the epic payload (%q)", r.ID, r.Findings)
				}
			}
		default:
			if len(p.Reviews) != 0 {
				t.Errorf("phase %d reviews = %v, want none", p.ID, reviewIDs(p.Reviews))
			}
		}
	}
}

// Each review carries what its reviewer was shown (migration 0139) as the
// stored object; a review from before the record, and a cell that is not JSON,
// read as {}.
func TestReviewsCarryInputs(t *testing.T) {
	url, db, taskID, phase1, ids := reviewsFixture(t)
	const inputs = `{"v":1,"grader":"review","round":1,"docStripped":["completion-report"],"hints":["look-first"],"model":"opus","promptSha256":"abc"}`
	mustExecAPI(t, db, `UPDATE phase_reviews SET inputs_json=? WHERE id=?`, inputs, ids[1])
	mustExecAPI(t, db, `UPDATE phase_reviews SET inputs_json='not json' WHERE id=?`, ids[0])

	code, got := getReviews(t, fmt.Sprintf("%s/api/epics/%d/phases/%d/reviews", url, taskID, phase1))
	if code != http.StatusOK || len(got) != 2 {
		t.Fatalf("phase reviews: status %d, %d rows", code, len(got))
	}
	if string(got[0].Inputs) != inputs {
		t.Errorf("newest review inputs = %s, want %s", got[0].Inputs, inputs)
	}
	if string(got[1].Inputs) != "{}" {
		t.Errorf("invalid inputs cell = %s, want {}", got[1].Inputs)
	}
	// A plan review (never recorded) still carries the key, as {}.
	if _, plan := getReviews(t, url+"/api/reviews?scope=plan"); len(plan) == 0 || string(plan[0].Inputs) != "{}" {
		t.Errorf("plan review inputs = %v, want {}", plan)
	}

	// The wire name the web reads, on the reviews endpoint and in the epic payload.
	resp, err := http.Get(fmt.Sprintf("%s/api/epics/%d/phases/%d/reviews", url, taskID, phase1))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw []map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || string(raw[0]["inputs"]) != inputs {
		t.Errorf("raw review JSON = %v, want inputs %s", raw, inputs)
	}
	var epics []epicDTO
	resp2, err := http.Get(url + "/api/epics?projectId=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if err := json.NewDecoder(resp2.Body).Decode(&epics); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range epics {
		for _, p := range e.Phases {
			if p.ID == phase1 && len(p.Reviews) > 0 {
				found = string(p.Reviews[0].Inputs) == inputs
			}
		}
	}
	if !found {
		t.Error("the epic payload's phase reviews do not carry the newest review's inputs")
	}
}

func reviewIDs(rs []reviewDTO) []int64 {
	out := make([]int64, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func mustExecAPI(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("exec %s: %v", q, err)
	}
}

// A live check is listed with the plan reviews and serves its own screenshots,
// and nothing else.
func TestLiveCheckReviewAndItsShots(t *testing.T) {
	srvURL, db, taskID, _, ids := reviewsFixture(t)
	dir := t.TempDir()
	AttachLiveShots(dir)
	t.Cleanup(func() { AttachLiveShots("") })
	if err := os.MkdirAll(filepath.Join(dir, "live-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"01-home.png", "helper.js"} {
		if err := os.WriteFile(filepath.Join(dir, "live-1", f), []byte("bytes"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := db.Exec(`INSERT INTO phase_reviews (scope, workspace_task_id, session_uuid, run_session_uuid, verdict, started_at)
		VALUES ('live', ?, 'live-1', 'branchset:abc123', 'pass', '2026-10-10T12:00:00Z')`, strconv.FormatInt(taskID, 10))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()

	_, got := getReviews(t, srvURL+"/api/reviews?scope=plan&unacked=1")
	if len(got) != 2 || got[0].Scope != "live" || len(got[0].Shots) != 1 || got[0].Shots[0] != "01-home.png" || got[0].BranchSetKey != "abc123" {
		t.Fatalf("plan reviews = %+v, want the live check first with one shot", got)
	}
	for path, want := range map[string]int{
		fmt.Sprintf("%d/shots/01-home.png", id):           http.StatusOK,
		fmt.Sprintf("%d/shots/helper.js", id):             http.StatusNotFound,
		fmt.Sprintf("%d/shots/..%%2flive-1%%2fx.png", id): http.StatusNotFound,
		fmt.Sprintf("%d/shots/01-home.png", ids[2]):       http.StatusNotFound,
	} {
		resp, err := http.Get(srvURL + "/api/reviews/" + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", path, resp.StatusCode, want)
		}
		if want == http.StatusOK && resp.Header.Get("Content-Type") != "image/png" {
			t.Errorf("GET %s: Content-Type %q", path, resp.Header.Get("Content-Type"))
		}
	}
}

// A review's cost is the cost of the reviewer's own session, null until indexed.
func TestReviewCostComesFromItsSession(t *testing.T) {
	url, db, _, _, _ := reviewsFixture(t)
	for _, q := range []string{
		`INSERT INTO sessions (session_uuid, project_id, started_at) SELECT 'rev-uuid', id, '2026-10-10T10:00:00Z' FROM projects LIMIT 1`,
		`INSERT INTO turns (session_id, seq, role, started_at, cost_usd)
		 SELECT id, n, 'assistant', '2026-10-10T10:00:00Z', 0.25 FROM sessions, (SELECT 1 AS n UNION SELECT 2) WHERE session_uuid = 'rev-uuid'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_, got := getReviews(t, url+"/api/reviews?scope=plan&unacked=1")
	if len(got) != 1 || got[0].CostUSD == nil || *got[0].CostUSD != 0.5 {
		t.Errorf("reviews = %+v, want one costing 0.5", got)
	}
}
