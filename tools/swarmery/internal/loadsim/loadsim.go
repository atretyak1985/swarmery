// Package loadsim reproduces the daemon's load-dependent CPU cost without
// paying for real model runs (daemon-cpu-under-load, phase 1).
//
// Run starts a scratch daemon (scratch.go, AD-1) on a read-only copy of the
// live database and drives it the way N concurrent sessions and an open
// dashboard do:
//
//   - N synthetic sessions (session.go) append fixture-paced JSONL to a main
//     and a subagent transcript under the scratch projects root, each with a
//     process tree — a root named claude in the session's cwd plus sleeping
//     children, all carrying the session's env tag — and a 1-worker heavy-
//     command lease taken through POST /api/lease/acquire every LeaseEvery;
//   - a few thousand idle transcripts (the live projects root's file count)
//     sit beside them, so the ingest rescan stats as many files as live;
//   - one open dashboard: periodic reads (PlanPolls by default — the phase
//     contract's 5 s poller; DashboardPolls with Client "dashboard") and one
//     WebSocket held on /api/ws.
//
// It measures the daemon's CPU (ps -o time across the window; the kernel's
// rusage at exit), its child spawns per call site (GET /api/debug/spawns,
// internal/spawncount) and a CPU profile split by subsystem label
// (internal/proflabel) taken mid-window, and writes <out>/report.json and
// <out>/cpu.pprof.
package loadsim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/linksig"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// Config is one load run.
type Config struct {
	Sessions int
	Duration time.Duration // the measured window
	Out      string        // report.json, cpu.pprof and the scratch tree go here

	DBFrom string // the live DB to back up (read-only)
	Binary string // the swarmery binary the scratch daemon runs

	Warmup          time.Duration // after /api/health answers, before the window opens
	IdleTranscripts int           // idle transcripts seeded beside the sessions

	MainFixture     string  // the main transcript template (and its pace)
	SubagentFixture string  // the subagent transcript template
	IdleFixture     string  // what an idle transcript holds
	LinesPerMin     float64 // per session; 0 = the main fixture's own pace
	LineBytes       int     // mean transcript line the templates are padded to (0 = as written)
	NoLink          bool    // drop the per-session link-mod traffic (link.go)
	// Project is the slug of the project the sessions run in, as a phase run
	// does: each cwd is a dispatcher worktree <scratch home>/.swarmery/
	// worktrees.noindex/<slug>/loadsim-<id>, which attribution folds into
	// that project. "" = BusiestProject; "-" = a fresh cwd outside any project.
	Project string

	Client    string        // ClientPlan (default) or ClientDashboard
	PollEvery time.Duration // 0 = each read on its own period
	// Clients is how many dashboards are open at once (default 1, the
	// contract's one). Each holds its own WebSocket and runs Client's reads,
	// staggered across a period (ClientStagger): the daemon builds every WS
	// frame per connection and answers every tab's reads on its own.
	Clients        int
	LeaseEvery     time.Duration
	LeaseHold      time.Duration
	ProfileSeconds int
	SampleEvery    time.Duration
	// IngestSettle bounds the wait, after the writers stop, for the daemon to
	// ingest every line written (default 45s: past one targeted rescan, so a
	// line whose fsnotify event was dropped still counts as ingested).
	IngestSettle time.Duration

	ClaudeDir     string // real ~/.claude, read by sysscan
	WorkspaceRoot string // real workspace root, read by wsingest
	KeepScratch   bool   // keep the 3+ GB DB copy after the run

	Logf func(format string, args ...any)
}

// Defaults fills zero values.
func (c *Config) Defaults() {
	if c.Warmup == 0 {
		c.Warmup = 4 * time.Minute
	}
	if c.Clients == 0 {
		c.Clients = 1
	}
	if c.LeaseEvery == 0 {
		c.LeaseEvery = time.Minute
	}
	if c.LeaseHold == 0 {
		c.LeaseHold = 10 * time.Second
	}
	if c.ProfileSeconds == 0 {
		c.ProfileSeconds = 60
	}
	if c.IngestSettle == 0 {
		c.IngestSettle = 45 * time.Second
	}
	if c.SampleEvery == 0 {
		c.SampleEvery = time.Minute
	}
	if c.Logf == nil {
		c.Logf = func(string, ...any) {}
	}
}

