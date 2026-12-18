# Phase 17 — GitHub inbox routine
Status: Done
**Covers:** SC-18
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-17-github-inbox` · **Depends on:** — · **Estimate:** M (1 day)
**Verify:** normal
**Review:** on

## Goal

New GitHub issues and PR comments reach planning as drafts without anyone copying them (D5, D24, D40). A seeded routine runs every 2 hours: for every project with a `prReview` block in `.claude/project.json`, for every repo in `prReview.repos`, using the repoprovider credstore token (isolated `GH_CONFIG_DIR`), it lists open issues and open PRs with comments since the last successful run, and upserts one triage board card per item labelled `github:<owner>/<repo>#<n>`; new comments are appended to the card description as `<ts> @author: …` (last 10 + link) and the card returns to `triage` with a «new comment» marker. Projects without a token are skipped with an explicit line in `routine_runs.detail`. Cards never start on their own (triage ≠ todo).

## Files to Create

- `tools/swarmery/internal/ghinbox/ghinbox.go`, `ghinbox_test.go` — `Sync(ctx, db, project, since) Report{Created, Updated, Skipped, Reason}` using `gh api` through the repoprovider exec wrapper; stub-based tests (fixture JSON for issues/PRs/comments).
- `tools/swarmery/config/routines/github-inbox.json` — seeded routine: every 2 h, step `command` `swarmery ghinbox sync --all`, then an `ai-prompt` Haiku step that writes a one-line summary per project (no decisions).
- `tools/swarmery/testdata/fixtures/ghinbox/{issues.json, prs.json, comments.json}`.

## Files to Modify

- `tools/swarmery/internal/taskcap/taskcap.go` — `UpsertByLabel(label, title, description, column)`: returns created/updated; moving a non-triage card back to `triage` on update; keep the «never todo» invariant.
- `tools/swarmery/cmd/swarmery` — `ghinbox sync [--project id|--all] [--since ts] [--dry-run]`.
- `tools/swarmery/internal/routines/seed.go` — register the routine; `routine_runs.detail` carries the per-project report.
- `tools/swarmery/internal/repoprovider` — expose a `ReadOnlyGH(project)` runner that uses the stored token and refuses write verbs.
- `tools/swarmery/web/src/pages/Board.tsx` — label chip `github:…` links to the item; «new comment» marker.
- `overlays/_schema/project.schema.json` — no change (prReview reused); document the behaviour in `plugins/review-pack/README.md` and the daemon README.

## Implementation Details

- `since` = `MAX(routine_runs.finished_at)` of successful runs of this routine for the project, else 24 h ago on first run.
- Dedupe key = label; description append is bounded (last 10 comments); longer history lives on GitHub (link).
- Closed items are left as they are; a card for a closed issue is not re-opened.
- `gh api` pagination: `--paginate` with a 500-item cap per run; beyond that, `Report.Reason` says so.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-17-github-inbox from main. Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/taskcap/taskcap.go; tools/swarmery/internal/repoprovider/{exec.go,config.go,credstore}; tools/swarmery/internal/routines/{seed.go,step.go,executor.go}; tools/swarmery/config/routines/inbox-triage.json; overlays/_schema/project.schema.json (prReview); plugins/jira-pack/skills/swarmery-board-card/SKILL.md (idempotent label precedent); tools/swarmery/web/src/pages/Board.tsx.

Tasks:
1. taskcap.UpsertByLabel (create or update by label; update returns the card to triage with a new-comment marker; never todo); tests.
2. repoprovider ReadOnlyGH runner (stored token, isolated GH_CONFIG_DIR, write verbs refused); test that `gh api -X POST` is refused.
3. internal/ghinbox Sync per project/repo: issues + PRs + comments since `since`; one card per item; append comments (≤10 + link); skipped-without-token report; tests on the fixtures with a stub runner (two runs → no duplicates; new comment → card back to triage).
4. cmd/swarmery ghinbox sync (--all, --project, --since, --dry-run printing the cards it would write).
5. Seed routine config/routines/github-inbox.json (every 2 h; command step + haiku summary step); seed registration + test; routine_runs.detail carries the report.
6. Board: label chip + new-comment marker; uk+en; vitest. Docs: plugins/review-pack/README.md and tools/swarmery/README.md (daemon) describe the routine and the token requirement.
7. Dry run against the swarmery project (it has prReview and a stored token after the landing plan): `swarmery ghinbox sync --project <id> --dry-run` and paste the would-write list into the Completion Report.

