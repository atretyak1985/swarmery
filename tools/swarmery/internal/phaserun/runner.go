package phaserun

// Runner is the headless-claude boundary for a phase run (interactive planning
// v2 phase 5). ClaudeRunner is production; tests substitute a stub that returns
// without spawning a process (mirrors planning.Runner / dispatch.Runner). Start
// BLOCKS until the process exits — the service calls it inside its own
// goroutine (the async seam is the goroutine, not the Runner), which keeps exit
// handling and single-flight release in one place and makes the flow
// stub-testable.
//
// Knobs (all optional):
//   - SWARMERY_PHASERUN_EFFORT  the FALLBACK reasoning depth for a run whose
//     request named none AND whose phase doc declares no **Effort:** header — the
//     last rung before DefaultEffort. Unlike the model knob it IS validated
//     (internal/claudeflags): --effort takes a closed set of five values, an unknown
//     one makes the CLI reject the flag and the spawn die before the run starts, so
//     passing a typo through verbatim would turn it into a dead phase. Set it to
//     "off" to pass no --effort at all and inherit the CLI's xhigh.
//   - SWARMERY_PHASERUN_MODEL   the FALLBACK model for a run whose request named
//     none AND whose phase doc declares no **Model:** header — the LAST rung before
//     planning.DefaultModel. The service reads it (one resolution site) and puts it on
//     RunSpec.Model; the runner itself no longer touches the environment. It is
//     passed as --model VERBATIM and is never validated — unlike the two rungs above
//     it, both checked against the dashboard's closed model set. An operator pins a
//     full ID here, including forms that set does not know (e.g. a "[1m]"
//     context-window suffix), and validating it would silently drop every run back
//     to planning.DefaultModel. Pin full model IDs, not aliases — aliases re-resolve
//     over time. A model on the request outranks it, and so does one declared by the
//     phase doc; see Service.Start for the whole ladder.
//   - SWARMERY_PHASERUN_TIMEOUT Go duration bounding one phase run (default 4h).
//   - SWARMERY_PHASERUN_PERMISSION_MODE  --permission-mode for this site; see
//     internal/claudeflags for the default and the measurements behind it. A
//     headless phase run with no permission mode set denies every Write/Edit and
//     every un-allowlisted Bash command, then exits 0 having landed nothing.
//
// Binary resolution reuses planning.ClaudeBin (SWARMERY_CLAUDE_BIN override →
// PATH → common install locations), so the spawn works under launchd's minimal
// PATH exactly like the planner's.
//
// The spawn is process-group isolated (procgroup): the timeout must take the
// run's whole tree — shells, node, browsers, MCP servers — because the service
// deletes the worktree the instant Start returns. Killing the `claude` leader
// alone used to leave that tree writing into a directory being removed under it.

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeprobe"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// Runner is the spawn seam the service depends on.
type Runner interface {
	Start(ctx context.Context, spec RunSpec) (*Run, error)
}

