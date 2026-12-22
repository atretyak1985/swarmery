package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// resumePermEnv is this spawn site's --permission-mode knob (internal/claudeflags
// owns the resolution and the "off" escape hatch). A resumed turn is as headless
// as the initial run: nobody can answer a permission prompt, so without the flag
// the CLI refuses every write — including writes INSIDE the session's allowed
// directories, reported as "may only create or modify files in the allowed
// working directories" — and the process still exits 0. That is silent data loss
// for any resume whose product is files: the planning wizard writes its plan on
// the PROCEED turn, which is a resume, so the plan only ever existed in a reply.
const resumePermEnv = "SWARMERY_RESUME_PERMISSION_MODE"

// resumeArgs is the argv of one resume spawn, split out so the flags are
// assertable without spawning a process (mirrors runcore.Args). model is
// o carries the flags of the run being continued (see resumeOrigin): the model
// the session already speaks as, its agent, and its setting sources. It used to
// be a bare `model string` that the composer passed EMPTY — so the composer's
// every reply ran on the account default (Fable, ~2× Opus) inside a session the
// engine had pinned to Opus. The planning wizard always passed its own model and
// so never had that bug; now neither does the composer.
func resumeArgs(sessionUUID, text string, o resumeOrigin) []string {
	args := []string{"-r", sessionUUID, "-p", "--output-format", "json"}
	if m := strings.TrimSpace(o.Model); m != "" {
		args = append(args, "--model", m)
	}
	if e := strings.TrimSpace(o.Effort); e != "" {
		args = append(args, "--effort", e)
	}
	// --agent and --setting-sources are what make this a CONTINUATION rather
	// than a new conversation that happens to share a transcript: the turn runs
	// as the agent the original run ran as, under the same settings stack. Both
	// are empty for a session swarmery did not spawn, and then nothing changes.
	if a := strings.TrimSpace(o.Agent); a != "" {
		args = append(args, "--agent", a)
	}
	if s := strings.TrimSpace(o.SettingSources); s != "" {
		args = append(args, "--setting-sources", s)
	}
	// After --agent, exactly as runcore.Args emits it, and for the same reason:
	// the settings file is what enables the plugin the agent ships in. planrun
	// and phaserun run in worktrees under ~/.swarmery, which discover no
	// .claude/settings.json of their own, so dropping this on a resume left the
	// turn with none of the project's enabled plugins — and an --agent naming
	// one of them then resolves to nothing at all. lookupResumeOrigin will not
	// hand back an agent it could not recover a settings file for.
	if f := strings.TrimSpace(o.SettingsFile); f != "" {
		args = append(args, "--settings", f)
	}
	if f := strings.TrimSpace(o.PromptFile); f != "" {
		args = append(args, "--append-system-prompt-file", f)
	}
	// The mode and lists of the run being continued (resumeOrigin.Site): an
	// executor keeps bypass plus its deny list, a reader or the planner gets
	// dontAsk plus its allow-list, a foreign session gets no flag.
	// The origin site's knob first, then this site's, then the global; a foreign
	// session is clamped to no flag / dontAsk / plan whatever a knob says.
	args = append(args, claudeflags.ModeArgsFor(o.Site, o.PermEnv, resumePermEnv)...)
	args = append(args, claudeflags.AllowedToolsArgs(o.AllowedTools)...)
	// The origin's deny list: --disallowedTools is variadic, so it is the last
	// flag before the end-of-options marker.
	args = append(args, o.DenyArgs...)
	// The message is the CLI's positional prompt (-p is the boolean --print):
	// last, after the end-of-options marker, so a message that begins with a
	// dash is data rather than a flag — the same rule as runcore.Args.
	return append(args, "--", text)
}

// resumeSettings resolves the resume spawn ONCE and composes its settings file
// from that resolution: the admitted estate's EstateKeys over the file the
// origin run was lent (o.SettingsFile, recovered by lookupResumeOrigin), which
// is therefore the Fallback — with no admitted estate the resume's argv stays
// byte-identical. The resolution is the session's PROJECT: Resolve walks a
// daemon worktree cwd from its source checkout (claudeacct/worktreesrc.go), so
// a worktree never composes an estate-less file. It is returned for the env as
// well, so D5's git probe runs once per resume.
func resumeSettings(cwd, account string, o resumeOrigin) (claudeacct.Resolution, resumeOrigin) {
	res := claudeacct.Resolve(cwd)
	o.SettingsFile = runsettings.Compose("resume", res, runsettings.Inputs{Fallback: o.SettingsFile})
	// The user tier is the session's own account's.
	return res, o.withStack(res.WithAccount(account), cwd)
}

// errResumeCwdGone reports that the directory a session recorded as its cwd no
// longer exists. The common case is a phase or plan run: the daemon removes the
// run's worktree the moment the run ends (keeping only the branch), while the
// session row keeps pointing at it. Resuming there would drop the agent into a
// deleted directory — it would read no repo, and nothing it wrote could be
// committed — so the resume is refused instead of silently doing nothing useful.
var errResumeCwdGone = errors.New("session working directory no longer exists")

