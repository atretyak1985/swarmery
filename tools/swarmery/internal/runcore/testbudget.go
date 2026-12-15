package runcore

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore/cpucap"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// The session budget: how much of the machine ONE spawned session may use, so
// that SWARMERY_MAX_RUNS sessions running at once fit the box together. The
// daemon already bounds how many sessions run; these bound what each one runs
// inside — test workers, memory of its process tree, and how long one test or
// build command may take. Every value is computed per spawn from the daemon's
// env and the machine, and carried into the session's env, where the
// PreToolUse hook and the watchdog read it.
const (
	// TestBudgetEnv is the per-session test-worker count. Daemon side it is the
	// setting (positive integer | off | unset = derived); session side it is the
	// resolved number.
	TestBudgetEnv = "SWARMERY_TEST_WORKERS"
	// CPUCapEnv is what the cpu-cap.cjs preload caps os.cpus() and
	// os.availableParallelism() to: the budget + 1, because jest's default pool
	// is availableParallelism() − 1.
	CPUCapEnv = "SWARMERY_CPU_CAP"
	// SessionMemEnv is the memory budget of one session's process tree, in MB
	// (positive integer | off | unset = derived).
	SessionMemEnv = "SWARMERY_SESSION_MEM_MB"
	// VerifyMemEnv is a verification's own memory budget in MB (positive
	// integer | off | unset = the session budget): a verifier often runs a
	// heavier suite than the executor that wrote the code (VerifyMemBudget).
	VerifyMemEnv = "SWARMERY_VERIFY_MEM_MB"
	// CmdTimeoutEnv is the wall-clock limit of one Bash-tool command subtree
	// that runs a test or build runner (Go duration | off | unset = 30m).
	CmdTimeoutEnv = "SWARMERY_CMD_TIMEOUT"
	// DefaultCmdTimeout is CmdTimeoutEnv's default.
	DefaultCmdTimeout = 30 * time.Minute

	nodeOptionsEnv = "NODE_OPTIONS"
	goFlagsEnv     = "GOFLAGS"

	// budget sources, as the startup log names them
	sourceDefault = "default"
	sourceEnv     = "env"
	sourceOff     = "off"
	sourceInvalid = "invalid" // junk in the env: the default applies, with a warning
	sourceNoRAM   = "no-ram"  // total RAM unreadable: the memory rule is off
	sourceGrant   = "grant"   // the run's admission grant: fixed at admission, immutable for the session
)

// reservedCPUs stay out of the worker budget: the daemon, the claude processes
// themselves and the operator's own work need somewhere to run.
const reservedCPUs = 2

// TestWorkerBudget is D-5: max(1, floor((numCPU − 2) / maxRuns)). raw is the
// daemon's SWARMERY_TEST_WORKERS: a positive integer wins, "off" disables the
// budget (off = true: inject nothing), and anything else — a typo included —
// means the default, never "unbounded" (MaxRunsFromEnv's stance).
func TestWorkerBudget(numCPU, maxRuns int, raw string) (n int, off bool) {
	n, src := testWorkerBudget(numCPU, maxRuns, raw)
	return n, src == sourceOff
}

func testWorkerBudget(numCPU, maxRuns int, raw string) (int, string) {
	switch v, src := parseCount(raw); src {
	case sourceOff:
		return 0, sourceOff
	case sourceEnv:
		return v, sourceEnv
	default:
		if maxRuns <= 0 {
			maxRuns = DefaultMaxRuns
		}
		return max(1, (numCPU-reservedCPUs)/maxRuns), src
	}
}

// SessionMemBudgetMB is D-8: floor(totalRAMMB × 0.75 / maxRuns) — 48 GB and four
// runs give 9216 MB. raw is SWARMERY_SESSION_MEM_MB: a positive integer wins,
// "off" disables the rule, junk means the default. An unknown total RAM
// (totalRAMMB <= 0: the read failed) turns the derived rule off rather than
// guessing a number that could kill a healthy run.
func SessionMemBudgetMB(totalRAMMB, maxRuns int, raw string) (mb int, off bool) {
	mb, src := sessionMemBudgetMB(totalRAMMB, maxRuns, raw)
	return mb, src == sourceOff || src == sourceNoRAM
}

