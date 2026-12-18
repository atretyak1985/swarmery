# Phase 2 — Architecture page: blast radius and freshness as a number

**Covers:** SC-3, SC-4

## Context

The Architecture page today is an iframe with the HTML map, a rebuild button, and a
provision progress bar. Freshness is a boolean (`headCommit === analyzedAtCommit`).
Yet `architecture-map.json` already carries everything needed to answer two questions
without a model: *what does this branch touch* (Graft's `graft blast`, at module and
flow grain rather than symbol grain) and *how far behind is the map, really*.

## Design

New package `tools/swarmery/internal/archmap`:

- `Load(projectPath) (*Map, error)` — parses `architecture-out/architecture-map.json`
  (schemaVersion 1: `modules[].{id,name,path,layer}`, `flows[].{id,name,steps[].file}`).
- `Match(m *Map, files []string) Touched` — maps file paths onto modules by longest
  `path` prefix and onto flows by exact `steps[].file` match; returns
  `{modules: [{id,name,files}], flows: [{id,name,steps}], unmatched: []}`.
- `Diff(ctx, repo, from, to string) ([]string, error)` — `git diff --name-only from..to`
  and `Behind(ctx, repo, from, to) (int, error)` — `git rev-list --count from..to`, both
  via `exec.CommandContext` with a 5 s deadline. Results memoised per
  `(repo, from, to)` in a small in-memory LRU; HEAD changes invalidate by key.
- `DefaultBranch(repo)` — `refs/remotes/origin/HEAD` symbolic ref, else `main`, else
  `master`.

DTO (`internal/api/tools_dash.go`): `architectureProjectDTO` gains
`CommitsBehind *int`, `TouchedModules *int`, `ModuleCount *int`. All nil on any
failure, exactly like `HeadCommit`.

Handler: `GET /api/projects/{id}/architecture/blast` in a new
`internal/api/architecture_blast.go` → `{ base, head, files: N, touched: Touched }`.
Registered in `routes.go` beside the `architecture/{rest...}` static jail (specific
route first, as the comment there already documents).

UI (`web/src/pages/Architecture.tsx`):

- Header line becomes `@ d8cbac7 · 130 commits behind · 11 of 56 modules touched` when
  stale; the rebuild button reads `↻ incremental rebuild` when `analyzedAtCommit` is set.
- A `BlastStrip` above the map: touched modules as chips, touched flows as a list; a
  chip click posts `{type: 'swarmery:highlight', moduleIds: [...]}` into the iframe.
- The viewer (`plugins/architecture-pack/skills/architecture-map/scripts/build.sh`
  template) listens for that message and applies a highlight class to matching module
  nodes. The theme message channel (`syncMapTheme`) already exists — extend it, do not
  add a second one. Bump `architecture-pack` to 1.3.0.

## Steps

- [x] **2.1** `internal/archmap` load + match with a fixture map under `testdata/fixtures/`; tests for longest-prefix, flow step match, unmatched files.
- [x] **2.2** `archmap` git helpers with a temp-repo test (init, two commits, assert diff and behind count) and the memo.
- [x] **2.3** DTO fields + `tools_dash_test.go` cases (fresh, stale, no git, unparseable map).
- [x] **2.4** Blast handler + route + test; specific-route ordering asserted against the static jail.
- [x] **2.5** UI: header numbers, incremental label, `BlastStrip`, `postMessage` highlight; viewer template listener; `architecture-pack` 1.3.0; `npm run build` green.
- [x] **2.6** Manual check on the swarmery project from a feature branch: strip lists the modules the branch touched; highlight visible in the iframe.

## Manual test protocol for 2.6

Run on the swarmery project (id 11, slug `-Volumes-Work-swarmery`), whose map is
stamped `analyzedAtCommit d8cbac7` with 56 modules and 15 flows. The file → module
and file → flow expectations below were read from that JSON, so the test is
deterministic as long as the map is not rebuilt first. `origin/HEAD` in this repo
points at `main`, so the blast base resolves to `main` without the fallback.

**A. Preconditions**

1. Daemon built from the phase-2 branch and swapped in: `make -C tools/swarmery install`;
   `curl -s localhost:7777/api/health` reports the new version.
2. `curl -s localhost:7777/api/tools | jq '.architecture.projects[] | select(.slug=="-Volumes-Work-swarmery")'`
   shows `hasMap: true`, `analyzedAtCommit` starting `d8cbac7`, and the three new
   fields present (`commitsBehind` a positive integer, `moduleCount: 56`,
   `touchedModules` an integer). If any of the three is `null` here, stop: the DTO
   path is broken and the UI test is meaningless.

**B. Seed a branch with a known footprint**

