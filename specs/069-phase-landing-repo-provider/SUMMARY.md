# Summary — Push and PR/MR from the phase Review screen via a shared RepoProvider

Task-id `2026-10-09-phase-landing-repo-provider` · Repo `/Volumes/Work/swarmery` (`tools/swarmery`) · Status: MERGED as PR #512 (`main@76472158`), daemon installed (0.2.1-194-g76472158), live dogfood done (PR #513 landed from the Review API, merged, dependent phase started without `deps-unmerged`), token round trip done at API level. Decisions 2026-10-09: SC-3 CLI fallback accepted, SC-10 keeps D5 (both reworded + ticked). Test-only: SC-12 banner path, SC-14 device flow.

## Where the code is

Linear local stack on `main@2bc9b02d`; final tip `chore/landing-9-quality-gate @ afdb7f8e` (75 commits, 122 files, +19957 / −662). Parallel legs were integrated by cherry-pick through `feat/landing-int-{2-3a,3-6a,5-4,6-7a-8a,7b-8b}`; only `int-7b-8b` needed hand resolution (end-of-file blocks in `web/src/api.ts` and `web/src/api/types.ts`, both kept). Merge the final stack; the per-phase `feat/landing-*` branches are history only and are not separately mergeable. Nothing has been pushed, merged or installed.

## Shipped per phase (ticked)

| # | Phase | Ticked | Tip | Review |
|---|-------|--------|-----|--------|
| 1 | RepoProvider core, GitHub via `gh`, credstore | 5/5 | `feat/landing-1-repoprovider-core @ fcfd8793` | changes requested → fixed |
| 2 | Board land on RepoProvider + scrub flag (runcore spawns only) | 5/5 | `feat/landing-2-board-land-scrub @ 18114bb5` | changes requested → fixed |
| 3 | Migration 0103, `GET …/review`, `POST …/land`, PR body golden, phasegate pin | 8/8 | `feat/landing-3c-review-fixes @ c4d0a608` | changes requested → fixed |
| 4 | Return to agent (blockquoted feedback, own-branch continuation, PR preserved) | 5/5 | `feat/landing-4b-review-fixes @ ef53bd86` | changes requested → fixed |
| 5 | Review tab, landing chip, `VcsAuthBanner`, deps-unmerged "Open PR/MR", `GET /vcs` | 5/5 | `feat/landing-5c-review-fixes @ 340db9ca` | changes requested → fixed (partial review, see below) |
| 6 | GitLab via `glab`, `providers.Factory`, ask-once `PUT …/vcs/provider` | 5/5 | `feat/landing-6c-review-fixes @ f43c4c30` | changes requested → fixed |
| 7 | `landpoll` 10-min ticker + `POST …/landing/refresh`, `LandingStatus` chips | 5/5 | `feat/landing-7b-poller-wiring @ e70c16e2` | approved |
| 8 | `deviceflow` + `vcs/login` (device, token) + `DELETE vcs/token` + sign-in dialog | 5/5 | `feat/landing-8b-login-api @ e413e2a2` | approved |
| 9 | Gate script green, `docs/landing.md`, `docs/vcs-login.md` | 2/6 | `chore/landing-9-quality-gate @ afdb7f8e` | gate phase, operator legs open |

## Verification (final tip afdb7f8e)

`bash tools/swarmery/scripts/check-landing-gates.sh` → exit 0 (orchestrator run; main-session re-run recorded in the Phase 9 Completion Report when it lands):

```
PASS  make build
PASS  make test: go vet ./...
PASS  make test: go test ./... — 2 package(s) needed an isolated retry (dispatch, toolproc)
PASS  Go coverage ≥ 70.0% — gated coverage 84.4% (excl. cmd/swarmery, web, internal/docsfs)
PASS  web: npm run build
PASS  web: npm test — Tests  895 passed (895)
PASS  web: npm run lint
PASS  check-no-provider-branching — clean (6 targets scanned)
PASS  scan-flavor.sh — ✓ clean
PASS  no 'gitlab not supported yet' in internal/
PASS  token prefixes only in credstore/tests — 14 file(s), all allowed
```

