// Command swarmery is the control-plane daemon CLI:
//
//	swarmery ingest <file.jsonl>   parse one transcript into the local DB
//	swarmery backfill              one-shot full scan of every projects root
//	swarmery serve                 serve the API/SPA + live ingest pipeline
//	swarmery recost                recompute cost_usd for all turns
//	swarmery economics             five token-economy metrics (read-only)
//	swarmery phase-report          phase-run baseline over a date window (read-only)
//	swarmery stale                 tasks claiming to run with no sign of it (read-only)
//	swarmery backup                write a VACUUM-INTO snapshot of the DB
//	swarmery prune                 retention: roll up + delete old sessions' raw rows
//	swarmery memory consolidate    shrink a project's always-loaded auto-memory index
//	swarmery memory lint           auto-memory lines claiming merged PRs are open (read-only)
//	swarmery decide eval           replay the classifier over recorded ground truth (read-only)
//	swarmery install               auto-start: launchd (macOS) or systemd --user (Linux)
//	swarmery hook <event>          runtime shim invoked by Claude Code hooks
//	swarmery hooks <cmd>           manage hook entries in project settings
//	swarmery onboard <slug>        bootstrap a consumer project (.claude + workspace)
//	swarmery agents sync           regenerate the project-local agent overrides
//	swarmery link token            print / rotate the swarmery link token
//	swarmery ghinbox sync          prReview repos' new issues/PRs/comments → triage cards
//	swarmery api <METHOD> <path>   one signed request to the daemon's HTTP API
//	swarmery lease acquire|release the heavy-command lease's CLI (cpu-cap shim)
//	swarmery open                  open the dashboard unlocked (one-use ticket)
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/accountdoctor"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/actuals"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/advisor"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/agentsync"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/api"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/approvals"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/automode"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/calibration"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/cost"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/decide"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/dispatch"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/economics"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/evals"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/extract"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/guards"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/handoff"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/hookcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/hookshim"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/hoststat"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/installer"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/lessons"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/link"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/linksig"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/loadsim"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/logbuf"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/logtrim"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mcpcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/memconsolidate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/modeleval"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/notify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/onboard"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasereport"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/plainsum"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planrun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/playbooks"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/plugindrift"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/pprofopt"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procwatch"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/proflabel"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/prune"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quota"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/redact"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/replyextract"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repopath"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/route"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/routines"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore/cpucap"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runtruth"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settingsoverlay"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawnpath"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/staleness"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/stall"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/surprise"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/sysedit"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/sysscan"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskcap"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/term"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/toolproc"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/trajeval"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/trajjudge"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/triage"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wtjanitor"
)

const defaultPort = 7777