// run is the state of one Run.
type run struct {
	cfg     Config
	sc      *Scratch
	session string // dashboard session token for the scratch daemon
	client  *http.Client

	polls, pollErrs, wsMsgs, leases, leaseErrs atomic.Int64
}

// Run performs one load run and writes its report.
func Run(ctx context.Context, cfg Config) (Report, error) {
	cfg.Defaults()
	rep := Report{Sessions: cfg.Sessions, StartedAt: time.Now().UTC().Format(time.RFC3339),
		IdleTranscripts: cfg.IdleTranscripts, DBFrom: cfg.DBFrom}
	if cfg.Sessions < 0 || cfg.Duration <= 0 || cfg.Out == "" || cfg.Binary == "" || cfg.DBFrom == "" {
		return rep, errors.New("loadsim: sessions ≥ 0, a positive duration, --out, --db-from and a binary are required")
	}
	if err := CheckOutDir(cfg.Out); err != nil {
		return rep, err
	}
	if Polls(cfg.Client) == nil {
		return rep, fmt.Errorf("loadsim: unknown client %q (want %q or %q)", cfg.Client, ClientPlan, ClientDashboard)
	}
	rep.Client, rep.Clients = cfg.Client, cfg.Clients
	if rep.Client == "" {
		rep.Client = ClientPlan
	}
	mainT, err := LoadTemplate(cfg.MainFixture)
	if err != nil {
		return rep, fmt.Errorf("loadsim: main fixture: %w", err)
	}
	subT, err := LoadTemplate(cfg.SubagentFixture)
	if err != nil {
		return rep, fmt.Errorf("loadsim: subagent fixture: %w", err)
	}
	idleT, err := LoadTemplate(cfg.IdleFixture)
	if err != nil {
		return rep, fmt.Errorf("loadsim: idle fixture: %w", err)
	}
	rate := cfg.LinesPerMin
	if rate <= 0 {
		rate = mainT.LinesPerMin()
	}
	// Pad after the pace is read: padding changes bytes, never the timestamps.
	if mainT, err = mainT.PadTo(cfg.LineBytes); err != nil {
		return rep, err
	}
	if subT, err = subT.PadTo(cfg.LineBytes); err != nil {
		return rep, err
	}
	// A session writes two main lines per subagent line.
	rep.MeanLineBytes = round2((2*meanLine(mainT) + meanLine(subT)) / 3)
	rep.Fixture, rep.LinesPerMinPerSession = mainT.Name, round2(rate)
	if err := os.MkdirAll(cfg.Out, 0o755); err != nil {
		return rep, err
	}
	sc, err := NewScratch(filepath.Join(cfg.Out, "scratch"))
	if err != nil {
		return rep, err
	}
	r := &run{cfg: cfg, sc: sc, client: &http.Client{Timeout: 2 * time.Minute}}
	defer r.cleanup()

	cfg.Logf("loadsim: backing up %s (read-only) → %s", cfg.DBFrom, sc.DBPath)
	t0 := time.Now()
	if err := BackupDB(ctx, cfg.DBFrom, sc.DBPath); err != nil {
		return rep, err
	}
	if st, err := os.Stat(sc.DBPath); err == nil {
		rep.DBBytes = st.Size()
	}
	cfg.Logf("loadsim: backup done in %s (%d MB)", time.Since(t0).Round(time.Second), rep.DBBytes>>20)
	notes, err := Sanitize(sc.DBPath)
	if err != nil {
		return rep, err
	}
	rep.Notes = append(rep.Notes, notes...)
	if err := seedIdle(sc.Projects, cfg.IdleTranscripts, idleT); err != nil {
		return rep, fmt.Errorf("loadsim: seed idle transcripts: %w", err)
	}
	cwdBase := filepath.Join(sc.Dir, "cwd")
	if rep.Project = cfg.Project; rep.Project == "" {
		if rep.Project, err = BusiestProject(sc.DBPath); err != nil {
			return rep, err
		}
	}
	if rep.Project != "-" {
		// The daemon's worktree base follows its HOME — the scratch home.
		cwdBase = filepath.Join(sc.Home, ".swarmery", "worktrees.noindex", rep.Project)
	}

	// The session trees exist before the daemon starts, so procwatch can bind
	// each session to its process the first time it sees the transcript.
	sessions := make([]*Session, cfg.Sessions)
	trees := make([]*Tree, 0, cfg.Sessions)
	defer func() {
		for _, t := range trees {
			_ = t.Stop()
		}
	}()
	for i := range sessions {
		id := NewUUID()
		cwd := filepath.Join(cwdBase, "loadsim-"+id[:8])
		sessions[i] = &Session{Root: sc.Projects, UUID: id, CWD: cwd, Main: mainT, Subagent: subT, LinesPerMin: rate}
		t, err := SpawnTree(TreeConfig{UUID: id, Dir: cwd, BinDir: sc.BinDir, Children: 3, Sleeper: cfg.Binary})
		if err != nil {
			return rep, fmt.Errorf("loadsim: session tree: %w", err)
		}
		trees = append(trees, t)
	}

	if err := sc.Start(DaemonOptions{Binary: cfg.Binary, ClaudeDir: cfg.ClaudeDir, WorkspaceRoot: cfg.WorkspaceRoot}); err != nil {
		return rep, fmt.Errorf("loadsim: start scratch daemon: %w", err)
	}
	cfg.Logf("loadsim: scratch daemon pid %d on %s (pprof %s, log %s)", sc.PID(), sc.BaseURL(), sc.PprofURL(), sc.DaemonLog)
	hctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	err = sc.WaitHealthy(hctx)
	cancel()
	if err != nil {
		return rep, err
	}
	if r.session, err = r.mintSession(); err != nil {
		return rep, err
	}

	// Warm-up: the boot replay, the idle-transcript ingest and the one-off
	// startup passes (store optimize at +2 min, …) stay out of the window.
	cfg.Logf("loadsim: healthy; warming up for %s", cfg.Warmup)
	warmStart := time.Now()
	var timeline []CPUSample
	prevCPU, prevAt := r.cpu(), time.Now()
	for time.Since(warmStart) < cfg.Warmup {
		if err := sleepCtx(ctx, min(30*time.Second, cfg.Warmup-time.Since(warmStart))); err != nil {
			return rep, err
		}
		c, at := r.cpu(), time.Now()
		timeline = append(timeline, CPUSample{AtS: -round2(cfg.Warmup.Seconds() - at.Sub(warmStart).Seconds()),
			CPUSec: round2(c), PctOfCore: CPUPctOfCore(c-prevCPU, at.Sub(prevAt)), Load1: HostLoad1()})
		prevCPU, prevAt = c, at
		cfg.Logf("loadsim: warm-up %s: %.0f%% of a core", at.Sub(warmStart).Round(time.Second), timeline[len(timeline)-1].PctOfCore)
		if ex, err := sc.Exited(); ex {
			return rep, fmt.Errorf("loadsim: scratch daemon exited during warm-up: %v (see %s)", err, sc.DaemonLog)
		}
	}
	rep.WarmupS = round2(time.Since(warmStart).Seconds())

	// The window.
	wctx, wcancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for i := range cfg.Clients {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if sleepCtx(wctx, ClientStagger(i, cfg.Clients, 5*time.Second)) == nil {
				r.poll(wctx)
			}
		}()
		go func() { defer wg.Done(); r.ws(wctx) }()
	}

	spawns0, err := r.spawns()
	if err != nil {
		wcancel()
		wg.Wait()
		return rep, err
	}
	// Warm-up samples sit at AtS ≤ 0; the window's own start is not a sample.
	cpu0, start := r.cpu(), time.Now()
	prevCPU, prevAt = cpu0, start
	var lst linkStats
	linkClient := linksig.NewClient(linksig.KeyPath(sc.Home), time.Minute)
	for i, s := range sessions {
		s, tree := s, trees[i]
		if !cfg.NoLink {
			q := &linkQueue{}
			s.OnLine = func(_ bool, l []byte) { q.add(s, l) }
			wg.Add(1)
			go func() { defer wg.Done(); linkLoop(wctx, linkClient, sc.BaseURL(), s, q, &lst) }()
		}
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = s.Run(wctx, 0) }()
		go func() { defer wg.Done(); r.leaseLoop(wctx, s.UUID, tree.PID()) }()
	}
	cfg.Logf("loadsim: window open: %d session(s) for %s", cfg.Sessions, cfg.Duration)

	profSec := cfg.ProfileSeconds
	if half := int(cfg.Duration.Seconds() / 2); profSec > half {
		profSec = max(1, half)
	}
	profAt := cfg.Duration/2 - time.Duration(profSec)*time.Second/2
	profDone := make(chan error, 1)
	go func() {
		if err := sleepCtx(wctx, profAt); err != nil {
			profDone <- err
			return
		}
		profDone <- r.profile(wctx, profSec, filepath.Join(cfg.Out, "cpu.pprof"))
	}()
	rep.ProfileSeconds = profSec

	end := start.Add(cfg.Duration)
	for time.Now().Before(end) {
		if err := sleepCtx(ctx, min(cfg.SampleEvery, time.Until(end))); err != nil {
			wcancel()
			wg.Wait()
			return rep, err
		}
		c, at := r.cpu(), time.Now()
		timeline = append(timeline, CPUSample{AtS: round2(at.Sub(start).Seconds()), CPUSec: round2(c),
			PctOfCore: CPUPctOfCore(c-prevCPU, at.Sub(prevAt)), Load1: HostLoad1()})
		prevCPU, prevAt = c, at
		cfg.Logf("loadsim: t+%s: %.0f%% of a core, %d line(s) written, host load %.1f", at.Sub(start).Round(time.Second),
			timeline[len(timeline)-1].PctOfCore, sumWritten(sessions), timeline[len(timeline)-1].Load1)
		if ex, err := sc.Exited(); ex {
			wcancel()
			wg.Wait()
			return rep, fmt.Errorf("loadsim: scratch daemon exited mid-window: %v (see %s)", err, sc.DaemonLog)
		}
	}
	cpu1, stop := prevCPU, prevAt
	spawns1, err := r.spawns()
	if err != nil {
		rep.Notes = append(rep.Notes, "spawns at window end: "+err.Error())
		spawns1 = spawns0
	}
	perr := <-profDone
	wcancel()
	wg.Wait()

	wall := stop.Sub(start)
	rep.DurationS = round2(wall.Seconds())
	rep.DaemonCPUSec = round2(cpu1 - cpu0)
	rep.DaemonCPUPctOfCore = CPUPctOfCore(cpu1-cpu0, wall)
	rep.SpawnsPerMin = SpawnRates(spawns0, spawns1, wall)
	var tot float64
	for _, v := range rep.SpawnsPerMin {
		tot += v
	}
	rep.SpawnsTotalPerMin = round2(tot)
	rep.LinesWritten = sumWritten(sessions)
	if rdb, err := store.OpenReader(sc.DBPath); err != nil {
		rep.Notes = append(rep.Notes, "ingested lines: "+err.Error())
	} else {
		got, waited, err := awaitIngested(ctx, rdb, transcriptPaths(sessions), rep.LinesWritten, cfg.IngestSettle)
		rdb.Close()
		rep.IngestedLines = got
		rep.Notes = append(rep.Notes, fmt.Sprintf("ingested %d of %d written line(s) %.1fs after the writers stopped",
			got, rep.LinesWritten, waited.Seconds()))
		if err != nil {
			rep.Notes = append(rep.Notes, "ingested lines: "+err.Error())
		}
	}
	rep.CPUTimeline = timeline
	rep.Polls, rep.PollErrors, rep.WSMessages = r.polls.Load(), r.pollErrs.Load(), r.wsMsgs.Load()
	rep.Leases, rep.LeaseErrors = r.leases.Load(), r.leaseErrs.Load()
	rep.LinkPosts, rep.LinkEvents, rep.LinkPostErrors = lst.posts.Load(), lst.events.Load(), lst.postErrs.Load()
	rep.LinkPolls, rep.LinkPollErrors = lst.polls.Load(), lst.pollErrs.Load()
	if perr != nil {
		rep.Notes = append(rep.Notes, "cpu profile: "+perr.Error())
	} else if f, err := os.Open(filepath.Join(cfg.Out, "cpu.pprof")); err == nil {
		sh, err := ProfileShares(f)
		f.Close()
		if err != nil {
			rep.Notes = append(rep.Notes, "cpu profile: "+err.Error())
		} else {
			rep.SubsystemPct = roundMap(sh.SubsystemPct)
			rep.UnlabeledPct, rep.SQLitePct, rep.GCPct = round2(sh.UnlabeledPct), round2(sh.SQLitePct), round2(sh.GCPct)
			rep.ProfileSamples = sh.Samples
			rep.ProfileCPUSec = round2(float64(sh.TotalNanos) / 1e9)
			for _, k := range sortedKeys(sh.SubsystemSQLitePct) {
				rep.Notes = append(rep.Notes, fmt.Sprintf("sqlite share driven by %s: %.2f%%", k, sh.SubsystemSQLitePct[k]))
			}
		}
	}

	life, err := sc.Stop(30 * time.Second)
	if err != nil {
		rep.Notes = append(rep.Notes, "stop: "+err.Error())
	}
	rep.DaemonLifetimeCPUSec = round2(life)
	rep.ClaudeStubCalls = sc.ClaudeStubCalls()
	if err := rep.WriteFile(filepath.Join(cfg.Out, "report.json")); err != nil {
		return rep, err
	}
	return rep, nil
}

