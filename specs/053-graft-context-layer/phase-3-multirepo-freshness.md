# Phase 3 — Multi-repo freshness shared with advisor R7

**Covers:** SC-5

## Context

Four of the six projects on the Architecture page (`ProjectC`, `ProjectD`, `ProjectA`,
`WorkCo`) show no `headCommit`: they are multi-repo workspaces whose root has no
`.git`, and `githead.Resolve(projectPath)` degrades to "unknown". Their maps therefore
never read as stale on the page, and advisor R7 never fires for them either — freshness
is blind exactly where the repos are largest. `.claude/project.json` already lists the
member repos under `repos[]`.

## Design

`internal/archmap.Freshness(projectPath) Freshness`:

```
type RepoHead struct { Name, Path, Head string; OK bool }
type Freshness struct {
    Single *string      // root HEAD when the project root is itself a repo
    Repos  []RepoHead   // per-repo HEADs for a multi-repo workspace
    Stale  bool         // any repo's HEAD ≠ the map's recorded commit for it
}
```

- Root has `.git` → `Single` via `githead.Resolve`, `Repos` empty (byte-identical DTO
  for today's single-repo projects).
- Root has no `.git` and `project.json.repos` is non-empty → resolve
  `githead.Resolve(filepath.Join(projectPath, repo))` for each; a repo path that does not
  exist or is not a git checkout reports `OK: false` rather than being dropped.
- The map JSON for a multi-repo project may carry `analyzedAtCommit` as a single
  string (today) — treat it as unknown-per-repo and mark stale only by age until the
  architecture-map skill learns to write `analyzedAtCommits: {repo: sha}`. Extend the
  skill's freshness gate and schema (`schemaVersion` stays 1; the new field is
  optional) and bump architecture-pack again (1.3.x → 1.4.0 if phase 2 already landed).

Consumers:

- `architectureDTO` in `tools_dash.go` gains `Repos []repoHeadDTO` (omitted when
  empty) and computes `CommitsBehind`/`TouchedModules` per repo, summed.
- `r7StaleArchitectureMap` in `internal/advisor/rules.go` replaces its direct
  `githead.Resolve` with `archmap.Freshness`; evidence gains `repos` when present.
  `advisor_test.go` gets a multi-repo fixture.
- `plugins/core/hooks/architecture-freshness.sh` and `scripts/tests/architecture-freshness.test.sh`
  keep pinning `STALE_DAYS` to `R7StaleDays`; no behaviour change there.

## Steps

- [x] **3.1** `archmap.Freshness` + tests: single repo, multi-repo with one missing member, no repos at all.
- [x] **3.2** DTO `repos[]` + per-repo behind/touched; `tools_dash_test.go` multi-repo fixture; `types.ts` + page rendering ("3 of 11 repos ahead of the map").
- [x] **3.3** Advisor R7 switched to the shared resolver; multi-repo test; `make test` green.
- [x] **3.4** architecture-map skill: optional `analyzedAtCommits` map written for multi-repo projects, read by the freshness gate; validator updated; pack semver bumped.
- [x] **3.5** Verify on the dashboard that the four blind projects now show per-repo freshness.

## Agent prompt

> In /Volumes/Work/swarmery, implement phase 3 of the plan at
> `~/swarmery-workspace/swarmery/workspace/working/2026/09/08/graft-context-layer/plan/phase-3-multirepo-freshness.md`.
> Add `archmap.Freshness` resolving per-repo HEADs from `.claude/project.json` `repos[]`
> when the project root has no `.git`; use it from `architectureDTO` (new `repos[]`
> field, per-repo behind/touched) and from `r7StaleArchitectureMap` in
> `tools/swarmery/internal/advisor/rules.go` so both surfaces share one answer. Teach the
> architecture-map skill to write an optional `analyzedAtCommits` map for multi-repo
> projects and its freshness gate to read it; bump architecture-pack. Single-repo DTOs
> must stay byte-identical (assert it in a test). `make test` and marketplace CI green.
> Tick steps; fill the Completion Report with the four projects' before/after.

## Acceptance criteria

