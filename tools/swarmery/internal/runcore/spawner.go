package runcore

import (
	"bytes"
	"context"
	"log"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudebin"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procgroup"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// resolveBin is the default executable resolver for a Spec that leaves Bin nil,
// which is every production caller. A package var only so a test can assert the
// default is wired at all without a claude on the box — the same seam
// claudeprobe uses, and for the same reason.
var resolveBin = claudebin.Resolve

// StderrTailBytes caps the stderr kept on a Result. Every engine surfaces that
// tail in its own error column (dispatch_error, run_error, verify_detail), and
// all five capped it at the same 4 KiB before this package existed.
const StderrTailBytes = 4096

// drainGrace bounds the post-exit wait for the run's process group to empty out.
// It matters most where a service deletes the worktree the instant Start returns
// (phaserun/planrun): a survivor would be writing into a directory being removed
// under it.
const drainGrace = 5 * time.Second

// Args builds the canonical argv, pinned per engine in spawner_test.go:
//
//	-p --session-id <uuid> [--setting-sources S] [--permission-mode P]
//	[--agent A] [--model M] [--effort E] [--settings F]
//	[--append-system-prompt-file P] [extra…] -- <prompt>
//
// The prompt is LAST, after the end-of-options marker, and that is a
// constraint, not a choice: -p is the boolean --print and the prompt is the
// CLI's positional argument, so a prompt that began with a dash and sat among
// the flags was parsed as an option — the run then failed, or ran with flags
// nobody chose. After `--` it is data whatever it says. Every flag — a variadic one in extra included, such as
// verify's --disallowedTools — must come before the marker; the CLI accepts `--`
// with --session-id and with -r (probed against 2.1.308).
//
// A Resume spec swaps the head for `-r <uuid> -p` — the shape internal/api's
// resumeArgs emits — and keeps every remaining flag
// byte-identical, because a continuation that silently changed model, effort or
// permission mode would not be a continuation of the same run. Note in
// particular what NOT emitting --effort would mean here: the CLI's unpinned
// default is xhigh, so an "inherited" effort on a resume is the most expensive
// rung, not a cheap one.
//
// Prompt and SessionUUID are NOT trimmed: they are values, not flags, and a
// prompt's leading whitespace is the caller's business.
func Args(spec Spec) []string {
	args := []string{"-p", "--session-id", spec.SessionUUID}
	if spec.Resume {
		args = []string{"-r", spec.SessionUUID, "-p"}
	}
	if s := strings.TrimSpace(spec.SettingSources); s != "" {
		args = append(args, "--setting-sources", s)
	}
	// Omitting this is not a cosmetic difference: a headless run with no
	// permission mode auto-denies every Write/Edit and every un-allowlisted Bash
	// call — there is no approver in a headless run — and still exits 0, so the
	// work is recorded as a clean success that landed nothing. The resolution and
	// its escape hatch live in internal/claudeflags; the empty string here means
	// the caller resolved "omit".
	if m := strings.TrimSpace(spec.PermissionMode); m != "" {
		args = append(args, "--permission-mode", m)
	}
	if a := strings.TrimSpace(spec.Agent); a != "" {
		args = append(args, "--agent", a)
	}
	if m := strings.TrimSpace(spec.Model); m != "" {
		args = append(args, "--model", m)
	}
	// Beside --model, because the two answer one question together: which brain,
	// and how hard it thinks. Omitting this does NOT pick a cheap default — the
	// CLI's own is xhigh — so every engine resolves it through
	// claudeflags.Effort and "" here means an explicit "off".
	if e := strings.TrimSpace(spec.Effort); e != "" {
		args = append(args, "--effort", e)
	}
	// After --agent deliberately: the settings file is what enables the plugin the
	// agent ships in, and planrun emitted it last for that reason.
	if f := strings.TrimSpace(spec.SettingsFile); f != "" {
		args = append(args, "--settings", f)
	}
	if f := strings.TrimSpace(spec.PromptFile); f != "" {
		args = append(args, "--append-system-prompt-file", f)
	}
	args = append(args, spec.ExtraArgs...)
	return append(args, "--", spec.Prompt)
}

// ClaudeRunner is the production spawner: one argv builder, one env merge, one
// process-group isolate + drain, one exit ladder.
type ClaudeRunner struct {
	// Engine names the frontend for the drain warning ("dispatch", "phaserun",
	// …). It only reaches log lines, and it is a field rather than a Spec value
	// because it describes the caller, not the run.
	Engine string
}

// Start spawns the run and BLOCKS until the process exits and its process group
// is drained. The async seam is the caller's goroutine, not this method — that is
// what keeps exit handling and slot release in one place in every engine.
//
// The three-way outcome ladder is the contract every engine already spoke:
//
//	deadline fired  → (Result{TimedOut: true, ExitCode: -1}, nil)  an outcome
//	nonzero exit    → (Result{ExitCode: n}, nil)                   an outcome
//	could not start → (Result{ExitCode: -1}, err)                  an error
//
// A timeout and a nonzero exit are things that HAPPENED and each engine routes
// them (stamp failed, mark timeout, grade INCONCLUSIVE). Only a process that
// never ran — PATH miss, fork failure — is an error, because there is no outcome
// to route.
func (r ClaudeRunner) Start(ctx context.Context, spec Spec) (*Result, error) {
	if spec.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, spec.Timeout)
		defer cancel()
	}

	resolve := spec.Bin
	if resolve == nil {
		resolve = resolveBin
	}
	bin, err := resolve()
	if err != nil {
		// Resolution failed before anything was spawned, so there is no
		// duration and no stderr to report — only the missing binary.
		return &Result{SessionUUID: spec.SessionUUID, ExitCode: -1}, err
	}

	start := time.Now()
	cmd := spawncount.CommandContext(ctx, "runcore.claude", bin, Args(spec)...)
	cmd.Dir = spec.Cwd
	// The env comes from the caller's RESOLUTION, never from cmd.Dir: cmd.Dir is
	// usually a worktree, and the caller resolved the run's PROJECT once — account
	// and estate — before building the Spec. A zero Resolution adds nothing, so an
	// unresolved run's cmd.Env is os.Environ() minus the scrubbed tokens plus the
	// session budget entries, with the boot-time node dir moved to the head of
	// PATH — nothing else (spawnEnv, pinned in spawner_test.go).
	//
	// SpawnEnvResolved is the single composition every swarmery spawn uses: the
	// account's config dir, the account's store (back-compat), then the ESTATE's
	// store, which wins a name collision — the ONLY channel for MCP credentials
	// that works on every seam. A settings `env` block cannot replace it: of the
	// three setting sources it expands only under `user`, which is account-keyed,
	// and the seams that pass --setting-sources project,local shut that tier off
	// entirely. (planning, planrun and phaserun pass it only when nothing they
	// depend on lives there — runsettings.ProjectStack — so the user tier can be live
	// for them; never a channel to rely on; a --settings file's env block also expands, but only where a seam
	// passes one.) It also removes
	// an inherited CLAUDE_CONFIG_DIR for a project EXPLICITLY bound to the default
	// account, so a config dir baked into the daemon's plist cannot override the
	// operator's binding. An unbound project gets os.Environ() back untouched.
	//
	// The budget is constructed ONCE, here, and feeds both the env below and the
	// watchdog registration after cmd.Start — so what the session is told and what
	// it is held to cannot disagree. A spec with a Grant takes every number from
	// it (fixed at admission); a spec without one resolves it per spawn as before.
	budget := spawnBudget(spec.Grant)
	pin := CurrentNodePin()
	cmd.Env = spawnEnv(os.Environ(), spec.Resolution, budget, capFilePath(), pin.Dir)
	// The caller's own per-spawn additions (phaserun's SWARMERY_PHASE_DOC today)
	// — after every composed layer above, so none of them can drop or shadow a
	// value the engine deliberately set.
	cmd.Env = append(cmd.Env, spec.ExtraEnv...)
	// The ownership tag (D-7), composed LAST — after spawnEnv's account, scrub and
	// session-budget layers — so nothing above can drop or replace it: every
	// process this run starts inherits SWARMERY_RUN_SESSION=<uuid>, which is how
	// the reap below recognises a descendant that escaped the process group.
	// WithTag also strips a tag the daemon itself inherited, and tags nothing for a
	// session id that is not a canonical uuid.
	cmd.Env = procreap.WithTag(cmd.Env, spec.SessionUUID)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	// stdout is the assistant text. Only verify parses it (the verdict lives
	// there); everyone else ingests the transcript independently and leaves
	// cmd.Stdout nil so the child writes to /dev/null. That default is load-
	// bearing, not laziness: attaching a writer puts a pipe between the daemon and
	// every run whose output nobody reads.
	var (
		stdout     bytes.Buffer
		stdoutTail *tailBuffer
	)
	switch {
	case spec.CaptureStdout:
		cmd.Stdout = &stdout
	case spec.StdoutTailBytes > 0:
		stdoutTail = &tailBuffer{max: spec.StdoutTailBytes}
		cmd.Stdout = stdoutTail
	}

	// Own process group: a timeout or cancel must reach the run's WHOLE tree
	// (shells, tools, MCP servers, sub-agents), and Wait must not block on a pipe
	// an orphan still holds.
	procgroup.Isolate(cmd, 0)

	// A stop (timeout or cancel) snapshots the run's process tree BEFORE the group
	// kill: once the claude leader is gone its children are reparented and the tree
	// can no longer be walked, and the snapshot is the ownership proof for a
	// descendant that escaped the group AND cleared its environment. The group
	// kill itself is procgroup's, unchanged.
	var (
		treeMu sync.Mutex
		tree   []procreap.Proc
	)
	groupCancel := cmd.Cancel
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			if snap, err := procreap.Descendants(cmd.Process.Pid); err == nil {
				treeMu.Lock()
				tree = snap
				treeMu.Unlock()
			}
		}
		return groupCancel()
	}

	// Start + Wait rather than Run: between the two the run is registered with the
	// process-tree watchdog (procbudget), which enforces the same budget the env
	// above announces — test workers, tree memory, per-command time — on the live
	// tree. It is removed only after the teardown below. The session_runtime row
	// is written only for a child that actually started, and before it can
	// finish — a run that never started has no runtime to record.
	untrack := func() {}
	runErr := cmd.Start()
	if runErr == nil {
		untrack = trackRun(spec.SessionUUID, cmd.Process.Pid, budget)
		if rec := runtimeRecorder(); rec != nil {
			rec(sessionRuntime(spec.SessionUUID, pin, cmd.Env))
		}
		runErr = cmd.Wait()
	}
	elapsed := time.Since(start) // the run's own wall clock — the drain below is teardown

	// Wait only guarantees the leader is reaped.
	if cmd.Process != nil && procgroup.Drain(cmd.Process.Pid, drainGrace) {
		log.Printf("warning: %s: uuid=%s left processes behind; killed the run's process group", r.Engine, spec.SessionUUID)
	}
	// The group drain cannot reach a descendant that moved to a group of its own
	// (job control, setsid, worker pools) — reap those by tag ∪ stop-time tree.
	treeMu.Lock()
	snap := tree
	treeMu.Unlock()
	reapSession(r.Engine, spec.SessionUUID, snap)
	untrack()

	res := &Result{
		SessionUUID: spec.SessionUUID,
		Stderr:      Tail(stderr.String(), StderrTailBytes),
		Duration:    elapsed,
	}
	if spec.CaptureStdout {
		res.Output = stdout.String()
	}
	res.StdoutTail = stdoutTail.String()

	if ctx.Err() == context.DeadlineExceeded {
		res.TimedOut = true
		res.ExitCode = -1
		return res, nil
	}
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			res.ExitCode = ee.ExitCode()
			res.Signal = exitSignal(ee)
			return res, nil
		}
		res.ExitCode = -1
		return res, runErr
	}
	res.ExitCode = 0
	return res, nil
}

