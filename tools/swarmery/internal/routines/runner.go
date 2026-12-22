package routines

import (
	"bytes"
	"context"
	"os"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudebin"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// permEnv is this spawn site's --permission-mode knob (internal/claudeflags owns
// the resolution and the "off" escape hatch). An ai-prompt step is operator
// authored and routinely asks for files — refreshed docs, a written report — and
// a headless run without the flag can write NOTHING, not even inside its own
// cwd, while still exiting 0. The routine would then report success over an
// artifact that was never created.
const permEnv = "SWARMERY_ROUTINES_PERMISSION_MODE"

// effortEnv is this spawn site's --effort knob; internal/claudeflags owns the
// resolution, the validation and the "off" escape hatch.
const effortEnv = "SWARMERY_ROUTINES_EFFORT"

// DefaultEffort pins how hard an ai-prompt step thinks when the step names no
// depth. A routine is a scheduled chore against a prompt its author already
// narrowed — refresh a doc, sweep a list, write a short report — so medium is
// the fit; the unpinned alternative is the CLI's xhigh, paid on every tick of
// every routine on the machine. Phase 7 re-measures it.
const DefaultEffort = "medium"

// DefaultModel pins an ai-prompt step that declares no `model:` of its own.
// Before this, such a step passed NO --model — which does not mean "a house
// default" but the ACCOUNT default, Fable here, at roughly twice the Opus
// price. Scheduled work is exactly where that silently compounds.
const DefaultModel = "claude-sonnet-5-6"

// Runner is the ai-prompt boundary: it spawns one headless `claude -p` run in
// the given cwd and returns raw stdout. Mocked in every test — no real claude
// invocation outside production (mirrors improve.Runner / dispatch.Runner).
type Runner interface {
	Run(ctx context.Context, cwd, prompt, model string) (string, error)
}

// GrantedRunner is a Runner that can also tell the session its budget. An
// ai-prompt step's session stays OUTSIDE the resource pool (D-1,
// three-engines-inherit) but is told the "default" profile's budget through an
// unpooled grant; the executor hands it over through RunGranted when the runner
// implements this, and falls back to Run (no budget) when it does not — every
// test stub keeps compiling and behaving exactly as before. A nil grant is Run.
type GrantedRunner interface {
	Runner
	RunGranted(ctx context.Context, cwd, prompt, model string, grant *runcore.Grant) (string, error)
}

// TaskCreator is the create-task boundary: it inserts a board task (source=
// 'queue') and returns its external card id. Injected from the api/cmd layer so
// board semantics — external-id minting, column validation, task_updated WS
// publish, dispatcher poke — stay in one place (the api package) and this
// package never imports it (no cycle). Nil is tolerated (create-task steps then
// fail with a clear error rather than panicking).
type TaskCreator interface {
	// CreateTask inserts a board task for projectID (0/"" → global is NOT
	// allowed; a task needs a project) in the given column and returns the new
	// card's external id (e.g. "T-ab12cd").
	CreateTask(projectID int64, title, prompt, column string) (externalID string, err error)
}

// aiPromptTimeout bounds one ai-prompt run when the step sets no override.
const aiPromptTimeout = 10 * time.Minute

// stderrTailBytes caps captured stderr landing in a step's error field.
const stderrTailBytes = 4096

// ClaudeRunner runs `claude -p --output-format text` with the prompt on stdin,
// cwd set to the routine's project path (global → daemon cwd), optionally
// pinning --model. Binary resolution is a plain PATH lookup — identical to
// improve.ClaudeRunner / dispatch.ClaudeRunner (the daemon's launchd/service
// PATH must contain the claude binary).
type ClaudeRunner struct {
	// Timeout overrides aiPromptTimeout when > 0 (tests shrink it; the executor
	// passes the step's per-step timeout via the ctx deadline instead).
	Timeout time.Duration
}

func (r ClaudeRunner) Run(ctx context.Context, cwd, prompt, model string) (string, error) {
	return r.RunGranted(ctx, cwd, prompt, model, nil)
}

// RunGranted is Run with the session budget grant fixed (test workers, memory,
// command time limit) applied to the child's environment the same way a
// runcore spawn applies Spec.Grant (runcore.GrantEnv). A routine run has no
// session uuid, so the process-tree watchdog cannot register it: the budget it
// is told is the budget it has. nil grant: the environment is left as Run
// always left it.
func (r ClaudeRunner) RunGranted(ctx context.Context, cwd, prompt, model string, grant *runcore.Grant) (string, error) {
	if r.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.Timeout)
		defer cancel()
	}
	// --setting-sources project,local: skip user-level settings (global plugin
	// stack) — headless runs don't need them; project plugins and OAuth are
	// unaffected.
	args := []string{"-p", "--output-format", "text",
		"--setting-sources", "project,local"}
	// ONE resolution for a project-scoped routine (cwd IS the project's real
	// directory, see below) feeds both the env and the settings composer. A
	// GLOBAL routine has cwd "" and resolves nothing: no flag, env untouched.
	var res claudeacct.Resolution
	if cwd != "" {
		res = claudeacct.Resolve(cwd)
		// The admitted estate's EstateKeys through --settings, after the
		// --setting-sources pair. No admitted estate ⇒ "" ⇒ no flag.
		if f := runsettings.Compose("routines", res, runsettings.Inputs{}); f != "" {
			args = append(args, "--settings", f)
		}
	}
	m := strings.TrimSpace(model)
	if m == "" {
		m = DefaultModel
	}
	args = append(args, "--model", m)
	args = append(args, claudeflags.EffortArgs(effortEnv, DefaultEffort)...)
	// Still bypassPermissions, deliberately. An ai-prompt step is operator
	// authored with no fixed contract, so no single allow-list fits it, and a list
	// too narrow for the prompt fails SILENTLY: the run exits 0 with its writes
	// denied (measured on 2.1.308). What it does get is the executor deny list —
	// no remote writes, no PR/MR changes (the daemon API stays reachable: an operator routine may drive it), which bypass still honours. The
	// next step is a per-routine declared mode and allow-list; until then
	// SWARMERY_ROUTINES_PERMISSION_MODE pins one for every routine.
	args = append(args, claudeflags.PermissionModeArgs(permEnv)...)
	// Last: --disallowedTools is variadic, and the prompt travels on stdin, so
	// nothing positional follows it.
	args = append(args, claudeflags.RoutineDenyArgs()...)
	// launchd hands the daemon a minimal PATH (/usr/bin:/bin:/usr/sbin:/sbin) that
	// omits every usual install dir, so a bare exec of "claude" fails with ENOENT
	// under the service while working in the operator's shell. Resolve explicitly.
	bin, err := claudebin.Resolve()
	if err != nil {
		return "", err
	}

	cmd := spawncount.CommandContext(ctx, "routines.claude", bin, args...)
	cmd.Dir = cwd
	// cwd doubles as the account lookup key here: for a project-scoped routine it
	// IS the project's real directory (projects.path, resolved by
	// Service.projectPath in store.go — never a worktree, unlike
	// dispatch/verify/planrun/phaserun), so it carries that project's own
	// .claude/settings.local.json directly. For a GLOBAL routine (ProjectID NULL)
	// projectPath is "", and SpawnEnvFor's guard keeps that from ever reaching
	// claudeacct.Binding (which would otherwise read a RELATIVE settings file
	// under the daemon's own cwd). An unbound project gets os.Environ() back
	// untouched; a bound one gets its config dir AND its secret store — the same
	// composition every other swarmery spawn uses. SpawnEnvResolved over the
	// resolution above is exactly what SpawnEnvFor(os.Environ(), cwd) computed.
	if cwd == "" {
		cmd.Env = os.Environ()
	} else {
		cmd.Env = claudeacct.SpawnEnvResolved(os.Environ(), res)
	}
	// The session budget, LAST (as in runcore's spawnEnv), so an account or
	// estate store cannot widen it. nil grant: unchanged.
	cmd.Env = runcore.GrantEnv(cmd.Env, grant)
	cmd.Stdin = strings.NewReader(prompt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", wrapRunErr(ctx, err, stderr.String())
	}
	return stdout.String(), nil
}

func wrapRunErr(ctx context.Context, err error, stderr string) error {
	if ctx.Err() == context.DeadlineExceeded {
		return &timeoutError{stderr: tail(stderr, stderrTailBytes)}
	}
	return &runError{err: err, stderr: tail(stderr, stderrTailBytes)}
}

// timeoutError signals a deadline-exceeded run so the executor can record status
// 'timeout' (distinct from a plain failure).
type timeoutError struct{ stderr string }

func (e *timeoutError) Error() string {
	if e.stderr != "" {
		return "timed out; stderr: " + e.stderr
	}
	return "timed out"
}

type runError struct {
	err    error
	stderr string
}

func (e *runError) Error() string {
	if e.stderr != "" {
		return e.err.Error() + "; stderr: " + e.stderr
	}
	return e.err.Error()
}

func isTimeout(err error) bool {
	_, ok := err.(*timeoutError)
	return ok
}

// tail returns the last <= n bytes of s, trimmed.
func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[len(s)-n:]
	}
	return s
}
