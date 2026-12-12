package procbudget

import (
	"context"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// Defaults of the watchdog's clocks.
const (
	DefaultInterval     = 2 * time.Second
	DefaultTagScanEvery = 15 * time.Second
	DefaultGrace        = 5 * time.Second
)

// breachSamples is the hysteresis: a budget must be exceeded on this many
// consecutive samples before anything is stopped.
const breachSamples = 2

// InteractiveEnv opts live interactive sessions into enforcement.
const InteractiveEnv = "SWARMERY_WATCHDOG_INTERACTIVE"

// Budgets are one session's limits. A zero value turns that rule off; all
// three zero = sample only.
type Budgets struct {
	Workers    int
	MemMB      int
	CmdTimeout time.Duration
}

// Off reports whether every rule is off.
func (b Budgets) Off() bool { return b.Workers <= 0 && b.MemMB <= 0 && b.CmdTimeout <= 0 }

// TreeStats is the latest sample of one session's process tree, with the
// budgets the session is judged by (zero = that rule off) and whether they are
// enforced: an interactive session without the opt-in is sampled only.
type TreeStats struct {
	Procs, Workers int
	RSSBytes       int64
	SampledAt      time.Time
	Budgets        Budgets
	Enforced       bool
}

// Live is a session the daemon did not spawn, as procwatch knows it.
type Live struct {
	UUID string
	PID  int
	// Start is the pid's lstart as procwatch recorded it; "" = unknown. A
	// sampled root whose start differs is a recycled pid and is not sampled.
	Start string
}

// Config wires a Watchdog. Zero values take the defaults.
type Config struct {
	Interval     time.Duration // sample interval (DefaultInterval)
	TagScanEvery time.Duration // env-tag scan and Sessions refresh (DefaultTagScanEvery)
	Grace        time.Duration // SIGTERM → SIGKILL (DefaultGrace)

	// Interactive enforces the budgets on the sessions Sessions lists, with
	// Defaults; false = those sessions are sampled for stats only.
	Interactive bool
	Defaults    Budgets
	// Sessions lists live interactive sessions (procwatch's table). nil = none.
	Sessions func() []Live

	// RunDir holds <uuid>/limit-events.jsonl ("" = DefaultRunDir()).
	RunDir string
	Logf   func(format string, args ...any)

	// Seams (nil = production).
	Snapshot func(ctx context.Context) ([]Proc, error)
	// FindTaggedMany resolves every due run's env tag in one pass
	// (procreap.FindMany); a uuid with no live process may be absent from
	// the result. nil = FindTagged per uuid when that is set, else
	// procreap.FindMany.
	FindTaggedMany func(uuids []string) (map[string][]int, error)
	// FindTagged is the per-uuid form, kept for callers that set only it.
	FindTagged func(uuid string) ([]int, error)
	Signaller  Signaller
	Now        func() time.Time
}

// Watchdog samples every tracked session's tree and enforces its budgets.
type Watchdog struct {
	cfg Config

	mu       sync.Mutex
	sessions map[string]*session
	handled  map[cmdKey]bool // commands already stopped (pid + start)
	liveScan time.Time

	lastProcs []Proc
	lastAt    time.Time

	stops sync.WaitGroup // in-flight Stop calls
}

type origin int

const (
	fromRun         origin = iota // Track: a daemon-spawned or adopted run
	fromInteractive               // Sessions: a live interactive session
)

type session struct {
	uuid    string
	pid     int
	start   string // root lstart, learned on first sight when not given
	budgets Budgets
	enforce bool
	origin  origin

	tagged    []int
	tagScanAt time.Time

	streak  map[string]int  // workers/memory: consecutive breached samples
	timeRun map[cmdKey]int  // time: consecutive over-limit samples per command
	logged  map[string]bool // a runner-less breach is logged once per streak

	stats    TreeStats
	hasStats bool
}

type cmdKey struct {
	pid   int
	start string
}

func keyOf(p Proc) cmdKey { return cmdKey{p.PID, p.Start} }

// New builds a Watchdog. Nothing runs until Run.
func New(cfg Config) *Watchdog {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}
	if cfg.TagScanEvery <= 0 {
		cfg.TagScanEvery = DefaultTagScanEvery
	}
	if cfg.Grace <= 0 {
		cfg.Grace = DefaultGrace
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	if cfg.Snapshot == nil {
		cfg.Snapshot = Snapshot
	}
	if cfg.FindTaggedMany == nil {
		if cfg.FindTagged != nil {
			cfg.FindTaggedMany = perUUID(cfg.FindTagged)
		} else {
			cfg.FindTaggedMany = findTaggedMany
		}
	}
	if cfg.Signaller == nil {
		cfg.Signaller = osSignaller{}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.RunDir == "" {
		if d, err := DefaultRunDir(); err == nil {
			cfg.RunDir = d
		}
	}
	return &Watchdog{cfg: cfg, sessions: map[string]*session{}, handled: map[cmdKey]bool{}}
}

// Interval is the sample interval in force.
func (w *Watchdog) Interval() time.Duration { return w.cfg.Interval }

// Interactive reports whether interactive sessions are enforced.
func (w *Watchdog) Interactive() bool { return w.cfg.Interactive }

// findTaggedMany is the production tag lookup: one process-table read for
// every due run, each process's environment read once per process lifetime.
func findTaggedMany(uuids []string) (map[string][]int, error) {
	found, err := procreap.FindMany(uuids)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]int, len(found))
	for uuid, procs := range found {
		pids := make([]int, len(procs))
		for i, p := range procs {
			pids[i] = p.PID
		}
		out[uuid] = pids
	}
	return out, nil
}