// spawnEnv is the one env composition every spawn gets, in this order:
//
//  1. claudeacct.SpawnEnvResolved — account config dir and the account/estate
//     secret stores (see Start).
//  2. scrubVCSTokens — on by default (ScrubVCSTokensEnv; "0" opts out): strip
//     code-host tokens and CLI config dirs AFTER the composition, so neither the
//     daemon's env nor an account/estate store can hand an agent gh/glab
//     credentials. Nothing an agent does needs them: the daemon lands work
//     itself through internal/repoprovider, from its own process and env.
//  3. the session budget — test workers, GOFLAGS -p, the CPU-cap preload, the
//     memory budget of the session tree and the command time limit. LAST, so a
//     store cannot widen it. It reaches every seam (verify, planning, extract
//     too) and every process the session starts — sub-agents and MCP servers
//     included. That is harmless by construction: each entry only lowers a
//     parallelism default or names a limit the hook and watchdog enforce, and the
//     preload is a no-op without SWARMERY_CPU_CAP.
//  4. the node pin — nodeDir (the daemon's boot-time spawnpath.ResolveNode)
//     becomes the FIRST PATH entry, exactly once, so every session this daemon
//     spawns resolves the same `node` (and its npm/npx). LAST, so neither an
//     account/estate store nor anything above can reorder it. "" pins nothing.
//
// capFile is the installed cpu-cap.cjs, "" when it is not on disk.
func spawnEnv(base []string, res claudeacct.Resolution, budget SessionBudget, capFile, nodeDir string) []string {
	env := claudeacct.SpawnEnvResolved(base, res)
	env = scrubVCSTokens(env)
	env = budget.Env(env, capFile)
	return withNodeDir(env, nodeDir)
}

