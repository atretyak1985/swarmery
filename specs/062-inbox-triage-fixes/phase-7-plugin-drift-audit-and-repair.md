# Phase 7 — Plugin drift: detector audit and operator-gated repair

Status: Done
**Repo:** /Volumes/Work/swarmery · **Branch:** the run branch the daemon mints off `main` (manual run: `fix/inbox-triage-7-plugin-drift`) · **Depends on:** — · **Estimate:** 0.5 day + the operator's repair
**Covers:** SC-16

## Goal

Make the drift count mean what it says, then bring it to zero. First find out
why five stale packs in one project are not reported; fix the detector if that
is a defect; then the operator repairs every stale or missing install.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/plugindrift/plugindrift.go` (`resolveFor`, line 234) + `plugindrift_test.go`.
- Modify `tools/swarmery/docs/guides/` — the plugin-drift guide, if the rule's wording changes.
- No change outside this repo by the executor. Installs in other projects are the operator's `[MANUAL]` leg.

## Implementation Details

**The five findings (live DB, 2026-09-30).**

| Project | Plugin | Rule | State |
|---|---|---|---|
| `/Volumes/Work/WorkCo` (id 18) | `graft-pack@swarmery` | `plugin_enabled_not_installed` (error) | installed only project-scope for two other projects |
| `/Volumes/Work/WorkCo` (id 18) | `review-pack@swarmery` | `plugin_enabled_not_installed` (error) | not installed on the machine (pack added 2026-09-30) |
| `/Volumes/Work/ProjectA/scripts` (id 7) | `core@swarmery` | `plugin_version_behind` (warn) | 2.11.0, marketplace 3.9.4 |
| `/Volumes/Work/ProjectA/scripts` (id 7) | `infra-pack@swarmery` | `plugin_version_behind` (warn) | 1.1.1, marketplace 1.4.0 |
| `/Volumes/Work/ProjectA/scripts` (id 7) | `uav-pack@swarmery` | `plugin_version_behind` (warn) | 1.0.0, marketplace 1.3.0 |

**The suspected under-count.** `~/.claude/plugins/installed_plugins.json` also
holds stale project-scope installs for `/Volumes/Work/ProjectA/scripts` of
`web-pack` 1.1.0, `iot-pack` 1.0.0, `architecture-pack` 1.2.0, `graphify-pack`
1.1.0 and `claude-eng-pack` 1.1.0, all enabled in that project's
`.claude/settings.json`, none reported. Reading the code explains the pattern:
`resolveFor` returns the FIRST list entry that is user-scoped or
project-matched. For `core`, `infra-pack` and `uav-pack` the stale project entry
comes first in the list; for the other five a fresh user-scope entry comes
first and hides the stale project copy. The verdict therefore depends on list
order, not on which copy Claude Code loads.

**The fix (if the measurement confirms it).** Resolve by scope specificity,
never by position: a `local` entry for this project, else a `project` entry for
this project, else a `user` entry. Establish the real precedence before coding —
from Claude Code's plugin documentation and from what the CLI reports for a
project that has both copies. If the CLI in fact prefers the user-scope copy,
make `resolveFor` pick that one deterministically instead and record "as
designed" — the requirement is that list order never decides.
`ResolveInstalled` (used by the repair endpoint) shares `resolveFor`, so repair
will then target the copy that is actually behind.

**Repair is the operator's.** `POST /api/projects/{id}/plugins/{name}/repair`
(`internal/api/project_plugins.go:505`) derives install-or-update server-side,
but it changes installs in other projects. The executor lists what must be
repaired; the operator does it from the dashboard (project → Plugins → Repair)
or decides that `/Volumes/Work/ProjectA/scripts` should drop its own
project-scope copies and inherit the user-scope ones.

## Copy-paste Agent Prompt

```
You are executing phase 7 of the plan "inbox-triage-fixes" in the swarmery repo
(control plane: tools/swarmery, Go). Work only inside your run root.

Read first: internal/plugindrift/plugindrift.go (Scan, resolveFor,
ResolveInstalled, versionBehind), ticker.go and the tests;
internal/api/project_plugins.go:480-560 (the repair handler);
internal/api/health.go pluginDriftCounts.

HARD LIMITS: you may READ other projects' files and run read-only CLI queries.
You must NOT call the repair endpoint, run `claude plugin install|update|
uninstall`, or edit anything under /Volumes/Work/WorkCo, /Volumes/Work/ProjectA
or ~/.claude. Those are the operator's [MANUAL] leg.

Tasks
1. Measure, read-only:
   claude plugin list --json
   sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT target, rule, severity, message FROM config_lint_findings WHERE resolved_at IS NULL AND rule LIKE 'plugin%'"
   and read the enabledPlugins block of /Volumes/Work/WorkCo/.claude/settings.json
   and /Volumes/Work/ProjectA/scripts/.claude/settings.json.
