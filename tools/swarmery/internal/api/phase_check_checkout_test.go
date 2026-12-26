package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// checkCheckoutEnv is a phase whose run branch holds one commit, pushed to a
// bare remote, in a project whose checkout is a real temp repository.
type checkCheckoutEnv struct {
	srv     *httptest.Server
	key     string
	session string
	taskID  int64
	phase   int64
	tip     string
}

func newCheckCheckoutEnv(t *testing.T) *checkCheckoutEnv {
	t.Helper()
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	repo, git := stackGitRepo(t)
	remote := t.TempDir()
	if out, err := (worktree.ExecGit{}).Run(remote, "init", "-q", "--bare", "-b", "main"); err != nil {
		t.Fatalf("init remote: %v\n%s", err, out)
	}
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	git("remote", "set-head", "origin", "main")
	branch := "swarm/phase-" + i64(p1)
	git("checkout", "-q", "-b", branch, "main")
	stackCommit(t, repo, git, "phase work")
	git("push", "-q", "origin", branch)
	tip := strings.TrimSpace(git("rev-parse", "HEAD"))
	git("checkout", "-q", "main")
	mustExecStack(t, db, `UPDATE projects SET path=? WHERE id=1`, repo)
	mustExecStack(t, db, `UPDATE epic_phases SET run_branch=? WHERE id=?`, branch, p1)

	mgr := &worktree.Manager{Git: worktree.ExecGit{}, Root: t.TempDir()}
	svc := attachPhaseRunWt(t, db, &phaseStubRunner{}, true, mgr)
	svc.Git = worktree.ExecGit{}
	key, session := mintTestSession(t)
	return &checkCheckoutEnv{srv: srv, key: key, session: session, taskID: taskID, phase: p1, tip: tip}
}

func (e *checkCheckoutEnv) path(phase int64) string {
	return "/api/epics/" + i64(e.taskID) + "/phases/" + i64(phase) + "/check-checkout"
}

func (e *checkCheckoutEnv) do(t *testing.T, method string, phase int64) (int, map[string]any) {
	t.Helper()
	status, body := originDo(t, e.srv, method, e.path(phase), "", "", e.session, "")
	var out map[string]any
	_ = json.Unmarshal([]byte(body), &out)
	return status, out
}

// SC-1, SC-3: every answer of POST and GET …/check-checkout, by status and code.
func TestPhaseCheckCheckout(t *testing.T) {
	t.Run("200 GET before, POST, GET after", func(t *testing.T) {
		e := newCheckCheckoutEnv(t)
		status, body := e.do(t, http.MethodGet, e.phase)
		if status != http.StatusOK || body["exists"] != false || len(body) != 1 {
			t.Fatalf("GET before = %d %v, want 200 {\"exists\":false}", status, body)
		}
		status, body = e.do(t, http.MethodPost, e.phase)
		if status != http.StatusOK {
			t.Fatalf("POST = %d %v, want 200", status, body)
		}
		if body["exists"] != true || body["refKind"] != "run-branch" || body["commit"] != e.tip || body["fetched"] != true {
			t.Errorf("POST body = %v, want run-branch at %s, fetched", body, e.tip)
		}
		for _, k := range []string{"path", "repoRoot", "ref", "subject"} {
			if s, _ := body[k].(string); s == "" {
				t.Errorf("POST body lacks %q: %v", k, body)
			}
		}
		if _, ok := body["dirtyFiles"].([]any); !ok {
			t.Errorf("dirtyFiles = %v, want an array", body["dirtyFiles"])
		}
		path, _ := body["path"].(string)
		status, got := e.do(t, http.MethodGet, e.phase)
		if status != http.StatusOK || got["exists"] != true || got["commit"] != e.tip || got["path"] != path {
			t.Errorf("GET after = %d %v, want the prepared checkout", status, got)
		}
	})

	t.Run("404 unknown phase", func(t *testing.T) {
		e := newCheckCheckoutEnv(t)
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			if status, body := e.do(t, m, 987654); status != http.StatusNotFound {
				t.Errorf("%s = %d %v, want 404", m, status, body)
			}
		}
	})

	t.Run("409 check-checkout-moved", func(t *testing.T) {
		e := newCheckCheckoutEnv(t)
		_, body := e.do(t, http.MethodPost, e.phase)
		path, _ := body["path"].(string)
		run := func(args ...string) string {
			out, err := worktree.ExecGit{}.Run(path, args...)
			if err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
			return out
		}
		stackCommit(t, path, run, "a fix made during the check")
		status, body := e.do(t, http.MethodPost, e.phase)
		if status != http.StatusConflict || body["code"] != "check-checkout-moved" {
			t.Errorf("POST = %d %v, want 409 check-checkout-moved", status, body)
		}
	})

	t.Run("409 check-checkout-dirty", func(t *testing.T) {
		e := newCheckCheckoutEnv(t)
		_, body := e.do(t, http.MethodPost, e.phase)
		path, _ := body["path"].(string)
		if err := os.WriteFile(filepath.Join(path, "notes.txt"), []byte("mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		status, body := e.do(t, http.MethodPost, e.phase)
		if status != http.StatusConflict || body["code"] != "check-checkout-dirty" {
			t.Fatalf("POST = %d %v, want 409 check-checkout-dirty", status, body)
		}
		files, _ := body["files"].([]any)
		if len(files) != 1 || files[0] != "notes.txt" {
			t.Errorf("files = %v, want [notes.txt]", body["files"])
		}
		if b, err := os.ReadFile(filepath.Join(path, "notes.txt")); err != nil || string(b) != "mine\n" {
			t.Errorf("the refusal touched the file: %q, %v", b, err)
		}
	})

	t.Run("503 without phase runs", func(t *testing.T) {
		e := newCheckCheckoutEnv(t)
		detachPhaseRun(t)
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			if status, body := e.do(t, m, e.phase); status != http.StatusServiceUnavailable {
				t.Errorf("%s = %d %v, want 503", m, status, body)
			}
		}
	})
}

// AD-6: the operator alone prepares a check checkout. A link-signed call — what
// an orchestrator's `swarmery api` sends — is refused, with or without the
// daemon's own Origin, and nothing is created.
func TestPhaseCheckCheckoutOperatorOnly(t *testing.T) {
	enableOriginlessAuth(t)
	e := newCheckCheckoutEnv(t)
	path := e.path(e.phase)
	for _, m := range []string{http.MethodGet, http.MethodPost} {
		for _, origin := range []string{"", e.srv.URL} {
			auth := signedAuth(t, e.key, m, path, "")
			if status, out := originDo(t, e.srv, m, path, "", origin, "", auth); status != http.StatusForbidden || errorCode(out) != codeOperatorOnly {
				t.Errorf("link-signed %s (origin %q) = %d %s, want 403 operator_only", m, origin, status, out)
			}
		}
	}
	if status, body := e.do(t, http.MethodGet, e.phase); status != http.StatusOK || body["exists"] != false {
		t.Errorf("after the refused calls GET = %d %v, want exists=false", status, body)
	}
}
