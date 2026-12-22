package planrun

// Runner is the headless-claude boundary for a plan run. ClaudeRunner is
// production; tests substitute a stub that returns without spawning a process
// (mirrors planning.Runner / phaserun.Runner). Start BLOCKS until the process
// exits — the service calls it inside its own goroutine (the async seam is the
// goroutine, not the Runner), which keeps exit handling and single-flight
// release in one place and makes the flow stub-testable.
//
// Knobs (all optional):
//   - SWARMERY_PLANRUN_AGENT   default --agent when the caller names none
//     (falls back to "tech-lead"). The UI's agent picker overrides it per run.
//   - SWARMERY_PLANRUN_MODEL   passed as --model verbatim; unset ⇒ the account
//     default. Pin full model IDs, not aliases — aliases re-resolve over time.
//   - SWARMERY_PLANRUN_TIMEOUT Go duration bounding one plan run (default 8h).
//     A whole plan is many phases of real work, so it gets far more room than a
//     single phase (SWARMERY_PHASERUN_TIMEOUT, default 4h) — but it must not
//     wedge a worktree forever.
//   - SWARMERY_PLANRUN_PERMISSION_MODE  --permission-mode for this site; see
//     internal/claudeflags for the default and the measurements behind it. A
//     headless run with no permission mode set denies every Write/Edit and every
//     un-allowlisted Bash command, then exits 0 having landed nothing.
//
// Binary resolution reuses planning.ClaudeBin (SWARMERY_CLAUDE_BIN override →
// PATH → common install locations), so the spawn works under launchd's minimal
// PATH exactly like the planner's.

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeprobe"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// Runner is the spawn seam the service depends on.
type Runner interface {
	Start(ctx context.Context, spec RunSpec) (*Run, error)
}

// RunSpec is one dispatched plan run.
type RunSpec struct {
	Prompt      string // full plan-run prompt (contract + README + phase manifest)
	SessionUUID string // daemon-generated; passed as --session-id (explicit link)
	Cwd         string // the acquired worktree path — the process runs here
	Agent       string // --agent; "" ⇒ omitted (the session's default agent)
	// SettingsFile is passed as --settings when non-empty: the project's
	// .claude/settings.json, lent to a run whose worktree cannot discover it
	// (see repopath.InheritedSettings). It carries the project's enabled plugins,
	// permissions and additionalDirectories — without it a multi-repo run has no
	// core@swarmery, and the default agent does not exist.
	SettingsFile string

	// Resume makes this spawn a CONTINUATION of SessionUUID (`claude -r <uuid>`):
	// the completion loop's nudge to an orchestrator that ended its turn with
	// phase criteria still unticked. The service copies the original spec and
	// changes only this and Prompt, so --agent, --settings and the account are
	// unchanged; model and effort are re-resolved identically by this runner.
	Resume bool

	// Orchestrate marks an orchestrating controller (ModeOrchestrate). It drives
	// the plan through `swarmery api`, so it carries
	// claudeflags.OrchestratorDenyArgs instead of the executor deny set that
	// refuses every daemon API call. A resume copies the spec, so a continuation
	// keeps it.
	Orchestrate bool

	// ProjectPath is the plan's project — planInfo.ProjectPath (projects.path),
	// the SAME value SettingsFile is derived from. Used ONLY to resolve the
	// Claude account this run must execute under: Cwd is the acquired
	// WORKTREE, which carries no .claude/settings.local.json of its own, so
	// resolving the account from Cwd here would silently fall back to the
	// default account — plan A3, extended from dispatch/verify to this spawn
	// site. "" (no known project path) means no account resolution at all;
	// see runcore.AccountFor's guard.
	ProjectPath string

	// Grant is the run's pool reservation (Slots.Reserve in Start), handed to
	// runcore.Spec.Grant: the session's test-worker, memory and command-time
	// budget is the one fixed at admission, for the original spawn and every
	// continuation alike. nil — a service with no Requests seam — keeps the
	// landed per-spawn budget.
	Grant *runcore.Grant
}

// Run is the outcome of a completed plan-run process.
type Run struct {
	SessionUUID string        // echoed back for the plan↔session link
	ExitCode    int           // process exit status (0 = clean; -1 = never started)
	TimedOut    bool          // true if the ctx deadline fired
	Stderr      string        // tail of stderr, surfaced in run_error on failure
	Duration    time.Duration // wall-clock spawn→exit
}

