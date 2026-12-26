package phaserun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// SC-4 (plan 102, phase 2): the check checkout's sweep removes a checkout that no
// open [MANUAL] criterion needs and that holds no work, and keeps every other.
// Real git, temp directories only (newCheckEnv from checkcheckout_test.go).

// sweepEnv prepares the phase's check checkout on the default branch, with one
// open [MANUAL] criterion and a Busy seam that answers "idle".
func sweepEnv(t *testing.T) (*checkEnv, CheckCheckout) {
	t.Helper()
	e := newCheckEnv(t)
	mustExec(t, e.db, `UPDATE epic_phases SET criteria_manual_open=1 WHERE id=?`, e.phase)
	e.svc.Busy = func(string) (bool, error) { return false, nil }
	cc := e.prepare(t)
	if !cc.Exists {
		t.Fatalf("prepared = %+v, want exists", cc)
	}
	return e, cc
}

func (e *checkEnv) sweep(t *testing.T) []string {
	t.Helper()
	removed, err := e.svc.CheckCheckoutSweep(e.svc.now())
	if err != nil {
		t.Fatalf("CheckCheckoutSweep: %v", err)
	}
	return removed
}

// listing is every path under dir (relative, sorted), the .git file included.
func listing(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out = append(out, rel)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	slices.Sort(out)
	return out
}

func (e *checkEnv) refExists(ref string) bool {
	_, err := e.repo.git.Run(e.repo.dir, "rev-parse", "--verify", "--quiet", ref)
	return err == nil
}

func (e *checkEnv) assertRemoved(t *testing.T, path string, removed []string) {
	t.Helper()
	if !slices.Contains(removed, path) {
		t.Errorf("removed = %v, want it to name %s", removed, path)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the directory %s is still there (lstat: %v)", path, err)
	}
	listed, _, err := e.svc.checkListed(e.repo.dir, path)
	if err != nil || listed {
		t.Errorf("worktree entry of %s: listed=%v err=%v, want gone", path, listed, err)
	}
	if e.refExists(CheckCheckoutRef(e.phase)) {
		t.Errorf("%s still exists", CheckCheckoutRef(e.phase))
	}
}

func TestCheckCheckoutSweep(t *testing.T) {
	t.Run("removes", func(t *testing.T) {
		cases := []struct {
			name  string
			setup func(t *testing.T, e *checkEnv)
		}{
			{"last manual criterion closed", func(t *testing.T, e *checkEnv) {
				mustExec(t, e.db, `UPDATE epic_phases SET criteria_manual_open=0 WHERE id=?`, e.phase)
			}},
			{"plan archived", func(t *testing.T, e *checkEnv) {
				mustExec(t, e.db, `UPDATE tasks SET archived_at='2026-12-26T00:00:00Z'
					WHERE id=(SELECT workspace_task_id FROM epic_phases WHERE id=?)`, e.phase)
			}},
			{"phase row gone", func(t *testing.T, e *checkEnv) {
				mustExec(t, e.db, `DELETE FROM epic_phases WHERE id=?`, e.phase)
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				e, cc := sweepEnv(t)
				tc.setup(t, e)
				e.assertRemoved(t, cc.Path, e.sweep(t))
			})
		}
	})

	t.Run("keeps", func(t *testing.T) {
		cases := []struct {
			name  string
			setup func(t *testing.T, e *checkEnv, path string)
		}{
			{"open manual criterion", func(t *testing.T, e *checkEnv, path string) {}},
			{"edited file", func(t *testing.T, e *checkEnv, path string) {
				closeManual(t, e)
				if err := os.WriteFile(filepath.Join(path, "f1.txt"), []byte("edited by hand\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}},
			{"untracked file", func(t *testing.T, e *checkEnv, path string) {
				closeManual(t, e)
				if err := os.WriteFile(filepath.Join(path, "notes.txt"), []byte("mine\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}},
			{"own commit", func(t *testing.T, e *checkEnv, path string) {
				closeManual(t, e)
				e.repo.commitIn(path, "a commit made in the check checkout")
			}},
			{"busy path", func(t *testing.T, e *checkEnv, path string) {
				closeManual(t, e)
				e.svc.Busy = func(p string) (bool, error) { return p == path, nil }
			}},
			{"failing Busy", func(t *testing.T, e *checkEnv, path string) {
				closeManual(t, e)
				e.svc.Busy = func(string) (bool, error) { return false, errors.New("process table unreadable") }
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				e, cc := sweepEnv(t)
				tc.setup(t, e, cc.Path)
				before, head := listing(t, cc.Path), headIn(t, e.repo, cc.Path)

				if removed := e.sweep(t); len(removed) != 0 {
					t.Errorf("removed = %v, want nothing", removed)
				}
				if after := listing(t, cc.Path); !slices.Equal(before, after) {
					t.Errorf("listing changed:\nbefore %v\nafter  %v", before, after)
				}
				if got := headIn(t, e.repo, cc.Path); got != head {
					t.Errorf("HEAD = %s, want %s", got, head)
				}
				listed, locked, err := e.svc.checkListed(e.repo.dir, cc.Path)
				if err != nil || !listed || !locked {
					t.Errorf("worktree entry: listed=%v locked=%v err=%v, want listed and locked", listed, locked, err)
				}
				if !e.refExists(CheckCheckoutRef(e.phase)) {
					t.Errorf("%s was deleted", CheckCheckoutRef(e.phase))
				}
			})
		}
	})

	t.Run("ignored_files", func(t *testing.T) {
		e := newCheckEnv(t)
		if err := os.WriteFile(filepath.Join(e.repo.dir, ".gitignore"), []byte("build/\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		e.repo.run("add", ".gitignore")
		e.repo.run("commit", "-q", "-m", "ignore build output")
		e.repo.run("push", "-q", "origin", "main")
		e.svc.Busy = func(string) (bool, error) { return false, nil }
		cc := e.prepare(t)

		if err := os.MkdirAll(filepath.Join(cc.Path, "build"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cc.Path, "build", "out.bin"), []byte("artifact"), 0o644); err != nil {
			t.Fatal(err)
		}
		if st := strings.TrimSpace(e.repo.runIn(cc.Path, "status", "--porcelain", "--untracked-files=all")); st != "" {
			t.Fatalf("status = %q, want the build output ignored", st)
		}
		e.assertRemoved(t, cc.Path, e.sweep(t))
	})

	t.Run("others", func(t *testing.T) {
		e, cc := sweepEnv(t)
		closeManual(t, e)
		slugDir := filepath.Dir(cc.Path)
		var siblings []string
		for _, name := range []string{"phase-" + itoa64(e.phase), "plan-" + itoa64(e.phase)} {
			p := filepath.Join(slugDir, name)
			e.repo.run("worktree", "add", "-q", "--detach", p, "main")
			siblings = append(siblings, p)
		}
		before := map[string][]string{}
		for _, p := range siblings {
			before[p] = listing(t, p)
		}

		e.assertRemoved(t, cc.Path, e.sweep(t))
		for _, p := range siblings {
			if after := listing(t, p); !slices.Equal(before[p], after) {
				t.Errorf("%s changed:\nbefore %v\nafter  %v", p, before[p], after)
			}
			listed, _, err := e.svc.checkListed(e.repo.dir, p)
			if err != nil || !listed {
				t.Errorf("worktree entry of %s: listed=%v err=%v, want listed", p, listed, err)
			}
		}
	})
}

func closeManual(t *testing.T, e *checkEnv) {
	t.Helper()
	mustExec(t, e.db, `UPDATE epic_phases SET criteria_manual_open=0 WHERE id=?`, e.phase)
}