func main() {
	// A synthetic session's process tree (`swarmery dev loadsim`) runs this
	// binary as its sleeper: with LOADSIM_SLEEPER=1 it sleeps until killed.
	loadsim.SleeperMain()
	log.SetFlags(0)
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	// `version` / `--version` / `-v` need no database, no flags and no daemon,
	// so they are answered before the subcommand switch and its flag parsing.
	if isVersionCommand(os.Args[1]) {
		cmdVersion(os.Stdout)
		return
	}
	var err error
	switch os.Args[1] {
	case "ingest":
		err = cmdIngest(os.Args[2:])
	case "backfill":
		err = cmdBackfill(os.Args[2:])
	case "serve":
		err = cmdServe(os.Args[2:])
	case "cachecold-backfill":
		err = cmdCacheColdBackfill(os.Args[2:], os.Stdout)
	case "recost":
		err = cmdRecost(os.Args[2:])
	case "modeleval":
		err = cmdModelEval(os.Args[2:])
	case "routine":
		err = cmdRoutine(os.Args[2:])
	case "stale":
		err = cmdStale(os.Args[2:])
	case "actuals":
		err = cmdActuals(os.Args[2:])
	case "economics":
		err = cmdEconomics(os.Args[2:])
	case "phase-report":
		err = cmdPhaseReport(os.Args[2:])
	case "calibration":
		err = cmdCalibration(os.Args[2:])
	case "backup":
		err = cmdBackup(os.Args[2:])
	case "prune":
		err = cmdPrune(os.Args[2:])
	case "memory":
		err = cmdMemory(os.Args[2:])
	case "worktrees":
		err = cmdWorktrees(os.Args[2:])
	case "wtcleanup":
		err = cmdWtcleanup(os.Args[2:])
	case "wscan":
		err = cmdWscan(os.Args[2:])
	case "evals-import":
		err = cmdEvalsImport(os.Args[2:])
	case "sysscan":
		err = cmdSysscan(os.Args[2:])
	case "skill-audit":
		err = skillAudit(os.Args[2:], os.Stdout)
	case "install":
		err = installer.CmdInstall(os.Args[2:])
	case "uninstall":
		err = installer.CmdUninstall(os.Args[2:])
	case "status":
		// fusion phase 9 (Console/DX): `status` now prints the live DAEMON
		// snapshot (health + today-stats + approvals) and exits 1 when the
		// daemon is unreachable, so it is usable in scripts. The launchd
		// service introspection the command used to print moved to
		// `service-status` (below) and stays reachable.
		os.Exit(cmdStatus(os.Args[2:]))
	case "service-status":
		err = installer.CmdStatus(os.Args[2:])
	case "service-reload":
		// Internal: the detached half of `install` on macOS (installer.System.Detach).
		err = installer.CmdServiceReload(os.Args[2:])
	case "console":
		err = cmdConsole(os.Args[2:])
	case "hook":
		// Runtime shim: NEVER fails (fail-open D3) — exit code is always 0.
		os.Exit(cmdHook(os.Args[2:]))
	case "hooks":
		err = hookcfg.Cmd(os.Args[2:])
	case "agents":
		// Exit code is the contract: `agents sync --check` exits 1 on drift so
		// CI can gate on it, which log.Fatalf's blanket 1 could not express.
		os.Exit(agentsync.Cmd(os.Args[2:]))
	case "onboard":
		err = cmdOnboard(os.Args[2:])
	case "offboard":
		err = cmdOffboard(os.Args[2:])
	case "attach":
		err = cmdAttach(os.Args[2:])
	case "account":
		err = cmdAccount(os.Args[2:])
	case "decide":
		// Exit code is the contract (decide_cli.go): 1 means an agreement floor
		// was missed, 2 a usage or database error — log.Fatalf's blanket 1
		// could not tell the two apart.
		os.Exit(cmdDecide(os.Args[2:]))
	case "triage":
		// Exit code is the contract (triage_cli.go): the nightly routine runs
		// `triage run` as a command step, so 0 / 1 / 2 must stay distinct.
		os.Exit(cmdTriage(os.Args[2:]))
	case "link":
		err = cmdLink(os.Args[2:], os.Stdout)
	case "ghinbox":
		// Exit code is the contract (ghinbox_cli.go): the github-inbox routine
		// runs `ghinbox sync --all` as a command step, and a 1 there is what
		// keeps the next run's window from moving past an unread repository.
		os.Exit(cmdGhinbox(os.Args[2:]))
	case "rescrub":
		err = cmdRescrub(os.Args[2:], os.Stdout)
	case "workaround-backfill":
		err = cmdWorkaroundBackfill(os.Args[2:], os.Stdout)
	case "plan-check":
		// Exit code is the contract: 0 complete, 1 problems, 2 usage.
		os.Exit(cmdPlanCheck(os.Args[2:], os.Stdout, os.Stderr))
	case "migrate-plans":
		// Exit code is the contract (migrate_plans_cli.go): 0 done, 1 a move
		// failed, 2 usage or a database another writer (the daemon) holds.
		os.Exit(cmdMigratePlans(os.Args[2:], os.Stdout, os.Stderr))
	case "check":
		// Exit code is the contract (check_cli.go): 0 for any report, 2 for
		// a usage error or an unreadable project root.
		os.Exit(cmdCheck(os.Args[2:], os.Stdout, os.Stderr))
	case "api":
		// Exit code is the contract (api_cli.go): scripts tell a refused
		// request (1) from a usage or transport error (2).
		os.Exit(cmdAPI(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	case "lease":
		// Exit code is the contract (lease_cli.go): 0 granted/best-effort
		// released, 2 anything else — the cpu-cap shim's fail-open signal.
		os.Exit(cmdLease(os.Args[2:], os.Stdout, os.Stderr))
	case "open":
		os.Exit(cmdOpen(os.Args[2:], os.Stdout, os.Stderr))
	case "dev":
		// Developer tooling (loadsim_cli.go): `swarmery dev loadsim`.
		os.Exit(cmdDev(os.Args[2:], os.Stdout, os.Stderr))
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if isUsage(err) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err != nil {
		log.Fatalf("error: %v", err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  swarmery ingest   [--db <path>] <file.jsonl>
  swarmery backfill [--db <path>] [--projects-root <dir>] [--rebuild-text]
  swarmery serve    [--db <path>] [--port <n>] [--bind <addr>] [--projects-root <dir>]
                    [--rescan <dur>] [--full-rescan <dur>] [--status-tick <dur>] [--approval-timeout <dur>]
                    [--active-window <dur>] [--idle-window <dur>] [--no-ingest]
                    [--exclude-projects <globs>]  (default '/tmp/*,/private/tmp/*')
                    [--answer-delivery <updated-input|deny-message>]
                    [--prod-deploy-patterns <rule globs>]  (added to the always-on defaults)
                    [--notify-url <url>] [--notify-events <list>] [--notify-template <generic|ntfy|telegram>]
                    [--notify-telegram-chat <id>]
                    [--reply-extract] [--reply-extract-daily-cap <n>]  (off by default; sends the waiting question to the Claude API)
  swarmery recost   [--db <path>]
  swarmery cachecold-backfill [--db <path>] [--since 30d]
                                   re-derive turns.cold_restart (a turn that re-wrote its whole
                                   context after the prompt cache expired) over the window and
                                   print what factors 0.7 / 0.8 / 0.9 would mark; idempotent
  swarmery stale [--db <path>] [--project <id>] [--all]
  swarmery actuals backfill [--db <path>] [--force] [--dry-run] [--verbose]
                                   best-effort: record phase_actuals for past phase runs whose
                                   run branch still exists (latest run per phase only); every
                                   other run is skipped and counted by reason
  swarmery economics [--db <path>] [--since <YYYY-MM-DD>] [--until <YYYY-MM-DD>]
                    [--project <id>] [--json] [--current-model]
                                   token economy of the agent system: cost per completed task,
                                   cache efficiency, delegation cost, wasted work, model mix
                                   (read-only; safe while the daemon is serving).
                                   --current-model prints ONLY the model id with the most
                                   assistant turns in the last 30 days, for scripts.
  swarmery phase-report [--db <path>] [--from <YYYY-MM-DD>] [--to <YYYY-MM-DD>] [--json]
                                   phase-run baseline: outcomes, what the noops waited on,
                                   router, verifier, review runs and reopens over the window
                                   (default: the last 30 days; read-only, never migrates)
  swarmery calibration [--db <path>] [--by <dims>] [--json]
                                   forecast calibration and mean surprise per group
                                   (dims: agent,model,effort,project; default model,effort —
                                   the model-upgrade routine's comparison column). Groups under
                                   20 non-post-hoc samples are hidden. Read-only.
  swarmery backup   [--db <path>] [--out <path>]   VACUUM-INTO snapshot (safe while serving)
  swarmery rescrub  --count --db <copy.db>          per-class counts of secret-shaped values the
                                   background rescrub would mask (values never printed; read-only)
  swarmery plan-check <plan-dir> [--json]
  swarmery migrate-plans --dry-run|--apply [--project <slug>] [--include-in-progress]
                         [--workspace-root <dir>] [--db <path>]
                                   move the old private workspace into each project: plans to
                                   specs/NNN-slug/ (numbered by start date, old ids kept as
                                   aliases), cards and service data to <project>/.swarmery/
                                   workspace/. --dry-run lists every move and changes nothing;
                                   --apply exits 2 while the daemon runs. A plan being worked on
                                   (a run, or a phase doc saying Status: In progress) stays put;
                                   --include-in-progress moves the latter. The old workspace stays
                                   on disk, each moved dir marked .migrated.
  swarmery check test-limits [--project <dir>] [--json]
                                   planner completeness gate: every README table row has its
                                   phase doc and every spec.md criterion is covered (exit 1 if not)
  swarmery workaround-backfill [--db <path>] [--since <Nd>] [--plan <yyyy-mm-dd-slug>]
                                   scan phase-linked sessions since --since (default 30d) for
                                   guards.json workaroundWords; idempotent; prints per-phase counts
  swarmery prune    [--db <path>] --older-than <Nd> [--dry-run]
                                   retention: write daily_rollups for sessions ended > Nd ago,
                                   delete their events/file_changes/turns (headers kept, pruned=1),
                                   VACUUM at the end; --dry-run prints per-table counts only
  swarmery memory consolidate (--project <path> [--yes] [--dry-run] | --all [--db <path>]) [--claude-dir <dir>]
                                   shrink a project's ALWAYS-LOADED auto-memory index: move
                                   closed entries out of MEMORY.md into memory/closed/ (the
                                   topic file moves too — a file left behind stays a recall
                                   candidate). Without --yes it only PRINTS the plan and writes
                                   nothing (--dry-run spells that default out); with --yes every
                                   touched file is backed up first. Entries with an open tail,
                                   and entries an open memory still [[links]] to, are always
                                   held back. --project needs no daemon and never opens the
                                   database. --all prints one dry-run plan per non-archived
                                   project (read-only project list from the database, no
                                   migrations) and REFUSES --yes — it is the weekly
                                   memory-review routine's step, never an apply.
  swarmery memory lint (--project <path> | --all [--db <path>]) [--claude-dir <dir>] [--json]
                                   auto-memory lines that claim a PR is still open when the
                                   project's git history already carries its merge (merge
                                   commit or squash). A report, not a gate: exit 0 either way,
                                   nothing is edited. --project never opens the database;
                                   --all reads the non-archived project list from it (read-only,
                                   no migrations). The same report R13 and the Memory page show.
  swarmery skill-audit [--db <path>] [--json] [--similarity <0..1>] [--p95 <n>] [--window <days>]
                                   unused agents and skills, similar skill descriptions and the
                                   per-project p95 of skills loaded per session, computed now from
                                   the registry and the last 30 days of events (usage matched by
                                   name). Thresholds default to guards.json; the flags override them
                                   for one run (calibration). Read-only, never migrates; exit 0
                                   whatever it finds. The weekly skill-audit routine's first step.
  swarmery wscan    [--db <path>] [--workspace-root <dir>]   one-shot workspace scan
  swarmery wtcleanup scan [--db <path>] [--json] [--out <file>]
                                   read-only: the janitor's keep-unmerged worktrees whose phase or
                                   card is closed, with a proof (landing merged / content diff)
  swarmery wtcleanup propose [--db <path>] [--json]
                                   store them as the Needs-you "Worktree cleanup" card
  swarmery wtcleanup apply --id <proposal> --path <worktree> [--path ...] [--db <path>]
                                   remove selected worktrees (proof required, salvage branch first)
  swarmery evals-import [--db <path>] --agent <name> <results.json>
                                   import a promptfoo results.json as an eval run for a
                                   registry agent (idempotent per suite + started_at)
  swarmery sysscan  [--db <path>] [--claude-dir <dir>] [--overlays-dir <dir>]
                                   one-shot system-config scan (agents/skills/hooks/commands)
  swarmery install  [--port <n>] [--onboard-roots <dirs>] [--workspace-root <dir>] [--statusline-src <dir>]
                    [--projects-roots <dirs|auto>] [--trusted-origins <origins>]
                                   auto-start (launchd on macOS, systemd --user on Linux); bakes SWARMERY_* into the service definition
                                   (--onboard-roots enables POST /api/projects/onboard + the dashboard button;
                                   --projects-roots auto makes every ~/.claude*/projects account visible)
  swarmery uninstall               remove the launchd / systemd --user service (keeps logs+db)
  swarmery status   [--port <n>] [--url <base>]
                                   live daemon snapshot (version/uptime/db/migrations/
                                   ingest-lag + today sessions/cost/tokens + dispatch +
                                   approvals/ws-clients); exit 1 when the daemon is down
  swarmery console  [--port <n>] [--url <base>]
                                   interactive TUI attached to the daemon: live event
                                   feed + approvals (y/n) + dispatcher pause ([p])
  swarmery service-status          service health (launchd on macOS, systemd --user on Linux): pid, uptime, db size
  swarmery version                 print the build identity (one line; also --version, -v)
  swarmery link token [--rotate | --print-path]
                                   the swarmery link's bearer token (~/.swarmery/link-token, 0600,
                                   minted on first use): no flag prints it, --print-path prints the
                                   file path, --rotate mints a new one (a running daemon picks it up
                                   on the next request that presents it). Never opens the database
  swarmery ghinbox sync (--project <id|slug> | --all) [--since <RFC3339>] [--dry-run] [--db <path>]
                                   GitHub inbox: one triage card per open issue / PR of the
                                   prReview repos that is new or got a comment since the last
                                   ok github-inbox run (else 24h); read with the daemon's stored
                                   token only; never writes todo; --dry-run writes nothing
  swarmery api <METHOD> <path> [--data <json>|@file|@-] [--port <n>] [--url <base>]
                                   one request to the daemon's HTTP API, signed with the link
                                   token (Swarmery-HMAC; the token never goes on the wire). The
                                   way scripts write to the daemon: a write without an Origin
                                   needs link auth. Body to stdout; exit 0 on 2xx, 1 on another
                                   status, 2 on a usage or transport error
  swarmery open [--print] [--session <uuid>] [--port <n>] [--url <base>] [--key-file <path>]
                                   open the dashboard (or a session's page) unlocked, by the
                                   daemon's loopback address literal (127.0.0.1): the
                                   dashboard's writes need a session token, which the browser
                                   gets by redeeming a ticket signed with the link token. The
                                   ticket rides in the URL fragment and works once, within 2
                                   minutes; --print prints the URL instead of opening it
  swarmery hook <permission-request|stop>          Claude Code hook shim (reads stdin)
  swarmery hooks <install|uninstall|status> [--project <path>] [--all] [--port <n>]
  swarmery agents sync [--project <name|dir>] [--check] [--claude-dir <dir>] [--marketplace <name>]
                                   regenerate the .claude/agents/<name>.md overrides a project
                                   declares under swarmery.agents in its settings.json: the upstream
                                   pack agent with exactly the isolation key changed, stamped with
                                   the upstream source_sha; --check writes nothing and exits 1 when
                                   a stamp no longer matches upstream
  swarmery onboard <slug> [pack ...] [--dir <path>] [--workspace-root <path>] [--statusline-src <path>]
                                   bootstrap a consumer project: .claude/settings.json +
                                   project.json skeleton + workspace namespace (idempotent;
                                   the statusline is opt-in — deployed + wired only with --statusline-src)
  swarmery offboard [slug] [--dir <path>] [--dry-run]
                                   detach swarmery from a project: prune the swarmery-owned
                                   entries from .claude/settings.json (backs up to .bak; idempotent)
  swarmery attach   [--dir <path>] [--workspace-root <path>] [--statusline-src <path>] [--dry-run]
                                   re-enable a detached project: merge the swarmery entries back
                                   into settings.json, restore project.json from .bak, reinstall
                                   hooks (idempotent; the inverse of offboard)
  swarmery account list|which|use|clear|env|exec|estate [--path <dir>]
                                   multi-account terminal surface: which account and estate a
                                   project runs under, bind/clear it, declare an estate root,
                                   print its env line, run a command under it
                                   (never contacts the daemon)
  swarmery account prune [--path <dir>] [--apply] [--include-tracked] [--json]
                                   remove the settings keys the project's estate already supplies
                                   from the files under <dir>; a dry run unless --apply; refuses a
                                   git-tracked file without --include-tracked (not the retention
                                   prune above)
  swarmery decide eval [--db <path>] [--llm] [--truth-since <RFC3339>] [--questions <a,b>]
                    [--limit <n>] [--json] [--out <file>]
                    [--min-outcome <f>] [--min-failure <f>] [--min-task <f>]
                                   replay the local classifier over recorded ground truth and
                                   report agreement per D2 question (read-only, never migrates;
                                   safe while the daemon is serving). --llm also asks the local
                                   model (SWARMERY_DECIDE_URL); exit 1 when a --min-* floor is
                                   missed, 2 on a usage or database error
  swarmery triage run [--kinds <a,b>] [--project <slug>] [--cap <n>] [--trigger operator|schedule]
                    [--wait] [--wait-timeout <dur>] [--port <n>] [--url <base>]
                                   start an inbox triage run on the running daemon; --wait follows
                                   it to the end and prints one summary line. exit 0 the run ended
                                   ok or another run is already active, 1 it ended failed, the wait
                                   timed out or was cancelled, or the run no longer exists, 2 usage
                                   or the daemon is unreachable
  swarmery triage check [--run <id>] [--strict-leftovers] [--db <path>]
                                   read-only audit of one triage run (default: the newest
                                   fleet-wide operator run): status ok, counters vs verdict rows,
                                   and the classifier sessions still queued in the run's own scope
                                   split into covered by this run, held by an earlier run, arrived
                                   after the run started, and unexplained; unexplained ones fail
                                   only with --strict-leftovers. exit 0 match, 1 mismatch or no
                                   such run, 2 usage or database error
  env: SWARMERY_PORT, SWARMERY_PRICING, SWARMERY_EXCLUDE, SWARMERY_WORKSPACE_ROOT
       SWARMERY_PROJECTS_ROOTS (comma-separated transcript roots, one per Claude Code config dir;
       'auto' = every ~/.claude*/projects that exists — legacy singular: SWARMERY_PROJECTS_ROOT;
       unset: serve reads ~/.claude/projects only, backfill behaves as 'auto')
       SWARMERY_ONBOARD_ROOTS (comma-separated allow-list; enables POST /api/projects/onboard), SWARMERY_STATUSLINE_SRC
       SWARMERY_TRUSTED_ORIGINS (comma-separated extra browser origins, scheme://host[:port], that
       pass the cross-origin fence on writes and /api/ws, and whose hosts pass the Host fence
       on every route; empty = the daemon's own origin only: loopback on the bound port)
       SWARMERY_SETTINGS_OVERLAYS (descriptor of settings files that also apply to given project
       roots; default ~/.swarmery/overlays.json — missing = repo-only plugin detection)
       SWARMERY_NOTIFY_URL, SWARMERY_NOTIFY_EVENTS, SWARMERY_NOTIFY_TEMPLATE, SWARMERY_NOTIFY_TELEGRAM_CHAT
       SWARMERY_RETENTION_DAYS (daily telemetry prune window while serving; default 60,
       0 disables, values 1..13 are raised to 14 — the daemon never VACUUMs)
       SWARMERY_RUN_DIR (run artifacts; default ~/.swarmery/run — composed --settings files live in
       <dir>/settings, 0600 in a 0700 dir, pruned after 14 days at daemon start)`)
}

// autoProjectsRoots is the SWARMERY_PROJECTS_ROOTS value that means "find them
// yourself": every ~/.claude*/projects that exists. It covers the
// CLAUDE_CONFIG_DIR convention (~/.claude, ~/.claude-<account>, …) without the
// user having to enumerate accounts that differ per machine.
const autoProjectsRoots = "auto"

// defaultProjectsRoots resolves the ingest roots, in this order:
//
//  1. SWARMERY_PROJECTS_ROOTS (plural, comma-separated). The literal value
//     "auto" globs $HOME/.claude*/projects, keeps the existing dirs, sorted.
//  2. SWARMERY_PROJECTS_ROOT (singular, legacy) as a one-element list.
//  3. ~/.claude/projects alone.
//
// Configure nothing and you get exactly rule 3 — byte-identical to the
// single-root daemon this replaced.
func defaultProjectsRoots() []string {
	if v := settings.Getenv("SWARMERY_PROJECTS_ROOTS"); v != "" {
		if v == autoProjectsRoots {
			// An auto scan that finds nothing falls through to the plain
			// default so failures name a concrete path ("~/.claude/projects
			// does not exist") instead of an empty list.
			if roots := claudeacct.ProjectsRoots(); len(roots) > 0 {
				return roots
			}
		} else if roots := splitRoots(v); len(roots) > 0 {
			return roots
		}
	}
	if v := settings.Getenv("SWARMERY_PROJECTS_ROOT"); v != "" {
		return []string{v}
	}
	return []string{defaultClaudeProjectsRoot()}
}

// cliDefaultProjectsRoots is the roots default for one-shot CLI subcommands
// that read transcripts (backfill). With neither SWARMERY_PROJECTS_ROOTS nor
// SWARMERY_PROJECTS_ROOT set it behaves as "auto" — a shell never carries the
// launchd plist's SWARMERY_PROJECTS_ROOTS=auto, and a manual replay that
// silently skipped a second account's ~/.claude-<acct>/projects is the bug
// this exists for. Anything configured is honoured exactly as the daemon does.
// serve keeps defaultProjectsRoots (configure nothing → ~/.claude/projects).
func cliDefaultProjectsRoots() []string {
	if settings.Getenv("SWARMERY_PROJECTS_ROOTS") == "" && settings.Getenv("SWARMERY_PROJECTS_ROOT") == "" {
		if roots := claudeacct.ProjectsRoots(); len(roots) > 0 {
			return roots
		}
	}
	return defaultProjectsRoots()
}

// defaultClaudeProjectsRoot is the stock single root: ~/.claude/projects.
func defaultClaudeProjectsRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".claude/projects"
	}
	return home + "/.claude/projects"
}

// splitRoots parses a comma-separated roots list: blanks dropped, order kept,
// duplicates collapsed (a doubled root would scan and log everything twice).
func splitRoots(v string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" || seen[part] {
			continue
		}
		seen[part] = true
		out = append(out, part)
	}
	return out
}

// rootsFlag is the --projects-root flag value: comma-separated AND repeatable.
// The FIRST Set call REPLACES the env/HOME-derived default (an explicit flag
// must never silently inherit an env root), every later one appends — so
// `--projects-root a,b --projects-root c` yields [a b c].
type rootsFlag struct {
	vals     *[]string
	fromFlag bool
}

func (r *rootsFlag) String() string {
	if r == nil || r.vals == nil {
		return ""
	}
	return strings.Join(*r.vals, ",")
}

func (r *rootsFlag) Set(v string) error {
	parts := splitRoots(v)
	if len(parts) == 0 {
		return fmt.Errorf("--projects-root: no path in %q", v)
	}
	if !r.fromFlag {
		*r.vals = nil
		r.fromFlag = true
	}
	for _, p := range parts {
		if !slices.Contains(*r.vals, p) {
			*r.vals = append(*r.vals, p)
		}
	}
	return nil
}

// pipelineFlags registers the ingest flags with the daemon's roots default.
func pipelineFlags(fs *flag.FlagSet) *ingest.Config {
	return pipelineFlagsWithRoots(fs, defaultProjectsRoots())
}

// pipelineFlagsWithRoots registers the ingest flags with roots as the
// --projects-root default.
func pipelineFlagsWithRoots(fs *flag.FlagSet, roots []string) *ingest.Config {
	cfg := &ingest.Config{Exclude: defaultExclude(), ProjectsRoots: roots}
	fs.Var(&rootsFlag{vals: &cfg.ProjectsRoots}, "projects-root",
		"Claude Code projects root(s) to ingest — comma-separated, repeatable "+
			"(env: SWARMERY_PROJECTS_ROOTS, 'auto' = every ~/.claude*/projects; "+
			"legacy singular: SWARMERY_PROJECTS_ROOT)")
	fs.DurationVar(&cfg.RescanInterval, "rescan", ingest.DefaultRescanInterval,
		"targeted fallback rescan interval (recently written transcripts only)")
	fs.DurationVar(&cfg.FullRescanInterval, "full-rescan", ingest.DefaultFullRescanInterval,
		"full fallback rescan interval (every transcript under every root)")
	fs.DurationVar(&cfg.StatusInterval, "status-tick", 10*time.Second, "session-status recompute interval")
	fs.DurationVar(&cfg.Thresholds.Active, "active-window", 2*time.Minute, "session considered active within this window")
	fs.DurationVar(&cfg.Thresholds.Idle, "idle-window", 30*time.Minute, "session considered idle within this window")
	fs.DurationVar(&cfg.Thresholds.AwaitAfter, "awaiting-after", 3*time.Minute,
		"quiet time after an end_turn before an interactive session counts as awaiting the operator's reply")
	fs.Var(&cfg.Exclude, "exclude-projects",
		"comma-separated path globs never tracked as projects (env: SWARMERY_EXCLUDE; '' disables)")
	return cfg
}

// excludeEnv is the exclusion knob; read with LookupEnv because an explicitly
// empty value means something (no exclusion) that unset does not.
const excludeEnv = "SWARMERY_EXCLUDE"

// defaultExclude resolves SWARMERY_EXCLUDE, falling back to the throwaway-dir
// default. An explicitly EMPTY env value disables exclusion.
func defaultExclude() ingest.ExcludeList {
	if v, ok := settings.LookupEnv(excludeEnv); ok {
		return ingest.ParseExcludeList(v)
	}
	return ingest.ParseExcludeList(ingest.DefaultExclude)
}

func dbFlag(fs *flag.FlagSet) *string {
	def, err := store.DefaultDBPath()
	if err != nil {
		def = "swarmery.db"
	}
	return fs.String("db", def, "path to the SQLite database")
}

func cmdIngest(args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ExitOnError)
	dbPath := dbFlag(fs)
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: swarmery ingest [--db <path>] <file.jsonl>")
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	stats, err := ingest.File(db, fs.Arg(0))
	if err != nil {
		return err
	}
	fmt.Printf("ingested %s\n  projects: %d created\n  sessions: %d created\n  turns: %d created\n  events: %d created\n  file_changes: %d created\n  skipped lines: %d\n",
		fs.Arg(0), stats.Projects, stats.Sessions, stats.Turns, stats.Events, stats.FileChanges, stats.SkippedLines)
	return nil
}

// cmdRecost recomputes turns.cost_usd for every turn from stored usage and
// the current pricing table — run it after changing config/pricing.json.
// Idempotent: converges to the same values on every run.
func cmdRecost(args []string) error {
	fs := flag.NewFlagSet("recost", flag.ExitOnError)
	dbPath := dbFlag(fs)
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery recost [--db <path>]")
	}

	if port := envPort(); daemonRunning(port) {
		log.Printf("warn: a swarmery daemon appears to be running on port %d — recost writes to the same WAL; concurrent ingest may interleave (busy_timeout handles locking, but consider stopping the daemon first)", port)
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	stats, err := cost.Recost(db, cost.Default())
	if err != nil {
		return err
	}
	fmt.Printf("recost %s\n  turns examined: %d\n  priced: %d\n  unpriced (unknown model → NULL): %d\n  no usage (user turns → NULL): %d\n",
		*dbPath, stats.Total, stats.Priced, stats.Unpriced, stats.NoUsage)
	return nil
}

// cmdActuals is `swarmery actuals backfill`: measure past phase runs the daemon
// ended before it recorded actuals (learning loop phase 12). Only a phase's
// LATEST run is reachable (epic_phases keeps one), and only while its branch
// exists; every other run is skipped and counted, never guessed. Idempotent: a
// run that already has a row is left alone unless --force.
func cmdActuals(args []string) error {
	const usageLine = "usage: swarmery actuals backfill [--db <path>] [--force] [--dry-run] [--verbose]"
	if len(args) == 0 || args[0] != "backfill" {
		return errors.New(usageLine)
	}
	fs := flag.NewFlagSet("actuals backfill", flag.ExitOnError)
	dbPath := dbFlag(fs)
	force := fs.Bool("force", false, "recompute runs that already have a phase_actuals row")
	dryRun := fs.Bool("dry-run", false, "measure and report, store nothing")
	verbose := fs.Bool("verbose", false, "print one line per skipped or failed run")
	fs.Parse(args[1:])
	if fs.NArg() != 0 {
		return errors.New(usageLine)
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	git := worktree.ExecGit{}
	// RunRoot is phaserun's own repository resolution, so the backfill looks for
	// each branch in the repo the run actually committed it to. The runner and the
	// worktree manager are never touched by RunRoot.
	resolver := phaserun.NewService(db, nil, nil)
	opts := actuals.BackfillOptions{RepoRoot: resolver.RunRoot, Force: *force, DryRun: *dryRun}
	if *verbose {
		opts.Log = os.Stdout
	}
	// Each run the backfill records is scored against its forecast as it lands
	// (learning loop phase 13); the rescore below then covers runs whose actuals
	// already existed. Backfilled scores raise no attention and request no
	// verification — they are history.
	surpriseCfg, surpriseWarn := surprise.ConfigFromEnv(settings.Getenv)
	for _, w := range surpriseWarn {
		fmt.Fprintln(os.Stderr, "warn:", w)
	}
	scorer := surprise.NewScorer(db, surpriseCfg)
	rec := actuals.NewRecorder(db, git)
	if !*dryRun {
		rec.OnRecorded = scorer.AfterActuals
	}
	st, err := rec.Backfill(opts)
	if err != nil {
		return err
	}
	verb := "recorded"
	if *dryRun {
		verb = "measurable (dry run, nothing stored)"
	}
	fmt.Printf("actuals backfill %s\n  phase runs scanned: %d\n  %s: %d\n  already recorded: %d\n"+
		"  skipped — still running / never finished: %d\n  skipped — no run branch recorded: %d\n"+
		"  skipped — no start point (pre-0057 run): %d\n  skipped — repository unresolved: %d\n"+
		"  skipped — branch no longer exists: %d\n  failed: %d\n",
		*dbPath, st.Scanned, verb, st.Recorded, st.AlreadyRecorded, st.InFlight, st.NoBranch,
		st.NoStartPoint, st.NoRepo, st.BranchGone, st.Failed)
	if *dryRun {
		return nil
	}
	sst, err := scorer.Backfill()
	if err != nil {
		return err
	}
	fmt.Printf("surprise rescore\n  runs with actuals: %d\n  scored: %d\n"+
		"  not scored — no forecast or nothing measurable: %d\n  failed: %d\n",
		sst.Scanned, sst.Scored, sst.Unscorable, sst.Failed)
	return nil
}

// cmdModelEval aggregates the advisory trajectory judgments into one dated,
// gateable verdict for a SUBJECT model — the model the agents were running on,
// not the judge. See internal/modeleval for why those must stay distinct.
//
// Exits non-zero on a fail verdict so a routine step can branch on it. An
// inconclusive verdict exits 0: "not enough evidence yet" is not a failure, and
// a monthly routine should not go red because a model is new.
func cmdModelEval(args []string) error {
	fs := flag.NewFlagSet("modeleval", flag.ExitOnError)
	dbPath := dbFlag(fs)
	model := fs.String("model", "", "subject model id to evaluate (required)")
	setPath := fs.String("golden-set", "", "path to the golden set manifest "+
		"(default: testdata/goldenset/manifest.json next to the binary source)")
	asJSON := fs.Bool("json", false, "emit the result as JSON")
	benchCand := fs.String("bench-candidate", "", "frozen-bench result file for the candidate "+
		"(evals/bench/run.sh output); requires --bench-baseline")
	benchBase := fs.String("bench-baseline", "", "frozen-bench result file for the incumbent "+
		"configuration; requires --bench-candidate")
	fs.Parse(args)
	const usage = "usage: swarmery modeleval --model <id> [--golden-set <path>] " +
		"[--bench-candidate <path> --bench-baseline <path>] [--json] [--db <path>]"
	if *model == "" || fs.NArg() != 0 {
		return fmt.Errorf("%s", usage)
	}
	// A bench comparison needs both sides; one alone would silently drop the
	// primary signal, so it is a usage error rather than a trajectory-only run.
	if (*benchCand == "") != (*benchBase == "") {
		return fmt.Errorf("--bench-candidate and --bench-baseline go together; %s", usage)
	}

	// The bench is loaded before the database is touched, so a bad result file
	// fails fast and never leaves a trajectory-only verdict persisted.
	var bench *modeleval.BenchVerdict
	if *benchCand != "" {
		cand, err := modeleval.LoadBench(*benchCand)
		if err != nil {
			return err
		}
		base, err := modeleval.LoadBench(*benchBase)
		if err != nil {
			return err
		}
		if err := modeleval.ValidateBenchPair(*model, cand, base); err != nil {
			return fmt.Errorf("%v; %s", err, usage)
		}
		v := modeleval.CompareBench(cand, base)
		bench = &v
	}

	path := *setPath
	if path == "" {
		path = filepath.Join("testdata", "goldenset", "manifest.json")
	}
	gs, err := modeleval.LoadGoldenSet(path)
	if err != nil {
		return err
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	traj, err := modeleval.Evaluate(db, gs, *model)
	if err != nil {
		return err
	}
	res := modeleval.Combine(traj, bench)
	if err := modeleval.Persist(db, res, time.Now()); err != nil {
		return err
	}

	if *asJSON {
		doc := map[string]any{
			"model": res.Model, "goldenSetVersion": res.GoldenSetVersion,
			"verdict": res.Verdict, "score": res.Score,
			"trajectories": res.Trajectories, "agentsCovered": res.AgentsCovered,
			"detail": res.Detail,
		}
		if bench != nil {
			doc["bench"] = bench
		}
		out, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(out))
	} else {
		fmt.Printf("modeleval %s (golden set %s)\n  verdict:      %s\n  score:        %.2f\n  trajectories: %d\n  agents:       %d covered\n",
			res.Model, res.GoldenSetVersion, res.Verdict, res.Score,
			res.Trajectories, res.AgentsCovered)
		if bench != nil {
			fmt.Printf("  bench:        %s (candidate %d passed, baseline %d)\n",
				bench.Verdict, bench.CandPass, bench.BasePass)
		}
		fmt.Printf("  %s\n", res.Detail)
	}

	if res.Verdict == modeleval.VerdictFail {
		return fmt.Errorf("model %s failed — %s", res.Model, modeleval.FailReason(traj, bench))
	}
	return nil
}

// cmdRoutine currently carries one subcommand: `seed`, which installs a routine
// definition shipped in the repo. A routine that lives only in one machine's
// SQLite is a local habit, not part of the system — and catching drift is
// exactly what local habits fail at.
func cmdRoutine(args []string) error {
	if len(args) == 0 || args[0] != "seed" {
		return fmt.Errorf("usage: swarmery routine seed --from <file> [--db <path>]")
	}
	fs := flag.NewFlagSet("routine seed", flag.ExitOnError)
	dbPath := dbFlag(fs)
	from := fs.String("from", "", "path to the routine definition JSON (required)")
	fs.Parse(args[1:])
	if *from == "" || fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery routine seed --from <file> [--db <path>]")
	}

	sf, err := routines.LoadSeedFile(*from)
	if err != nil {
		return err
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	// nil Runner/TaskCreator: seeding writes the definition, it never executes
	// a step. The daemon wires the real ones when it schedules.
	svc := routines.NewService(db, nil, nil, true)
	r, created, err := svc.Seed(sf, sql.NullInt64{})
	if err != nil {
		return err
	}
	verb := "updated"
	if created {
		verb = "created"
	}
	fmt.Printf("routine %s %s (id %s, cron %q, %d steps)\n", sf.Name, verb, r.ID, r.CronExpr, len(sf.Steps))
	return nil
}

// cmdEconomics prints the five token-economy metrics the agent-system audit is
// measured on: cost per completed task, cache efficiency, delegation cost,
// wasted work, and model mix. Read-only — internal/economics issues no
// INSERT/UPDATE/DELETE, so this is safe to run against a live daemon's
// database. --json emits the same report machine-readably, which is how a
// baseline is captured for later comparison.
func cmdEconomics(args []string) error {
	fs := flag.NewFlagSet("economics", flag.ExitOnError)
	dbPath := dbFlag(fs)
	since := fs.String("since", "", "lower bound, YYYY-MM-DD inclusive")
	until := fs.String("until", "", "upper bound, YYYY-MM-DD inclusive")
	project := fs.Int64("project", 0, "project id filter (0 = all)")
	asJSON := fs.Bool("json", false, "emit the report as JSON instead of text")
	currentModel := fs.Bool("current-model", false,
		"print only the model id the fleet ran the most assistant turns on in the last 30 days")
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery economics [--db <path>] [--since <d>] [--until <d>] [--project <id>] [--json] [--current-model]")
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	// --current-model short-circuits the whole report: its one consumer is
	// config/routines/model-upgrade.json, which needs a bare id to interpolate
	// and nothing else. It answers on stdout or FAILS — never silently, which is
	// the behaviour that let a routine call a nonexistent flag for months.
	if *currentModel {
		model, turns, ok, err := economics.CurrentModel(db)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("economics: no assistant turns in the last %d days — nothing to call the current model",
				economics.CurrentModelWindowDays)
		}
		if *asJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{
				"model": model, "turns": turns, "windowDays": economics.CurrentModelWindowDays,
			})
		}
		fmt.Fprintln(os.Stdout, model)
		return nil
	}

	rep, err := economics.Compute(db, economics.Options{
		Since: *since, Until: *until, ProjectID: *project,
	})
	if err != nil {
		return err
	}
	return economics.Render(os.Stdout, rep, *asJSON)
}

// cmdPhaseReport prints the phase-run baseline (internal/phasereport) over a
// window. Read-only and NOT migrating: it opens the store with OpenNoMigrate, so
// running it against the daemon's live database can never move the schema
// behind the daemon's back — phasereport reads every table through a
// sqlite_master check and reports an absent one as zero rows.
func cmdPhaseReport(args []string) error {
	fs := flag.NewFlagSet("phase-report", flag.ExitOnError)
	dbPath := dbFlag(fs)
	now := time.Now().UTC()
	from := fs.String("from", now.AddDate(0, 0, -29).Format(phasereport.DateLayout),
		"lower edge, YYYY-MM-DD inclusive (or an RFC3339 instant)")
	to := fs.String("to", now.Format(phasereport.DateLayout),
		"upper edge, YYYY-MM-DD inclusive (or an RFC3339 instant)")
	asJSON := fs.Bool("json", false, "emit the report as JSON instead of text")
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery phase-report [--db <path>] [--from <d>] [--to <d>] [--json]")
	}
	lo, hi, err := phasereport.ParseWindow(*from, *to)
	if err != nil {
		return err
	}
	db, err := store.OpenNoMigrate(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	rep, err := phasereport.Build(db, lo, hi)
	if err != nil {
		return err
	}
	return phasereport.Render(os.Stdout, rep, *asJSON)
}

// cmdCalibration prints forecast calibration and mean surprise per group
// (internal/calibration). Read-only; the monthly model-upgrade routine runs it
// by model/effort as one more comparison column.
func cmdCalibration(args []string) error {
	fs := flag.NewFlagSet("calibration", flag.ExitOnError)
	dbPath := dbFlag(fs)
	by := fs.String("by", "model,effort", "comma-separated dimensions: agent, model, effort, project")
	asJSON := fs.Bool("json", false, "emit the report as JSON instead of text")
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery calibration [--db <path>] [--by <dims>] [--json]")
	}
	dims, err := calibration.ParseDims(*by)
	if err != nil {
		return err
	}
	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	rep, err := calibration.Compute(db, dims, calibration.MinSamples)
	if err != nil {
		return err
	}
	return calibration.Render(os.Stdout, rep, *asJSON)
}

// cmdStale lists tasks that CLAIM to be running but show no sign of it, with the
// evidence each verdict rests on. Read-only.
//
// This is the surface that covers workspace tasks: the board API lists only
// source='queue' rows, and every stuck task in a real database sits on the
// workspace side — which is precisely why the class stayed invisible until an audit
// went looking for it with ad-hoc SQL.
//
// It deliberately does not offer a --fix flag. A workspace task's status is a
// projection of its workspace artifacts (internal/wsingest rewrites it on every
// scan), so "fixing" it here would be reverted minutes later while looking like it
// worked. Closing such a task out happens in the workspace, by a human.
func cmdStale(args []string) error {
	fs := flag.NewFlagSet("stale", flag.ExitOnError)
	dbPath := dbFlag(fs)
	project := fs.Int64("project", 0, "project id filter (0 = all)")
	all := fs.Bool("all", false, "include live and unknown verdicts, not just stale ones")
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery stale [--db <path>] [--project <id>] [--all]")
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	rows, err := staleness.Load(db, *project)
	if err != nil {
		return err
	}

	shown := 0
	for _, r := range rows {
		if !*all && r.Verdict.Kind != staleness.KindStale && r.Verdict.Kind != staleness.KindDeadProc {
			continue
		}
		if shown == 0 {
			fmt.Printf("%-6s %-12s %-10s %-10s %s\n", "ID", "VERDICT", "SOURCE", "EVIDENCE", "TITLE")
		}
		shown++
		fmt.Printf("%-6d %-12s %-10s %-10s %s\n",
			r.TaskID, r.Verdict.Kind, r.Input.Source, r.Verdict.Confidence, r.Title)
		fmt.Printf("       └─ %s\n", r.Verdict.Reason)
	}
	if shown == 0 {
		fmt.Println("no stale tasks")
		return nil
	}
	fmt.Printf("\n%d task(s) shown of %d scanned.\n", shown, len(rows))
	// The count is the actionable part: a heuristic-evidence verdict is a prompt to
	// look, not a conclusion, and saying so here keeps the number from being quoted
	// as a fact it cannot support.
	fmt.Println("Verdicts marked `heuristic` rest on inferred task↔session links — read them as a prompt to check, not as proof.")
	return nil
}

// cmdBackup writes a consistent snapshot of the database to a standalone file
// via SQLite VACUUM INTO. Safe to run while the daemon is serving (brief read
// lock, no downtime). Restore is a stop-copy-start: stop the daemon, copy the
// snapshot back over the live --db path, restart (see tools/swarmery/README.md).
func cmdBackup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	dbPath := dbFlag(fs)
	out := fs.String("out", "",
		"snapshot output path (default: <db-dir>/backups/swarmery-<timestamp>.db)")
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery backup [--db <path>] [--out <path>]")
	}

	dest := *out
	if dest == "" {
		dest = filepath.Join(filepath.Dir(*dbPath), "backups",
			fmt.Sprintf("swarmery-%s.db", time.Now().Format("20060102-150405")))
	}

	size, err := store.Backup(*dbPath, dest)
	if err != nil {
		return err
	}
	fmt.Printf("backup %s -> %s (%d bytes)\n", *dbPath, dest, size)
	return nil
}

// cmdPrune implements retention — see internal/prune. --older-than is
// REQUIRED (a destructive default would be a foot-gun); --dry-run prints the
// per-table candidate counts and writes nothing.
//
// Both modes are BOUNDED at internal/prune.MaxSessionsPerPass sessions per
// pass, so neither the printed counts nor the deleted rows are ever the whole
// backlog. The capped notice below says so, and points at how to size a backlog
// honestly, because "--dry-run says 300, so the backlog is 300" is the natural
// and wrong reading.
// cmdMemory routes the `swarmery memory <verb>` family (agent-memory phase 3,
// memory-engineering phase 1). The sub-verb shape is deliberate, so the memory
// maintenance verbs do not each need a top-level command: `consolidate`
// shrinks the index, `lint` (memory_lint_cli.go) checks its facts against git.
func cmdMemory(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s\n       %s", memoryConsolidateUsage, strings.TrimPrefix(memoryLintUsage, "usage: "))
	}
	switch args[0] {
	case "consolidate":
		return cmdMemoryConsolidate(args[1:])
	case "lint":
		return cmdMemoryLint(args[1:])
	default:
		return fmt.Errorf("unknown memory subcommand %q (want: consolidate, lint)", args[0])
	}
}

// cmdMemoryConsolidate plans, and optionally performs, the consolidation of one
// project's auto-memory index.
//
// It resolves the index straight off the filesystem and NEVER opens the
// database: the operator can run this while the daemon is serving, and a
// read-only dry run must not be able to migrate a schema as a side effect (the
// trap `swarmery backup` fell into).
//
// PLANNING IS THE DEFAULT. Moving a memory file needs an explicit --yes; a bare
// invocation prints the plan and writes nothing, exactly like the API, whose
// dry_run parameter is defaulted-on for the same stated reason: a missing or
// malformed argument must never be the difference between planning and moving
// the operator's memory files. This command is reachable from the /land ritual,
// i.e. an agent can run it, so the guard belongs in the code and not only in a
// prose warning. --dry-run is the explicit spelling of that same default, and is
// refused together with --yes rather than silently letting one of them win.
//
// --all (memory-engineering phase 4, the weekly review routine) is the ONE path
// that opens the database, and it is DRY-RUN ONLY: it prints a plan block per
// non-archived project and refuses --yes outright. Moving files across every
// project in one unattended command is exactly what a scheduled routine must
// never be able to do by a flag slip. The project list and the read-only store
// open are the same ones `memory lint --all` uses.
func cmdMemoryConsolidate(args []string) error {
	fs := flag.NewFlagSet("memory consolidate", flag.ExitOnError)
	project := fs.String("project", "",
		"path of the project whose auto-memory index to consolidate")
	all := fs.Bool("all", false,
		"plan (dry-run ONLY) for every non-archived project in the database; refuses --yes")
	dryRun := fs.Bool("dry-run", false,
		"print the plan and write nothing - already the default when --yes is absent")
	apply := fs.Bool("yes", false,
		"actually move the planned files (REQUIRED to write; without it this command only plans)")
	claudeDir := fs.String("claude-dir", memconsolidate.DefaultClaudeDir(),
		"Claude Code config dir holding projects/<slug>/memory")
	dbPath := dbFlag(fs)
	fs.Parse(args)
	if fs.NArg() != 0 || (*project == "") == !*all {
		if *project != "" && *all {
			return fmt.Errorf("swarmery memory consolidate: --all and --project are mutually exclusive\n%s", memoryConsolidateUsage)
		}
		return fmt.Errorf("%s", memoryConsolidateUsage)
	}

	if *dryRun && *apply {
		return fmt.Errorf("swarmery memory consolidate: --dry-run and --yes are mutually exclusive")
	}

	if *all {
		if *apply {
			return fmt.Errorf("swarmery memory consolidate: --all is dry-run only and refuses --yes — apply one project at a time with --project <path> --yes")
		}
		return consolidateAllDryRun(*dbPath, *claudeDir)
	}

	dir := memconsolidate.AutoMemoryDirIn(*claudeDir, *project)
	plan, err := memconsolidate.BuildPlan(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no auto-memory index at %s — nothing to consolidate", memconsolidate.IndexPath(dir))
		}
		return err
	}

	mode := "dry-run"
	if *apply {
		mode = "apply"
	}
	fmt.Printf("memory consolidate (%s)\n", mode)
	fmt.Print(memconsolidate.FormatPlan(plan))
	if !*apply {
		if len(plan.Move) > 0 {
			fmt.Printf("\n  nothing was written — re-run with --yes to move these %d\n", len(plan.Move))
		}
		return nil
	}
	if len(plan.Move) == 0 {
		return nil
	}

	res, err := memconsolidate.Apply(dir, plan, memconsolidate.ApplyOptions{
		Now:    time.Now(),
		Backup: api.BackupMemoryFiles,
	})
	if err != nil {
		// Apply has no rollback by design, so the backup id and the list of files
		// already moved ARE the recovery handle for a half-applied state. Returning
		// the error alone throws both away and leaves the operator with a failure,
		// no snapshot name, and no idea which files already left the memory dir.
		if res.BackupID != "" || len(res.Moved) > 0 {
			fmt.Fprintf(os.Stderr,
				"\n  PARTIAL APPLY — recover from this, do not re-run blind:\n"+
					"    moved %d — %s: %s\n    backup: %s\n    index:  %s\n",
				len(res.Moved), res.ClosedDir, strings.Join(res.Moved, ", "),
				backupIDOrNone(res.BackupID), res.IndexPath)
		}
		return err
	}
	fmt.Printf("\n  moved %d → %s\n  backup: %s\n  index:  %s\n",
		len(res.Moved), res.ClosedDir, res.BackupID, res.IndexPath)
	return nil
}

const memoryConsolidateUsage = "usage: swarmery memory consolidate (--project <path> [--yes] [--dry-run] | --all [--db <path>]) [--claude-dir <dir>]"

// consolidateAllDryRun prints one dry-run plan block per non-archived project,
// in the order and from the same read-only store open as `memory lint --all`
// (store.OpenNoMigrate + query_only — the verb issues SELECTs alone and can
// never migrate a schema while the daemon serves). A project with no
// auto-memory index is reported, not failed: it is the healthy state for most
// projects, and one such project must not hide the plans of the others.
func consolidateAllDryRun(dbPath, claudeDir string) error {
	db, err := store.OpenNoMigrate(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec(`PRAGMA query_only = ON`); err != nil {
		return fmt.Errorf("memory consolidate: set query_only: %w", err)
	}
	projects, err := nonArchivedProjects(db)
	if err != nil {
		return err
	}
	for i, p := range projects {
		if i > 0 {
			fmt.Println()
		}
		dir := memconsolidate.AutoMemoryDirIn(claudeDir, p.Path)
		plan, err := memconsolidate.BuildPlan(dir)
		if err != nil {
			if os.IsNotExist(err) {
				fmt.Printf("memory consolidate %s  (no auto-memory at %s)\n", p.Path, dir)
				continue
			}
			return fmt.Errorf("memory consolidate %s: %w", p.Slug, err)
		}
		fmt.Printf("memory consolidate %s (dry-run)\n", p.Path)
		fmt.Print(memconsolidate.FormatPlan(plan))
		if len(plan.Move) > 0 {
			fmt.Printf("\n  nothing was written — re-run with --project %s --yes to move these %d\n", p.Path, len(plan.Move))
		}
	}
	return nil
}

// backupIDOrNone renders a backup id for the partial-apply notice. An empty id
// means the failure landed before the snapshot was taken, which is the one case
// where there is genuinely nothing to restore - say so rather than printing a
// blank where an id belongs.
func backupIDOrNone(id string) string {
	if id == "" {
		return "none taken (the apply failed before the snapshot)"
	}
	return id
}

func cmdPrune(args []string) error {
	fs := flag.NewFlagSet("prune", flag.ExitOnError)
	dbPath := dbFlag(fs)
	olderThan := fs.String("older-than", "",
		"retention window, e.g. 90d — prune sessions that ENDED more than this long ago (required)")
	dryRun := fs.Bool("dry-run", false,
		"count what ONE bounded pass would prune per table; write nothing. "+
			"A pass is capped at "+strconv.Itoa(prune.MaxSessionsPerPass)+" sessions, so these "+
			"counts are a slice of the backlog, not its size "+
			"(the daemon also prunes daily; see SWARMERY_RETENTION_DAYS)")
	fs.Parse(args)
	if fs.NArg() != 0 || *olderThan == "" {
		return fmt.Errorf("usage: swarmery prune [--db <path>] --older-than <Nd> [--dry-run]")
	}
	days, err := parseRetentionDays(*olderThan)
	if err != nil {
		return err
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02T15:04:05.000Z")

	if port := envPort(); daemonRunning(port) {
		log.Printf("warn: a swarmery daemon appears to be running on port %d — prune deletes rows and VACUUMs the same WAL; prefer stopping the daemon first", port)
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	st, err := prune.Run(db, cutoff, *dryRun)
	if err != nil {
		return err
	}
	mode := "pruned"
	if st.DryRun {
		mode = "would prune (dry-run)"
	}
	fmt.Printf("prune %s (cutoff %s)\n  %s:\n  sessions marked: %d\n  turns: %d\n  events: %d\n  file_changes: %d\n  daily_rollups rows written: %d\n",
		*dbPath, st.Cutoff, mode, st.Sessions, st.Turns, st.Events, st.FileChanges, st.RollupRows)
	// One pass is bounded (internal/prune.MaxSessionsPerPass) so it can never
	// hold the single connection for minutes; say so instead of leaving the
	// operator to wonder why old sessions are still there. Capped means real
	// candidates remain BEYOND this slice (internal/prune.candidateProbe), so
	// "run again" always has work to do.
	//
	// The VACUUM cost is spelled out because it is not intuitive: the CLI
	// VACUUMs after EVERY pass, and VACUUM rewrites the whole database file.
	// Draining a large backlog therefore pays one full-file rewrite per run,
	// not one in total — an operator planning the drain needs that number.
	if st.Capped {
		fmt.Printf("  capped at %d sessions this pass — more remain; run again to continue the backlog\n",
			prune.MaxSessionsPerPass)
		if !st.DryRun {
			fmt.Println("  note: each pass ends with its own VACUUM (a full rewrite of the database file), so a multi-pass drain pays that rewrite once per run")
		}
	}
	// Under --dry-run the printed counts are the bounded slice, never the whole
	// backlog, and that is precisely how a backlog gets mis-sized ("sessions
	// marked: 300" read as "the backlog is 300"). Point at the honest way to
	// measure it — see the Retention section of tools/swarmery/README.md.
	//
	// A plain sqlite3 SELECT, deliberately: it changes no data and runs no
	// migrations. NOT `swarmery backup` (it opens the source through store.Open,
	// which applies pending MIGRATIONS as a side effect of the snapshot), and
	// NOT a mode=ro URI — SQLite cannot create the -shm a WAL database needs on
	// a read-only connection, so that fails outright on a cleanly-closed store.
	if st.DryRun && st.Capped {
		fmt.Printf("  the counts above are ONE bounded pass (%d sessions), not the whole backlog — "+
			"size it with: sqlite3 %s \"SELECT COUNT(*) FROM sessions WHERE pruned = 0 AND ended_at IS NOT NULL AND ended_at < '%s';\"\n",
			prune.MaxSessionsPerPass, *dbPath, st.Cutoff)
	}
	// Deleted, but excluded from the rollups: they carry no parseable day.
	if st.UndatableTurns > 0 || st.UndatableEvents > 0 || st.UndatableSessions > 0 {
		fmt.Printf("  undatable (deleted, not rolled up): turns %d, events %d, sessions %d\n",
			st.UndatableTurns, st.UndatableEvents, st.UndatableSessions)
	}
	// A post-commit VACUUM failure (e.g. SQLITE_BUSY from a live daemon) is
	// only about disk space — the prune itself committed. Warn, exit 0.
	if st.VacuumErr != nil {
		log.Printf("warn: vacuum failed (space not reclaimed, data pruned OK): %v", st.VacuumErr)
	}
	return nil
}

// parseRetentionDays parses "90d" → 90. Days are the only supported unit:
// retention is a calendar policy, not duration arithmetic.
func parseRetentionDays(s string) (int, error) {
	v, ok := strings.CutSuffix(s, "d")
	if !ok {
		return 0, fmt.Errorf("--older-than wants <N>d (e.g. 90d), got %q", s)
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("--older-than wants a positive day count, got %q", s)
	}
	return n, nil
}

// daemonRunning probes the local API port to detect a live daemon.
func daemonRunning(port int) bool {
	client := http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://localhost:%d/api/projects", port))
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}

func cmdBackfill(args []string) error {
	fs := flag.NewFlagSet("backfill", flag.ExitOnError)
	dbPath := dbFlag(fs)
	rebuildText := fs.Bool("rebuild-text", false,
		"re-read all transcripts from byte 0 to fill turns.text for pre-0005 rows (idempotent; dedup absorbs the replay)")
	cfg := pipelineFlagsWithRoots(fs, cliDefaultProjectsRoots())
	fs.Parse(args)
	fmt.Printf("backfill: roots = %s\n", strings.Join(cfg.ProjectsRoots, ", "))

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	// Backfill runs HealProjectAttribution too — feed it the onboard roots
	// before the pipeline touches the DB, or a manual backfill could re-merge
	// projects into an onboard-root row (the exact bug SetOnboardRoots fixes).
	ingest.SetOnboardRoots(onboardRoots())
	// New turns get their cold_restart mark at the account's real TTL.
	ingest.SetCacheCold(cacheColdConfig())

	// Same tolerate-some / refuse-all rule the daemon applies (ingest.Run): a
	// roots list is shared across machines and may name a config dir this one
	// does not have.
	present, missing := ingest.ExistingRoots(cfg.ProjectsRoots)
	for _, r := range missing {
		log.Printf("warn: projects root %s does not exist — skipped", r)
	}
	if len(present) == 0 {
		return fmt.Errorf("projects root: %w (configured: %s)",
			ingest.ErrNoProjectsRoots, strings.Join(cfg.ProjectsRoots, ", "))
	}
	if *rebuildText {
		stats := ingest.RebuildText(context.Background(), db, present)
		fmt.Printf("rebuild-text %s\n  transcripts re-read: %d\n  errors: %d\n",
			strings.Join(present, ", "), stats.Files, stats.Errors)
		return nil
	}
	ingest.NewPipeline(db, *cfg, nil).Backfill(context.Background())
	return nil
}

// wsingestFlags registers the phase-3.5 workspace-scanner flags.
func wsingestFlags(fs *flag.FlagSet) *wsingest.Config {
	cfg := &wsingest.Config{}
	fs.StringVar(&cfg.WorkspaceRoot, "workspace-root", wsingest.Root(),
		"the old agent-work.sh workspace repo to index, if any — a missing one is empty; each project's "+
			"specs/ and .swarmery/ are indexed either way (env: AGENT_WORKSPACE_ROOT, SWARMERY_WORKSPACE_ROOT)")
	return cfg
}

// cmdWscan runs one workspace scan pass — the CLI twin of the periodic
// scanner inside serve (phase 3.5: workspaces). READ-ONLY on the workspace.
func cmdWscan(args []string) error {
	fs := flag.NewFlagSet("wscan", flag.ExitOnError)
	dbPath := dbFlag(fs)
	wsCfg := wsingestFlags(fs)
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery wscan [--db <path>] [--workspace-root <dir>]")
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	stats, err := wsingest.New(db, *wsCfg).Scan()
	if err != nil {
		return err
	}
	fmt.Printf("wscan %s\n  %s\n", wsCfg.WorkspaceRoot, stats)
	return nil
}

// cmdEvalsImport imports one promptfoo results.json as an eval run for a
// registry agent — see internal/evals. Unknown agents are a hard error;
// re-importing the same run is a friendly skip.
func cmdEvalsImport(args []string) error {
	fs := flag.NewFlagSet("evals-import", flag.ExitOnError)
	dbPath := dbFlag(fs)
	agent := fs.String("agent", "", "registry agent name the results belong to (required)")
	fs.Parse(args)
	if fs.NArg() != 1 || *agent == "" {
		return fmt.Errorf("usage: swarmery evals-import [--db <path>] --agent <name> <results.json>")
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	res, err := evals.Import(db, *agent, fs.Arg(0))
	if err != nil {
		return err
	}
	if res.Skipped {
		fmt.Printf("skipped: run already imported (agent %s, suite %q, started %s — run #%d)\n",
			res.Agent, res.Suite, res.StartedAt, res.RunID)
		return nil
	}
	fmt.Printf("evals-import %s\n  agent: %s\n  suite: %s\n  run: #%d (started %s)\n  cases: %d (passed %d, failed %d)\n",
		fs.Arg(0), res.Agent, res.Suite, res.RunID, res.StartedAt, res.Cases, res.Passed, res.Failed)
	return nil
}

// sysscanFlags registers the phase-4 system-config scanner flags.
func sysscanFlags(fs *flag.FlagSet) *sysscan.Config {
	cfg := &sysscan.Config{}
	fs.StringVar(&cfg.ClaudeDir, "claude-dir", sysscan.DefaultClaudeDir(),
		"Claude Code config dir to scan (agents/skills/commands/settings + plugin cache)")
	fs.StringVar(&cfg.OverlaysDir, "overlays-dir", "",
		"overlays/ dir listed in the scan report (optional)")
	return cfg
}

// cmdSysscan runs one system-config scan pass — the CLI twin of the periodic
// scanner inside serve (phase 4: system registry). READ-ONLY on ~/.claude
// and every project's .claude/.
func cmdSysscan(args []string) error {
	fs := flag.NewFlagSet("sysscan", flag.ExitOnError)
	dbPath := dbFlag(fs)
	sysCfg := sysscanFlags(fs)
	fs.Parse(args)
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery sysscan [--db <path>] [--claude-dir <dir>] [--overlays-dir <dir>]")
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	scanner := sysscan.New(db, *sysCfg, nil)
	stats, err := scanner.Scan()
	if err != nil {
		return err
	}
	fmt.Printf("sysscan %s\n  %s\n", sysCfg.ClaudeDir, stats)
	for _, p := range stats.Overlays {
		fmt.Printf("  overlay: %s\n", p)
	}

	// The mods pass, as the daemon's Run loop does after every registry pass:
	// hash-skipped, so `claude plugin validate` runs only for a changed mod.
	mods, err := scanner.ScanMods(context.Background(), false)
	if err != nil {
		return err
	}
	fmt.Printf("  mods: %s\n", mods)

	// Step-04 post-pass: re-evaluate the config lint rules against the
	// registry this scan just converged (writes config_lint_findings only).
	lint, err := sysscan.Lint(db, *sysCfg)
	if err != nil {
		return err
	}
	fmt.Printf("  lint: %s\n", lint)
	return nil
}

// defaultWorkspaceRoot resolves SWARMERY_WORKSPACE_ROOT (the same env
// scripts/init.sh reads), falling back to the self-hosted default so the CLI
// and the script stay behaviourally identical.
func defaultWorkspaceRoot() string {
	if v := settings.Getenv("SWARMERY_WORKSPACE_ROOT"); v != "" {
		return v
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "swarmery-workspace")
	}
	return "swarmery-workspace"
}

// onboardRoots parses SWARMERY_ONBOARD_ROOTS (comma-separated parent dirs) into
// the allow-list that fences POST /api/projects/onboard. Empty/unset ⇒ the
// endpoint is disabled — writing .claude/ into an arbitrary path is opt-in.
func onboardRoots() []string {
	v := settings.Getenv("SWARMERY_ONBOARD_ROOTS")
	if strings.TrimSpace(v) == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// trustedOrigins parses SWARMERY_TRUSTED_ORIGINS (comma-separated browser
// origins, scheme://host[:port]) into the opt-in allow-list for the D4
// origin and Host fences. Empty/unset ⇒ only the daemon's own origin passes:
// the loopback names on the port it serves, derived per request from the
// listener (internal/api/origin.go).
func trustedOrigins() []string {
	v := settings.Getenv("SWARMERY_TRUSTED_ORIGINS")
	if strings.TrimSpace(v) == "" {
		return nil
	}
	var out []string
	for _, o := range strings.Split(v, ",") {
		if o = strings.TrimSpace(o); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// cmdOnboard bootstraps a new consumer project via the shared onboard package —
// the CLI twin of the control-plane onboarding endpoint and the delegation
// target of scripts/init.sh when this binary is on PATH.
func cmdOnboard(args []string) error {
	fs := flag.NewFlagSet("onboard", flag.ExitOnError)
	dir := fs.String("dir", "", "project root to bootstrap (default: current directory)")
	wsRoot := fs.String("workspace-root", defaultWorkspaceRoot(),
		"shared workspace repo root (env: SWARMERY_WORKSPACE_ROOT)")
	statuslineSrc := fs.String("statusline-src", "",
		"plugins/core/statusline dir to deploy the statusline from (opt-in: also wires statusLine in settings.json; off by default)")

	// The natural invocation is `onboard <slug> [packs...] [flags...]`, but the
	// flag package stops at the first positional. Split leading positionals
	// (never dash-prefixed) from the flag tail so both orderings work.
	positional, flagArgs := splitPositional(args)
	fs.Parse(flagArgs)
	if len(positional) < 1 {
		return fmt.Errorf("usage: swarmery onboard <slug> [pack ...] [--dir <path>] [--workspace-root <path>] [--statusline-src <path>]\n  packs: %v", onboard.KnownPacks)
	}

	projectDir := *dir
	if projectDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve working directory: %w", err)
		}
		projectDir = cwd
	}
	abs, err := filepath.Abs(projectDir)
	if err != nil {
		return fmt.Errorf("resolve project dir: %w", err)
	}

	res, err := onboard.Run(onboard.Config{
		Slug:          positional[0],
		ProjectDir:    abs,
		Packs:         positional[1:],
		WorkspaceRoot: *wsRoot,
		StatuslineSrc: *statuslineSrc,
	})
	if err != nil {
		return err
	}
	for _, s := range res.Steps {
		fmt.Println(s)
	}
	fmt.Printf("\nNext: open a FRESH Claude Code session in %s\n", abs)
	fmt.Println("      → accept the 'swarmery' marketplace trust prompt → plugins install.")
	fmt.Println("      Fill in .claude/project.json TODOs so agents know your repos/stack.")
	return nil
}

// cmdOffboard removes the swarmery-owned entries from a project's
// .claude/settings.json — the CLI twin of POST /api/projects/{id}/detach and
// the inverse of `swarmery onboard`. It delegates to onboard.Detach so both
// surfaces prune identically. --dry-run prints the plan without writing.
func cmdOffboard(args []string) error {
	fs := flag.NewFlagSet("offboard", flag.ExitOnError)
	dir := fs.String("dir", "", "project root to detach (default: current directory)")
	dryRun := fs.Bool("dry-run", false, "print what would be removed without writing")

	positional, flagArgs := splitPositional(args)
	fs.Parse(flagArgs)

	projectDir := *dir
	if projectDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve working directory: %w", err)
		}
		projectDir = cwd
	}
	abs, err := filepath.Abs(projectDir)
	if err != nil {
		return fmt.Errorf("resolve project dir: %w", err)
	}

	// An optional leading slug guards env.AGENT_PROJECT pruning (removed only
	// when it matches); omitting it removes the var regardless.
	slug := ""
	if len(positional) > 0 {
		slug = positional[0]
	}

	res, err := onboard.Detach(onboard.DetachConfig{
		ProjectDir:    abs,
		Slug:          slug,
		WorkspaceRoot: defaultWorkspaceRoot(),
		DryRun:        *dryRun,
	})
	if err != nil {
		return err
	}
	for _, s := range res.Steps {
		fmt.Println(s)
	}
	return nil
}

// cmdAttach re-enables swarmery for a detached project — the CLI twin of
// POST /api/projects/{id}/attach and the inverse of `swarmery offboard`. It
// delegates to onboard.Attach (merge-only settings surgery, project.json
// restore from .bak, statusline redeploy) and then reinstalls the approvals
// hooks. --dry-run prints the plan without writing.
func cmdAttach(args []string) error {
	fs := flag.NewFlagSet("attach", flag.ExitOnError)
	dir := fs.String("dir", "", "project root to attach (default: current directory)")
	wsRoot := fs.String("workspace-root", defaultWorkspaceRoot(),
		"shared workspace repo root (env: SWARMERY_WORKSPACE_ROOT)")
	statuslineSrc := fs.String("statusline-src", settings.Getenv("SWARMERY_STATUSLINE_SRC"),
		"plugins/core/statusline dir to copy statusline scripts from (env: SWARMERY_STATUSLINE_SRC)")
	dryRun := fs.Bool("dry-run", false, "print what would be restored without writing")
	fs.Parse(args)

	projectDir := *dir
	if projectDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve working directory: %w", err)
		}
		projectDir = cwd
	}
	abs, err := filepath.Abs(projectDir)
	if err != nil {
		return fmt.Errorf("resolve project dir: %w", err)
	}

	res, err := onboard.Attach(onboard.AttachConfig{
		ProjectDir:    abs,
		WorkspaceRoot: *wsRoot,
		StatuslineSrc: *statuslineSrc,
		DryRun:        *dryRun,
	})
	if err != nil {
		return err
	}
	for _, s := range res.Steps {
		fmt.Println(s)
	}
	if *dryRun {
		return nil
	}

	// Hooks live in settings.local.json, outside onboard's remit — reinstall
	// them here like `swarmery hooks install` would.
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home dir: %w", err)
	}
	if err := (&hookcfg.System{Home: home, Out: os.Stdout}).Install(abs, 0); err != nil {
		return fmt.Errorf("hooks install: %w", err)
	}
	if res.Attached {
		fmt.Printf("\nNext: open a FRESH Claude Code session in %s\n", abs)
		fmt.Println("      → accept the 'swarmery' marketplace trust prompt → plugins install.")
	}
	return nil
}

// splitPositional partitions args into the leading run of positional tokens and
// the remaining flag tail (everything from the first dash-prefixed token on).
func splitPositional(args []string) (positional, flags []string) {
	for i, a := range args {
		if strings.HasPrefix(a, "-") {
			return args[:i], args[i:]
		}
	}
	return args, nil
}

// attachLink wires the swarmery link into the API at daemon start: the token
// at ~/.swarmery/link-token (minted when missing) behind a reloading Holder,
// and the daemon's exclude list. Any failure is a warning and leaves the
// /api/link/* routes answering 503.
func attachLink(exclude ingest.ExcludeList) {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Printf("warning: swarmery link disabled: resolve home dir: %v", err)
		return
	}
	tok, err := link.EnsureToken(home)
	if err != nil {
		log.Printf("warning: swarmery link disabled: %v", err)
		return
	}
	path := link.TokenPath(home)
	api.AttachLink(link.NewHolder(path, tok), exclude)
	log.Printf("swarmery link token at %s (non-browser clients sign their requests with it: /api/link/*, /api/hooks/*, and every write without an Origin; the dashboard unlocks with `swarmery open`)", path)
}

// checkBindAuth refuses a --bind beyond loopback while no link token exists.
// Bound wider, the daemon is reachable by anyone on that network, and an
// Origin-less write is accepted only with link auth (internal/api origin.go):
// without a token on disk nothing could authenticate. serve does not mint one
// for this case — exposing the daemon is a decision the operator makes by
// running `swarmery link token` first. Loopback (127.0.0.0/8, ::1, localhost)
// needs nothing: attachLink mints the token on start as before.
func checkBindAuth(bind string) error {
	if isLoopbackBind(bind) {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("--bind %q reaches beyond this machine and needs a link token, but the home dir does not resolve: %w", bind, err)
	}
	path := link.TokenPath(home)
	if linksig.ReadKeyFile(path) != "" {
		return nil
	}
	return fmt.Errorf("--bind %q makes the daemon reachable beyond this machine, and no link token exists at %s: "+
		"non-browser clients would have no credential to authenticate with. Run `swarmery link token` once to mint it, then start serve again",
		bind, path)
}

// isLoopbackBind reports whether a --bind value listens on loopback only. An
// empty value or 0.0.0.0/:: is every interface; a host name other than
// localhost is not trusted to resolve to loopback.
func isLoopbackBind(bind string) bool {
	h := strings.Trim(strings.TrimSpace(bind), "[]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// cmdLink is `swarmery link token [--rotate | --print-path]`. It touches only
// the token file under the user's home: no database, no daemon, no network.
//
//	(no flag)     print the token, minting it on first use — the one place the
//	              value is meant to be shown (stdout only)
//	--print-path  print the file path, creating nothing
//	--rotate      mint a new token in place and print "rotated: <path>"; a
//	              running daemon picks the new value up through its Holder the
//	              first time a client presents it
func cmdLink(args []string, out io.Writer) error {
	const use = "usage: swarmery link token [--rotate | --print-path]"
	if len(args) == 0 || args[0] != "token" {
		return usageError{use}
	}
	fs := flag.NewFlagSet("link token", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	rotate := fs.Bool("rotate", false, "mint a new token, replacing the current one")
	printPath := fs.Bool("print-path", false, "print the token file path instead of the token")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError{use}
	}
	if fs.NArg() > 0 || (*rotate && *printPath) {
		return usageError{use}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home dir: %w", err)
	}
	path := link.TokenPath(home)
	switch {
	case *printPath:
		_, err = fmt.Fprintln(out, path)
	case *rotate:
		if _, err = link.Rotate(home); err == nil {
			_, err = fmt.Fprintf(out, "rotated: %s\n", path)
		}
	default:
		var tok string
		if tok, err = link.EnsureToken(home); err == nil {
			_, err = fmt.Fprintln(out, tok)
		}
	}
	return err
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	dbPath := dbFlag(fs)
	port := fs.Int("port", envPort(), "HTTP port (env: SWARMERY_PORT)")
	// D4 hardening: loopback by default; --bind is the conscious override.
	bind := fs.String("bind", "127.0.0.1", "listen address (default loopback; set explicitly to expose beyond this machine — "+
		"the daemon is then reached by that address literal, or by a name opted in with SWARMERY_TRUSTED_ORIGINS)")
	noIngest := fs.Bool("no-ingest", false, "serve the API only, without the live ingest pipeline")
	approvalTimeout := fs.Duration("approval-timeout", envApprovalTimeout(),
		"how long a permission request stays answerable from the dashboard before fail-open to the terminal prompt (env: SWARMERY_APPROVAL_TIMEOUT)")
	answerDelivery := fs.String("answer-delivery", approvals.DeliveryUpdatedInput,
		"AskUserQuestion dashboard-answer wire form: updated-input (hook updatedInput injection, spike-verified default) or deny-message (fallback: deny carrying the answers as the message)")
	prodDeployPatterns := fs.String("prod-deploy-patterns", settings.Getenv("SWARMERY_PROD_DEPLOY_PATTERNS"),
		"comma-separated approval-rule globs (e.g. 'Bash(acme-ctl ship*)') that mark a tool call as a production deploy, ADDED to the built-in defaults, which cannot be turned off; such calls are never auto-approved and can only be confirmed in the session's own terminal (env: SWARMERY_PROD_DEPLOY_PATTERNS; per project: .claude/project.json approvals.prodDeployPatterns)")
	notifyURL := fs.String("notify-url", settings.Getenv("SWARMERY_NOTIFY_URL"),
		"webhook URL to POST notifications to (env: SWARMERY_NOTIFY_URL; empty disables). NOTE: bodies include project names and tool arguments — point this only at receivers you trust")
	notifyEvents := fs.String("notify-events", notify.EventsSetting(settings.Getenv),
		"comma-separated events to send: approval_requested, approval_expired, session_completed, session_error, plugin_drift, phase_surprise, run_needs_operator, phase_stalled (default: approval_requested,run_needs_operator; env: SWARMERY_NOTIFY_EVENTS replaces the default)")
	notifyTemplate := fs.String("notify-template", envOr("SWARMERY_NOTIFY_TEMPLATE", notify.TemplateGeneric),
		"webhook body template: generic (raw JSON) | ntfy (text body + Title/Priority/Tags headers) | telegram (Bot API sendMessage JSON) (env: SWARMERY_NOTIFY_TEMPLATE)")
	notifyTelegramChat := fs.String("notify-telegram-chat", settings.Getenv("SWARMERY_NOTIFY_TELEGRAM_CHAT"),
		"Telegram chat_id, required with --notify-template=telegram (env: SWARMERY_NOTIFY_TELEGRAM_CHAT)")
	claudeBin := fs.String("claude-bin", envOr("SWARMERY_CLAUDE_BIN", ""),
		"path to the claude CLI used for plugin drift detection (default: PATH, then ~/.local/bin, /opt/homebrew/bin, /usr/local/bin)")
	driftInterval := fs.Duration("plugin-drift-interval", plugindrift.DefaultInterval,
		"plugin drift scan interval (0 disables the scanner)")
	replyExtract := fs.Bool("reply-extract", false,
		"when a session starts waiting for a plain-text reply, summarise its question into a suggested-reply card with one Haiku call (advisory, shown on the Needs-you queue). "+
			"NOTE: the tail of that session's last assistant message (up to 4000 characters) is sent to the Claude API")
	replyExtractCap := fs.Int("reply-extract-daily-cap", replyextract.DefaultDailyCap,
		"most --reply-extract model calls per UTC day, failed ones included (0 disables)")
	cfg := pipelineFlags(fs)
	wsCfg := wsingestFlags(fs)
	sysCfg := sysscanFlags(fs)
	fs.Parse(args)
	// pprof attribution (internal/proflabel): everything this goroutine starts
	// without a subsystem label of its own is recorded as subsystem=serve, so a
	// CPU profile names an unlabelled loop instead of losing it.
	pprof.SetGoroutineLabels(pprof.WithLabels(context.Background(), pprof.Labels(proflabel.Key, "serve")))
	// The executor sites' deny list keeps agents off THIS daemon's API; record the
	// port it serves before anything can spawn (claudeflags.AgentDenyArgs).
	claudeflags.SetDaemonPort(*port)
	// Before anything opens or mints: a daemon reachable beyond this machine
	// starts only when non-browser clients have a credential to sign with.
	if err := checkBindAuth(*bind); err != nil {
		return err
	}
	// Exposed, a browser Origin proves nothing (any client can send one): every
	// gated write then needs link auth (internal/api origin.go, D7).
	api.AttachExposedBind(!isLoopbackBind(*bind))
	if *answerDelivery != approvals.DeliveryUpdatedInput && *answerDelivery != approvals.DeliveryDenyMessage {
		return fmt.Errorf("--answer-delivery must be %q or %q, got %q",
			approvals.DeliveryUpdatedInput, approvals.DeliveryDenyMessage, *answerDelivery)
	}
	prodGuard, err := approvals.NewProdGuard(approvals.SplitPatternList(*prodDeployPatterns))
	if err != nil {
		return fmt.Errorf("--prod-deploy-patterns: %w", err)
	}

	// trajjudge config (advisory LLM-judge, best-effort; cap<=0 disables).
	trajjudgeModel := settings.Getenv("SWARMERY_TRAJJUDGE_MODEL")
	if trajjudgeModel == "" {
		// The pin lives with the engine (trajjudge.DefaultModel) rather than here:
		// a default only main.go knows is one no test can name, and the defaults
		// table test in internal/claudeflags exists to stop exactly that drift.
		// Still a full ID, not the "sonnet" alias — aliases re-resolve over time
		// and the judged model is stored per verdict, so the pin keeps scores
		// comparable.
		trajjudgeModel = trajjudge.DefaultModel
	}
	// Minimum age of the newest verdict before another automatic batch may
	// run (startup + 24h tick); the manual advise endpoint is not gated.
	const trajjudgeCooldown = 6 * time.Hour
	trajjudgeCap := 10
	if v := settings.Getenv("SWARMERY_TRAJJUDGE_CAP"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			trajjudgeCap = n
		} else {
			log.Printf("warn: ignoring invalid SWARMERY_TRAJJUDGE_CAP=%q", v)
		}
	}

	// fusion phase 9 (Console/DX): stand up the in-memory structured log ring and
	// tee both slog and the stdlib `log` package into it. slog gets a tagging
	// handler (boot code uses logbuf.Tagged / WithGroup for subsystem tags); the
	// stdlib logger's output is redirected through a ring writer that mirrors to
	// stderr so launchd logs are unchanged. `bootStart` anchors the phase timings.
	bootStart := time.Now()
	ring := logbuf.New(logbuf.DefaultCapacity)
	slog.SetDefault(slog.New(logbuf.NewHandler(ring,
		slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))))
	log.SetOutput(logbuf.NewWriter(ring, "daemon", os.Stderr))
	api.AttachLogRing(ring)
	api.AttachUptime(bootStart)
	attachSelfUpdate()

	// Opt-in profiling listener (internal/pprofopt): off unless SWARMERY_PPROF
	// names a loopback address. Started before the store opens so a daemon that
	// wedges during migration or the startup replay can still be dumped. A bad
	// value is refused and logged, never fatal: it is a diagnostic knob.
	if addr, on, perr := pprofopt.FromEnv(os.Getenv); perr != nil {
		log.Printf("warning: pprof listener NOT started: %v", perr)
	} else if on {
		if _, bound, lerr := pprofopt.Start(addr); lerr != nil {
			log.Printf("warning: pprof listener NOT started: %v", lerr)
		} else {
			log.Printf("swarmery pprof listening on http://%s/debug/pprof/ (%s)", bound, pprofopt.Env)
		}
	}

	// Under launchd PATH is /usr/bin:/bin:/usr/sbin:/sbin. `claude` itself is
	// found by claudebin's probes, but the stdio MCP servers it then starts
	// (`npx …`, `uvx …`) are resolved through the PATH it inherits — so without
	// this every node/python MCP server fails in every daemon-spawned run.
	// Widened once here, in-process; every spawn inherits it via os.Environ().
	// Silent in an interactive shell where nothing is missing. See
	// internal/spawnpath; SWARMERY_SPAWN_PATH prepends extra dirs verbatim.
	spawnpath.Apply()
	// One `node` for every session this daemon spawns, resolved once from the PATH
	// just widened (or SWARMERY_NODE_DIR) and moved to the head of each session's
	// PATH by runcore — see spawnpath.ResolveNode for why.
	pinSessionNode()
	bootLog := logbuf.Tagged(slog.Default(), "boot")

	// The store directory (~/.swarmery) and its backup trees hold transcripts
	// and config copies: private to the user. Fixes modes an older build left
	// open; best-effort, a failure is logged and never stops the daemon.
	if def, derr := store.DefaultDBPath(); derr == nil {
		if perr := store.TightenPerms(filepath.Dir(def)); perr != nil {
			log.Printf("warning: store: tighten file modes: %v", perr)
		}
	}

	migrateStart := time.Now()
	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	bootLog.Info(logbuf.Phasef("store.migrate", time.Since(migrateStart)))
	// The settings registry's stored layer (internal/settings): from here on
	// every SWARMERY_* read resolves stored → env → default. Reads made above
	// this line (flag defaults, the port) were env → default, which is what the
	// registry marks every one of them. A failure keeps the env-only resolver.
	daemonSettings := attachDaemonSettings(db)
	defer settings.SetDefault(nil)
	// Every runcore spawn records the toolchain it handed its session.
	recordSessionRuntime(db)

	// The read-only pool the API's hot GETs read through, so they stop queueing
	// behind the single writer (store.OpenReader). Opened after Open has
	// migrated. A failure leaves every read on the writer, as before — slower
	// under load, never down.
	ro, err := store.OpenReader(*dbPath)
	if err != nil {
		log.Printf("warning: store: read pool unavailable, reads share the writer: %v", err)
	} else {
		defer ro.Close()
	}
	api.AttachReader(ro)

	// swarmery link (docs/mods-link-protocol.md): mint or read the bearer token
	// the mod presents on /api/link/*. Logged by PATH only — the value never
	// reaches a log. A failure leaves the link disabled (503), never the daemon
	// down: the JSONL tail and the hook shim do not depend on it.
	attachLink(cfg.Exclude)
	// link control channel (mods-link-protocol.md "Commands"): the dashboard →
	// mod command queue over link_commands. Its expiry sweep starts with the
	// other tickers under the shutdown context below.
	linkCmds := link.NewCommands(db)
	api.AttachLinkCommands(linkCmds)

	// control-plane v2: outbound webhook notifier (nil = disabled; Emit is
	// nil-receiver-safe everywhere it is wired). Built before the pipeline so
	// cfg.OnSessionTerminal is set when NewPipeline copies the config.
	var notifier *notify.Notifier
	if *notifyURL != "" {
		notifier, err = notify.New(notify.Config{
			URL:          *notifyURL,
			Events:       strings.Split(*notifyEvents, ","),
			Template:     *notifyTemplate,
			TelegramChat: *notifyTelegramChat,
		})
		if err != nil {
			return fmt.Errorf("notify config: %w", err)
		}
		log.Printf("swarmery notifier posting [%s] to %s (template %s)",
			*notifyEvents, *notifyURL, *notifyTemplate)
		cfg.OnSessionTerminal = func(sessionID int64, errorCount int) {
			evt, err := notify.SessionEvent(db, sessionID, errorCount)
			if err != nil {
				log.Printf("warn: notify: session event %d: %v", sessionID, err)
				return
			}
			notifier.Emit(evt)
		}
	}

	// needs-you phase 4: the Haiku reply extractor. Off by default — New
	// returns nil and the hook stays unset, so nothing is built or called.
	if extractor := replyextract.New(*replyExtract, db, *replyExtractCap); extractor != nil {
		cfg.OnAwaitingReply = extractor.OnAwaitingReply
		log.Printf("swarmery reply extractor on (%s, cap %d/day): awaiting_reply questions are sent to the Claude API",
			route.ModelHaiku, *replyExtractCap)
	}

	// Attribution needs the onboarding roots before the pipeline starts: an
	// onboarding root is a parent dir of many repos, and the pipeline's first
	// Backfill runs HealProjectAttribution, which would otherwise fold every
	// repo under such a root into it. api.AttachOnboard below fences the
	// onboarding endpoint with the same list — same source, wired twice
	// because the ingest package must not import api.
	ingest.SetOnboardRoots(onboardRoots())

	// cache-cold (internal/cachecold): the TTLs and the account billing-kind
	// resolver go to ingest before the pipeline starts, so the cold_restart mark
	// of the very first tail uses the real API/subscription split — the ingest
	// package must not import claudeacct (claudeacct imports ingest).
	ccCfg := cacheColdConfig()
	ingest.SetCacheCold(ccCfg)

	var bus *ingest.Bus
	var sys *sysscan.Scanner
	// The plan scan's stale-blocked heal (phaserun.HealResolvedBlocked, D-7). The
	// scanner starts here, the phase-run service further down (it needs the
	// daemon-wide run slots, created later), so the hook reads the service through
	// a pointer that is nil — a no-op — until the service exists.
	var phaseHeal atomic.Pointer[phaserun.Service]
	if !*noIngest {
		bus = ingest.NewBus()
		api.AttachBus(bus)
		pipeline := ingest.NewPipeline(db, *cfg, bus)
		proflabel.Go("ingest", func(ctx context.Context) {
			if err := pipeline.Run(ctx); err != nil && err != context.Canceled {
				log.Printf("error: ingest pipeline stopped: %v", err)
			}
		})
		log.Printf("swarmery ingest pipeline watching %s (rescan %s, full %s)",
			strings.Join(cfg.ProjectsRoots, ", "), cfg.RescanInterval, cfg.FullRescanInterval)

		// phase 3.5: workspaces — read-only periodic scan of the agent-work.sh
		// workspace repo (tasks + task↔session links). Missing root is not
		// fatal: the scanner logs and keeps ticking.
		// plans-page-lifecycle phase 1: a plan hash change publishes
		// plan_updated so the Plans page refetches live (the one-shot scan
		// subcommand leaves NotifyPlan nil = no publishing).
		wsCfg.NotifyPlan = func(taskID int64) {
			bus.Publish(ingest.Notification{Type: ingest.NotePlanUpdated, TaskID: taskID})
		}
		wsCfg.HealPlan = func(taskID int64) {
			if svc := phaseHeal.Load(); svc != nil {
				svc.HealResolvedBlocked(taskID)
			}
		}
		scanner := wsingest.New(db, *wsCfg)
		proflabel.Go("wsingest", func(ctx context.Context) {
			if err := scanner.Run(ctx); err != nil && err != context.Canceled {
				log.Printf("error: wsingest scanner stopped: %v", err)
			}
		})
		// plan-revision phase 3: a revision Apply pokes the SAME scanner pass
		// that converges plan-doc writes — once, after all writes and renames —
		// so the Plans page never renders a half-applied plan.
		api.AttachRevisionRescan(func(string) {
			if _, err := scanner.Scan(); err != nil {
				log.Printf("error: wsingest rescan after revision apply: %v", err)
			}
		})
		log.Printf("swarmery workspace scanner watching %s (rescan %s)", wsCfg.WorkspaceRoot, wsingest.DefaultRescanInterval)

		// A new plan without `## In plain words` gets one written into its docs
		// once it is quiet (internal/plainsum/fill.go), so the Plans page shows
		// authored text instead of a model run on first view.
		if plainFillEnabled() {
			filler := &plainsum.Filler{
				Svc:   &plainsum.Service{DB: db, Runner: plainsum.ClaudeRunner{}, Model: plainsum.ResolveModel()},
				Root:  wsCfg.WorkspaceRoot,
				Since: plainsum.FillSince,
			}
			proflabel.Go("plainsum", func(ctx context.Context) { filler.Run(ctx) })
		}

		// phase 4: system registry — read-only scanner of the agent-system
		// config (agents/skills/hooks/commands) with fsnotify + periodic
		// rescan. Never writes to ~/.claude or any project's .claude/.
		sys = sysscan.New(db, *sysCfg, bus)
		proflabel.Go("sysscan", func(ctx context.Context) {
			if err := sys.Run(ctx); err != nil && err != context.Canceled {
				log.Printf("error: sysscan scanner stopped: %v", err)
			}
		})
		log.Printf("swarmery system scanner watching %s (rescan %s)", sysCfg.ClaudeDir, sysscan.DefaultRescanInterval)
		// mods-swarmery-link phase 9: POST /api/system/mods/rescan forces a
		// re-validate on this same scanner (its passes are serialized, so a
		// manual rescan never races the periodic one). Unattached → 503.
		api.AttachModRescanner(sys)

		// phase 4 Stage 2 (step-10): hooks toggle/edit go through the sysedit
		// pipeline against the same scanner instance (the post-write rescan
		// converges the registry). Without ingest there is no scanner, so the
		// endpoints stay detached and serve 503.
		api.AttachHookEditor(sysedit.New(db, sys, sysedit.Config{ClaudeDir: sysCfg.ClaudeDir}))
	}

	// process liveness — checks active/idle sessions every 30 s, fast-forwards
	// dead ones to status='completed', publishes session_updated when proc_state
	// changes so the UI picks up orphan/dead badges in real time.
	// procDeadHook lets a liveness transition reach the dispatcher without procwatch
	// importing dispatch. It is assigned after dispatchSvc is constructed (further
	// down this function), and pw.Run is started only after that — reading this var
	// from the ticker goroutine while main still assigned it would be a data race.
	var procDeadHook func()
	pw := &procwatch.Ticker{
		DB:       db,
		Provider: procwatch.OsProvider{},
		Interval: 30 * time.Second,
		OnStateChange: func(id int64) {
			if bus != nil {
				bus.Publish(ingest.Notification{Type: ingest.NoteSessionUpdated, SessionID: id})
			}
			if procDeadHook != nil {
				procDeadHook()
			}
		},
	}

	// plugin drift — enabled-but-not-installed / version-behind / orphaned
	// plugins, persisted into config_lint_findings under the plugin_* rules.
	if *driftInterval > 0 {
		bin, berr := plugindrift.ResolveBin(*claudeBin)
		dt := &plugindrift.Ticker{
			DB:       db,
			Detector: &plugindrift.Detector{ClaudeDir: sysCfg.ClaudeDir, Runner: plugindrift.ExecRunner{Bin: bin}},
			Interval: *driftInterval,
		}
		if berr != nil {
			// Record the blindness instead of scanning with a broken binary:
			// a silent no-op here would render as "no drift" in every surface.
			plugindrift.RecordUnavailable(db, berr)
			log.Printf("swarmery plugin-drift scanner DISABLED: %v", berr)
		} else {
			// Repair shares the resolved binary — attached only here, so the
			// endpoint answers 503 rather than shelling out to something absent.
			api.AttachPluginRepairer(plugindrift.ExecRunner{Bin: bin})
			// SessionStart answers from the last persisted pass (2s hook budget
			// rules out scanning inline) and kicks a refresh through this.
			api.AttachDriftRefresher(func() { dt.Once(context.Background()) })
			// One webhook per NEWLY inserted error finding. The lifecycle does the
			// deduplication: a standing problem refreshes its row in place, so it
			// is announced once rather than every five minutes.
			dt.OnNewError = func(target, rule, message string) {
				if notifier == nil {
					return
				}
				id, projectPath, ok := plugindrift.ParseTarget(target)
				if !ok {
					id, projectPath = target, ""
				}
				notifier.Emit(notify.Event{
					Type:    notify.EventPluginDrift,
					TS:      time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
					Project: projectPath,
					Title:   "plugin unavailable: " + id,
					Body:    message,
				})
			}
			proflabel.Go("plugindrift", func(ctx context.Context) { dt.Run(ctx) })
			log.Printf("swarmery plugin-drift scanner started (interval %s, claude %s)", *driftInterval, bin)
		}
	}

	// auto mode classifier outage — Claude Code's server-side permission check
	// refusing tool calls for want of a verdict. Counted off the already-ingested
	// events and raised as ONE auto_mode_no_verdict finding per burst (Inbox
	// alert + /api/health autoModeClassifier). Read-only over events; it changes
	// nothing about how a run behaves.
	proflabel.Go("automode", (&automode.Ticker{DB: db}).Run)
	log.Printf("swarmery auto-mode outage watch started (interval %s, alert at %d no-verdict checks / %s)",
		automode.DefaultInterval, automode.AlertMin(), automode.AlertWindow)

	// Expired quota breakers: admission closes a quota breaker once its reset has
	// passed, but an account nothing is admitted onto would keep its Inbox alert
	// ("paused") up long after the limit reset. The sweep closes it on time.
	//
	// The same sweep re-probes open AUTH breakers: an account whose login came
	// back through a `/login` in a terminal resumes on its own instead of
	// waiting for "Probe & resume". Stage one every 2m, the full probe only
	// after it answers ready and at most every 30m. It re-probes open QUOTA
	// breakers too — the reset time is a hint the real limit can beat — with
	// the full probe alone, every 10m. SWARMERY_PREFLIGHT_TTL=0 switches both
	// off with the pre-flight.
	proflabel.Go("breaker", (&runcore.BreakerTicker{
		DB: db, LoginProbe: runcore.ProbeLogin, RunProbe: runcore.ProbeAccount,
	}).Run)

	// retro phase 3: the advisor rule engine — deterministic recommendations
	// (R1..R6) refreshed once at startup and every 24h, plus on demand via
	// POST /api/retro/advise. Works purely off the DB, so it runs with or
	// without ingest; failures are logged, never fatal.
	proflabel.Go("advisor", func(context.Context) {
		runAdvisor := func() {
			if err := trajeval.Compute(db, time.Now()); err != nil {
				log.Printf("trajeval.Compute: %v", err)
			}
			// Cooldown: a dev day restarts the daemon on every `make install`,
			// and each restart lands here — without the gate that's a paid capN
			// batch per restart. The 24h ticker is unaffected (24h > cooldown);
			// POST /api/retro/advise stays unconditional.
			if trajjudge.JudgedWithin(db, trajjudgeModel, time.Now(), trajjudgeCooldown) {
				log.Printf("trajjudge: batch skipped, last %s verdict is younger than %s", trajjudgeModel, trajjudgeCooldown)
			} else if err := trajjudge.Score(db, trajjudge.ClaudeRunner{Model: trajjudgeModel}, trajjudgeModel, time.Now(), trajjudgeCap); err != nil {
				log.Printf("trajjudge.Score: %v", err)
			}
			stats, err := advisor.Run(db, time.Now())
			if err != nil {
				log.Printf("error: advisor: %v", err)
				return
			}
			log.Printf("swarmery advisor: %s", stats)
		}
		runAdvisor()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			runAdvisor()
		}
	})
	log.Printf("swarmery advisor started (interval 24h)")

	// fat-session handoff (migration 0039): when a live session's context crosses
	// handoff.Threshold, generate ~/.swarmery/handoffs/<uuid>.md from the DB via a
	// pinned cheap-model headless run so the user can /clear and resume cheaply.
	// Off switch: SWARMERY_HANDOFF=off. Model pin: SWARMERY_HANDOFF_MODEL (default
	// handoff.DefaultModel). Best-effort
	// off the DB — failures are logged, never fatal; each generation publishes
	// NoteSessionUpdated so open dashboards pick up the new brief.
	if !handoffEnabled() {
		log.Printf("swarmery handoff disabled (SWARMERY_HANDOFF=off)")
	} else {
		handoffModel := settings.Getenv("SWARMERY_HANDOFF_MODEL")
		if handoffModel == "" {
			// The pin lives with the engine, for the reason above: a default only
			// main.go knows is one the defaults table test cannot see.
			handoffModel = handoff.DefaultModel
		}
		// The «continue from handoff» action of a cache-cold session generates
		// through the same runner and model (api/handoff_generate.go).
		api.AttachHandoff(handoff.ClaudeRunner{Model: handoffModel})
		proflabel.Go("handoff", func(context.Context) {
			runHandoff := func() {
				cands, dropped, err := handoff.Candidates(db, time.Now())
				if err != nil {
					log.Printf("error: handoff.Candidates: %v", err)
					return
				}
				if dropped > 0 {
					log.Printf("handoff: %d fat session(s) over the per-tick cap of %d, deferred to next tick", dropped, handoff.MaxPerTick)
				}
				runner := handoff.ClaudeRunner{Model: handoffModel}
				for _, c := range cands {
					path, err := handoff.Generate(db, runner, c.SessionID, time.Now())
					if err != nil {
						log.Printf("error: handoff: session %d: %v", c.SessionID, err)
						continue
					}
					log.Printf("handoff: session %d ctx=%dk → %s", c.SessionID, c.ContextTokens/1000, path)
					bus.Publish(ingest.Notification{Type: ingest.NoteSessionUpdated, SessionID: c.SessionID})
				}
			}
			// Startup delay so the daemon is fully up and ingest has caught up
			// before the first paid batch; then every 30 min.
			time.Sleep(2 * time.Minute)
			runHandoff()
			ticker := time.NewTicker(30 * time.Minute)
			defer ticker.Stop()
			for range ticker.C {
				runHandoff()
			}
		})
		log.Printf("swarmery handoff started (interval 30m, model %s)", handoffModel)
	}

	// cache-cold prediction: every minute, flag live fat sessions whose prompt
	// cache expired (session_cache_cold) and clear the ones that moved on.
	startCacheColdTick(db, bus, ccCfg)

	// board inbox lifecycle: a captured card is a suggestion, not a commitment,
	// so one that sat untouched in Triage past SWARMERY_INBOX_TTL is archived
	// rather than left to accumulate as permanent debt. Pure DB work off
	// internal/taskcap (the same package that mints the cards), so it runs with
	// or without ingest; a failure is logged, never fatal.
	//
	// Hourly rather than the advisor's 24h: the TTL is measured in days, so the
	// cadence only decides how promptly a card crosses it, and an hourly UPDATE
	// that usually matches zero rows costs nothing. Silent on a no-op sweep —
	// a log line per hour saying "archived 0" is noise in `swarmery console`.
	if inboxTTL := envInboxTTL(); inboxTTL <= 0 {
		log.Printf("swarmery inbox sweeper disabled (SWARMERY_INBOX_TTL=%q)", settings.Getenv("SWARMERY_INBOX_TTL"))
	} else {
		proflabel.Go("inbox-sweep", func(context.Context) {
			sweepInbox := func() {
				n, err := taskcap.SweepStaleInbox(db, inboxTTL, time.Now())
				if err != nil {
					log.Printf("error: inbox sweep: %v", err)
					return
				}
				if n > 0 {
					log.Printf("swarmery inbox sweep: archived %d stale captured card(s) (ttl %s)", n, inboxTTL)
				}
			}
			sweepInbox()
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				sweepInbox()
			}
		})
		log.Printf("swarmery inbox sweeper started (interval 1h, ttl %s)", inboxTTL)
	}

	// A8 (D13): re-measure the CLI's config channels once per CLI VERSION. The
	// decision — probe only when ~/.swarmery/probes/<V>.json is absent — lives in
	// accountdoctor; this only wires the ticker. SWARMERY_CHANNEL_PROBE=0 disables it.
	if channelProbeEnabled() {
		proflabel.Go("channel-probe", func(context.Context) {
			probe := func() {
				ran, err := accountdoctor.ProbeIfNewVersion(context.Background())
				switch {
				case err != nil:
					log.Printf("warning: channel probe: %v", err)
				case ran:
					log.Printf("swarmery channel probe: measured the installed CLI version")
				}
			}
			probe()
			ticker := time.NewTicker(6 * time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				probe()
			}
		})
		log.Printf("swarmery channel-probe ticker started (interval 6h, runs only on a CLI version change)")
	}

	// phase 2: approvals — long-poll registry + expiry sweeper + heartbeat.
	svc := approvals.New(db, bus, approvals.Options{
		Timeout:        *approvalTimeout,
		Thresholds:     cfg.Thresholds,
		Exclude:        cfg.Exclude,
		AnswerDelivery: *answerDelivery,
		Notifier:       notifier,
		ProdGuard:      prodGuard,
	})
	api.AttachApprovals(svc)
	// Boot heal, same posture as the other HealStale sweeps below: a request
	// still pending from before bootStart has no long-poll waiter in this
	// process — its shim died with the previous daemon and Claude Code fell
	// back to the native dialog — so it is expired now (resolved_via
	// 'restart') instead of being shown as answerable until expires_at. Runs
	// before the listener is up, so every pending row older than bootStart
	// is by construction an orphan.
	if _, err := svc.HealStale(bootStart); err != nil {
		log.Printf("warning: approvals heal on startup: %v", err)
	}
	// D4 fences (origin + Host): the daemon's own origin — the loopback names on
	// the port it serves, derived per request from the listener — is built in;
	// any other name or port the daemon is reached by (http://swarmery:7777
	// behind a hosts entry, a compose service name, a port-forward) is trusted
	// only when the operator opts it in here.
	api.AttachTrustedOrigins(trustedOrigins())
	proflabel.Go("approvals", svc.RunSweeper)

	// phase 4: system — GET /api/system/overlays reads overlays/*/project.json
	// live from this dir on every request (empty disables the listing).
	api.AttachOverlaysDir(sysCfg.OverlaysDir)

	// onboarding: POST /api/projects/onboard writes .claude/ into a
	// caller-supplied path, so it is opt-in and fenced to an explicit
	// allow-list. Empty SWARMERY_ONBOARD_ROOTS ⇒ the endpoint stays disabled.
	api.AttachOnboard(api.OnboardConfig{
		Roots:         onboardRoots(),
		WorkspaceRoot: defaultWorkspaceRoot(),
		StatuslineSrc: settings.Getenv("SWARMERY_STATUSLINE_SRC"),
	})

	// project plugins: GET /api/projects/{id}/plugins reads the marketplace
	// clone under <claude-dir>/plugins/marketplaces/. Wire the same resolved
	// dir the sys scanner/editor uses so --claude-dir overrides apply here too.
	api.AttachPluginCatalog(sysCfg.ClaudeDir)

	// settings overlays: an operator can DECLARE settings files that also apply
	// to given project roots, for projects whose plugin set is injected at CLI
	// precedence instead of being committed to the repo. Always attached — a
	// missing descriptor is the normal case and degrades to repo-only detection.
	api.AttachSettingsOverlays(settingsoverlay.New(settings.Getenv("SWARMERY_SETTINGS_OVERLAYS")))

	// fusion phase 18: System Hub — GET /api/system/templates scans the plugin
	// cache (<claude-dir>/plugins/cache) + each project's .claude/templates on
	// demand. Wire the same resolved dir so --claude-dir applies here too.
	api.AttachSystemHubDir(sysCfg.ClaudeDir)

	// self-improvement phase 4: the apply/PR pipeline fetches + worktrees from
	// the marketplace clone under <claude-dir>/plugins/marketplaces/swarmery.
	// Wire the same resolved dir so --claude-dir applies here too.
	api.AttachImproveRepo(sysCfg.ClaudeDir)

	// phase 4: system, Stage 2 (step-09) — the write surface for agents and
	// skills. Every write goes through the sysedit pipeline; the editor reuses
	// the live scanner for its post-write rescan (under --no-ingest a private
	// scanner instance converges the registry on demand instead).
	if sys == nil {
		sys = sysscan.New(db, *sysCfg, nil)
	}
	api.AttachSysEditor(sysedit.New(db, sys, sysedit.Config{ClaudeDir: sysCfg.ClaudeDir}))

	// tool dashboards (step 02): the daemon-owned serena process manager. The
	// signal handler below guarantees StopAll on shutdown, so no serena child
	// outlives the daemon.
	toolMgr := toolproc.NewManager(toolproc.Config{Command: toolproc.DefaultCommand})
	api.AttachToolManager(toolMgr)

	// connectors (mcp servers): the reader that shells to `claude mcp …` behind
	// GET/POST/DELETE /api/connectors. Read-through, no daemon-owned process, so
	// nothing to stop on shutdown.
	api.AttachConnectorReader(mcpcfg.New())

	// fusion phase 15: the embedded-terminal PTY manager. Owns every live PTY
	// behind GET /api/term/ws; the shutdown path below runs CloseAll so no shell
	// (or child of one) outlives the daemon. Its idle reaper starts under ctx.
	termMgr := term.NewManager(term.Config{DetachGrace: envTermDetachGrace()})
	api.AttachTermManager(termMgr)

	// fusion phase 3: the task dispatcher. Picks Todo board tasks and runs each
	// as a headless `claude -p --session-id <uuid>` inside a swarm/<id> worktree
	// (default root <home>/.swarmery/worktrees). Conservative caps + kill-switch
	// from env (SWARMERY_DISPATCH=0 disables). Heal in_progress rows a crashed
	// daemon left behind back to todo, then attach — the scheduler ticker starts
	// below under the shutdown context. The worktree Manager is Git-mockable but
	// runs the real git here.
	// One worktree.Manager runs the real git for both the dispatcher (acquire/
	// remove/tree) and auto-verification (tree-hash). Shared so both agree on the
	// worktree root and git boundary.
	wtMgr := &worktree.Manager{Git: worktree.ExecGit{}}
	// Worktrees cut before configsync stopped lending the `swarmery` binding
	// object still carry a frozen copy that would read as the worktree's own
	// pin; strip it once per start (foreign keys kept, tracked files never
	// rewritten). Best-effort: a failure is logged, never fatal.
	if n, err := wtMgr.StripLentBindings(); err != nil {
		log.Printf("warning: worktree: strip lent bindings: %v", err)
	} else if n > 0 {
		log.Printf("worktree: stripped the lent binding object from %d worktree settings file(s)", n)
	}

	// fusion phase 13: the playbook registry (embedded built-ins + per-project
	// .claude/playbooks overrides). Shared read-only by the dispatcher (multi-stage
	// execution) and the verifier (verify strictness knob) and the api layer (list
	// + duplicate). A malformed built-in fails startup loudly (they ship in the
	// binary); project files are rescanned lazily on mtime change.
	playbookReg, err := playbooks.New()
	if err != nil {
		return fmt.Errorf("playbooks registry: %w", err)
	}
	api.AttachPlaybooks(playbookReg)

	// Run-truth (account-connect phase 4): every dispatched/verification run
	// already executes `claude` under its account's config dir, so an exit that
	// demands a login is a free authoritative probe. The recorder persists such
	// verdicts with source='run' under runtruth's write rules (negative-only,
	// no-login→ready recovery, debounced).
	runTruth := runtruth.NewRecorder(db)
	// The account circuit breaker's PRE-FLIGHT (internal/runcore/breaker.go):
	// before the first run after a quiet period, admission probes the account —
	// `claude auth status`, then a one-turn `claude -p` ping — so an account that
	// cannot run is caught before a volley of runs starts on it. The probe is
	// installed HERE and nowhere else: without it the three engines still enforce
	// the stored breaker state (run-truth and ingest open it) but spawn nothing,
	// which is what keeps every test that starts a run away from the real CLI.
	// Knobs: SWARMERY_PREFLIGHT_TTL (default 15m, 0 = off) and
	// SWARMERY_PREFLIGHT_PING=off (stage one only).
	runcore.SetPreflightProbe(runcore.ProbeAccount)

	// ONE run budget for the whole daemon (SWARMERY_MAX_RUNS, default 4, until the
	// resource settings below take over its limits). Every
	// engine below is handed this same registry: board, phase and plan runs draw
	// from one pool, which is what stops three engines each spawning up to their own
	// cap against a total none of them could see. NewService gives each Service its
	// own pool by default (so unit tests stay hermetic) — these three assignments
	// are what make the budget global, so they must travel with the services they
	// belong to.
	runSlots := runcore.NewSlots(0)
	// Every grant is written to session_reservations at admission and closed at
	// release, so the engines' start-up adoptions below rebuild each survivor with
	// its recorded share and budgets instead of guessing them; the one SweepLedger
	// after the LAST of those adoptions (planrun's HealStale) closes the rows
	// nobody adopted. Set before any engine can admit or adopt.
	runSlots.SetLedger(runcore.NewLedger(db))

	// The per-session budget every spawn carries (runcore.spawnEnv): test workers
	// max(1, (cpus−2)/max runs), memory 75% of RAM / max runs per session tree,
	// a 30m limit per test/build command. Each spawn resolves it again from the
	// same env and machine; this is the one place it is logged, with the warnings
	// for an unusable setting. The CPU-cap preload is installed before the first
	// spawn — a spawn adds the NODE_OPTIONS --require only while the file exists.
	if p, err := cpucap.Install(""); err != nil {
		log.Printf("warning: cpu cap preload not installed (%v): sessions get %s and GOFLAGS -p, but no NODE_OPTIONS preload", err, runcore.TestBudgetEnv)
	} else {
		log.Printf("cpu cap preload: %s", p)
	}
	totalRAM, ramErr := runcore.TotalRAMMB()
	if ramErr != nil {
		log.Printf("warning: %v", ramErr)
		totalRAM = 0
	}
	sessionBudget := runcore.ResolveSessionBudget(settings.Getenv, runtime.NumCPU(), runSlots.Max(), totalRAM)
	for _, w := range sessionBudget.Warnings() {
		log.Printf("warning: runcore: %s", w)
	}
	log.Print(sessionBudget.LogLine())
	// The resource-pool settings (internal/poolcfg: stored > env > default),
	// resolved on the same machine facts and then read LIVE: the pool reads its
	// limits from the resolver's snapshot at every admission, and each engine
	// below sizes its admissions — the share it reserves, the budget its session
	// is told — through poolRequests. Both are snapshot reads, never a database
	// call, so a settings write applies to the very next admission and never
	// touches a run already admitted. With nothing stored and no new env the
	// limits and budgets are exactly the landed ones (SC-24). If the resolver
	// cannot be built the pool keeps NewSlots's session cap and the engines admit
	// through TryAcquire, spawning with the landed per-spawn budget.
	poolSettings := attachResourceSettings(db, totalRAM)
	var poolRequests func(kind string, override *runcore.Share) runcore.Request
	if poolSettings != nil && daemonSettings != nil {
		// poolcfg owns the stored values of its env keys; the registry shows them.
		daemonSettings.DelegatePool(poolSettingValue(poolSettings))
	}
	if poolSettings != nil {
		runSlots.SetLimits(func() runcore.Limits { return poolSettings.Effective().Limits() })
		poolRequests = func(kind string, override *runcore.Share) runcore.Request {
			return poolSettings.Effective().Request(kind, override)
		}
	}
	// GET /api/resource-pool reads the pool itself: reservations, holders,
	// refusals.
	api.AttachRunSlots(runSlots)
	// The heavy-command lease (Phase 4, heavy-command-lease): workers handed
	// out to a command only while it runs, not reserved by a session for its
	// whole life. Sized from the shared worker pool poolSettings resolves
	// (sessionBudget.Workers — this process's own per-session number — when no
	// resolver could be built); its force-release age is cmd.timeout, the same
	// knob that already bounds one Bash-tool command. The reaper tick starts
	// below, once the shutdown context exists.
	leaseSize, leaseTimeout := sessionBudget.Workers, runcore.DefaultCmdTimeout
	if poolSettings != nil {
		eff := poolSettings.Effective()
		leaseSize = eff.PoolWorkers
		leaseTimeout = 0
		if !eff.CmdTimeoutOff {
			leaseTimeout = eff.CmdTimeout
		}
	}
	runLeases := runcore.NewLeases(leaseSize, leaseTimeout)
	api.AttachRunLeases(runLeases)
	// The process-tree watchdog enforcing that budget on every live run's tree
	// (internal/procbudget): installed here, before any engine can spawn or adopt,
	// so no run starts untracked; its sampling loop starts under the serve
	// context below.
	watchdog := newWatchdog(db, sessionBudget)
	api.AttachWatchdog(watchdog)

	// Host metrics (phase-2-host-metrics-api): how much of the machine
	// Swarmery itself uses right now, and how much is free — reusing the
	// watchdog's one `ps` snapshot per tick rather than taking a second one.
	worktreesDir, err := wtMgr.RootDir()
	if err != nil {
		log.Printf("warning: hoststat: worktrees root unresolved, worktrees size will read 0: %v", err)
	}
	hostSampler := hoststat.New(hoststat.Config{
		DiskDir:      filepath.Dir(*dbPath),
		DaemonPID:    os.Getpid(),
		LastProcs:    watchdog.LastSnapshot,
		SessionRoots: watchdog.SessionRoots,
	})
	api.AttachHostSampler(hostSampler)
	api.AttachHostStorage(hoststat.NewStorageSampler(*dbPath, worktreesDir))

	// The pressure gate (phase-5-pressure-gate): admission also checks the
	// machine's real load and free RAM, read from the same sampler the host
	// metrics API shows, before any of the fixed session/worker/memory
	// limits above. Wired only when the settings resolver exists — without
	// it runSlots keeps NewSlots's bare session cap, as it already did
	// before SetLimits above.
	if poolSettings != nil {
		runSlots.SetPressure(runcore.NewPressureGate(
			func() (runcore.PressureSample, bool) {
				snap, ok := hostSampler.Latest()
				if !ok {
					return runcore.PressureSample{}, false
				}
				return runcore.PressureSample{
					At: snap.At, Load1: snap.Load1, NumCPU: snap.NumCPU, RAMAvailMB: snap.RAMAvailMB,
				}, true
			},
			func() runcore.PressureLimits { return poolSettings.Effective().Pressure() },
			nil,
		))
	}

	dispatchSvc := dispatch.NewService(
		db, dispatch.ConfigFromEnv(),
		dispatch.ClaudeRunner{AccountVerdict: runTruth.Record}, wtMgr,
	)
	dispatchSvc.Slots = runSlots
	dispatchSvc.Requests = poolRequests // a board run reserves the "default" share
	// The workspace tree dispatched cards materialize their micro-plans into — the
	// SAME value the scanner below is configured with, wired from one place so the
	// writer and the reader can never disagree about paths (execution-engine
	// unification phase 4). SWARMERY_MICRO_PLANS=0 disables minting.
	dispatchSvc.WorkspaceRoot = wsCfg.WorkspaceRoot
	dispatchSvc.Playbooks = playbookReg
	if err := dispatchSvc.HealStale(); err != nil {
		log.Printf("warning: dispatch heal on startup: %v", err)
	}
	// Evidence-driven heal, unlike HealStale's unconditional boot sweep: it needs the
	// dispatcher, so it is wired here and the procwatch ticker is started right after.
	if err := dispatchSvc.HealDeadProcess(); err != nil {
		log.Printf("warning: dispatch heal dead process on startup: %v", err)
	}
	procDeadHook = func() {
		if err := dispatchSvc.HealDeadProcess(); err != nil {
			log.Printf("warning: dispatch heal dead process: %v", err)
			return
		}
		// Heal only changes state; scheduling the reclaimed task is the caller's
		// job. Without this the task would wait for the poll fallback.
		dispatchSvc.Poke()
	}
	proflabel.Go("procwatch", pw.Run)
	log.Printf("swarmery procwatch ticker started (interval 30s)")
	api.AttachDispatch(dispatchSvc)

	// fusion phase 6: auto-verification. After a dispatched run lands in_review
	// WITHOUT a sentinel, a bounded READ-ONLY headless `claude -p` grades the
	// task's acceptance criteria and stamps verify_verdict (pass|fail|
	// inconclusive). FAIL spawns a fix task within the root's retry budget (3);
	// INCONCLUSIVE spawns nothing. Kill-switch SWARMERY_AUTOVERIFY=0 disables the
	// auto trigger (the manual POST /api/tasks/{id}/verify still works). Heal
	// interrupted runs (crash left them 'running') to error+inconclusive, then
	// attach — to the api layer AND, as the dispatcher's Verifier seam, to the
	// dispatcher so a no-sentinel exit pokes verification while the worktree lives.
	// The runner's kill timer is the same knob the service stamps into its
	// timed-out message (SWARMERY_VERIFY_TIMEOUT_MIN) — before this was wired the
	// knob changed the wording and never the kill.
	verifierCfg := verify.ConfigFromEnv()
	// The port this daemon actually serves (--port, defaulting to SWARMERY_PORT):
	// verifier runs are denied curl/wget/http to it and told not to call it.
	verifierCfg.DaemonPort = *port
	verifySvc := verify.NewService(db, verifierCfg,
		verify.ClaudeRunner{AccountVerdict: runTruth.Record, Timeout: verifierCfg.RunTimeout}, wtMgr)
	// fusion phase 13: resolve each task's verify strictness knob (strict|normal|
	// off) from its playbook via the shared registry — off skips the run, strict
	// tightens the prompt bar. The seam keeps verify decoupled from the playbook
	// package (wired here at the composition root).
	verifySvc.PlaybookVerify = func(projectPath, name string) string {
		if pb, ok := playbookReg.Get(projectPath, name); ok {
			return pb.Verify
		}
		return "normal"
	}
	// Resource pool D-1 (three-engines-inherit): a board task's verifier stays
	// OUTSIDE the pool — its own cap (SWARMERY_VERIFY_CONCURRENCY) is its only
	// admission — but its session is told the "verify" profile's budget and is
	// listed under GET /api/resource-pool's unpooled sessions while it runs. A
	// phase's verify stage brings a grant derived from the phase's reservation.
	verifySvc.Requests = poolRequests
	verifySvc.Slots = runSlots
	// verify-inconclusive-lifecycle phase 4: the healed phase targets are
	// re-queued once, after the HTTP server is up (requeueInterruptedVerifies).
	healedVerifies, err := verifySvc.HealStale()
	if err != nil {
		log.Printf("warning: verify heal on startup: %v", err)
	}
	api.AttachVerify(verifySvc)
	dispatchSvc.Verifier = verifySvc

	// On-demand LLM task extraction (POST /api/sessions/{id}/extract-tasks).
	// Purely operator-triggered — no ticker, no startup heal, nothing to reap:
	// an extraction lives entirely inside one request, so unlike verify there is
	// no interrupted-run state a crash could leave behind.
	api.AttachExtract(extract.NewService(db))

	// fusion phase 7: routines (scheduled automation). A 60s scheduler ticks due
	// cron routines and runs their typed steps (command / ai-prompt / create-task)
	// as headless `claude -p` runs (ai-prompt) or board-task inserts (create-task,
	// via the api-layer TaskCreator adapter so board semantics + WS publish + poke
	// stay in one place). Kill-switch SWARMERY_ROUTINES=0 disables the ticker; heal
	// any 'running' run rows a crashed daemon left behind to 'failed' before the
	// ticker starts below under the shutdown context.
	routinesSvc := routines.NewService(
		db, routines.ClaudeRunner{}, api.NewRoutinesTaskCreator(db), routines.Enabled(),
	)
	// D-1: an ai-prompt step stays outside the pool (MaxConcurrent and the
	// per-routine single flight are its admission) with the "default" profile's
	// budget, listed as unpooled while it runs.
	routinesSvc.Requests = poolRequests
	routinesSvc.Slots = runSlots
	if err := routinesSvc.HealStale(); err != nil {
		log.Printf("warning: routines heal on startup: %v", err)
	}
	api.AttachRoutines(routinesSvc)

	// inbox triage agent: recorded single-flight triage runs judged by a
	// headless `claude -p` (ClaudeJudge), every write gated by the Go policy
	// table in internal/triage. The classifier source offers the label queue
	// (System-project sessions left out); its answers become `agent` labels, up
	// to 5 sessions per run kept back as the audit sample. The lesson source
	// (candidate review) is suggest-only and registered here too; the advisor
	// and retire sources register in api.NewServer, where the Handler and the
	// daemon's lesson-verification config (api.AttachLessonVerify, below)
	// already exist. Their suggestions are performed only by
	// POST /api/triage/verdicts/{id}/accept and accept-all.
	// Heal 'running' rows a crashed daemon left behind first.
	triageSvc := triage.NewService(db, triage.ClaudeJudge{})
	triageSvc.Register(&triage.ClassifierSource{DB: db, SystemPath: ingest.SystemDir()})
	triageSvc.Register(&triage.LessonSource{DB: db})
	if err := triageSvc.HealStale(); err != nil {
		log.Printf("warning: triage heal on startup: %v", err)
	}
	api.AttachTriage(triageSvc)

	// fusion phase 8: planning mode. A headless `claude -p --session-id <uuid>`
	// planner run per project (single-flight, in-memory — no new tables) turns an
	// idea into a plan in the private workspace; the run asks clarifying questions
	// as reply text (the spike proved AskUserQuestion does not fire the permission
	// hook under `-p`), answered via the existing session-resume chat. No heal on
	// startup: in-flight planning is in-memory only, so a restart simply forgets
	// any orphaned run (the plan it wrote is still picked up by wsingest).
	planningSvc := planning.NewService(db, planning.ClaudeRunner{})
	// Revise sessions stage proposed plan files here (one subdir per session)
	// until the daemon validates them into plan_revisions rows.
	planningSvc.ScratchRoot = filepath.Join(filepath.Dir(*dbPath), "revisions")
	// The planner must write where the scanner reads: same root, one value, so a
	// moved workspace cannot leave plans in a tree nothing indexes.
	planningSvc.WorkspaceRoot = wsCfg.WorkspaceRoot
	// D-1: a planner stays outside the pool (one in flight per project is its
	// admission) with the "planning" profile's budget, listed as unpooled.
	planningSvc.Requests = poolRequests
	planningSvc.Slots = runSlots
	// plan-revision phase 5: a revise session that died before its sentinel
	// leaves its scratch dir behind — sweep dirs whose session can no longer
	// stage (no wizard row, or the wizard is terminal) once, on start.
	if removed, err := planning.SweepScratchOrphans(db, planningSvc.ScratchRoot); err != nil {
		log.Printf("warning: revision scratch sweep: %v", err)
	} else if len(removed) > 0 {
		log.Printf("revision scratch sweep: removed %d orphaned dir(s)", len(removed))
	}
	api.AttachPlanning(planningSvc)

	// Composed --settings files (internal/runsettings) older than 14 days, once
	// on start. Inline, unlike the deferred retention prune: pure filesystem, no
	// DB and no store connection. Content addressing means a pruned file is
	// recreated identically by the next run that needs it.
	log.Printf("runsettings prune: removed %d composed settings file(s) older than 14d from %s",
		runsettings.Prune(14*24*time.Hour), runsettings.Dir())

	// plan-revision phase 5: revision retention, daily alongside the other
	// maintenance tickers — staged proposals nobody decided go superseded
	// after 14 days; decided revisions' document bodies are nulled after 90.
	//
	// agent-memory phase 2: telemetry retention rides the SAME daily tick.
	// `swarmery prune` has always existed but nothing ever invoked it, so
	// sessions/turns/events grew without bound. The window is resolved ONCE,
	// here, so a bad SWARMERY_RETENTION_DAYS warns at startup instead of every
	// 24h, and so the disabled notice is printed once rather than forever.
	retentionDays := prune.RetentionDays()
	if retentionDays == 0 {
		log.Printf("retention prune: disabled")
	} else {
		log.Printf("retention prune: window=%dd (%s), first pass in %s",
			retentionDays, prune.RetentionDaysEnv, prune.FirstTickDelay)
	}
	// Revision retention is a handful of UPDATEs on plan_revisions and ran
	// inline at every start before telemetry retention joined this goroutine.
	// Keep that: a daemon restarted more often than FirstTickDelay (a launchd
	// restart loop, a `make install` cadence) would otherwise never prune a
	// revision. Only the telemetry pass — the destructive transaction that
	// contends with the startup replay — is deferred below.
	if st, err := prune.PruneRevisions(db, time.Now()); err != nil {
		log.Printf("error: revision prune: %v", err)
	} else if st.Superseded > 0 || st.ContentNulled > 0 {
		log.Printf("revision prune: superseded=%d content_nulled=%d", st.Superseded, st.ContentNulled)
	}
	proflabel.Go("prune", func(context.Context) {
		tick := func() {
			if st, err := prune.PruneRevisions(db, time.Now()); err != nil {
				log.Printf("error: revision prune: %v", err)
			} else if st.Superseded > 0 || st.ContentNulled > 0 {
				log.Printf("revision prune: superseded=%d content_nulled=%d", st.Superseded, st.ContentNulled)
			}
			// Unlike the revision line above, this logs even on a zero pass: at
			// one line per day it is the only evidence retention is alive, and
			// "ran, deleted nothing" is what tells an operator a healthy daemon
			// from a wedged one. A prune error is logged, never fatal.
			if retentionDays > 0 {
				if st, err := prune.Tick(db, time.Now(), retentionDays); err != nil {
					log.Printf("error: retention prune: %v", err)
				} else {
					log.Printf("retention prune: sessions=%d turns=%d events=%d file_changes=%d rollups=%d (cutoff %s)",
						st.Sessions, st.Turns, st.Events, st.FileChanges, st.RollupRows, st.Cutoff)
					// A capped pass is normal on a backlog, but an operator
					// staring at a still-huge DB needs to know the daemon is
					// catching up rather than stuck. "backlog remains" is a
					// claim about the NEXT pass, so it may only be printed when
					// candidates genuinely remain beyond this slice — which is
					// what Stats.Capped now means (internal/prune.candidateProbe);
					// it used to also fire on a backlog of exactly the cap, which
					// one pass had just drained.
					if st.Capped {
						log.Printf("retention prune: capped at %d sessions/pass — backlog remains, continuing next pass",
							prune.MaxSessionsPerPass)
					}
					// Rows with an unparseable timestamp are deleted but cannot
					// be rolled up. A non-zero count at volume means ingest is
					// writing bad timestamps; silence here is what let that hide.
					if st.UndatableTurns > 0 || st.UndatableEvents > 0 || st.UndatableSessions > 0 {
						log.Printf("retention prune: undatable rows deleted without rollup — turns=%d events=%d sessions=%d",
							st.UndatableTurns, st.UndatableEvents, st.UndatableSessions)
					}
				}
			}
		}
		// Deliberately NOT called inline. The prune is a destructive transaction
		// on the store's SINGLE connection (internal/store.Open sets
		// SetMaxOpenConns(1)), and startup is precisely when ingest is replaying
		// transcripts over that same connection. Ticking here made every HTTP
		// handler queue behind a multi-minute transaction on a large store — and
		// killing the wedged daemon rolled it back, so a restart loop pruned
		// nothing while the dashboard stayed dead. The window is resolved above
		// (so `disabled` and the clamp warning still print at startup); only the
		// WORK is deferred until ingest has settled.
		first := time.NewTimer(prune.FirstTickDelay)
		defer first.Stop()
		<-first.C
		tick()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			tick()
		}
	})

	// interactive planning v2 phase 5: phase runs — execute ONE plan phase
	// headlessly in an isolated worktree straight from its phase doc (state on
	// epic_phases, no board task). Shares the worktree.Manager with dispatch/
	// verify so all three agree on the worktree root and git boundary. Heal any
	// 'running' rows a crashed daemon left behind to failed before serving.
	phaserunSvc := phaserun.NewService(db, phaserun.ClaudeRunner{AccountVerdict: runTruth.Record}, wtMgr)
	phaserunSvc.Slots = runSlots // the one daemon-wide budget (see runSlots above)
	// A phase run reserves the "phase" share, a re-verification the "verify" one.
	phaserunSvc.Requests = poolRequests
	// A phase doc's `**Resources:**` request is judged against the live settings'
	// bounds at start (phaserun.resolveResources).
	if poolSettings != nil {
		phaserunSvc.Pool = poolSettings.Effective
	}
	// Read-only git seam, through the same boundary the worktree manager uses: it
	// NAMES the base a dirty-branch refusal counted commits against. NewService
	// does not set it, so without this line BranchDirtyError.Base is always "" in
	// the running daemon and the 409 cannot qualify its own count — the field would
	// be dead weight. Same wiring planrunSvc gets below.
	//
	// It is ALSO what the deterministic test-first check runs through (migration
	// 0142, internal/tddcheck): a phase doc carrying `**TDD:** on` has its run's
	// history checked by git and the project's own `tdd.suites` before the review
	// and the verifier, and phaserun derives that checker from this seam plus the
	// pool snapshot below (phaserun.tddChecker) rather than from a separate
	// assignment here. Deliberate: the first cut DID have a separate field, nothing
	// assigned it, and every real run of a TDD phase stamped no verdict while the
	// gate held the phase forever. Removing this line now disables two things, and
	// the test-first one says so on the phase (verdict `error`) instead of going
	// quiet.
	phaserunSvc.Git = wtMgr.Git
	if err := phaserunSvc.HealStale(); err != nil {
		log.Printf("warning: phaserun heal on startup: %v", err)
	}
	phaseHeal.Store(phaserunSvc)
	api.AttachPhaseRun(phaserunSvc)
	// verify-not-trust phase 4: an applied plan revision re-lends the docs it
	// wrote into any phase worktree that still holds a copy.
	api.AttachRevisionRelend(phaserunSvc.RelendDocs)
	// Opt-in post-run verification for phases (execution-engine unification phase 5):
	// a phase doc carrying `**Verify:** strict` gets graded by the SAME read-only
	// engine board cards go through, before its worktree is reclaimed. Wired here
	// because the verifier is constructed earlier and phaserun must not import it;
	// the verdict lands on epic_phases as an INPUT to the phase's diagnosis (D5), never
	// as a second status. Every plan that does not ask keeps today's behaviour.
	phaserunSvc.Verify = verifySvc
	// The review stage (phase docs carrying `**Review:** on`): a second read-only
	// session through the verifier's runner, before the verifier. Its hard timeout
	// is SWARMERY_REVIEW_TIMEOUT_MIN, defaulting to the verifier's own.
	reviewTimeout := verifierCfg.RunTimeout
	if v, err := strconv.Atoi(strings.TrimSpace(settings.Getenv("SWARMERY_REVIEW_TIMEOUT_MIN"))); err == nil && v > 0 {
		reviewTimeout = time.Duration(v) * time.Minute
	}
	phaserunSvc.Review = verify.ClaudeRunner{AccountVerdict: runTruth.Record, Timeout: reviewTimeout}
	phaserunSvc.ReviewTimeout = reviewTimeout
	// The live check of a finished plan (a project with a `liveCheck` block). The
	// screenshots stay beside the database.
	phaserunSvc.LiveCheck = verify.ClaudeRunner{AccountVerdict: runTruth.Record}
	phaserunSvc.LiveShotsDir = filepath.Join(filepath.Dir(*dbPath), "live-checks")
	api.AttachLiveShots(phaserunSvc.LiveShotsDir)
	// The strict test-writer stage (strict + `**TDD:** on`): an independent session
	// through the same runner that writes the phase's failing tests BEFORE the
	// executor, on its own writable allow-list. Its bound is the stage's context
	// deadline, read live per stage (SWARMERY_TESTWRITER_TIMEOUT_MIN → the review's
	// → the verifier's); the runner's own Timeout is only the outer cap.
	phaserunSvc.TestWriter = verify.ClaudeRunner{AccountVerdict: runTruth.Record, Timeout: 24 * time.Hour}
	// The verifier's port, so reviewers are denied the daemon's API on the same one.
	phaserunSvc.DaemonPort = verifierCfg.DaemonPort
	// Learning loop phase 12: every finished phase run records what it actually
	// did (phase_actuals — files/areas/lines from its branch, cost, outcome,
	// verdict, test failures, continuations, fallback), measured again once the
	// transcript ingest has caught up. Advisory: the recorder logs and returns, so
	// a measurement failure never changes how a run is reported.
	//
	// Learning loop phase 13: every time a run's actuals are stored, the run is
	// scored against its forecast (phase_surprise). Attention is ROUTED, never
	// enforced: a score at or above SWARMERY_SURPRISE_NOTIFY (default 0.6) raises a
	// phase_surprise WS frame (notch + dashboard) and a webhook when that event is
	// enabled, once per run; SWARMERY_SURPRISE_AUTOVERIFY_AT (unset = off) opts in
	// to verifying a surprising run with the summary as the verifier's focus hint.
	surpriseCfg, surpriseWarn := surprise.ConfigFromEnv(settings.Getenv)
	for _, w := range surpriseWarn {
		log.Printf("warn: %s", w)
	}
	scorer := surprise.NewScorer(db, surpriseCfg)
	scorer.Attention = func(a surprise.Attention) {
		if bus != nil {
			bus.Publish(ingest.Notification{Type: ingest.NotePhaseSurprise, TaskID: a.WorkspaceTaskID, PhaseID: a.PhaseID})
		}
		notifier.Emit(notify.Event{
			Type:  notify.EventPhaseSurprise,
			Title: fmt.Sprintf("Phase surprise %.2f: %s", a.Index, a.PhaseName),
			Body:  strings.TrimPrefix(a.PlanTitle+" — "+a.Summary, " — "),
		})
	}
	scorer.Changed = func(taskID int64) {
		if bus != nil {
			bus.Publish(ingest.Notification{Type: ingest.NotePlanUpdated, TaskID: taskID})
		}
	}
	log.Printf("surprise scoring: %s", surpriseCfg)
	// Learning loop phase 14: a run at or above the surprise attention threshold
	// whose Completion Report explains the gap ("Where reality diverged") gets
	// 0–2 lesson CANDIDATES from a cheap headless pass, in the background, once
	// per run. SWARMERY_LESSONS=off disables it; default on, because it only
	// spends tokens on a surprise. A candidate never reaches a run until the
	// operator accepts it on the Lessons page.
	lessonCfg, lessonWarn := lessons.ConfigFromEnv(settings.Getenv, surpriseCfg.NotifyAt)
	for _, w := range lessonWarn {
		log.Printf("warn: %s", w)
	}
	lessonGen := lessons.NewGenerator(db, lessonCfg)
	if n, err := lessonGen.Recover(); err != nil {
		log.Printf("warning: lessons: recover interrupted generations: %v", err)
	} else if n > 0 {
		log.Printf("lessons: %d generation(s) interrupted by a restart marked failed (one retry allowed)", n)
	}
	lessonGen.Changed = func(taskID int64) {
		if bus != nil {
			bus.Publish(ingest.Notification{Type: ingest.NotePlanUpdated, TaskID: taskID})
		}
	}
	// Learning loop phase 9: the local decision classifier. It works AROUND
	// Claude runs, never inside them — D1 is consulted only on the settle loop's
	// ambiguous branch (after the rules), D2 labels finished sessions and D3
	// (step 14.3) labels why a surprising run diverged, both for analytics. All
	// default to shadow; with SWARMERY_DECIDE_URL unset (and the claude backend
	// off, its default) the engine is inert and nothing changes. Built here,
	// before the scorer hook below, so the hook is assigned exactly once.
	decideCfg, decideWarn := decide.ConfigFromEnv(settings.Getenv)
	for _, w := range decideWarn {
		log.Printf("warn: %s", w)
	}
	decideEng := decide.New(db, decideCfg)
	decideEng.ReadDB = ro // the labeler's evidence reads; nil ⇒ the writer
	decideEng.OnNeedsOperator = func(n decide.NeedsOperator) {
		notifier.Emit(notify.Event{
			Type:  notify.EventRunNeedsOperator,
			Title: fmt.Sprintf("%s %d needs you", n.Engine, n.SubjectID),
			Body:  n.Detail,
		})
	}
	causeClf := &lessons.CauseClassifier{DB: db, E: decideEng, Threshold: lessonCfg.Threshold}
	scorer.Scored = func(st *surprise.Stored, source string) {
		lessonGen.AfterScore(st, source)
		causeClf.AfterScore(st, source)
	}
	log.Printf("lesson candidates: %s", lessonCfg)
	recorder := actuals.NewRecorder(db, wtMgr.Git)
	recorder.OnRecorded = scorer.AfterActuals
	phaserunSvc.Actuals = recorder.AfterRun
	phaserunSvc.SurpriseVerify = scorer.AutoVerifyHint
	// Learning loop phase 15: ACTIVE lessons whose areas overlap a run's prior
	// forecast are appended to the headless phase/plan prompt (never to MEMORY.md,
	// never through a hook), within SWARMERY_LESSON_BUDGET_TOKENS, and recorded in
	// lesson_uses; citations are detected after the run.
	lessonBudget, budgetWarn := lessons.BudgetFromEnv(settings.Getenv)
	for _, w := range budgetWarn {
		log.Printf("warn: %s", w)
	}
	lessonInjector := lessons.NewInjector(db, lessonBudget)
	phaserunSvc.InjectLessons = lessonInjector.ForPhase
	phaserunSvc.LessonCitations = lessonInjector.AfterPhaseRun
	log.Printf("lesson injection: budget=%d tokens", lessonBudget)
	// verify-not-trust phase 8: the reviewer reads the same active lessons as a
	// «Check first» list, and a finding type that recurs in one area across two
	// or more phases becomes ONE lesson candidate (source 'review') — never a
	// rule: the operator accepts it like any other. Kicked after every phase
	// review (it runs once the next workspace scan has projected the review
	// block), and hourly for reviews written outside the daemon (run-plan,
	// backfills). SWARMERY_LESSONS=off turns it off with the surprise path.
	phaserunSvc.CheckFirst = lessonInjector.ForReviewer
	reviewLessons := lessons.NewReviewProposer(db, lessonCfg)
	phaserunSvc.ReviewRecorded = func(int64) { reviewLessons.Kick() }
	proflabel.Go("lessons-review", func(context.Context) {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			reviewLessons.RunLogged()
			<-ticker.C
		}
	})
	// Learning loop phase 16: re-measure every active lesson's effectiveness
	// (median area surprise before vs after activation) and PROPOSE retirements
	// (ineffective, stale, unused 60 days, superseded) into the Lessons page's
	// queue. A proposal the operator leaves unanswered for
	// SWARMERY_LESSON_AUTO_RETIRE_DAYS (default 14) is retired by this pass.
	verifyCfg, verifyWarn := lessons.VerifyConfigFromEnv(settings.Getenv)
	for _, w := range verifyWarn {
		log.Printf("warn: %s", w)
	}
	api.AttachLessonVerify(verifyCfg)
	lessonVerifier := lessons.NewVerifier(db, wtMgr.Git, repopath.Resolve, verifyCfg)
	log.Printf("lesson verification: %s", verifyCfg)
	proflabel.Go("lessons-verify", func(context.Context) {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			lessonVerifier.RunLogged()
			<-ticker.C
		}
	})
	// Complexity routing phase 3: settle route_decisions outcomes once at start
	// (runs that ended while the daemon was down); GET /api/route/report settles
	// again on every request. Pull-based, bounded, advisory — a failure is logged.
	proflabel.Go("route-settle", func(context.Context) {
		if n, err := route.Settle(db); err != nil {
			log.Printf("warn: route settle at start: %v", err)
		} else if n > 0 {
			log.Printf("route: settled %d decision row(s) at start", n)
		}
	})
	// The diagnosis endpoint reads git directly (branch ancestry) through the same
	// boundary the worktree manager uses.
	api.AttachPhaseDiag(wtMgr.Git, wtMgr)
	// The files endpoint's live-measurement path (epics_phase_files.go) resolves
	// a phase's repo the same way phaserun.Service.Start does, so it looks for the
	// run's branch where it actually committed.
	api.AttachPhaseFiles(wtMgr.Git, phaserunSvc.RunRoot)

	// Plan runs: hand a WHOLE plan to one agent — one headless session in one
	// worktree, driving core's run-plan skill (state on plan_runs). Same
	// worktree.Manager as dispatch/verify/phaserun; same startup heal posture.
	planrunSvc := planrun.NewService(db, planrun.ClaudeRunner{AccountVerdict: runTruth.Record}, wtMgr)
	planrunSvc.Slots = runSlots // the one daemon-wide budget (see runSlots above)
	// An orchestrating controller reserves the "orchestrator" share, any other
	// plan run the "phase" one.
	planrunSvc.Requests = poolRequests
	planrunSvc.InjectLessons = lessonInjector.ForPlan
	planrunSvc.LessonCitations = lessonInjector.AfterPlanRun
	// Read-only git seam, through the same boundary the worktree manager uses: it
	// NAMES the base a dirty-branch refusal counted commits against, and answers
	// whether a run branch existed before DeleteRunBranch removed it. Without it
	// both answers degrade to "unknown" rather than being guessed.
	planrunSvc.Git = wtMgr.Git
	if err := planrunSvc.HealStale(); err != nil {
		log.Printf("warning: planrun heal on startup: %v", err)
	}
	// planrun's HealStale is the LAST of the three engines' start-up adoptions
	// (dispatch, phaserun, planrun — each synchronous, inside HealStale): only now
	// is every surviving session held, so an open ledger row nobody adopted
	// recorded a session that died while the daemon was down. Sweeping any earlier
	// would close a survivor's row before its engine adopted it.
	if closed, err := runSlots.SweepLedger(); err != nil {
		log.Printf("warning: pool: reservation ledger sweep: %v", err)
	} else {
		log.Printf("pool: rebuilt %d reservations from surviving sessions, closed %d stale", runSlots.Count(), closed)
	}
	api.AttachPlanRun(planrunSvc)

	// The decision classifier (built above, beside the surprise scorer) reaches
	// the run engines' settle loops and the Decisions page here.
	phaserunSvc.Decide = decideEng
	planrunSvc.Decide = decideEng
	api.AttachDecide(decideEng)
	log.Printf("decide: %s", decideCfg)
	if decideEng.Configured() {
		proflabel.Go("decide", func(context.Context) {
			labeler := &decide.Labeler{E: decideEng}
			ticker := time.NewTicker(15 * time.Minute)
			defer ticker.Stop()
			for {
				if n, err := labeler.Run(context.Background()); err != nil {
					log.Printf("warning: decide: d2 labeler: %v", err)
				} else if n > 0 {
					log.Printf("decide: d2 labeled %d sessions", n)
				}
				<-ticker.C
			}
		})
	}

	// The change-request status poller (landpoll.go): built and announced here,
	// started below under the shutdown context. SWARMERY_LANDPOLL_INTERVAL=0 is a
	// real off switch — no timer, no `gh`/`glab` call.
	landpollEvery, landpollOn, landpollWarn := landpollInterval(settings.Getenv)
	if landpollWarn != nil {
		log.Printf("warning: %v", landpollWarn)
	}
	log.Print(landpollBootLine(landpollEvery, landpollOn))
	landPoller := newLandPoller(db, phaserunSvc.RunRoot, phaserunSvc, phaserunSvc)

	buildStart := time.Now()
	// The board derives each captured card's expiry from the same TTL the
	// sweeper runs with, so the two can never tell the operator different dates.
	api.AttachInboxTTL(envInboxTTL())
	// sessionDTO.link.live uses the status ticker's own 2×AwaitAfter window, so
	// the dashboard's "live from the session mod" never disagrees with the
	// ticker that lets link_status drive sessions.status.
	api.AttachStatusThresholds(cfg.Thresholds)
	handler, err := api.NewServer(db, !*noIngest)
	if err != nil {
		return err
	}
	// Wire the projects roots into the on-demand transcript-parsing endpoints
	// (GET /api/sessions/{id}/context-hogs resolves uuid→transcript under them,
	// searching every configured root the way the ingest heal does).
	api.AttachProjectsRoots(cfg.ProjectsRoots)
	// The latest weekly skill-audit report lives in the same workspace the
	// workspace scanner watches (--workspace-root).
	api.AttachWorkspaceRoot(wsCfg.WorkspaceRoot)
	bootLog.Info(logbuf.Phasef("api.build", time.Since(buildStart)))
	addr := net.JoinHostPort(*bind, strconv.Itoa(*port))
	log.Printf("swarmery serving on http://%s (db: %s)", addr, *dbPath)
	// Final startup-phase summary: api.listen (the mux + SPA are ready to bind)
	// and the total boot time in the exact spec wording.
	bootLog.Info(logbuf.Phasef("api.listen", time.Since(buildStart)))
	bootLog.Info(logbuf.Readyf(time.Since(bootStart)))

	// Graceful shutdown: SIGINT/SIGTERM → stop tool children, drain HTTP, exit.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Process-tree watchdog: one ps per tick for every tracked session; stops the
	// one Bash-tool command subtree that keeps a session over its worker, memory
	// or command-time budget.
	go proflabel.Run(ctx, "watchdog", watchdog.Run)
	if home, err := os.UserHomeDir(); err == nil {
		logsDir := filepath.Join(home, ".swarmery", "logs")
		go proflabel.Run(ctx, "logtrim", func(ctx context.Context) { logtrim.Run(ctx, logsDir) })
	}
	log.Print(watchdog.String())

	// The heavy-command lease's reaper: once per tick, force-release any lease
	// whose pid is dead, recycled (a different process now holds that pid), or
	// older than the pool's timeout — the same pid-identity guard the watchdog
	// above uses (internal/procbudget), applied to leases instead of command
	// subtrees.
	go proflabel.Run(ctx, "lease-reaper", func(ctx context.Context) {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reaped := runLeases.Reap(func(pid int, start time.Time) bool {
					cur, ok := runcore.ProcessStartTime(pid)
					return ok && cur.Equal(start)
				})
				for _, g := range reaped {
					log.Printf("warning: runcore: lease reaper force-released %s (pid %d, session %s, %d workers): dead, recycled, or over the lease's age limit",
						g.ID, g.PID, g.SessionUUID, g.Workers)
				}
			}
		}
	})

	// Host metrics sampler: one reading every 10s, kept as a 1h ring buffer
	// (internal/hoststat), stops with the daemon context like the watchdog.
	go proflabel.Run(ctx, "hoststat", hostSampler.Run)

	// Landing status poller (landpoll.go): first pass 30s after boot, then every
	// landpollEvery, until shutdown.
	if landpollOn {
		go proflabel.Run(ctx, "landpoll", func(ctx context.Context) {
			runLandpoll(ctx, landPoller.RunOnce, landpollFirstPass, landpollEvery, log.Printf)
		})
	}

	// The mirrors of the default branch merged specs plans are read from
	// (planstate): one fetch-and-move per project at start, off the boot path.
	// A no-op while SWARMERY_PLAN_BRANCH_MODE is off.
	go proflabel.Run(ctx, "planmirrors", newPlanPRPoller(db).RefreshAll)

	// Planner statistics (store.Optimize): without sqlite_stat1 SQLite guesses
	// between indexes and has picked ones that held the single connection for
	// seconds per query. Best-effort, and off the boot path — see
	// storeOptimizeFirstDelay.
	go proflabel.Run(ctx, "store-optimize", func(ctx context.Context) {
		runStoreOptimize(ctx, func(ctx context.Context, startup bool) error {
			return store.Optimize(ctx, db, startup)
		}, storeOptimizeFirstDelay, storeOptimizeEvery, log.Printf)
	})

	// Background rescrub (internal/redact/rescrub.go): masks secret-shaped
	// values in rows stored before ingest redacted them — small batches,
	// a persisted cursor, a pause between batches, stopped by shutdown and
	// resumed on the next start. Started here, never by store.Open, so
	// `swarmery backup` and the CLI never run it. SWARMERY_RESCRUB=off
	// disables it; _BATCH / _SLEEP_MS tune it.
	rescrubCfg, rescrubWarns := redact.RescrubConfigFromEnv(settings.Getenv)
	for _, w := range rescrubWarns {
		log.Printf("warn: %s", w)
	}
	go proflabel.Run(ctx, "rescrub", func(ctx context.Context) { redact.RunRescrub(ctx, db, rescrubCfg, log.Printf) })

	// fusion phase 3: run the dispatcher poll-fallback ticker under the shutdown
	// context. It runs an initial Schedule immediately (drains any Todo backlog
	// on restart) then sweeps every PollInterval; the event fast path is the
	// board handlers' pokeDispatch(). Exits when ctx is cancelled.
	go proflabel.Run(ctx, "dispatch", dispatchSvc.StartScheduler)

	// link control channel: expire overdue stop/prompt commands between mod
	// polls so the dashboard hears `expired` on time (polls also sweep inline).
	go proflabel.Run(ctx, "link", func(ctx context.Context) { linkCmds.Run(ctx, link.SweepEvery) })

	// Quota poller: per-account headroom into account_quota, the signal
	// `swarmery account switch` gates on. SWARMERY_QUOTA_INTERVAL=0|off is a
	// real off switch — no timer, no request to Anthropic.
	quotaInterval, quotaOn, quotaErr := quota.ParseInterval(settings.Getenv("SWARMERY_QUOTA_INTERVAL"))
	if quotaErr != nil {
		log.Printf("warn: %v", quotaErr)
	}
	if !quotaOn {
		log.Printf("swarmery quota poller disabled (SWARMERY_QUOTA_INTERVAL=%q)", settings.Getenv("SWARMERY_QUOTA_INTERVAL"))
	} else {
		poller := &quota.Poller{DB: db, Interval: quotaInterval, Accounts: claudeacct.DiscoverWithDefault}
		go proflabel.Run(ctx, "quota", poller.Run)
		log.Printf("swarmery quota poller started (interval %s, %d accounts)", quotaInterval, len(claudeacct.DiscoverWithDefault()))
	}

	// fusion phase 6: the verification stale-run reaper. A verifier that was
	// killed or wedged leaves a 'running' verification_runs row; the reaper marks
	// runs older than the stale window (2h) as error and stamps their task
	// inconclusive so it never parks forever. Runs on a 10-minute ticker under the
	// shutdown context; a first pass fires immediately.
	go proflabel.Run(ctx, "verify-reaper", func(ctx context.Context) {
		reap := func() {
			if _, err := verifySvc.Reap(); err != nil {
				log.Printf("error: verify reaper: %v", err)
			}
		}
		reap()
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				reap()
			}
		}
	})
	log.Printf("swarmery verify reaper started (interval 10m)")

	// tdd-verdict-never-orphaned (phase 16): the missing-verdict sweep. A
	// `**TDD:** on` phase whose run is over and whose executor work is finished
	// but which carries no test-first verdict (a restart killed its check, the
	// operator finished the run by hand, a landed phase) gets the check run by the
	// daemon itself — at most one per pass. The boot pass fires here rather than
	// right after HealStale: by now every phaserunSvc seam a check's follow-up
	// reads (Verify, Review, Decide, …) is assigned, so a check started on its own
	// goroutine never races the wiring above.
	go proflabel.Run(ctx, "tdd-sweep", func(ctx context.Context) {
		sweep := func() {
			if _, err := phaserunSvc.TDDSweep(time.Now()); err != nil {
				log.Printf("error: tdd sweep: %v", err)
			}
			// Its sibling for the grade: a verify-on phase whose settle never
			// graded it (a restart before verification started) is graded once,
			// on the same tick — a phase the TDD pass just took holds its slot.
			if _, err := phaserunSvc.VerifySweep(time.Now()); err != nil {
				log.Printf("error: verify sweep: %v", err)
			}
			// Plan 099 AD-6: on an autopilot plan, a phase whose change
			// request merged and whose verification then failed gets its
			// follow-up phase opened by the daemon — once per phase.
			if _, err := phaserunSvc.AutoFollowUpSweep(time.Now()); err != nil {
				log.Printf("error: auto follow-up sweep: %v", err)
			}
			// Plan 099 AD-9: the daemon's own autopilot answers (rerun-check,
			// repeat-review) for decisions raised while it was down, or refused
			// while their phase was busy. A hand-over answers its own decision
			// at once; this tick is the net under it.
			if _, err := phaserunSvc.AutopilotAnswerPass(time.Now()); err != nil {
				log.Printf("error: autopilot answer pass: %v", err)
			}
		}
		sweep()
		t := time.NewTicker(phaserun.TDDSweepInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				sweep()
			}
		}
	})
	log.Printf("swarmery tdd + verify sweeps started (interval 10m)")

	// fusion phase 7: run the routines scheduler (60s cron ticker) under the same
	// shutdown context, in its own goroutine independent of the dispatcher's. It
	// touches disjoint tables (routines/routine_runs); a create-task step hands
	// off to the dispatcher through the shared board (pokeDispatch inside the
	// TaskCreator), so the two schedulers never contend on a lock.
	go proflabel.Run(ctx, "routines", routinesSvc.StartScheduler)

	// fusion phase 15: reap PTYs idle past the timeout (4h) on a 1-minute ticker
	// under the shutdown context.
	go proflabel.Run(ctx, "term", func(ctx context.Context) { termMgr.Reap(ctx.Done()) })

	// worktree janitor: agent worktrees — the harness's
	// <repo>/.claude/worktrees/agent-<hex> and our own under the manager's root,
	// and nothing else (an operator's worktree is never touched) — are never
	// cleaned by whoever created them, so they accumulate until a human
	// notices. This sweeps them on a
	// 15-minute tick: a worktree is removed only when every dirty path's blob is
	// already in git, or after its content has been committed to a salvage/*
	// branch, and never while anything is live inside it. Kill-switch
	// SWARMERY_WTJANITOR=0. One pass runs immediately so a restart is also a
	// cleanup; it logs only when it actually did something, because a quiet
	// janitor printing a line every 15 minutes forever is just noise.
	wtjCfg := wtjanitor.ConfigFromEnv()
	if wtjCfg.Enabled {
		// No root (no $HOME) leaves only the harness's agent worktrees in scope.
		wtRoot, _ := wtMgr.RootDir()
		wtRootLegacy, _ := wtMgr.LegacyRootDir()
		wtj := &wtjanitor.Service{
			DB:               db,
			Git:              wtjanitor.RepoGit{},
			Live:             wtjanitor.ProcLiveness{Proc: procwatch.OsProvider{}, DB: db},
			MinIdle:          wtjCfg.MinIdle,
			DaemonRoot:       wtRoot,
			DaemonRootLegacy: wtRootLegacy,
			Remover:          wtjanitor.NewRealRemover(wtMgr),
			Plugins:          &wtjanitor.PluginRecords{},
		}
		go proflabel.Run(ctx, "wtjanitor", func(ctx context.Context) {
			sweep := func() {
				res, err := wtj.Sweep(false)
				switch {
				case err != nil:
					log.Printf("warning: worktree janitor sweep: %v", err)
				case res.Removed+res.Salvaged+res.PluginRecords > 0:
					log.Printf("worktree janitor: removed %d, salvaged %d, kept %d, skipped %d, plugin records pruned %d",
						res.Removed, res.Salvaged, res.Kept, res.Skipped, res.PluginRecords)
				}
			}
			sweep()
			t := time.NewTicker(wtjCfg.TickInterval)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					sweep()
				}
			}
		})
		log.Printf("swarmery worktree janitor started (interval %s, min-idle %s)",
			wtjCfg.TickInterval, wtjCfg.MinIdle)
	}

	// verify-not-trust phase 11: the stalled-phase detector. Every 60 s it
	// derives which running phases' active stage (executor → reviewer → verifier)
	// stopped working — no turn for stallMinutes (a `**Playbook:**` override such
	// as long-tests stretches it), a session that ended without its report /
	// verdict / record, or a permission request pending past stallMinutes — and
	// reconciles the stall_notices ledger: a new stall emits ONE phase_stalled
	// webhook and nudges the plan page and the Needs-you queue (plan_updated); a
	// cleared one leaves the ledger, so a recurrence notifies again. Notification
	// only: nothing is restarted or killed. Thresholds come from guards.json
	// (SWARMERY_GUARDS overrides it whole); a broken override disables the
	// detector loudly rather than guessing. Kill-switch SWARMERY_STALL=0.
	if !stallEnabled() {
		log.Printf("swarmery stall detector disabled (SWARMERY_STALL=0)")
	} else if g, err := guards.Load(); err != nil {
		log.Printf("error: swarmery stall detector disabled: %v", err)
	} else {
		stallTicker := &stall.Ticker{
			DB:     db,
			Config: stall.Config{Guards: g},
			Emit: func(st stall.Stalled) {
				minutes := st.Minutes(time.Now())
				notifier.Emit(notify.PhaseStalledEvent(notify.PhaseStalled{
					TaskID: st.TaskID, PhaseID: st.PhaseID, PhaseSeq: st.PhaseSeq, PhaseName: st.PhaseName,
					PlanTitle: st.PlanTitle, Project: st.Project, Stage: string(st.Stage), Reason: string(st.Reason),
					SinceMinutes: minutes, SessionUUID: st.SessionUUID,
					Detail: stall.Describe(st.Stage, st.Reason, minutes),
				}))
			},
			Changed: func(taskID int64) {
				if bus != nil {
					bus.Publish(ingest.Notification{Type: ingest.NotePlanUpdated, TaskID: taskID})
				}
			},
		}
		go proflabel.Run(ctx, "stall", stallTicker.Run)
		log.Printf("swarmery stall detector started (interval %s, stallMinutes %d, playbook overrides %v)",
			stall.DefaultInterval, g.StallMinutes, g.PlaybookOverrides)
	}

	srv := api.NewHTTPServer(addr, handler)
	errCh := make(chan error, 1)
	// Connection goroutines inherit the listener's label; every request is
	// labelled subsystem=api again by the handler (api.NewServer).
	proflabel.Go("api", func(context.Context) { errCh <- srv.ListenAndServe() })
	// verify-inconclusive-lifecycle phase 4: re-queue, once, each phase
	// verification the restart interrupted — after phase runs are attached
	// (AttachPhaseRun + phaserunSvc.Verify above) and the server is up, in its own
	// goroutine so startup is not blocked. Board cards are not re-queued.
	if len(healedVerifies) > 0 {
		proflabel.Go("verify-requeue", func(context.Context) {
			requeueInterruptedVerifies(healedVerifies, phaserunSvc.AdmitReverifyRequeued, log.Printf)
		})
	}
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		stop() // restore default signal handling so a second signal kills immediately
		// A phase run that ends from here on was stopped by the daemon, and its
		// stored error says so instead of quoting its stderr.
		phaserunSvc.BeginShutdown()
		log.Printf("swarmery shutting down: stopping tool processes")
		// Drain HTTP first so no in-flight handler (e.g. POST serena/start) can
		// register a child after StopAll — then stop every tool process.
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutCtx) //nolint:errcheck // best-effort drain on the way out
		toolMgr.StopAll()
		// Drain done ⇒ no new /api/term/ws upgrade can register a PTY; tear down
		// every live terminal (SIGHUP→SIGKILL its process group) so none survive.
		termMgr.CloseAll()
		// If ctx.Done won a race against a real ListenAndServe failure, surface it.
		select {
		case err := <-errCh:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
		default:
		}
		return nil
	}
}

