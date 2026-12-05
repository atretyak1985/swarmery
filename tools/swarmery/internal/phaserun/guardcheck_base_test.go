package phaserun

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The guard check diffs from where the branch left the default branch, not from
// the run's recorded start point: a run that only caught up with origin/<default>
// brought other people's protected edits with it, and those are not its work.

const baseGuardDoc = "# Phase\n\n## Guard\n\n```yaml\nkind: guard\nprotected_paths:\n" +
	"  - \".github/workflows/*.yml\"\nstop_if:\n  - protected path\n```\n"

const protectedWorkflow = ".github/workflows/x.yml"

// defaultMoved is a repo whose run started at A on main, after which main moved
// on by B and C — both editing a protected workflow — and origin/main points at
// C. The run branch is checked out and fast-forwarded to C.
type defaultMoved struct {
	*tempRepo
	a, c string
}

func newDefaultMoved(t *testing.T) *defaultMoved {
	t.Helper()
	r := newTempRepo(t)
	if err := os.WriteFile(filepath.Join(r.dir, ".gitignore"), []byte(".swarmery/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.run("add", ".gitignore")
	r.run("commit", "-q", "-m", "A")
	a := r.tip("HEAD")
	r.run("branch", "swarm/phase-1", a)
	d := &defaultMoved{tempRepo: r, a: a}
	d.editWorkflow("B")
	d.editWorkflow("C")
	d.c = r.tip("HEAD")
	r.run("update-ref", "refs/remotes/origin/main", d.c)
	r.run("checkout", "-q", "swarm/phase-1")
	r.run("merge", "-q", "--ff-only", "main")
	return d
}

func (d *defaultMoved) editWorkflow(msg string) {
	d.t.Helper()
	p := filepath.Join(d.dir, filepath.FromSlash(protectedWorkflow))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		d.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("name: "+msg+"\n"), 0o644); err != nil {
		d.t.Fatal(err)
	}
	d.run("add", protectedWorkflow)
	d.run("commit", "-q", "-m", msg)
}

func (d *defaultMoved) check(def string) GuardResult {
	return GuardCheck(worktree.ExecGit{}, GuardInput{LentDoc: baseGuardDoc, Worktree: d.dir, Base: d.a, Default: def})
}

func writeGuardLog(t *testing.T, dir, body string) {
	t.Helper()
	p := filepath.Join(dir, GuardLogRel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGuardCheck_BranchEqualToDefault_NoChanges(t *testing.T) {
	d := newDefaultMoved(t)
	res := d.check("origin/main")
	if len(res.ProtectedChanged) != 0 || res.DiffError != "" {
		t.Fatalf("ProtectedChanged = %q (diff error %q), want none", res.ProtectedChanged, res.DiffError)
	}
	if res.Actionable() {
		t.Fatalf("a branch equal to origin/main is actionable: %+v", res)
	}
	if res.Base != d.c {
		t.Fatalf("Base = %q, want the merge-base %q", res.Base, d.c)
	}
}

func TestGuardCheck_RealProtectedEdit_StillFlagged(t *testing.T) {
	d := newDefaultMoved(t)
	d.editWorkflow("D: the run's own edit")
	res := d.check("origin/main")
	if want := []string{protectedWorkflow}; !reflect.DeepEqual(res.ProtectedChanged, want) {
		t.Fatalf("ProtectedChanged = %q, want %q (diff error %q)", res.ProtectedChanged, want, res.DiffError)
	}
	if !res.Actionable() {
		t.Fatalf("a real protected edit is not actionable: %+v", res)
	}
	if res.Base != d.c {
		t.Fatalf("Base = %q, want the merge-base %q", res.Base, d.c)
	}
}

func TestGuardCheck_RefusedAttemptsOnly_NotActionable(t *testing.T) {
	d := newDefaultMoved(t)
	var log strings.Builder
	for range 5 {
		log.WriteString("2026-12-04T21:00:00Z\tEdit\tsrc/lib/analyzer/tenses.ts\tprotected \"src/lib/**\"\n")
	}
	writeGuardLog(t, d.dir, log.String())
	res := d.check("origin/main")
	if len(res.ProtectedChanged) != 0 || res.GuardBlocksTotal != 5 {
		t.Fatalf("ProtectedChanged = %q, GuardBlocksTotal = %d", res.ProtectedChanged, res.GuardBlocksTotal)
	}
	if res.Actionable() {
		t.Fatalf("refusals without a change are actionable: %+v", res)
	}
	if !res.HasFindings() {
		t.Fatalf("refusals vanished from the findings: %+v", res)
	}
	if s := res.Summary(); !strings.Contains(s, "refused 5 attempts") || !strings.Contains(s, "src/lib/analyzer/tenses.ts") {
		t.Fatalf("Summary = %q", s)
	}
}

func TestGuardCheck_MalformedLogLine_Actionable(t *testing.T) {
	d := newDefaultMoved(t)
	writeGuardLog(t, d.dir, "not a guard log line\n")
	res := d.check("origin/main")
	if res.MalformedLogLines != 1 || len(res.ProtectedChanged) != 0 {
		t.Fatalf("MalformedLogLines = %d, ProtectedChanged = %q", res.MalformedLogLines, res.ProtectedChanged)
	}
	if !res.Actionable() {
		t.Fatalf("a malformed guard.log line is not actionable: %+v", res)
	}
}

func TestGuardCheck_NoDefault_FallsBackToBase(t *testing.T) {
	d := newDefaultMoved(t)
	for _, def := range []string{"", "origin/no-such-branch"} {
		res := d.check(def)
		if want := []string{protectedWorkflow}; !reflect.DeepEqual(res.ProtectedChanged, want) {
			t.Fatalf("Default=%q: ProtectedChanged = %q, want %q (diff error %q)", def, res.ProtectedChanged, want, res.DiffError)
		}
		if res.Base != d.a {
			t.Fatalf("Default=%q: Base = %q, want the run base %q", def, res.Base, d.a)
		}
	}
}

// A stacked phase starts from its dependency's tip, which is not in main yet.
// The merge-base with origin/main is then the dependency's fork point, so a diff
// from it would charge the dependency's protected edits to this run. The run's
// own start point stays the base whenever it is not behind that merge-base.
func TestGuardCheck_StackedOnDependency_DependencyEditsNotCharged(t *testing.T) {
	r := newTempRepo(t)
	if err := os.WriteFile(filepath.Join(r.dir, ".gitignore"), []byte(".swarmery/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.run("add", ".gitignore")
	r.run("commit", "-q", "-m", "A")
	a := r.tip("HEAD")
	r.run("update-ref", "refs/remotes/origin/main", a)
	r.run("checkout", "-q", "-b", "swarm/dep", a)
	d := &defaultMoved{tempRepo: r, a: a}
	d.editWorkflow("dependency edits the workflow")
	depTip := r.tip("HEAD")
	r.run("checkout", "-q", "-b", "swarm/phase-2", depTip)
	if err := os.WriteFile(filepath.Join(r.dir, "own.txt"), []byte("own\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.run("add", "own.txt")
	r.run("commit", "-q", "-m", "the run's own unprotected work")

	res := GuardCheck(worktree.ExecGit{}, GuardInput{LentDoc: baseGuardDoc, Worktree: r.dir, Base: depTip, Default: "origin/main"})
	if len(res.ProtectedChanged) != 0 || res.DiffError != "" {
		t.Fatalf("ProtectedChanged = %q (diff error %q), want none: the dependency's edit is not this run's", res.ProtectedChanged, res.DiffError)
	}
	if res.Actionable() {
		t.Fatalf("a stacked run with no protected edit of its own is actionable: %+v", res)
	}
	if res.Base != depTip {
		t.Fatalf("Base = %q, want the dependency tip %q", res.Base, depTip)
	}

	// Its own protected edit on top of the dependency is still caught.
	d.editWorkflow("the run's own workflow edit")
	res = GuardCheck(worktree.ExecGit{}, GuardInput{LentDoc: baseGuardDoc, Worktree: r.dir, Base: depTip, Default: "origin/main"})
	if want := []string{protectedWorkflow}; !reflect.DeepEqual(res.ProtectedChanged, want) {
		t.Fatalf("ProtectedChanged = %q, want %q (diff error %q)", res.ProtectedChanged, want, res.DiffError)
	}
}

func TestGuardCheck_EmptyBase_UsesMergeBase(t *testing.T) {
	d := newDefaultMoved(t)
	res := GuardCheck(worktree.ExecGit{}, GuardInput{LentDoc: baseGuardDoc, Worktree: d.dir, Default: "origin/main"})
	if res.Base != d.c || len(res.ProtectedChanged) != 0 {
		t.Fatalf("Base = %q, ProtectedChanged = %q; want the merge-base %q and no changes", res.Base, res.ProtectedChanged, d.c)
	}
}

func TestDefaultRef(t *testing.T) {
	r := newTempRepo(t)
	s := &Service{Git: worktree.ExecGit{}}
	// No origin at all: the checked-out branch.
	if got := s.defaultRef(r.dir); got != "main" {
		t.Fatalf("no origin: defaultRef = %q, want main", got)
	}
	// origin/<checked-out branch> exists, origin/HEAD does not.
	r.run("update-ref", "refs/remotes/origin/main", r.tip("HEAD"))
	if got := s.defaultRef(r.dir); got != "origin/main" {
		t.Fatalf("origin/main only: defaultRef = %q, want origin/main", got)
	}
	// origin/HEAD names the remote's default, whatever is checked out.
	r.run("update-ref", "refs/remotes/origin/trunk", r.tip("HEAD"))
	r.run("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
	r.run("checkout", "-q", "-b", "feature")
	if got := s.defaultRef(r.dir); got != "origin/trunk" {
		t.Fatalf("origin/HEAD: defaultRef = %q, want origin/trunk", got)
	}
	if got := (&Service{}).defaultRef(r.dir); got != "" {
		t.Fatalf("no Git seam: defaultRef = %q, want empty", got)
	}
}