func (r *run) cleanup() {
	if r.sc == nil {
		return
	}
	if ex, _ := r.sc.Exited(); !ex && r.sc.PID() != 0 {
		_, _ = r.sc.Stop(30 * time.Second)
	}
	if r.cfg.KeepScratch {
		return
	}
	for _, suf := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(r.sc.DBPath + suf)
	}
	_ = os.RemoveAll(r.sc.Projects)
	_ = os.RemoveAll(filepath.Join(r.sc.Dir, "cwd"))
	_ = os.RemoveAll(filepath.Join(r.sc.Home, ".swarmery", "worktrees.noindex"))
	_ = os.RemoveAll(r.sc.RunDir)
}

func (r *run) mintSession() (string, error) {
	var key string
	deadline := time.Now().Add(30 * time.Second)
	for {
		if key = linksig.ReadKeyFile(linksig.KeyPath(r.sc.Home)); key != "" || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if key == "" {
		return "", errors.New("loadsim: the scratch daemon minted no link token under its HOME")
	}
	return linksig.MintSession(key, time.Now())
}

func (r *run) cpu() float64 {
	c, err := ProcessCPUSec(r.sc.PID())
	if err != nil {
		r.cfg.Logf("loadsim: %v", err)
		return math.NaN()
	}
	return c
}

func (r *run) get(path string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, r.sc.BaseURL()+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Swarmery-Session", r.session)
	return r.client.Do(req)
}

func (r *run) spawns() (map[string]int64, error) {
	resp, err := r.get("/api/debug/spawns")
	if err != nil {
		return nil, fmt.Errorf("loadsim: /api/debug/spawns: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("loadsim: /api/debug/spawns: %d %s", resp.StatusCode, bytes.TrimSpace(b))
	}
	var body struct {
		Sites map[string]int64 `json:"sites"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body.Sites, nil
}

// Poll is one periodic dashboard read.
type Poll struct {
	Path  string
	Every time.Duration
}

// Client names a dashboard read pattern.
const (
	// ClientPlan is the phase contract's client: /api/sessions, /api/epics and
	// /api/system/resources every 5 s (the default, so runs stay comparable
	// across the plan's phases).
	ClientPlan = "plan"
	// ClientDashboard is what the shipped web app reads on its own
	// (DashboardPolls) — fewer reads; a sensitivity check on the api share.
	ClientDashboard = "dashboard"
)

// PlanPolls is ClientPlan's read set.
var PlanPolls = []Poll{
	{"/api/sessions", 5 * time.Second},
	{"/api/epics", 5 * time.Second},
	{"/api/system/resources", 5 * time.Second},
}

// Polls returns a client's read set (unknown → nil).
func Polls(client string) []Poll {
	switch client {
	case ClientPlan, "":
		return PlanPolls
	case ClientDashboard:
		return DashboardPolls
	}
	return nil
}

// DashboardPolls is what one open dashboard reads on its own while a run is
// live: the Sessions page (its file-contention banner refetches on every
// session_updated, debounced to at most every 10 s under a steady stream —
// web/src/components/FileContentionBanner.tsx), the Resources tab the
// operator samples from (10 s, web/src/pages/health/ResourcesTab.tsx), the
// status bar's dispatch read (15 s, web/src/workspace/StatusBar.tsx), and the
// 60 s convergence refetch, health and spend reads (web/src/lib/ws.ts,
// lib/health.ts, components/HealthFooter.tsx). GET /api/usage is left out on
// purpose: a miss there is a real request to the provider.
var DashboardPolls = []Poll{
	{"/api/files/contention", 10 * time.Second},
	{"/api/system/resources", 10 * time.Second},
	{"/api/dispatch", 15 * time.Second},
	{"/api/sessions", time.Minute},
	{"/api/health", time.Minute},
	{"/api/stats/today", time.Minute},
}

// ClientStagger is when open dashboard i of clients starts its reads: spread
// evenly across period, as tabs opened at different moments are.
func ClientStagger(i, clients int, period time.Duration) time.Duration {
	if clients <= 1 {
		return 0
	}
	return time.Duration(i) * period / time.Duration(clients)
}

// poll runs every read of the configured client on its own period
// (PollEvery > 0 flattens them all to that one period).
func (r *run) poll(ctx context.Context) {
	var wg sync.WaitGroup
	for _, p := range Polls(r.cfg.Client) {
		every := p.Every
		if r.cfg.PollEvery > 0 {
			every = r.cfg.PollEvery
		}
		wg.Add(1)
		go func(path string, every time.Duration) {
			defer wg.Done()
			for {
				r.pollOnce(path)
				if sleepCtx(ctx, every) != nil {
					return
				}
			}
		}(p.Path, every)
	}
	wg.Wait()
}

func (r *run) pollOnce(path string) {
	resp, err := r.get(path)
	r.polls.Add(1)
	if err != nil {
		r.pollErrs.Add(1)
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		r.pollErrs.Add(1)
	}
}

// ws holds the dashboard's WebSocket open, reconnecting on a drop.
func (r *run) ws(ctx context.Context) {
	u := "ws://127.0.0.1:" + strconv.Itoa(r.sc.Port) + "/api/ws"
	for ctx.Err() == nil {
		c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{
			Subprotocols: []string{"swarmery.v1", "swarmery.session." + r.session},
			HTTPHeader:   http.Header{"Origin": []string{r.sc.BaseURL()}},
		})
		if err != nil {
			if sleepCtx(ctx, 2*time.Second) != nil {
				return
			}
			continue
		}
		c.SetReadLimit(64 << 20)
		for {
			if _, _, err := c.Read(ctx); err != nil {
				break
			}
			r.wsMsgs.Add(1)
		}
		c.Close(websocket.StatusNormalClosure, "")
	}
}

// leaseLoop takes and returns a 1-worker heavy-command lease every LeaseEvery,
// the way a session's test command does.
func (r *run) leaseLoop(ctx context.Context, sessionUUID string, pid int) {
	post := func(path string, body any) (*http.Response, error) {
		b, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.sc.BaseURL()+path, bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", r.sc.BaseURL())
		req.Header.Set("X-Swarmery-Session", r.session)
		return r.client.Do(req)
	}
	for ctx.Err() == nil {
		resp, err := post("/api/lease/acquire", map[string]any{"want": 1, "min": 1, "pid": pid, "session": sessionUUID})
		if err != nil {
			if ctx.Err() == nil {
				r.leaseErrs.Add(1)
			}
		} else {
			var g struct {
				ID string `json:"id"`
			}
			if resp.StatusCode == http.StatusOK {
				_ = json.NewDecoder(resp.Body).Decode(&g)
			} else if resp.StatusCode != http.StatusNoContent {
				r.leaseErrs.Add(1)
			}
			resp.Body.Close()
			if g.ID != "" {
				r.leases.Add(1)
				_ = sleepCtx(ctx, r.cfg.LeaseHold)
				if rr, err := post("/api/lease/release", map[string]string{"id": g.ID}); err == nil {
					rr.Body.Close()
				}
			}
		}
		if sleepCtx(ctx, r.cfg.LeaseEvery) != nil {
			return
		}
	}
}

func (r *run) profile(ctx context.Context, seconds int, out string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		r.sc.PprofURL()+"/debug/pprof/profile?seconds="+strconv.Itoa(seconds), nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: time.Duration(seconds)*time.Second + 2*time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("pprof: %d %s", resp.StatusCode, bytes.TrimSpace(b))
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// seedIdle writes n idle transcripts — a few old lines each, mtime three days
// back — spread over 40 project dirs, the shape of a long-used projects root.
func seedIdle(root string, n int, t *Template) error {
	old := time.Now().Add(-72 * time.Hour)
	for i := 0; i < n; i++ {
		s := &Session{Root: root, UUID: NewUUID(), CWD: "/loadsim/idle/project-" + strconv.Itoa(i%40)}
		f, err := openAppend(s.MainPath())
		if err != nil {
			return err
		}
		rp := newReplayer(t, s)
		for j := 0; j < 6 && j < len(t.Lines); j++ {
			if _, err := f.Write(rp.line(old.Add(time.Duration(j) * time.Second))); err != nil {
				f.Close()
				return err
			}
		}
		if err := f.Close(); err != nil {
			return err
		}
		if err := os.Chtimes(s.MainPath(), old, old); err != nil {
			return err
		}
	}
	return nil
}

func sumWritten(ss []*Session) int64 {
	var n int64
	for _, s := range ss {
		n += s.Written()
	}
	return n
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func roundMap(m map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(m))
	for k, v := range m {
		out[k] = round2(v)
	}
	return out
}

func sortedKeys(m map[string]float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
	return keys
}

// Summary renders the report for a terminal.
func (r Report) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "sessions=%d window=%.0fs daemon cpu=%.1fs → %.1f%% of a core\n",
		r.Sessions, r.DurationS, r.DaemonCPUSec, r.DaemonCPUPctOfCore)
	fmt.Fprintf(&b, "spawns/min total=%.1f  sqlite=%.1f%%  gc=%.1f%%  unlabeled=%.1f%%  lines=%d ingested=%d\n",
		r.SpawnsTotalPerMin, r.SQLitePct, r.GCPct, r.UnlabeledPct, r.LinesWritten, r.IngestedLines)
	for _, k := range sortedKeys(r.SubsystemPct) {
		fmt.Fprintf(&b, "  subsystem %-16s %6.2f%%\n", k, r.SubsystemPct[k])
	}
	for _, k := range sortedKeys(r.SpawnsPerMin) {
		fmt.Fprintf(&b, "  spawns    %-24s %8.2f/min\n", k, r.SpawnsPerMin[k])
	}
	return b.String()
}

// CheckOutDir refuses an out dir that the scratch daemon's ingest excludes.
// The synthetic sessions' cwd lives under <out>/scratch, and the scratch
// daemon runs with the default project exclusion (Scratch.Env drops every
// SWARMERY_* var, SWARMERY_EXCLUDE included), so with --out under /tmp every
// session is excluded and the run measures no ingest at all — the 2026-12-14
// gate ingested 0 of 3320 lines that way. The path's symlinks are resolved
// when it exists (macOS /tmp is /private/tmp; both are in the list).
func CheckOutDir(out string) error {
	abs, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	excl := ingest.ParseExcludeList(ingest.DefaultExclude)
	if excl.MatchPath(filepath.Join(abs, "scratch")) {
		return fmt.Errorf("loadsim: --out %s is excluded from the scratch daemon's ingest (%s), so the run would measure no ingest; use a dir outside it", out, ingest.DefaultExclude)
	}
	return nil
}