// cmdHook runs the `swarmery hook <event>` shim. It ALWAYS exits 0 (fail-open
// D3): any transport/daemon problem means "no decision", and Claude Code then
// shows its native permission dialog.
func cmdHook(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: swarmery hook <permission-request|stop>")
		return 0
	}
	logPath, tokenPath := "", ""
	if home, err := os.UserHomeDir(); err == nil {
		logPath = filepath.Join(home, ".swarmery", "hook.log")
		// The /api/hooks/* routes require the link token (docs/hooks-protocol.md §Auth).
		tokenPath = link.TokenPath(home)
	}
	return hookshim.Run(args[0], os.Stdin, hookshim.Config{
		BaseURL:   fmt.Sprintf("http://127.0.0.1:%d", envPort()),
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		LogPath:   logPath,
		TokenPath: tokenPath,
		// Keep the shim's long-poll in sync with the daemon's approval window
		// (both read SWARMERY_APPROVAL_TIMEOUT, else the shared baked default).
		PollTimeout: envApprovalTimeout(),
	})
}

// envApprovalTimeout resolves the approval window from SWARMERY_APPROVAL_TIMEOUT
// (a Go duration, e.g. "10m"), falling back to the baked default. Read by both
// the shim (poll wall clock) and serve (--approval-timeout default) so the two
// never drift.
func envApprovalTimeout() time.Duration {
	if v := settings.Getenv("SWARMERY_APPROVAL_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
		log.Printf("warn: ignoring invalid SWARMERY_APPROVAL_TIMEOUT=%q", v)
	}
	return approvals.DefaultTimeout
}