// perUUID adapts a per-uuid lookup to the batch seam; the first error fails
// the batch.
func perUUID(find func(string) ([]int, error)) func([]string) (map[string][]int, error) {
	return func(uuids []string) (map[string][]int, error) {
		out := make(map[string][]int, len(uuids))
		for _, u := range uuids {
			pids, err := find(u)
			if err != nil {
				return nil, fmt.Errorf("uuid=%s: %w", u, err)
			}
			out[u] = pids
		}
		return out, nil
	}
}

// Track enforces b on the session whose claude runs as claudePID. It replaces
// an earlier entry for the same uuid (an interactive observation included).
func (w *Watchdog) Track(sessionUUID string, claudePID int, b Budgets) {
	if w == nil || sessionUUID == "" || claudePID <= 1 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sessions[sessionUUID] = newSession(sessionUUID, claudePID, "", b, true, fromRun)
}

// Untrack forgets a session and its stats.
func (w *Watchdog) Untrack(sessionUUID string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.sessions, sessionUUID)
}

// Stats is the latest sample of a session's tree; false before the first one
// or once the session is untracked.
func (w *Watchdog) Stats(sessionUUID string) (TreeStats, bool) {
	if w == nil {
		return TreeStats{}, false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.sessions[sessionUUID]
	if !ok || !s.hasStats {
		return TreeStats{}, false
	}
	return s.stats, true
}

// LastSnapshot is the ps table the most recent Tick read, and when it was
// taken; false before the first tick. hoststat's sampler reads this instead
// of calling ps a second time per tick (phase-2-host-metrics-api).
func (w *Watchdog) LastSnapshot() ([]Proc, time.Time, bool) {
	if w == nil {
		return nil, time.Time{}, false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.lastAt.IsZero() {
		return nil, time.Time{}, false
	}
	return append([]Proc(nil), w.lastProcs...), w.lastAt, true
}

// SessionRoot is one tracked session's identity, as hoststat groups the ps
// snapshot by it.
type SessionRoot struct {
	UUID string
	PID  int
}

// SessionRoots lists every tracked session's uuid and claude root pid, for
// hoststat's daemon/sessions/other grouping of the shared ps snapshot.
func (w *Watchdog) SessionRoots() []SessionRoot {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]SessionRoot, 0, len(w.sessions))
	for uuid, s := range w.sessions {
		out = append(out, SessionRoot{UUID: uuid, PID: s.pid})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UUID < out[j].UUID })
	return out
}

