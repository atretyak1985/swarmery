# Graft context layer for the agent system (September 2026)

**Started:** 2026-09-08 · **Status:** archived

**Task-id:** 2026-09-08-graft-context-layer
**Source:** `plan/analysis.html` — the Graft × swarmery evaluation (trailhq/Graft vs. what swarmery already ships), with 14-day numbers from `~/.swarmery/swarmery.db`
**Repo:** `/Volumes/Work/swarmery` (`tools/swarmery` daemon + SPA; `plugins/core` hooks and the `impact` command; a new opt-in `plugins/graft-pack` if the pilot wins)

## Objective

Cut the exploration share of agent tool calls — 59% in the swarmery project over the
last 14 days — by (1) measuring it as a first-class metric, (2) turning the
Architecture page into an instrument that shows blast radius and honest freshness from
the map JSON we already have, and (3) piloting Graft's $0 structural layer on one
project before deciding whether to ship it as a pack with per-prompt injection and a
post-edit blast-radius hook. Phases 1–3 shipped on 2026-09-08. On 2026-09-09 the operator lifted phase 5's gate:
the pack is built while the pilot runs, and phase 4's read-out (2026-09-22) decides
whether it becomes a recommended default (SC-9).

## Architecture decisions

1. **Measure first, with data the daemon already has.** The `events` table records
   every `tool_call` with `tool_name` and a JSON payload carrying the Bash command.
   A pure-Go classifier in a new `internal/exploration` package folds those into an
   exploration share per session/project/day. No new ingestion; one new query surface
   `GET /api/analytics/exploration` in `internal/api/analytics.go`, following
   `parseRange` and the project-filter conventions of `statsTimeseries`. The classifier
   is table-driven and pinned by a fixture test so the number cannot drift silently.
2. **The Architecture page reads the map JSON, not the LLM.** Branch blast radius and
   freshness-as-a-number are pure joins between `git diff --name-only` and
   `architecture-map.json` (`modules[].path`, `flows[].steps[].file`). They live in a
   new `internal/archmap` package (parse + match), used by `internal/api/tools_dash.go`
   (DTO fields) and a new `internal/api/architecture_blast.go` handler. Git is executed
   here (diff and rev-list need it); `githead` stays exec-free for the hot HEAD path.
3. **One freshness resolver for the dashboard and the advisor.** Multi-repo projects
   (no root `.git`, `repos[]` in `.claude/project.json`) get per-repo HEADs through a
   shared `archmap.Freshness(projectPath)`; advisor rule R7 in
   `internal/advisor/rules.go` switches to it so the two surfaces cannot disagree
   (the freshness hook's comment already demands that alignment).
4. **Pilot before pack.** Graft is MIT, npm, dependency-free and writes its own
   `.claude/skills/graft/SKILL.md`. One active project runs it for two weeks with no
   `--deep` pass. The decision metric is SC-1's exploration share, before vs. during.
   The pilot project's `graft/` dir stays gitignored (Graft does this itself); only
   `.claude/` wiring is committed there.
5. **If it wins, wrap it the graphify-pack way.** `plugins/graft-pack` = a skill that
   wraps the external CLI + `hooks.json` with two hooks modelled on Graft's own
   `src/claude/hooks.ts` but written in the repo's bash-hook voice
   (drain stdin first, fail open, kill switch, `scripts/tests/*.test.sh`):
   `UserPromptSubmit` injection gated on name-field coverage with a two-nudge cap, and
   `PostToolUse` on `Edit|Write` printing incoming dependents. `/impact` gains
   `graft callers` as its first choice. Graphify stays for docs and media; the
   architecture map stays as the flow-level view — Graft's `map` is directory hubs, ours
   is named flows with file anchors, and ours is the higher level.
6. **Not adopted, on purpose.** Graft's LLM pass (duplicates graphify), the
   "🌱 graft saved ~N tokens" reply ritual (our measure lives in the dashboard), its
   telemetry and proven-config.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Exploration-share metric (daemon + API + Architecture sparkline) | `phase-1-exploration-metric.md` | — |
| 2 | Architecture page: blast radius + freshness as a number | `phase-2-architecture-blast-and-freshness.md` | — |
| 3 | Multi-repo freshness resolver shared with advisor R7 | `phase-3-multirepo-freshness.md` | 2 |
| 4 | Graft pilot on one project, two weeks, go/no-go | `phase-4-graft-pilot.md` | 1 |
| 5 | graft-pack: skill, prompt injection, blast-radius hook, /impact | `phase-5-graft-pack.md` | — |

Phase 5 no longer depends on phase 4: its gate was lifted by operator decision on
2026-09-09, and the pilot read-out only decides SC-9 (recommended default or not).

Critical path: 1 → 4 → 5. Phases 2 and 3 run in parallel with 1 and 4; phase 4's clock
(two weeks of normal work) dominates wall time, so start it as soon as phase 1's metric
is live.

## Risks

- **Classifier disagreement.** "Exploration" is a judgement; a Bash `grep` inside a test
  command is not exploration. Mitigation: classify on the command's first token after
  `cd`/env prefixes, pin 12+ shapes in a fixture, and expose the raw counts alongside the
  share so an operator can audit it.
- **Pilot contamination.** The pilot project's workload may shift between the two
  windows. Mitigation: record session count and edit count for both windows in the
  Completion Report; compare share, not absolute counts.
- **Hook cost.** A `UserPromptSubmit` hook that shells out on every prompt adds latency.
  Mitigation: Graft's own budget discipline (child timeout below the installed hook
  timeout, prompts under 12 chars skipped); measured p95 recorded in phase 5.
