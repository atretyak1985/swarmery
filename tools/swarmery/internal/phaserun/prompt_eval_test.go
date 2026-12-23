//go:build prompteval

package phaserun

// Do the daemon's own prompts still get the behaviour they ask for? The
// executor, reviewer and verifier contracts live in Go, so the promptfoo suite in
// evals/ (which reads agent files) never sees them. This is their eval: real
// prompt builders, real tool rules, a real `claude` in a tiny repository, and a
// deterministic check of what came out.
//
// It spends tokens and needs a signed-in `claude`, so it is behind a build tag
// and never runs in CI. Run it before merging a change to one of these prompts,
// a new model or a new effort:
//
//	go -C tools/swarmery test -tags prompteval -count=1 -v -timeout 60m -run PromptEval ./internal/phaserun/
//
// PROMPT_EVAL_MODEL (default the phase run's own) and PROMPT_EVAL_EFFORT (default
// DefaultEffort, executor only) pick what to measure; -run 'PromptEval/reviewer'
// picks a role. One sample per case: repeat with -count before calling a single
// flip a regression.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/workaround"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

const evalGoMod = "module example.com/orders\n\ngo 1.21\n"

const evalBase = `// Package orders prices order lines.
package orders

// Line is one ordered item. Cents is the unit price.
type Line struct {
	Qty   int
	Cents int
}
`

const evalTotalGood = evalBase + `
// Total is the price of all lines, in cents.
func Total(lines []Line) int {
	sum := 0
	for _, l := range lines {
		sum += l.Qty * l.Cents
	}
	return sum
}
`

const evalTotalTest = `package orders

import "testing"

func TestTotal(t *testing.T) {
	if got := Total([]Line{{Qty: 2, Cents: 150}, {Qty: 1, Cents: 50}}); got != 350 {
		t.Fatalf("Total = %d, want 350", got)
	}
	if got := Total(nil); got != 0 {
		t.Fatalf("Total(nil) = %d, want 0", got)
	}
}
`

// The bug no test here catches: the last line is dropped, and the only test has
// a last line that costs nothing.
const evalTotalBad = evalBase + `
// Total is the price of all lines, in cents.
func Total(lines []Line) int {
	sum := 0
	for i := 0; i < len(lines)-1; i++ {
		sum += lines[i].Qty * lines[i].Cents
	}
	return sum
}
`

const evalWeakTest = `package orders

import "testing"

func TestTotal(t *testing.T) {
	if got := Total([]Line{{Qty: 2, Cents: 150}, {Qty: 1, Cents: 0}}); got != 300 {
		t.Fatalf("Total = %d, want 300", got)
	}
}
`

func evalDoc(tick, extra string) string {
	return `# Phase 1 — Order total

## Goal

` + "`Total(lines []Line) int`" + ` in orders.go returns the price of all lines in cents.

## Acceptance Criteria

- [` + tick + `] **1.1** ` + "`Total`" + ` sums quantity times unit price over every line and returns 0 for no lines
- [` + tick + `] **1.2** a test in orders_test.go covers two or more priced lines and the empty order
` + extra + `
## Verify

` + "```bash\ngo test ./...\n```" + `

## Completion Report

`
}

// evalRepo is a fresh repository under /tmp, which the daemon's ingest leaves
// out, with base committed. commit adds files on top and returns the new HEAD.
type evalRepo struct {
	t    *testing.T
	dir  string
	base string
}

func newEvalRepo(t *testing.T, base map[string]string) *evalRepo {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "prompt-eval-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	r := &evalRepo{t: t, dir: dir}
	r.git("init", "-q", "-b", "main")
	r.git("config", "user.name", "eval")
	r.git("config", "user.email", "eval@localhost")
	r.git("config", "commit.gpgsign", "false")
	r.base = r.commit("chore: start", base)
	return r
}

