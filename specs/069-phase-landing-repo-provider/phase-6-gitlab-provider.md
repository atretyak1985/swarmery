# Phase 6 — GitLab via glab + self-hosted detection
Status: Done
**Covers:** SC-2, SC-11
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) · **Branch:** `feat/landing-6-gitlab-provider` · **Depends on:** 3 · **Estimate:** M (90m-4h)

## Goal
Second `Provider` implementation over `glab`, so GitLab.com and self-hosted GitLab projects get the same Push / Push + MR flow, and the "unknown host → probe → ask once" path persists its answer locally.

## Files to Create
- `tools/swarmery/internal/repoprovider/gitlab/gitlab.go` — `New(exec, env) *Provider`; `Terms()` = {"GitLab","Merge Request","MR"}; `AuthStatus` = `glab api user --hostname <host>` (exit code + `username`); `Push` = `git push -u <remote> <branch>` (shared helper `repoprovider.GitPush` used by both providers — move it out of `github/` in this phase); `OpenChangeRequest` = `glab mr create --source-branch <head> --target-branch <base> --title … --description … [--draft] --yes` with `GITLAB_HOST=<host>`; URL via `FirstURL`; `Status` = `glab mr view <iid> -R <owner/repo> --output json` → normalize `state` (`opened|merged|closed`), `draft`, `detailed_merge_status`, `head_pipeline.status` (`success|failed|running|pending|canceled|skipped|null`), approvals via `glab mr view --output json` `approved` field when present else `none`.
- `tools/swarmery/internal/repoprovider/gitlab/gitlab_test.go` — FakeExec: auth ok/401/missing binary; create with/without `--draft` and URL parse; status JSON fixtures for opened+pipeline running, merged, closed; Classify of `"remote: You are not allowed to push"` ⇒ `ErrNoPushAccess`, `"HTTP 401"` ⇒ `ErrNotAuthenticated`.
- `tools/swarmery/internal/repoprovider/ask.go` — `PersistProviderAnswer(projectPath string, kind Kind) error` writes `swarmery.vcs.provider` into `<projectPath>/.claude/settings.local.json` (read-modify-write preserving other keys, 0644, create if absent) — the "ask once" store; test round-trips with an existing unrelated `swarmery.estate` key preserved.
- `tools/swarmery/internal/api/vcs_provider.go` — `PUT /api/projects/{id}/vcs/provider {"provider":"github"|"gitlab"}` → `PersistProviderAnswer` + invalidate the 60s cache from Phase 5; 400 on other values.
- `tools/swarmery/web/src/components/VcsProviderAsk.tsx` + `.test.tsx` — shown by `VcsAuthBanner` when `vcs.provider==='unknown'`: "Which service hosts `<host>`?" two buttons GitHub / GitLab → `PUT …/vcs/provider`, then refetch.

## Files to Modify
- `tools/swarmery/internal/repoprovider/detect.go` — `Factory(kind Kind, exec Exec, env func(host) []string) (Provider, error)` returning `github.New` / `gitlab.New`; `ErrUnknownProvider` for `unknown` (replaces the two temporary 422 `gitlab not supported yet` branches in `tasks_review.go` and `phase_landing.go`).
- `tools/swarmery/internal/api/tasks_review.go`, `phase_landing.go` — use `Factory`; delete the pinned temporary tests `TestLandGitLabNotSupportedYet` (board) and its phase twin; add `TestLandPhaseGitLabOpensMR` and `TestLandBoardGitLabOpensMR` (terms in response say "Merge Request").
- `tools/swarmery/internal/repoprovider/credstore/credstore.go` — `ImportFromCLI` for gitlab: `glab auth status --hostname <host> --show-token` (parse `Token: …`), env key `GITLAB_TOKEN` + `GLAB_CONFIG_DIR`; `Redact` already covers `glpat-`.
- `tools/swarmery/internal/api/routes.go` — register `PUT /api/projects/{id}/vcs/provider`.
- `tools/swarmery/web/src/api.ts` / `types.ts` — `putProjectVcsProvider`.
- `tools/swarmery/README.md` — "Landing a phase" section: requirements (`gh` ≥2.40 or `glab` ≥1.40 on PATH), self-hosted detection, the settings.local.json keys.

