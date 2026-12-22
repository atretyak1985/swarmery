package planning

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudebin"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
)

// Runner is the headless-claude boundary for a planner run. ClaudeRunner is
// production; tests substitute a stub that returns without spawning a process
// (mirrors improve.Runner / dispatch.Runner / routines.Runner). Start BLOCKS
// until the process exits — the service calls it inside its own goroutine (the
// async seam is the goroutine, not the Runner), which keeps exit handling and
// single-flight release in one place and makes the flow stub-testable.
type Runner interface {
	Start(ctx context.Context, spec RunSpec) (*Run, error)
}

// RunSpec is one dispatched planner run.
type RunSpec struct {
	Prompt      string // full planner prompt (idea + instructions)
	SessionUUID string // daemon-generated; passed as --session-id (explicit link)
	Cwd         string // the project path — the process runs here (hooks active)
	Model       string // full model ID for --model; "" falls back to the runner's default
	// Effort is the operator's reasoning-depth choice for --effort ("" falls
	// back through SWARMERY_PLANNING_EFFORT to DefaultEffort). Rung 1 of the
	// effort ladder, the twin of Model's.
	Effort string
	// WritableDirs are the absolute dirs this run may write under — the workspace
	// root for a plan run, the scratch dir for a revise run (Service.WritableDirs).
	// Each becomes one path-confined Edit rule of the allow-list; nothing else,
	// the primary checkout included, is writable. Empty: nothing is.
	WritableDirs []string
	// Grant is handed to runcore.Spec.Grant: the session's test-worker, memory
	// and command-time budget. A planner run stays OUTSIDE the resource pool
	// (D-1, three-engines-inherit), so this is an unpooled grant built from the
	// "planning" profile (Service.runGrant). nil keeps the landed per-spawn budget.
	Grant *runcore.Grant
}

// AllowedTools is the planner's --allowedTools for a run that may write under
// writable: read anything (the workspace root sits outside cwd, and dontAsk
// denies reads outside cwd unless a Read rule allows them — measured), read git
// history, and Edit only under the named dirs. No unrestricted Bash: the cwd is
// the operator's PRIMARY checkout. Exported because a resume of a planning
// session (internal/api) must carry the same list — the PROCEED turn that writes
// the plan is a resume.
func AllowedTools(writable []string) []string {
	out := []string{"Read", "Grep", "Glob", "Bash(git log*)", "Bash(git show*)"}
	for _, d := range writable {
		if rule := claudeflags.EditUnder(d); rule != "" {
			out = append(out, rule)
		}
	}
	return out
}

// Run is the outcome of a completed planner process.
type Run struct {
	SessionUUID string        // echoed back for the task↔session link
	ExitCode    int           // process exit status (0 = clean; -1 = never started)
	TimedOut    bool          // true if the ctx deadline fired
	Stderr      string        // tail of stderr, surfaced on failure
	Duration    time.Duration // wall-clock spawn→exit
}

// planTimeout bounds one planner run (a planner may think + ask + write a plan
// dir, which is longer than a mechanical run but must not wedge a slot forever).
const planTimeout = 20 * time.Minute

// DefaultModel pins planner runs: without --model the CLI inherits the account
// default (Fable-5 here — 2× the Opus price). Full ID, not an alias — aliases
// re-resolve over time.
const DefaultModel = "claude-opus-5-5"

// DefaultEffort pins how hard a planner run thinks. Without --effort the CLI
// inherits its own xhigh default, which is the deepest setting there is —
// planning IS the reasoning-heavy engine, so this is one of the few sites where
// that would not have been waste, but it must still be EXPLICIT: an unpinned
// site silently re-prices itself whenever the CLI changes its default. high is
// the deliberate choice (phase 7 re-measures it against xhigh).
const DefaultEffort = "high"

// effortEnv is this spawn site's --effort knob; internal/claudeflags owns the
// resolution, the validation and the "off" escape hatch.
const effortEnv = "SWARMERY_PLANNING_EFFORT"

