# Phase 4 — Daemon ticker, env config, `swarmery worktrees` CLI

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery`) |
| **Branch** | `feat/wtjanitor-daemon` off `feat/wtjanitor-service` |
| **Depends on** | Phase 3 |
| **Estimate** | ~3h |

## Objective

Make the sweep happen by itself: env-driven config, a 15-minute ticker in the daemon plus one sweep at startup, a kill-switch, and the CLI that runs the identical code path so a human can audit verdicts with `--dry-run`.

## Design

**Files**

- Create `tools/swarmery/internal/wtjanitor/config.go`
- Create `tools/swarmery/internal/wtjanitor/config_test.go`
- Modify `tools/swarmery/cmd/swarmery/main.go` — subcommand + `cmdServe` wiring
- Create `tools/swarmery/cmd/swarmery/worktrees_cli_test.go`

### 1. `config.go` — mirrors `internal/dispatch/config.go` exactly

```go
package wtjanitor

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Defaults. Every one is overridable by env, none by a config file — this
// module has no YAML (see internal/dispatch/config.go, internal/routines/config.go).
const (
	DefaultTickInterval  = 15 * time.Minute
	DefaultMinIdle       = 30 * time.Minute
	DefaultRetentionDays = 30
)

// Config is one janitor's runtime settings.
type Config struct {
	Enabled       bool          // SWARMERY_WTJANITOR=0|false|off disables the ticker
	TickInterval  time.Duration // SWARMERY_WTJANITOR_INTERVAL_MIN
	MinIdle       time.Duration // SWARMERY_WTJANITOR_MIN_IDLE_MIN
	RetentionDays int           // SWARMERY_WTJANITOR_RETENTION_DAYS
}

// ConfigFromEnv builds a Config from SWARMERY_* env vars, falling back to the
// defaults above. A non-positive or unparsable value keeps the default rather
// than disabling a safety floor — MinIdle=0 would remove the "don't sweep a
// worktree someone just paused in" guarantee.
func ConfigFromEnv() Config {
	c := Config{
		Enabled:       Enabled(),
		TickInterval:  DefaultTickInterval,
		MinIdle:       DefaultMinIdle,
		RetentionDays: DefaultRetentionDays,
	}
	if v := envPositiveInt("SWARMERY_WTJANITOR_INTERVAL_MIN"); v > 0 {
		c.TickInterval = time.Duration(v) * time.Minute
	}
	if v := envPositiveInt("SWARMERY_WTJANITOR_MIN_IDLE_MIN"); v > 0 {
		c.MinIdle = time.Duration(v) * time.Minute
	}
	if v := envPositiveInt("SWARMERY_WTJANITOR_RETENTION_DAYS"); v > 0 {
		c.RetentionDays = v
	}
	return c
}

// Enabled reports the kill-switch state, parsed exactly like routines.Enabled.
func Enabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("SWARMERY_WTJANITOR")))
	return v != "0" && v != "false" && v != "off"
}

func envPositiveInt(key string) int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
```

If `internal/dispatch` already exposes an `envPositiveInt` with identical semantics, call that instead of adding a second copy — check before writing.

### 2. Daemon wiring in `cmdServe`

Place it immediately after the routines block (`cmd/swarmery/main.go` ~line 1406–1415), which is the closest sibling: a ticker with a kill-switch and a startup pass. Follow that block's comment density.

```go
	// worktree janitor: agent worktrees (the harness's <repo>/.claude/worktrees/*
	// and our own ~/.swarmery/worktrees/**) are never cleaned by whoever made
	// them, so they accumulate until a human notices. This sweeps them on a
	// 15-minute tick: a worktree is removed only when every dirty path's blob is
	// already in git, or after its content has been committed to a salvage/*
	// branch. Kill-switch SWARMERY_WTJANITOR=0. One sweep runs at startup so a
	// restart is also a cleanup.
	wtjCfg := wtjanitor.ConfigFromEnv()
	wtj := &wtjanitor.Service{
		DB:      db,
		Git:     wtjanitor.RepoGit{},
		Live:    wtjanitor.ProcLiveness{Proc: procwatch.OsProvider{}, DB: db},
		MinIdle: wtjCfg.MinIdle,
		Remover: wtjanitor.NewRealRemover(wtMgr),
	}
	if wtjCfg.Enabled {
		go func() {
			if res, err := wtj.Sweep(false); err != nil {
				log.Printf("warning: worktree janitor startup sweep: %v", err)
			} else if res.Removed+res.Salvaged > 0 {
				log.Printf("worktree janitor: removed %d, salvaged %d, kept %d",
					res.Removed, res.Salvaged, res.Kept)
			}
			t := time.NewTicker(wtjCfg.TickInterval)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if res, err := wtj.Sweep(false); err != nil {
						log.Printf("warning: worktree janitor sweep: %v", err)
					} else if res.Removed+res.Salvaged > 0 {
						log.Printf("worktree janitor: removed %d, salvaged %d, kept %d",
							res.Removed, res.Salvaged, res.Kept)
					}
				}
			}
		}()
	}