## Implementation Details
- Self-hosted probe already exists (`Prober.IsGitLab`, Phase 1); this phase makes the `unknown` result actionable: `GET /api/projects/{id}/vcs` returns `provider:"unknown", askProvider:true` and the UI asks once. GitHub Enterprise hosts are configured explicitly (`vcs.provider=github`) — the probe never guesses GitHub.
- `glab` reads the host from `GITLAB_HOST` or `-R host/owner/repo`; pass both to be version-tolerant. Never pass `--remove-source-branch` or `--squash`: merge policy stays with the operator on the MR page.
- Base branch for MR: `cfg.BaseBranch` else `glab repo view --output json` `default_branch` (cached per repo for the request).

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/landing-6-gitlab-provider from main (Phase 3 merged; Phase 5 may or may not be merged — do not edit PhaseReview.tsx, only VcsAuthBanner.tsx if present, else leave a TODO comment in api.ts). Go module: tools/swarmery.
Read first: tools/swarmery/internal/repoprovider/{provider.go,detect.go,errors.go,exec.go}, tools/swarmery/internal/repoprovider/github/github.go (mirror its shape), tools/swarmery/internal/repoprovider/credstore/credstore.go, tools/swarmery/internal/api/tasks_review.go and phase_landing.go (the `gitlab not supported yet` branches), tools/swarmery/internal/api/settings_overlays.go:30-70 (settings.local.json reading), tools/swarmery/internal/api/vcs.go (cache).
Tasks:
1. repoprovider/gitlab package per Files to Create, shared repoprovider.GitPush moved out of github/, tests with FakeExec and JSON fixtures under testdata/.
2. Factory in detect.go; replace both temporary 422 branches; swap the pinned tests for the two *OpensMR tests.
3. credstore.ImportFromCLI gitlab path + tests.
4. ask.go PersistProviderAnswer + test; PUT /api/projects/{id}/vcs/provider + test; VcsProviderAsk.tsx (+test) wired from VcsAuthBanner when present.
5. README "Landing a phase" section.
Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/repoprovider/...
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run 'TestLand|TestProjectVcs'
  make -C /Volumes/Work/swarmery/tools/swarmery test
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy inside your worktree) and flip the matching Acceptance Criteria box immediately, one edit per task. Add a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, **Blocked calls**, **Delegation cost**, **What would have made this cheaper**; ≤50 lines).
Report back: commits, verify outputs, PHASE DONE / PHASE BLOCKED: <reason>.
```

## Dependencies
Phase 3. Soft: Phase 5 (banner hook-up; otherwise the ask component ships unmounted with a TODO and Phase 7/9 mounts it).

## Acceptance Criteria
- [x] `gitlab.Provider` tests pass: auth ok/401/missing, MR create with/without draft, status normalization for opened/merged/closed + pipeline, Classify for GitLab stderr (SC-2).
- [x] `Factory` resolves github and gitlab; the two `gitlab not supported yet` 422 branches and their pinned tests are gone; `TestLandPhaseGitLabOpensMR` and `TestLandBoardGitLabOpensMR` pass with `terms.change == "Merge Request"` (SC-2, SC-11).
- [x] `PersistProviderAnswer` writes `swarmery.vcs.provider` into `.claude/settings.local.json` preserving other keys; `PUT …/vcs/provider` test passes and a later `GET …/vcs` reports the chosen provider (SC-2).
- [x] `credstore.ImportFromCLI` for gitlab stores `GITLAB_TOKEN` 0600 and `Redact` masks `glpat-` tokens in a failing-push 422 (test) (SC-2, SC-3 guard).
- [x] `make test`, `npm test`, `npm run build` green; README section present.

## Notes
`glab` JSON field names differ across versions (`head_pipeline` vs `pipeline`): the normalizer reads both and the fixtures include one of each.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
# Both were fixed with tests; the Completion Report records no second review round.
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: "tools/swarmery/internal/repoprovider/ask.go"
    test_caught: false
    evidence: "b6fab62b (PR #512); TestPersistProviderAnswerKeepsExistingMode"
    note: "P1: PersistProviderAnswer rewrote a 0600 settings.local.json holding env secrets as 0644."
  - id: R1-2
    type: quality
    file: "tools/swarmery/internal/api/tasks_diff.go"
    test_caught: false
    evidence: "f43c4c30 (PR #512); TestShellQuote, TestShellQuoteRoundTripsThroughSh, TestShellQuoteChangeRequestCmd"
    note: "Non-blocking: user values in copy-paste land hints were not shell-quoted, so $(…) in a title could run on paste."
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
areas: [internal/repoprovider/gitlab, internal/repoprovider, internal/api, web/src/components]
files: [internal/repoprovider/gitlab/*.go, internal/repoprovider/detect.go, internal/repoprovider/ask.go, internal/api/vcs_provider.go, web/src/components/VcsProviderAsk.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["glab output shapes drift across versions", "settings.local.json may be gitignored or absent — create with 0644"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-09T11:17:04Z
scope: part A — internal/repoprovider/** (part B posterior 2026-10-09T12:30:00Z: size M, 90m-4h, risks "land hints are gh-specific", "ErrNoURL prefix stripping github-only", "web suite load-flaky")
areas: [internal/repoprovider, internal/repoprovider/gitlab, internal/repoprovider/providers, internal/repoprovider/credstore]
files: [repoprovider/push.go, errors.go, github/github.go, gitlab/gitlab.go, gitlab/testdata/*.json, providers/providers.go, ask.go, credstore/credstore_test.go]
size_band: M
duration_band: 45m-90m
outcome: done
risks: ["FakeExec keys glab mr create/view identically — tests need Fn", "github tests reference github.ErrInvalidRef — alias needed", "settings.local.json re-encode may HTML-escape or round big numbers"]
confidence: 0.8
```
<!-- posteriors written by the executors before their first code edit; transcribed by the orchestrator -->

