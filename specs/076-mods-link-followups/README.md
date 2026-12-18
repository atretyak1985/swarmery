# mods-link-followups — follow-ups of the archived mods-swarmery-link plan

**Started:** 2026-10-19 · **Status:** archived

## Objective

Close the follow-ups of the archived plan `mods-swarmery-link`
(`/Volumes/Work/swarmery-workspace/swarmery/workspace/archive/2026/10/13/mods-swarmery-link/plan/SUMMARY.md`,
Follow-ups 1–10 and Close-out 11–14) and turn its retrospective lessons 1–6
(`.../phases/09-retrospective.md`) into shipped changes. Start with the one live
incident nobody explained: the daemon stalled under load (`/api/health` 18–60 s,
60× `link ingest: begin: context canceled`, 1.4 GB DB). Each phase is one small PR.

## Architecture decisions (grounded in code read on 2026-10-19)

- **D-A: the link-ingest stall is investigated before anything is fixed.** The DB
  pool has one connection (`tools/swarmery/internal/store/store.go:38`
  `db.SetMaxOpenConns(1)`, `busy_timeout(5000)`). `link.Ingest`
  (`tools/swarmery/internal/link/events.go:153`) runs `db.BeginTx(r.Context())`. The
  mod's client gives up after 5 s (`plugins/swarmery-link/hooks/lib/client.ts:10`
  `REQUEST_TIMEOUT_MS = 5_000`). The leading hypothesis is that something else holds
  the only connection for a long time, so `begin` waits until the client disconnects.
  `/api/health` (`internal/api/health.go:121`) makes ≥3 queries on the same pool, so
  it would stall the same way. Phase 1 proves or disproves this and leaves a
  reproduction script behind. Phase 2 makes that script pass.
- **D-B: stale `.git/index.lock` in the primary checkout = optional locks.** `git
  status` takes `index.lock` to refresh the index unless `GIT_OPTIONAL_LOCKS=0` is
  set. A process killed mid-call leaves the lock as a 0-byte file. Callers that set
  no such env: `plugins/core/statusline/statusline.sh:317` (`git status --porcelain`
  on every refresh; Claude Code kills a slow statusline),
  `tools/swarmery/internal/worktree/git.go:64` (`ExecGit.Run`, timeout kill),
  `internal/archmap/git.go:263` (5 s deadline), `internal/wtjanitor/git.go:32`. The
  memlint, handoff and claudeacct callers already set it.
- **D-C: `make install` vs lent `node_modules`.** `internal/worktree/deplend.go`
  symlinks the primary checkout's `node_modules` (including the nested
  `tools/swarmery/web/node_modules`) into worktrees. `tools/swarmery/Makefile`
  `build-web` always runs `npm ci`, which deletes that tree. The install lock (same
  Makefile) serialises installs but does not help with lent trees. Fix: run `npm ci`
  only when the lockfile hash changed (a stamp file), and refuse when a reinstall is
  needed while a live worktree borrows the tree.
- **D-D: migration numbers are checked in CI against `origin/main`**, whatever base
  the PR has (stacked PRs target `feat/**`). The script lives at
  `tools/swarmery/scripts/check-migration-numbers.sh`, beside
  `check-landing-gates.sh`, and runs as a `swarmery-ci.yml` step.
- **D-E: lessons 1, 3, 4, 5, 6 land in core** (`plugins/core/agents/planner.md`,
  `plugins/core/skills/workspace-plans/resources/plan-format.md`,
  `plugins/core/skills/run-plan/resources/*.md`, the new
  `plugins/core/bin/land-stack.sh`, and a spike-matrix template). They ship with a
  core semver bump plus marketplace `metadata.version`. Core must stay
  vendor-neutral, so the config-channel facts (G1–G3) are copied into a neutral core
  resource, `workspace-plans/resources/config-channels.md`, rather than linked to
  `tools/swarmery/docs/`.
- **D-F: lesson 5's lint lives in the dashboard.** It goes in
  `web/src/pages/plans/CriterionLint.tsx`, next to the `[LAND]`/`[MANUAL]` hint,
  and is non-blocking like that hint. The daemon's `phaserun/plan_review.go` runs
  only once a plan is complete, which is too late.
- **D-G: `/api/hooks/{permission-request,stop,session-start}` move behind the link
  bearer token.** Today they have only `requireLocalOrigin`
  (`internal/api/routes.go:268,269,313`). Their one caller is
  `internal/hookshim/shim.go:216`, which ships in the same binary as the daemon, so
  the shim reads `~/.swarmery/link-token` (`link.TokenPath`). On a 401 or 503 the
  shim keeps its existing fail-open path (the native dialog).
  `/api/hooks/routine/{id}/{token}` keeps its own token and is not touched.
