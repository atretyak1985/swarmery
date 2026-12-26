package phaserun

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wtjanitor"
)

// The check checkout of plan 102: one detached, locked worktree per phase that
// holds the code the phase's [MANUAL] checks need. Real git, temp directories
// only — the operator's checkout (repo), a bare remote, and a second clone
// (other) that stands in for the forge and the other machines pushing to it.

type checkEnv struct {
	repo   *tempRepo
	other  *tempRepo
	remote string
	db     *sql.DB
	phase  int64
	branch string
	svc    *Service
	mgr    *worktree.Manager
}

func newCheckEnv(t *testing.T) *checkEnv {
	t.Helper()
	repo := newTempRepo(t)
	remote := t.TempDir()
	repo.runIn(remote, "init", "-q", "--bare", "-b", "main")
	repo.run("remote", "add", "origin", remote)
	repo.run("push", "-q", "origin", "main")
	repo.run("remote", "set-head", "origin", "main")

	otherDir := filepath.Join(t.TempDir(), "other")
	repo.runIn(filepath.Dir(otherDir), "clone", "-q", remote, otherDir)
	// n starts far from repo's, so the two clones never add the same file name.
	other := &tempRepo{t: t, dir: otherDir, git: repo.git, n: 1000}
	other.run("config", "user.email", "other@example.com")
	other.run("config", "user.name", "Other")
	other.run("config", "commit.gpgsign", "false")

	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE projects SET path=? WHERE id=1`, repo.dir)
	branch := runcore.PhaseBranch(p1)
	mustExec(t, db, `UPDATE epic_phases SET run_branch=? WHERE id=?`, branch, p1)

	mgr := &worktree.Manager{Git: repo.git, Root: filepath.Join(t.TempDir(), "wts")}
	svc := newTestService(db, &stubRunner{}, &stubWt{})
	svc.Wt = mgr
	svc.Git = repo.git
	return &checkEnv{repo: repo, other: other, remote: remote, db: db, phase: p1, branch: branch, svc: svc, mgr: mgr}
}

// remoteRunBranch: another machine pushes the run branch with one commit; the
// operator's repository has never seen it. Returns its tip.
func (e *checkEnv) remoteRunBranch(t *testing.T) string {
	t.Helper()
	e.other.run("checkout", "-q", "-b", e.branch, "main")
	tip := e.other.commit("phase work, pushed from elsewhere")
	e.other.run("push", "-q", "origin", e.branch)
	e.other.run("checkout", "-q", "main")
	return tip
}

// pushOnRemoteBranch adds one commit to the remote run branch from the other
// clone and returns its tip.
func (e *checkEnv) pushOnRemoteBranch(t *testing.T) string {
	t.Helper()
	e.other.run("fetch", "-q", "origin")
	e.other.run("checkout", "-q", "-B", e.branch, "origin/"+e.branch)
	tip := e.other.commit("more phase work, pushed from elsewhere")
	e.other.run("push", "-q", "origin", e.branch)
	e.other.run("checkout", "-q", "main")
	return tip
}

// advanceRemoteMain lands one unrelated commit on the remote's main.
func (e *checkEnv) advanceRemoteMain(t *testing.T) string {
	t.Helper()
	e.other.run("checkout", "-q", "main")
	e.other.run("pull", "-q", "--ff-only", "origin", "main")
	tip := e.other.commit("somebody else's change on main")
	e.other.run("push", "-q", "origin", "main")
	return tip
}

// localPushedRunBranch: the operator's repository holds the run branch with one
// commit, pushed. Returns its tip; the operator stays on main.
func (e *checkEnv) localPushedRunBranch(t *testing.T) string {
	t.Helper()
	e.repo.run("checkout", "-q", "-b", e.branch, "main")
	tip := e.repo.commit("phase work")
	e.repo.run("push", "-q", "origin", e.branch)
	e.repo.run("checkout", "-q", "main")
	return tip
}

func (e *checkEnv) prepare(t *testing.T) CheckCheckout {
	t.Helper()
	cc, err := e.svc.PrepareCheckCheckout(e.phase)
	if err != nil {
		t.Fatalf("PrepareCheckCheckout: %v", err)
	}
	return cc
}

func headIn(t *testing.T, r *tempRepo, dir string) string {
	t.Helper()
	return strings.TrimSpace(r.runIn(dir, "rev-parse", "HEAD"))
}

func TestCheckCheckout(t *testing.T) {
	// SC-1: the daemon picks the commit (AD-2) — the run branch while the phase
	// is unmerged, the default branch once it is merged or never ran.
	t.Run("ref", func(t *testing.T) {
		t.Run("unmerged run branch", func(t *testing.T) {
			e := newCheckEnv(t)
			tip := e.remoteRunBranch(t)

			before, err := e.svc.CheckCheckout(e.phase)
			if err != nil || before.Exists {
				t.Fatalf("CheckCheckout before = %+v, %v; want exists=false", before, err)
			}
			cc := e.prepare(t)
			if !cc.Exists || cc.RefKind != CheckRefRunBranch || cc.Commit != tip || !cc.Fetched {
				t.Errorf("prepared = %+v, want run-branch at %s, fetched", cc, tip)
			}
			if cc.Ref != "origin/"+e.branch {
				t.Errorf("ref = %q, want origin/%s", cc.Ref, e.branch)
			}
			if cc.Subject != "phase work, pushed from elsewhere" {
				t.Errorf("subject = %q", cc.Subject)
			}
			want, _ := e.mgr.Path("p", "check-"+itoa64(e.phase))
			if !sameWorktreeDir(cc.Path, want) || !sameWorktreeDir(cc.RepoRoot, e.repo.dir) {
				t.Errorf("path/repoRoot = %q/%q, want %q/%q", cc.Path, cc.RepoRoot, want, e.repo.dir)
			}
			if got := headIn(t, e.repo, cc.Path); got != tip {
				t.Errorf("checkout HEAD = %s, want %s", got, tip)
			}
			if out, err := e.repo.git.Run(cc.Path, "symbolic-ref", "-q", "HEAD"); err == nil {
				t.Errorf("checkout is on a branch (%s), want detached", strings.TrimSpace(out))
			}
			if got := e.repo.tip(CheckCheckoutRef(e.phase)); got != tip {
				t.Errorf("%s = %s, want %s", CheckCheckoutRef(e.phase), got, tip)
			}
			if list := e.repo.run("worktree", "list", "--porcelain"); !strings.Contains(list, "locked swarmery manual check") {
				t.Errorf("checkout not locked with the reason:\n%s", list)
			}
			// No branch created anywhere.
			if out, _ := e.repo.git.Run(e.repo.dir, "rev-parse", "--verify", "-q", "refs/heads/"+e.branch); strings.TrimSpace(out) != "" {
				t.Errorf("a local run branch was created at %s", out)
			}

			got, err := e.svc.CheckCheckout(e.phase)
			if err != nil {
				t.Fatalf("CheckCheckout: %v", err)
			}
			if !got.Exists || got.Commit != tip || got.RefKind != CheckRefRunBranch || !sameWorktreeDir(got.Path, cc.Path) || len(got.DirtyFiles) != 0 {
				t.Errorf("described = %+v, want the prepared checkout", got)
			}
		})

		t.Run("merged by landing_state", func(t *testing.T) {
			e := newCheckEnv(t)
			e.localPushedRunBranch(t)
			mustExec(t, e.db, `UPDATE epic_phases SET landing_state='merged' WHERE id=?`, e.phase)
			mainTip := e.advanceRemoteMain(t)

			cc := e.prepare(t)
			if cc.RefKind != CheckRefDefaultBranch || cc.Commit != mainTip || cc.Ref != "origin/main" || !cc.Fetched {
				t.Errorf("prepared = %+v, want default-branch origin/main at %s", cc, mainTip)
			}
		})

		t.Run("squash-merged but not recorded", func(t *testing.T) {
			e := newCheckEnv(t)
			e.localPushedRunBranch(t)
			e.other.run("fetch", "-q", "origin")
			e.other.run("merge", "-q", "--squash", "origin/"+e.branch)
			e.other.run("commit", "-q", "-m", "phase work (squashed)")
			e.other.run("push", "-q", "origin", "main")
			mainTip := e.other.tip("HEAD")

			cc := e.prepare(t)
			if cc.RefKind != CheckRefDefaultBranch || cc.Commit != mainTip {
				t.Errorf("prepared = %+v, want default-branch at the squash %s", cc, mainTip)
			}
		})

		t.Run("no run branch", func(t *testing.T) {
			e := newCheckEnv(t)
			mustExec(t, e.db, `UPDATE epic_phases SET run_branch=NULL WHERE id=?`, e.phase)
			mainTip := e.advanceRemoteMain(t)

			cc := e.prepare(t)
			if cc.RefKind != CheckRefDefaultBranch || cc.Commit != mainTip || cc.Ref != "origin/main" {
				t.Errorf("prepared = %+v, want default-branch origin/main at %s", cc, mainTip)
			}
		})

		t.Run("local branch ahead of the remote", func(t *testing.T) {
			e := newCheckEnv(t)
			e.localPushedRunBranch(t)
			e.repo.run("checkout", "-q", e.branch)
			ahead := e.repo.commit("not pushed yet")
			e.repo.run("checkout", "-q", "main")

			cc := e.prepare(t)
			if cc.RefKind != CheckRefRunBranch || cc.Commit != ahead || cc.Ref != e.branch {
				t.Errorf("prepared = %+v, want run-branch %s at the local tip %s", cc, e.branch, ahead)
			}
		})

		t.Run("diverged branches", func(t *testing.T) {
			e := newCheckEnv(t)
			e.localPushedRunBranch(t)
			e.repo.run("checkout", "-q", e.branch)
			local := e.repo.commit("local only")
			e.repo.run("checkout", "-q", "main")
			remoteTip := e.pushOnRemoteBranch(t)

			cc := e.prepare(t)
			if cc.RefKind != CheckRefRunBranch || cc.Commit != remoteTip || cc.Ref != "origin/"+e.branch {
				t.Errorf("prepared = %+v, want the remote tip %s (local %s), what the PR merges", cc, remoteTip, local)
			}
		})
	})

	// SC-2: preparing never touches the operator's checkout.
	t.Run("operator_untouched", func(t *testing.T) {
		e := newCheckEnv(t)
		e.remoteRunBranch(t)
		e.repo.run("checkout", "-q", "-b", "operator-feature")
		mustWriteDoc(t, filepath.Join(e.repo.dir, "f1.txt"), "an edit the operator has not committed\n")
		mustWriteDoc(t, filepath.Join(e.repo.dir, "scratch.txt"), "untracked\n")
		snapshot := func() [4]string {
			body, _ := os.ReadFile(filepath.Join(e.repo.dir, "f1.txt"))
			return [4]string{
				e.repo.tip("HEAD"),
				strings.TrimSpace(e.repo.run("symbolic-ref", "--short", "HEAD")),
				e.repo.run("status", "--porcelain"),
				string(body),
			}
		}
		before := snapshot()
		e.prepare(t)
		if after := snapshot(); after != before {
			t.Errorf("operator checkout changed:\nbefore %q\nafter  %q", before, after)
		}
	})

	// SC-2: an unreachable remote is not an error — the last known commit, and
	// the answer says it did not fetch.
	t.Run("offline", func(t *testing.T) {
		t.Run("unreachable remote", func(t *testing.T) {
			e := newCheckEnv(t)
			known := e.remoteRunBranch(t)
			e.repo.run("fetch", "-q", "origin")
			e.pushOnRemoteBranch(t)
			e.repo.run("remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))

			cc := e.prepare(t)
			if cc.Fetched || cc.Commit != known || cc.RefKind != CheckRefRunBranch {
				t.Errorf("prepared = %+v, want fetched=false at the last known %s", cc, known)
			}
		})
		t.Run("no remote", func(t *testing.T) {
			e := newCheckEnv(t)
			mustExec(t, e.db, `UPDATE epic_phases SET run_branch=NULL WHERE id=?`, e.phase)
			e.repo.run("remote", "remove", "origin")
			tip := e.repo.tip("main")

			cc := e.prepare(t)
			if cc.Fetched || cc.Commit != tip || cc.RefKind != CheckRefDefaultBranch || cc.Ref != "main" {
				t.Errorf("prepared = %+v, want default-branch main at %s, fetched=false", cc, tip)
			}
		})
	})

	// SC-3: preparing again moves a clean checkout; work made there refuses and
	// nothing changes.
	t.Run("update", func(t *testing.T) {
		t.Run("clean moves to the new tip", func(t *testing.T) {
			e := newCheckEnv(t)
			e.remoteRunBranch(t)
			first := e.prepare(t)
			newTip := e.pushOnRemoteBranch(t)

			cc := e.prepare(t)
			if cc.Commit != newTip || !sameWorktreeDir(cc.Path, first.Path) {
				t.Errorf("prepared again = %+v, want %s at %s", cc, newTip, first.Path)
			}
			if got := headIn(t, e.repo, cc.Path); got != newTip {
				t.Errorf("checkout HEAD = %s, want %s", got, newTip)
			}
			if got := e.repo.tip(CheckCheckoutRef(e.phase)); got != newTip {
				t.Errorf("recorded ref = %s, want %s", got, newTip)
			}
		})

		refuses := func(t *testing.T, name string, work func(e *checkEnv, path string), wantDirty string) {
			t.Run(name, func(t *testing.T) {
				e := newCheckEnv(t)
				e.remoteRunBranch(t)
				first := e.prepare(t)
				work(e, first.Path)
				head := headIn(t, e.repo, first.Path)
				status := e.repo.runIn(first.Path, "status", "--porcelain", "--untracked-files=all")
				f1, _ := os.ReadFile(filepath.Join(first.Path, "f1.txt"))
				e.pushOnRemoteBranch(t)

				_, err := e.svc.PrepareCheckCheckout(e.phase)
				if wantDirty == "" {
					if !errors.Is(err, ErrCheckCheckoutMoved) {
						t.Fatalf("err = %v, want ErrCheckCheckoutMoved", err)
					}
				} else {
					var dirty *CheckCheckoutDirtyError
					if !errors.Is(err, ErrCheckCheckoutDirty) || !errors.As(err, &dirty) {
						t.Fatalf("err = %v, want a *CheckCheckoutDirtyError", err)
					}
					if !slices.Contains(dirty.Files, wantDirty) {
						t.Errorf("files = %v, want %s among them", dirty.Files, wantDirty)
					}
					got, gErr := e.svc.CheckCheckout(e.phase)
					if gErr != nil || !slices.Contains(got.DirtyFiles, wantDirty) {
						t.Errorf("described = %+v, %v; want dirtyFiles with %s", got, gErr, wantDirty)
					}
				}
				if got := headIn(t, e.repo, first.Path); got != head {
					t.Errorf("HEAD moved %s → %s", head, got)
				}
				if got := e.repo.runIn(first.Path, "status", "--porcelain", "--untracked-files=all"); got != status {
					t.Errorf("status changed:\n%s\n→\n%s", status, got)
				}
				if got, _ := os.ReadFile(filepath.Join(first.Path, "f1.txt")); string(got) != string(f1) {
					t.Errorf("f1.txt changed: %q → %q", f1, got)
				}
			})
		}
		refuses(t, "edited file", func(e *checkEnv, path string) {
			mustWriteDoc(t, filepath.Join(path, "f1.txt"), "edited during the check\n")
		}, "f1.txt")
		refuses(t, "untracked file", func(e *checkEnv, path string) {
			mustWriteDoc(t, filepath.Join(path, "notes.txt"), "the operator's notes\n")
		}, "notes.txt")
		refuses(t, "commit made there", func(e *checkEnv, path string) {
			e.repo.commitIn(path, "a fix made during the check")
		}, "")
	})

	// AD-4: the janitor's classifier leaves the prepared checkout alone.
	t.Run("janitor", func(t *testing.T) {
		e := newCheckEnv(t)
		e.remoteRunBranch(t)
		cc := e.prepare(t)
		wts, err := wtjanitor.RepoGit{}.List(e.repo.dir)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		idx := slices.IndexFunc(wts, func(w wtjanitor.Worktree) bool { return sameWorktreeDir(w.Path, cc.Path) })
		if idx < 0 {
			t.Fatalf("prepared checkout %s not listed: %+v", cc.Path, wts)
		}
		d, err := wtjanitor.Classify(e.repo.dir, wts[idx], wtjanitor.RepoGit{}, time.Now().Add(24*time.Hour), time.Minute)
		if err != nil || d.Verdict != wtjanitor.VerdictSkip {
			t.Errorf("Classify = %+v, %v; want skip", d, err)
		}
	})

	t.Run("foreign directory", func(t *testing.T) {
		e := newCheckEnv(t)
		path, _ := e.mgr.Path("p", "check-"+itoa64(e.phase))
		mustWriteDoc(t, filepath.Join(path, "keep.txt"), "not git's\n")
		if _, err := e.svc.PrepareCheckCheckout(e.phase); err == nil {
			t.Fatal("prepared over a directory that is not a worktree of the repository")
		}
		if b, err := os.ReadFile(filepath.Join(path, "keep.txt")); err != nil || string(b) != "not git's\n" {
			t.Errorf("the foreign directory was touched: %q, %v", b, err)
		}
	})

	t.Run("unknown phase", func(t *testing.T) {
		e := newCheckEnv(t)
		if _, err := e.svc.PrepareCheckCheckout(987654); !errors.Is(err, ErrPhaseNotFound) {
			t.Errorf("prepare: err = %v, want ErrPhaseNotFound", err)
		}
		if _, err := e.svc.CheckCheckout(987654); !errors.Is(err, ErrPhaseNotFound) {
			t.Errorf("describe: err = %v, want ErrPhaseNotFound", err)
		}
	})
}
