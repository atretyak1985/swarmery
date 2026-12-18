# SUMMARY — 2026-09-18-agent-memory-layers

Plan: *Agent memory layers — close the gaps between what swarmery remembers and what it uses.*
Repo: `/Volumes/Work/swarmery`. Spec: `spec.md` (SC-1…SC-9, all ticked with evidence).

## Objective, in one paragraph

swarmery recorded a great deal — SQLite telemetry, delegation ledgers, handoff briefs, retro
lessons — but three links were missing: what happened last session never reached the next one,
nothing forgot on a schedule, and a learned lesson could only become a procedure through a
one-file agent rewrite. This plan closed those links, and along the way measured (rather than
assumed) whether headless runs in worktrees start with the project's memory.

## What shipped, per phase

| # | Phase | Where it landed | Outcome |
|---|---|---|---|
| 1 | Session context bridge | `main` — #348 / `665284e` | 4/5 criteria; the NEXT.md half is unobserved (no `NEXT.md` exists anywhere yet) |
| 2 | Retention on a schedule | `main` — #348 | 6/6. Also fixed a pre-existing `rollupInsert` NOT NULL bug: retention had **never** successfully pruned |
| 3 | Memory consolidation | `main` — #348 | 6/6, deterministic and operator-gated, always via a backup |
| 4 | Lesson dedup and R11 | `main` — #348 | 6/6; lessons gained `norm_title`, R11 fires at ≥3 tasks |
| 5 | Improve loop skill scope | `swarm/plan-530` — `f1ecdd9` | 6/6 |
| 6 | Worktree memory parity | `swarm/plan-530` — `9e850af` | 5/5 |
| 7 | Quality gate | `swarm/plan-530` — `aaeb4af` | 3/5; criteria 4 and 5 DEFERRED, see below |

**Phase 5** widened the retro improve loop by exactly one target shape: an R11 recommendation — a
lesson the fleet re-learned across ≥3 tasks — can now become a proposed edit to a
`plugins/*/skills/*/SKILL.md`, under every gate that already protects agent rewrites. Migration
`0074` added `target_kind`/`target_path` and the `needs_target` status and re-keyed the one-open
index; `internal/improve/{skill,target}.go` carry the skill bundle, routing and pack-aware semver
bump. It also closed a real **path-scope bypass** that predated the plan: `parseNumstat` split
`git diff --numstat` on whitespace, so a changed path containing a space truncated to its last
token and could read as the target file — the gate that is supposed to stop an LLM-authored diff
from touching arbitrary repo files. It now splits on TAB.

**Phase 6** answered its empirical question and then found a live defect doing so. The answer:
Claude Code resolves auto-memory to the **canonical** project natively inside a git worktree
(canonical `-Volumes-Work-swarmery`, worktree
`-Users-dev--swarmery-worktrees--Volumes-Work-swarmery-plan-530`), so `linkMemory` stays
`false` and the link helpers ship dormant and fully tested. The defect: the real
`~/.claude/projects` encoding maps `.` → `-` as well as `/` → `-`, proven by a test that re-derives
39/39 real slug directories — but `memconsolidate.AutoMemoryDir` and the dashboard's Memory page
built that path with `ingest.SlugForPath`, which maps only `/`. **Any project whose path contains a
dot resolved to a directory that does not exist**, so advisor rule R10 concluded it had no
auto-memory and never proposed consolidation, and the Memory page showed an empty auto-memory
root — silently, in both cases. A new stdlib-only leaf package `internal/claudeproj` is now the
single authority; `ingest.SlugForPath` is deliberately unchanged, because it fills the
`projects.slug` DB column that project identity depends on, and a named test now says so.

## Verification (phase 7, re-run by the controller, not taken from any agent)

- **Marketplace** — 20 JSON manifests parse; `bash -n` over 81 scripts silent; `shellcheck -S error`
  silent; **24/24** `scripts/tests/*.test.sh` pass; `scan-flavor.sh` → `✓ clean`.
- **Control plane** — `go vet ./...` clean; the 9 named packages all `ok`; `go build ./cmd/swarmery/`
  green; `npx tsc --noEmit` clean; `npm run build` green; **gated coverage 82.3%** vs the 70.0%
  CI floor.
- **Versions** — `plugins/core/.claude-plugin/plugin.json` == `.claude-plugin/marketplace.json`
  `metadata.version`, at `3.5.0` when the gates ran and at **`3.5.1`** after the statusline fix
  below. Phases 5–6 touch no file under `plugins/**`; only that follow-up fix does, which is why it
  carries the bump.
- **Live daemon (read-only probes only)** — `GET /api/handoffs/latest?cwd=…` → **200**; the daemon
  log carries real `retention prune:` lines including
  `sessions=209 turns=35923 events=45698 file_changes=4762 rollups=99`.

### Two failures the gate agent reported, and what they actually were

`go test -coverprofile ./...` exited 1 with `runcore/TestStart_KillsDescendantTree` and
`systemspawn/TestRunReportsATimeoutAsSuch` failing. Neither is this plan's:

- Both passed on re-run — individually, `-count=5`, together, and in a second full-suite run.
- A `git archive` snapshot of `main` run outside this branch reproduced
  `TestRunReportsATimeoutAsSuch` failing there too. **Pre-existing flake, confirmed on `main`.**
- The second full-suite run's exit 1 had no test failure at all: it was
  `go: no such tool "covdata"` on the `./web` package — a **gap in this machine's Go 1.25.0
  toolchain install** (`$(go env GOROOT)/pkg/tool/darwin_arm64/covdata` is absent), not a repo
  defect, and `web` is excluded from the coverage gate anyway.