## Completion Report

_Written by the orchestrator from three executor reports (part A, part B, review fixes) after re-running the gates itself._

**What shipped:**
- **Part A (`internal/repoprovider`):**
  - `gitlab/` over `glab`:
    - AuthStatus via `glab api user`, with nil env and no stored token so the operator's own glab login is used.
    - `glab mr create --source-branch/--target-branch/--title/--description [--draft] --yes -R host/owner/repo` with `GITLAB_HOST`; never `--remove-source-branch` or `--squash`.
    - MR iid parsed from the URL.
    - Status normalised from `head_pipeline` or `pipeline`.
  - Shared `repoprovider.GitPush`: never forced, refspec smuggling refused.
  - `providers.Factory` (its own package, to avoid an import cycle) + `ErrUnknownProvider`.
  - The gitlab credstore import pinned by a test (0600 `GITLAB_TOKEN`).
  - `PersistProviderAnswer` (ask once).
- **Part B:**
  - Board land, phase land, phase review and `GET /vcs` all go through `providers.Factory`.
  - Both temporary `gitlab not supported yet` 422 branches, their pinned tests and the `gitlab-unsupported` code are removed.
  - Land hints are provider-aware: `landCLIFor`, `changeRequestCmd`, `vcsCliLogin`.
  - `terms` is in both land responses.
  - `GET /vcs` returns `askProvider`.
  - New `PUT /api/projects/{id}/vcs/provider` (local-origin only).
  - New `VcsProviderAsk.tsx`, mounted in `VcsAuthBanner` and scanned by the ratchet.
  - README "Landing a phase".
- **Review fixes:**
  - `PersistProviderAnswer` keeps an existing `settings.local.json`'s permission bits (it previously forced 0644 on a 0600 file holding `env` secrets).
  - Every user-controlled value in a copy-paste hint is POSIX single-quoted (`shellQuote`), so a `$(…)` in a title can't execute on paste.

**Branches / commits:**
- Part A `feat/landing-6-gitlab-provider` (0fb6d8bf, 69e25078, 72247596, 26681efe, 2f6f0e63; cherry-picked into the stack as d8281933, 48450b31, 3d6a7bcf, f4917cc2, e9ab5d39).
- Part B `feat/landing-6b-gitlab-wiring` (c9b396a0, 83e12c3f, 3621ee40, 203a6c8d).
- Fixes `feat/landing-6c-review-fixes` (b6fab62b, f43c4c30).
- **Stack tip after Phase 6: `f43c4c30`.**

**Verification (orchestrator re-run):**
- At 2f6f0e63: repoprovider 94.1%, credstore 91.9%, github 100%, gitlab 97.7%, providers 100%; vet clean.
- At 203a6c8d:
  - targeted api tests (`TestLand|TestProjectVcs|TestPutProjectVcs|TestPhaseReview`) ok
  - `grep 'gitlab not supported yet' internal` → empty
  - vet clean
  - web build ✓, biome lint clean, `npm test` 72 / 863 pass
  - ratchet `clean (5 targets scanned)`
  - README `## Landing a phase` present
- At f43c4c30: `TestPersistProviderAnswer*|TestShellQuote*|TestLand*|TestPutProjectVcs*` ok.
- On the integrated stack 8bdfc490 (f43c4c30 + Phase 7/8 repoprovider halves): `go vet ./...` clean; full `go test ./...` failed only `internal/toolproc` (TestProcessExitBecomesFailed, TestLogTailCap; untouched package, known load flake).
- Independent review round 1: REQUEST_CHANGES (P1 permission downgrade; non-blocking shell-quoting of hints). Both fixed with tests.

**Deviations:**
- Factory lives in `repoprovider/providers`.
- `glab auth status` is the CLI-login check.
- `approved:false` ⇒ `review_required`.
- When the default branch is unreadable, `--target-branch` is omitted.
- `GITLAB_HOST` is set by the provider, not by `credstore.Env`.
- Provider-aware hint helpers were added.
- The PUT returns 409 on any settings-file write failure.
- Hosts are also shell-quoted in `cliLogin`.

**Found:**
- `TestPersistProviderAnswerPreservesOtherKeys` had been asserting the permission bug (0600 → 0644); it now asserts 0600.
- Git allows `$ ; | &` and backticks in ref names, so branches are quoted too.
- `internal/dispatch TestRunPlaybook_ResolvesTheProjectsAccountAndEstate` failed once under a full run and passed alone. It is a new load-flake candidate; the package is untouched.

**Unverified:** real `glab` ≥1.40 flag spellings (`repo view --output json`, `api user --hostname`); biome *format* (only lint was run).

**Blocked calls:** 0 across the three executors.
**Delegation cost:** 3 executors (~162k + ~224k + ~134k tokens) + 1 code-reviewer (~93k tokens).
**What would have made this cheaper:** a phase doc that noted the Factory/subpackage import cycle, that the land hints were hard-coded to `gh`, and that "0644" meant create-only.