func newSession(uuid string, pid int, start string, b Budgets, enforce bool, o origin) *session {
	return &session{
		uuid: uuid, pid: pid, start: start, budgets: b, enforce: enforce, origin: o,
		streak: map[string]int{}, timeRun: map[cmdKey]int{}, logged: map[string]bool{},
	}
}

// Run samples every Interval until ctx ends, then waits for in-flight stops.
func (w *Watchdog) Run(ctx context.Context) {
	t := time.NewTicker(w.cfg.Interval)
	defer t.Stop()
	defer w.stops.Wait()
	w.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.Tick(ctx)
		}
	}
}

// Tick takes one sample of every session and acts on a sustained breach.
func (w *Watchdog) Tick(ctx context.Context) {
	now := w.cfg.Now()
	w.refreshLive(now)

	w.mu.Lock()
	list := make([]*session, 0, len(w.sessions))
	for _, s := range w.sessions {
		list = append(list, s)
	}
	w.mu.Unlock()
	if len(list) == 0 {
		return // nothing tracked: no ps at all
	}
	sort.Slice(list, func(i, j int) bool { return list[i].uuid < list[j].uuid })

	// The env-tag scan is the costly one: every TagScanEvery per run, cached
	// in between, and ONE batch for every run due this tick (one process-table
	// read, each environment read once — procreap.FindMany). Interactive
	// sessions carry no tag.
	var due []*session
	for _, s := range list {
		if s.origin == fromRun && now.Sub(s.tagScanAt) >= w.cfg.TagScanEvery {
			due = append(due, s)
		}
	}
	if len(due) > 0 {
		uuids := make([]string, len(due))
		for i, s := range due {
			uuids[i] = s.uuid
		}
		found, err := w.cfg.FindTaggedMany(uuids)
		if err != nil {
			w.cfg.Logf("warning: watchdog: tag scan of %d run(s): %v", len(due), err)
		} else {
			w.mu.Lock()
			for _, s := range due {
				s.tagged, s.tagScanAt = found[s.uuid], now
			}
			w.mu.Unlock()
		}
	}

	procs, err := w.cfg.Snapshot(ctx)
	if err != nil {
		w.cfg.Logf("warning: watchdog: %v", err)
		return
	}
	byPID := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	w.lastProcs, w.lastAt = procs, now
	for k := range w.handled {
		if p, ok := byPID[k.pid]; !ok || p.Start != k.start {
			delete(w.handled, k) // that command is gone
		}
	}
	for _, s := range list {
		w.sample(s, procs, byPID, now)
	}
}

