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

// projectCheckoutEnv is project 1 whose path is a clone of a bare remote that
// another clone pushed three commits to — fetched, so the checkout knows it is
// three behind.
type projectCheckoutEnv struct {
	srv     *httptest.Server
	key     string
	session string
	local   string
	tip     string
	exec    func(q string, args ...any)
}

func newProjectCheckoutEnv(t *testing.T) *projectCheckoutEnv {
	t.Helper()
	srv, db, _, _ := epicFixture(t)
	other, git := stackGitRepo(t)
	remote := t.TempDir()
	if out, err := (worktree.ExecGit{}).Run(remote, "init", "-q", "--bare", "-b", "main"); err != nil {
		t.Fatalf("init remote: %v\n%s", err, out)
	}
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	local := filepath.Join(t.TempDir(), "local")
	if out, err := (worktree.ExecGit{}).Run(filepath.Dir(local), "clone", "-q", remote, local); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	for i := 0; i < 3; i++ {
		stackCommit(t, other, git, "upstream work")
	}
	git("push", "-q", "origin", "main")
	tip := strings.TrimSpace(git("rev-parse", "HEAD"))
	if out, err := (worktree.ExecGit{}).Run(local, "fetch", "-q", "origin"); err != nil {
		t.Fatalf("fetch: %v\n%s", err, out)
	}
	mustExecStack(t, db, `UPDATE projects SET path=? WHERE id=1`, local)
	key, session := mintTestSession(t)
	return &projectCheckoutEnv{
		srv: srv, key: key, session: session, local: local, tip: tip,
		exec: func(q string, args ...any) { mustExecStack(t, db, q, args...) },
	}
}

func (e *projectCheckoutEnv) do(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	status, raw := originDo(t, e.srv, method, path, body, "", e.session, "")
	var out map[string]any
	_ = json.Unmarshal([]byte(raw), &out)
	return status, out
}