// Env knobs — see the file header.
const (
	agentEnv   = "SWARMERY_PLANRUN_AGENT"
	modelEnv   = "SWARMERY_PLANRUN_MODEL"
	effortEnv  = "SWARMERY_PLANRUN_EFFORT"
	timeoutEnv = "SWARMERY_PLANRUN_TIMEOUT"
	permEnv    = "SWARMERY_PLANRUN_PERMISSION_MODE"
)

// DefaultEffort pins how hard a plan run's orchestrator thinks. A plan run is
// the longest-lived shape this daemon has (an 8h window) and it spends that time
// routing and verifying phases, so an unpinned --effort — the CLI's xhigh —
// bought maximum reasoning depth on every turn of every one of them. high is the
// deliberate choice; phase 7 re-measures it.
const DefaultEffort = "high"

// DefaultModel is the model a plan run uses when SWARMERY_PLANRUN_MODEL names
// none. It was "" — no --model flag — which does NOT mean "a sensible house
// default": it means the ACCOUNT default, which on these accounts is Fable, at
// roughly twice the Opus price. So the path every un-picked "Run plan" took was
// the most expensive one available, for eight hours at a time. Exported, like
// DefaultAgent, so the API can tell the UI what an un-picked run will use.
func DefaultModel() string {
	if m := strings.TrimSpace(settings.Getenv(modelEnv)); m != "" {
		return m
	}
	return planning.DefaultModel
}

// fallbackAgent is the orchestrating agent a plan run is handed to when neither
// the caller nor the environment names one. tech-lead is core's routing agent —
// the one whose job description already is "take a plan and get it executed".
const fallbackAgent = "tech-lead"

// planRunTimeout bounds one plan execution when SWARMERY_PLANRUN_TIMEOUT is
// unset or unparseable.
const planRunTimeout = 8 * time.Hour

// DefaultAgent is the agent a plan run uses when the caller names none: the
// SWARMERY_PLANRUN_AGENT override, else fallbackAgent. Exported so the API can
// tell the UI which agent an un-picked "Run plan" will actually use.
func DefaultAgent() string {
	if a := strings.TrimSpace(settings.Getenv(agentEnv)); a != "" {
		return a
	}
	return fallbackAgent
}

// runTimeout resolves the configured plan-run window.
func runTimeout() time.Duration {
	raw := strings.TrimSpace(settings.Getenv(timeoutEnv))
	if raw == "" {
		return planRunTimeout
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		log.Printf("warning: planrun: ignoring invalid %s=%q: %v", timeoutEnv, raw, err)
		return planRunTimeout
	}
	return d
}

// denyArgsFor is the --disallowedTools pair for a plan run. bypassPermissions
// honours deny rules. A worktree run gets the executor's set: no remote writes,
// no PR/MR, no daemon API (claudeflags.AgentDenyArgs). An orchestrating run
// gets the same minus the `swarmery api` client it exists to call
// (claudeflags.OrchestratorDenyArgs).
func denyArgsFor(spec RunSpec) []string {
	if spec.Orchestrate {
		return claudeflags.OrchestratorDenyArgs(0)
	}
	return claudeflags.AgentDenyArgs(0)
}

// ClaudeRunner spawns `claude -p <prompt> --session-id <uuid> [--agent <a>]
// [--model <m>]` with cwd set to the worktree. The prompt is passed as an
// argument (not stdin) so --session-id positioning is unambiguous (same as
// dispatch/phaserun).
type ClaudeRunner struct {
	// Timeout overrides the env/default window when > 0 (tests shrink it).
	Timeout time.Duration

	// AccountVerdict, when set, is called after a run finishes with the account
	// the run used ("" = the default account, Resolution.Account's own
	// convention) and how its exit reads as a readiness verdict — the same hook
	// dispatch, verify and phaserun carry: a plan run already executes `claude`
	// under the account's config dir, so its death on a login demand, a refused
	// account or a usage limit is a free authoritative probe, and the verdict is
	// what opens the account's circuit breaker. Optional: a nil hook leaves run
	// behaviour byte-identical (the child's stdout stays discarded — the bounded
	// tail is captured only to classify). Not called on a timeout or a failed
	// start: neither is an exit, so neither says anything about the account.
	AccountVerdict func(account string, r claudeprobe.Result)
}