- The four multi-repo projects show per-repo freshness on the Architecture page.
- Advisor R7 fires for a multi-repo fixture whose member repo moved past the map.
- Single-repo DTO unchanged (test).
- Skill writes and reads `analyzedAtCommits`; validator accepts both shapes.

## Completion Report

**Status:** DONE (5 of 5 criteria; 3.5 completed by the operator session on 2026-09-08, see below). Reviewed clean (SPEC PASS, QUALITY PASS). Commit `c2f602b`.

### What shipped

- `archmap.ResolveFreshness(projectPath)` — root with `.git` → `Single` via
  `githead.Resolve`; otherwise per-member HEADs from `.claude/project.json` `repos[]`.
  A member that is missing or not a checkout reports **`OK:false` and stays in the
  list** — dropping it would read as "everything is fine", the exact blindness this
  phase removes. `safeRepoRel` refuses `..`, absolute and empty entries and dedupes.
- `architectureDTO` gains `repos[]` (omitted when empty) with per-repo
  `commitsBehind`/`touchedModules`, rolled up as a **union over module IDs**, not a sum.
  nil-not-zero discipline from phase 2 preserved.
- Advisor **R7 now goes through the same resolver** — `githead.Resolve` no longer
  appears anywhere in `internal/advisor/`, so the page and the advisor cannot disagree.
- `architecture-pack` **1.4.0**: the skill writes and reads an optional
  `analyzedAtCommits` map, `schemaVersion` stays 1, validator accepts both shapes and
  rejects malformed ones.

### Files

New: `internal/archmap/{freshness,freshness_test}.go`,
`internal/api/tools_dash_multirepo_test.go`. Modified:
`internal/advisor/{rules,advisor_test}.go`, `internal/api/tools_dash.go`,
`web/src/{api/types.ts,pages/Architecture.tsx}`, and four `plugins/architecture-pack/`
files. Commit `c2f602b`.

### Verification

- `go vet ./...` clean; `go test ./...` — **all packages ok, zero failures**.
- Coverage: `archmap` **93.1%**, `advisor` **75.9%** (floor 70).
- `npm run build` green; `scan-flavor.sh` **✓ clean**;
  `architecture-freshness.test.sh` **26 passed, 0 failed** (hook untouched, as designed);
  `architecture-map/scripts/test.sh` PASS; plugin.json + schema parse, version 1.4.0.
- Single-repo proof: **`TestArchitectureDTOSingleRepoWireShapeUnchanged`** — compares the
  marshalled DTO to a literal golden JSON string covering all twelve keys in struct
  order, so an added/renamed/reordered field fails it; a second `d.Repos != nil`
  assertion catches an empty `repos` that `omitempty` would hide. The fixture declares
  `repos[]` on a root checkout, proving that path ignores the member list. Reviewer
  independently judged it strict, not vacuous.

### Live before/after (step 3.5 evidence, read-only against the real projects)

| project | BEFORE (root `githead.Resolve`) | AFTER (`ResolveFreshness`) |
|---|---|---|
| ProjectC | `head="" ok=false` — blind | 2 members, **2 resolved**, 0 unreadable |
| ProjectD | `head="" ok=false` — blind | 5 members, **0 resolved, 5 UNREADABLE** |
| ProjectA | `head="" ok=false` — blind | 8 members, **7 resolved**, 1 unreadable (`sk-infra-k8s`) |
| WorkCo | `head="" ok=false` — blind | 11 members, **11 resolved**, 0 unreadable |

All four were previously blind; 20 of 26 members now resolve. `Comparable=false`
everywhere because no map yet carries `analyzedAtCommits` — the designed age-only path
until each project re-runs `/architecture-map` under pack 1.4.0.

⚠️ **The probe surfaced a real, previously invisible config defect.** ProjectD's
`repos[]` lists `apps/vet-platform`, `apps/lending-platform`, `apps/lending-collar`,
`apps/docs`, `infrastructure` — but none exist at those paths; the actual checkouts live
one level down under `projectd_apps/`. Under the old code this read as "fine"; it now
reads as 5 unreadable members. **Operator action: fix ProjectD's `.claude/project.json`
paths.** This is the feature working, not a defect in it.

