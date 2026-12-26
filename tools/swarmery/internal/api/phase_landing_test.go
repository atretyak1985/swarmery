package api

// Handler tests for the plan-phase landing endpoints (phase_landing.go).
//
// The diff half runs against a REAL temp git repo (reviewRepo, as the board diff
// tests do): the review endpoint's job is to translate git's output. Everything
// that would talk to a code host — `git remote`, `git push`, `gh pr create`, the
// origin-HEAD lookup — goes through one scripted repoprovider.FakeExec, swapped
// into both landProvider and landExec. SWARMERY_SECRETS_DIR is a temp dir, so
// credstore never reads the operator's real store, and no test reaches a network.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider/credstore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

const (
	landTestPhaseID = 207
	landTestBranch  = "swarm/phase-207"
	landTestPRURL   = "https://github.com/acme/widgets/pull/77"
	// A token shape credstore.Redact masks; planted in tool stderr so every 422
	// test proves the body never carries it.
	landTestToken = "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

const landTestDoc = `# Phase 2 — Line-item CRUD

## Goal
Add, edit and remove line items on an order.

## Acceptance Criteria
- [x] POST creates a line item
- [ ] DELETE removes it

## Completion Report
Shipped the CRUD handlers.
`

// phaseLandingFixture is one plan with one phase whose run left a branch in a
// real repo.
type phaseLandingFixture struct {
	srv     string
	db      *sql.DB
	repo    string // symlink-resolved — what RunRoot hands back
	base    string
	taskID  int64
	phaseID int64
	docPath string
}

// newPhaseLandingFixture seeds project 1 → a temp repo carrying landTestBranch,
// a workspace task "Order line items" with its plan dir, and phase 207 in the
// given run state, pinned to the repo's base commit.
func newPhaseLandingFixture(t *testing.T, runState string) *phaseLandingFixture {
	t.Helper()
	repo, base := reviewRepo(t, landTestBranch)
	srv, db := reviewServer(t, repo)
	prev := phaserunSvc
	phaserunSvc = nil // landingRepoDir must work without an attached service
	t.Cleanup(func() { phaserunSvc = prev })

	planDir := filepath.Join(t.TempDir(), "order-line-items", "plan")
	if err := os.MkdirAll(planDir, 0o755); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(planDir, "phase-2-line-item-crud.md")
	if err := os.WriteFile(docPath, []byte(landTestDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := db.Exec(`INSERT INTO tasks (project_id, title, prompt, status, created_at,
		started_at, source, external_id) VALUES (1, 'Order line items', 'goal', 'running',
		'2026-10-09T00:00:00Z', '2026-10-09T00:00:00Z', 'workspace', '2026-10-09-order-line-items')`)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO task_artifacts (task_id, kind, path, content_hash, parsed_at)
		VALUES (?, 'plan', ?, 'hash', '2026-10-09T00:00:00Z')`, taskID, planDir); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO epic_phases
		(id, workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done,
		 run_state, run_branch, run_start_point, verify_mode, verify_verdict, verify_detail)
		VALUES (?, ?, 2, 'Phase 2 — Line-item CRUD', ?, '[]', 2, 1, ?, ?, ?, 'normal', 'pass', 'all green')`,
		landTestPhaseID, taskID, docPath, runState, landTestBranch, base); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	return &phaseLandingFixture{
		srv: srv.URL, db: db, repo: real, base: base,
		taskID: taskID, phaseID: landTestPhaseID, docPath: docPath,
	}
}

// useFakePhaseLand drives the landing path's provider factory AND its local git
// reads from one scripted fake (restored on cleanup).
func useFakePhaseLand(t *testing.T, f *repoprovider.FakeExec) *repoprovider.FakeExec {
	t.Helper()
	useFakeLand(t, f)
	prev := landExec
	landExec = f
	t.Cleanup(func() { landExec = prev })
	return f
}

// phaseLandOK is the fake for a land that succeeds end to end.
func phaseLandOK() *repoprovider.FakeExec {
	return &repoprovider.FakeExec{Out: map[string]string{
		"git remote": "git@github.com:acme/widgets.git\n",
		"gh pr":      "Creating pull request…\n" + landTestPRURL + "\n",
	}}
}

func (f *phaseLandingFixture) url(phaseID int64, tail string) string {
	return fmt.Sprintf("%s/api/epics/%d/phases/%d/%s", f.srv, f.taskID, phaseID, tail)
}

func (f *phaseLandingFixture) review(t *testing.T) (*http.Response, map[string]any) {
	t.Helper()
	return landingJSON(t, http.MethodGet, f.url(f.phaseID, "review"), "")
}

func (f *phaseLandingFixture) land(t *testing.T, body string) (*http.Response, map[string]any) {
	t.Helper()
	return landingJSON(t, http.MethodPost, f.url(f.phaseID, "land"), body)
}

func landingJSON(t *testing.T, method, url, body string) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode %s %s: %v", method, url, err)
	}
	return resp, out
}

// phaseCol reads one epic_phases column.
func phaseCol(t *testing.T, db *sql.DB, id int64, col string) string {
	t.Helper()
	var v sql.NullString
	if err := db.QueryRow(`SELECT `+col+` FROM epic_phases WHERE id = ?`, id).Scan(&v); err != nil {
		t.Fatalf("read %s: %v", col, err)
	}
	return v.String
}

func landingOf(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	l, ok := body["landing"].(map[string]any)
	if !ok {
		t.Fatalf("body has no landing object: %v", body)
	}
	return l
}

// assert422 checks the {error, code, hint, detail} shape, the code, that the
// hint carries every wanted command, and that the planted token never leaks.
func assert422(t *testing.T, resp *http.Response, body map[string]any, code string, hintWants ...string) {
	t.Helper()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body %v)", resp.StatusCode, body)
	}
	if body["code"] != code {
		t.Errorf("code = %v, want %q", body["code"], code)
	}
	if e, _ := body["error"].(string); e == "" {
		t.Error("422 body has no error message")
	}
	hint, _ := body["hint"].(string)
	for _, w := range hintWants {
		if !strings.Contains(hint, w) {
			t.Errorf("hint %q does not carry %q", hint, w)
		}
	}
	if d, _ := body["detail"].(string); d == "" {
		t.Errorf("422 body has no detail: %v", body)
	}
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), landTestToken) {
		t.Errorf("token leaked into the 422 body: %s", raw)
	}
}

// assertRedactedDetail checks that the tool output planted with landTestToken
// reached `detail` — masked, not dropped.
func assertRedactedDetail(t *testing.T, body map[string]any) {
	t.Helper()
	if d, _ := body["detail"].(string); !strings.Contains(d, "***") {
		t.Errorf("detail %q does not carry the masked tool output", d)
	}
}

// ── review ───────────────────────────────────────────────────────────────────

func TestPhaseReviewReturnsDiffVerdictLandingTerms(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())

	resp, body := f.review(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if body["base"] != f.base || body["branch"] != landTestBranch {
		t.Errorf("base/branch = %v/%v, want %s/%s", body["base"], body["branch"], f.base, landTestBranch)
	}
	if commits, _ := body["commits"].([]any); len(commits) != 2 {
		t.Errorf("commits = %v, want 2", body["commits"])
	}
	if files, _ := body["files"].([]any); len(files) != 2 {
		t.Errorf("files = %v, want 2", body["files"])
	}
	if patch, _ := body["patch"].(string); !strings.Contains(patch, "beta.txt") {
		t.Errorf("patch does not carry the branch's change: %q", patch)
	}
	if body["verifyVerdict"] != "pass" || body["verifyDetail"] != "all green" {
		t.Errorf("verdict = %v/%v, want pass/all green", body["verifyVerdict"], body["verifyDetail"])
	}
	if l := landingOf(t, body); l["state"] != landingReady {
		t.Errorf("landing.state = %v, want ready (derived for a done run)", l["state"])
	}
	terms, _ := body["terms"].(map[string]any)
	if terms["provider"] != "GitHub" || terms["changeShort"] != "PR" {
		t.Errorf("terms = %v, want GitHub/PR", terms)
	}
}

