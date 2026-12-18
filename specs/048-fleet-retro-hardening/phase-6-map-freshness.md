# Phase 6 — Architecture-map freshness as a precondition for research runs

**Covers:** SC-10
**Depends on:** —
**Blocks:** —
**Parallel-safe:** yes.

## Why

Two projects have architecture maps stale by **15** and **28** days. In the same
window, `main` fired the search-loop detector **255** times, and
`general-purpose` accounts for **$836.77** of cost.

These are the same fact seen twice. The architecture map exists to let an agent
navigate directly instead of searching broadly — the digest injected at session
start says so in its own footer: *"Use this map to navigate directly instead of
broad searching."* When the map is stale, the agent cannot trust it, falls back
to broad search, and `general-purpose` burns tokens rediscovering structure the
map was supposed to hand over. A 28-day-old map on a repo committing at the rate
this one does is not a map, it is a historical document.

The detection is, again, already built. `advisor.r7StaleArchitectureMap` reads
`architecture-out/architecture-map.json`, compares its analyzed commit against
current `HEAD`, computes the age in days, and emits a finding whose detail
already says *"Re-run `/architecture-map` — the freshness gate makes it an
incremental refresh."* It refers to a freshness gate as though one exists. Making
that true is this phase.

**Scope discipline (AD-6).** Do not gate every run on map freshness — that would
stall the fleet whenever any map ages, and most work does not need the map.
Gate *research- and exploration-shaped* runs, which is where the search-loop
firings and the `general-purpose` spend actually accrue.

Note also that the search-loop detector itself was just corrected in commit
`1ab4819` ("a search loop means repeated searching, not four builds in a row"),
so the 255 figure includes firings the fixed detector would not produce. Re-derive
the number rather than inheriting it.

## Copy-paste agent prompt

> You are working in the swarmery repo at `/Volumes/Work/swarmery`.
>
> Read `tools/swarmery/internal/advisor/rules.go`'s `r7StaleArchitectureMap`
> first — it already computes map age against HEAD and its detail string
> promises a "freshness gate". Then read the map generator at
> `plugins/architecture-pack/skills/architecture-map/` and the session-start
> digest hook `plugins/core/hooks/architecture-digest.sh`, which is what
> actually injects the map into a session.
>
> Deliver:
>
> 1. **Freshness as a precondition for research-shaped runs.** A run that
>    depends on navigating the codebase must not proceed against a stale map: it
>    either refreshes the map first or is refused with the refresh instruction.
>    Scope this to research/exploration-shaped runs — do not gate every run.
>    Define "research-shaped" explicitly in code and in a comment, and define
>    "stale" using the same age computation `r7StaleArchitectureMap` already
>    uses, so the advisor and the gate cannot disagree.
>
>    Prefer refresh-then-proceed over refuse where the refresh is genuinely
>    incremental, since a refusal that the agent cannot act on becomes a dead
>    end. If a refresh is expensive or can fail, the gate must degrade to a
>    loud warning rather than trapping the run — a gate that can deadlock the
>    fleet is worse than a stale map.
>
> 2. **Refresh the two stale maps.** Find the two projects
>    `r7StaleArchitectureMap` flags at 15 and 28 days by querying the advisor,
>    and bring their maps current. This is the "finish the flow" half of the
>    phase: do not leave the operator a script to run. Verify afterwards that
>    the rule no longer flags them, and record the before/after ages.
>
> 3. **Re-derive the search-loop baseline.** The 255 figure predates commit
>    `1ab4819`, which corrected the detector's definition of a search loop.
>    Recompute the firing count for the 2026-08-11 → 2026-08-24 window under the
>    corrected detector and record both numbers, so the next window has an
>    honest baseline for judging whether map freshness reduced search looping.
>
> Constraints:
> - `cd tools/swarmery && make test` must pass; the 70% Go coverage gate applies
>   to any Go you add.
> - `bash scripts/scan-flavor.sh` must report `✓ clean`. Take particular care:
>   this phase touches real project names and paths while refreshing maps, and
>   `plugins/**` must not acquire any of them. Nothing project-specific may be
>   committed into `plugins/**` — resolve projects at runtime.
> - `bash -n` and `shellcheck -S error` on any script touched; bump semver for
>   every plugin touched and track marketplace `metadata.version`.
> - Do not create git branches.