Repo-level: `validate-agent-refs.sh` checked=26 problems=0; `docgen/check-coverage.sh` 111/111; `docgen/apply-counts.sh --check` clean; `protect-sensitive-files.test.sh` 55 passed. Every phase was re-verified on its own tip. Known load flakes that passed alone: toolproc `TestProcessExitBecomesFailed`/`TestLogTailCap`, usage `TestReadKeychainCreds`, dispatch `TestRunPlaybook_ResolvesTheProjectsAccountAndEstate`, vitest `Plans.deepLink`.

Independent `core:code-reviewer` on every phase. Blockers found and fixed with tests: output truncated before redaction (token fragment leak); board land broken for ssh-alias and `ssh.github.com:443` origins; landing columns lost on phase-doc rename; multi-repo plans reading VCS config from the wrong `.claude/`; return-to-agent dropping the open PR and a refused return not retryable; a land on one phase writing its result onto another phase in the UI; provider answer making a 0600 `settings.local.json` world-readable; `landed_at` stamped at push instead of merge.

## Spec

Ticked: SC-1, 2, 4, 5, 7, 8, 9, 11, 15.
Unverified: SC-3 (CLI-login fallback when no token is stored — operator acceptance), SC-6 and SC-13 (live dogfood pending), SC-10 (D5 lets a committed `project.json` set `vcs.allowPushToBase` and lift the push-to-base refusal; SC wording names only `settings.local.json` — operator decision), SC-12 (banner hidden for an unknown host with no CLI path, narrower than the SC; live round trip pending), SC-14 (fixtures only, no OAuth app registered, no `SWARMERY_*_CLIENT_ID`).

## Deviations from the plan

- D4 "warm reuse" did not hold: run teardown removes the worktree but keeps the branch, so a returned phase was refused with `run branch … has N unmerged commit(s)`. A returned run now checks out its existing branch via `worktree.AcquireExisting`; no ref is deleted.
- Phase docs guessed signatures that differ in code: `Detect` takes an `Exec`, the phasegate field is `VerifyVerdict`, `Factory` lives in `repoprovider/providers` to break an import cycle.
- Scrub flag (D3) covers only runcore spawns; routines, resume, systemspawn and provision are not scrubbed, and `gh` still falls back to `~/.config/gh` and the keyring. Documented in the README.
- Real `gh`/`glab` output formats were checked against fixtures only.
- Phase 5 review was partial (reviewer hit its turn limit before DiffView/TaskDiff, PhaseCard, mocks). Fix rounds for Phases 2, 4, 6 had no second review round.
- Biome format cannot run from a worktree (nested root config); only lint ran. Local Go toolchain lacks `covdata`, so CI coverage may read slightly below 84.4%.

## Follow-ups

Fork workflow (`vcs.forkRemote` reserved, refused with 409); Bitbucket/Gitea; opt-in auto-delete of merged run branches; GitLab device-token refresh (tokens expire ~2 h, refresh token not stored); scrub for routines/resume/systemspawn/provision; `landing_state` guard on landpoll status writes (narrow race with manual refresh); idempotent `land pr` on an existing PR (currently 422); a rejected device grant must not delete a working PAT.

## Operator steps

1. Review and merge `chore/landing-9-quality-gate @ afdb7f8e` (PR template Gates section: paste the gate output above).
2. `make -C tools/swarmery install` on main; confirm `swarmery version` matches the merged commit and the boot log shows `landpoll: every 10m0s`.
3. Dogfood on a daemon-run doc-only phase: Run → Review → Draft → "Push + open Pull Request" → Refresh → merge on GitHub → Refresh → `merged`; a dependent phase's Run no longer answers `deps-unmerged`. Paste the PR URL and `pr_status` JSON into the Phase 9 Completion Report.
4. Sign-in round trip: `DELETE /api/projects/<id>/vcs/token`, then `gh auth logout --hostname github.com` (the banner only appears without the CLI fallback) → banner → Sign in (Token tab) → banner gone → `gh auth login`.
5. Decide SC-3 and SC-10 (above), then tick or amend `spec.md`.