So the gate agent's `CONTROLPLANE: FAIL` is overridden on evidence, not waved through — the
attribution is recorded in the run ledger with the commands that established it.

## One more fix, after the final whole-branch review

The final review found the slug-unification claim was still false in a shipped file:
`plugins/core/statusline/statusline.sh` built `~/.claude/projects/<slug>/memory` with
`tr '/' '-'` — the very defect phase 6 fixed in the Go readers — so on any project path
containing a dot the statusline's `Memories` counter silently read 0 forever. Commit `aaeb4af`
fixes it (`tr '/.' '--'`), adds a hermetic regression test that seeds BOTH candidate directories
so a revert reads "7 vs 3" rather than an ambiguous 0, corrects two docs that asserted the
`/`-only rule, and bumps core **3.5.0 → 3.5.1** with `marketplace.json` `metadata.version`
mirrored. `web/src/lib/projectSlug.ts` was a COMMENT-only fix: it consumes `projects.slug`, the DB
slug, which is deliberately `/`-only.

Final review verdict on the branch: **SPEC PASS / QUALITY PASS, safe to land as-is.**

## Deferred — what a human still has to do

1. **Re-install the live daemon.** `make install` was deliberately NOT run: it swaps the
   operator's launchd-managed binary, and this was an unattended headless run. The live daemon
   currently carries phases 1–4 (installed 2026-09-19); phases 5–6 are committed on
   `swarm/plan-530` and not installed. Phase 7 criterion 4 stays unticked for that reason, even
   though both of its observable halves (route `200`, `retention prune:` in the log) check out.
2. **The bridge is not reaching real sessions yet.** The installed plugin cache's newest `core` is
   **`3.2.3`**, while `session-context-bridge.sh` ships in **`3.5.0`** (on `main` since #348; `3.5.1` after the fix below). A
   fresh session therefore shows no bridge block — not because the hook is broken (running it
   directly against the live daemon produced a real handoff brief for this very run) but because
   it is not installed. Run `/plugin update` or `scripts/sync-cache.sh`. Phase 7 criterion 5 and
   phase 1 criterion 4 stay unticked until then.
3. **Land phases 5–6 plus the statusline fix.** Three commits on `swarm/plan-530` (`f1ecdd9`,
   `9e850af`, `aaeb4af`), reviewed clean, no push or PR made by this run. Migration `0074` is the
   next free slot as of `00c372f` — if another branch takes it first, `migrate.go` refuses to start
   with a clear message, so it is a renumber, not a data risk. Note the third commit touches
   `plugins/**`, so `/plugin update` (or `scripts/sync-cache.sh`) is needed for it to reach
   sessions — the same action that unblocks item 2.
4. **`NEXT.md` has never existed.** Zero files anywhere under the workspace. Until the landing
   ritual actually writes one, the bridge's NEXT.md half is untested against real data.
5. **`worktree.projectsDir()` ignores `--claude-dir`.** It resolves `<home>/.claude/projects` via
   `os.UserHomeDir` while every other reader honours `memconsolidate.SetClaudeDir`. Harmless while
   `linkMemory=false`; whoever flips that const must fix this first. Recorded in phase 6's
   Completion Report.
6. **No operator "pick a skill" affordance** for a `needs_target` proposal — no API can set
   `target_path`, so the control would be dead. The UI copy and `docs/retro.md` now both say
   plainly that dismissing is the only transition it has.
7. **The two dated `graphify-out/2026-07-*/` snapshot dirs (20 MB)** still have no documented
   owner — reported by phase 2's dry-run inventory, never deleted. Unchanged by this run.
8. **Three review follow-ups left open by design.** (a) `internal/improve/resolver.go` wraps
   infrastructure failures (`git ls-tree`/`git show`) as `ErrSkillNotFound`, so a transient git
   fault lands a `needs_target` row whose only transition is Dismiss instead of a retriable
   `failed` one. (b) `internal/worktree/memory_test.go`'s ground-truth test reads the developer's
   real `~/.claude/projects` and only skips when that directory is absent — never true on a
   swarmery machine — so it is non-hermetic inside `go test ./...`. (c) No UI caller exists for
   `POST /api/retro/recommendations/{id}/improve`, so the R11 → skill route is curl-only; the
   deferral in phase 5 covered the target *picker*, not the trigger.
9. **Two flaky tests** (`runcore/TestStart_KillsDescendantTree`,
   `systemspawn/TestRunReportsATimeoutAsSuch`) will keep reddening CI intermittently, and the
   local `covdata` toolchain gap makes `go test -coverprofile ./...` unrunnable on this machine.
   Neither is in this plan's scope.

## How this run was executed

Headless `claude -p` controller in the worktree
`/Users/dev/.swarmery/worktrees/-Volumes-Work-swarmery/plan-530`, branch
`swarm/plan-530`, base `00c372f`, route **S** (sequential). Every phase went implement → review →
fix → **re-review**; the controller re-ran each acceptance command itself in the reconciled tree
rather than trusting an executor's report. Both review rounds that mattered caught something real:
phase 5's round-1 review found the numstat path-scope bypass, and phase 6's found both a probe
that could manufacture its own verdict and the slug-encoder divergence above.

Recurring friction worth fixing in the harness, not in this plan: every executor was force-isolated
into its own `agent-*` worktree, and **three of five landed at the wrong base commit** (`00c372f`
instead of the phase's parent), so each had to re-import the prior phase's work by rsync before it
could start. Reconciliation was by file copy with `diff -rq` verification every time. Executors also
hit the 120-turn limit on two phases and had to be resumed. Full account in `logs/run-ledger.md`;
per-phase detail in each phase doc's `## Completion Report` and in `reports/`.
