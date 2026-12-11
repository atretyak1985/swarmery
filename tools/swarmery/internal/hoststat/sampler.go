package hoststat

import (
	"context"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// DefaultInterval is the sampler's tick: fine enough for a trend, coarse
// enough that 360 points cover a full hour (HistorySize).
const DefaultInterval = 10 * time.Second

// HistorySize is how many Snapshots the ring buffer keeps: 360 × 10s = 1h.
const HistorySize = 360

// ProcSnapshot is the watchdog's shared ps read, as the sampler consumes it:
// no second `ps` call per tick (phase-2-host-metrics-api SC).
type ProcSnapshot func() ([]procbudget.Proc, time.Time, bool)

// SessionLister is the watchdog's tracked sessions, for the daemon/sessions
// grouping.
type SessionLister func() []procbudget.SessionRoot

// Config wires a Sampler. Zero values take the defaults below.
type Config struct {
	GOOS         string        // runtime.GOOS when ""
	Interval     time.Duration // DefaultInterval when <= 0
	DiskDir      string        // directory statfs reads (holds the DB)
	DaemonPID    int
	LastProcs    ProcSnapshot
	SessionRoots SessionLister
	Readers      Readers // ProductionReaders() when every field is nil
	Now          func() time.Time
	Logf         func(format string, args ...any)
}

// Sampler takes one host+Swarmery reading every Interval and keeps the last
// HistorySize of them in memory — nothing is persisted, so a daemon restart
// starts the trend over.
type Sampler struct {
	cfg Config

	mu      sync.Mutex
	ring    [HistorySize]Snapshot
	next    int
	count   int
	hasLast bool
}

// New builds a Sampler. Nothing runs until Run or Tick is called.
func New(cfg Config) *Sampler {
	if cfg.GOOS == "" {
		cfg.GOOS = runtime.GOOS
	}
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	if cfg.Readers.Sysctl == nil && cfg.Readers.VMStat == nil && cfg.Readers.ReadFile == nil && cfg.Readers.Statfs == nil {
		cfg.Readers = ProductionReaders()
	}
	return &Sampler{cfg: cfg}
}

// ProductionReaders shells to the live machine: sysctl and vm_stat on
// darwin, /proc files on linux, unix.Statfs for disk space.
func ProductionReaders() Readers {
	return Readers{
		Sysctl: func(args ...string) ([]byte, error) {
			return spawncount.Command("hoststat.sysctl", "sysctl", args...).Output()
		},
		VMStat:   func() ([]byte, error) { return spawncount.Command("hoststat.vm_stat", "vm_stat").Output() },
		ReadFile: os.ReadFile,
		Statfs:   statDisk,
	}
}

// Run samples every Interval until ctx ends.
func (s *Sampler) Run(ctx context.Context) {
	t := time.NewTicker(s.cfg.Interval)
	defer t.Stop()
	s.Tick()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Tick()
		}
	}
}

// Tick takes one reading and appends it to the ring buffer. A failed OS read
// is logged once and skipped — the previous Latest() stays in force rather
// than publishing a half-built Snapshot.
func (s *Sampler) Tick() {
	now := s.cfg.Now()
	snap, err := hostSnapshot(s.cfg.GOOS, s.cfg.Readers, s.cfg.DiskDir)
	if err != nil {
		s.cfg.Logf("warning: hoststat: %v", err)
		return
	}
	snap.At, snap.NumCPU = now, runtime.NumCPU()

	if s.cfg.LastProcs != nil {
		if procs, _, ok := s.cfg.LastProcs(); ok {
			var sessions []procbudget.SessionRoot
			if s.cfg.SessionRoots != nil {
				sessions = s.cfg.SessionRoots()
			}
			g := Group(procs, s.cfg.DaemonPID, sessions)
			snap.CPUBusyPct = sumCPUPct(procs) / float64(max(1, snap.NumCPU))
			snap.SwarmeryCPUPct, snap.SwarmeryRSSMB = g.TotalCPUPct, g.TotalRSSMB
		}
	}

	s.mu.Lock()
	s.ring[s.next] = snap
	s.next = (s.next + 1) % HistorySize
	if s.count < HistorySize {
		s.count++
	}
	s.hasLast = true
	s.mu.Unlock()
}

// Latest is the most recent Snapshot; false before the first Tick.
func (s *Sampler) Latest() (Snapshot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasLast {
		return Snapshot{}, false
	}
	i := (s.next - 1 + HistorySize) % HistorySize
	return s.ring[i], true
}

// History is every kept Snapshot, oldest first, at most HistorySize.
func (s *Sampler) History() []Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Snapshot, s.count)
	start := (s.next - s.count + HistorySize) % HistorySize
	for i := 0; i < s.count; i++ {
		out[i] = s.ring[(start+i)%HistorySize]
	}
	return out
}

// Grouped is the daemon/sessions/other process view as of the watchdog's
// latest ps snapshot — computed fresh on every call (a map walk over an
// already-sampled slice, not a `ps` call), so it is as current as the
// request, independent of the Sampler's own 10s tick.
func (s *Sampler) Grouped() (Grouped, time.Time, bool) {
	if s.cfg.LastProcs == nil {
		return Grouped{}, time.Time{}, false
	}
	procs, at, ok := s.cfg.LastProcs()
	if !ok {
		return Grouped{}, time.Time{}, false
	}
	var sessions []procbudget.SessionRoot
	if s.cfg.SessionRoots != nil {
		sessions = s.cfg.SessionRoots()
	}
	return Group(procs, s.cfg.DaemonPID, sessions), at, true
}

func sumCPUPct(procs []procbudget.Proc) float64 {
	var total float64
	for _, p := range procs {
		total += p.CPUPct
	}
	return total
}