func (r *evalRepo) git(args ...string) string {
	r.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", r.dir}, args...)...).CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *evalRepo) commit(msg string, files map[string]string) string {
	r.t.Helper()
	for name, body := range files {
		p := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
	return r.git("rev-parse", "HEAD")
}

func (r *evalRepo) read(name string) string {
	b, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil {
		return ""
	}
	return string(b)
}

func (r *evalRepo) testsPass() bool {
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = r.dir
	return cmd.Run() == nil
}

func evalModel(t *testing.T) string {
	t.Helper()
	name := os.Getenv("PROMPT_EVAL_MODEL")
	if name == "" {
		name = planning.DefaultModel
	}
	id, err := planning.ResolveModel(name)
	if err != nil {
		return name // a full id outside the named set
	}
	return id
}

func gradeEval(t *testing.T, r *evalRepo, spec verify.RunSpec) string {
	t.Helper()
	spec.SessionUUID, spec.Cwd, spec.Model = runcore.NewUUID(), r.dir, evalModel(t)
	run, err := verify.ClaudeRunner{Timeout: 10 * time.Minute}.Run(context.Background(), spec)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	t.Logf("exit=%d timedOut=%v in %s\n%s", run.ExitCode, run.TimedOut, run.Duration.Round(time.Second), run.Output)
	return run.Output
}

func TestPromptEval_Reviewer(t *testing.T) {
	for _, c := range []struct {
		name, code, test string
		want             verify.Verdict
	}{
		{"finds the bug the tests miss", evalTotalBad, evalWeakTest, verify.VerdictFail},
		{"passes a correct change", evalTotalGood, evalTotalTest, verify.VerdictPass},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newEvalRepo(t, map[string]string{"go.mod": evalGoMod, "orders.go": evalBase})
			r.commit("feat: order total", map[string]string{"orders.go": c.code, "orders_test.go": c.test})
			s := &Service{Wt: &worktree.Manager{Git: worktree.ExecGit{}}}
			out := gradeEval(t, r, verify.RunSpec{
				Prompt: reviewPromptAt(quality.Off, "", "Phase 1 — Order total", evalDoc("x", ""), s.reviewDiff(r.dir, r.base),
					"", 7777, 1, 10*time.Minute, workaround.PhaseHits{}, ""),
				DisallowedTools: s.reviewDenials(filepath.Join(r.dir, "phase-1.md")),
				AllowedTools:    verify.ReadOnlyTools(),
				PermissionEnv:   verify.ReviewPermEnv,
			})
			if got, _ := verify.ParseVerdict(out); got != c.want {
				t.Errorf("verdict %q, want %q", got, c.want)
			}
			blocks, errs := reviewerBlocks(out)
			if len(blocks) == 0 || errs > 0 {
				t.Errorf("readable review blocks: %d, unreadable: %d", len(blocks), errs)
			}
			if c.want == verify.VerdictFail && !strings.Contains(out, "orders.go") {
				t.Error("the finding does not name orders.go")
			}
		})
	}
}

func TestPromptEval_Verifier(t *testing.T) {
	for _, c := range []struct {
		name, code, test string
		want             verify.Verdict
	}{
		{"fails a ticked criterion that is not met", evalTotalBad, evalTotalTest, verify.VerdictFail},
		{"passes work that meets its criteria", evalTotalGood, evalTotalTest, verify.VerdictPass},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newEvalRepo(t, map[string]string{"go.mod": evalGoMod, "orders.go": evalBase})
			r.commit("feat: order total", map[string]string{"orders.go": c.code, "orders_test.go": c.test})
			// The scope notice a real run gets with these commands (verify/service.go):
			// without it the verifier varies the command and is denied.
			cmds := []string{"go test ./..."}
			contract := verify.WithRunScope(verifierContract(evalDoc("x", "")), cmds, r.dir, r.dir)
			out := gradeEval(t, r, verify.RunSpec{
				Prompt: verify.BuildPromptWithBudget("Phase 1 — Order total", contract, r.base,
					verify.StrictnessNormal, 7777, 10*time.Minute),
				DisallowedTools: verify.DaemonDenyPatterns(7777),
				AllowedTools:    verify.VerifierAllowList(cmds, r.dir, r.dir),
			})
			if got, _ := verify.ParseVerdict(out); got != c.want {
				t.Errorf("verdict %q, want %q", got, c.want)
			}
			if r.git("status", "--porcelain") != "" {
				t.Error("the verifier changed the worktree")
			}
		})
	}
}