- **Git exec in the daemon.** Phase 2 runs `git diff`/`rev-list` per request.
  Mitigation: bounded by `exec.CommandContext` with a 5 s deadline, result cached per
  (project, HEAD, analyzedAtCommit) in memory, and the DTO degrades to nil on failure
  exactly as `headCommit` does today.
- **Neutrality ratchet.** graft-pack prose must stay vendor-neutral; run
  `bash scripts/scan-flavor.sh` before every commit.

## Out of scope (follow-ups)

- **DONE (PR #323) — Provisioning must upgrade the pack in the project's *account* config dir
  (found in 3.5).** WorkCo runs under account `workco` (`~/.claude-work`); the
  rebuild correctly ran there but its cached architecture-pack was still 1.2.0, so the
  generated map had no `analyzedAtCommits`. The install step should bring the pack to
  the marketplace version *in that config dir* before generating. Same class as the
  open "plugindrift is account-blind" defect.
- **DONE (PR #324) — `scripts/sync-cache.sh` rsyncs the working tree into *every* cached version dir of
  `~/.claude` only.** After a commit, `cache/…/architecture-pack/1.2.0` silently held
  1.4.0 content, which masked the version mismatch on ProjectC and ProjectA (they
  "worked") while other config dirs kept the real 1.2.0. Sync into the installed
  version only, or into a dev alias, and cover every `~/.claude*` config dir.
- **DONE (PR #324) — Template-only re-render on pack upgrade (found in 2.6).** A project's
  `architecture-map.html` is rendered once by the pack version that built it; a
  pack upgrade (1.2.0 → 1.4.0 here) leaves the served HTML without the new viewer
  code until the next LLM run, so the highlight channel silently no-ops. The rebuild
  endpoint (or provisioning) should re-run `scripts/build.sh` over the existing JSON
  whenever the JSON is present and the pack version moved — a one-second, $0 step.
- Replacing graphify with Graft's `--deep` pass.
- Writing our own tree-sitter layer in Go.
- A "tokens saved" footer in agent replies.
- Serena adoption (0 calls in 14 days) — a separate question about why an installed
  MCP goes unused; the phase-5 prompt-injection pattern may be the answer there too.

## Definition of Done

SC-1…SC-5 ticked and merged to `main` with `make test` (Go coverage floor 70%),
`npm run build`, and marketplace CI green. SC-6 recorded with numbers and a decision.
Then either SC-7 + SC-8 ticked (go) or SC-9 ticked (no-go). Every phase doc carries a
filled Completion Report; this README's Phase sequencing table is unchanged in shape.

---

## Run record — 2026-09-08, headless (`claude -p`), branch `swarm/plan-505`

**Phases 1–3 SHIPPED. Phase 4 DEFERRED (1 of 5 steps). Phase 5 NOT STARTED (gated).**
No pilot ran, so **no go/no-go decision exists** — SC-9 is deliberately NOT invoked.

| # | Phase | Outcome | Criteria |
|---|-------|---------|----------|
| 1 | Exploration-share metric | **DONE**, reviewed clean first pass | 5/5 |
| 2 | Blast radius + numeric freshness | **DONE**, clean after 1 fix round | 5/6 (2.6 browser check DEFERRED) |
| 3 | Multi-repo freshness + advisor R7 | **DONE**, reviewed clean | 4/5 (3.5 dashboard check DEFERRED) |
| 4 | Graft pilot | **DEFERRED** — needs a global npm install, commits in another repo, and 14 days | 1/5 (4.1 done) |
| 5 | graft-pack | **NOT STARTED** — gated on a phase-4 "go" that cannot exist yet | 0/7 |

Spec: **SC-1…SC-5 ticked**; SC-6…SC-9 open. 5 commits, 29 files, +5001/-59.

### Two decisions this run made that the plan should absorb

1. **The 59% premise in `spec.md` is wrong; the real exploration share is ~40%.**
   Phase 1's tested classifier measures 38.9% for swarmery and 40.2% for the pilot
   candidate, on a denominator that nearly matches the ad-hoc analysis (4 336 vs 4 169) —
   so the gap is classification, not sampling. The ad-hoc pass counted shapes the shipped
   classifier deliberately calls Run (`sed -i`, `find -exec rm`). **Phase 4's decision
   rule must be applied against 40.2%, i.e. go requires ≤ 30.2%.** Against the stale 59%
   the bar would have been ~49%, which the pilot project already clears with no Graft
   installed — that comparison would have manufactured a false "go".
2. **Pilot project chosen from data: `project-e`** (79 sessions, 13 176 tool calls,
   40.2% baseline over the 14 days ending 2026-09-08) — the most active non-swarmery
   project by both measures. See phase 4's Completion Report for the full table and the
   exact resume steps.

### Bonus finding — a real config defect, previously invisible

Phase 3's resolver, run against the four blind projects, showed 20 of 26 members now
resolve — and that **ProjectD's `.claude/project.json` `repos[]` paths are wrong**: it
lists `apps/vet-platform`, `apps/lending-platform`, `apps/lending-collar`, `apps/docs`,
`infrastructure`, none of which exist; the real checkouts are one level down under
`projectd_apps/`. All 5 members read as unreadable. Under the old code this read as
"fine". **Operator action required.**

### Deferred manual legs (need a browser / an operator)

- **2.6** — blast strip + iframe module highlight on a feature branch. Data path proven
  headlessly: `merge-base(main, swarm/plan-505)` = the true cut point, 21 files → 3
  modules + 1 flow, 9 unmatched (exactly the packages this plan created).
- **3.5** — the four multi-repo projects rendering per-repo freshness on the page.
  Resolver half proven by the table in phase 3's report.
- **4.2/4.3** — `graft init` and a fresh-session statusline check in the pilot project.

---

## Run record — 2026-09-20, headless (`claude -p`), worktree `swarm/plan-505`

**A measurement run. No code changed, nothing committed, nothing ticked — on purpose.**
Phases 1–3 and 5.1–5.6 were already shipped and merged to `main` (PRs #322, #323, #324,
#329, #332, #350). The only two open items are both clock-bound, and both were read
today.

| item | clock | result |
|---|---|---|
| **5.7** — second project (WorkCo), 7-day comparison | expired 2026-09-16 | **VOID** — WorkCo ran 0 sessions in the window (1 since). No comparison exists. Left unticked. |
| **4.4 / 4.5** — pilot read-out + go/no-go | closes 2026-09-22 | **not read** (day 12 of 14). Interim check only. |

### The finding this run exists to surface

**Phase 4's decision rule cannot be satisfied on 2026-09-22, and the reason is the
plan's own recorded risk.** The rule requires the pilot window's session count to sit
within ±30% of the prior window — 57–107 against a baseline of 82. project-e has
run **12 sessions** since enablement (2026-09-09 → 09-20), and the share has moved
39.6% → 38.6%, about one point, on a fifth of the baseline's traffic. Two more days
cannot close an 85% shortfall.

The same shape sank 5.7 independently: WorkCo, the designated second project, went
from 13 sessions in its baseline fortnight to 0 in its measurement week. Both pilots
were assigned to projects that then stopped being worked on. The "pilot contamination"
risk in this README's Risks section is precisely what occurred, in its harshest form —
not a workload *shift* but a workload *stop*.

### Decision required from the operator (not taken here)

Three routes, detailed with numbers in the phase docs' Completion Reports:

1. **Extend both clocks** until each post-enablement window carries an admissible
   denominator. Keeps the rule intact; costs wall-clock.
2. **Re-baseline on equal session counts** (first N before vs first N after, N = 12).
   Available 09-22, but it is a *rule change* and must be recorded as one.
3. **Move the measurement to a busy project.** `ProjectC` — 17 723 tool calls over
   the last 14 days, 50.9% share, active daily, `graft-pack` not yet enabled, so a
   clean baseline already exists. `ProjectA` (4 059 calls, 45.2%) is the fallback.

What this run recommends *against*: reading 09-22 and closing the plan under **SC-9**.
SC-9 is the no-go branch and needs a measured no-go; a 12-session denominator the
plan's own guard calls inadmissible is not one. **SC-6 and SC-9 stay open.**

### Two open deferrals were discharged as already-done

- Phase 5's outstanding `npm run build` / `tsc --noEmit` — done by CI: PR #329 targeted
  `main` and `swarmery-ci / build` (which runs `npm ci && npm run build`) passed on it.
- Phase 5's duplicate `graft init` hooks in project-e — done in that repo's PR #115.

### Bonus finding — the account-blind plugindrift defect, reproduced with evidence

The dashboard reports `graft-pack` as `missing` for WorkCo ("installed only for
/Volumes/Work/project-e") while the pack is in fact installed user-scope in
`~/.claude-work` and enabled in that project's `settings.json`.
`plugindrift.ResolveInstalled` shells `claude plugin list --json` under the daemon's own
`CLAUDE_CONFIG_DIR` (`~/.claude`), so a per-account install is invisible to it. Same
class as the already-known "plugindrift is account-blind" defect; **not fixed here**,
out of this plan's scope, recorded as evidence.
