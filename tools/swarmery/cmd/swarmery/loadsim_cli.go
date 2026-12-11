package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/loadsim"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/sysscan"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// cmdDev is `swarmery dev <tool>`: developer tooling that is not part of the
// daemon's surface.
func cmdDev(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: swarmery dev loadsim --sessions N --duration D --out DIR [flags]")
		return 2
	}
	switch args[0] {
	case "loadsim":
		return cmdDevLoadsim(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown dev tool %q (have: loadsim)\n", args[0])
		return 2
	}
}

// cmdDevLoadsim is `swarmery dev loadsim`: a load run against a scratch daemon
// (internal/loadsim). It never touches the live daemon, its DB (read once,
// read-only, through sqlite3 .backup) or ~/.claude/projects.
func cmdDevLoadsim(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("dev loadsim", flag.ContinueOnError)
	fs.SetOutput(stderr)
	home, _ := os.UserHomeDir()
	sessions := fs.Int("sessions", 8, "synthetic sessions to drive")
	duration := fs.Duration("duration", 10*time.Minute, "measured window")
	out := fs.String("out", "", "output dir: report.json, cpu.pprof, scratch/ (required)")
	dbFrom := fs.String("db-from", filepath.Join(home, ".swarmery", "swarmery.db"), "live DB to copy read-only (sqlite3 .backup)")
	binary := fs.String("binary", "", "swarmery binary the scratch daemon runs (default: this one)")
	warmup := fs.Duration("warmup", 4*time.Minute, "settle time after the scratch daemon answers, before the window")
	idle := fs.Int("idle-transcripts", 3234, "idle transcripts beside the sessions (the live root held 3 234 on 2026-12-11)")
	fixtures := fs.String("fixtures", "testdata/fixtures", "the transcript fixtures dir (tools/swarmery/testdata/fixtures)")
	rate := fs.Float64("lines-per-min", 0, "main transcript lines per minute per session (0 = the fixture's own pace)")
	project := fs.String("project", "", `slug of the project the sessions run in, as phase runs do ("" = the copy's busiest project; "-" = none)`)
	linkOn := fs.Bool("link", true, "drive each session's swarmery-link mod traffic (event batches every 2 s, command long-poll)")
	lineBytes := fs.Int("line-bytes", loadsim.LiveLineBytes, "pad tool output so the mean transcript line is this many bytes (the live 8-run window's mean; 0 = the fixture as written)")
	client := fs.String("client", loadsim.ClientPlan, `dashboard reads: "plan" (sessions, epics, resources every 5 s) or "dashboard" (the web app's own periods)`)
	poll := fs.Duration("poll-every", 0, "flatten every dashboard read to this period (0 = each read's own period)")
	clients := fs.Int("clients", 1, "open dashboards: each holds its own WebSocket and runs --client's reads")
	profile := fs.Int("profile-seconds", 60, "CPU profile length, taken mid-window")
	claudeDir := fs.String("claude-dir", sysscan.DefaultClaudeDir(), "~/.claude the scratch daemon's sysscan reads (read-only)")
	wsRoot := fs.String("workspace-root", wsingest.Root(), "workspace the scratch daemon's wsingest reads (read-only)")
	keep := fs.Bool("keep-scratch", false, "keep the scratch DB copy and transcripts after the run")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *out == "" || *sessions < 0 || *duration <= 0 {
		fmt.Fprintln(stderr, "dev loadsim: --out is required; --sessions ≥ 0; --duration > 0")
		return 2
	}
	bin := *binary
	if bin == "" {
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintf(stderr, "dev loadsim: own binary: %v\n", err)
			return 1
		}
		bin = exe
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := log.New(stderr, "", log.LstdFlags)
	rep, err := loadsim.Run(ctx, loadsim.Config{
		Sessions:        *sessions,
		Duration:        *duration,
		Out:             *out,
		DBFrom:          *dbFrom,
		Binary:          bin,
		Warmup:          *warmup,
		IdleTranscripts: *idle,
		MainFixture:     filepath.Join(*fixtures, "tool-heavy-session.jsonl"),
		SubagentFixture: filepath.Join(*fixtures, "subagent-session", "subagents", "agent-ab12cd34ef56ab78d.jsonl"),
		IdleFixture:     filepath.Join(*fixtures, "simple-session.jsonl"),
		LinesPerMin:     *rate,
		LineBytes:       *lineBytes,
		Client:          *client,
		PollEvery:       *poll,
		Clients:         *clients,
		ProfileSeconds:  *profile,
		ClaudeDir:       *claudeDir,
		WorkspaceRoot:   *wsRoot,
		KeepScratch:     *keep,
		NoLink:          !*linkOn,
		Project:         *project,
		Logf:            logger.Printf,
	})
	if err != nil {
		fmt.Fprintf(stderr, "dev loadsim: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, rep.Summary())
	fmt.Fprintf(stdout, "report: %s\n", filepath.Join(*out, "report.json"))
	return 0
}
