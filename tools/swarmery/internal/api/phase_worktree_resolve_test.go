package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// resolveEnv is a crashed run of phase 2 whose leftover worktree lacks the
// dependency's newest commit: 1 commit of its own and 2 uncommitted files, or —
// with clash — 1 uncommitted file that the dependency's new commit also adds.
type resolveEnv struct {
	srv      *httptest.Server
	key      string // the link token `swarmery api` signs with
	session  string // the operator's dashboard session
	svc      *phaserun.Service
	taskID   int64
	p2       int64
	leftover worktree.Acquired
}

func newResolveEnv(t *testing.T, clash bool) *resolveEnv {
	t.Helper()
	srv, db, taskID, _ := epicFixture(t)
	p1, p2 := fixturePhaseIDs(t, db, taskID)
	repo, git := stackGitRepo(t)
	const depBranch = "swarm/phase-9005"
	git("checkout", "-q", "-b", depBranch, "main")
	stackCommit(t, repo, git, "dependency work")
	git("checkout", "-q", "main")
	depTip := strings.TrimSpace(git("rev-parse", depBranch))
	mustExecStack(t, db, `UPDATE projects SET path=? WHERE id=1`, repo)
	mustExecStack(t, db, `UPDATE epic_phases SET checkboxes_done=2, run_state='done', run_branch=? WHERE id=?`, depBranch, p1)

	mgr := &worktree.Manager{Git: worktree.ExecGit{}, Root: t.TempDir()}
	svc := attachPhaseRunWt(t, db, &phaseStubRunner{}, true, mgr)
	svc.Git = worktree.ExecGit{}

	leftover, err := mgr.AcquireAt(repo, "p", runcore.PhaseTaskName(p2), depTip)
	if err != nil {
		t.Fatalf("set up the leftover worktree: %v", err)
	}
	mustExecStack(t, db, `UPDATE epic_phases SET run_state='failed', run_error='daemon restart', run_branch=?, run_start_point=? WHERE id=?`,
		leftover.Branch, leftover.StartPoint, p2)
	write := func(dir, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("checkout", "-q", depBranch)
	if clash {
		write(leftover.Path, "clash.txt", "the interrupted run's version\n")
		write(repo, "clash.txt", "the dependency's version\n")
		git("add", "clash.txt")
		git("commit", "-q", "-m", "the dependency writes clash.txt too")
	} else {
		stackCommit(t, leftover.Path, func(args ...string) string {
			out, err := worktree.ExecGit{}.Run(leftover.Path, args...)
			if err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
			return out
		}, "half of phase 2")
		write(leftover.Path, "wip-1.txt", "uncommitted 1\n")
		write(leftover.Path, "wip-2.txt", "uncommitted 2\n")
		stackCommit(t, repo, git, "a fix on the dependency")
	}
	git("checkout", "-q", "main")
	key, session := mintTestSession(t)
	return &resolveEnv{srv: srv, key: key, session: session, svc: svc, taskID: taskID, p2: p2, leftover: leftover}
}

func (e *resolveEnv) url() string {
	return e.srv.URL + "/api/epics/" + i64(e.taskID) + "/phases/" + i64(e.p2) + "/worktree/resolve"
}

func (e *resolveEnv) post(t *testing.T, body string, origin string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, e.url(), strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(SessionHeader, e.session)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// SC-2, SC-3: every answer of POST …/worktree/resolve, by status and code.
func TestResolvePhaseWorktree(t *testing.T) {
	t.Run("200 continue", func(t *testing.T) {
		e := newResolveEnv(t, false)
		status, body := e.post(t, `{"action":"continue"}`, "")
		if status != http.StatusOK {
			t.Fatalf("status = %d (%v), want 200", status, body)
		}
		if body["action"] != "continue" || body["branch"] != e.leftover.Branch || body["committed"] != true {
			t.Errorf("body = %v", body)
		}
		if s, _ := body["wipCommit"].(string); len(s) < 7 {
			t.Errorf("wipCommit = %v, want a sha", body["wipCommit"])
		}
		if s, _ := body["mergeCommit"].(string); len(s) < 7 {
			t.Errorf("mergeCommit = %v, want a sha", body["mergeCommit"])
		}
	})
	t.Run("200 discard", func(t *testing.T) {
		e := newResolveEnv(t, false)
		status, body := e.post(t, `{"action":"discard","confirm":"`+e.leftover.Branch+`"}`, "")
		if status != http.StatusOK {
			t.Fatalf("status = %d (%v), want 200", status, body)
		}
		if body["action"] != "discard" || body["discardedCommits"] != float64(1) || body["discardedFiles"] != float64(2) {
			t.Errorf("body = %v, want discard of 1 commit and 2 files", body)
		}
		if _, err := os.Stat(e.leftover.Path); !os.IsNotExist(err) {
			t.Errorf("worktree still on disk (stat err %v)", err)
		}
	})
	t.Run("400 unknown action", func(t *testing.T) {
		e := newResolveEnv(t, false)
		if status, body := e.post(t, `{"action":"rebase"}`, ""); status != http.StatusBadRequest {
			t.Errorf("status = %d (%v), want 400", status, body)
		}
		if status, body := e.post(t, `not json`, ""); status != http.StatusBadRequest {
			t.Errorf("bad JSON: status = %d (%v), want 400", status, body)
		}
	})
	t.Run("409 confirm-mismatch", func(t *testing.T) {
		e := newResolveEnv(t, false)
		status, body := e.post(t, `{"action":"discard","confirm":"nope"}`, "")
		if status != http.StatusConflict || body["code"] != "confirm-mismatch" {
			t.Errorf("status/code = %d/%v, want 409 confirm-mismatch", status, body["code"])
		}
		if _, err := os.Stat(filepath.Join(e.leftover.Path, "wip-1.txt")); err != nil {
			t.Errorf("a wrong confirm touched the worktree: %v", err)
		}
	})
	t.Run("409 merge-conflict", func(t *testing.T) {
		e := newResolveEnv(t, true)
		status, body := e.post(t, `{"action":"continue"}`, "")
		if status != http.StatusConflict || body["code"] != "merge-conflict" {
			t.Fatalf("status/code = %d/%v (%v), want 409 merge-conflict", status, body["code"], body)
		}
		files, _ := body["files"].([]any)
		if len(files) != 1 || files[0] != "clash.txt" {
			t.Errorf("files = %v, want [clash.txt]", body["files"])
		}
	})
	t.Run("409 already-running", func(t *testing.T) {
		e := newResolveEnv(t, false)
		release, err := e.svc.Slots.TryAcquire(runcore.SlotKey(phaserun.Engine, e.p2), "live-run", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		status, body := e.post(t, `{"action":"continue"}`, "")
		if status != http.StatusConflict || body["code"] != "already-running" {
			t.Errorf("status/code = %d/%v, want 409 already-running", status, body["code"])
		}
	})
	t.Run("409 not-stale", func(t *testing.T) {
		e := newResolveEnv(t, false)
		if status, _ := e.post(t, `{"action":"discard","confirm":"`+e.leftover.Branch+`"}`, ""); status != http.StatusOK {
			t.Fatalf("discard: status %d", status)
		}
		status, body := e.post(t, `{"action":"continue"}`, "")
		if status != http.StatusConflict || body["code"] != "not-stale" {
			t.Errorf("status/code = %d/%v, want 409 not-stale", status, body["code"])
		}
	})
	t.Run("403 without a local origin", func(t *testing.T) {
		e := newResolveEnv(t, false)
		status, _ := e.post(t, `{"action":"discard","confirm":"`+e.leftover.Branch+`"}`, "https://evil.example")
		if status != http.StatusForbidden {
			t.Errorf("status = %d, want 403", status)
		}
		if _, err := os.Stat(filepath.Join(e.leftover.Path, "wip-1.txt")); err != nil {
			t.Errorf("a cross-origin request touched the worktree: %v", err)
		}
	})
}

// Plan 098 D-7: the operator alone resolves a leftover worktree. The link token
// is what an orchestrating agent's `swarmery api` signs with, so a signed
// request is refused, with or without the daemon's own Origin, and nothing in
// the worktree is touched.
func TestResolvePhaseWorktreeOperatorOnly(t *testing.T) {
	enableOriginlessAuth(t)
	e := newResolveEnv(t, false)
	path := strings.TrimPrefix(e.url(), e.srv.URL)
	for _, body := range []string{
		`{"action":"continue"}`,
		`{"action":"discard","confirm":"` + e.leftover.Branch + `"}`,
	} {
		for _, origin := range []string{"", e.srv.URL} {
			auth := signedAuth(t, e.key, http.MethodPost, path, body)
			if status, out := originDo(t, e.srv, http.MethodPost, path, body, origin, "", auth); status != http.StatusForbidden || errorCode(out) != codeOperatorOnly {
				t.Errorf("link-signed %s (origin %q) = %d %s, want 403 operator_only", body, origin, status, out)
			}
			if status, out := originDo(t, e.srv, http.MethodPost, path, body, origin, "", ""); status != http.StatusUnauthorized {
				t.Errorf("%s without a session (origin %q) = %d %s, want 401", body, origin, status, out)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(e.leftover.Path, "wip-1.txt")); err != nil {
		t.Errorf("a refused request touched the worktree: %v", err)
	}
	if tip, err := (worktree.ExecGit{}).Run(e.leftover.Path, "status", "--porcelain"); err != nil || !strings.Contains(tip, "wip-2.txt") {
		t.Errorf("a refused request changed the uncommitted files: %q, %v", tip, err)
	}
}