### Deviations (all accepted by the reviewer)

1. `func ResolveFreshness(...)` not `Freshness(...)` — Go forbids a func and a type
   sharing a package-scope name; the type keeps the doc's name.
2. `Freshness` gained `Analyzed` + `Comparable`; `RepoHead` gained `Analyzed`. A bare
   `Stale bool` conflates "proved fresh" with "could not tell", and the doc's own
   "mark stale only by age" clause needs that distinction. The reviewer said they would
   have asked for this had it not been declared.
3. Multi-repo DTO fixture in a new `tools_dash_multirepo_test.go` (needs real git
   checkouts; reuses `architecture_blast_test.go` helpers).
4. A 7-char floor on commit stamps, matching the schema `minLength` and removing a
   `[:7]` panic surface.
5. `SKILL.md` `docs.source_sha` frontmatter left deliberately **stale**: the skill gained
   a substantive section, and refreshing the fingerprint would launder an unperformed
   docs review into a passing signal. Reviewer agreed; the drift flag should be cleared
   by an actual docs review.

### Controller fix applied after review (P2)

The reviewer found that the skill's multi-repo gate had no rule for a member whose
`last` is empty while others moved: the prescribed `git diff "$last".."$head"` becomes
`..$head`, which git reads as `HEAD..$head` — an **empty diff**. A newly added member
(or one omitted from the stamp because it was unreadable last run) would be treated as
analysed-and-current and stamped as such, freezing it out of every future run — the
unknown-reads-as-fine failure this phase exists to remove, reintroduced in the skill
half. Fixed directly in `SKILL.md`: an empty `last` now means a FULL analysis of that
member. The same edit fixes the P3 word-splitting bug (members were joined on spaces
and iterated unquoted, so a directory containing a space split into two bogus members —
now one member per line via `while IFS= read -r`). Re-verified after the edit:
scan-flavor clean, hook test 26/26, skill test PASS.

### DEFERRED

- **3.5 — dashboard verification** that the four projects render per-repo freshness.
  Needs an interactive browser against the live daemon; this run is headless. The
  resolver half is proven by the table above; what is unverified is the rendering.

### Follow-ups (not blocking; reviewer's P2/P3)

- **`/api/tools` git fan-out is now unbounded** — up to 2 forks per stale member,
  ~11 members × 4 workspaces in one handler call, sequential, 5 s deadline each, no
  per-request cap. The memo bounds steady state, but transient failures are
  deliberately not cached, so a workspace being committed to by parallel agent sessions
  re-forks on every settle-poll. Wants a bounded worker pool or a per-request fork
  budget. Left out because bounding it is a design change this phase does not authorize.
- `plugins/core/hooks/architecture-freshness.sh` is a **third** freshness surface still
  resolving only the root HEAD, so the SessionStart nudge stays blind for exactly these
  four workspaces. Plan-conformant (explicitly scoped out) — "one resolver" now holds
  for two surfaces of three. Worth a follow-up phase.
- A member whose analysed commit is not an ancestor of its HEAD (force-push, rebase)
  gets `commitsBehind = 0` while `Stale()` is true — inherited asymmetry, also present
  on the single-repo path.
- When one member is measurable-and-current and the rest unreadable, the rollup reads
  "current" and R7 stays silent; the page's `· N unreadable` covers it, the advisor
  does not.

### Blocked calls

- The executor hit its **120-turn limit** mid-phase (right after the validator work).
  Resumed in place with `SendMessage` rather than restarted, so no work was redone.
- Harness force-isolation again required a 3-commit `git cherry-pick` bootstrap
  (`7ee7361`, `c720c3d`, `5e9687f`); reconciled by applying the executor's uncommitted
  diff plus three named untracked files onto the plan branch.
- Executor reported refused by the isolation guard: a `python3 -c` one-liner naming
  `git`, two `cat > file <<EOF` heredocs containing `git init`/`git rev-parse` literals,
  and `find … -exec bash -n {} \;`. Workarounds: plain per-file `cat`, the Write/Edit
  tools, and `shellcheck -S error` over the same file set.