// sample is one session's share of a tick. Called with w.mu held.
func (w *Watchdog) sample(s *session, procs []Proc, byPID map[int]Proc, now time.Time) {
	root, rootOK := byPID[s.pid]
	if rootOK {
		if s.start == "" {
			s.start = root.Start
		} else if s.start != root.Start {
			rootOK = false // the pid now belongs to another process
		}
	}
	rootPID := s.pid
	if !rootOK {
		rootPID = -1
	}
	tree := Tree(procs, rootPID, s.tagged)
	cmds := Commands(tree, rootPID)
	st := TreeStats{Procs: len(tree), SampledAt: now, Budgets: s.budgets, Enforced: s.enforce}
	for _, p := range tree {
		st.RSSBytes += p.RSSKB * 1024
	}
	for _, c := range cmds {
		st.Workers += c.Workers
	}
	s.stats, s.hasStats = st, true

	if !s.enforce || !rootOK || s.budgets.Off() {
		clear(s.streak)
		clear(s.timeRun)
		clear(s.logged)
		return
	}
	b := s.budgets
	acted := map[cmdKey]bool{}

	// What the rules judge leaves out a command already being stopped: it is
	// dying (SIGTERM sent, SIGKILL within Grace), and counting its workers or RSS
	// again would pin its breach on the next-largest, innocent command.
	// Every tree member but claude belongs to exactly one command (Commands).
	var liveWorkers int
	liveRSSKB := root.RSSKB
	for _, c := range cmds {
		if w.handled[keyOf(c.Shell)] {
			continue
		}
		liveWorkers += c.Workers
		liveRSSKB += c.RSSKB
	}

	// time: per command that runs a runner, by its shell's age.
	seen := map[cmdKey]bool{}
	for _, c := range cmds {
		k := keyOf(c.Shell)
		seen[k] = true
		if b.CmdTimeout <= 0 || !c.HasRunner() || c.Shell.Elapsed <= b.CmdTimeout || w.handled[k] {
			delete(s.timeRun, k)
			continue
		}
		s.timeRun[k]++
		if s.timeRun[k] >= breachSamples {
			delete(s.timeRun, k)
			w.stop(s, c, root, LimitTime, int64(c.Shell.Elapsed/time.Second), int64(b.CmdTimeout/time.Second), "s", now)
			acted[k] = true
		}
	}
	for k := range s.timeRun {
		if !seen[k] {
			delete(s.timeRun, k)
		}
	}

	// workers: the whole tree against the budget; the command holding the most.
	w.rule(s, LimitWorkers, b.Workers > 0 && liveWorkers > b.Workers, func() {
		c, ok := pick(cmds, acted, w.handled, func(c Command) int64 { return int64(c.Workers) })
		if !ok || c.Workers == 0 {
			w.logOnce(s, LimitWorkers, "warning: watchdog: uuid=%s: %d workers > budget %d, but no command holds them — nothing stopped", s.uuid, liveWorkers, b.Workers)
			return
		}
		w.stop(s, c, root, LimitWorkers, int64(liveWorkers), int64(b.Workers), "workers", now)
		acted[keyOf(c.Shell)] = true
	})

	// memory: the whole tree's RSS; the command holding the most.
	memMB := liveRSSKB >> 10
	w.rule(s, LimitMemory, b.MemMB > 0 && memMB > int64(b.MemMB), func() {
		c, ok := pick(cmds, acted, w.handled, func(c Command) int64 { return c.RSSKB })
		if !ok || !c.HasRunner() {
			pid := 0
			if ok {
				pid = c.Shell.PID
			}
			w.logOnce(s, LimitMemory, "warning: watchdog: uuid=%s: tree %d MB > budget %d MB, but the largest command (pid %d) runs no test or build runner — nothing stopped", s.uuid, memMB, b.MemMB, pid)
			return
		}
		w.stop(s, c, root, LimitMemory, memMB, int64(b.MemMB), "MB", now)
		acted[keyOf(c.Shell)] = true
	})
}

// rule applies the hysteresis to one tree-wide rule: act once the breach has
// held for breachSamples consecutive samples, then start counting again.
func (w *Watchdog) rule(s *session, limit string, breached bool, act func()) {
	if !breached {
		delete(s.streak, limit)
		delete(s.logged, limit)
		return
	}
	s.streak[limit]++
	if s.streak[limit] < breachSamples {
		return
	}
	s.streak[limit] = 0
	act()
}

func (w *Watchdog) logOnce(s *session, limit, format string, args ...any) {
	if s.logged[limit] {
		return
	}
	s.logged[limit] = true
	w.cfg.Logf(format, args...)
}

// pick returns the command scoring highest (ties: the lower shell pid), never
// one already stopped.
func pick(cmds []Command, acted, handled map[cmdKey]bool, score func(Command) int64) (Command, bool) {
	var best Command
	found := false
	for _, c := range cmds {
		k := keyOf(c.Shell)
		if acted[k] || handled[k] {
			continue
		}
		if !found || score(c) > score(best) {
			best, found = c, true
		}
	}
	return best, found
}

