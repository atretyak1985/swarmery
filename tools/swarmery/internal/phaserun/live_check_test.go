package phaserun

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

func liveRows(t *testing.T, db *sql.DB) (out []planReviewRow) {
	t.Helper()
	rows, err := db.Query(`SELECT verdict, detail, findings, run_session_uuid FROM phase_reviews WHERE scope='live' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r planReviewRow
		if err := rows.Scan(&r.verdict, &r.detail, &r.findings, &r.key); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// liveFixture is a finished two-phase plan whose worktree manager hands out a
// real checkout, in a project with the given liveCheck block ("" for none).
func liveFixture(t *testing.T, block string) (s *Service, db *sql.DB, stamp func(), live *fakeReviewer, repo planRepo) {
	t.Helper()
	s, db, _, _, p2, doc2, repo, _, _ := planReviewFixture(t)
	if block != "" {
		if err := os.MkdirAll(filepath.Join(repo.dir, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo.dir, ".claude", "project.json"), []byte(`{"liveCheck":`+block+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	checkout := filepath.Join(t.TempDir(), "wt")
	repo.git("worktree", "add", "-q", "--detach", checkout, "main")
	s.Wt = &fixedWt{stubWt: &stubWt{}, path: checkout}
	live = &fakeReviewer{outputs: []string{"opened the page, worked, 01-home.png\nVERDICT: PASS"}}
	s.LiveCheck, s.LiveShotsDir = live, t.TempDir()
	return s, db, func() { s.stamp(p2, doc2, "done", "") }, live, repo
}

// fixedWt hands out one existing checkout.
type fixedWt struct {
	*stubWt
	path string
}

func (w *fixedWt) Acquire(repoRoot, slug, id string) (worktree.Acquired, error) {
	return worktree.Acquired{Path: w.path, Branch: "swarm/" + id}, nil
}

func (w *fixedWt) AcquireAt(repoRoot, slug, id, start string) (worktree.Acquired, error) {
	return w.Acquire(repoRoot, slug, id)
}

const liveBlock = `{"start":"npm run dev","url":"http://127.0.0.1:4173","paths":["api/**"],"notes":"log in as demo"}`

func TestLiveCheckRunsOnceOverTheWholePlan(t *testing.T) {
	_, db, stamp, live, _ := liveFixture(t, liveBlock)
	var sawBoth bool
	live.onRun = func(spec verify.RunSpec) {
		_, e1 := os.Stat(filepath.Join(spec.Cwd, "store/schema.sql"))
		_, e2 := os.Stat(filepath.Join(spec.Cwd, "api/x.go"))
		sawBoth = e1 == nil && e2 == nil
		if err := os.WriteFile(filepath.Join(spec.Cwd, liveShotsWorkDir, "01-home.png"), []byte("png"), 0o644); err != nil {
			t.Error(err)
		}
	}
	stamp()
	stamp()

	calls := live.calls()
	if len(calls) != 1 {
		t.Fatalf("live checks = %d, want 1 for one set of tips", len(calls))
	}
	if !sawBoth {
		t.Error("the checkout does not hold both phases")
	}
	for _, want := range []string{"START COMMAND: npm run dev", "ADDRESS: http://127.0.0.1:4173", "log in as demo", "phase 2 reads it"} {
		if !strings.Contains(calls[0].Prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if rows := liveRows(t, db); len(rows) != 1 || rows[0].verdict != "pass" || rows[0].key == "" {
		t.Errorf("rows = %+v, want one settled pass", rows)
	}
	if got := planReviewRows(t, db); len(got) != 1 {
		t.Errorf("plan reviews = %d, want 1: the live check is a row of its own", len(got))
	}
}

func TestLiveCheckNeedsOptInAndAUIChange(t *testing.T) {
	for name, block := range map[string]string{
		"no block":         "",
		"no url":           `{"start":"npm run dev"}`,
		"no UI file moved": `{"start":"npm run dev","url":"http://127.0.0.1:1","paths":["web/**"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, db, stamp, live, _ := liveFixture(t, block)
			stamp()
			if n := len(live.calls()); n != 0 || len(liveRows(t, db)) != 0 {
				t.Errorf("live checks = %d, want none", n)
			}
		})
	}
}

func TestLiveCheckPassWithoutAScreenshotIsNotAPass(t *testing.T) {
	_, db, stamp, _, _ := liveFixture(t, liveBlock)
	stamp()
	if rows := liveRows(t, db); len(rows) != 1 || rows[0].verdict != "inconclusive" || !strings.Contains(rows[0].detail, "no screenshot") {
		t.Errorf("rows = %+v, want one inconclusive naming the missing screenshot", rows)
	}
}

func TestLiveCheckSaysWhenPhasesDoNotMerge(t *testing.T) {
	_, db, stamp, live, repo := liveFixture(t, liveBlock)
	// Phase 1 grew a commit that contradicts what phase 2 was built on.
	repo.git("checkout", "-q", "swarm/phase-1")
	repo.commitFile("api/x.go", "package other\n", "phase 1: late fix")
	repo.git("checkout", "-q", "main")
	stamp()
	if rows := liveRows(t, db); len(live.calls()) != 0 || len(rows) != 1 || !strings.HasPrefix(rows[0].detail, classLiveUnmergeable) {
		t.Errorf("runs = %d, rows = %+v; want no run and %s", len(live.calls()), rows, classLiveUnmergeable)
	}
}

func TestLiveShots(t *testing.T) {
	dir := t.TempDir()
	mk := func(p string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk(filepath.Join(dir, "s1", "02-b.png"))
	mk(filepath.Join(dir, "s1", "01-a.png"))
	mk(filepath.Join(dir, "s1", "helper.js"))
	if err := os.Symlink("/etc/hosts", filepath.Join(dir, "s1", "03-link.png")); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(LiveShots(dir, "s1"), ","); got != "01-a.png,02-b.png" {
		t.Errorf("LiveShots = %s", got)
	}
	if got := LiveShots(dir, "../"+filepath.Base(dir)+"/s1"); got != nil {
		t.Errorf("a path as the session lists %v", got)
	}
	pruneLiveShots(dir, time.Now().Add(liveShotsMaxAge+time.Hour))
	if got := LiveShots(dir, "s1"); got != nil {
		t.Errorf("old screenshots survive: %v", got)
	}
}

func TestCollectLiveShotsKeepsOnlyRegularPNGs(t *testing.T) {
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "s1")
	for _, name := range []string{"01-a.png", "check.mjs"} {
		if err := os.WriteFile(filepath.Join(from, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(from, "check.mjs"), filepath.Join(from, "02-link.png")); err != nil {
		t.Fatal(err)
	}
	if err := collectLiveShots(from, to); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(to)
	if err != nil || len(entries) != 1 || entries[0].Name() != "01-a.png" {
		t.Errorf("kept %v (%v), want only 01-a.png", entries, err)
	}
}
