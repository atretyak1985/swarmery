// Package spawncount counts the child processes the daemon starts, per call
// site, so a load run can say which subsystem forks how often.
//
// Every exec.Command / exec.CommandContext that runs inside the daemon process
// goes through Command / CommandContext here. The seam only counts: the
// returned *exec.Cmd is exactly what the os/exec constructor built — Env, Dir,
// SysProcAttr and the context's Cancel hook untouched — so no caller's
// process-identity or environment-tag logic can change because of it.
//
// A site name is "<package>.<what>" (procwatch.info, worktree.git, …): stable
// strings, because the load simulator's baseline compares them across runs.
// Counting happens when the command is built, not when it starts: every
// daemon call site builds a command only to run it at once.
package spawncount

import (
	"context"
	"os/exec"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

var (
	mu    sync.RWMutex
	sites = map[string]*atomic.Int64{}
	since atomic.Pointer[time.Time]
)

func init() { resetSince() }

func resetSince() {
	now := time.Now().UTC()
	since.Store(&now)
}

// Command is exec.Command(name, args...) counted under site.
func Command(site, name string, args ...string) *exec.Cmd {
	Add(site)
	return exec.Command(name, args...)
}

// CommandContext is exec.CommandContext(ctx, name, args...) counted under site.
func CommandContext(ctx context.Context, site, name string, args ...string) *exec.Cmd {
	Add(site)
	return exec.CommandContext(ctx, name, args...)
}

// Add counts one spawn at site. Safe for concurrent use.
func Add(site string) {
	mu.RLock()
	c, ok := sites[site]
	mu.RUnlock()
	if !ok {
		mu.Lock()
		if c, ok = sites[site]; !ok {
			c = new(atomic.Int64)
			sites[site] = c
		}
		mu.Unlock()
	}
	c.Add(1)
}

// SiteCount is one site's count.
type SiteCount struct {
	Site  string `json:"site"`
	Count int64  `json:"count"`
}

// Snap is a point-in-time copy of the counters.
type Snap struct {
	// Since is when counting started (process start or the last Reset).
	Since time.Time
	Total int64
	Sites map[string]int64
}

// Snapshot copies the counters; mutating the result changes nothing.
func Snapshot() Snap {
	mu.RLock()
	out := make(map[string]int64, len(sites))
	var sum int64
	for k, c := range sites {
		n := c.Load()
		out[k] = n
		sum += n
	}
	mu.RUnlock()
	return Snap{Since: *since.Load(), Total: sum, Sites: out}
}

// Sorted is the snapshot's sites ordered by count, highest first, then by name.
func (s Snap) Sorted() []SiteCount {
	out := make([]SiteCount, 0, len(s.Sites))
	for k, n := range s.Sites {
		out = append(out, SiteCount{Site: k, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Site < out[j].Site
	})
	return out
}

// Reset zeroes every counter and restarts Since. For tests.
func Reset() {
	mu.Lock()
	sites = map[string]*atomic.Int64{}
	resetSince()
	mu.Unlock()
}