// The review carries the branch the phase doc's header names, so the tab can
// warn when the daemon's run branch differs; land itself still pushes the run
// branch (D5). A doc without the line reads as "".
func TestPhaseReviewCarriesHeaderBranch(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())

	resp, body := f.review(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if hb, ok := body["headerBranch"]; !ok || hb != "" {
		t.Errorf("doc without **Branch:** headerBranch = %v (present %v), want \"\"", hb, ok)
	}

	doc := "# Phase 2 — Line-item CRUD\nStatus: Done\n" +
		"**Repo:** `/abs/widgets` · **Branch:** `feat/x` · **Depends on:** —\n\n" + landTestDoc
	if err := os.WriteFile(f.docPath, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, body = f.review(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if body["headerBranch"] != "feat/x" {
		t.Errorf("headerBranch = %v, want feat/x", body["headerBranch"])
	}
	if body["branch"] != landTestBranch {
		t.Errorf("branch = %v, want the run branch %s", body["branch"], landTestBranch)
	}
}

// A phase doc that is gone does not fail the review: headerBranch is "".
func TestPhaseReviewMissingDocHeaderBranchEmpty(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())
	if err := os.Remove(f.docPath); err != nil {
		t.Fatal(err)
	}

	resp, body := f.review(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if hb, ok := body["headerBranch"]; !ok || hb != "" {
		t.Errorf("missing doc: headerBranch = %v (present %v), want \"\"", hb, ok)
	}
}

func TestPhaseReviewUnknownPhaseIs404(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())

	resp, _ := landingJSON(t, http.MethodGet, f.url(9999, "review"), "")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown phase: status = %d, want 404", resp.StatusCode)
	}
	// The right phase addressed through the wrong epic is the same 404.
	wrong := fmt.Sprintf("%s/api/epics/%d/phases/%d/review", f.srv, f.taskID+1, f.phaseID)
	if resp, _ := landingJSON(t, http.MethodGet, wrong, ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("mismatched epic: status = %d, want 404", resp.StatusCode)
	}
}