Verify:
- cd tools/swarmery && go test ./internal/ghinbox/... ./internal/taskcap/... ./internal/repoprovider/... ./internal/routines/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- python3 -m json.tool tools/swarmery/config/routines/github-inbox.json

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, the dry-run list. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

None. Independent of the critical path.

## Acceptance Criteria

- [x] `UpsertByLabel` creates once and updates after; an update moves the card back to `triage` with the marker; never `todo` (tests)
- [x] `ReadOnlyGH` refuses write verbs (test); uses the stored token in an isolated config dir
- [x] `Sync` on fixtures: one card per issue/PR; comments appended ≤ 10 + link; second run creates nothing; a project without a token → `Skipped` with reason (tests)
- [x] `ghinbox sync --dry-run` prints the would-write list; seeded routine valid and registered (seed test)
- [x] Board shows the `github:` chip and the new-comment marker; `npm test` + `npm run build` green
- [x] dry run on the swarmery project listed in the Completion Report
- [x] [MANUAL] after install: two live runs 2 h apart create no duplicates and a fresh PR comment returns its card to triage (evidence under `### Live check <date>`)
- [x] [LAND] PR for feat/vnt-17-github-inbox merged into main

## Notes

- Drafts never run by themselves; dispatch only takes `todo` (idea boundary).

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/ghinbox, tools/swarmery/internal/taskcap, tools/swarmery/internal/repoprovider, tools/swarmery/internal/routines, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/ghinbox/ghinbox.go, tools/swarmery/internal/taskcap/taskcap.go, tools/swarmery/config/routines/github-inbox.json]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["gh api rate limits on repos with many PR comments", "prReview.repos keys are repo names, owner is separate — build owner/repo correctly"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T21:05:00Z
areas: [tools/swarmery/internal/ghinbox, tools/swarmery/internal/taskcap, tools/swarmery/internal/repoprovider, tools/swarmery/internal/routines, tools/swarmery/internal/store, tools/swarmery/cmd/swarmery, tools/swarmery/web/src/workspace, tools/swarmery/web/src/locales, tools/swarmery/config/routines, plugins/review-pack]
files: [tools/swarmery/internal/ghinbox/ghinbox.go, tools/swarmery/internal/taskcap/upsert.go, tools/swarmery/internal/repoprovider/readonly_gh.go, tools/swarmery/internal/routines/executor.go, tools/swarmery/internal/routines/seed.go, tools/swarmery/internal/store/board_tasks.go, tools/swarmery/cmd/swarmery/ghinbox_cli.go, tools/swarmery/web/src/workspace/TaskCard.tsx, tools/swarmery/web/src/workspace/boardModel.ts, tools/swarmery/config/routines/github-inbox.json]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["the routine is fleet-wide, so 'since per project' has no column to live in — derived from the routine's last ok run (started_at, not finished_at, or comments posted during the summary step are lost)", "the ai-prompt step cannot see the command step's output today — needs a {{previous_output}} placeholder in the executor, and that output must carry no GitHub-authored text (prompt injection into a tool-enabled headless run)", "labels with ':' '/' '#' fail the HTTP label charset — the github label must only ever be written by the internal path", "an update must not yank a dispatcher-owned card (in_progress / worktree) back to triage", "the swarmery project's committed project.json has no prReview block, so the dry run may only show a skip line"]
confidence: 0.6
```

## Completion Report

**Shipped** (8 commits on `swarm/phase-42812`, base `7059bd57`; 32 files, +3220/−28):
`bcbc3054` taskcap.UpsertByLabel + origin `github` · `dd426d58` repoprovider.ReadOnlyGH · `443f2740` internal/ghinbox + fixtures · `00c5d479` `swarmery ghinbox sync` · `816d2a4d` seed `config/routines/github-inbox.json`, `{{previous_output}}`, `ShippedSeedFiles` · `f784382f` board chip + «new comment» marker (uk+en) · `a99dd697` docs (daemon README, review-pack README, review-pack 0.1.1) · `e66b9931` regenerated site counts (115→116 Go packages).
- `UpsertByLabel` (`internal/taskcap/upsert.go`): one queue card per (project, label); create goes through `store.InsertBoardTask` with capture_key `label:<project>:<label>` (insert race-safe); an update rewrites title/prompt, adds `new-comment`, returns the card to triage (status queued, archived_at cleared). Never todo: born-in todo/in_progress refused; an in_progress or worktree-holding card keeps its column.
- `ReadOnlyGH` (`internal/repoprovider/readonly_gh.go`): only `gh api`, GET/HEAD, no `-f/-F/--field/--raw-field/--input` (gh turns those into POST), no graphql, Accept/X-GitHub-Api-Version headers only; refused before a process starts. Needs a stored token (`credstore.Env`: GH_TOKEN + isolated GH_CONFIG_DIR) — never the operator's gh login.
- `ghinbox.Sync`: per repo three paginated listings (issues incl. PRs, issue comments, review comments) since `since`; a card per open item that is new or has a new human comment; newest 10 comments `<ts> @author: … — <link>` + thread link; bots and old edited comments are not new; closed items ignored; 500 per listing cap named in the reason. `Report.Line` carries counts/config names only.

**Verification** (all run in this worktree):
- `go test ./internal/ghinbox/... ./internal/taskcap/... ./internal/repoprovider/... ./internal/routines/... -timeout 30m` → all `ok` (ghinbox 3.3s, taskcap 7.8s, repoprovider + 6 subpkgs, routines 15.6s); `go vet ./...` clean.
- `npm run build` → `✓ built`; `npm test` → `Test Files 108 passed (108) · Tests 1159 passed (1159)`; `python3 -m json.tool …/github-inbox.json` ok.
- Full `go test ./...`: 111 ok, 2 FAIL (`internal/api` TestPhaseRun_OptionalBody_*, `internal/phaserun` TestStart_*Model*) — caused by this headless session inheriting `SWARMERY_ROUTE_PHASERUN=active`; with it and `SWARMERY_ROUTE_POLICY` unset both packages pass (api 273.7s, phaserun 112.4s). Not this diff.
- `scan-flavor.sh` ✓ clean · `apply-counts.sh --check` exit 0 (after `e66b9931`) · `check-coverage.sh` 111/111 · `validate-agent-refs.sh` 0 problems.

**Dry run** — `swarmery ghinbox sync --project 11 --dry-run` (project `-Volumes-Work-swarmery`, live DB):
`-Volumes-Work-swarmery: skipped — no prReview block (owner + repos) in .claude/project.json`
The premise "it has prReview" does not hold. A stored token does exist (`~/.swarmery/secrets/vcs-github.com.env`), so the same dry run was repeated through a scratch DB whose project declares `prReview {owner: atretyak1985, repos: {swarmery}}` — live, read-only, against GitHub:
```
would create github:atretyak1985/swarmery#642  PR …#642: verify-not-trust: Phase 9 — review-incomplete + second round
would create github:atretyak1985/swarmery#643  PR …#643: verify-not-trust: Phase 11 — Stalled-phase detector
would create github:atretyak1985/swarmery#644  PR …#644: verify-not-trust: Phase 4 — Protected-path diff check + guard.log → phase_decision
would create github:atretyak1985/swarmery#645  PR …#645: verify-not-trust: Phase 13 — Blast radius in the planner
would create github:atretyak1985/swarmery#646  PR …#646: verify-not-trust: Phase 15 — Cache-cold prediction + cold_restart fact
swarmery-prreview-scratch: would have created 5 · updated 0 · unchanged 0 · repos atretyak1985/swarmery · since 2026-10-21T21:10:35Z
```
Two real syncs into that scratch DB: `created 5`, then `created 0 · updated 0 · unchanged 5`; 5 rows, all triage/github. Scratch dir deleted.

**Deviations.** `since` = START (not finish) of the last ok run — the finish would lose comments posted during the summary step; overlap is deduped by comment link. The routine is fleet-wide, so the window is per routine, not per project. Executor gained `{{previous_output}}` (the Haiku step had no way to see the sync's output). New origin `github` (else cards read "added by hand"). UI landed in `workspace/TaskCard.tsx` + `boardModel.ts` (where the chip renders), not `pages/Board.tsx`. Marker shows only in triage. A comment counts as new only if created ≥ since and not by a Bot. Title-only edits on GitHub do not update a card.

**Where reality diverged.** Forecast L/90m–4h held; the extra surface was the executor placeholder, the origin, and the counts regeneration.

**Blocked calls:** none. **Delegation cost:** none (no subagents). **What would have made this cheaper:** the plan stating that swarmery's project.json has no prReview block, and that daemon-spawned runs carry `SWARMERY_ROUTE_*` env that breaks two test packages.