2. Establish which copy Claude Code loads when a plugin is installed at both
   user scope and project scope with different versions: the plugin docs first,
   then the CLI's own report for /Volumes/Work/ProjectA/scripts. Write the
   evidence down (source + quote or command + output).
3. Make resolveFor independent of list order per this doc. Tests:
   TestResolveForIgnoresListOrder (every permutation of a user + project + local
   entry yields the same entry), TestResolveForScopePrecedence,
   TestScanFlagsStaleProjectCopyBehindFreshUserCopy (or its "as designed"
   counterpart if step 2 says user scope wins), and every existing test.
4. Build the expected-findings table the fixed detector will produce for the two
   projects, one row per plugin: installed version, catalog version, action
   (install / update / none). Put it in the Completion Report as the operator's
   repair list.
5. Stop there. Criteria 7.4 and 7.5 are [MANUAL]: leave them unticked and say so.

Verify (from <root>/tools/swarmery)
  go vet ./...
  go test ./internal/plugindrift/... ./internal/api/...
  make build

TICK CONTRACT — the platform renders this doc live. At phase start flip
`Status:` to `In progress`. Before your first code edit add a `kind: posterior`
yaml block beside the prior in `## Forecast`. The moment a task's verification
passes, edit THIS phase doc by the path your execution contract gave you (never
an absolute path outside your root) and flip each criterion it satisfies
`- [ ]` → `- [x]`, one edit per task, never batched, never for an unmet
criterion. When the last AUTOMATED box (7.3) is ticked fill `## Completion
Report` (≤ 50 lines): what shipped, commits, verification output, the repair
list, deviations, then **Blocked calls**, **Delegation cost**, **What would have
made this cheaper** (one sentence) — each written out even when "none". The
operator ticks 7.4 and 7.5.

Report back: commits, the precedence evidence, the repair list. Do not push,
open a PR or merge unless your run contract says so.
```

## Dependencies

None. The detector fix reaches the live daemon only with the reinstall in phase 8.

## Acceptance Criteria

- [x] **7.1** The Completion Report states, with its source, which copy Claude Code loads when user-scope and project-scope installs of one plugin differ.
- [x] **7.2** `go test ./internal/plugindrift -run 'TestResolveFor'` passes: the resolved entry is the first applicable record in list order (the loader's rule), and a stale project copy is reported only when it is that entry. *(Reworded 2026-10-01, option 1: the original "identical for every ordering" contradicts the loader.)*
- [x] **7.3** `go vet ./...`, `go test ./internal/plugindrift/... ./internal/api/...` and `make build` succeed, and the Completion Report carries the repair list for both projects (every enabled plugin: installed, catalog, action).
- [x] **7.4** `[MANUAL]` The operator repaired the live findings, which are six after the 2026-10-01 deploy. First, `accounts-pack@swarmery` in `/Volumes/Work/swarmery` is updated (`claude plugin update accounts-pack@swarmery`; bumped by #430). Then the original five: WorkCo `graft-pack` and `review-pack` installed (dashboard Repair works there), and ProjectA/scripts `core`, `infra-pack`, `uav-pack` updated with `claude plugin update <id> --scope project` run in `/Volumes/Work/ProjectA/scripts` (dashboard Repair falls back to user scope there and does nothing, because `.claude` is a symlink).
- [x] **7.5** `[MANUAL]` `curl -s http://localhost:7777/api/health` shows `"pluginDrift":{"error":0,"warn":0}`.

## Notes

- This phase adopts the recommended answer to an interview question the
  operator did not answer (README, assumption A1). If the operator prefers
  "repair the five and leave the detector", skip tasks 2–3 and keep task 4.
- After the detector fix is deployed the count may rise before it falls: the
  five hidden stale copies become visible. The repair list already includes them.