// envInboxTTL resolves how long a captured card may sit untouched in Triage
// before the sweeper archives it, from SWARMERY_INBOX_TTL (a Go duration, e.g.
// "168h"), falling back to taskcap.DefaultInboxTTL (14 days).
//
// A non-positive value ("0") is the documented off switch and is returned as-is
// — the caller reads <= 0 as "do not start the sweeper". An UNPARSEABLE value
// falls back to the default instead: a typo must not silently disable a
// retention job, and the warning says which value was ignored.
func envInboxTTL() time.Duration {
	v := settings.Getenv("SWARMERY_INBOX_TTL")
	if v == "" {
		return taskcap.DefaultInboxTTL
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		log.Printf("warn: ignoring invalid SWARMERY_INBOX_TTL=%q", v)
		return taskcap.DefaultInboxTTL
	}
	return d
}

// envTermDetachGrace resolves how long a dock terminal nobody is connected to
// keeps running before the reaper closes it, from SWARMERY_TERM_DETACH_GRACE
// (a Go duration, e.g. "90s"). Unset → term.DefaultDetachGrace (15 min). An
// unparseable or non-positive value also falls back to the default, with a
// warning naming the ignored value: there is no "never reap" setting, since a
// detached PTY holds one of the daemon's few terminal slots.
func envTermDetachGrace() time.Duration {
	v := settings.Getenv("SWARMERY_TERM_DETACH_GRACE")
	if v == "" {
		return term.DefaultDetachGrace
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		log.Printf("warn: ignoring invalid SWARMERY_TERM_DETACH_GRACE=%q (want a positive Go duration, e.g. 90s); using %s", v, term.DefaultDetachGrace)
		return term.DefaultDetachGrace
	}
	return d
}