func sessionMemBudgetMB(totalRAMMB, maxRuns int, raw string) (int, string) {
	v, src := parseCount(raw)
	switch {
	case src == sourceOff:
		return 0, sourceOff
	case src == sourceEnv:
		return v, sourceEnv
	case totalRAMMB <= 0:
		return 0, sourceNoRAM
	}
	if maxRuns <= 0 {
		maxRuns = DefaultMaxRuns
	}
	return max(1, totalRAMMB*3/(4*maxRuns)), src
}

// VerifyMemBudget is a verification's memory budget: raw is
// SWARMERY_VERIFY_MEM_MB — a positive integer replaces sessionMB, "off" turns
// the rule off (0), and unset or junk keeps sessionMB, never "unbounded".
func VerifyMemBudget(sessionMB int, raw string) int {
	switch v, src := parseCount(raw); src {
	case sourceOff:
		return 0
	case sourceEnv:
		return v
	default:
		return sessionMB
	}
}

// CmdTimeout is D-11's limit: 30m by default; raw is SWARMERY_CMD_TIMEOUT, a
// positive Go duration or "off". Junk, zero and negatives mean the default.
func CmdTimeout(raw string) (d time.Duration, off bool) {
	d, src := cmdTimeout(raw)
	return d, src == sourceOff
}

func cmdTimeout(raw string) (time.Duration, string) {
	raw = strings.TrimSpace(raw)
	switch {
	case raw == "":
		return DefaultCmdTimeout, sourceDefault
	case strings.EqualFold(raw, "off"):
		return 0, sourceOff
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return DefaultCmdTimeout, sourceInvalid
	}
	return d, sourceEnv
}

// parseCount reads a positive-integer-or-off setting: (n, env) | (0, off) |
// (0, default) for unset | (0, invalid) for anything else.
func parseCount(raw string) (int, string) {
	raw = strings.TrimSpace(raw)
	switch {
	case raw == "":
		return 0, sourceDefault
	case strings.EqualFold(raw, "off"):
		return 0, sourceOff
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, sourceInvalid
	}
	return n, sourceEnv
}

// SessionBudget is the whole resolved budget: what a spawn injects and what the
// startup log says.
type SessionBudget struct {
	CPUs, RAMMB, MaxRuns int

	Workers       int // 0 when off
	WorkersSource string
	MemMB         int // 0 when off
	MemSource     string
	Timeout       time.Duration // 0 when off
	TimeoutSource string

	// granted marks a budget built by GrantSessionBudget: its numbers were fixed
	// at admission, so Env must not let the daemon's own budget settings — which
	// the spawn inherits through os.Environ() — narrow or replace them.
	granted bool
}

// GrantSessionBudget is the session budget a run's admission grant fixed: every
// number comes from the grant — nothing from the daemon's env, the CPU count or
// the current limits — so a settings change while the session runs cannot move
// it. A zero (or negative) value turns that rule off for this session, exactly
// as "off" does for the landed resolution.
//
// It is the one construction behind both consumers of a granted spawn: Env
// (what the session is told) and Budgets (what the watchdog enforces).
func GrantSessionBudget(g Grant) SessionBudget {
	b := SessionBudget{
		Workers: max(0, g.BudgetWorkers), WorkersSource: sourceGrant,
		MemMB: max(0, g.BudgetMemMB), MemSource: sourceGrant,
		Timeout: max(0, g.CmdTimeout), TimeoutSource: sourceGrant,
		granted: true,
	}
	if b.Workers == 0 {
		b.WorkersSource = sourceOff
	}
	if b.MemMB == 0 {
		b.MemSource = sourceOff
	}
	if b.Timeout == 0 {
		b.TimeoutSource = sourceOff
	}
	return b
}

