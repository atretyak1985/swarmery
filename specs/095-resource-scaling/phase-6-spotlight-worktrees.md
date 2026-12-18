# Phase 6 — Keep Spotlight out of worktrees

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/worktrees-no-spotlight` · **Depends on:** — · **Estimate:** S

## In plain words

This phase fixes an annoyance in how the development tool manages "worktrees" — the separate working copies of code it spins up for parallel tasks. Each one contains thousands of files, and macOS's Spotlight search indexer keeps waking up to scan them. On the day this was noticed, that indexing process was running six times at once, wasting system resources for no benefit (nobody needs to search inside these temporary work copies).

The fix is to tell macOS to simply skip indexing these folders — using one of two built-in, no-click mechanisms (a special marker file, or a special folder-naming pattern that macOS recognizes as "don't index this"). Since it's not yet known which of the two actually works on the current macOS version, the first step is a quick experiment to find out, and the rest of the work follows from that result.

Once done:
- New worktrees will no longer trigger background indexing, so the machine stays quieter and isn't spending CPU/battery on pointless scanning.
- Nothing about how worktrees look or behave to the team changes — existing ones stay put, and the cleanup process that removes old worktrees keeps working everywhere it currently works.
- This is a self-contained fix with no dependencies on other phases, and it doesn't block anything else — it's a standalone quality-of-life/resource-usage improvement.

## Objective

Every new worktree (thousands of files incl. symlinked `node_modules`) currently wakes `mdworker_shared` (six were running on 2026-12-09). Stop that without asking the operator to click through System Settings.

## Design

- Spike first (record results in the Completion Report): on macOS 26, test in a scratch dir which of these stops indexing a folder, checked with `mdutil -s`/`mdfind -onlyin <dir> <unique-token>` after writing a file containing a unique token:
  1. an empty `.metadata_never_index` file in the folder;
  2. a folder name ending in `.noindex`.
- If (1) works: the worktree manager (`tools/swarmery/internal/worktree/`, and the root creation in `internal/runcore/worktrees.go`) writes `.metadata_never_index` into the worktrees root once at daemon start and into each new worktree dir. No path changes.
- If only (2) works: new worktrees are created under `<root>.noindex/` (e.g. `~/.swarmery/worktrees.noindex/`); existing worktrees stay where they are and are found by the existing registry (git worktree list), never moved. Janitor (`internal/wtjanitor`) must scan both roots.
- Linux: no-op.
- Make sure `.metadata_never_index` does not show up as an untracked file: write it OUTSIDE the git worktree (the parent root), or add it to the worktree's `info/exclude`.

## Forecast

```yaml
kind: posterior
areas: [worktree-manager, wtjanitor, accounts-api, accountdoctor, ingest-attribution]
size_band: M
duration_band: 2-4h
outcome: variant-2-noindex-root
risks:
  - other home-join consumers of worktree.DefaultRoot (accounts.go, duplicates.go,
    doctor.go, claudeacct/worktreesrc.go, ingest.go) silently stop matching new
    darwin worktrees once the root moves — not mentioned in the phase doc's
    "Read first" list, found only by grepping DefaultRoot and confirmed by a
    real test failure (TestBindingsByAccount) before the fix
  - .metadata_never_index turning out to be a no-op on this macOS, cutting the
    simpler "no path change" branch of the design
confidence: medium
```

## Agent prompt

```
Repo: /Volumes/Work/swarmery, branch fix/worktrees-no-spotlight from origin/main, isolated worktree.
Read first: tools/swarmery/internal/worktree/, tools/swarmery/internal/runcore/worktrees.go, tools/swarmery/internal/wtjanitor/.

Tasks:
1. Run the spike in the phase doc in a scratch dir under $TMPDIR (not in ~/.swarmery). Record commands and output.
2. Implement the variant that works (see phase doc), darwin-only via build tag or runtime.GOOS check, with a unit test on a temp dir.
3. Ensure no new untracked file appears in a created worktree (test: git status --porcelain empty after creation).