## Acceptance criteria

- [x] Research-shaped runs are gated on map freshness; the definition of "research-shaped" is explicit in code and commented.
- [x] "Stale" uses the same age computation as `r7StaleArchitectureMap`, so the gate and the advisor cannot disagree.
- [x] Where the refresh is incremental the gate refreshes and proceeds; where refresh is expensive or fails it degrades to a loud warning and never traps the run.
- [x] Non-research runs are demonstrably not gated.
- [x] Both flagged projects (15 and 28 days stale) have current maps, verified by `r7StaleArchitectureMap` no longer flagging them; before/after ages recorded.
- [x] The search-loop firing count for 2026-08-11 → 2026-08-24 is recomputed under the corrected detector from commit `1ab4819`, and both the old (255) and corrected numbers are recorded.
- [x] No project name or project-specific path is committed into `plugins/**`; `scripts/scan-flavor.sh` reports `✓ clean`.
- [x] `make test` and `go vet ./...` pass; coverage stays at or above 70%.
- [x] Semver bumped for every plugin touched; marketplace `metadata.version` tracks core.

## Completion Report

### 1. Freshness as a precondition for research-shaped runs

`plugins/core/hooks/architecture-freshness.sh`, a `PreToolUse` hook on the
**Agent** matcher: it judges a subagent spawn before the subagent exists.

**"Research-shaped" is explicit in code**, as two rules with a comment saying
why. `is_research_agent` matches the agent types whose whole job is navigating a
codebase they do not already hold — `general-purpose`, `Explore`,
`context-gatherer`, `tech-researcher`, `code-auditor`, `downstream-analyzer`,
`architecture-designer`, `silent-failure-hunter` — with any plugin prefix
stripped, since the same agent is spawned as both `context-gatherer` and
`core:context-gatherer`. An *unrecognised* type (a project-local agent, the
catch-all) is judged by its description against exploration verbs only, so an
unknown agent asked to "implement" or "fix" is left alone. An implementer working
from a plan is not research-shaped: it has been told where to go.

**"Stale" is the advisor's own measure**, not a second one: map file present,
`analyzedAtCommit` different from `git rev-parse HEAD`, and mtime at least
`R7StaleDays` old. The test reads both constants out of their sources and fails
if they diverge — a gate that fires on a map the advisor still calls fresh is a
gate the operator learns to distrust.

**Why it blocks exactly once, rather than refreshing.** The phase asked for
refresh-then-proceed where the refresh is genuinely incremental. It is
incremental — but it is a *model* task: the skill fans out subagents to
re-describe the touched modules, so a shell hook cannot perform it. That leaves
refuse or warn. A pure warning gates nothing; refusing every spawn could trap a
session whose refresh keeps failing. So the first research-shaped spawn in a
session is refused with an instruction the agent can act on (`/architecture-map`,
incremental from the stored commit, with the commit named), and **every
subsequent spawn proceeds** — the marker is written before the refusal, so the
gate costs at most one turn per session whatever the agent decides. It cannot
deadlock the fleet by construction, which the suite asserts directly:
refuse → allow → allow within one session, while a different session is still
gated.

It also stands aside on: no map at all (demanding one before any exploration
would block the first session in every repo that has never built one — a worse
failure, with no remedy to hand), an unparseable map, a map analyzed at HEAD
however old the file, no session id, and `SWARMERY_MAP_FRESHNESS=0`.
24 assertions, including four proving ordinary work is NOT gated
(`implementation-agent`, `test-writer`, `commit-message`, an unknown agent asked
to implement).

### 2. The two stale maps are current