// GrantEnv is env with g's session budget applied the way a runcore spawn
// applies it (SessionBudget.Env with the installed CPU-cap preload). For a seam
// that builds its own exec.Cmd instead of spawning through ClaudeRunner.Start —
// the routines' ai-prompt runner — so its session is told the same budget a
// Spec.Grant would carry. nil g returns env unchanged: such a seam had no
// budget layer before grants and keeps none without one.
func GrantEnv(env []string, g *Grant) []string {
	if g == nil {
		return env
	}
	return GrantSessionBudget(*g).Env(env, capFilePath())
}

// spawnBudget is the budget one spawn runs under: its grant's when it carries
// one, otherwise the landed per-spawn resolution, untouched.
func spawnBudget(g *Grant) SessionBudget {
	if g == nil {
		return CurrentSessionBudget()
	}
	return GrantSessionBudget(*g)
}

// grantedBudgetKeys are the daemon's own budget settings. A granted spawn drops
// what it inherited of them before injecting its own: setCapped keeps an
// inherited value that is already within the grant, and a grant must win over
// the daemon's env in both directions.
var grantedBudgetKeys = []string{TestBudgetEnv, CPUCapEnv, SessionMemEnv, CmdTimeoutEnv}

// withoutEnv drops every occurrence of each key, into a fresh slice.
func withoutEnv(env []string, keys ...string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(keys, k) {
			out = append(out, kv)
		}
	}
	return out
}

// ResolveSessionBudget computes the budget from getenv (the daemon's env), the
// CPU count, the run budget and total RAM in MB (<= 0 = unknown). Pure: the
// same inputs always give the same budget.
func ResolveSessionBudget(getenv func(string) string, numCPU, maxRuns, totalRAMMB int) SessionBudget {
	if maxRuns <= 0 {
		maxRuns = DefaultMaxRuns
	}
	b := SessionBudget{CPUs: numCPU, RAMMB: totalRAMMB, MaxRuns: maxRuns}
	b.Workers, b.WorkersSource = testWorkerBudget(numCPU, maxRuns, getenv(TestBudgetEnv))
	b.MemMB, b.MemSource = sessionMemBudgetMB(totalRAMMB, maxRuns, getenv(SessionMemEnv))
	b.Timeout, b.TimeoutSource = cmdTimeout(getenv(CmdTimeoutEnv))
	return b
}

// Warnings lists the settings the daemon ignored or could not honour — logged
// ONCE, at startup, never per spawn.
func (b SessionBudget) Warnings() []string {
	var out []string
	if b.WorkersSource == sourceInvalid {
		out = append(out, fmt.Sprintf("ignoring invalid %s (want a positive integer or off); using %d", TestBudgetEnv, b.Workers))
	}
	if b.MemSource == sourceInvalid {
		out = append(out, fmt.Sprintf("ignoring invalid %s (want a positive integer or off); using %d MB", SessionMemEnv, b.MemMB))
	}
	if b.MemSource == sourceNoRAM {
		out = append(out, fmt.Sprintf("total RAM unreadable: per-session memory budget off (set %s to enable it)", SessionMemEnv))
	}
	if b.TimeoutSource == sourceInvalid {
		out = append(out, fmt.Sprintf("ignoring invalid %s (want a Go duration or off); using %s", CmdTimeoutEnv, b.Timeout))
	}
	return out
}

// LogLine is the startup line: every value in force and where it came from.
func (b SessionBudget) LogLine() string {
	workers := "off"
	if b.Workers > 0 {
		workers = fmt.Sprintf("%d per session", b.Workers)
	}
	mem := "off"
	if b.MemMB > 0 {
		mem = fmt.Sprintf("%d MB per session tree", b.MemMB)
	}
	timeout := "off"
	if b.Timeout > 0 {
		timeout = b.Timeout.String()
	}
	ram := "unknown"
	if b.RAMMB > 0 {
		ram = fmt.Sprintf("%d MB", b.RAMMB)
	}
	return fmt.Sprintf("test worker budget: %s; memory: %s; command timeout: %s (cpus=%d, ram=%s, max runs=%d, source=workers:%s mem:%s timeout:%s)",
		workers, mem, timeout, b.CPUs, ram, b.MaxRuns, b.WorkersSource, b.MemSource, b.TimeoutSource)
}