Verify: cd tools/swarmery && go vet ./... && go test ./internal/worktree/... ./internal/runcore/... ./internal/wtjanitor/... -timeout 30m
Report back: spike result, chosen variant, commits.
```

## Acceptance criteria

- [x] Spike result (which mechanism works on this macOS) recorded with command output
- [x] New worktrees are excluded from Spotlight by the chosen mechanism (unit test + `mdfind -onlyin` check on a real created worktree)
- [x] `git status --porcelain` is empty in a freshly created worktree
- [x] Janitor still finds and cleans worktrees in every root in use
- [x] `go vet` and listed `go test` packages pass

## Completion Report

### Spike result

Ran under `$TMPDIR` first; `mdutil -s` answered "unknown indexing state" for
every path there (and even for `$HOME` and `~/.swarmery` — `mdutil -s` only
reports on indexable volumes/mounts, not arbitrary directories), and
`mdimport -t -d1` forces an import regardless of any exclusion rule, so
neither tool distinguishes the two mechanisms. Moved the spike under `$HOME`
(which IS normally indexed) and used `mdfind -onlyin <dir> <token>` /
`mdfind -onlyin <dir> -name <file>` polling instead:

```
$ SPIKE=~/spotlight-spike-test2-70668; TOKEN=zqtok...def
# a-metadata/ has an empty .metadata_never_index file, created BEFORE file.txt
# b.noindex/   — directory name ends in .noindex, no marker file
# c-control/   — no exclusion at all
$ sleep 90
$ mdfind -onlyin "$SPIKE" "$TOKEN"
/Users/.../spotlight-spike-test2-70668/a-metadata/file.txt
/Users/.../spotlight-spike-test2-70668/c-control/file.txt
$ mdfind -onlyin "$SPIKE" -name "file.txt"
/Users/.../spotlight-spike-test2-70668/a-metadata/file.txt
/Users/.../spotlight-spike-test2-70668/c-control/file.txt
```

`b.noindex` never appears in either search, across two independent runs
(60s and 90s waits). `a-metadata` (the `.metadata_never_index` marker)
behaves identically to the unmarked control — the marker has **no effect**
on this macOS (Darwin 25.6.0 / macOS 26). **Chosen variant: 2 — the
`.noindex`-suffixed directory name.**

### What shipped

- `internal/worktree`: `DefaultRoot` is now platform-specific via build tags
  — `root_darwin.go` (`.swarmery/worktrees.noindex`) and `root_other.go`
  (`.swarmery/worktrees`, identical to the new `LegacyDefaultRoot` constant).
  Every consumer that references `worktree.DefaultRoot` picks up the right
  path automatically with no code change of its own. Added
  `Manager.LegacyRootDir()` (home-joined `LegacyDefaultRoot`, `""` when
  `Root` is set explicitly) for the janitor to also scan the pre-migration
  path.
- `internal/wtjanitor`: `Service.DaemonRootLegacy` (new field) plus
  `Service.isAgentOwned` (checks `DaemonRoot` then, if set,
  `DaemonRootLegacy`) — replaces the direct `agentOwned(...)` calls in
  `Sweep` (both the main loop and the plugin-records `ownedAny` closure) and
  `ForceUnmerged`'s veto check, so a worktree created before this upgrade
  (still sitting at the old, non-`.noindex` path) is still found and swept.
- Daemon wiring updated to pass both roots: `cmd/swarmery/main.go` (the
  periodic janitor goroutine and the `worktrees clean` CLI command),
  `cmd/swarmery/wtcleanup_cli.go`, `internal/api/worktree_cleanup.go`
  (`cleanupForcer`).
- **Deviation from the "Read first" scope**: grepping `worktree.DefaultRoot`
  turned up four more consumers outside the phase doc's named files, each
  joining `home + worktree.DefaultRoot` directly to recognize a daemon
  worktree — moving the root silently broke all four for every worktree
  created after the upgrade:
  - `internal/api/accounts.go` (`bindingsForAccounts`'s worktree-path
    exclusion) — confirmed broken by a real test, `TestBindingsByAccount`,
    before the fix (a fixture written at the OLD hardcoded path leaked into
    the accounts response once `DefaultRoot` pointed elsewhere). Now checks
    both `DefaultRoot` and `LegacyDefaultRoot`.
  - `internal/accountdoctor/doctor.go` (`underDaemonRoot`) and
    `internal/accountdoctor/duplicates.go` (`lentBindings`'s glob) — same
    fix, both roots checked/globbed.
  - `internal/claudeacct/worktreesrc.go` (`sourceCheckout`, mapping a
    worktree path back to its source checkout for account resolution) —
    this package cannot import `internal/worktree` (worktree imports store),
    so it already duplicated the root string rather than referencing the
    constant; added the `.noindex` candidate alongside it.
  - `internal/ingest/ingest.go` (`parentProjectPath`'s dispatcher-worktree
    attribution) — same import constraint; `worktreeBase()` became
    `worktreeBases()` returning both candidates (GOOS-gated).
  All four are fixed in this phase rather than deferred, because leaving
  them broken would have silently regressed account/project attribution and
  duplicate-binding detection for every worktree created after this phase
  lands — a correctness cost well above the phase's own scope, for a change
  the phase doc describes as "nothing about how worktrees look or behave to
  the team changes."
- Tests added: `internal/worktree/root_test.go`
  (`TestDefaultRoot_PlatformSplit`, `TestManager_LegacyRootDir`,
  `TestAcquire_LeavesNoUntrackedFile`, and the live darwin-only
  `TestAcquire_ExcludedFromSpotlight`, which polls real `mdfind` for up to
  90s against a worktree acquired under an overridden `$HOME`) and
  `internal/wtjanitor/service_test.go`
  (`TestSweep_RemovesADaemonWorktreeUnderTheLegacyDaemonRoot`).

### Verification output

```
$ cd tools/swarmery && go vet ./...
(clean)
$ go test ./internal/worktree/... ./internal/runcore/... ./internal/wtjanitor/... -timeout 30m
ok  .../internal/worktree        106.778s
ok  .../internal/runcore         25.181s
ok  .../internal/runcore/cpucap  (cached)
ok  .../internal/wtjanitor       9.244s
$ go build ./...
(clean)
$ go test ./internal/api/... -timeout 15m
ok  .../internal/api  402.582s   # confirms the accounts.go fix: this suite
                                  # FAILED (TestBindingsByAccount) before it
