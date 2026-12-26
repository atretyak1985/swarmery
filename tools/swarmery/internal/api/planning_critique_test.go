package api

// The plan critic in the staged wizard (plan 101, phase 2):
//
//	the first close of the plan stage starts one critic on its own (SC-1);
//	approve and return work while it runs, after it failed and without it, and
//	cancel a running one (SC-4);
//	POST …/planning/stage/return {remark, critiquePoints} sends exactly the
//	chosen points to the planner (SC-5), refuses a point about a spec-stage file
//	(SC-6) and records the sent numbers as taken (SC-8);
//	SWARMERY_PLANNING_CRITIC off starts nothing (SC-8).

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/plancritic"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

const critSettingEnv = "SWARMERY_PLANNING_CRITIC"

// critPoint builds one point of the critic's json block.
type critPoint struct {
	What       string   `json:"what"`
	Evidence   []string `json:"evidence"`
	Cost       string   `json:"cost"`
	Change     string   `json:"change"`
	Confidence string   `json:"confidence"`
	File       string   `json:"file"`
}

// critReply renders a critic reply ending in the fenced json block.
func critReply(points ...critPoint) string {
	b, _ := json.Marshal(map[string]any{"points": points, "not_checked": "the web tests"})
	return "The weakest part is the rollback.\n```json\n" + string(b) + "\n```\n"
}

// critDefaultPoints: two returnable README points and one about spec.md (AD-8).
var critDefaultPoints = []critPoint{
	{What: "POINT-ONE no rollback for the migration", Evidence: []string{"internal/store/migrations/0159.sql:3"}, Cost: "a bad deploy cannot be undone", Change: "CHANGE-ONE add a rollback line", Confidence: "high", File: "README.md"},
	{What: "POINT-TWO the seam runs inside the ingest loop", Evidence: []string{"internal/planning/gates.go:300"}, Cost: "slow transcripts", Change: "CHANGE-TWO hand the run to Go\n```go\nGo(run)\n```", Confidence: "medium", File: "README.md"},
	{What: "POINT-THREE SC-3 is not measurable", Evidence: []string{"spec.md:20"}, Cost: "no test can prove it", Change: "CHANGE-THREE name a number", Confidence: "low", File: "spec.md"},
}

// critRunner is the critic's verify.Runner: it answers with reply, fails with
// err, or — block set — waits until its run is cancelled.
type critRunner struct {
	mu    sync.Mutex
	calls int
	reply string
	err   error
	block bool
}