// RunSpec is one dispatched phase run.
type RunSpec struct {
	Prompt      string // full phase-run prompt (contract + embedded phase doc)
	SessionUUID string // daemon-generated; passed as --session-id (explicit link)
	Cwd         string // the acquired worktree path — the process runs here
	// SettingsFile is passed as --settings when non-empty: the project's
	// .claude/settings.json, lent to a run whose worktree cannot discover it
	// (see repopath.InheritedSettings). It carries the project's enabled plugins,
	// permissions and additionalDirectories.
	SettingsFile string

	// Model is the already-resolved model for this run, passed as --model when
	// non-empty. The service owns the ladder that fills it (request model → the
	// phase doc's **Model:** → SWARMERY_PHASERUN_MODEL → nothing); the runner only
	// forwards it, so "" means "emit no --model flag" and the run inherits the
	// account default.
	Model string

	// Effort is the already-resolved reasoning depth for this run, passed as
	// --effort. The service owns its ladder too (request effort → the phase
	// doc's **Effort:** → SWARMERY_PHASERUN_EFFORT → DefaultEffort), so the
	// runner only forwards it. Unlike Model, "" here is an explicit "off" rather
	// than a shrug: an omitted --effort means the CLI's xhigh, and a 4-hour
	// phase run at maximum depth is the most expensive shape this daemon has.
	Effort string

	// Resume makes this spawn a CONTINUATION of SessionUUID (`claude -r <uuid>`)
	// instead of a fresh session: the completion loop's nudge to a run that ended
	// its turn with acceptance criteria still unticked. The service builds it by
	// COPYING the original spec and setting only this and Prompt, so the
	// continuation keeps the same model, effort, permission mode, settings file
	// and account — an unpinned --effort on a resume would be the CLI's xhigh.
	Resume bool

	// ProjectPath is the phase's project — phaseInfo.ProjectPath (projects.path),
	// the SAME value SettingsFile is derived from. Used ONLY to resolve the
	// Claude account this run must execute under: Cwd is the acquired
	// WORKTREE, which carries no .claude/settings.local.json of its own, so
	// resolving the account from Cwd here would silently fall back to the
	// default account — plan A3, extended from dispatch/verify to this spawn
	// site. "" (no known project path) means no account resolution at all;
	// see runcore.AccountFor's guard.
	ProjectPath string

	// Sandbox holds the run's shell commands and file edits inside its worktree
	// (runsettings.WithSandbox); nil for a project that did not ask for it.
	Sandbox *runsettings.Sandbox

	// Returned records that the operator sent the phase back with feedback
	// (StartOptions.Returned); Prompt already carries ReturnedNote. Informational
	// for the runner — it changes no flag — and continuations copy it with the
	// rest of the spec.
	Returned bool

	// Grant is the run's pool reservation (Slots.Reserve in Start), handed to
	// runcore.Spec.Grant: the session's test-worker, memory and command-time
	// budget is the one fixed at admission, for the original spawn and every
	// continuation alike. nil — a service with no Requests seam — keeps the
	// landed per-spawn budget.
	Grant *runcore.Grant

	// PhaseDocRel is this run's own lent phase doc, relative to the worktree
	// root — worktree.LendPlanDoc's own return value, which the service already
	// computes (docRel) before building this spec. The runner puts it on
	// SWARMERY_PHASE_DOC so plugins/core/hooks/phase-guard.sh can scope its
	// protected paths to THIS run's doc instead of scanning every *.md under
	// the plan directory, which blocked a run on a doc a checkpoint commit left
	// tracked from an unrelated, possibly finished phase (phase 2 — phase-guard
	// reads only the run's own doc). "" (a lend failure, or any RunSpec that
	// never sets it) omits the flag — see phaseDocEnv below.
	PhaseDocRel string

	// MaxUSD caps what this spawn may spend, passed as --max-budget-usd; 0 = no
	// cap. The service sets the run's whole cap on the first spawn and what is
	// left of it on each continuation (budget_usd.go).
	MaxUSD float64
}

// Run is the outcome of a completed phase-run process.
type Run struct {
	SessionUUID string        // echoed back for the phase↔session link
	ExitCode    int           // process exit status (0 = clean; -1 = never started)
	TimedOut    bool          // true if the ctx deadline fired
	Stderr      string        // tail of stderr, surfaced in run_error on failure
	Duration    time.Duration // wall-clock spawn→exit
	// Signal names the signal that killed the child ("SIGTERM"), "" for an exit
	// of its own (runcore.Result.Signal). runEndError reads it.
	Signal string
	// BudgetHit: the CLI ended the run because it reached RunSpec.MaxUSD.
	BudgetHit bool
}

// phaseRunTimeout bounds one phase execution when SWARMERY_PHASERUN_TIMEOUT is
// unset or unparseable. A phase is a unit of real work — implement, test,
// verify, commit — and plan docs routinely estimate one at a day, so the old
// 60m ceiling killed long phases mid-flight and stamped them 'failed/timeout'
// with nothing landed. It still must not wedge a worktree forever, hence a
// bounded default well under the whole plan's 8h.
const phaseRunTimeout = 4 * time.Hour