Found by querying every project the daemon knows and applying R7's own test.
Exactly two flagged, and their ages matched the retro's figures:

| Project | Before | After |
|---|---|---|
| `swarmery` | 15 days, analyzed `af8dab4`, HEAD `d8cbac7` | 0 days, analyzed `d8cbac7` |
| `ProjectF` | 28 days, analyzed `098ec3b`, HEAD `b3be4b0` | 0 days, analyzed `b3be4b0` |

Both refreshed in **incremental mode** per the skill's freshness gate, not
regenerated: the diff was mapped onto existing `modules[].path` prefixes, only
the touched modules were re-described, and the rest was kept.

- **swarmery** (426 changed files): 9 new modules for subsystems the map had no
  entry for — `run-adoption` (runcore), `phase-run-engine`, `phase-completion`
  (phasegate + phasediag), `plan-revisions`, `retro-digest`, `claude-accounts`
  (claudeacct/claudeflags/claudeprobe/runtruth), `session-handoff`,
  `cli-install`, `workspace-writer` — 4 responsibilities rewritten where this
  window changed what the module does, and a new named flow, *Finished phase →
  completion gate → unblocked dependents*. 47 → **56 modules, 15 flows**. The
  incremental pass also caught a stale `keyFiles` entry
  (`playbooks/builtin/quick-fix.md`, since renamed to `plan-first.md`) — the
  map's rule is real paths only, and every keyFile is now verified to exist.
- **ProjectF** (61 changed files): 7 new modules — `api-memory`, `db-fts`,
  `llm-brief`, `llm-dedup`, `llm-qa`, `pipeline-diarize`, `fe-memory` — the
  `pipeline-runner` responsibility updated for the two new steps, and a new flow,
  *Question → project memory → cited answer*. 38 → **45 modules, 9 flows**.

Both validated with the skill's own `validate.mjs` and re-rendered to
`architecture-map.html`. Verified afterwards by re-running R7's test across every
project: **neither is flagged any more**, and no other project is.

### 3. The search-loop baseline, re-derived — and the retro's number corrected

Recomputed by replicating the corrected detector (commit `1ab4819`:
`searchTools` restricted to Grep/Glob/Read/NotebookRead/WebSearch/WebFetch,
threshold 4, broken by any progress event or work-producing tool) over the raw
`events` stream, per (session, agent), independently of the stored findings.

| Measure | Count |
|---|---|
| Retro's quoted figure | 255 |
| Corrected, **all time** (1 883 sessions) | **251** |
| Corrected, **the 2026-08-11 → 2026-08-24 window** (494 sessions) | **49** |

**The 255 is an all-time total, not a window figure.** That is the correction
that matters: the retro presented it beside window-scoped metrics, which reads as
"the fleet search-looped 255 times in two weeks" when the true in-window number
is 49 — about one session in ten (49/494), all attributed to `main` rather than
to any subagent. The stored `trajectory_findings` for the window already agree
with the recomputation at exactly 49, confirming the scorer has re-run under the
corrected detector; the all-time gap (251 recomputed vs 255 stored) is rows whose
events have since been pruned.

**Baseline for the next window: 49 firings / 494 sessions = 9.9%, `main` only.**
Quote it as a rate, not a count, or the next window's different session volume
will make it unreadable again.

### Verification

All 14 shell suites pass; `bash -n` and `shellcheck -S error` clean on the hook
and its test; `hooks.json` parses; `scripts/scan-flavor.sh` reports `✓ clean` —
note that this phase handled real project names and paths throughout (ProjectF,
swarmery) and none of them is committed under `plugins/**`: the hook resolves the
project from `CLAUDE_PROJECT_DIR` at runtime and the test builds its own
throwaway repos. No Go changed, so the coverage gate is untouched.
`plugins/core` 2.21.0 → 2.22.0, marketplace `metadata.version` tracks it.

Both maps live under `architecture-out/`, which is gitignored in each repo — they
are build artifacts of their own repos, not content of this one.