// ProjectStackOnly reports whether a plan run by agent can do without the user
// settings tier. Only the default agent can: it ships with core, which
// runsettings.ProjectStack checks for, while an agent picked by the operator may be
// defined in their own ~/.claude or in a plugin only they enable, and --agent
// fails on a name the session cannot see.
func ProjectStackOnly(agent string) bool {
	agent = strings.TrimSpace(agent)
	return agent == "" || strings.TrimPrefix(agent, "core:") == fallbackAgent
}

// Start maps this engine's RunSpec onto runcore.Spec and its Result back onto
// Run. Everything shared — the argv, the account env merge, the process group,
// the drain that must finish before the service removes the worktree, the exit
// ladder — lives in internal/runcore; what stays here is the plan run's own
// policy: its 8h window, its four env knobs, the orchestrating agent, and the
// settings file that enables the plugin that agent ships in.
func (r ClaudeRunner) Start(ctx context.Context, spec RunSpec) (*Run, error) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = runTimeout()
	}

	// ONE resolution for this spawn, from spec.ProjectPath (never Cwd, which is
	// the acquired worktree): it feeds both the env (Resolution below) and the
	// settings composer, so D5's git probe runs once.
	resolution := runcore.AccountFor(spec.ProjectPath)
	// The lent project file (spec.SettingsFile) is the Fallback: with no admitted
	// estate Compose returns it verbatim, so argv is byte-identical to before;
	// with one, the estate's EstateKeys are added to what the lent file lacks.
	settingsFile := runsettings.Compose("planrun", resolution, runsettings.Inputs{Fallback: spec.SettingsFile})

	// A bounded stdout tail is kept ONLY when a verdict hook wants the exit
	// classified (the CLI prints its account failures on stdout). With no hook
	// stdout stays discarded at the OS level, as it always was.
	tailBytes := 0
	if r.AccountVerdict != nil {
		tailBytes = runcore.StderrTailBytes
	}

	stack := runsettings.Stack{SettingsFile: settingsFile}
	if ProjectStackOnly(spec.Agent) {
		stack = runsettings.ProjectStack(resolution, spec.Cwd, settingsFile)
	}

	res, err := runcore.ClaudeRunner{Engine: "planrun"}.Start(ctx, runcore.Spec{
		ExtraArgs:   denyArgsFor(spec),
		Prompt:      spec.Prompt,
		SessionUUID: spec.SessionUUID,
		Cwd:         spec.Cwd,
		Resume:      spec.Resume,
		// Without a permission mode the orchestrator cannot write, run or commit —
		// and it still exits 0. See internal/claudeflags.
		PermissionMode: claudeflags.Mode(permEnv),
		Agent:          spec.Agent,
		Model:          DefaultModel(),
		// Without --effort the orchestrator thinks at the CLI's xhigh for every
		// turn of an 8-hour window. Resolved through internal/claudeflags:
		// SWARMERY_PLANRUN_EFFORT → SWARMERY_EFFORT → DefaultEffort.
		Effort:       claudeflags.Effort(effortEnv, DefaultEffort),
		SettingsFile: stack.SettingsFile,
		// --setting-sources as in phaserun: the project's stack without the operator's personal one.
		SettingSources: stack.Sources,
		PromptFile:     stack.PromptFile,
		ExtraEnv:       runcore.NoConnectorsEnv(),
		// The resolution comes from spec.ProjectPath, never from Cwd: Cwd is the
		// plan's acquired worktree. An empty path resolves nothing and an unbound,
		// estate-less project adds nothing, so cmd.Env then stays a byte-identical
		// copy of os.Environ().
		Resolution:      resolution,
		Timeout:         timeout,
		StdoutTailBytes: tailBytes,
		// The admission grant: the session budget (env + watchdog) it fixed.
		Grant: spec.Grant,
		// Bin left nil: runcore resolves through claudebin by default (launchd's
		// minimal PATH omits npm/homebrew, so a bare lookup would miss).
	})
	// A clean exit and a nonzero one both say something about the account; a
	// timeout and a failed start are not exits, so they say nothing.
	if r.AccountVerdict != nil && err == nil && !res.TimedOut {
		r.AccountVerdict(resolution.Account, claudeprobe.ClassifyRun(res.ExitCode, res.StdoutTail, res.Stderr))
	}
	return &Run{
		SessionUUID: res.SessionUUID,
		ExitCode:    res.ExitCode,
		TimedOut:    res.TimedOut,
		Stderr:      res.Stderr,
		Duration:    res.Duration,
	}, err
}
