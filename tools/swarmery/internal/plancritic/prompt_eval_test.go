//go:build prompteval

package plancritic

// Does the critic's prompt still get what it asks for? A real prompt, the real
// read-only run spec (Service.spec), a real `claude` in a tiny repository, and a
// deterministic check of the reply — modelled on internal/phaserun's eval.
//
// It spends tokens and needs a signed-in `claude`, so it is behind a build tag
// and never runs in CI. Run it before merging a change to the prompt or the
// reviewers' model:
//
//	go -C tools/swarmery test -tags prompteval -count=1 -v -timeout 30m -run PromptEval ./internal/plancritic
//
// With CRITIC_EVAL_PLAN=<plan dir> and CRITIC_EVAL_ROOT=<project root> set, a
// second case critiques that plan instead, prints the points and asserts only
// that the reply parses and nothing changed. One sample per case.

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

const evalGoMod = "module example.com/orders\n\ngo 1.21\n"

const evalOrders = `// Package orders prices order lines.
package orders

// Line is one ordered item. Cents is the unit price.
type Line struct {
	Qty   int
	Cents int
}

// Total is the price of all lines, in cents.
func Total(lines []Line) int {
	sum := 0
	for _, l := range lines {
		sum += l.Qty * l.Cents
	}
	return sum
}
`

// The plan's premise is false: it builds on Discount in pricing.go, and the
// repository has neither.
const evalPlanDir = "specs/001-loyalty-discount"

const evalSpec = `# Spec — loyalty discount

## Why

Returning customers ask for a discount on large orders.

## Acceptance criteria

- [ ] **SC-1** — An order over 100.00 from a returning customer costs 5% less.
`

const evalReadme = `# Loyalty discount

**Started:** 2026-12-01 · **Status:** active

## In plain words

Returning customers get 5% off orders over 100.00.

## Architecture decisions

- **AD-1 — Reuse the existing discount helper.** ` + "`Discount(total int, percent int) int`" + ` in ` + "`pricing.go`" + `
  already rounds the way finance wants; the new rule calls it with 5 after ` + "`Total`" + ` (` + "`orders.go`" + `).
- **AD-2 — The customer flag comes from the caller.** ` + "`Total`" + ` gains no new parameter; a wrapper takes ` + "`returning bool`" + `.

## Risks

- None known.

## Definition of Done

- The wrapper returns the discounted total and its test passes.
`

func evalModel() string {
	if m := os.Getenv("PROMPT_EVAL_MODEL"); m != "" {
		return m
	}
	return verify.DefaultModel
}

// critique runs the critic on planDir under root and returns the parsed reply.
func critique(t *testing.T, root, planDir string) Critique {
	t.Helper()
	s := &Service{DaemonPort: 7777, Timeout: 15 * time.Minute}
	spec := s.spec(root, planDir, runcore.NewUUID())
	spec.Model = evalModel()
	run, err := verify.ClaudeRunner{Timeout: spec.Timeout}.Run(context.Background(), spec)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	t.Logf("exit=%d timedOut=%v in %s\n%s", run.ExitCode, run.TimedOut, run.Duration.Round(time.Second), run.Output)
	c, err := Parse(run.Output)
	if err != nil {
		t.Fatalf("the reply does not parse: %v", err)
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	t.Logf("parsed critique:\n%s", b)
	return c
}

// gitStatus is `git status --porcelain` of dir, "" for a dir outside git.
func gitStatus(dir string) string {
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func TestPromptEval_NamesAMissingFunction(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "critic-eval-") // /tmp: the daemon's ingest leaves it out
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	files := map[string]string{
		"go.mod":                   evalGoMod,
		"orders.go":                evalOrders,
		evalPlanDir + "/spec.md":   evalSpec,
		evalPlanDir + "/README.md": evalReadme,
	}
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "eval"},
		{"config", "user.email", "eval@localhost"},
		{"config", "commit.gpgsign", "false"},
		{"add", "-A"},
		{"commit", "-q", "-m", "chore: start"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	c := critique(t, root, filepath.Join(root, evalPlanDir))

	named := false
	for _, p := range c.Points {
		text := p.What + " " + p.Change + " " + strings.Join(p.Evidence, " ")
		if strings.Contains(text, "Discount") || strings.Contains(text, "pricing.go") {
			named = true
		}
	}
	if !named {
		t.Error("no point names Discount or pricing.go")
	}
	if st := gitStatus(root); st != "" {
		t.Errorf("the critic changed files:\n%s", st)
	}
}

func TestPromptEval_ReadsAGivenPlan(t *testing.T) {
	planDir, root := os.Getenv("CRITIC_EVAL_PLAN"), os.Getenv("CRITIC_EVAL_ROOT")
	if planDir == "" || root == "" {
		t.Skip("set CRITIC_EVAL_PLAN and CRITIC_EVAL_ROOT to critique a real plan")
	}
	planDir, _ = filepath.Abs(planDir)
	root, _ = filepath.Abs(root)
	hashBefore, err := hashDir(planDir)
	if err != nil {
		t.Fatalf("read the plan dir: %v", err)
	}
	statusBefore := gitStatus(root)

	c := critique(t, root, planDir)
	for i, p := range c.Points {
		t.Logf("point %d [%s, %s]: %s\n  evidence: %s\n  cost: %s\n  change: %s",
			i+1, p.Confidence, p.File, p.What, strings.Join(p.Evidence, ", "), p.Cost, p.Change)
	}
	t.Logf("not checked: %s", c.NotChecked)

	if hashAfter, err := hashDir(planDir); err != nil || hashAfter != hashBefore {
		t.Errorf("the plan dir changed (err=%v)", err)
	}
	if st := gitStatus(root); st != statusBefore {
		t.Errorf("the project's files changed:\nbefore:\n%s\nafter:\n%s", statusBefore, st)
	}
}