// Env returns env with the whole budget applied: WithTestBudget, then the memory
// and timeout entries. A disabled memory or timeout rule is carried as "off", so
// the hook and the watchdog downstream never derive a number of their own.
//
// The daemon never injects --max-old-space-size (D-9): a smaller V8 heap turns a
// slow test into a crashed one without telling anyone why.
//
// A granted budget (GrantSessionBudget) first drops the daemon's inherited
// budget settings, and carries a disabled worker rule as SWARMERY_TEST_WORKERS=off:
// an absent value would make the PreToolUse hook derive a number of its own.
// A budget from the landed resolution is composed exactly as before.
func (b SessionBudget) Env(env []string, capFile string) []string {
	if b.granted {
		env = withoutEnv(env, grantedBudgetKeys...)
		if b.Workers <= 0 {
			env = setEnv(env, TestBudgetEnv, "off")
		}
	}
	env = WithTestBudget(env, b.Workers, capFile)
	mem := "off"
	if b.MemMB > 0 {
		mem = strconv.Itoa(b.MemMB)
	}
	timeout := "off"
	if b.Timeout > 0 {
		timeout = b.Timeout.String()
	}
	env = setEnv(env, SessionMemEnv, mem)
	return setEnv(env, CmdTimeoutEnv, timeout)
}

// WithTestBudget adds the test-worker budget n to a spawn env:
//
//	SWARMERY_TEST_WORKERS=n                 (the hook's input)
//	GOFLAGS=… -p=n                          (go test/build parallelism; appended)
//	SWARMERY_CPU_CAP=n+1, NODE_OPTIONS=… --require=<dir>/cpu-cap-<n+1>.cjs
//	                                        (only with a capFile: jest, vitest and
//	                                        playwright size their pools from
//	                                        os.cpus()/availableParallelism(); the
//	                                        cap rides in the preload's file name
//	                                        because turbo/nx strict env modes strip
//	                                        SWARMERY_CPU_CAP but pass NODE_OPTIONS.
//	                                        cpucap.Capped falls back to capFile
//	                                        itself when the copy cannot be written)
//
// n <= 0 is "off": env comes back unchanged — the same slice. A value the env
// already carries that is already within n is kept: an operator who asked for
// fewer workers gets fewer. NODE_OPTIONS and GOFLAGS are appended to, never
// replaced.
//
// NODE_OPTIONS composition is append-only HERE, but a Bash command written as
// `NODE_OPTIONS=--foo npm test` replaces the whole value for that command and
// drops the preload; restoring it is the PreToolUse hook's job (D-10), not the
// spawner's.
//
// TURBO_CONCURRENCY / NX_PARALLEL are deliberately NOT set: no evidence that
// either is honoured was available to this phase, and an unproven knob is not
// set.
func WithTestBudget(env []string, n int, capFile string) []string {
	if n <= 0 {
		return env
	}
	out := make([]string, len(env), len(env)+4)
	copy(out, env)
	out = setCapped(out, TestBudgetEnv, n)
	out = setEnv(out, goFlagsEnv, goFlagsWithP(lookupEnv(out, goFlagsEnv), n))
	if capFile != "" {
		out = setCapped(out, CPUCapEnv, n+1)
		k, _ := strconv.Atoi(lookupEnv(out, CPUCapEnv))
		out = setEnv(out, nodeOptionsEnv, nodeOptionsWithRequire(lookupEnv(out, nodeOptionsEnv), cappedCapFile(capFile, k)))
	}
	return out
}

// goFlagsWithP appends -p=n to GOFLAGS, or lowers an existing -p above n. An
// existing -p within n is kept.
func goFlagsWithP(cur string, n int) string {
	fields := strings.Fields(cur)
	for i, f := range fields {
		name, val, ok := strings.Cut(strings.TrimLeft(f, "-"), "=")
		if !ok || name != "p" || !strings.HasPrefix(f, "-") {
			continue
		}
		if k, err := strconv.Atoi(val); err == nil && k > 0 && k <= n {
			return cur
		}
		fields[i] = "-p=" + strconv.Itoa(n)
		return strings.Join(fields, " ")
	}
	return strings.TrimSpace(cur + " -p=" + strconv.Itoa(n))
}

