// Package verify is auto-verification (fusion phase 6). After a dispatched
// session ends in_review WITHOUT an honest-exit sentinel, a bounded READ-ONLY
// headless `claude -p` run grades the task's acceptance criteria against the
// work on its swarm/<id> branch and stamps tasks.verify_verdict = pass | fail |
// inconclusive automatically. FAIL spawns at most `retry budget (3,
// root-inherited)` fix tasks; INCONCLUSIVE is first-class and spawns NOTHING
// (verification could not conclude != criteria unmet — DESIGN.md §4.6). A
// tree-hash cache skips re-verifying an unchanged worktree; a stale-run reaper
// unsticks zombie runs; startup heal reclaims rows a crashed daemon left running.
//
// Every process boundary is an interface (Runner for `claude`, worktree.Trees
// for git) so unit tests run against stubs with no real process spawned —
// mirroring internal/dispatch and internal/provision. The Service holds *sql.DB
// but every write goes through its own small method set (single-writer
// discipline); no ad-hoc db.Exec leaks into callers.
package verify

import (
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// Config bounds the verifier.
type Config struct {
	// Enabled is the master kill-switch for the AUTO trigger: SWARMERY_AUTOVERIFY=0
	// (or false/off) disables auto-verification on dispatched-run exit. The manual
	// POST /api/tasks/{id}/verify endpoint still works when disabled. Default
	// enabled. Read once at construction (mirrors dispatch's dispatchEnabled).
	Enabled bool
	// Concurrency is the verification semaphore size (default 1) so parallel tasks
	// don't stack compiles/test runs. SWARMERY_VERIFY_CONCURRENCY.
	Concurrency int
	// RunTimeout is the hard per-run wall clock of a board task's verifier, and
	// the FLOOR of a phase verifier's budget (Budget). SWARMERY_VERIFY_TIMEOUT_MIN.
	RunTimeout time.Duration
	// MaxRunTimeout is the CEILING of a phase verifier's budget: the measured
	// suites scale the budget up to here and no further, because a long budget
	// holds the verification slot that long. SWARMERY_VERIFY_TIMEOUT_MAX_MIN.
	MaxRunTimeout time.Duration
	// MaxDiffFiles refuses verification of a change spanning more files than a
	// bounded read-only pass can conclude on, stamping INCONCLUSIVE with the count
	// instead of spending a whole RunTimeout to reach the same answer.
	// SWARMERY_VERIFY_MAX_DIFF_FILES; 0 disables the bound.
	//
	// Unlike the no-progress bound in dispatch this one IS env-overridable: the
	// right value is a property of the repository being verified, not of the
	// daemon, and the refusal message names the variable so an operator who hits
	// the bound legitimately can raise it.
	MaxDiffFiles int
	// RetryBudget is the max fix tasks per ROOT task (Fusion default 3).
	RetryBudget int
	// StaleAfter is how long a `running` verification_runs row may live before the
	// reaper marks it error + stamps the task inconclusive (Fusion 6h; ours 2h for
	// headless runs).
	StaleAfter time.Duration
	// DaemonPort is the port this daemon's HTTP API listens on. Every verifier
	// run is denied curl/wget/http to it (DaemonDenyPatterns) and told not to
	// call it. The composition root sets it from `serve --port`, whose default is
	// SWARMERY_PORT: the flag can override the env, so the flag's value is the
	// port actually served. ConfigFromEnv only fills the default.
	DaemonPort int
}

// Config defaults. Exported so tests and docs reference one source of truth.
const (
	DefaultConcurrency = 1
	DefaultRunTimeout  = 15 * time.Minute
	DefaultRetryBudget = 3
	DefaultStaleAfter  = 2 * time.Hour
	// DefaultMaxDiffFiles is sized so an ordinary feature branch passes untouched
	// and only a sprawling change trips it. It is a refusal-to-spend bound, not a
	// quality bar: the verdict it produces is INCONCLUSIVE, never FAIL.
	DefaultMaxDiffFiles = 40
	// DefaultDaemonPort is the daemon's own default port (cmd/swarmery's
	// defaultPort), used when nothing set Config.DaemonPort.
	DefaultDaemonPort = claudeflags.DefaultDaemonPort
)

// DefaultMaxRunTimeout caps a phase verifier's budget (Budget's ceiling) when
// SWARMERY_VERIFY_TIMEOUT_MAX_MIN is unset. It stays under DefaultStaleAfter, so
// the reaper never marks a verifier still inside its budget as stalled.
//
// A typed variable rather than a constant: the phase's test-first suite compares
// it against a literal in one boolean expression, which go vet's bools check
// reports as suspect when both sides are constants. Treat it as read-only.
var DefaultMaxRunTimeout = 90 * time.Minute

// ConfigFromEnv builds a Config from SWARMERY_* env, falling back to the
// conservative defaults for any unset/invalid value.
func ConfigFromEnv() Config {
	c := Config{
		Enabled:     autoVerifyEnabled(),
		Concurrency: DefaultConcurrency,
		RunTimeout:  DefaultRunTimeout,
		RetryBudget: DefaultRetryBudget,

		MaxRunTimeout: DefaultMaxRunTimeout,
		StaleAfter:    DefaultStaleAfter,

		MaxDiffFiles: DefaultMaxDiffFiles,
		DaemonPort:   DefaultDaemonPort,
	}
	if v := envPositiveInt("SWARMERY_VERIFY_CONCURRENCY"); v > 0 {
		c.Concurrency = v
	}
	if v := envPositiveInt("SWARMERY_VERIFY_TIMEOUT_MIN"); v > 0 {
		c.RunTimeout = time.Duration(v) * time.Minute
	}
	if v := envPositiveInt("SWARMERY_VERIFY_TIMEOUT_MAX_MIN"); v > 0 {
		c.MaxRunTimeout = time.Duration(v) * time.Minute
	}
	// -1 (or any negative) disables the bound explicitly; envPositiveInt cannot
	// express that, so read the raw value for the disable case.
	if raw := strings.TrimSpace(settings.Getenv("SWARMERY_VERIFY_MAX_DIFF_FILES")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			c.MaxDiffFiles = v
		}
	}
	return c
}

// autoVerifyEnabled reports the kill-switch state: SWARMERY_AUTOVERIFY=0/false/off
// disables the auto trigger. Default (unset) is enabled. Mirrors dispatchEnabled.
func autoVerifyEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(settings.Getenv("SWARMERY_AUTOVERIFY")))
	return v != "0" && v != "false" && v != "off"
}

// envPositiveInt parses a strictly-positive int from env; 0 signals "unset or
// invalid, use the default".
func envPositiveInt(key string) int {
	s := strings.TrimSpace(settings.Getenv(key))
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