func (e *projectCheckoutEnv) head(t *testing.T) string {
	t.Helper()
	out, err := worktree.ExecGit{}.Run(e.local, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

const (
	projectCheckoutPath = "/api/projects/1/checkout"
	projectFFPath       = "/api/projects/1/checkout/fast-forward"
)

// SC-7: GET and POST …/checkout[/fast-forward], by status and reason.
func TestProjectCheckout(t *testing.T) {
	t.Run("200 GET then 200 fast-forward", func(t *testing.T) {
		e := newProjectCheckoutEnv(t)
		status, body := e.do(t, http.MethodGet, projectCheckoutPath, "")
		if status != http.StatusOK {
			t.Fatalf("GET = %d %v, want 200", status, body)
		}
		if body["branch"] != "main" || body["defaultBranch"] != "main" || body["behind"] != float64(3) ||
			body["ahead"] != float64(0) || body["canFastForward"] != true || body["reason"] != "" ||
			body["liveSessions"] != float64(0) {
			t.Errorf("GET body = %v, want main, 3 behind, can fast-forward", body)
		}
		for _, k := range []string{"dirtyFiles", "blockingFiles"} {
			if _, ok := body[k].([]any); !ok {
				t.Errorf("%s = %v, want an array", k, body[k])
			}
		}
		old := e.head(t)
		status, body = e.do(t, http.MethodPost, projectFFPath, `{"confirmLiveSessions":false}`)
		if status != http.StatusOK {
			t.Fatalf("POST = %d %v, want 200", status, body)
		}
		if body["oldCommit"] != old || body["newCommit"] != e.tip {
			t.Errorf("POST body = %v, want %s → %s", body, old, e.tip)
		}
		if h := e.head(t); h != e.tip {
			t.Errorf("HEAD = %s, want %s", h, e.tip)
		}
	})

	t.Run("409 with reason", func(t *testing.T) {
		e := newProjectCheckoutEnv(t)
		// An untracked file the incoming commits also add.
		incoming := strings.Fields(mustGit(t, e.local, "diff", "--name-only", "HEAD", "origin/main"))[0]
		if err := os.WriteFile(filepath.Join(e.local, incoming), []byte("mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		old := e.head(t)
		status, body := e.do(t, http.MethodPost, projectFFPath, `{}`)
		if status != http.StatusConflict || body["reason"] != "blocked-by-untracked" || body["code"] != "blocked-by-untracked" {
			t.Fatalf("POST = %d %v, want 409 blocked-by-untracked", status, body)
		}
		files, _ := body["blockingFiles"].([]any)
		if len(files) != 1 || files[0] != incoming {
			t.Errorf("blockingFiles = %v, want [%s]", body["blockingFiles"], incoming)
		}
		if h := e.head(t); h != old {
			t.Errorf("the refusal moved HEAD: %s → %s", old, h)
		}
		if b, err := os.ReadFile(filepath.Join(e.local, incoming)); err != nil || string(b) != "mine\n" {
			t.Errorf("the refusal touched the file: %q, %v", b, err)
		}
	})

	t.Run("409 dirty names the file", func(t *testing.T) {
		e := newProjectCheckoutEnv(t)
		tracked := strings.Fields(mustGit(t, e.local, "ls-files"))[0]
		if err := os.WriteFile(filepath.Join(e.local, tracked), []byte("mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		status, body := e.do(t, http.MethodPost, projectFFPath, `{"confirmLiveSessions":true}`)
		if status != http.StatusConflict || body["reason"] != "dirty" || body["code"] != "dirty" {
			t.Fatalf("POST = %d %v, want 409 dirty", status, body)
		}
		files, _ := body["dirtyFiles"].([]any)
		if len(files) != 1 || files[0] != tracked {
			t.Errorf("dirtyFiles = %v, want [%s]", body["dirtyFiles"], tracked)
		}
	})

	t.Run("409 live-sessions without the flag", func(t *testing.T) {
		e := newProjectCheckoutEnv(t)
		e.exec(`INSERT INTO sessions (id, project_id, session_uuid, status, started_at, cwd)
			VALUES (77, 1, 'u77', 'active', '2026-12-26T00:00:00Z', ?)`, e.local)
		status, body := e.do(t, http.MethodGet, projectCheckoutPath, "")
		if status != http.StatusOK || body["liveSessions"] != float64(1) {
			t.Errorf("GET = %d %v, want liveSessions 1", status, body)
		}
		old := e.head(t)
		status, body = e.do(t, http.MethodPost, projectFFPath, `{"confirmLiveSessions":false}`)
		if status != http.StatusConflict || body["reason"] != "live-sessions" || body["code"] != "live-sessions" {
			t.Fatalf("POST = %d %v, want 409 live-sessions", status, body)
		}
		if h := e.head(t); h != old {
			t.Errorf("the refusal moved HEAD")
		}
		status, body = e.do(t, http.MethodPost, projectFFPath, `{"confirmLiveSessions":true}`)
		if status != http.StatusOK || body["newCommit"] != e.tip {
			t.Errorf("confirmed POST = %d %v, want 200 at %s", status, body, e.tip)
		}
	})

	t.Run("404 unknown project", func(t *testing.T) {
		e := newProjectCheckoutEnv(t)
		if status, body := e.do(t, http.MethodGet, "/api/projects/9999/checkout", ""); status != http.StatusNotFound {
			t.Errorf("GET = %d %v, want 404", status, body)
		}
		if status, body := e.do(t, http.MethodPost, "/api/projects/9999/checkout/fast-forward", `{}`); status != http.StatusNotFound {
			t.Errorf("POST = %d %v, want 404", status, body)
		}
	})

	t.Run("400 bad body", func(t *testing.T) {
		e := newProjectCheckoutEnv(t)
		if status, body := e.do(t, http.MethodPost, projectFFPath, `not json`); status != http.StatusBadRequest {
			t.Errorf("POST = %d %v, want 400", status, body)
		}
	})

	t.Run("403 link-signed", func(t *testing.T) {
		enableOriginlessAuth(t)
		e := newProjectCheckoutEnv(t)
		old := e.head(t)
		for _, c := range []struct{ method, path, body string }{
			{http.MethodGet, projectCheckoutPath, ""},
			{http.MethodPost, projectFFPath, `{"confirmLiveSessions":true}`},
		} {
			for _, origin := range []string{"", e.srv.URL} {
				auth := signedAuth(t, e.key, c.method, c.path, c.body)
				if status, out := originDo(t, e.srv, c.method, c.path, c.body, origin, "", auth); status != http.StatusForbidden || errorCode(out) != codeOperatorOnly {
					t.Errorf("link-signed %s %s (origin %q) = %d %s, want 403 operator_only", c.method, c.path, origin, status, out)
				}
			}
		}
		if h := e.head(t); h != old {
			t.Errorf("a refused call moved HEAD")
		}
	})
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := worktree.ExecGit{}.Run(dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}