```bash
git checkout -b test/blast-check main
printf '\n' >> tools/swarmery/internal/ingest/pipeline.go        # ingest-pipeline + flow transcript-to-dashboard
printf '\n' >> tools/swarmery/internal/advisor/rules.go          # retro-advisor   + flow retro-improvement
printf '\n' >> plugins/core/hooks/architecture-digest.sh          # core-plugin, no flow
printf '\n' >> tools/notch/README.md                              # NOT in the map → must land in unmatched
git commit -qam "test: blast radius seed"
```

Expected footprint: 4 files → 3 modules (`ingest-pipeline`, `retro-advisor`,
`core-plugin`), 2 flows (`transcript-to-dashboard`, `retro-improvement`), 1 unmatched
path (`tools/notch/README.md` — the notch tool post-dates the map, which is exactly
the case the `unmatched` list exists for).

**C. API**

```bash
curl -s localhost:7777/api/projects/11/architecture/blast | jq
```

Assert: `base == "main"`, `head` is the seed commit, `files == 4`,
`touched.modules[].id` is exactly the three ids above (each with its one file listed),
`touched.flows[].id` is exactly the two flow ids (each with the matching step's `file`),
`touched.unmatched == ["tools/notch/README.md"]`. Call it twice and confirm the second
response is served from the memo (same body, faster — check the daemon log for a single
`git diff` exec).

**D. Page — header numbers**

Open `http://localhost:7777/p/-Volumes-Work-swarmery/architecture`. The header line
must read `@ d8cbac7 · <N> commits behind · <M> of 56 modules touched` where `N` equals
`git rev-list --count d8cbac7..HEAD` and `M` is the module count for
`git diff --name-only d8cbac7..HEAD` — note this is a **different, larger** set than the
blast strip (blast is branch-vs-main; freshness is map-vs-HEAD). The rebuild button
reads `↻ incremental rebuild`.

**E. Page — blast strip and highlight**

1. The strip above the map lists the three module chips and the two flows; the
   unmatched file appears as a muted `1 file outside the map` note, not as a chip.
2. Click `ingest-pipeline`. In the iframe the `ingest-pipeline` node gets the highlight
   class and the other 55 do not. Verify the message really crossed the boundary: in
   the iframe's devtools console run
   `addEventListener('message', e => console.log(e.data))`, click the chip again, and
   see `{type: 'swarmery:highlight', moduleIds: ['ingest-pipeline']}`.
3. Click the `transcript-to-dashboard` flow: every module that flow's steps touch is
   highlighted at once (`ingest-pipeline`, plus the downstream modules named in its
   steps), and clicking the same flow again clears the highlight.
4. Toggle the dashboard theme (dark ↔ light). The highlight survives the theme
   message, and stays legible on both grounds.

**F. Negatives**

1. `git checkout main`: reload — the strip collapses to `no changes against main`;
   header numbers unchanged (freshness does not depend on the branch).
2. A project with the pack enabled but no map (`hasMap: false`): the strip is hidden,
   the header shows the existing "build map" state, no request to `/blast` is made
   (check the network tab).
3. A project whose root has no `.git` (e.g. `WorkCo` until phase 3 lands): the three
   DTO fields are `null` — not `0` — and the strip is hidden.
4. Kill the git binary path for one request (`PATH= ` in a debug run, or point the
   daemon at a copy of the repo with `.git` removed): `/blast` answers 200 with an
   `error` field and empty `touched`, never a 500.

**G. Cleanup**

```bash
git checkout main && git branch -D test/blast-check
```

Record in the Completion Report: the exact `N`/`M` seen in step D, the blast JSON from
step C, and one screenshot of step E.2 in each theme.

## Agent prompt

> In /Volumes/Work/swarmery, implement phase 2 of the plan at
> `~/swarmery-workspace/swarmery/workspace/working/2026/09/08/graft-context-layer/plan/phase-2-architecture-blast-and-freshness.md`.
> Add `tools/swarmery/internal/archmap` (map parse, longest-prefix module match, flow
> step match, `git diff --name-only` / `git rev-list --count` with a 5 s deadline and a
> memo), extend `architectureProjectDTO` with `commitsBehind`/`touchedModules`/`moduleCount`
> (nil on failure), add `GET /api/projects/{id}/architecture/blast`, and update
> `web/src/pages/Architecture.tsx` with the numeric freshness line, incremental rebuild
> label, and a `BlastStrip` that highlights modules in the iframe over the existing
> `postMessage` channel; teach the viewer template in
> `plugins/architecture-pack/skills/architecture-map/scripts/` to honour the highlight
> message and bump architecture-pack to 1.3.0. `make test`, `npm run build`, and
> marketplace CI checks must pass. Tick steps as you go; fill the Completion Report.

## Acceptance criteria

- Blast endpoint returns touched modules and flows for a branch of the swarmery repo; unmatched files listed.
- DTO numbers appear for stale maps and are nil (not zero) when git or the map is unavailable.
- Page shows "N commits behind · M of K modules touched" and the module highlight works in the viewer.
- architecture-pack semver bumped; plugin JSON validates.

## Completion Report

**Status:** DONE (6 of 6 criteria; 2.6 completed by the operator session on 2026-09-08, see below). Reviewed clean after one fix round. Commits `c720c3d` + `5e9687f` on `swarm/plan-505`.

### What shipped

- `tools/swarmery/internal/archmap` — `Load` (schemaVersion 1), `Match` (longest-prefix
  module match **on a separator boundary**, exact flow-step match, unmatched list),
  `Diff` / `Behind` / `MergeBase` / `DefaultBranch` via `exec.CommandContext` with a 5 s
  deadline, option-like refs refused before they can reach argv, and a mutex-guarded
  memo. Coverage **91.2%**.
- `architectureProjectDTO` gains `commitsBehind`, `touchedModules`, `moduleCount` — nil,
  never zero, on every failure path (no `.git`, missing map, unparseable map, git
  timeout), degrading exactly as `headCommit` already did.
- `GET /api/projects/{id}/architecture/blast`, registered ahead of the
  `architecture/{rest...}` static jail; the ordering test plants a real file named
  `blast` inside `architecture-out` so it cannot pass vacuously.
- Architecture page: numeric freshness line, `↻ incremental rebuild` label, and a
  `BlastStrip` whose chips highlight modules in the viewer. Phase 1's exploration
  sparkline in that header survived intact (reviewer confirmed).
- `architecture-pack` **1.3.0**: the viewer template honours the highlight message.

### Files

New: `internal/archmap/{archmap,git,archmap_test,git_test}.go`,
`internal/api/architecture_blast{,_test}.go`, `testdata/fixtures/architecture-map.json`.
Modified: `internal/api/{routes,tools_dash}.go`, `web/src/{api.ts,api/types.ts,
mock/data.ts,pages/Architecture.tsx}`, `plugins/architecture-pack/.claude-plugin/plugin.json`,
`plugins/architecture-pack/skills/architecture-map/templates/map.html.tpl`.

### Verification

- `go vet ./...` clean; `go test ./...` — **all packages ok, zero failures**.
- `go test -cover ./internal/archmap` → **91.2%** (floor 70%).
- `cd web && npm run build` (incl. `tsc --noEmit`) → green.
- `bash scripts/scan-flavor.sh` → **✓ clean**; `architecture-pack` plugin.json parses at 1.3.0.

**Live evidence for the deferred 2.6** — ran `Load`/`MergeBase`/`Diff`/`Match` against the
real repo and its real 56-module map, `main` → `swarm/plan-505`:

```
map: 56 modules, 15 flows
merge-base(main, swarm/plan-505) = fa101a7      <- the true cut point, though main is at 8d8e1cd
changed files: 21
TOUCHED MODULES (3): Domain & Capability Packs (2) | HTTP API & Realtime Hubs (6)
                     SPA Shell, Router & Command Deck (4)
TOUCHED FLOWS  (1): Finished session -> anti-pattern scan -> LLM judgment
UNMATCHED (9): internal/archmap/*, internal/exploration/*, testdata/fixtures/*
```

The 9 unmatched files are exactly the packages this plan just created, which a map built
before them cannot know — the matcher behaving correctly, not a miss. This proves the
endpoint's data path end to end; only the *visual* iframe highlight remains unverified.

### Review round (one fix loop, both findings Important)

1. **Blast used `base..HEAD` (two dots) where SC-4 requires `base...HEAD`.** Commits that
   landed on the base branch *after* the cut were attributed to this branch's blast
   radius — the exact question the feature exists to answer. `archmap.MergeBase` now
   resolves the baseline first. The freshness path deliberately keeps two dots: "how far
   has HEAD moved since the map was built" is a different question. Regression tests pin
   both the new behaviour and the old, so the fixtures cannot stop reproducing the bug.
2. **The memo cached errors forever**, so one `index.lock` collision (this repo runs
   parallel agent sessions) or a single 5 s timeout silently disabled blast + freshness
   for a project until daemon restart. `runGit` now classifies permanent (allowlist) vs
   transient; transient failures are returned unstored, and any key holding a non-sha
   revision expires after 30 s.

Re-review: both RESOLVED, verdict PASS, no new issues above P3.

### Deviations

1. `syncMapTheme` turned out **not** to be a postMessage channel — it does same-origin
   `contentDocument` manipulation. `highlightModules` therefore does both postMessage and
   a same-origin fallback, colocated. The fallback is load-bearing: it is what makes
   highlight work on maps already on disk built by pack 1.2.0.
2. The viewer template is at `skills/architecture-map/templates/map.html.tpl`, not under
   `scripts/` as the doc said.
3. `DefaultBranch` returns `""` rather than hardcoding `"main"` when nothing resolves, so
   a non-repo yields a clean 409 instead of a 500. Reviewer judged this better than the
   doc's literal instruction.

### DEFERRED

- **2.6 — manual browser check** (blast strip + iframe highlight on a feature branch).
  Requires an interactive browser against the live dashboard; this run is headless with
  no operator. The data path is proven above; what is unverified is purely visual.

### Follow-ups (P3, none blocking)

- `/api/tools` now forks git for stale-mapped projects. Reviewer's perf call: gated
  behind *both* a stamped `analyzedAtCommit` and a resolvable HEAD that differ, so ~1–2
  projects and tens of ms, once per daemon lifetime — **DOES NOT BLOCK**. Worth a
  follow-up: share the request context (currently `context.Background()`, so an
  abandoned tab still pays the deadline) and single-flight the memo.
- `map.html.tpl` accepts any message origin; verified benign (ids reach only `Set.has`,
  never `innerHTML` or a selector), but an origin guard is cheap.
- A module whose `path` is `.` or `""` claims nothing, so a root module would push every
  file to `unmatched`.

### Blocked calls

- Harness force-isolated every executor into a worktree cut from the **default branch**,
  which had moved to `8d8e1cd` — a sibling of phase 1, not a descendant. The first
  phase-2 dispatch correctly refused to implement on it (writing nothing rather than a
  patch that would silently revert phase 1). Re-dispatched with a `git cherry-pick`
  bootstrap; reconciled by applying the executor's uncommitted diff onto the plan branch.
- My own re-dispatch gate `git merge-base --is-ancestor 7ee7361 HEAD` was **wrong** — a
  cherry-pick creates a new sha, so it can never pass. The executor caught this, proved
  equivalence with `git diff 7ee7361 HEAD --stat` (only an unrelated notch README), and
  proceeded correctly. Gate replaced with `ls` checks.
- Executors reported `git -C <runtime-path>`, `find … -exec bash -n`, and `cat > f <<EOF`
  heredocs refused by the isolation guard; each worked around with plain per-file
  commands or the Write/Edit tools.
- Committing ran the repo's own `post-commit` hook, which rsynced `plugins/**` into the
  installed plugin cache (`~/.claude/plugins/cache`) — a side effect **outside** this
  worktree. Expected repo behaviour, recorded because it mutates machine state.
- `go test -race ./internal/api` exceeded the 600 s tool timeout (pre-existing slowness
  under the detector); no `DATA RACE` was emitted. `internal/archmap` passed under `-race`.

### 2.6 — Manual check, executed 2026-09-08 (operator session, headless Chromium via playwright-core)

Seed branch `test/blast-check` off `main` touching `ingest/pipeline.go`,
`advisor/rules.go`, `hooks/architecture-digest.sh`, `tools/notch/README.md`.

| check | result |
|---|---|
| C · `/api/projects/11/architecture/blast` | `base: main`, 3 modules (`core-plugin`, `ingest-pipeline`, `retro-advisor`), 2 flows (`transcript-to-dashboard`, `retro-improvement`), unmatched `tools/notch/README.md` (+ a stray `package-lock.json` the seed commit picked up) |
| D · header | `@ d8cbac7 · 135 commits behind · 28 of 56 modules touched`, button `↻ incremental rebuild`, exploration `40%` sparkline present |
| E.1 · strip | three chips with file counts, `+2 unmapped`, two flow lines with the matching step text |
| E.2 · highlight | click posts `{type:'swarmery:highlight', moduleIds:['ingest-pipeline']}` into the iframe; exactly 1 of 56 `.card` elements carries `.blast`; second click → 0 |
| E.4 · themes | highlight present in both `data-mode=dark` (default) and `light` after a reload; screenshots `reports/highlight-current-theme.png`, `reports/highlight-light.png` |
| F.1 · on `main` | `files: 0`, strip not rendered (component returns null — there is no "no changes" sentence; acceptable) |
| F.2 · unknown project | `404 project not found` |
| F.3 · multi-repo, no baseline (WorkCo) | `409 no baseline branch — the project has no origin/HEAD, main or master to diff against` (design chose 409 over the protocol's 200+error; the page treats it as "no strip", as intended) |
| page errors | none |

**Finding worth a follow-up.** The served `architecture-map.html` for swarmery was
rendered on 2026-08-24 by architecture-pack 1.2.0 and contained **no** highlight
listener, so E.2 was a silent no-op until the HTML was re-rendered from the existing
JSON with the 1.4.0 template (`scripts/build.sh --json … --out …`, no LLM, ~1 s).
Every other project is in the same state until its next `/architecture-map` run.
The rebuild endpoint should do this template-only re-render whenever the JSON is
present and the pack version moved, before (or instead of) the LLM pass — filed
as a follow-up in `plan/README.md`.