// Env knobs — see the file header. modelEnv is read by the SERVICE (Start), not
// here: the ladder has one resolution site, so it stays testable without a
// t.Setenv reaching into the spawn.
const (
	modelEnv  = "SWARMERY_PHASERUN_MODEL"
	effortEnv = "SWARMERY_PHASERUN_EFFORT"
	// retryEffortEnv is the floor of a re-run after a failed check (retryEffort).
	retryEffortEnv = "SWARMERY_PHASERUN_RETRY_EFFORT"
	// maxUSDEnv caps one phase run's spend (budget_usd.go).
	maxUSDEnv  = "SWARMERY_PHASERUN_MAX_USD"
	timeoutEnv = "SWARMERY_PHASERUN_TIMEOUT"
	permEnv    = "SWARMERY_PHASERUN_PERMISSION_MODE"
)

// phaseDocEnv carries RunSpec.PhaseDocRel to the child. Not a knob an operator
// sets — the daemon fills it on every spawn — but named beside the knobs above
// because it is the other half of the SAME seam: an env var the run env
// composes on top of runcore's spawn.
const phaseDocEnv = "SWARMERY_PHASE_DOC"

// DefaultEffort pins how hard a phase run thinks when neither the request nor
// the phase doc nor SWARMERY_PHASERUN_EFFORT says otherwise. Medium, measured on
// two months of runs (2026-10-23 to 2026-12-22, Opus 5.5, tier XL): medium cost
// 2.4 times less than high per run that did work ($1.97 against $4.76 median)
// and its finished work passed verification and review as often (13 of 13 and 9
// of 9). It finished fewer runs (62% against 73%), which is what
// DefaultRetryEffort is for. Pinning it at all matters because the CLI's
// unpinned default is xhigh.
const DefaultEffort = "medium"

// DefaultRetryEffort is the least depth a re-run after a failed check gets
// (retryEffort): cheap first, deep when cheap did not do.
const DefaultRetryEffort = "high"

// timeoutFromEnv reads SWARMERY_PHASERUN_TIMEOUT, falling back to the default on
// an unset or unusable value (an operator typo must not mean "no timeout").
func timeoutFromEnv() time.Duration {
	raw := strings.TrimSpace(settings.Getenv(timeoutEnv))
	if raw == "" {
		return phaseRunTimeout
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		log.Printf("warning: phaserun: ignoring invalid %s=%q: %v", timeoutEnv, raw, err)
		return phaseRunTimeout
	}
	return d
}

// ClaudeRunner spawns `claude -p <prompt> --session-id <uuid> [--model <m>]`
// with cwd set to the worktree. The prompt is passed as an argument (not
// stdin) so --session-id positioning is unambiguous (same as dispatch).
type ClaudeRunner struct {
	// Timeout overrides phaseRunTimeout when > 0 (tests shrink it).
	Timeout time.Duration

	// AccountVerdict, when set, is called after a run finishes with the account
	// the run used ("" = the default account, Resolution.Account's own
	// convention) and how its exit reads as a readiness verdict — the same hook
	// dispatch and verify carry, and for the same reason: a phase run already
	// executes `claude` under the account's config dir, so its death on a login
	// demand, a refused account or a usage limit is a free authoritative probe,
	// and the verdict is what opens the account's circuit breaker. Optional: a
	// nil hook leaves run behaviour byte-identical (the child's stdout stays
	// discarded — the bounded tail is captured only to classify). Not called on
	// a timeout or a failed start: neither is an exit, so neither says anything
	// about the account.
	AccountVerdict func(account string, r claudeprobe.Result)
}