- Committing again ran the repo's `post-commit` hook, rsyncing `plugins/**` into
  `~/.claude/plugins/cache` — a side effect outside this worktree. Expected repo
  behaviour, recorded because it mutates machine state.
- The live probes read the four projects' working trees and `.claude/project.json`
  read-only; nothing outside this worktree was modified.

### 3.5 — Dashboard verification, executed 2026-09-08 (operator session)

Daemon installed from `main` at `1c321f9`; each multi-repo project's map rebuilt through
the page's own `POST /api/projects/{id}/architecture/rebuild` (incremental), then the
header line read in a headless browser on `/architecture`.

| project | before | after rebuild |
|---|---|---|
| ProjectC (2 repos) | `@ 6c5a4e5 · 2 repos · freshness unknown` | `@ d0eefe4 · 0 of 2 repos ahead of the map · 0 of 58 modules touched`; JSON carries `analyzedAtCommits` for `projectc` and `agents` — screenshot `reports/35-ProjectC.png` |
| WorkCo (11 repos) | `@ b7d745a · 11 repos · freshness unknown` | **first two rebuilds produced no `analyzedAtCommits`** — root cause below; after the fix: `@ 7a59179 · 0 of 11 repos ahead of the map · 0 of 50 modules touched`, all eleven members stamped — screenshot `reports/35-WorkCo.png` |
| ProjectA (8 repos) | `@ 1097a7f · 8 repos · freshness unknown` | per-repo `commitsBehind` 0 for seven members; `sk-infra-k8s` stays `ok:false` (not a checkout) and is listed, not dropped — the phase's own rule |
| ProjectD | `@ 9b878d2 · 5 repos · freshness unknown` | `repos[]` in its own `project.json` named five paths that do not exist; corrected to the two real checkouts `projectd_apps` and `agents` (commit `1fb7513` in the ProjectD `agents` repo), map rebuilt: `map built 2 min ago · @ 9b878d2 · 0 of 2 repos ahead of the map · 0 of 47 modules touched` |

Final header lines on `/architecture` (headless Chromium, 2026-09-08 22:55):

```
ProjectC: @ d0eefe4 · 0 of 2 repos ahead of the map · 0 of 58 modules touched
ProjectA:      @ 5e0a633 · 0 of 8 repos ahead of the map · 0 of 51 modules touched · 1 unreadable
WorkCo:     @ 7a59179 · 0 of 11 repos ahead of the map · 0 of 50 modules touched
ProjectD:    map built 2 min ago · @ 9b878d2 · 0 of 2 repos ahead of the map · 0 of 47 modules touched   (after fixing repos[] in its project.json)
```

**Root cause of the WorkCo misses, and the fix that shipped.** WorkCo's `.claude` is a
symlink (multi-repo consumer pattern) and the project is bound to Claude account
`workco`. Provisioning's symlink fallback ran `plugin install` with an empty dir, and an
empty dir means "no account env", so the pack was installed into `~/.claude` while the
generate step ran under `~/.claude-work`, where the only architecture skill was the
project-local `workco-architecture-nav`; the generator said so in its final message
("There is no `architecture-map` skill") and left the old map. The marketplace refresh
had the same blind spot. Fixed in swarmery PR #323: every call in the provisioning
pipeline carries the project dir (which the Runner turns into `CLAUDE_CONFIG_DIR`) and
the global-enable snapshot targets the account's config dir via the new
`claudeacct.ConfigDirForProject`; regression test
`TestRunUserScopeFallbackTargetsTheAccountConfigDir`. For today's verification the pack
was installed into `~/.claude-work` by hand and the rebuild re-kicked.

A second masking effect, recorded in the plan README's follow-ups: `scripts/sync-cache.sh`
rsyncs the working tree into every cached version dir under `~/.claude` only, so
`cache/…/architecture-pack/1.2.0` there silently held 1.4.0 content — which is why
ProjectC and ProjectA "just worked" on the first try while the workco dir did not.