- **D-H: claim-conflict blocking goes in swarmery-link, not guard-pack.**
  guard-pack "reads no token and makes no network request" (`docs/MODS.md`), and the
  claims registry is swarmery-link's `$.store` (`hooks/lib/swarm.ts:13`). It is an
  opt-in option, `claimConflicts: off|ask|deny`, default `off`, and it reads the
  permission mode the same way guard-pack does
  (`plugins/guard-pack/hooks/prodguard.ts:95-106`).
- **D-I: lesson 4 is applied inside this plan.** Phases 7, 8 and 11 cross an engine
  process boundary, so each carries a dev-daemon live check (`serve -port 7788`,
  scratch DB and workspace, `SWARMERY_WTJANITOR=0`, `--plugin-dir` + `--settings`)
  as an executable criterion before its `[LAND]` criterion. Evidence is appended to
  the doc as each check finishes.

## Sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Link-ingest stall: instrument, reproduce, root-cause | `phase-1-link-ingest-stall-investigate.md` | — |
| 2 | Link-ingest stall: fix | `phase-2-link-ingest-stall-fix.md` | 1 |
| 3 | Primary-checkout hygiene (optional locks, lent node_modules) | `phase-3-primary-checkout-hygiene.md` | — |
| 4 | CI migration-number check + CodeQL setup | `phase-4-ci-migration-numbers.md` | — |
| 5 | Core planning & landing contract (lessons 1,3,4,5,6) | `phase-5-core-planning-contract.md` | 3 |
| 6 | Dashboard lint: settings-file criteria | `phase-6-settings-criterion-lint.md` | 5 |
| 7 | Auth on /api/hooks/* + shim live leg | `phase-7-hooks-auth.md` | 2 |
| 8 | Swarm correctness (ack race, pendingFor, pid recycling) | `phase-8-swarm-correctness.md` | — |
| 9 | Swarm panel: late delivery + classifier hint | `phase-9-swarm-panel-ux.md` | 8 |
| 10 | Docs & bootstrap (MODS.md+uk on dashboard, init.sh/schema, G1) | `phase-10-docs-bootstrap.md` | 9 |
| 11 | Opt-in claim-conflict blocking in swarmery-link | `phase-11-claim-conflict-blocking.md` | 8, 10 |
| 13 | Quality gate | `phase-13-quality-gate.md` | 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11 |

Phases 3→5 and 8→9→10→11 are chained only to keep the core and swarmery-link
semver bumps, and the edits to `docs/MODS.md`, from colliding. Phase 2 must land
before phase 7, because both touch `internal/api`.

**Critical path:** 8 → 9 → 10 → 11 → 13. Parallel lanes: {1 → 2 → 7}, {3 → 5 → 6}, {4}.
Phase 12 (calibration, Earliest 2026-11-09) and phase 2's 24 h live watch were moved on 2026-10-20 to the follow-up plan `working/2026/10/20/mods-link-live-checks/` (operator decision), so this plan closes with phases 1–11 and 13.

## Operator decisions (the phases assume the recommendation)

- **O-1: enforce the token on `/api/hooks/*` right away (phase 7).** Recommended:
  yes. The shim and the daemon ship in one binary, and a 401 fails open to the
  native dialog. The alternative is one release of accept-and-log first.
- **O-2: where claim-conflict blocking lives (phase 11).** Recommended:
  swarmery-link option `claimConflicts`, default `off`. guard-pack would need the
  registry plus network or token access, which breaks its "no network" promise.
- **O-3: follow-up 11 (raw secrets in the stored `toolUseResult`).** Recommended: a
  separate plan for ingest-side redaction, which would also close the July
  credential-at-rest finding. It is out of this plan.
- **O-4: the pairing link token.** Recommended: defer until remote or devcontainer
  sessions are a requirement.
- **O-5: CodeQL (phase 4).** Recommended: switch off default setup and keep the
  advanced `codeql.yml`, which covers actions, go, js/ts and python, with
  `codeql-swift.yml` for notch. The alternative is deleting `codeql.yml`.

## Pre-mortem (3 likeliest failures → mitigation already in the phases)

1. **Phase 1 cannot reproduce the stall, and phase 2 guesses.** Phase 2 then
   always ships the bounded wait + 503 and adds a 24 h `[MANUAL]` live watch,
   backed by the pool stats.
2. **Live checks get skipped or their evidence lost** (the 2026-10 subagent died).
   Every live check is a separate executable criterion, and its evidence is
   appended before the next check starts.
3. **Version-bump and MODS.md collisions between parallel PRs.** The DAG chains
   3→5 (core) and 8→9→10→11 (swarmery-link and MODS.md), and every bump is
   "next above origin/main".

## Risks

1. **The stall does not reproduce on a DB copy.** Phase 1 then delivers the
   instrumentation (pool stats in `/api/health`, an opt-in pprof listener) and the
   harness. Phase 2's fix is then aimed at the holder that the live goroutine dump
   names after the next occurrence. Phase 1 says this explicitly instead of
   guessing.
2. **Live DB damage during the investigation.** `swarmery backup` migrates the
   source DB (memory note). Copies are made only with `sqlite3 <db> ".backup <dst>"`,
   and nothing runs against `~/.swarmery/swarmery.db` except read-only GETs.
3. **The hooks-auth rollout breaks approvals.** A daemon that reads no token, or a
   shim from an older binary, would 401. The shim fails open to the native dialog
   (no lost approvals), and the phase 7 live check covers that leg.
4. **Two core bumps or two swarmery-link bumps race.** Each phase bumps to the next
   free version above `origin/main` at landing time.
   `scripts/check-plugin-versions.sh` gates it.
5. **Executors write docs outside their worktree, or skip live-check evidence**
   (retro lesson 6). Every live-check prompt says "append evidence immediately".

## Definition of Done

- Every phase 1–11 and 13 has its executable criteria ticked and a filled
  Completion Report. (Phase 12 moved to the follow-up plan 2026-10-20-mods-link-live-checks.)
- All `[LAND]` PRs are merged into main (verified with `gh api …/pulls/N --jq .merged`).
- `tools/swarmery/scripts/check-landing-gates.sh` and the root gates
  (`scripts/scan-flavor.sh`, `scripts/check-plugin-versions.sh`,
  `scripts/validate-agent-refs.sh`, `scripts/tests/run-suites.sh`) are green on the
  tip of main.
- `plan/SUMMARY.md` is written by phase 13.

## Excluded (with reason)

- **Follow-up 3, second promo episode.** Marketing and video production, not
  code/doc/CI work. It belongs to the landing-site pipeline, outside this plan.
- **Follow-up 5, pairing variant of the link token.** No consumer needs it: every
  session reads `~/.swarmery/link-token` on the same host. Revisit when remote or
  devcontainer sessions become a requirement (operator decision O-4).
- **Follow-up 11, guard-pack redaction does not reach `toolUseResult`.** This is
  engine behaviour: a mod cannot rewrite the stored JSONL field, and it is already
  documented in `plugins/guard-pack/README.md` Limits. The daemon-side remedy
  (scrubbing secrets at ingest) is the open "credential material at rest"
  investigation, which needs its own plan (O-3).
- **The engine bugs themselves:** `claude plugin marketplace update swarmery`
  reclone failure, `claude plugin update` without `--scope user`, the auto-mode
  classifier "no verdict" on a mod `$.session.send`. Only the swarmery side is
  planned: documentation (phase 10) and a UI hint (phase 9).
- **Daemon release tag.** v0.3.0 is reserved for Show HN. Tagging is an operator
  release act, not a phase.

## Closeout status 2026-10-19 (tech-lead)

**Decisions taken under the operator's standing delegation:**
- **D-11a.** Phase 11's live check (1) asked for the dialog to show the conflict reason. It is reworded to what a mod can deliver: the native dialog is raised by the mod's ask, and the reason reaches the engine verdict (`allow -> ask by plugin swarmery-link: <reason>`). Claude Code 2.1.303 never renders a tool.check ask reason in the native dialog. Follow-up **F-11a** covers surfacing the reason to the person some other way.
- **O-1 to O-5** were applied as recommended. #599 is closed as superseded by #598 + #605.

**Landed:** #595 (4), #596 (6), #597 (8), #598 (3 + 5), #601 (9), #602 (1), #603 (10), #605 (3 remainder).

**Open PRs, all CI green, waiting for the operator's merge:** #609 (phase 2), then #610 (phase 7), and #608 (phase 11, independent).

**Still open after those merges:**
- Phase 2 [MANUAL]: the 24 h live watch after `make install`.
- Phase 10 [MANUAL] ×2: G1 live confirmation, and confirming the reclone workaround text.
- Phase 12: moved to 2026-10-20-mods-link-live-checks (phase 2 there), earliest 2026-11-09.
- Phase 13: the quality gate on the main tip after the merges.

The plan stays **active** until then.

**Security finding (pre-existing, out of scope):** the phase-7 audit found that `POST /api/approvals/{id}` is gated only by the Host/Origin fence, and that fence lets through requests that carry no `Origin`. A local process without the link token can therefore still answer a pending approval. #610 now documents this as a known gap. Closing it needs a credential design for the dashboard's browser requests and a plan of its own.
