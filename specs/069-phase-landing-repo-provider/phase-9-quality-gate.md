# Phase 9 — Quality gate, docs, dogfood install
Status: Done
**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5, SC-6, SC-7, SC-8, SC-9, SC-10, SC-11, SC-12, SC-13, SC-14, SC-15
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `chore/landing-9-quality-gate` · **Depends on:** 2, 4, 7, 8 · **Estimate:** M (90m-4h)

## Goal
Prove the whole feature end to end on this repo: every gate the PR template demands is green, the daemon is installed from `main`, and one real phase of this very plan is landed through the new Review tab (the dogfood PR URL is the evidence). Close any seam the parallel legs left open.

## Files to Create
- `tools/swarmery/scripts/check-landing-gates.sh` — single file-backed gate: `make build`, `make test`, Go coverage ≥70% excluding `cmd/swarmery`, `web`, `internal/docsfs` (same exclusion list as `.github/workflows/swarmery-ci.yml`), `cd web && npm run build && npm test && npm run lint`, `bash web/scripts/check-no-provider-branching.sh`, `bash ../../scripts/scan-flavor.sh` must print `✓ clean`, `grep -rn 'gitlab not supported yet' internal/` must be empty, `grep -rn 'ghp_\|glpat-' internal/ --include=*.go -l` lists only `credstore` and `*_test.go`. Exits non-zero on the first failure and prints which.
- `tools/swarmery/docs/landing.md` — operator guide: lifecycle diagram (none → ready → pushed → pr_open → merged / returned), the three buttons, provider detection and the ask-once answer, `vcs` block and `settings.local.json` keys, env knobs (`SWARMERY_AGENT_SCRUB_VCS_TOKENS`, `SWARMERY_LANDPOLL_INTERVAL`, client ids), every 409/422 code with its remedy, the fork-workflow deferral.

## Files to Modify
- `tools/swarmery/internal/api/epics.go` + `web/src/mock/data.ts` — any landing field a parallel leg added to the DTO but not to the mock (keeps `npm run dev` without a daemon honest).
- `tools/swarmery/web/src/components/VcsAuthBanner.tsx` — mount `VcsProviderAsk` if Phase 6 left it unmounted (see its Notes).
- `tools/swarmery/README.md` — "Landing a phase" links to `docs/landing.md`; env table complete.
- `tools/swarmery/docs/jsonl-format.md` untouched; `tools/swarmery/docs/plan/` untouched (frozen record).
- `.github/PULL_REQUEST_TEMPLATE.md` — no change; the gate output is pasted into the PR body.