// stop writes the limit event, then stops c in the background. The event
// goes first so that it is on disk before the Bash tool returns and the
// session's notice hook looks for it. Called with w.mu held.
func (w *Watchdog) stop(s *session, c Command, root Proc, limit string, observed, budget int64, unit string, now time.Time) {
	k := keyOf(c.Shell)
	if w.handled[k] {
		return
	}
	w.handled[k] = true
	command := UserCommand(c.Shell.Command)
	workers := s.budgets.Workers
	ev := Event{
		TS: now.UTC().Format(time.RFC3339), Limit: limit, Observed: observed, Budget: budget, Unit: unit,
		Command: command, PID: c.Shell.PID,
		Rerun: Rerun(limit, command, workers, c.Shell.Elapsed, s.budgets.CmdTimeout, s.budgets.MemMB),
	}
	if _, err := AppendEvent(w.cfg.RunDir, s.uuid, ev); err != nil {
		w.cfg.Logf("warning: watchdog: uuid=%s: limit event not written: %v", s.uuid, err)
	}
	plan := PlanKill(c, root)
	w.cfg.Logf("watchdog: uuid=%s limit=%s observed=%d%s budget=%d%s: stopping command pid=%d (%d processes, group=%d): %s",
		s.uuid, limit, observed, unitSuffix(unit), budget, unitSuffix(unit), c.Shell.PID, len(plan.Procs), plan.Group, clipLog(command))
	w.stops.Add(1)
	go func() {
		defer w.stops.Done()
		n, err := w.cfg.Signaller.Stop(plan, w.cfg.Grace)
		if err != nil {
			w.cfg.Logf("warning: watchdog: uuid=%s: stop of pid=%d failed (nothing signalled): %v", s.uuid, c.Shell.PID, err)
			return
		}
		w.cfg.Logf("watchdog: uuid=%s: stopped command pid=%d (%d processes signalled)", s.uuid, c.Shell.PID, n)
	}()
}

// Wait blocks until every in-flight stop has finished.
func (w *Watchdog) Wait() { w.stops.Wait() }

func unitSuffix(unit string) string {
	switch unit {
	case "MB":
		return " MB"
	case "s":
		return "s"
	}
	return ""
}

func clipLog(s string) string {
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

// refreshLive reconciles interactive sessions with Sessions, every
// TagScanEvery. A run tracked with Track always wins over an observation.
func (w *Watchdog) refreshLive(now time.Time) {
	if w.cfg.Sessions == nil {
		return
	}
	w.mu.Lock()
	due := w.liveScan.IsZero() || now.Sub(w.liveScan) >= w.cfg.TagScanEvery
	if due {
		w.liveScan = now
	}
	w.mu.Unlock()
	if !due {
		return
	}
	lives := w.cfg.Sessions()
	w.mu.Lock()
	defer w.mu.Unlock()
	seen := map[string]bool{}
	for _, l := range lives {
		if l.UUID == "" || l.PID <= 1 {
			continue
		}
		seen[l.UUID] = true
		if cur, ok := w.sessions[l.UUID]; ok {
			sameProc := cur.pid == l.PID && (l.Start == "" || cur.start == "" || cur.start == l.Start)
			if cur.origin == fromRun || sameProc {
				continue
			}
		}
		w.sessions[l.UUID] = newSession(l.UUID, l.PID, l.Start, w.cfg.Defaults, w.cfg.Interactive, fromInteractive)
	}
	for uuid, s := range w.sessions {
		if s.origin == fromInteractive && !seen[uuid] {
			delete(w.sessions, uuid)
		}
	}
}

// String is the startup log line.
func (w *Watchdog) String() string {
	return fmt.Sprintf("watchdog: interval=%s interactive=%t", w.cfg.Interval, w.cfg.Interactive)
}
