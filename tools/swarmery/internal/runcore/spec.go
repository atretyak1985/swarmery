// Package runcore is the one process-spawning primitive behind every engine
// that runs headless `claude` on the daemon's behalf: dispatch (board cards),
// phaserun (one plan phase), planrun (a whole plan), planning (the planner) and
// verify (the read-only judge).
//
// Before this package each of those five carried its own copy of the same
// machinery — argv assembly, account env merge, process-group isolation, the
// post-exit drain, the exit-classification ladder, a `tail` and a `newUUID`.
// Five copies of one behaviour is five places for it to drift, and drift here is
// invisible: a flag that stops being passed does not fail a build, it silently
// changes how an agent runs.
//
// What runcore owns is the SPAWN and nothing else. What stays with each engine
// is its admission policy (which run may start), its persistence (what a run
// stamps where), its timestamp format, and its prompt construction. In
// particular:
//
//   - Timestamp formats stay per-engine on purpose — dispatch writes ms-Z,
//     phaserun/planrun write RFC3339, and those strings are already on disk.
//   - The agent MENTION dispatch prefixes onto a prompt is prompt construction,
//     not argv: it stays in dispatch. Spec.Agent is the `--agent` flag, which is
//     a different mechanism (planrun uses it).
//   - RESOLUTION stays with the caller (see AccountFor): the caller knows which
//     PROJECT a run belongs to and resolves it once into a claudeacct.Resolution
//     (account + estate); the spawn layer only composes the env from it, because
//     the run's Cwd is usually a worktree and says nothing about the project.
package runcore

import (
	"context"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
)

// Spec is the superset of the five engines' RunSpecs. A zero field means "omit
// the flag" — Args emits only what is set — so an engine that never used a flag
// keeps an argv byte-identical to the one it emitted before this package.
type Spec struct {
	Prompt      string // the positional prompt; Args passes it last, after `--`, so it is never parsed as a flag
	SessionUUID string // --session-id: the daemon-generated explicit run↔session link
	Cwd         string // the process's working directory (a worktree, or a project path for planning)

	// Resume turns this spawn into a CONTINUATION of SessionUUID: Args emits
	// `-r <uuid>` instead of `--session-id <uuid>`, and the model receives Prompt
	// as the next user message in a transcript it already has.
	//
	// It exists for the completion loop (phase 3): a phaserun/planrun executor
	// that ends its turn with criteria unticked and no blocked line is nudged to
	// carry on rather than stamped `done`. Every OTHER field stays exactly as the
	// original spawn set it — same model, same effort, same permission mode, same
	// settings file, same account — which is what makes this a continuation of a
	// run rather than a new conversation that happens to share a transcript.
	//
	// The engines pass the SAME Spec they spawned with, mutated only here and in
	// Prompt. That is deliberate and is why this is a bool rather than a separate
	// resume path: internal/api's resumeOrigin has to RECONSTRUCT those flags from
	// the database because the composer resumes a session it never spawned, and
	// reconstructing values we are still holding in memory is how the two copies
	// would drift.
	Resume bool

	Model string // --model; "" inherits the account default
	// Effort is --effort. "" omits the flag, which does NOT mean "the cheap
	// default": the CLI's own default is xhigh, the deepest setting, so an
	// engine that leaves this empty pays maximum reasoning tokens on every turn.
	// The resolution (site knob → cross-site knob → the engine's DefaultEffort)
	// lives in internal/claudeflags, like PermissionMode's.
	Effort         string
	Agent          string // --agent; the "@name: " prompt mention is the CALLER's job, not this
	PermissionMode string // --permission-mode; "" omits the flag (see internal/claudeflags)
	SettingsFile   string // --settings; runsettings.Compose's result — the admitted estate's EstateKeys, the lent project file (Fallback), or both
	SettingSources string // --setting-sources; dispatch/verify pass "project,local" to skip user-level settings

	// Resolution is what this run executes under — the ACCOUNT (config dir) and
	// the ESTATE (credential store) — resolved by the CALLER from the run's
	// PROJECT path, never from Cwd (see AccountFor). The zero value means "nothing
	// resolved": no env delta, the parent's environment passes through.
	//
	// It REPLACES the former bare account-key field on purpose: deleting that
	// field breaks every old Spec literal that set it, so each seam had to be
	// revisited when this landed. It does NOT make a seam that simply omits
	// Resolution fail to compile — the zero value is legal Go and spawns with no
	// env delta, and argv is identical either way. What guards that is the
	// per-seam env tests (the runner_*estate/account tests), which assert the
	// composed environment each seam actually hands its child.
	Resolution claudeacct.Resolution

	// Grant is the pool admission this run holds (Slots.GrantOf of its slot key);
	// nil means the run holds none. A grant that records a budget is the ONLY
	// source of the session budget: Start injects its worker, memory and time
	// values into the child's env and registers the same values with the
	// watchdog, and reads nothing from the daemon's env, the CPU count or the
	// current settings — so a settings change while the run is up can neither
	// shift the limits the session was told nor the ones it is held to. Without
	// one (nil, or a default-share grant that records no budget) Start resolves
	// the budget per spawn exactly as before the pool existed. Start reads the
	// grant once, before the spawn; the caller must not mutate it afterwards.
	Grant *Grant

	// ExtraArgs is appended verbatim after every flag above. No engine needs it
	// today; it exists so a sixth frontend does not have to reopen Args.
	ExtraArgs []string

	// CaptureStdout keeps the child's FULL stdout in Result.Output. Only verify
	// wants it — the verdict lives in the transcript. Everyone else ingests the
	// transcript out of band and must leave stdout discarded.
	CaptureStdout bool

	// StdoutTailBytes > 0 keeps only the last N bytes of stdout in
	// Result.StdoutTail. This is dispatch's shape: it needs enough output to
	// classify an exit as a login failure (claudeprobe) and nothing more, and it
	// must NOT buffer a whole session transcript. Ignored when CaptureStdout is
	// set (a full capture already carries the tail).
	StdoutTailBytes int

	// Timeout bounds the run. 0 means the CALLER owns cancellation through ctx —
	// dispatch's shape, where the stage's deadline lives with the dispatcher.
	Timeout time.Duration

	// Bin resolves the executable. nil means claudebin.Resolve — the daemon's
	// service PATH is launchd's minimal one (/usr/bin:/bin:/usr/sbin:/sbin) and
	// does NOT contain the usual install dirs, so a bare exec of "claude" fails
	// with ENOENT under the service while working fine in the operator's shell.
	// Only tests pass a non-nil Bin, to point the spawn at a fixture script.
	Bin func() (string, error)
}

// Result is the outcome of one completed spawn. It is deliberately a plain
// value: every engine maps it into its own Run type, because those types are
// part of each engine's public seam and its tests' stub returns.
type Result struct {
	SessionUUID string        // echoed back for the run↔session link
	ExitCode    int           // process exit status (0 = clean; -1 = never started, or timed out)
	TimedOut    bool          // true if the deadline fired — an OUTCOME, never an error
	Stderr      string        // tail of stderr (StderrTailBytes), for the error detail
	Output      string        // full stdout, only when Spec.CaptureStdout
	StdoutTail  string        // last Spec.StdoutTailBytes of stdout, only when that is > 0
	Duration    time.Duration // wall-clock spawn→exit, excluding the drain (which is teardown)
}

// Runner is the spawn seam. ClaudeRunner is production; an engine's tests
// substitute their own stub at their own Runner interface, one level up.
type Runner interface {
	Start(ctx context.Context, spec Spec) (*Result, error)
}