// reapSession terminates whatever the run left outside its process group and
// logs it. It runs on every end path of Start — natural exit, spec.Timeout, and a
// caller's cancel — because all three return through cmd.Start/cmd.Wait. Shared with the
// adoption watcher (adopt.go), whose runs never pass through Start.
func reapSession(engine, uuid string, tree []procreap.Proc) {
	n, err := procreap.ReapSet(uuid, tree, procreap.DefaultGrace)
	if err != nil {
		log.Printf("warning: %s: uuid=%s: escaped-process reap skipped: %v", engine, uuid, err)
		return
	}
	if n > 0 {
		log.Printf("warning: %s: uuid=%s left %d process(es) outside its process group; terminated them", engine, uuid, n)
	}
}

// AccountFor resolves a run's PROJECT path into the Resolution its Spec
// carries — account and estate, through claudeacct.Resolve's walk. The empty-path
// guard is load-bearing: a binding path is joined onto its argument
// unconditionally, so "" would be read as a RELATIVE path against the daemon's
// OWN working directory and bind the run to whatever unrelated settings file
// happens to sit there. An empty projectPath short-circuits to the zero
// Resolution before any file is read.
//
// Callers that resolve once per task themselves (dispatch, verify, planning)
// call claudeacct.Resolve directly and set Spec.Resolution.
func AccountFor(projectPath string) claudeacct.Resolution {
	if projectPath == "" {
		return claudeacct.Resolution{}
	}
	return claudeacct.Resolve(projectPath)
}

// tailBuffer is an io.Writer keeping only the last max bytes written — enough for
// a classifier's fixed markers (a no-login run dies after one short line) without
// buffering a whole session transcript.
type tailBuffer struct {
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

// String tolerates the nil buffer of a run that captured no tail.
func (t *tailBuffer) String() string {
	if t == nil {
		return ""
	}
	return string(t.buf)
}