// ResolveEffort maps an operator's choice to what reaches --effort: the choice
// (validated), else SWARMERY_PLANNING_EFFORT, else DefaultEffort. Exported so
// the api layer can reject a typo with a 400 before a run is dispatched, and so
// the dashboard can show the depth an un-picked run will actually use.
func ResolveEffort(choice string) (string, error) {
	canonical, ok := claudeflags.NormalizeEffort(choice)
	if !ok {
		return "", fmt.Errorf("%w: %q (valid: %s)", ErrUnknownEffort, choice,
			strings.Join(claudeflags.ValidEfforts(), ", "))
	}
	if canonical != "" {
		return canonical, nil
	}
	return claudeflags.Effort(effortEnv, DefaultEffort), nil
}

// ErrUnknownEffort: the requested effort is outside the CLI's closed set (400 at
// the api layer). The twin of ErrUnknownModel, and separate from it so a caller
// can tell the operator which of the two fields they mistyped.
var ErrUnknownEffort = errors.New("unknown effort")

// Models is the closed set an operator may plan with, keyed by the short name
// the dashboard shows and valued by the full ID that reaches --model. The
// resolved ID is what the planning_sessions row stores, so every later resume
// of the same wizard runs on the same model as its first turn.
var Models = map[string]string{
	"opus":   DefaultModel,
	"sonnet": "claude-sonnet-5-6",
	"fable":  "claude-fable-5-2",
}

// previousModels are full IDs Models held before and the API still serves. A
// phase doc, a stored session or an env knob may still name one, and it keeps
// running on exactly that model instead of being refused as unknown.
var previousModels = map[string]bool{
	"claude-sonnet-5": true,
}

// ErrUnknownModel: the requested model is neither a short name nor a full ID
// from Models (400 at the api layer).
var ErrUnknownModel = errors.New("unknown planning model")

// ResolveModel maps an operator's choice to the full ID: "" is the default, a
// short name or a full ID from Models or previousModels passes, anything else is ErrUnknownModel.
func ResolveModel(choice string) (string, error) {
	// Case-insensitive: the value is authored text (a `**Model:** Opus` header,
	// a picker, an env knob) and its case carries no meaning. Every short name
	// and every full ID in Models is lower-case, so folding the input is enough.
	c := strings.ToLower(strings.TrimSpace(choice))
	if c == "" {
		return DefaultModel, nil
	}
	if id, ok := Models[c]; ok {
		return id, nil
	}
	for _, id := range Models {
		if id == c {
			return id, nil
		}
	}
	if previousModels[c] {
		return c, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnknownModel, choice)
}

// permEnv is this spawn site's --permission-mode knob (internal/claudeflags owns
// the resolution and the "off" escape hatch). A planner run's whole product is
// files — a plan dir under the private workspace — so the flag is not optional
// here: without it every Write is auto-denied, the process still exits 0, and the
// plan survives only in a reply nobody stores.
//
// The default is claudeflags.SitePlanner's dontAsk WITH AllowedTools, not
// bypassPermissions: the run's cwd is the operator's primary checkout, and the
// measured dontAsk + Edit(//<dir>/**) shape writes the plan dir while every edit
// in the checkout and every unlisted command is denied.
const permEnv = "SWARMERY_PLANNING_PERMISSION_MODE"

// ClaudeRunner spawns `claude -p <prompt> --session-id <uuid>` with cwd set to
// the project path. Binary resolution mirrors session_message.go's claudeBin:
// launchd starts the daemon with a minimal PATH that omits npm/homebrew, so a
// bare LookPath can miss — an explicit SWARMERY_CLAUDE_BIN override, then PATH,
// then the common install locations. The prompt is passed as an argument (not
// stdin) so --session-id positioning is unambiguous (same as dispatch).
type ClaudeRunner struct {
	// Timeout overrides planTimeout when > 0 (tests shrink it).
	Timeout time.Duration
	// Model overrides DefaultModel when non-empty and the spec carries none.
	Model string
	// Effort overrides the resolved default when non-empty and the spec carries
	// none. The twin of Model.
	Effort string
}