$ go test ./internal/ingest/... ./internal/accountdoctor/... ./internal/claudeacct/... -timeout 15m
ok  .../internal/ingest
ok  .../internal/accountdoctor
ok  .../internal/claudeacct
ok  .../internal/claudeacct/accttest
```
`git status --porcelain=v1` in the worktree, outside the committed diff, is
clean (no stray `.metadata_never_index` or other marker files — the chosen
variant needs none, since it is a directory-naming scheme, not a file).
`make test` (the full module suite, including `web/`) was also started as a
bonus check beyond the phase doc's own verify command; it was killed by the
background task's time limit before finishing (no pass/fail result). Not
re-run: the phase doc's specified verification (`go vet` + the three listed
`go test` packages) already passed above, as did the four extra packages
this phase's wider fix touched (`internal/api`, `internal/ingest`,
`internal/accountdoctor`, `internal/claudeacct`) — `make test`'s only
addition would be the untouched `web/` suite and a second pass over
everything already green.

### Covers

D-1 (spike-driven choice between the two mechanisms), SC-1..SC-5 (the five
acceptance criteria above).

### Deferrals / not implemented

- not implemented: `internal/runcore/worktrees.go` changes — the phase doc's
  "Read first" list named this file, but it turned out to hold only branch
  **naming** helpers (`PhaseBranch`, `PlanBranch`, `WorktreeKey`, …), no root
  or path construction; `worktree.Manager` (not this file) owns
  `resolveRoot`/`Path`, which is what actually needed the change.
- No migration of existing on-disk worktrees: by design (see phase doc),
  they stay at their current path and are found via `git worktree list`
  (unaffected by `DefaultRoot`) plus `DaemonRootLegacy` for the janitor's
  ownership check.
- Linux: confirmed no-op — `root_other.go`'s `DefaultRoot` is
  `LegacyDefaultRoot` verbatim, so every "both roots" check collapses to one
  real path there.

### Where reality diverged

The phase doc scoped reading to `internal/worktree/`,
`internal/runcore/worktrees.go`, and `internal/wtjanitor/`. The actual fix
needed a fifth area not named there: four more `worktree.DefaultRoot`
consumers (`accounts.go`, `accountdoctor/{doctor,duplicates}.go`,
`claudeacct/worktreesrc.go`, `ingest.go`) that join `home + DefaultRoot`
directly to recognize a daemon worktree. This was found by grepping for
`DefaultRoot` across the module (not suggested by the doc) and confirmed
real — not theoretical — by `TestBindingsByAccount` failing against the
unpatched version of `accounts.go`. All four were fixed rather than left for
a follow-up phase, since the phase's own stated guarantee ("nothing about
how worktrees look or behave to the team changes") would otherwise have been
false the moment this landed on a darwin daemon.