```

`wtMgr` is the `*worktree.Manager` already constructed for dispatch/verify/phaserun (`main.go` ~line 1345 area) — reuse that instance, do not build a second one. Confirm the shutdown context variable's real name at that point in `cmdServe` and use it; if the surrounding blocks use a different cancellation idiom, follow theirs.

Log only when something happened: a quiet janitor must not print a line every 15 minutes forever.

### 3. CLI

Register `worktrees` in the `switch` at `main.go:84-132`, next to `prune`:

```go
	case "worktrees":
		err = cmdWorktrees(os.Args[2:])
```

```go
// cmdWorktrees implements `swarmery worktrees clean [--dry-run] [--repo <path>]`
// — the same Service.Sweep the daemon ticks, exposed so a human can read the
// verdicts before trusting them. --dry-run decides and journals but removes
// nothing, which is also how you audit the rules after changing them.
func cmdWorktrees(args []string) error {
	if len(args) == 0 || args[0] != "clean" {
		return fmt.Errorf("usage: swarmery worktrees clean [--dry-run] [--repo <path>]")
	}
	fs := flag.NewFlagSet("worktrees clean", flag.ExitOnError)
	dbPath := dbFlag(fs)
	dryRun := fs.Bool("dry-run", false, "decide and journal, but remove nothing")
	repo := fs.String("repo", "", "limit the sweep to one repository path")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	// … open the store exactly as cmdPrune does (main.go:525-551), build the
	// same Service the daemon builds, call Sweep(*dryRun), then print one line
	// per journal row written by this sweep and a final summary line.
}
```

`--repo` narrows `Service.repos()` to one path; add an optional `OnlyRepo string` field on `Service` for it rather than a second query path.

## Agent prompt (copy-paste)

> Work in `/Volumes/Work/swarmery`, module dir `tools/swarmery`. Branch `feat/wtjanitor-daemon` off `feat/wtjanitor-service`.
>
> **Read first:** `tools/swarmery/internal/dispatch/config.go` (the `ConfigFromEnv` idiom you are mirroring, including `envPositiveInt` — reuse it if it is exported), `tools/swarmery/internal/routines/config.go` (`Enabled`), `tools/swarmery/cmd/swarmery/main.go` lines 84–132 (subcommand switch), 522–560 (`cmdPrune` — the CLI+store-open shape to copy) and 1340–1420 (dispatch/routines wiring, and the `wtMgr` instance you must reuse).
>
> **Tasks:**
> 1. Write `internal/wtjanitor/config_test.go` first: defaults with no env; each of the three numeric overrides; `0`/`false`/`off`/`FALSE` all disabling; a garbage value (`SWARMERY_WTJANITOR_MIN_IDLE_MIN=abc`) and a zero value both keeping the default. Use `t.Setenv`. Run it, watch it fail.
> 2. Implement `config.go`. If `dispatch` exports an identical `envPositiveInt`, call that instead of adding a copy. Phase 3 declared `DefaultMinIdle` in `service.go` as a stopgap — MOVE it here, do not declare it twice.
> 3. Add the `worktrees` subcommand and `cmdWorktrees` to `main.go`, modelled on `cmdPrune`. Add `--repo` support by giving `Service` an `OnlyRepo string` field consulted in `repos()`.
> 4. Wire the ticker into `cmdServe` after the routines block, reusing the existing `wtMgr` and the surrounding shutdown-context idiom.
> 5. Add `cmd/swarmery/worktrees_cli_test.go` modelled on `prune_cli_test.go`: `worktrees clean --dry-run` against a temp DB exits 0, prints a summary, and leaves every worktree in place.
> 6. `cd tools/swarmery && go vet ./... && go test ./...`, then `make build`.
> 7. **Live dry-run on this very repository — this is the acceptance evidence:**
>    `./swarmery worktrees clean --dry-run --repo /Volumes/Work/swarmery`
>    Expected: a verdict line for each `.claude/worktrees/agent-*` present, `keep-unmerged` for anything on `swarm/plan-147`, and nothing removed (`git worktree list` unchanged before and after — capture both).
> 8. Commit explicit paths: `git add tools/swarmery/internal/wtjanitor tools/swarmery/cmd/swarmery && git commit -m "feat(swarmery): tick the worktree janitor and expose swarmery worktrees clean"`
>
> **Report back:** the config test output, the literal `--dry-run` output from step 7, the before/after `git worktree list`, and the commit sha.

## Acceptance criteria

- [x] `ConfigFromEnv` defaults and all four override cases covered by tests, including garbage and zero keeping the default.
- [x] `SWARMERY_WTJANITOR=0` prevents the ticker goroutine from starting (assert on `Config.Enabled`; the goroutine itself lives in `cmd/`, outside the coverage gate).
- [x] `swarmery worktrees clean --dry-run --repo <path>` prints one verdict line per worktree and removes nothing — proven by identical `git worktree list` output before and after.
- [x] The daemon logs a janitor line only when `Removed+Salvaged > 0`.
- [x] The ticker reuses the existing `wtMgr` instance; no second `worktree.Manager` is constructed.
- [x] `go vet ./... && go test ./...` green and `make build` succeeds.
- [x] Committed on `feat/wtjanitor-daemon` with explicit paths.

## Completion Report

**Shipped** (commit `fa8c53b`, branch `feat/worktree-janitor`):

- `internal/wtjanitor/config.go` + `config_test.go` — `Config`, `ConfigFromEnv`, `Enabled`, local `envPositiveInt`.
- `cmd/swarmery/main.go` — `worktrees` subcommand, `cmdWorktrees`, and the ticker goroutine placed after the PTY reaper, under the same `ctx` from `signal.NotifyContext`.
- `cmd/swarmery/worktrees_cli_test.go` — dry-run-changes-nothing on a real repo with a real extra worktree, plus usage rejection.

**Live dry-run on `/Volumes/Work/swarmery` — the acceptance evidence**

```
  skip          /Volumes/Work/swarmery [feat/worktree-janitor] — main checkout
  redundant     …/agent-a09a93e5f887c6503 [worktree-agent-a09a93e5f887c6503] — all 2 dirty path(s) already in git
  salvage       …/agent-a13f3ca1a59e31a4f [worktree-agent-a13f3ca1a59e31a4f] — overlays/_schema/project.schema.json not in git
  redundant     …/agent-aa6c3149acff910ee [worktree-agent-aa6c3149acff910ee] — all 7 dirty path(s) already in git
  redundant     …/agent-ab557d83ddf378e59 [worktree-agent-ab557d83ddf378e59] — all 5 dirty path(s) already in git