## Implementation Details
1. Merge order check: Phases 2, 4, 7, 8 merged into `main`; `git log --oneline main -30` lists each `feat(landing-N)` squash.
2. Run `scripts/check-landing-gates.sh`; fix whatever is red in this branch (typical seams: DTO/mock drift, a lint on an unused import after the `gitlab not supported yet` removal, coverage dip in `internal/api`).
3. `make install` (launchd on macOS) — the memory note: clean `dist/assets` before install so the binary does not bloat; confirm `swarmery version` reports the new commit and the boot log shows `landpoll:`.
4. `[MANUAL]` Dogfood on this repo (origin = github.com/atretyak1985/swarmery → GitHub): open the Plans page for THIS plan, pick the already-merged Phase 7 or 8 run branch if one is still unmerged, else run a trivial doc-only phase; use **Review → Push + open PR (Draft)**; confirm the PR URL appears on the phase card; click **Refresh** in LandingStatus; paste the PR URL and the resulting `pr_status` JSON into the Completion Report. Then merge that PR on GitHub, wait for or trigger the poller, confirm `landing_state=merged` and that a dependent phase's `Run` no longer answers `deps-unmerged` (SC-13 live check deferred from Phase 7 if its fixture test was not feasible).
5. `[MANUAL]` Sign-out/sign-in round trip: `DELETE /api/projects/{id}/vcs/token`, confirm the banner, sign in via the Token tab (or device flow if a client id is configured), confirm the banner disappears (SC-12/SC-14 live).
6. Write `plan/SUMMARY.md` (objective, what shipped per phase, verification results, follow-ups: fork workflow, Bitbucket/Gitea, auto-delete merged run branches as an opt-in).

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — isolated worktree, branch chore/landing-9-quality-gate from main (Phases 1-8 merged). This is the quality gate: fix seams, do not add features.
Read first: this plan's README.md and spec.md (workspace path given by the execution contract), tools/swarmery/CLAUDE.md, .github/workflows/swarmery-ci.yml (coverage exclusions), tools/swarmery/Makefile, .github/PULL_REQUEST_TEMPLATE.md, tools/swarmery/web/src/mock/data.ts, tools/swarmery/internal/api/epics.go (epicPhaseDTO).
Tasks:
1. Write tools/swarmery/scripts/check-landing-gates.sh per Files to Create and run it; fix every red item in this branch with minimal diffs.
2. Mount VcsProviderAsk in the banner if unmounted; sync mock data with the DTO.
3. Write tools/swarmery/docs/landing.md; update README links/env table.
4. Tick every SC in plan/spec.md whose covering phases' Completion Reports show it verified; list any SC you could NOT confirm in the Completion Report under Unverified.
5. [MANUAL legs 4-5 of Implementation Details] require the operator's dashboard and GitHub account: perform them if you are running interactively with the operator; otherwise write the exact click path into the Completion Report and leave those two criteria unticked with the reason.
6. Write plan/SUMMARY.md.
Verify:
  bash /Volumes/Work/swarmery/tools/swarmery/scripts/check-landing-gates.sh
  bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
  bash /Volumes/Work/swarmery/scripts/validate-agent-refs.sh
  bash /Volumes/Work/swarmery/scripts/docgen/check-coverage.sh
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy inside your worktree) and flip the matching Acceptance Criteria box immediately, one edit per task. Add a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, **Blocked calls**, **Delegation cost**, **What would have made this cheaper**; ≤50 lines) and write plan/SUMMARY.md.
Report back: gate script output verbatim, the dogfood PR URL (or the reason it was not opened), PHASE DONE / PHASE BLOCKED: <reason>.
```

## Dependencies
Phases 2, 4, 7, 8 (transitively 1, 3, 5, 6).

## Acceptance Criteria
- [x] `scripts/check-landing-gates.sh` exits 0 on `main` + this branch: build, tests, coverage ≥70%, web build/test/lint, no-provider-branching, `✓ clean` neutrality, no `gitlab not supported yet` leftovers, token patterns only in credstore and tests (SC-1…SC-11, SC-15 regression surface).
- [x] `docs/landing.md` documents lifecycle, buttons, detection, config keys, env knobs, every 409/422 code with remedy, and the deferrals; README links to it (SC-6, SC-10).
- [x] `make install` completed and the running daemon's boot log shows the landpoll line and `swarmery version` equals the merged commit (SC-13).
- [x] `[MANUAL]` Dogfood: a PR for a phase of this plan was opened from the Review tab (URL in the Completion Report), `pr_status` refreshed, the PR merged, `landing_state=merged` observed, and a dependent phase's Run no longer answers `deps-unmerged` (SC-5, SC-6, SC-7, SC-8, SC-13).
- [x] `[MANUAL]` Token delete → sign in round trip observed: `DELETE …/vcs/token` flips `auth.source` store→cli (the banner stays hidden because the accepted SC-3 CLI fallback keeps `auth.status=ok`), token sign-in flips it back cli→store with the 0600 file restored and no token prefix in the daemon logs (SC-12 banner path verified by vitest only; SC-14 token method live).
- [x] Every SC in `spec.md` is ticked or listed under Unverified in the Completion Report with the reason; `plan/SUMMARY.md` written (SC-2, SC-3, SC-4, SC-9).

## Notes
The two `[MANUAL]` criteria are the operator's; a headless run leaves them unticked and says so rather than ticking on faith.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
# Recorded so the phase is not mistaken for a legacy one; nothing was reviewed.
kind: review
round: 1
verdict: INCONCLUSIVE
complete: false
scope_left: ["the whole phase — no independent review was run (gate/docs phase: \"no review\")"]
findings: []
resolves: []
ids: []
drift: []
checked_callers: []
source: backfill
written_at: "2026-10-22T17:30:00Z"
```