// Start maps this engine's RunSpec onto runcore.Spec and its Result back onto
// Run. Everything shared — the argv, the account env merge, the process group,
// the drain, the exit ladder — lives in internal/runcore; what stays here is the
// planner's own policy: its timeout, its model default, and resolving the account
// from cwd.
func (r ClaudeRunner) Start(ctx context.Context, spec RunSpec) (*Run, error) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = planTimeout
	}
	model := spec.Model
	if model == "" {
		model = r.Model
	}
	if model == "" {
		model = DefaultModel
	}
	effort := spec.Effort
	if effort == "" {
		effort = r.Effort
	}
	// Unvalidated values cannot reach the CLI: an unknown one would make the
	// spawn die before the run starts. NormalizeEffort folds a known value and
	// reports an unknown one, which falls through to the knob/default ladder.
	if canonical, ok := claudeflags.NormalizeEffort(effort); ok && canonical != "" {
		effort = canonical
	} else {
		effort = claudeflags.Effort(effortEnv, DefaultEffort)
	}

	resolution := claudeacct.Resolve(spec.Cwd)
	stack := runsettings.ProjectStack(resolution, spec.Cwd,
		runsettings.Compose("planning", resolution, runsettings.Inputs{}))

	res, err := runcore.ClaudeRunner{Engine: "planning"}.Start(ctx, runcore.Spec{
		Prompt:      spec.Prompt,
		SessionUUID: spec.SessionUUID,
		Cwd:         spec.Cwd,
		Model:       model,
		// Without --effort the CLI thinks at xhigh on every turn of a 20-minute
		// planner run. Resolved, never omitted by accident.
		Effort: effort,
		// The planner writes a plan dir with README/spec/phase docs and nothing
		// else: dontAsk, read tools, git history, Edit under WritableDirs only.
		// See internal/claudeflags.
		PermissionMode: claudeflags.ModeFor(claudeflags.SitePlanner, permEnv),
		ExtraArgs:      claudeflags.AllowedToolsArgs(AllowedTools(spec.WritableDirs)),
		// Resolving from cwd is correct HERE — and only here and in provision. A
		// planner run's Cwd is the PROJECT path (see RunSpec.Cwd), so the walk from
		// it finds the project's account and estate. dispatch and verify look the
		// same but are not: their Cwd is a worktree, which is why they take the
		// resolution from the caller instead. An unbound project with no estate
		// adds nothing, so cmd.Env is then a byte-identical copy of os.Environ().
		Resolution: resolution,
		// The admitted estate's EstateKeys through --settings, composed from the
		// SAME resolution (spec.Cwd IS the project path here, see above). No
		// admitted estate ⇒ "" ⇒ no flag, argv byte-identical to before.
		SettingsFile: stack.SettingsFile,
		// --setting-sources as in phaserun: the project's stack without the operator's personal one.
		SettingSources: stack.Sources,
		PromptFile:     stack.PromptFile,
		ExtraEnv:       runcore.NoConnectorsEnv(),
		Timeout:        timeout,
		// The session budget (env + watchdog) the unpooled grant fixed.
		Grant: spec.Grant,
		// Bin left nil: runcore resolves through claudebin by default (launchd's
		// minimal PATH omits npm/homebrew, so a bare lookup would miss).
	})
	return &Run{
		SessionUUID: res.SessionUUID,
		ExitCode:    res.ExitCode,
		TimedOut:    res.TimedOut,
		Stderr:      res.Stderr,
		Duration:    res.Duration,
	}, err
}

// ClaudeBin resolves the Claude Code executable so the planner spawn works
// under launchd's minimal PATH: explicit SWARMERY_CLAUDE_BIN override → PATH
// lookup → probe the common install locations. Exported so tests can assert the
// resolution and the service can surface a clear "binary missing" error before
// spawning. The logic lives in internal/claudebin, shared with the API layer's
// resume spawn and mcpcfg's `claude mcp …` shell-out.
func ClaudeBin() (string, error) { return claudebin.Resolve() }