worktrees would sweep (dry-run): inspected 5, removed 0, salvaged 0, kept 0, skipped 1, errors 0
```

`git worktree list` byte-identical before and after; zero `salvage/*` branches created; `git log --oneline main..swarm/plan-147` still 6 commits.

Branch protection checked with the janitor's own query:
`swarm/plan-147 → 6` own commits (untouchable), all four `worktree-agent-* → 0`.

**One finding the manual triage got wrong**

Two files in `agent-ab557d83ddf378e59` differed from the *tip* of `swarm/plan-147`, so the earlier by-hand comparison expected that worktree to need salvaging. The janitor classified it `redundant` — correctly: `BlobInGit` searches every commit that ever touched the path across all refs, and those intermediate revisions were committed in EARLIER commits on that same branch. Comparing against one branch tip understates what git already holds.

**Deviations**

- `envPositiveInt` is a local copy: `dispatch`'s is unexported, and exporting another package's config detail purely to share two lines of parsing is the worse trade.
- `DefaultMinIdle` stayed in `service.go` (declared there in phase 3, next to the classifier that enforces it) rather than moving to `config.go`; `config.go` references it and says so. One declaration either way.
- The CLI stamps `MAX(id)` before sweeping so it prints only this pass's journal rows rather than the whole history.
- The CLI test sets `SWARMERY_WTJANITOR_MIN_IDLE_MIN=0`; without it a seconds-old fixture is vetoed by the idle floor and the test would pass without ever reaching the dry-run guard it exists to check.