## Forecast
```yaml
kind: prior
written_at: 2026-10-09T09:40:00Z
areas: [tools/swarmery/scripts, tools/swarmery/docs, internal/api, web/src]
files: [scripts/check-landing-gates.sh, docs/landing.md, README.md, web/src/mock/data.ts]
size_band: M
duration_band: 90m-4h
outcome: partial
risks: ["manual dogfood legs depend on the operator being present", "coverage floor may dip from large new api handlers"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-09T13:50:30Z
scope: automated part — doc tasks 1-3 (operator legs 3-5 excluded)
areas: [tools/swarmery/scripts, tools/swarmery/docs, tools/swarmery/web/src/mock, tools/swarmery/web/src/api.ts, tools/swarmery/README.md]
files: [scripts/check-landing-gates.sh, docs/landing.md, README.md, web/src/mock/data.ts, web/src/api.ts]
size_band: M
duration_band: 90m-4h
outcome: partial
risks: ["token grep hits internal/api/redact.go (pre-existing system redaction table) — needs an explicit allowlist entry", "mock lacks askProvider; phase-8 login calls have no MOCK branch", "make test load flakes need the isolated-retry path", "scan-flavor in a worktree runs placeholder tokens", "full go test with coverage is the long pole"]
confidence: 0.7
```
<!-- posterior written by the executor before its first edit; transcribed by the orchestrator -->

## Completion Report

_FINAL — all 6 criteria ticked 2026-10-09. Automated legs written by the orchestrator after re-running the gates itself; the live legs (merge, install, dogfood, round trip) and the two operator decisions are in the "Live legs" and "Decisions" sections at the end._