func TestPhaseReviewWithoutRunBranchIs409(t *testing.T) {
	f := newPhaseLandingFixture(t, "idle")
	if _, err := f.db.Exec(`UPDATE epic_phases SET run_branch = NULL WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	resp, body := f.review(t)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}
	if body["code"] != codeNoRunBranch {
		t.Errorf("code = %v, want %q", body["code"], codeNoRunBranch)
	}
}

// ── land: success ────────────────────────────────────────────────────────────

func TestLandPhasePushMarksPushed(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	// landedAt is the MERGE time (SC-13): a push leaves it null.
	if l := landingOf(t, body); l["state"] != landingPushed || l["landedAt"] != nil {
		t.Errorf("landing = %v, want pushed with landedAt null", l)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingPushed {
		t.Errorf("landing_state = %q, want pushed", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landed_at"); got != "" {
		t.Errorf("landed_at = %q after a push, want NULL (only a merge stamps it)", got)
	}
	if !fake.Ran("git push -u origin " + landTestBranch) {
		t.Errorf("branch was not pushed; calls = %v", fake.Calls)
	}
	if fake.Ran("gh pr create") {
		t.Errorf("action push must not open a change request; calls = %v", fake.Calls)
	}
	// Every tool call runs in the phase's resolved repo root.
	for i, d := range fake.Dirs {
		if d != f.repo && d != "" {
			t.Errorf("call %q ran in %q, want %q", fake.Calls[i], d, f.repo)
		}
	}
}

func TestLandPhasePROpensDraftChangeRequest(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"pr","draft":true}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	l := landingOf(t, body)
	if l["state"] != landingPROpen || l["prUrl"] != landTestPRURL || l["prNumber"] != float64(77) ||
		l["prProvider"] != "github" {
		t.Errorf("landing = %v, want pr_open %s #77 github", l, landTestPRURL)
	}
	if got := phaseCol(t, f.db, f.phaseID, "pr_url"); got != landTestPRURL {
		t.Errorf("pr_url = %q", got)
	}
	if l["landedAt"] != nil || phaseCol(t, f.db, f.phaseID, "landed_at") != "" {
		t.Errorf("landedAt = %v after opening a PR, want null (only a merge stamps it)", l["landedAt"])
	}
	if !fake.Ran("git push -u origin " + landTestBranch) {
		t.Errorf("branch not pushed before the PR; calls = %v", fake.Calls)
	}
	if !fake.Ran("gh pr create --head "+landTestBranch) || !fake.Ran("--draft") {
		t.Errorf("draft PR not requested; calls = %v", fake.Calls)
	}
	// Title de-duplicates the doc's own "Phase 2 — " lead; body carries the trailer.
	if !fake.Ran("--title Order line items: Phase 2 — Line-item CRUD --body") {
		t.Errorf("title not rendered by phasePRTitle; calls = %v", fake.Calls)
	}
	if !fake.Ran(fmt.Sprintf("Swarm-Phase: %d/%d", f.taskID, f.phaseID)) || !fake.Ran("- [x] POST creates a line item") {
		t.Errorf("body not rendered by phasePRBody; calls = %v", fake.Calls)
	}
}

// A land whose `gh pr create` is refused because the branch already has an open
// PR (a second land, or one opened by hand) adopts that PR: 200 pr_open with its
// URL and number, never "the change request was not opened".
func TestLandPhasePRAdoptsExistingChangeRequest(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := phaseLandOK()
	fake.Fn = func(_ string, _ []string, name string, args []string) (string, string, error, bool) {
		if name != "gh" || len(args) < 2 || args[0] != "pr" {
			return "", "", nil, false
		}
		switch args[1] {
		case "create":
			return "", `a pull request for branch "` + landTestBranch + `" into branch "main" already exists:` + "\n" +
				landTestPRURL + "\n", errors.New("exit status 1"), true
		case "list":
			return `[{"number":77,"url":"` + landTestPRURL + `","state":"OPEN","mergedAt":null}]`, "", nil, true
		}
		return "", "", nil, false
	}
	useFakePhaseLand(t, fake)

	resp, body := f.land(t, `{"action":"pr"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	l := landingOf(t, body)
	if l["state"] != landingPROpen || l["prUrl"] != landTestPRURL || l["prNumber"] != float64(77) {
		t.Errorf("landing = %v, want pr_open %s #77", l, landTestPRURL)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_error"); got != "" {
		t.Errorf("landing_error = %q, want empty after adopting the PR", got)
	}
	if !fake.Ran("gh pr list --head " + landTestBranch) {
		t.Errorf("existing PR not looked up; calls = %v", fake.Calls)
	}
}

func TestLandPhaseReadyIsDerivedNotStored(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	resp, err := http.Get(f.srv + "/api/epics?projectId=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var epics []epicDTO
	if err := json.NewDecoder(resp.Body).Decode(&epics); err != nil {
		t.Fatal(err)
	}
	if len(epics) != 1 || len(epics[0].Phases) != 1 {
		t.Fatalf("epics = %+v", epics)
	}
	if got := epics[0].Phases[0].Landing.State; got != landingReady {
		t.Errorf("landing.state = %q, want ready for a done run with nothing landed", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("stored landing_state = %q, want none (ready is never written)", got)
	}
	// An idle phase is plain none.
	if _, err := f.db.Exec(`UPDATE epic_phases SET run_state = 'idle' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	ph, _, _, err := (&Handler{DB: f.db}).epicPhases(f.taskID, "")
	if err != nil {
		t.Fatal(err)
	}
	if ph[0].Landing.State != landingNone {
		t.Errorf("idle phase landing.state = %q, want none", ph[0].Landing.State)
	}
}

// ── land: refusals (409 / 400) ───────────────────────────────────────────────

func TestLandPhaseUnknownActionIs400(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, phaseLandOK())
	for _, b := range []string{`{"action":"return"}`, `{}`, ``} {
		if resp, _ := f.land(t, b); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("body %q: status = %d, want 400", b, resp.StatusCode)
		}
	}
	if len(fake.Calls) != 0 {
		t.Errorf("a refused request ran tools: %v", fake.Calls)
	}
}

func TestLandPhaseRefusesRunningPhase(t *testing.T) {
	f := newPhaseLandingFixture(t, "running")
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codePhaseRunning {
		t.Fatalf("status/code = %d/%v, want 409 %s", resp.StatusCode, body["code"], codePhaseRunning)
	}
	if len(fake.Calls) != 0 {
		t.Errorf("a running phase ran tools: %v", fake.Calls)
	}
}

func TestLandPhasePushToBaseRefused(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	if _, err := f.db.Exec(`UPDATE epic_phases SET run_branch = 'main' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	fake := phaseLandOK()
	fake.Out["git symbolic-ref"] = "origin/main\n"
	useFakePhaseLand(t, fake)

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codePushToBaseRefused {
		t.Fatalf("status/code = %d/%v, want 409 %s (body %v)", resp.StatusCode, body["code"], codePushToBaseRefused, body)
	}
	if fake.Ran("git push") {
		t.Errorf("pushed onto the base branch; calls = %v", fake.Calls)
	}
}

// With no vcs.baseBranch and no origin/HEAD the base falls back to the run's start
// point — a SHA no branch name equals. The checked-out branch must still count as
// the base, or the refusal is bypassed exactly where the base is least known.
func TestLandPhasePushToCheckedOutBranchRefusedOnStartPointFallback(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	if _, err := f.db.Exec(`UPDATE epic_phases SET run_branch = 'trunk' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	fake := phaseLandOK()
	fake.Out["git rev-parse"] = "trunk\n" // checked out; no origin/HEAD scripted
	useFakePhaseLand(t, fake)

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codePushToBaseRefused {
		t.Fatalf("status/code = %d/%v, want 409 %s (body %v)", resp.StatusCode, body["code"], codePushToBaseRefused, body)
	}
	if body["base"] != f.base {
		t.Errorf("base = %v, want the start point %s", body["base"], f.base)
	}
	if fake.Ran("git push") {
		t.Errorf("pushed onto the checked-out branch; calls = %v", fake.Calls)
	}
}

func TestLandPhaseAllowPushToBaseLocalOverride(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	if _, err := f.db.Exec(`UPDATE epic_phases SET run_branch = 'main' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	// project.json asks for the refusal explicitly; the machine-local file wins.
	writeClaudeFile(t, f.repo, "project.json", `{"vcs":{"allowPushToBase":false}}`)
	writeClaudeFile(t, f.repo, "settings.local.json", `{"swarmery":{"vcs":{"allowPushToBase":true}}}`)
	fake := phaseLandOK()
	fake.Out["git symbolic-ref"] = "origin/main\n"
	useFakePhaseLand(t, fake)

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if !fake.Ran("git push -u origin main") {
		t.Errorf("push not attempted; calls = %v", fake.Calls)
	}
}

func TestLandPhaseForkRemoteUnsupported(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	writeClaudeFile(t, f.repo, "project.json", `{"vcs":{"forkRemote":"fork"}}`)
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"pr"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeForkUnsupported {
		t.Fatalf("status/code = %d/%v, want 409 %s", resp.StatusCode, body["code"], codeForkUnsupported)
	}
	if len(fake.Calls) != 0 {
		t.Errorf("fork refusal must come before any tool call; calls = %v", fake.Calls)
	}
}

func writeClaudeFile(t *testing.T, repo, name, content string) {
	t.Helper()
	dir := filepath.Join(repo, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ── land: machine problems (422) ─────────────────────────────────────────────

func TestLandPhaseWithoutRemoteIs422(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, &repoprovider.FakeExec{Errs: map[string]string{
		"git remote": "error: No such remote 'origin' " + landTestToken + "\n",
	}})

	resp, body := f.land(t, `{"action":"push"}`)
	assert422(t, resp, body, codeNoRemote, "git -C "+f.repo+" remote add origin <url>", "push -u origin "+landTestBranch)
	assertRedactedDetail(t, body)
	if fake.Ran("git push") {
		t.Error("pushed despite having no origin")
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want none (unchanged)", got)
	}
}

func TestLandPhaseNotAuthenticatedIs422AndStampsError(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, &repoprovider.FakeExec{
		Out: map[string]string{"git remote": "https://github.com/acme/widgets.git\n"},
		Errs: map[string]string{"git push": "remote: Invalid username or token " + landTestToken + "\n" +
			"fatal: Authentication failed for 'https://github.com/acme/widgets.git/'\n"},
	})

	resp, body := f.land(t, `{"action":"push"}`)
	assert422(t, resp, body, codeNotAuthenticated, "gh auth login --hostname github.com")
	assertRedactedDetail(t, body)
	stamped := phaseCol(t, f.db, f.phaseID, "landing_error")
	if !strings.HasPrefix(stamped, codeNotAuthenticated) {
		t.Errorf("landing_error = %q, want it stamped with %s", stamped, codeNotAuthenticated)
	}
	if strings.Contains(stamped, landTestToken) {
		t.Errorf("landing_error carries the raw token: %q", stamped)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want none", got)
	}
}

func TestLandPhaseNoPushAccessIs422(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, &repoprovider.FakeExec{
		Out: map[string]string{"git remote": "https://github.com/acme/widgets.git\n"},
		Errs: map[string]string{"git push": "remote: Permission to acme/widgets.git denied to bot " + landTestToken + ".\n" +
			"fatal: unable to access 'https://github.com/acme/widgets.git/': The requested URL returned error: 403\n"},
	})

	resp, body := f.land(t, `{"action":"push"}`)
	assert422(t, resp, body, codeNoPushAccess, "github.com/acme/widgets", "push -u origin "+landTestBranch)
	assertRedactedDetail(t, body)
}

func TestLandPhaseBinaryMissingIs422(t *testing.T) {
	t.Run("gh missing after the push", func(t *testing.T) {
		f := newPhaseLandingFixture(t, "done")
		fake := useFakePhaseLand(t, &repoprovider.FakeExec{
			Out:     map[string]string{"git remote": "git@github.com:acme/widgets.git\n"},
			Missing: map[string]bool{"gh": true},
		})
		resp, body := f.land(t, `{"action":"pr"}`)
		assert422(t, resp, body, codeBinaryMissing, "gh pr create --head "+landTestBranch, "is pushed", "cli.github.com")
		if !fake.Ran("git push") {
			t.Error("expected the push to have run before the gh check")
		}
		// The push landed, so the state says so even though the PR did not.
		if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingPushed {
			t.Errorf("landing_state = %q, want pushed", got)
		}
	})
	t.Run("git missing", func(t *testing.T) {
		f := newPhaseLandingFixture(t, "done")
		useFakePhaseLand(t, &repoprovider.FakeExec{Missing: map[string]bool{"git": true}})
		resp, body := f.land(t, `{"action":"push"}`)
		assert422(t, resp, body, codeBinaryMissing, "Install git")
	})
}

func TestLandPhaseRemoteDivergedIs422WithoutRetry(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, &repoprovider.FakeExec{
		Out: map[string]string{"git remote": "git@github.com:acme/widgets.git\n"},
		Errs: map[string]string{"git push": "To github.com:acme/widgets.git\n" +
			" ! [rejected]        " + landTestBranch + " -> " + landTestBranch + " (non-fast-forward)\n" +
			"error: failed to push some refs " + landTestToken + "\n"},
	})

	resp, body := f.land(t, `{"action":"pr"}`)
	assert422(t, resp, body, codeRemoteDiverged, "git fetch origin && git rebase origin/"+landTestBranch)
	assertRedactedDetail(t, body)
	pushes := 0
	for _, c := range fake.Calls {
		if strings.HasPrefix(c, "git push") {
			pushes++
		}
		if strings.Contains(c, "--force") || strings.Contains(c, " -f ") || strings.Contains(c, "+"+landTestBranch) {
			t.Errorf("forced push attempted: %q", c)
		}
	}
	if pushes != 1 {
		t.Errorf("push attempts = %d, want exactly 1 (no retry); calls = %v", pushes, fake.Calls)
	}
	if fake.Ran("gh pr create") {
		t.Error("opened a PR for a branch that was never pushed")
	}
}

// glabMRCreate scripts `glab mr create` (FakeExec keys it with `glab mr view`
// as "glab mr", so it is told apart through Fn) to print out on stdout.
func glabMRCreate(out string) func(string, []string, string, []string) (string, string, error, bool) {
	return func(_ string, _ []string, name string, args []string) (string, string, error, bool) {
		if name == "glab" && len(args) > 1 && args[0] == "mr" && args[1] == "create" {
			return out, "", nil, true
		}
		return "", "", nil, false
	}
}

// TestLandPhaseGitLabOpensMR: a gitlab.com origin lands as a Merge Request
// through glab — pushed first, the MR iid recorded as the phase's number, the
// provider stamped gitlab, and the response worded in GitLab's terms.
func TestLandPhaseGitLabOpensMR(t *testing.T) {
	const mrURL = "https://gitlab.com/acme/widgets/-/merge_requests/314"
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, &repoprovider.FakeExec{
		Out: map[string]string{"git remote": "git@gitlab.com:acme/widgets.git\n"},
		Fn:  glabMRCreate("Creating merge request for " + landTestBranch + "\n" + mrURL + "\n"),
	})

	resp, body := f.land(t, `{"action":"pr","draft":true}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	l := landingOf(t, body)
	if l["state"] != landingPROpen || l["prUrl"] != mrURL || l["prNumber"] != float64(314) ||
		l["prProvider"] != "gitlab" {
		t.Errorf("landing = %v, want pr_open %s !314 gitlab", l, mrURL)
	}
	terms, _ := body["terms"].(map[string]any)
	if terms["change"] != "Merge Request" || terms["changeShort"] != "MR" || terms["provider"] != "GitLab" {
		t.Errorf("terms = %v, want GitLab/Merge Request/MR", terms)
	}
	if got := phaseCol(t, f.db, f.phaseID, "pr_provider"); got != "gitlab" {
		t.Errorf("pr_provider = %q, want gitlab", got)
	}
	if !fake.Ran("git push -u origin " + landTestBranch) {
		t.Errorf("branch not pushed before the MR; calls = %v", fake.Calls)
	}
	if !fake.Ran("glab mr create --source-branch "+landTestBranch) || !fake.Ran("--draft") {
		t.Errorf("draft MR not requested; calls = %v", fake.Calls)
	}
	if fake.Ran("gh ") || fake.Ran("--squash") || fake.Ran("--remove-source-branch") || fake.Ran("--force") {
		t.Errorf("a GitLab land ran gh or passed a forbidden flag; calls = %v", fake.Calls)
	}
}

// The review of a phase on a GitLab origin is worded in GitLab's terms.
func TestPhaseReviewGitLabTerms(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, &repoprovider.FakeExec{
		Out: map[string]string{"git remote": "git@gitlab.com:acme/widgets.git\n"},
	})
	resp, body := f.review(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	terms, _ := body["terms"].(map[string]any)
	if terms["provider"] != "GitLab" || terms["change"] != "Merge Request" || terms["changeShort"] != "MR" {
		t.Errorf("terms = %v, want GitLab/Merge Request/MR", terms)
	}
	if fake.Ran("glab ") || fake.Ran("git push") {
		t.Errorf("the review ran a network call; calls = %v", fake.Calls)
	}
}

// TestLandPhaseGitLabRedactsTokenInDetail: a GitLab push whose stderr echoes a
// personal access token answers 422 with the tool output masked — the
// glpat- token never reaches the body.
func TestLandPhaseGitLabRedactsTokenInDetail(t *testing.T) {
	const token = "glpat-ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, &repoprovider.FakeExec{
		Out: map[string]string{"git remote": "https://gitlab.com/acme/widgets.git\n"},
		Errs: map[string]string{
			"git push": "fatal: unable to access 'https://oauth2:" + token + "@gitlab.com/acme/widgets.git/': " +
				"the requested URL returned error: 500 token=" + token + "\n",
		},
	})

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body %v)", resp.StatusCode, body)
	}
	assertRedactedDetail(t, body)
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), token) || strings.Contains(string(raw), token[6:26]) {
		t.Errorf("the GitLab token reached the 422 body: %s", raw)
	}
}

// failingProbe fails the test if the provider factory ever reaches for the
// network GitLab probe.
type failingProbe struct{ t *testing.T }

func (p failingProbe) IsGitLab(_ context.Context, host string) bool {
	p.t.Errorf("GitLab probe called for %q — the project's vcs.provider should have decided", host)
	return false
}

// A multi-repo plan's phase runs in a sub-repo (RunRoot ≠ project path) whose own
// .claude/ does not declare the provider; the PROJECT's .claude/project.json does.
// Land must classify the self-hosted origin from the project's config — never from
// the run repo's — so it lands as GitHub without a network probe.
func TestLandPhaseMultiRepoUsesProjectVcsConfig(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	project := t.TempDir()
	writeClaudeFile(t, project, "project.json", `{"vcs":{"provider":"github"}}`)
	if _, err := f.db.Exec(`UPDATE projects SET path = ? WHERE id = 1`, project); err != nil {
		t.Fatal(err)
	}
	prev := phaserunSvc
	phaserunSvc = &phaserun.Service{DB: f.db, RepoRoot: func(projectPath string, _ ...string) (string, error) {
		if projectPath != project {
			t.Errorf("RepoRoot projectPath = %q, want %q", projectPath, project)
		}
		return f.repo, nil
	}}
	t.Cleanup(func() { phaserunSvc = prev })

	const prURL = "https://git.corp.example/acme/widgets/pull/9"
	fake := &repoprovider.FakeExec{Out: map[string]string{
		"git remote": "https://git.corp.example/acme/widgets.git\n",
		"gh pr":      "Creating pull request…\n" + prURL + "\n",
	}}
	useFakePhaseLand(t, fake)
	landProvider = newLandProvider(fake, failingProbe{t}, credstore.Env)

	resp, body := f.land(t, `{"action":"pr"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if l := landingOf(t, body); l["state"] != landingPROpen || l["prProvider"] != "github" || l["prUrl"] != prURL {
		t.Errorf("landing = %v, want pr_open github %s", l, prURL)
	}
	if !fake.Ran("gh pr create --head " + landTestBranch) {
		t.Errorf("GitHub change request not opened; calls = %v", fake.Calls)
	}
	for i, d := range fake.Dirs {
		if d != f.repo && d != "" {
			t.Errorf("call %q ran in %q, want the run repo %q", fake.Calls[i], d, f.repo)
		}
	}

	// The review reads the same project config: GitHub vocabulary, no probe.
	resp, body = f.review(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("review status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if terms, _ := body["terms"].(map[string]any); terms["provider"] != "GitHub" {
		t.Errorf("review terms = %v, want GitHub", terms)
	}
}

func TestPhaseDisplayNameStripsPhaseLead(t *testing.T) {
	for in, want := range map[string]string{
		"Phase 2 — Line-item CRUD": "Line-item CRUD",
		"phase 10: Totals":         "Totals",
		"Line-item CRUD":           "Line-item CRUD",
		"Phase 3 — ":               "Phase 3 —",
	} {
		if got := phaseDisplayName(in); got != want {
			t.Errorf("phaseDisplayName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlanRelPath(t *testing.T) {
	cases := []struct {
		t    landingTarget
		want string
	}{
		{landingTarget{WorkspaceRoot: "/ws/p", DocPath: "/ws/p/workspace/working/2026/10/09/x/plan/phase-1.md"},
			"working/2026/10/09/x/plan/phase-1.md"},
		{landingTarget{PlanDir: "/tmp/x/plan", DocPath: "/tmp/x/plan/phase-1.md"}, "x/plan/phase-1.md"},
		{landingTarget{DocPath: "/a/b/phase-1.md"}, "phase-1.md"},
	}
	for _, c := range cases {
		if got := planRelPath(c.t); got != c.want {
			t.Errorf("planRelPath(%+v) = %q, want %q", c.t, got, c.want)
		}
	}
}

// ── land: return to agent ────────────────────────────────────────────────────

const landTestFeedback = "DELETE ignores soft-deleted rows — filter them before the 404."

// attachReturnRun wires a stub-backed phase-run service whose runs stay in flight
// until cleanup, so a test can observe the `returned` stamp before the run's end
// resets it. Cleanup releases the run and waits for its slot, so nothing outlives
// the fixture's DB and temp dirs.
func attachReturnRun(t *testing.T, f *phaseLandingFixture) (*phaseStubRunner, *phaserun.Service) {
	t.Helper()
	r := &phaseStubRunner{block: make(chan struct{})}
	svc := attachPhaseRun(t, f.db, r, false)
	t.Cleanup(func() {
		close(r.block)
		deadline := time.Now().Add(5 * time.Second)
		for svc.Slots.IsActive(runcore.SlotKey(phaserun.Engine, f.phaseID)) && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
	})
	return r, svc
}

// waitSpecs waits until the stub runner has been handed n specs.
func waitSpecs(t *testing.T, r *phaseStubRunner, n int) []phaserun.RunSpec {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		got := append([]phaserun.RunSpec(nil), r.specs...)
		r.mu.Unlock()
		if len(got) >= n {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("runner never received %d spec(s)", n)
	return nil
}

func specCount(r *phaseStubRunner) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.specs)
}

func readDoc(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestLandPhaseReturnAppendsFeedbackAndRestarts: the note lands in the phase doc
// above its report, the phase is stamped returned (clearing a stale landing
// error), and its run restarts with Returned:true — no code-host tool is touched.
func TestLandPhaseReturnAppendsFeedbackAndRestarts(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, phaseLandOK())
	r, _ := attachReturnRun(t, f)
	if _, err := f.db.Exec(`UPDATE epic_phases SET landing_error = 'not-authenticated: stale' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}

	resp, body := f.land(t, `{"action":"return","feedback":"  `+landTestFeedback+`  "}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (body %v)", resp.StatusCode, body)
	}
	if body["status"] != "running" || body["action"] != landActionReturn || body["sessionUuid"] != "phase-uuid-1" {
		t.Errorf("body = %v, want status running, action return, the run's session", body)
	}
	if l := landingOf(t, body); l["state"] != landingReturned || l["error"] != nil {
		t.Errorf("landing = %v, want returned with no error", l)
	}

	specs := waitSpecs(t, r, 1)
	if !specs[0].Returned {
		t.Error("the run was started without Returned:true")
	}
	if n := strings.Count(specs[0].Prompt, phaserun.ReturnedNote); n != 1 {
		t.Errorf("the run's prompt carries the returned sentence %d times, want 1", n)
	}

	doc := readDoc(t, f.docPath)
	fb := strings.Index(doc, "## Operator feedback (")
	note := strings.Index(doc, landTestFeedback+"\n")
	report := strings.Index(doc, "## Completion Report")
	if fb < 0 || note < fb || report < note {
		t.Errorf("doc does not carry the feedback section above the report:\n%s", doc)
	}
	// The run's prompt inlines the doc it read — the one carrying the note.
	if !strings.Contains(specs[0].Prompt, landTestFeedback) {
		t.Error("the restarted run's prompt does not carry the feedback")
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingReturned {
		t.Errorf("landing_state = %q, want returned", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_error"); got != "" {
		t.Errorf("landing_error = %q, want cleared", got)
	}
	if len(fake.Calls) != 0 {
		t.Errorf("a return ran code-host tools: %v", fake.Calls)
	}
}

// TestLandPhaseReturnRequiresFeedback: no note (absent, blank, or over the cap) is
// a 400 that writes nothing and starts nothing.
func TestLandPhaseReturnRequiresFeedback(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	r, _ := attachReturnRun(t, f)

	big := strings.Repeat("x", 20<<10+1)
	for _, b := range []string{
		`{"action":"return"}`,
		`{"action":"return","feedback":"  \n\t "}`,
		`{"action":"return","feedback":"` + big + `"}`,
	} {
		resp, body := f.land(t, b)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("body %.60q: status = %d, want 400 (%v)", b, resp.StatusCode, body)
		}
	}
	if got := readDoc(t, f.docPath); got != landTestDoc {
		t.Errorf("a refused return changed the doc:\n%s", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want none", got)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("a refused return started %d run(s)", n)
	}
}

// TestLandPhaseReturnWhileRunning409: a running phase cannot be returned.
func TestLandPhaseReturnWhileRunning409(t *testing.T) {
	f := newPhaseLandingFixture(t, "running")
	r, _ := attachReturnRun(t, f)

	resp, body := f.land(t, `{"action":"return","feedback":"`+landTestFeedback+`"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codePhaseRunning {
		t.Fatalf("status/code = %d/%v, want 409 %s", resp.StatusCode, body["code"], codePhaseRunning)
	}
	if got := readDoc(t, f.docPath); got != landTestDoc {
		t.Errorf("a refused return changed the doc:\n%s", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want none", got)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("a refused return started %d run(s)", n)
	}
}

// TestLandPhaseReturnStartRefusedKeepsFeedback: the run cannot start (the run
// budget is full). The refusal is runPhase's body plus the landing — still
// returned — and the operator's note stays in the doc.
func TestLandPhaseReturnStartRefusedKeepsFeedback(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	r, svc := attachReturnRun(t, f)
	svc.Slots = runcore.NewSlots(1)
	if _, err := svc.Slots.TryAcquire(runcore.SlotKey("planrun", 77), "u-plan", nil); err != nil {
		t.Fatal(err)
	}

	resp, body := f.land(t, `{"action":"return","feedback":"`+landTestFeedback+`"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeNoRunSlot {
		t.Fatalf("status/code = %d/%v, want 409 %s (body %v)", resp.StatusCode, body["code"], codeNoRunSlot, body)
	}
	if holders, _ := body["holders"].([]any); len(holders) != 1 {
		t.Errorf("holders = %v, want the plan run named", body["holders"])
	}
	if l := landingOf(t, body); l["state"] != landingReturned {
		t.Errorf("landing = %v, want returned", l)
	}
	if !strings.Contains(readDoc(t, f.docPath), landTestFeedback) {
		t.Error("the operator's note was dropped when the run could not start")
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingReturned {
		t.Errorf("landing_state = %q, want returned", got)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("a refused start spawned %d run(s)", n)
	}

	// The budget frees up; the operator presses the plain Run button. That start is
	// the returned run the feedback asked for.
	svc.Slots.Release(runcore.SlotKey("planrun", 77))
	resp, body = landingJSON(t, http.MethodPost, f.url(f.phaseID, "run"), "")
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("plain run of a returned phase: status = %d, want 202 (body %v)", resp.StatusCode, body)
	}
	specs := waitSpecs(t, r, 1)
	if !specs[0].Returned {
		t.Error("the plain run of a returned phase was started without Returned")
	}
	if n := strings.Count(specs[0].Prompt, phaserun.ReturnedNote); n != 1 {
		t.Errorf("its prompt carries the returned sentence %d times, want 1", n)
	}
}

// TestLandPhaseReturnStartRefUnresolvedIs409: the return path answers a refused
// start with the SAME mapping runPhase uses (writePhaseStartRefusal) — here the
// start-ref-unresolved arm the return path's own copy once lacked (it answered
// 500) — plus the phase's landing, still returned.
func TestLandPhaseReturnStartRefUnresolvedIs409(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	attachPhaseRunWt(t, f.db, &phaseStubRunner{}, true,
		&phaseWtStub{reclaimErr: fmt.Errorf("%w: deadbeef", worktree.ErrStartRefUnresolved)})

	resp, body := f.land(t, `{"action":"return","feedback":"`+landTestFeedback+`"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeStartRefUnresolved {
		t.Fatalf("status/code = %d/%v, want 409 %s (body %v)", resp.StatusCode, body["code"], codeStartRefUnresolved, body)
	}
	if l := landingOf(t, body); l["state"] != landingReturned {
		t.Errorf("landing = %v, want returned", l)
	}
}

// TestLandPhaseReturnWhileSlotHeld409: run_state already says done, but the
// service still holds the phase's slot (the run's teardown — doc return,
// verification, worktree removal — is not over). A return now would race that
// teardown's doc copy-back, so it is refused 409 phase-running before anything is
// written.
func TestLandPhaseReturnWhileSlotHeld409(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	r, svc := attachReturnRun(t, f)
	key := runcore.SlotKey(phaserun.Engine, f.phaseID)
	if _, err := svc.Slots.TryAcquire(key, "u-tearing-down", nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Slots.Release(key) })

	resp, body := f.land(t, `{"action":"return","feedback":"`+landTestFeedback+`"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codePhaseRunning {
		t.Fatalf("status/code = %d/%v, want 409 %s (body %v)", resp.StatusCode, body["code"], codePhaseRunning, body)
	}
	if got := readDoc(t, f.docPath); got != landTestDoc {
		t.Errorf("a refused return changed the doc:\n%s", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want none", got)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("a refused return started %d run(s)", n)
	}
}

// TestLandPhaseReturnWithoutPhaseRuns503: no phase-run service ⇒ 503 before the
// doc or the row is touched.
func TestLandPhaseReturnWithoutPhaseRuns503(t *testing.T) {
	f := newPhaseLandingFixture(t, "done") // leaves phaserunSvc nil

	resp, _ := f.land(t, `{"action":"return","feedback":"`+landTestFeedback+`"}`)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
	if got := readDoc(t, f.docPath); got != landTestDoc {
		t.Errorf("an unattached return changed the doc:\n%s", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want none", got)
	}
}

// waitSlotFree waits until the phase-run service has released the phase's slot —
// the run's teardown is over.
func waitSlotFree(t *testing.T, svc *phaserun.Service, phaseID int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for svc.Slots.IsActive(runcore.SlotKey(phaserun.Engine, phaseID)) {
		if time.Now().After(deadline) {
			t.Fatal("the phase's run slot was never released")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestLandPhaseReturnPROpenRestoredAfterRun: returning a phase whose change
// request is open keeps the PR on the DTO while the phase is returned, and once
// the returned run ends the phase is pr_open again with pr_url intact — so the
// next `land pr` does not try to open a second change request.
func TestLandPhaseReturnPROpenRestoredAfterRun(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())
	if _, err := f.db.Exec(`UPDATE epic_phases SET landing_state = 'pr_open', pr_url = ?, pr_number = 77,
		pr_provider = 'github' WHERE id = ?`, landTestPRURL, f.phaseID); err != nil {
		t.Fatal(err)
	}
	r := &phaseStubRunner{block: make(chan struct{})}
	svc := attachPhaseRun(t, f.db, r, false)
	released := false
	t.Cleanup(func() {
		if !released {
			close(r.block)
		}
		waitSlotFree(t, svc, f.phaseID)
	})

	resp, body := f.land(t, `{"action":"return","feedback":"`+landTestFeedback+`"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (body %v)", resp.StatusCode, body)
	}
	l := landingOf(t, body)
	if l["state"] != landingReturned || l["prUrl"] != landTestPRURL || l["prNumber"] != float64(77) {
		t.Errorf("landing while returned = %v, want returned with prUrl/prNumber kept", l)
	}

	waitSpecs(t, r, 1)
	close(r.block)
	released = true
	waitSlotFree(t, svc, f.phaseID)
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingPROpen {
		t.Errorf("landing_state after the returned run = %q, want pr_open", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "pr_url"); got != landTestPRURL {
		t.Errorf("pr_url = %q, want %q kept", got, landTestPRURL)
	}
}

// TestLandPhaseReturnMergedIs409: a merged phase cannot be returned — its work is
// already in the base branch. 409 phase-merged; the doc, the row and the run are
// untouched.
func TestLandPhaseReturnMergedIs409(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	r, _ := attachReturnRun(t, f)
	if _, err := f.db.Exec(`UPDATE epic_phases SET landing_state = 'merged', pr_url = ? WHERE id = ?`,
		landTestPRURL, f.phaseID); err != nil {
		t.Fatal(err)
	}

	resp, body := f.land(t, `{"action":"return","feedback":"`+landTestFeedback+`"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codePhaseMerged {
		t.Fatalf("status/code = %d/%v, want 409 %s (body %v)", resp.StatusCode, body["code"], codePhaseMerged, body)
	}
	if got := readDoc(t, f.docPath); got != landTestDoc {
		t.Errorf("a refused return changed the doc:\n%s", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingMerged {
		t.Errorf("landing_state = %q, want merged kept", got)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("a refused return started %d run(s)", n)
	}
}

// TestLandPhasePushFromReturnedKeepsOpenPR: a phase returned with its change
// request open and then pushed (its returned run never started) is pr_open after
// the push — the push updated that change request — not `pushed`.
func TestLandPhasePushFromReturnedKeepsOpenPR(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())
	if _, err := f.db.Exec(`UPDATE epic_phases SET landing_state = 'returned', pr_url = ?, pr_number = 77
		WHERE id = ?`, landTestPRURL, f.phaseID); err != nil {
		t.Fatal(err)
	}
	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingPROpen {
		t.Errorf("landing_state = %q, want pr_open", got)
	}
}

// TestLandPhaseReturnCIFailureWritesStandardText (SC-12): the return-ci action
// sends {action:"return", reason:"ci-failure"} with no note. The daemon writes
// the standard red-CI feedback naming the phase's PR and restarts the run; the
// same PR stays recorded for the next push to update.
func TestLandPhaseReturnCIFailureWritesStandardText(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, phaseLandOK())
	if _, err := f.db.Exec(`UPDATE epic_phases SET landing_state = 'pr_open', pr_url = ?, pr_number = 77,
		pr_provider = 'github', pr_status = '{"state":"open","ci":"failure"}' WHERE id = ?`, landTestPRURL, f.phaseID); err != nil {
		t.Fatal(err)
	}
	r, _ := attachReturnRun(t, f)

	resp, body := f.land(t, `{"action":"return","reason":"ci-failure"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (body %v)", resp.StatusCode, body)
	}
	want := "PR " + landTestPRURL + " має червоний CI. Відтвори впалі перевірки командами з Verify цього документа, " +
		"виправ на цій гілці; PR лишається відкритим."
	doc := readDoc(t, f.docPath)
	if !strings.Contains(doc, "## Operator feedback (") || !strings.Contains(doc, want) {
		t.Errorf("doc does not carry the standard red-CI feedback:\n%s", doc)
	}
	specs := waitSpecs(t, r, 1)
	if !specs[0].Returned || !strings.Contains(specs[0].Prompt, want) {
		t.Errorf("the returned run did not get the red-CI note (returned=%v)", specs[0].Returned)
	}
	if l := landingOf(t, body); l["state"] != landingReturned || l["prUrl"] != landTestPRURL {
		t.Errorf("landing = %v, want returned with the PR kept", l)
	}
	if len(fake.Calls) != 0 {
		t.Errorf("a return ran code-host tools: %v", fake.Calls)
	}
}

// TestLandPhaseReturnReasonValidated: a reason other than ci-failure, or one on
// a push, is a 400 that writes nothing and starts nothing; ci-failure with the
// operator's own note keeps that note.
func TestLandPhaseReturnReasonValidated(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())
	r, _ := attachReturnRun(t, f)
	for _, b := range []string{
		`{"action":"return","reason":"flaky"}`,
		`{"action":"push","reason":"ci-failure"}`,
	} {
		resp, body := f.land(t, b)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400 (body %v)", b, resp.StatusCode, body)
		}
	}
	if got := readDoc(t, f.docPath); got != landTestDoc {
		t.Errorf("a refused return changed the doc:\n%s", got)
	}
	if n := specCount(r); n != 0 {
		t.Errorf("a refused return started %d run(s)", n)
	}

	resp, body := f.land(t, `{"action":"return","reason":"ci-failure","feedback":"`+landTestFeedback+`"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (body %v)", resp.StatusCode, body)
	}
	doc := readDoc(t, f.docPath)
	if !strings.Contains(doc, landTestFeedback) || strings.Contains(doc, "має червоний CI") {
		t.Errorf("the operator's note was replaced by the standard text:\n%s", doc)
	}
}

// TestLandPhasePRAfterClosedOpensNew (SC-12): the phase's PR was closed without
// merging (pr_open, status closed — the state's push-pr). Landing "pr" again
// pushes and opens a NEW change request: gh does not report a closed PR as
// "already exists", so nothing adopts it, and the new URL replaces the old.
func TestLandPhasePRAfterClosedOpensNew(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	const closedURL = "https://github.com/acme/widgets/pull/70"
	if _, err := f.db.Exec(`UPDATE epic_phases SET landing_state = 'pr_open', pr_url = ?, pr_number = 70,
		pr_provider = 'github', pr_status = '{"state":"closed","ci":"failure"}' WHERE id = ?`, closedURL, f.phaseID); err != nil {
		t.Fatal(err)
	}
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"pr"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if !fake.Ran("git push -u origin "+landTestBranch) || !fake.Ran("gh pr create --head "+landTestBranch) {
		t.Errorf("not re-pushed and re-opened; calls = %v", fake.Calls)
	}
	if fake.Ran("gh pr list --head " + landTestBranch + " --state all") {
		t.Errorf("a fresh open looked up an existing PR to adopt; calls = %v", fake.Calls)
	}
	l := landingOf(t, body)
	if l["state"] != landingPROpen || l["prUrl"] != landTestPRURL || l["prNumber"] != float64(77) {
		t.Errorf("landing = %v, want pr_open with the new PR %s #77", l, landTestPRURL)
	}
	if got := phaseCol(t, f.db, f.phaseID, "pr_url"); got != landTestPRURL {
		t.Errorf("pr_url = %q, want the new %q", got, landTestPRURL)
	}
	if got := phaseCol(t, f.db, f.phaseID, "pr_status"); got != "" {
		t.Errorf("pr_status = %q, want the closed PR's status dropped until the new one is polled", got)
	}
}

// ── land: a lent file swept into the branch refuses push/pr, strip clears it ──
//
// phase 1 ("lent docs never land"): an executor's `git add -A` run before
// info/exclude carried the three lent lines (or a project that pre-dates this
// fix) can still catch a lent plan document in a commit. Landing must refuse
// to push or open a change request for such a branch — carrying that document
// into the project's main branch is the exact incident ("bloomblum") this
// phase exists to stop — and the "strip" action must be able to clear it
// without going anywhere near the remote.

// addLentFileToBranch commits a file under a lent path onto branch (checked
// out temporarily, then returned to main) — the shape a run leaves behind when
// a lent document rides a `git add -A` into a commit.
func addLentFileToBranch(t *testing.T, repo, branch, relPath string) {
	t.Helper()
	gitFixture(t, repo, "checkout", "-q", branch)
	if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(relPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, repo, relPath, "lent\n")
	gitFixture(t, repo, "add", relPath)
	gitFixture(t, repo, "commit", "-qm", "oops: a lent file rode git add -A into this branch")
	gitFixture(t, repo, "checkout", "-q", "main")
}

const landTestLentFile = ".swarmery/plan/x.md"

func TestLandPhaseRefusesLentFileInDiffOnPush(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	addLentFileToBranch(t, f.repo, landTestBranch, landTestLentFile)
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeLentFilesInDiff {
		t.Fatalf("status/code = %d/%v, want 409 %s (body %v)", resp.StatusCode, body["code"], codeLentFilesInDiff, body)
	}
	paths, _ := body["paths"].([]any)
	found := false
	for _, p := range paths {
		if p == landTestLentFile {
			found = true
		}
	}
	if !found {
		t.Errorf("paths = %v, want it to list %s", paths, landTestLentFile)
	}
	if fake.Ran("git push") || fake.Ran("gh pr") {
		t.Errorf("a refused push reached the remote/host: %v", fake.Calls)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_error"); !strings.Contains(got, codeLentFilesInDiff) {
		t.Errorf("landing_error = %q, want it to carry %s", got, codeLentFilesInDiff)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingNone {
		t.Errorf("landing_state = %q, want unchanged (none) on a refusal", got)
	}
}

func TestLandPhaseRefusesLentFileInDiffOnPR(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	addLentFileToBranch(t, f.repo, landTestBranch, landTestLentFile)
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"pr"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeLentFilesInDiff {
		t.Fatalf("status/code = %d/%v, want 409 %s (body %v)", resp.StatusCode, body["code"], codeLentFilesInDiff, body)
	}
	if fake.Ran("git push") || fake.Ran("gh pr") {
		t.Errorf("a refused pr reached the remote/host: %v", fake.Calls)
	}
}

// A clean branch is never refused — only the three lent paths trip the check.
func TestLandPhaseCleanBranchPushSucceeds(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
}

func TestLandPhaseStripRemovesLentFileThenPushSucceeds(t *testing.T) {
	// The strip commits on the daemon's side; a CI runner has no git identity.
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	f := newPhaseLandingFixture(t, "done")
	addLentFileToBranch(t, f.repo, landTestBranch, landTestLentFile)
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"strip"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("strip status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if body["stripped"] != true {
		t.Errorf("stripped = %v, want true", body["stripped"])
	}
	if fake.Ran("git push") || fake.Ran("gh pr") {
		t.Errorf("strip reached the remote/host: %v", fake.Calls)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_error"); strings.Contains(got, codeLentFilesInDiff) {
		t.Errorf("landing_error still carries %s after a strip: %q", codeLentFilesInDiff, got)
	}

	resp2, body2 := f.land(t, `{"action":"push"}`)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("push after strip = %d, want 200 (body %v)", resp2.StatusCode, body2)
	}
	if l := landingOf(t, body2); l["state"] != landingPushed {
		t.Errorf("landing = %v, want pushed", l)
	}
	if !fake.Ran("git push -u origin " + landTestBranch) {
		t.Errorf("branch not pushed after a successful strip; calls = %v", fake.Calls)
	}
}

// A strip on a branch that never carried a lent file commits nothing.
func TestLandPhaseStripOnCleanBranchIsNoop(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"strip"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("strip status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if body["stripped"] != false {
		t.Errorf("stripped = %v, want false on an already-clean branch", body["stripped"])
	}
	if fake.Ran("git push") || fake.Ran("gh pr") {
		t.Errorf("strip reached the remote/host: %v", fake.Calls)
	}
}

func TestLandPhaseStripRefusesRunningPhase(t *testing.T) {
	f := newPhaseLandingFixture(t, "running")
	fake := useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"strip"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codePhaseRunning {
		t.Fatalf("status/code = %d/%v, want 409 %s", resp.StatusCode, body["code"], codePhaseRunning)
	}
	if len(fake.Calls) != 0 {
		t.Errorf("a running phase ran tools: %v", fake.Calls)
	}
}

// The primary checkout's local base may lag origin's: a run branch cut from the
// fresh origin/main then carries files that are already merged there, and a
// diff against the stale local main reports them as the branch's own. The check
// measures what the change request will show, so origin's ref wins.
func TestLandPhaseStaleLocalBaseIsMeasuredAgainstOrigin(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	addLentFileToBranch(t, f.repo, landTestBranch, landTestLentFile)
	gitFixture(t, f.repo, "update-ref", "refs/remotes/origin/main", "refs/heads/"+landTestBranch)
	fake := phaseLandOK()
	fake.Out["git symbolic-ref"] = "origin/main\n"
	useFakePhaseLand(t, fake)

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: the lent file is already in origin/main (body %v)", resp.StatusCode, body)
	}
}

// Origin's ref being present does not switch the check off: a lent file only
// the run branch carries is still refused.
func TestLandPhaseLentFileMissingFromOriginIsRefused(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	addLentFileToBranch(t, f.repo, landTestBranch, landTestLentFile)
	gitFixture(t, f.repo, "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	fake := phaseLandOK()
	fake.Out["git symbolic-ref"] = "origin/main\n"
	useFakePhaseLand(t, fake)

	resp, body := f.land(t, `{"action":"push"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeLentFilesInDiff {
		t.Fatalf("status/code = %d/%v, want 409 %s", resp.StatusCode, body["code"], codeLentFilesInDiff)
	}
}

// stripIdentity gives the daemon-side strip commit a git identity (a CI runner
// has none).
func stripIdentity(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
}

// The usual state of a finished phase: its run worktree is still there and holds
// the run branch, which git refuses to check out a second time. The strip
// commits in that worktree and leaves other work in it alone.
func TestLandPhaseStripWorksWhileTheRunWorktreeHoldsTheBranch(t *testing.T) {
	stripIdentity(t)
	f := newPhaseLandingFixture(t, "done")
	addLentFileToBranch(t, f.repo, landTestBranch, landTestLentFile)
	wt := filepath.Join(t.TempDir(), "run wt")
	gitFixture(t, f.repo, "worktree", "add", "-q", wt, landTestBranch)
	writeRepoFile(t, wt, "staged.txt", "somebody's staged work\n")
	gitFixture(t, wt, "add", "staged.txt")
	useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"strip"}`)
	if resp.StatusCode != http.StatusOK || body["stripped"] != true {
		t.Fatalf("strip = %d %v, want 200 stripped", resp.StatusCode, body)
	}
	if got := strings.TrimSpace(gitFixture(t, wt, "status", "--porcelain")); got != "A  staged.txt" {
		t.Errorf("run worktree after the strip = %q, want only the staged file it already had", got)
	}
	if got := gitFixture(t, f.repo, "show", "--name-only", "--format=", landTestBranch); strings.TrimSpace(got) != landTestLentFile {
		t.Errorf("the strip commit changed %q, want only %s", got, landTestLentFile)
	}
}

// Uncommitted edits of a file the strip would revert are never thrown away: the
// strip refuses, and its command saves them from any directory.
func TestLandPhaseStripKeepsUncommittedEdits(t *testing.T) {
	stripIdentity(t)
	f := newPhaseLandingFixture(t, "done")
	addLentFileToBranch(t, f.repo, landTestBranch, landTestLentFile)
	wt := filepath.Join(t.TempDir(), "wt")
	gitFixture(t, f.repo, "worktree", "add", "-q", wt, landTestBranch)
	writeRepoFile(t, wt, landTestLentFile, "not committed yet\n")
	useFakePhaseLand(t, phaseLandOK())

	resp, body := f.land(t, `{"action":"strip"}`)
	if resp.StatusCode != http.StatusUnprocessableEntity || body["code"] != codeStripFailed {
		t.Fatalf("strip = %d %v, want 422 %s", resp.StatusCode, body, codeStripFailed)
	}
	if raw, err := os.ReadFile(filepath.Join(wt, landTestLentFile)); err != nil || string(raw) != "not committed yet\n" {
		t.Errorf("the uncommitted edit = %q, %v; want it untouched", raw, err)
	}
	runHintCommand(t, body)
	if resp, body := f.land(t, `{"action":"strip"}`); resp.StatusCode != http.StatusOK || body["stripped"] != true {
		t.Errorf("strip after the hint's command = %d %v, want 200 stripped", resp.StatusCode, body)
	}
	if got := gitFixture(t, wt, "stash", "list"); strings.TrimSpace(got) == "" {
		t.Error("the hint's command did not keep the edit in the stash")
	}
}

// runHintCommand runs the command a 422 hint ends with, from an unrelated
// directory: the operator pastes it wherever their terminal happens to be.
func runHintCommand(t *testing.T, body map[string]any) {
	t.Helper()
	hint, _ := body["hint"].(string)
	at := strings.LastIndex(hint, ":\n")
	if at < 0 {
		t.Fatalf("hint carries no command: %q", hint)
	}
	runShell(t, hint[at+2:])
}

func runShell(t *testing.T, command string) {
	t.Helper()
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = t.TempDir()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", command, err, out)
	}
}

// The by-hand strip works from any directory, whether a worktree holds the run
// branch or none does.
func TestStripByHandCommandRunsFromAnyDirectory(t *testing.T) {
	stripIdentity(t)
	for _, held := range []bool{true, false} {
		t.Run(fmt.Sprintf("worktree=%v", held), func(t *testing.T) {
			f := newPhaseLandingFixture(t, "done")
			addLentFileToBranch(t, f.repo, landTestBranch, landTestLentFile)
			if held {
				gitFixture(t, f.repo, "worktree", "add", "-q", filepath.Join(t.TempDir(), "it's wt"), landTestBranch)
			}
			scratch := filepath.Join(t.TempDir(), "scratch")
			runShell(t, stripByHandCmd(f.repo, "main", landTestBranch, scratch, []string{landTestLentFile}))
			if lent, err := lentFilesInDiff(f.repo, "main", landTestBranch, nil); err != nil || len(lent) != 0 {
				t.Errorf("lent files after the command = %v, %v; want none", lent, err)
			}
			if _, err := os.Stat(scratch); !os.IsNotExist(err) {
				t.Errorf("the command left %s behind", scratch)
			}
		})
	}
}