// Start maps this engine's RunSpec onto runcore.Spec and its Result back onto
// Run. Everything shared — the argv, the account env merge, the process group,
// the drain that must finish before the service removes the worktree, the exit
// ladder — lives in internal/runcore; what stays here is the phase run's own
// policy: its timeout window, its two env knobs, the model the service already
// resolved, and the settings file it lends a worktree that cannot discover the
// project's own.
func (r ClaudeRunner) Start(ctx context.Context, spec RunSpec) (*Run, error) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = timeoutFromEnv()
	}

	// ONE resolution for this spawn, from spec.ProjectPath (never Cwd, which is
	// the acquired worktree): it feeds both the env (Resolution below) and the
	// settings composer, so D5's git probe runs once.
	resolution := runcore.AccountFor(spec.ProjectPath)
	// The lent project file (spec.SettingsFile) is the Fallback: with no admitted
	// estate Compose returns it verbatim, so argv is byte-identical to before;
	// with one, the estate's EstateKeys are added to what the lent file lacks.
	settingsFile := runsettings.Compose("phaserun", resolution, runsettings.Inputs{Fallback: spec.SettingsFile})

	// A bounded stdout tail is kept ONLY when someone reads it: a verdict hook
	// that wants the exit classified (the CLI prints its account failures on
	// stdout), or a dollar cap. Otherwise stdout stays discarded at the OS level.
	tailBytes := 0
	if r.AccountVerdict != nil || spec.MaxUSD > 0 {
		// A capped run says that it reached its cap on stdout.
		tailBytes = runcore.StderrTailBytes
	}

	stack := runsettings.ProjectStack(resolution, spec.Cwd, settingsFile)
	if spec.Sandbox != nil {
		file, err := runsettings.WithSandbox(stack.SettingsFile, *spec.Sandbox)
		if err != nil {
			return &Run{SessionUUID: spec.SessionUUID, ExitCode: -1}, fmt.Errorf("sandbox: %w", err)
		}
		stack.SettingsFile = file
	}

	extraEnv := runcore.AgentRunEnv()
	if d := strings.TrimSpace(spec.PhaseDocRel); d != "" {
		extraEnv = append(extraEnv, phaseDocEnv+"="+d)
	}

	res, err := runcore.ClaudeRunner{Engine: "phaserun"}.Start(ctx, runcore.Spec{
		Prompt:      spec.Prompt,
		SessionUUID: spec.SessionUUID,
		Cwd:         spec.Cwd,
		Resume:      spec.Resume,
		// Without a permission mode the run cannot write, cannot run its
		// verification command and cannot commit — and it still exits 0. See
		// internal/claudeflags for the resolution and its escape hatch.
		PermissionMode: claudeflags.Mode(permEnv),
		// bypassPermissions honours deny rules, and these are the executor's: no
		// remote writes, no PR/MR, no daemon API (claudeflags.AgentDenyArgs). The
		// daemon lands the phase itself. A resume copies this Spec.
		ExtraArgs: append(maxUSDArgs(spec.MaxUSD), claudeflags.AgentDenyArgs(0)...),
		// Already resolved by the service (request → doc → env → planning.DefaultModel).
		Model: spec.Model,
		// Also already resolved by the service (request → doc → env → DefaultEffort).
		Effort:       spec.Effort,
		SettingsFile: stack.SettingsFile,
		// --setting-sources: the project's stack, without the operator's personal one when nothing
		// the run depends on lives there.
		SettingSources: stack.Sources,
		PromptFile:     stack.PromptFile,
		// The resolution comes from spec.ProjectPath, never from Cwd: Cwd is the
		// phase's acquired worktree. An empty path resolves nothing and an
		// unbound, estate-less project adds nothing, so cmd.Env then stays a
		// byte-identical copy of os.Environ().
		Resolution:      resolution,
		Timeout:         timeout,
		StdoutTailBytes: tailBytes,
		// The admission grant: the session budget (env + watchdog) it fixed.
		Grant: spec.Grant,
		// No claude.ai connectors, plus SWARMERY_PHASE_DOC when the service
		// resolved a lent doc path.
		ExtraEnv: extraEnv,
		// Bin left nil: runcore resolves through claudebin by default (launchd's
		// minimal PATH omits npm/homebrew, so a bare lookup would miss).
	})
	// A clean exit and a nonzero one both say something about the account; a
	// timeout and a failed start are not exits, so they say nothing.
	// Nor does a run that reached its dollar cap: that is this run's limit.
	budgetHit := spec.MaxUSD > 0 && err == nil && !res.TimedOut && budgetExceeded(res.ExitCode, res.StdoutTail)
	if r.AccountVerdict != nil && err == nil && !res.TimedOut && !budgetHit {
		r.AccountVerdict(resolution.Account, claudeprobe.ClassifyRun(res.ExitCode, res.StdoutTail, res.Stderr))
	}
	return &Run{
		SessionUUID: res.SessionUUID,
		ExitCode:    res.ExitCode,
		TimedOut:    res.TimedOut,
		Stderr:      res.Stderr,
		Duration:    res.Duration,
		Signal:      res.Signal,
		BudgetHit:   budgetHit,
	}, err
}