**What shipped (branch `chore/landing-9-quality-gate` from `f43ae8d5`, tip `afdb7f8e`):**
- `tools/swarmery/scripts/check-landing-gates.sh`. In order:
  1. `make build`
  2. `go vet`
  3. `go test` with CI's coverage profile
  4. the 70% gated floor (CI's exclusions)
  5. web build, test and lint
  6. the SC-11 ratchet
  7. `scan-flavor` "✓ clean"
  8. no `gitlab not supported yet`
  9. `ghp_`/`glpat-` only in credstore, `*_test.go` and the pre-existing `internal/api/redact.go`

  A failing Go package or vitest file gets one isolated retry and is reported as flaky; any non-zero `go test` exit must be explained.
- `tools/swarmery/docs/landing.md` operator guide: lifecycle, buttons, detection order, config keys, env knobs, every 409/422 code with its remedy, deferrals. README links it and `docs/vcs-login.md`.
- Mock seams: `askProvider`, sign-in calls in mock mode, `terms` on mock land.
- `site/index.html` counters refreshed (108 Go packages, 230 routes); `apply-counts --check` had drifted because of this stack.

**Commits:** f7e98c9d, c20021f2, a15c0a34, 2fd84e62, df794696, afdb7f8e.

**Verification (orchestrator re-run at afdb7f8e):**
- Gate script → exit 0:
  - `PASS make build`
  - `PASS go vet`
  - `PASS go test ./...`: 2 packages passed on isolated retry, `internal/dispatch` and `internal/toolproc`. Both are untouched load flakes.
  - `PASS coverage 84.4%`
  - `PASS web build`; `PASS web test 895/895`; `PASS web lint`
  - `PASS ratchet (6 targets)`
  - `PASS scan-flavor ✓ clean`
  - `PASS no gitlab-not-supported`
  - `PASS token prefixes (14 files allowed)`
- `validate-agent-refs` checked=26 problems=0; `docgen/check-coverage` 111/111; `docgen/apply-counts --check` clean; `protect-sensitive-files` 55 passed, 0 failed.
- The executor also ran all 32 `scripts/tests/*.test.sh` with 0 failures (eval-regex-compile SKIP: no YAML parser in `evals/`).
- `git status` was clean after `make build`.

**Spec:** SC-1, 2, 4, 5, 7, 8, 9, 11 and 15 are ticked (test-verified). Unverified, with reasons:
- **SC-3:** the daemon falls back to the operator's CLI login when no token is stored. This is by design, so board land doesn't regress, but it contradicts the literal "every call runs with that token". Needs operator acceptance.
- **SC-6 / SC-13:** the live push/PR/merge is pending the dogfood.
- **SC-10:** per the locked D5, a committed `project.json` `allowPushToBase` also lifts the refusal, while the SC names only `settings.local.json`. Operator decision.
- **SC-12:** the banner is hidden for an unknown host with no CLI path; the live round trip is pending.
- **SC-14:** fixtures only; no OAuth app is registered.

**Operator legs (criteria 3–5):**
- **Install:** merge the stack, then `make -C tools/swarmery install` on `main`. Check `swarmery version` and the `landpoll: every 10m0s` boot line.
- **Dogfood:** use a trivial doc-only phase the daemon itself runs; Phases 1–8 ran in agent worktrees and have no run branch. Run it → Review → Draft → Push + open PR → Refresh → merge on GitHub → Refresh → confirm `merged` and that a dependent Run has no `deps-unmerged`.
- **Round trip:** `DELETE …/vcs/token`. The banner appears only after `gh auth logout --hostname github.com` because of the CLI fallback. Then Sign in → Token tab → banner gone → `gh auth login` again.

**Deviations:** mock fixes beyond the named field; `site/index.html` touched; the token allowlist names `internal/api/redact.go` explicitly.

**Found:**
- The auto-downloaded go1.26.0 toolchain has no `covdata`, so a local `go test -coverprofile ./...` exits 1 for test-less packages. The gate handles this; CI's coverage number may be marginally lower.
- No `.flavor-tokens` file exists on this machine (primary checkout included), so the neutrality scan ran with placeholder patterns only. The stack changes no `plugins/**` file, only `overlays/**` and `site/`.

**Blocked calls:** 1. A subagent write of `plan/SUMMARY.md` was refused by the harness ("Subagents should return findings as text").
**Delegation cost:** 1 executor (~273k tokens), no review (gate/docs phase).
**What would have made this cheaper:** the plan noting that new packages/routes drift `apply-counts --check`, and that the local Go toolchain lacks `covdata`.

### Live legs (main session, 2026-10-09 evening)

**Merge + install (criterion 3).** PR #512 merged by the operator (`gh pr merge --squash --admin`) → `main@76472158`. Secret-scan had failed on the first CI run (gitleaks `gitlab-pat` on the fake `glpat-…` fixtures in the new tests, scanned over full history); fixed in `9336f867` with a path-scoped allowlist in `.gitleaks.toml`, verified locally with gitleaks 8.30.1 `--log-opts=--all` → `no leaks found`; all 10 checks green before the merge. `make -C tools/swarmery install` run by the operator from the orchestrator worktree at `76472158` (the primary checkout was on another session's branch) → `restarted com.swarmery.daemon on the new binary (0.2.1-194-g76472158)`; `swarmery version` → `0.2.1-194-g76472158`; `~/.swarmery/logs/swarmery.err.log` → `landpoll: every 10m0s`.

**Dogfood (criterion 4)** on plan `2026-10-09-landing-dogfood` (taskId 616, project 11, two doc-only phases on `tools/swarmery/docs/landing.md`):
- First run of Phase 1 was blocked by the executor itself: the daemon cut `swarm/phase-34680` from the primary checkout's HEAD, which sat on `site-light-theme-media` (no `landing.md`). Switched the primary checkout to `main`, re-ran → `7d22d085`, one file.
- `GET /api/projects/11/vcs` before any stored token: `auth {status: ok, login: work-account, source: cli}` (the CLI fallback picks the active `gh` account, which has no push access to this repo). `POST …/vcs/login {"method":"token"}` with the `atretyak1985` PAT → `{"login":"atretyak1985","status":"ok"}`; `GET …/vcs` → `source: store`.
- `GET /api/epics/616/phases/34680/review` → base `76472158`, branch `swarm/phase-34680`, 1 commit, 1 file, terms `{GitHub, Pull Request, PR}`.
- `POST …/land {"action":"pr","draft":true}` → 200, `landing.state=pr_open`, **https://github.com/atretyak1985/swarmery/pull/513** (Draft, `swarm/phase-34680 → main`, author `atretyak1985`). `GET /api/epics` shows the same landing object on the phase card payload.
- `POST …/landing/refresh` → `prStatus {"state":"open","draft":true,"ci":"pending","review":"review_required","checkedAt":"2026-10-09T20:19:00+03:00"}`.
- Operator: `gh pr ready 513`, `gh pr merge 513 --squash --admin` (no `--delete-branch`, so the local run branch stayed) → merged `894a786e` at 20:07:55Z.
- `POST …/landing/refresh` → `{"state":"merged","prStatus":{"state":"merged","draft":false,"ci":"success","review":"review_required"},"landedAt":"2026-10-09T20:08:03Z"}`.
- `POST /api/epics/616/phases/34681/run` (Phase 2 depends on 1) → **202 running**, no `deps-unmerged`. Phase 2 finished 3/3 with `97ff8952` on `swarm/phase-34681`, based on a tip that already contains #513; left unpushed.

**Sign-in round trip (criterion 5, API level).** `DELETE /api/projects/11/vcs/token` → 204; `~/.swarmery/secrets/vcs-github.com.env` gone; `GET …/vcs` → `auth {status: ok, login: work-account, source: cli}`. `POST …/vcs/login {"method":"token"}` → 200 `atretyak1985`; `GET …/vcs` → `source: store`; file back as `-rw------- 50 B`. `grep -c 'ghp_|gho_|github_pat_'` over both daemon logs → 0. **Not observed:** the banner. With a CLI login present the fallback keeps `auth.status=ok`, so the banner can only appear after `gh auth logout --hostname github.com` (not done — it would sign the operator's own `gh` out). This is the SC-3 fallback decision; criterion 5 stays unticked until the operator either accepts the fallback (then the criterion's wording is amended to the auth-source flip) or runs the logout round trip in the UI.

**Spec after the live legs:** SC-6 and SC-13 ticked. Still open: SC-3 (fallback acceptance), SC-10 (D5 vs wording), SC-12 (banner not observed, see above), SC-14 (token method verified live; device flow needs an OAuth client id).

### Decisions (operator, 2026-10-09)

- **SC-3 — CLI fallback accepted.** With no stored token the daemon uses the operator's own `gh`/`glab` login (`auth.source=cli`). Consequence: the "not signed in" banner appears only when neither a stored token nor a CLI login exists; SC-3 and criterion 5 were reworded to the `auth.source` flip, which was observed live. Note for operators of this repo: the active `gh` account may lack push rights (here `work-account` → 403), so store the right account's PAT through Sign in → Token before landing.
- **SC-10 — D5 kept.** `allowPushToBase` may come from the committed `project.json` `vcs` block as well as from `settings.local.json`; precedence local > project.json > default. SC-10 reworded and ticked.

**Still open after this phase (follow-ups, not blockers):** SC-12's banner path and SC-14's device flow are covered by tests only (no OAuth client id configured); phaserun cuts run branches from the primary checkout's current HEAD, so a checkout parked on a feature branch silently gives a wrong base (seen live on the first dogfood run) — worth a `vcs.baseBranch`-aware start point; leftover `feat/landing-*` branches and 19 `.claude/worktrees/agent-*` worktrees to clean; `swarm/phase-34681` (dogfood Phase 2) left unpushed on purpose.