// envOr returns key's stored or env value (settings.Getenv) when non-empty,
// else def.
func envOr(key, def string) string {
	if v := settings.Getenv(key); v != "" {
		return v
	}
	return def
}

func envPort() int {
	if v := settings.Getenv("SWARMERY_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
			return p
		}
		log.Printf("warn: ignoring invalid SWARMERY_PORT=%q", v)
	}
	return defaultPort
}

// cmdWorktrees implements `swarmery worktrees clean [--dry-run] [--repo <path>]`
// — the SAME Service.Sweep the daemon ticks, exposed so a human can read the
// verdicts before trusting them. --dry-run decides and journals but removes
// nothing, which is also how you audit the rules after changing them.
func cmdWorktrees(args []string) error {
	if len(args) == 0 || args[0] != "clean" {
		return fmt.Errorf("usage: swarmery worktrees clean [--db <path>] [--dry-run] [--repo <path>]")
	}
	fs := flag.NewFlagSet("worktrees clean", flag.ExitOnError)
	dbPath := dbFlag(fs)
	dryRun := fs.Bool("dry-run", false, "decide and journal, but remove nothing")
	repo := fs.String("repo", "", "limit the sweep to one repository path")
	fs.Parse(args[1:])
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: swarmery worktrees clean [--db <path>] [--dry-run] [--repo <path>]")
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	cfg := wtjanitor.ConfigFromEnv()
	mgr := &worktree.Manager{Git: worktree.ExecGit{}}
	wtRoot, _ := mgr.RootDir()
	wtRootLegacy, _ := mgr.LegacyRootDir()
	svc := &wtjanitor.Service{
		DB:               db,
		Git:              wtjanitor.RepoGit{},
		Live:             wtjanitor.ProcLiveness{Proc: procwatch.OsProvider{}, DB: db},
		MinIdle:          cfg.MinIdle,
		OnlyRepo:         *repo,
		DaemonRoot:       wtRoot,
		DaemonRootLegacy: wtRootLegacy,
		Remover:          wtjanitor.NewRealRemover(mgr),
		Plugins:          &wtjanitor.PluginRecords{},
	}
	// Stamp the journal cursor BEFORE sweeping so the report prints this pass's
	// rows only, not the whole history.
	var before int64
	_ = db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM worktree_sweeps`).Scan(&before)

	res, err := svc.Sweep(*dryRun)
	if err != nil {
		return err
	}

	rows, err := db.Query(
		`SELECT path, COALESCE(branch, '-'), verdict, reason, COALESCE(salvage_branch, ''), removed, COALESCE(error, '')
		   FROM worktree_sweeps WHERE id > ? ORDER BY id`, before)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var path, branch, verdict, reason, salvage, errStr string
		var removed int
		if err := rows.Scan(&path, &branch, &verdict, &reason, &salvage, &removed, &errStr); err != nil {
			return err
		}
		line := fmt.Sprintf("  %-13s %s [%s] — %s", verdict, path, branch, reason)
		if salvage != "" {
			line += " → " + salvage
		}
		if removed == 1 {
			line += " (removed)"
		}
		if errStr != "" {
			line += " !! " + errStr
		}
		fmt.Println(line)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	mode := "swept"
	if *dryRun {
		mode = "would sweep (dry-run)"
	}
	fmt.Printf("worktrees %s: inspected %d, removed %d, salvaged %d, kept %d, skipped %d, errors %d, plugin records %d\n",
		mode, res.Inspected, res.Removed, res.Salvaged, res.Kept, res.Skipped, res.Errors, res.PluginRecords)
	return nil
}

// attachDaemonSettings loads the stored daemon settings and installs them as
// settings.Default, logging each stored row it had to ignore. A failure returns
// nil and leaves the env-only resolver in force: every read is then exactly
// what it was before the store existed.
func attachDaemonSettings(db *sql.DB) *settings.Resolver {
	r, err := settings.NewResolver(db)
	if err != nil {
		log.Printf("warning: daemon settings unavailable, reading the environment only: %v", err)
		return nil
	}
	settings.SetDefault(r)
	return r
}

// poolSettingValue is the registry's display delegate for poolcfg-owned keys:
// the resource-settings value of poolKey, in the registry's shape (the Source
// vocabulary is the same: stored | env | default).
func poolSettingValue(res *poolcfg.Resolver) func(poolKey string) (settings.Value, bool) {
	return func(poolKey string) (settings.Value, bool) {
		v, ok := res.Effective().Value(poolKey)
		if !ok {
			return settings.Value{}, false
		}
		return settings.Value{Effective: v.Effective, Source: v.Source, Stored: v.Stored}, true
	}
}

// attachResourceSettings builds the resource-pool settings resolver on this
// machine (runtime.NumCPU and the RAM serve already read; 0 = unknown), hands
// it to the API, logs the values in force and returns it for the run pool and
// the engines to read. A failure returns nil: the settings routes answer 503,
// and the caller keeps the pool on its env-derived session cap.
func attachResourceSettings(db *sql.DB, totalRAMMB int) *poolcfg.Resolver {
	m := poolcfg.DetectMachine(func() (int, error) { return totalRAMMB, nil })
	res, err := poolcfg.New(db, m, os.Getenv)
	if err != nil {
		log.Printf("warning: resource settings unavailable: %v", err)
		return nil
	}
	snap := res.Effective()
	for _, w := range snap.Warnings {
		log.Printf("warning: resource settings: %s", w)
	}
	log.Print(resourceSettingsLogLine(snap))
	api.AttachResourcePool(res)
	return res
}

// resourceSettingsLogLine is the start-up summary of the resource settings:
//
//	resource settings: sessions=4 pool=8w/12288MB share=2w/3072MB timeout=30m0s (stored=0 env=1)
//
// share is the default profile; a rule that is off prints "off".
func resourceSettingsLogLine(s poolcfg.Snapshot) string {
	val := func(key string) string {
		v, _ := s.Value(key)
		return v.Effective
	}
	unit := func(v, suffix string) string {
		if v == "off" {
			return v
		}
		return v + suffix
	}
	stored, env := 0, 0
	for _, v := range s.Values {
		switch v.Source {
		case poolcfg.SourceStored:
			stored++
		case poolcfg.SourceEnv:
			env++
		}
	}
	return fmt.Sprintf("resource settings: sessions=%s pool=%s/%s share=%s/%s timeout=%s (stored=%d env=%d)",
		val(poolcfg.KeySessionsMax),
		unit(val(poolcfg.KeyPoolWorkers), "w"), unit(val(poolcfg.KeyPoolMemMB), "MB"),
		unit(val(poolcfg.ProfileWorkersKey(poolcfg.KindDefault)), "w"),
		unit(val(poolcfg.ProfileMemKey(poolcfg.KindDefault)), "MB"),
		val(poolcfg.KeyCmdTimeout), stored, env)
}
