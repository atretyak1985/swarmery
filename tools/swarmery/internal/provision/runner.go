// Package provision owns the "enable pack → install + generate" pipeline: a
// mocked Runner (the only seam touching the real claude binary), a pack→action
// policy map, and a Service that enqueues single-flight jobs with durable status.
package provision

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudebin"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// Runner executes the claude binary. It is the ONLY seam that touches a real
// process — every test injects a stub. Mirrors internal/improve.Runner.
type Runner interface {
	// Claude runs `claude <args...>` with cwd=dir (dir=="" inherits the daemon
	// cwd), feeding stdin (""=none), and returns trimmed stdout. A non-nil error
	// carries a stderr tail. The daemon's launchd PATH must contain `claude`
	// (already ensured for the serena/graphify tool dashboards).
	Claude(ctx context.Context, dir, stdin string, args ...string) (string, error)
}

// stderrTailBytes caps how much captured stderr lands in the error (and thus in
// provision_jobs.error).
const stderrTailBytes = 4096

// DefaultModel pins headless generator runs: without --model the CLI inherits
// the account default (Fable-5 here — 2× the Opus price). Full ID, not an
// alias — aliases re-resolve over time.
const DefaultModel = "claude-opus-5-5"

// permEnv is this spawn site's --permission-mode knob (internal/claudeflags owns
// the resolution and the "off" escape hatch). Used by the generate step in
// service.go, whose product is files on disk.
const permEnv = "SWARMERY_PROVISION_PERMISSION_MODE"

// effortEnv is this spawn site's --effort knob; internal/claudeflags owns the
// resolution, the validation and the "off" escape hatch.
const effortEnv = "SWARMERY_PROVISION_EFFORT"

// DefaultEffort pins how hard a generator run thinks. A pack's generate action
// reads a whole repository and writes a derived artifact (architecture-out/**
// for the architecture pack) — real analysis, and one an operator waits on and
// then trusts — so it is pinned high rather than down. Pinned at all because
// the unpinned value is the CLI's xhigh, chosen by nobody. Phase 7 re-measures.
const DefaultEffort = "high"

// ClaudeRunner is the production Runner: it resolves the claude binary through
// internal/claudebin, the same pattern internal/improve and every other
// daemon-launched spawn use — a bare PATH lookup is not enough under launchd.
type ClaudeRunner struct{}

func (ClaudeRunner) Claude(ctx context.Context, dir, stdin string, args ...string) (string, error) {
	// launchd hands the daemon a minimal PATH (/usr/bin:/bin:/usr/sbin:/sbin) that
	// omits every usual install dir, so a bare exec of "claude" fails with ENOENT
	// under the service while working in the operator's shell. Resolve explicitly.
	bin, err := claudebin.Resolve()
	if err != nil {
		return "", err
	}

	// ONE resolution for this spawn when dir names a project, feeding both the
	// env (below) and the settings composer. The admitted estate's composed
	// settings are PREPENDED: every provision call is a subcommand (`plugin
	// install …`, `plugin marketplace …`) and --settings is a ROOT option, which
	// the CLI parses only before the subcommand. dir=="" names no project (see
	// below): no resolution, no flag.
	var res claudeacct.Resolution
	if dir != "" {
		res = claudeacct.Resolve(dir)
		if f := runsettings.Compose("provision", res, runsettings.Inputs{}); f != "" {
			args = append([]string{"--settings", f}, args...)
		}
	}
	cmd := spawncount.CommandContext(ctx, "provision.claude", bin, args...)
	// Resolving the account from `dir` is correct HERE — and only here and in
	// planning. A provision run's dir IS the project path, so it carries the
	// project's .claude/settings.local.json. dispatch and verify look the same but
	// are not: their cwd is a worktree with no settings file, which is why they
	// take the key from the caller instead (plan A3).
	//
	// dir=="" means "inherit the daemon cwd" and names no project at all —
	// resolving a binding for "" would probe a RELATIVE .claude/settings.local.json
	// and could bind the run to whatever project the daemon happens to sit in, so
	// SpawnEnvFor hands os.Environ() back untouched for it. A bound project gets
	// its config dir AND its secret store — the same composition every other
	// swarmery spawn uses.
	if dir != "" {
		cmd.Dir = dir
	}
	// An unbound project ⇒ a byte-identical copy of os.Environ().
	// SpawnEnvResolved over the resolution above is exactly what
	// SpawnEnvFor(os.Environ(), dir) computed.
	if dir == "" {
		cmd.Env = os.Environ()
	} else {
		cmd.Env = claudeacct.SpawnEnvResolved(os.Environ(), res)
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	joined := "claude " + strings.Join(args, " ")
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("%s timed out; stderr: %s", joined, tail(errb.String(), stderrTailBytes))
		}
		return "", fmt.Errorf("%s: %w; stderr: %s", joined, err, tail(errb.String(), stderrTailBytes))
	}
	return strings.TrimSpace(out.String()), nil
}

// tail returns the last ≤ n bytes of s, trimmed.
func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[len(s)-n:]
	}
	return s
}