// nodeOptionsWithRequire appends --require=<capFile> unless it is already there.
// A path with a space is double-quoted, which NODE_OPTIONS' own parser accepts.
func nodeOptionsWithRequire(cur, capFile string) string {
	if strings.Contains(cur, capFile) {
		return cur
	}
	arg := "--require=" + capFile
	if strings.ContainsAny(capFile, " \t") {
		arg = `--require="` + capFile + `"`
	}
	return strings.TrimSpace(cur + " " + arg)
}

// setCapped sets key=n unless env already holds a positive integer <= n.
func setCapped(env []string, key string, n int) []string {
	if k, err := strconv.Atoi(strings.TrimSpace(lookupEnv(env, key))); err == nil && k > 0 && k <= n {
		return env
	}
	return setEnv(env, key, strconv.Itoa(n))
}

// lookupEnv is the value exec would pass for key: the LAST occurrence wins.
func lookupEnv(env []string, key string) string {
	prefix := key + "="
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], prefix); ok {
			return v
		}
	}
	return ""
}

// setEnv drops every occurrence of key and appends key=val. It filters into a
// fresh slice: the caller's backing array is never written to.
func setEnv(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return append(out, prefix+val)
}

// --- the machine, read once ------------------------------------------------

// Seams for the spawn-time resolution (tests replace them).
var (
	numCPU     = runtime.NumCPU
	totalRAMMB = sync.OnceValues(func() (int, error) {
		return readTotalRAMMB(runtime.GOOS, sysctlMemsize, procMeminfo)
	})
	capFilePath   = cpucap.InstalledPath
	cappedCapFile = cpucap.Capped
)

// CurrentSessionBudget resolves the budget a spawn starting NOW gets: the
// daemon's env, the CPU count, SWARMERY_MAX_RUNS (quietly — MaxRunsFromEnv warns
// at startup) and the machine's RAM.
func CurrentSessionBudget() SessionBudget {
	ram, err := totalRAMMB()
	if err != nil {
		ram = 0
	}
	maxRuns, _ := parseMaxRuns(settings.Getenv(MaxRunsEnv))
	return ResolveSessionBudget(settings.Getenv, numCPU(), maxRuns, ram)
}

// TotalRAMMB is the machine's RAM in MB, read once per process.
func TotalRAMMB() (int, error) { return totalRAMMB() }

func sysctlMemsize() ([]byte, error) {
	return spawncount.Command("runcore.sysctl-memsize", "sysctl", "-n", "hw.memsize").Output()
}

func procMeminfo() ([]byte, error) { return os.ReadFile("/proc/meminfo") }

// readTotalRAMMB reads total RAM without cgo: `sysctl -n hw.memsize` (bytes) on
// darwin, MemTotal (kB) from /proc/meminfo on linux.
func readTotalRAMMB(goos string, sysctl, meminfo func() ([]byte, error)) (int, error) {
	switch goos {
	case "darwin":
		out, err := sysctl()
		if err != nil {
			return 0, fmt.Errorf("sysctl hw.memsize: %w", err)
		}
		b, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
		if err != nil || b <= 0 {
			return 0, fmt.Errorf("sysctl hw.memsize: unparsable %q", strings.TrimSpace(string(out)))
		}
		return int(b >> 20), nil
	case "linux":
		out, err := meminfo()
		if err != nil {
			return 0, fmt.Errorf("/proc/meminfo: %w", err)
		}
		sc := bufio.NewScanner(bytes.NewReader(out))
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			if len(f) >= 2 && f[0] == "MemTotal:" {
				kb, err := strconv.ParseInt(f[1], 10, 64)
				if err != nil || kb <= 0 {
					return 0, fmt.Errorf("/proc/meminfo: unparsable MemTotal %q", f[1])
				}
				return int(kb >> 10), nil
			}
		}
		return 0, errors.New("/proc/meminfo: no MemTotal line")
	default:
		return 0, fmt.Errorf("total RAM: unsupported OS %s", goos)
	}
}
