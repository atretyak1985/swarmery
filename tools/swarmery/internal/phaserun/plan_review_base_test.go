package phaserun

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// staleClone is a clone whose remote-tracking origin/main lags its remote: a
// commit lands on the remote's main after the clone, the way a phase PR merges on
// the forge minutes before the plan review starts.
func staleClone(t *testing.T) (clone planRepo, remoteTip string) {
	t.Helper()
	remote := planRepo{t: t, dir: t.TempDir()}
	remote.git("init", "-q", "-b", "main")
	remote.commitFile("README", "base\n", "base")
	clone = planRepo{t: t, dir: t.TempDir()}
	if out, err := exec.Command("git", "clone", "-q", remote.dir, clone.dir).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	remoteTip = remote.commitFile("web/accept.tsx", "export const accept = 1\n", "phase 2: merged on the forge")
	if got := clone.git("rev-parse", "origin/main"); got == remoteTip {
		t.Fatal("fixture: the clone already sees the remote tip")
	}
	return clone, remoteTip
}

// The plan review reads the integration base as the code every merged phase
// landed in. A phase merged on the remote after the last fetch must be in that
// base: integrationBase refreshes the remote-tracking ref before naming it.
func TestIntegrationBaseFetchesTheRemoteDefaultBranch(t *testing.T) {
	clone, remoteTip := staleClone(t)
	s := &Service{Git: worktree.ExecGit{}}

	base := s.integrationBase(clone.dir)
	if base == "" {
		t.Fatal("integrationBase = \"\", want a remote ref")
	}
	if got := clone.git("rev-parse", base); got != remoteTip {
		t.Fatalf("%s = %s after integrationBase, want the remote tip %s (stale ref reviewed)", base, got, remoteTip)
	}
}

// A fetch that fails (offline, remote gone) is not fatal: the review still runs
// on the last known remote ref rather than on the local branch.
func TestIntegrationBaseKeepsTheStaleRefWhenTheFetchFails(t *testing.T) {
	clone, _ := staleClone(t)
	clone.git("remote", "set-url", "origin", clone.dir+"/does-not-exist")
	before := clone.git("rev-parse", "origin/main")
	s := &Service{Git: worktree.ExecGit{}}

	base := s.integrationBase(clone.dir)
	if !strings.HasPrefix(base, "origin/") {
		t.Fatalf("integrationBase = %q, want the last known origin ref", base)
	}
	if got := clone.git("rev-parse", base); got != before {
		t.Fatalf("%s moved to %s on a failed fetch, want %s", base, got, before)
	}
}

// A repo without a remote has no integration base to refresh: "" as before.
func TestIntegrationBaseWithoutARemote(t *testing.T) {
	repo := newPlanRepo(t)
	s := &Service{Git: worktree.ExecGit{}}
	if base := s.integrationBase(repo.dir); base != "" {
		t.Fatalf("integrationBase = %q, want \"\" without a remote", base)
	}
}