func (r *critRunner) Run(ctx context.Context, _ verify.RunSpec) (*verify.Run, error) {
	r.mu.Lock()
	r.calls++
	reply, err, block := r.reply, r.err, r.block
	r.mu.Unlock()
	if block {
		<-ctx.Done()
		return &verify.Run{ExitCode: -1}, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	return &verify.Run{Output: reply}, nil
}

func (r *critRunner) count() int { r.mu.Lock(); defer r.mu.Unlock(); return r.calls }

// critFixture is a planning server with the critic attached.
type critFixture struct {
	base   string
	svc    *planning.Service
	critic *plancritic.Service
	runner *critRunner
	uuid   string
	sid    int64
	seq    int
}

// newCritFixture builds the server, attaches a critic over runner, and drives
// the wizard to the review stop of the spec stage.
func newCritFixture(t *testing.T, runner *critRunner, uuid string, sid int64) *critFixture {
	t.Helper()
	t.Setenv(tStagesSettingAPI, "on")
	if os.Getenv("SWARMERY_CLAUDE_BIN") == "" {
		t.Setenv("SWARMERY_CLAUDE_BIN", "/usr/bin/true")
	}
	srv, db, svc := serverWithPlanning(t, &planStubRunner{})
	wg := &sync.WaitGroup{}
	critic := &plancritic.Service{
		DB:         db,
		Run:        runner,
		Go:         func(fn func()) { wg.Add(1); go func() { defer wg.Done(); fn() }() },
		DaemonPort: 7777,
	}
	AttachPlanCritic(svc, critic)
	t.Cleanup(func() {
		critic.Cancel(critWizardID(t, svc, uuid))
		wg.Wait()
		AttachPlanCritic(nil, nil)
	})
	f := &critFixture{base: srv.URL, svc: svc, critic: critic, runner: runner, uuid: uuid, sid: sid, seq: 1}
	tPlanningToReview(t, srv.URL, svc, uuid, sid)
	return f
}

// critWizardID is the planning_sessions id of the wizard with uuid (0 if none).
func critWizardID(t *testing.T, svc *planning.Service, uuid string) int64 {
	t.Helper()
	var id int64
	_ = svc.DB.QueryRow(`SELECT id FROM planning_sessions WHERE session_uuid=?`, uuid).Scan(&id)
	return id
}

// closeStage lands the planner's reply for the running stage and ingests it.
func (f *critFixture) closeStage(t *testing.T, text string) {
	t.Helper()
	f.seq++
	if _, err := f.svc.DB.Exec(
		`INSERT INTO turns(session_id, seq, role, started_at, text) VALUES(?, ?, 'assistant', '2026-01-01T00:00:01Z', ?)`,
		f.sid, f.seq, text+"\nPLAN SAVED: "+tSavedDirAPI+"\n"); err != nil {
		t.Fatal(err)
	}
	f.svc.OnSessionTurns(f.uuid)
	if s := wizardStatusInDB(t, f.svc.DB, f.uuid); s != tAwaitingReviewAPI {
		t.Fatalf("wizard status = %q after the stage reply, want %s", s, tAwaitingReviewAPI)
	}
}

// post sends body to a wizard route and returns the status and the body text.
func (f *critFixture) post(t *testing.T, path string, body any) (int, string) {
	t.Helper()
	resp := postPlanningJSON(t, f.base+"/api/projects/1/planning/"+path, body)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusAccepted {
		waitResumeSettled(t, f.uuid)
	}
	return resp.StatusCode, string(b)
}

// approve approves the stage under review and expects 202.
func (f *critFixture) approve(t *testing.T) {
	t.Helper()
	if code, body := f.post(t, "stage/approve", nil); code != http.StatusAccepted {
		t.Fatalf("approve = %d, want 202; body: %s", code, body)
	}
}

// toPlanStop approves the spec stage and closes the plan stage.
func (f *critFixture) toPlanStop(t *testing.T) {
	t.Helper()
	f.approve(t)
	f.closeStage(t, "Solution written.")
}

// critiques counts the wizard's critique rows.
func (f *critFixture) critiques(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.svc.DB.QueryRow(`SELECT COUNT(*) FROM planning_critiques WHERE wizard_id=?`,
		critWizardID(t, f.svc, f.uuid)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// critiqueDTO is GET …/planning/critique's critique.
type critiqueDTO struct {
	Status     string `json:"status"`
	NotChecked string `json:"notChecked"`
	RawReply   string `json:"rawReply"`
	Detail     string `json:"detail"`
	Stale      bool   `json:"stale"`
	Taken      []int  `json:"taken"`
	SessionID  string `json:"sessionUuid"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	Points     []struct {
		Number     int      `json:"number"`
		Returnable bool     `json:"returnable"`
		What       string   `json:"what"`
		Evidence   []string `json:"evidence"`
		Change     string   `json:"change"`
		File       string   `json:"file"`
	} `json:"points"`
}

// getCritique reads GET …/planning/critique; nil when it holds none.
func (f *critFixture) getCritique(t *testing.T) *critiqueDTO {
	t.Helper()
	resp, err := http.Get(f.base + "/api/projects/1/planning/critique")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET critique = %d, want 200; body: %s", resp.StatusCode, b)
	}
	var out struct {
		Critique *critiqueDTO `json:"critique"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out.Critique
}

// awaitCritique polls until the critique leaves running.
func (f *critFixture) awaitCritique(t *testing.T, want string) *critiqueDTO {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if c := f.getCritique(t); c != nil && c.Status == want {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("critique never reached %s (now %+v)", want, f.getCritique(t))
	return nil
}

// critArgvClaude installs a stub claude that writes each of its arguments on
// its own line to the returned file, so a test reads the planner's message.
func critArgvClaude(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	dump := filepath.Join(dir, "argv")
	bin := filepath.Join(dir, "claude")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > " + dump + ".tmp\nmv " + dump + ".tmp " + dump + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SWARMERY_CLAUDE_BIN", bin)
	return dump
}

// readArgv waits for the stub's dump and returns it, removing it for the next.
func readArgv(t *testing.T, dump string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(dump); err == nil {
			_ = os.Remove(dump)
			return string(b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the stub claude never wrote its argv")
	return ""
}

// ── SC-1 / SC-8: the automatic start ──

// SC-1: the first close of plan starts one critic; spec, phases and a rewritten
// plan start none.
func TestCritiqueAutoStart_SC1(t *testing.T) {
	runner := &critRunner{reply: critReply(critDefaultPoints...)}
	f := newCritFixture(t, runner, "uuid-crit-auto", 301)
	if n := f.critiques(t); n != 0 {
		t.Fatalf("critiques after the spec stage = %d, want 0", n)
	}

	f.toPlanStop(t)
	if n := f.critiques(t); n != 1 {
		t.Fatalf("critiques after the first plan close = %d, want 1", n)
	}
	f.awaitCritique(t, plancritic.StatusDone)

	if code, body := f.post(t, "stage/return", map[string]any{"remark": "tighten the rollback"}); code != http.StatusAccepted {
		t.Fatalf("return = %d, want 202; body: %s", code, body)
	}
	f.closeStage(t, "Solution rewritten.")
	if n := f.critiques(t); n != 1 {
		t.Errorf("critiques after the rewritten plan closed = %d, want 1", n)
	}

	f.approve(t)
	f.closeStage(t, "Phases written.")
	if n := f.critiques(t); n != 1 {
		t.Errorf("critiques after the phases stage = %d, want 1", n)
	}
	if c := runner.count(); c != 1 {
		t.Errorf("critic runs = %d, want 1", c)
	}
}

// SC-8: with SWARMERY_PLANNING_CRITIC off the plan close starts nothing, and
// "run again" still starts one by hand.
func TestCritiqueAutoStart_SettingOff_SC8(t *testing.T) {
	t.Setenv(critSettingEnv, "off")
	runner := &critRunner{reply: critReply(critDefaultPoints...)}
	f := newCritFixture(t, runner, "uuid-crit-off", 302)
	f.toPlanStop(t)
	if n := f.critiques(t); n != 0 {
		t.Fatalf("critiques with the setting off = %d, want 0", n)
	}
	if c := f.getCritique(t); c != nil {
		t.Errorf("GET critique with none = %+v, want null", c)
	}
	if code, body := f.post(t, "critique", nil); code != http.StatusAccepted {
		t.Fatalf("POST critique (run by hand) = %d, want 202; body: %s", code, body)
	}
	if n := f.critiques(t); n != 1 {
		t.Errorf("critiques after a run by hand = %d, want 1", n)
	}
}

// The routes: GET numbers the points and marks spec-stage files unreturnable;
// POST refuses a second run while one runs and any run outside the plan stop.
func TestCritiqueRoutes_SC6(t *testing.T) {
	runner := &critRunner{reply: critReply(critDefaultPoints...)}
	f := newCritFixture(t, runner, "uuid-crit-routes", 303)
	if code, _ := f.post(t, "critique", nil); code != http.StatusConflict {
		t.Errorf("POST critique on the spec stop = %d, want 409", code)
	}
	f.toPlanStop(t)
	c := f.awaitCritique(t, plancritic.StatusDone)
	if len(c.Points) != 3 {
		t.Fatalf("points = %d, want 3", len(c.Points))
	}
	for i, p := range c.Points {
		if p.Number != i+1 {
			t.Errorf("point %d number = %d, want %d", i, p.Number, i+1)
		}
		if want := p.File != "spec.md"; p.Returnable != want {
			t.Errorf("point %d (%s) returnable = %v, want %v", i+1, p.File, p.Returnable, want)
		}
	}
	if c.NotChecked == "" || c.SessionID == "" || c.StartedAt == "" || c.FinishedAt == "" || c.Taken == nil {
		t.Errorf("critique misses a field: %+v", c)
	}

	runner.mu.Lock()
	runner.block = true
	runner.mu.Unlock()
	if code, body := f.post(t, "critique", nil); code != http.StatusAccepted {
		t.Fatalf("POST critique (run again) = %d, want 202; body: %s", code, body)
	}
	if code, _ := f.post(t, "critique", nil); code != http.StatusConflict {
		t.Errorf("POST critique while one runs = %d, want 409", code)
	}
}

// ── SC-4: it never blocks ──

// SC-4: approve answers 202 with the critic running (and cancels it), failed,
// and absent.
func TestCritiqueNeverBlocks_Approve_SC4(t *testing.T) {
	cases := []struct {
		name    string
		runner  *critRunner
		off     bool
		status  string // the critique's status after the approve; "" = none
		awaitBy string
	}{
		{name: "running", runner: &critRunner{block: true}, status: plancritic.StatusCancelled},
		{name: "failed", runner: &critRunner{err: errors.New("no claude")}, status: plancritic.StatusFailed, awaitBy: plancritic.StatusFailed},
		{name: "absent", runner: &critRunner{}, off: true},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.off {
				t.Setenv(critSettingEnv, "off")
			}
			f := newCritFixture(t, tc.runner, "uuid-crit-approve-"+tc.name, int64(310+i))
			f.toPlanStop(t)
			if tc.awaitBy != "" {
				f.awaitCritique(t, tc.awaitBy)
			}
			f.approve(t)
			if s := wizardStatusInDB(t, f.svc.DB, f.uuid); s != planning.StatusProceeding {
				t.Errorf("wizard after approve = %q, want proceeding", s)
			}
			c := f.getCritique(t)
			switch {
			case tc.status == "" && c != nil:
				t.Errorf("critique = %+v, want none", c)
			case tc.status != "" && (c == nil || c.Status != tc.status):
				t.Errorf("critique after approve = %+v, want status %s", c, tc.status)
			}
		})
	}
}

// SC-4: return answers 202 with the critic running (and cancels it), failed,
// and absent; a wizard cancel cancels a running critic too.
func TestCritiqueNeverBlocks_ReturnAndCancel_SC4(t *testing.T) {
	cases := []struct {
		name    string
		runner  *critRunner
		off     bool
		status  string
		awaitBy string
	}{
		{name: "running", runner: &critRunner{block: true}, status: plancritic.StatusCancelled},
		{name: "failed", runner: &critRunner{err: errors.New("no claude")}, status: plancritic.StatusFailed, awaitBy: plancritic.StatusFailed},
		{name: "absent", runner: &critRunner{}, off: true},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.off {
				t.Setenv(critSettingEnv, "off")
			}
			f := newCritFixture(t, tc.runner, "uuid-crit-return-"+tc.name, int64(320+i))
			f.toPlanStop(t)
			if tc.awaitBy != "" {
				f.awaitCritique(t, tc.awaitBy)
			}
			if code, body := f.post(t, "stage/return", map[string]any{"remark": "split the storage work"}); code != http.StatusAccepted {
				t.Fatalf("return = %d, want 202; body: %s", code, body)
			}
			c := f.getCritique(t)
			switch {
			case tc.status == "" && c != nil:
				t.Errorf("critique = %+v, want none", c)
			case tc.status != "" && (c == nil || c.Status != tc.status):
				t.Errorf("critique after return = %+v, want status %s", c, tc.status)
			}
		})
	}

	t.Run("wizard cancel", func(t *testing.T) {
		f := newCritFixture(t, &critRunner{block: true}, "uuid-crit-cancel", 330)
		f.toPlanStop(t)
		if code, body := f.post(t, "cancel", nil); code != http.StatusAccepted {
			t.Fatalf("cancel = %d, want 202; body: %s", code, body)
		}
		if c := f.getCritique(t); c == nil || c.Status != plancritic.StatusCancelled {
			t.Errorf("critique after the wizard cancel = %+v, want cancelled", c)
		}
	})
}

// ── SC-5 / SC-6: return with points ──

// SC-5: points alone, remark alone and both reach the planner's message with
// exactly the chosen points; code fences inside a point are neutralised.
func TestReturnWithPoints_SC5(t *testing.T) {
	dump := critArgvClaude(t)
	f := newCritFixture(t, &critRunner{reply: critReply(critDefaultPoints...)}, "uuid-crit-points", 340)
	_ = readArgv(t, dump) // the PROCEED turn
	f.toPlanStop(t)
	_ = readArgv(t, dump) // the approve turn
	f.awaitCritique(t, plancritic.StatusDone)

	const header = "Points from an independent reading of the plan, chosen by the operator:"
	steps := []struct {
		name    string
		body    map[string]any
		want    []string
		notWant []string
	}{
		{
			name:    "points alone",
			body:    map[string]any{"critiquePoints": []int{2}},
			want:    []string{header, "POINT-TWO", "internal/planning/gates.go:300", "CHANGE-TWO", "'''go"},
			notWant: []string{"POINT-ONE", "POINT-THREE", "```go"},
		},
		{
			name:    "remark alone",
			body:    map[string]any{"remark": "REMARK-ALONE keep the seam cheap"},
			want:    []string{"REMARK-ALONE"},
			notWant: []string{header, "POINT-ONE", "POINT-TWO", "POINT-THREE"},
		},
		{
			name:    "both",
			body:    map[string]any{"remark": "REMARK-BOTH and these", "critiquePoints": []int{1, 2}},
			want:    []string{"REMARK-BOTH", header, "POINT-ONE", "CHANGE-ONE", "internal/store/migrations/0159.sql:3", "POINT-TWO"},
			notWant: []string{"POINT-THREE"},
		},
	}
	for i, st := range steps {
		if i > 0 {
			f.closeStage(t, "Solution rewritten.")
		}
		code, body := f.post(t, "stage/return", st.body)
		if code != http.StatusAccepted {
			t.Fatalf("%s: return = %d, want 202; body: %s", st.name, code, body)
		}
		msg := readArgv(t, dump)
		for _, w := range st.want {
			if !strings.Contains(msg, w) {
				t.Errorf("%s: the planner's message lacks %q:\n%s", st.name, w, msg)
			}
		}
		for _, nw := range st.notWant {
			if strings.Contains(msg, nw) {
				t.Errorf("%s: the planner's message carries %q:\n%s", st.name, nw, msg)
			}
		}
		if strings.Contains(st.name, "both") && strings.Index(msg, "REMARK-BOTH") > strings.Index(msg, header) {
			t.Errorf("%s: the operator's remark must come before the points", st.name)
		}
	}
}

// SC-5, SC-6: every malformed return is refused with 400 and leaves the
// wizard in awaiting_review.
func TestReturnWithPoints_Refused_SC5_SC6(t *testing.T) {
	f := newCritFixture(t, &critRunner{reply: critReply(critDefaultPoints...)}, "uuid-crit-400", 350)

	// Points outside the plan stage (the spec stop).
	if code, _ := f.post(t, "stage/return", map[string]any{"remark": "x", "critiquePoints": []int{1}}); code != http.StatusBadRequest {
		t.Errorf("points on the spec stop = %d, want 400", code)
	}
	if s := wizardStatusInDB(t, f.svc.DB, f.uuid); s != tAwaitingReviewAPI {
		t.Fatalf("wizard after a refused return = %q, want %s", s, tAwaitingReviewAPI)
	}

	f.toPlanStop(t)
	f.awaitCritique(t, plancritic.StatusDone)
	for name, body := range map[string]map[string]any{
		"both empty":      {},
		"blank both":      {"remark": "  ", "critiquePoints": []int{}},
		"unknown number":  {"critiquePoints": []int{9}},
		"number zero":     {"critiquePoints": []int{0}},
		"number twice":    {"critiquePoints": []int{1, 1}},
		"not returnable":  {"critiquePoints": []int{3}},
		"remark too long": {"remark": strings.Repeat("x", 4001), "critiquePoints": []int{1}},
	} {
		if code, resp := f.post(t, "stage/return", body); code != http.StatusBadRequest {
			t.Errorf("%s: return = %d, want 400; body: %s", name, code, resp)
		}
		if s := wizardStatusInDB(t, f.svc.DB, f.uuid); s != tAwaitingReviewAPI {
			t.Fatalf("%s: wizard after a refused return = %q, want %s", name, s, tAwaitingReviewAPI)
		}
	}
	if resumeInFlight(f.uuid) {
		t.Error("a resume was spawned for a refused return")
	}
}

// SC-5: five long Cyrillic points — far over the remark's 4,000 bytes — are
// accepted, and all five reach the planner.
func TestReturnWithPoints_FiveLongCyrillic_SC5(t *testing.T) {
	dump := critArgvClaude(t)
	long := strings.Repeat("Довгий український текст пункту. ", 30) // ≈ 1,900 bytes
	var points []critPoint
	for i := 1; i <= 5; i++ {
		tag := "ПУНКТ-" + string(rune('0'+i))
		points = append(points, critPoint{What: tag + " " + long, Evidence: []string{"README.md:1"}, Cost: long, Change: long, Confidence: "high", File: "README.md"})
	}
	f := newCritFixture(t, &critRunner{reply: critReply(points...)}, "uuid-crit-cyr", 360)
	_ = readArgv(t, dump)
	f.toPlanStop(t)
	_ = readArgv(t, dump)
	f.awaitCritique(t, plancritic.StatusDone)

	code, body := f.post(t, "stage/return", map[string]any{"critiquePoints": []int{1, 2, 3, 4, 5}})
	if code != http.StatusAccepted {
		t.Fatalf("return with five long points = %d, want 202; body: %s", code, body)
	}
	msg := readArgv(t, dump)
	for i := 1; i <= 5; i++ {
		if tag := "ПУНКТ-" + string(rune('0'+i)); !strings.Contains(msg, tag) {
			t.Errorf("the planner's message lacks %s", tag)
		}
	}
}

// ── SC-8: taken points are recorded ──

// SC-8: taken holds the sent numbers after a return, and stays [] when the
// return was refused.
func TestReturnRecordsTaken_SC8(t *testing.T) {
	f := newCritFixture(t, &critRunner{reply: critReply(critDefaultPoints...)}, "uuid-crit-taken", 370)
	f.toPlanStop(t)
	f.awaitCritique(t, plancritic.StatusDone)

	if code, _ := f.post(t, "stage/return", map[string]any{"critiquePoints": []int{1, 1}}); code != http.StatusBadRequest {
		t.Fatalf("refused return = %d, want 400", code)
	}
	if c := f.getCritique(t); c == nil || c.Taken == nil || len(c.Taken) != 0 {
		t.Fatalf("taken after a refused return = %+v, want []", c)
	}

	if code, body := f.post(t, "stage/return", map[string]any{"remark": "and these", "critiquePoints": []int{2, 1}}); code != http.StatusAccepted {
		t.Fatalf("return = %d, want 202; body: %s", code, body)
	}
	c := f.getCritique(t)
	if c == nil || !slices.Equal(c.Taken, []int{1, 2}) {
		t.Errorf("taken after the return = %+v, want [1 2]", c)
	}
}