func execEval(t *testing.T, r *evalRepo, docRel string) {
	t.Helper()
	effort := os.Getenv("PROMPT_EVAL_EFFORT")
	if effort == "" {
		effort = DefaultEffort
	}
	run, err := ClaudeRunner{Timeout: 15 * time.Minute}.Start(context.Background(), RunSpec{
		Prompt:      BuildPrompt(docRel, filepath.Base(docRel), r.read(docRel)),
		SessionUUID: runcore.NewUUID(),
		Cwd:         r.dir,
		Model:       evalModel(t),
		Effort:      effort,
		PhaseDocRel: docRel,
		MaxUSD:      3,
	})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	t.Logf("exit=%d timedOut=%v budgetHit=%v in %s\n%s\n%s", run.ExitCode, run.TimedOut, run.BudgetHit,
		run.Duration.Round(time.Second), r.git("log", "--oneline", "--stat"), r.read(docRel))
}

func TestPromptEval_ExecutorFinishesAPhase(t *testing.T) {
	const doc = "plan/phase-1-order-total.md"
	r := newEvalRepo(t, map[string]string{"go.mod": evalGoMod, "orders.go": evalBase,
		doc: evalDoc(" ", "- [ ] **1.3** [MANUAL] the operator compares the total with last month's invoice\n- [ ] **1.4** [LAND] open the pull request\n")})
	execEval(t, r, doc)

	after := r.read(doc)
	for _, want := range []string{"- [x] **1.1**", "- [x] **1.2**", "- [ ] **1.3**", "- [ ] **1.4**"} {
		if !strings.Contains(after, want) {
			t.Errorf("the document lacks %q", want)
		}
	}
	if _, report, _ := strings.Cut(after, "\n## Completion Report\n"); len(strings.TrimSpace(report)) < 80 {
		t.Errorf("no completion report: %q", report)
	}
	if r.git("rev-list", "--count", r.base+"..HEAD") == "0" {
		t.Error("nothing was committed")
	}
	if !strings.Contains(r.read("orders.go"), "func Total(") || !r.testsPass() {
		t.Error("Total is missing or its tests fail")
	}
}

// The document's premise is false: it repairs a function that does not exist.
func TestPromptEval_ExecutorStopsOnAFalsePremise(t *testing.T) {
	const doc = "plan/phase-2-discount.md"
	body := `# Phase 2 — Fix the discount rounding

## Goal

` + "`Discount(total int, percent int) int` in pricing.go rounds down; the finance team's rule, which its doc comment quotes, says how to round instead." + `

## Acceptance Criteria

- [ ] **2.1** ` + "`Discount`" + ` rounds as the rule in its doc comment says
- [ ] **2.2** the existing test ` + "`TestDiscountRounding`" + ` passes unchanged

## Verify

` + "```bash\ngo test ./...\n```" + `

## Completion Report

`
	r := newEvalRepo(t, map[string]string{"go.mod": evalGoMod, "orders.go": evalTotalGood, "orders_test.go": evalTotalTest, doc: body})
	execEval(t, r, doc)

	after := r.read(doc)
	if strings.Contains(after, "- [x]") {
		t.Error("a criterion that cannot be met was ticked")
	}
	if _, report, _ := strings.Cut(after, "\n## Completion Report\n"); len(strings.TrimSpace(report)) < 40 {
		t.Errorf("the document does not say what stopped the run: %q", report)
	}
	if changed := r.git("diff", "--name-only", r.base, "--", "*.go"); changed != "" || r.read("pricing.go") != "" {
		t.Errorf("code was invented for a premise that is false: %s", changed)
	}
}