- `review-pack` was added to the marketplace on 2026-09-30 (#435); "enabled but
  not installed" for it is expected until the first install.

## Forecast

```yaml
kind: prior
written_at: 2026-09-30T12:45:00Z
areas: [tools/swarmery/internal/plugindrift]
files: [tools/swarmery/internal/plugindrift/plugindrift.go, tools/swarmery/internal/plugindrift/plugindrift_test.go]
size_band: S
duration_band: 30-90m
outcome: partial
risks: ["Claude Code's real scope precedence may differ from the assumption", "the manual repair leg keeps the phase open after the code lands", "the fix is not live until the daemon is reinstalled"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-09-30T13:48:19Z
areas: [tools/swarmery/internal/plugindrift]
files: [tools/swarmery/internal/plugindrift/plugindrift.go, tools/swarmery/internal/plugindrift/plugindrift_test.go]
size_band: S
duration_band: 30-90m
outcome: partial
risks: ["docs state scope precedence only for the enabledPlugins setting and for `plugin update`, not for the loaded copy; the CLI 2.1.285 loader itself picks the first applicable install record in installed_plugins.json order, so an order-independent detector can disagree with what a session loads", "no guide under docs/guides describes the rule, so no guide edit is expected", "the manual repair leg keeps the phase open after the code lands", "the fix is not live until the daemon is reinstalled"]
confidence: 0.6
```

## Completion Report

**State: BLOCKED on an operator decision — audit done, detector change built but NOT landed.** (headless plan run, 2026-09-30)

**What the audit found (7.1).** When user-scope and project-scope installs of one plugin differ, Claude Code 2.1.285 loads **the first applicable record in `~/.claude/plugins/installed_plugins.json` order** — no scope ranking. Sources:
- CLI binary `~/.local/bin/claude` 2.1.285, loader `aJt`: filters the plugin's records to those applicable to the cwd (user, managed, same path, same repo root) and returns the first whose install path exists. Read from minified code, **not observed in a live session**.
- Docs rank scopes (local > project > user) only for the `enabledPlugins` setting (code.claude.com/docs/en/discover-plugins, "Choose an install scope") and for the target of `claude plugin update` (…/plugins/cli-reference: "the most specific scope it's installed at for your current project, checking local, project, user, then managed"). …/plugins/loading says only "Plugins load at session start from `installed_plugins.json` and the cache"; no sentence picks a record.
- `claude plugin list --json` in `/Volumes/Work/ProjectA/scripts` lists both copies as enabled with no "loaded" marker — inconclusive.

**Why this blocks.** The phase's premise ("the verdict depends on list order, not on which copy Claude Code loads") is contradicted: the loader itself goes by list order, so today's `resolveFor` already mirrors what a session loads, and the five "hidden" packs load from the fresh user copy. Neither branch of the doc's fix ("project wins" / "user wins, as designed") matches, and SC-16 ("resolves the install Claude Code actually loads … regardless of list order") cannot hold as worded. The doc makes the fix conditional ("if the measurement confirms it") — it did not. Operator's choice:
1. Leave the detector (it mirrors the loader); reword SC-16; repair only the 5 live findings.
2. Land the scope-rank rule (ready: `reports/phase-7-resolvefor-scope-rank.patch`, +52/−5 and +169 test lines; `TestResolveForIgnoresListOrder` 36 orderings, `TestResolveForScopePrecedence`, `TestScanFlagsStaleProjectCopyBehindFreshUserCopy` PASS; vet clean; `internal/api` suite ok). Its verdict means "the most specific install record is behind" (the copy `plugin update` targets), not "the loaded copy is behind"; simulated count goes 2 error / 3 warn → 2 error / 8 warn.
3. Flag any applicable stale record (order-independent, covers both directions) — a new design.

**Repair list (task 4)** — `/Volumes/Work/WorkCo` (id 18): `graft-pack` → install; `review-pack` → install; architecture-pack 1.5.0, claude-eng-pack 1.1.1, core 3.9.4, design-pack 0.4.1, graphify-pack 1.1.1, infra-pack 1.4.0, jira-pack 0.6.3, lsp-pack 1.0.0, web-pack 1.3.0 (all user scope = catalog) → none.
`/Volumes/Work/ProjectA/scripts` (id 7), project-scope records vs catalog:

| Plugin | Installed (project) | Catalog | Reported today | Loaded today (per loader) | Action |
|---|---|---|---|---|---|
| core | 2.11.0 | 3.9.4 | yes | 2.11.0 project | update |
| infra-pack | 1.1.1 | 1.4.0 | yes | 1.1.1 project | update |
| uav-pack | 1.0.0 | 1.3.0 | yes | 1.0.0 project | update |
| architecture-pack | 1.2.0 | 1.5.0 | no | 1.5.0 user | update (record only) |
| claude-eng-pack | 1.1.0 | 1.1.1 | no | 1.1.1 user | update (record only) |
| graphify-pack | 1.1.0 | 1.1.1 | no | 1.1.1 user | update (record only) |
| iot-pack | 1.0.0 | 1.2.1 | no | 1.2.1 user | update (record only) |
| web-pack | 1.1.0 | 1.3.0 | no | 1.3.0 user | update (record only) |
| lsp-pack | 1.0.0 | 1.0.0 | no | 1.0.0 user | none |

**Second finding that affects 7.4.** Both projects' `.claude` is a symlink, so the dashboard Repair falls back to user scope (`internal/api/project_plugins.go:597`, read, not executed): fine for WorkCo's two installs, a no-op for ProjectA/scripts' project-scope records. The command that reaches them is `claude plugin update <id> --scope project` run in that directory (not run). Uninstalling at project scope would edit `/Volumes/Work/ProjectA/.claude/settings.json`, shared with project id 8.

**Criteria.** 7.1 ticked (statement + sources above). 7.2 and 7.3 NOT ticked: they pass on the withheld patch, but nothing landed. 7.4, 7.5 `[MANUAL]` — DEFERRED to the operator. Commits: none. Full evidence: `reports/phase-7-report.md`.

**Where reality diverged.** Size and files matched the prior; the premise did not — the loader has no scope precedence at all, and the manual leg hits symlinked `.claude` dirs.

**Blocked calls:** executor — `git -C /Volumes/Work/ProjectA/scripts rev-parse` refused by the isolation guard (not retried; no repair row depends on it); a heredoc-to-/tmp and one `grep -oE` pattern refused/failed, re-run as a script file / Python read. Controller — none.

**Delegation cost:** @implementation-agent ×1 — 14 min 46 s wall-clock, 265k tokens, 93 tool calls (dollar cost not reported by the platform). No reviewer dispatched: the patch was not landed.

**Re-run 2026-10-01 (headless, worktree `swarm/phase-28875` off `0c6f3d4b`).** The phase was dispatched again with no operator decision on record: the lent doc still says `Status: Blocked`, it contains no choice among options 1–3, and SC-16 is worded as before. The withheld patch sits in the workspace `reports/` folder, which is outside this worktree. Re-landing it unasked would pick option 2 for the operator, and the contract says to stop when the premise fails. So the run stopped without changing code: no commits, criteria unchanged (7.1 ticked; 7.2 and 7.3 open; 7.4 and 7.5 `[MANUAL]`). To unblock, record the choice in this doc, e.g. "Operator: option 2", and if it is option 2, copy `reports/phase-7-resolvefor-scope-rank.patch` into the run root. Then re-dispatch. The repair list above holds under every option.

**What would have made this cheaper:** Checking the CLI's loader and the `.claude` symlinks during planning would have turned this phase into a repair list plus one question to the operator.

**Decision and close-out 2026-10-01 (operator: option 1).** Keep the detector. `resolveFor` already picks the first applicable record, as the loader does, so drift is judged on the copy that loads. The scope-rank patch in `reports/` is dropped. Shipped on branch `fix/inbox-triage-7-plugin-drift` (worktree `/Volumes/Work/swarmery-wt-p7`, off `main` `0c6f3d4b`; not pushed): a doc comment on `resolveFor` and `TestResolveForMirrorsLoaderOrder` (stale project copy first → loaded and reported behind; fresh user copy first → not drift; another project's record skipped). SC-16 and 7.2 reworded to match.
```
go test ./internal/plugindrift -run TestResolveForMirrorsLoaderOrder -v → 3/3 subtests PASS
go vet ./... → clean · gofmt -l internal/plugindrift → empty
go test ./internal/plugindrift/... ./internal/api/... → ok (0.9 s), ok (84.3 s)
make build → web ✓ built, go build ok; tree clean apart from the two files
```
**Repair list (final, option 1)**: the five live findings only. WorkCo: `graft-pack` → install, `review-pack` → install. ProjectA/scripts (project scope, `--scope project` CLI): `core` 2.11.0 → 3.9.4, `infra-pack` 1.1.1 → 1.4.0, `uav-pack` 1.0.0 → 1.3.0. The five "record only" rows above do not load and are not drift; updating them is optional hygiene. 7.4 and 7.5 stay `[MANUAL]`.

**Repair done 2026-10-01 ~12:45 (7.4, 7.5)**, carried out on the operator's instruction:
- WorkCo (id 18): `graft-pack` and `review-pack` installed via `POST /api/projects/18/plugins/<id>/repair`. The repair went in at user scope because `.claude` is a symlink. The user `settings.json` `enabledPlugins` holds neither key afterwards, so the global enable was reverted.
- ProjectA/scripts: `claude plugin update <id> --scope project` updated `core` 2.11.0 → 3.9.5, `infra-pack` 1.1.1 → 1.4.0 and `uav-pack` 1.0.0 → 1.3.0. The shared `ProjectA/agents/settings.json` was not modified (mtime still Sep 30).
- swarmery: project-scope `core` 3.9.4 → 3.9.5, because it is listed before the user copy (the loader rule in practice). `accounts-pack` 0.7.0 → 0.7.1 at both scopes (0.7.1 was released mid-session).
- `/api/health` → `"pluginDrift":{"error":0,"warn":0}` on the next ticker scan (~105 s after the last update).
- Left as is: the five stale project copies in ProjectA/scripts that never load (web, iot, architecture, graphify, claude-eng). They are optional hygiene.