// startResume spawns `claude -r <uuid> -p <text>` in cwd with single-flight per
// session uuid (msgInFlight), sessionMessageTimeout, and session_updated edges.
// It is the ONE resume spawner: both the composer (PostSessionMessage) and the
// planning-wizard endpoints go through it, so a wizard answer and a composer
// message can never race the same transcript — they contend on the same map.
//
// account is the sessions row's account key — the resume MUST run under the same
// Claude config dir the transcript was written in, or `claude -r` reports "No
// conversation found with session ID" and the caller's action silently fails.
//
// onExit (nil ok) runs after the process exits, BEFORE the slot is released, so
// its state change (planning rolls status back to awaiting_answer on error) is
// already visible when the final session_updated frame goes out. Returns
// (false, nil) when a resume is already in flight for uuid; a non-nil err means
// the claude binary could not be resolved (nothing was spawned).
func startResume(sessionID int64, sessionUUID, cwd, account, text string, o resumeOrigin, onExit func(err error)) (started bool, err error) {
	// Cheapest, most specific reject first: a vanished cwd is a state error the
	// caller must explain to the operator, not a missing-binary condition.
	if fi, statErr := os.Stat(cwd); statErr != nil || !fi.IsDir() {
		return false, fmt.Errorf("%w: %s", errResumeCwdGone, cwd)
	}
	bin, binErr := claudeBin()
	if binErr != nil {
		return false, binErr
	}

	ctx, cancel := context.WithTimeout(context.Background(), sessionMessageTimeout)
	msgInFlightMu.Lock()
	if _, busy := msgInFlight[sessionUUID]; busy {
		msgInFlightMu.Unlock()
		cancel()
		return false, nil
	}
	msgInFlight[sessionUUID] = resumeRun{cancel: cancel, startedAt: time.Now()}
	msgInFlightMu.Unlock()

	log.Printf("session_message: resume session id=%d uuid=%s cwd=%q account=%q (%d chars)", sessionID, sessionUUID, cwd, account, len(text))
	go runSessionMessage(ctx, cancel, sessionID, bin, sessionUUID, cwd, account, text, o, onExit)
	return true, nil
}

// resumeInFlight reports whether a headless resume is currently running for a
// session uuid — the planning service's "process alive" seam (its raw-fallback
// parsing and stale-generating reconcile must not fire mid-resume).
func resumeInFlight(sessionUUID string) bool {
	msgInFlightMu.Lock()
	_, ok := msgInFlight[sessionUUID]
	msgInFlightMu.Unlock()
	return ok
}

// runSessionMessage spawns the detached resume run. It does not parse stdout —
// the ingest watcher is the source of truth for the resulting turns; here we
// only log completion/failure and publish session_updated at the run's edges so
// the composer flips to Stop (and back) while it is in flight. onExit (nil ok)
// observes the process outcome before the slot release (see startResume).
func runSessionMessage(ctx context.Context, cancel context.CancelFunc, id int64, bin, sessionUUID, cwd, account, text string, o resumeOrigin, onExit func(err error)) {
	var runErr error
	defer func() {
		if onExit != nil {
			onExit(runErr)
		}
		cancel()
		msgInFlightMu.Lock()
		delete(msgInFlight, sessionUUID)
		msgInFlightMu.Unlock()
		publishSessionUpdated(id) // resumeInFlight is now false → composer shows Send
	}()
	publishSessionUpdated(id) // resumeInFlight is now true → composer shows Stop

	res, o := resumeSettings(cwd, account, o)
	cmd := spawncount.CommandContext(ctx, "api.resume-claude", bin, resumeArgs(sessionUUID, text, o)...)
	cmd.Dir = cwd
	// The two axes come from two different places, and this is the one seam
	// where that is visible:
	//
	//   - the ACCOUNT is the sessions row's. The transcript `claude -r` must find
	//     lives under the config dir of the account that WROTE it, so a pin that
	//     changed since — or the cwd's own resolution — must not re-home the
	//     resume onto a config dir whose projects/ has no such session;
	//   - the ESTATE comes from cwd. The credentials an MCP server needs belong
	//     to the project tree the session runs in, whichever account pays; a
	//     worktree cwd maps back to its source checkout inside Resolve.
	//
	// SpawnEnvResolved is the composition every swarmery spawn uses — config dir,
	// account store, estate store; an inherited CLAUDE_CONFIG_DIR removed for an
	// explicit default account — and hands os.Environ() back untouched when
	// neither axis adds anything.
	//
	// This is a forced composition site (D5): WithAccount forces the payer, and
	// the account's store is released only when the cwd INDEPENDENTLY resolves
	// the same key under a rung that store admits (or the store is rootless) —
	// so a session a foreign binding once re-homed onto an account never
	// unlocks that account's credentials by being resumed. The estate still
	// comes from the cwd, admitted by its own store's roots.
	cmd.Env = claudeacct.SpawnEnvResolved(os.Environ(), res.WithAccount(account))
	if o.NoConnectors {
		cmd.Env = append(cmd.Env, runcore.NoConnectorsEnv()...)
	}
	// Own process group: a daemon restart (make install / launchd job stop)
	// SIGKILLs the daemon's process group — without this, every in-flight
	// dashboard-driven session dies mid-turn. Detached children survive as
	// procwatch 'orphaned' and finish their work.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		runErr = err
		log.Printf("session_message: resume uuid=%s ended: %v — output: %s", sessionUUID, err, truncateOutput(string(out), 500))
		return
	}
	log.Printf("session_message: resume uuid=%s completed", sessionUUID)
}
