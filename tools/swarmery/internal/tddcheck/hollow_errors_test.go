package tddcheck

import (
	"errors"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// patchFailGit fails only the hollow check's own patch reads (`-U0`) of one
// subcommand, so the older checks' git reads still succeed and the hollow
// error path is the one reached.
type patchFailGit struct {
	real Git
	sub  string
	hits int
}

func (g *patchFailGit) Run(dir string, args ...string) (string, error) {
	joined := " " + strings.Join(args, " ") + " "
	if strings.Contains(joined, " "+g.sub+" ") && strings.Contains(joined, " -U0 ") {
		g.hits++
		return "", errors.New("git " + g.sub + ": simulated failure")
	}
	return g.real.Run(dir, args...)
}

// The hollow check's two git reads failing are errors — not a pass, not a
// finding — and each carries a Fix.
func TestHollowGitReadFailureIsAnErrorWithFix(t *testing.T) {
	for _, sub := range []string{"show", "diff"} {
		t.Run(sub, func(t *testing.T) {
			f := newFixture(t)
			write(t, f.root, "internal/app/app_test.go", goTestWithAssert)
			commitAll(t, f.root, "test: red")
			greenRun(t, f, map[string]string{"internal/app/total.go": "package app\n"})

			e := &stagedExec{red: 1, green: 0, redOut: "FAIL", greenOut: "ok"}
			bad := &patchFailGit{real: worktree.ExecGit{}, sub: sub}
			r := &Runner{Git: bad, Exec: e.exec, TmpRoot: t.TempDir()}
			v := r.Check(t.Context(), Request{RepoRoot: f.root, Base: f.base, Head: "run",
				Suites: []Suite{goSuite()}, Quality: "standard"})
			if bad.hits == 0 {
				t.Fatalf("the hollow %s read was never provoked", sub)
			}
			if v.Pass || v.Verdict != VerdictError || v.Class != ClassBlocked || v.Fix == "" {
				t.Fatalf("verdict = %+v, want error/blocked with a Fix", v)
			}
		})
	}
}

// A patch line that starts with `+++` inside a hunk is content, not a header.
func TestParseUnifiedZeroReadsHunkContentByCount(t *testing.T) {
	patch := "diff --git a/x_test.go b/x_test.go\n--- a/x_test.go\n+++ b/x_test.go\n@@ -3,0 +4,2 @@\n+++counter\n+t.Skip()\n" +
		"diff --git a/go.mod b/go.mod\ndeleted file mode 100644\n--- a/go.mod\n+++ /dev/null\n@@ -1 +0,0 @@\n-module x\n"
	p := parseUnifiedZero(patch)
	if len(p.order) != 2 || p.order[0] != "x_test.go" || p.order[1] != "go.mod" {
		t.Fatalf("files = %v, want x_test.go and the deleted go.mod", p.order)
	}
	got := p.added["x_test.go"]
	if len(got) != 2 || got[0].text != "++counter" || got[0].line != 4 || got[1].line != 5 {
		t.Fatalf("added = %+v", got)
	}
}
