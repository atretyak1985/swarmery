# Phase 1 — RepoProvider core, GitHub via gh, credstore
Status: Done
**Covers:** SC-2, SC-3, SC-11
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) · **Branch:** `feat/landing-1-repoprovider-core` · **Depends on:** — · **Estimate:** M (90m-4h)

## Goal
Create the vendor-neutral `internal/repoprovider` package: provider interface, detection from the origin URL, the fakeable exec boundary, error classification, the GitHub implementation over `gh`, and the daemon-owned credential store with log redaction. Nothing calls it yet — Phases 2 and 3 wire it in.

## Files to Create
- `tools/swarmery/internal/repoprovider/provider.go` — `Kind` (`github|gitlab|unknown`), `Terms{Provider, Change, ChangeShort}`, `Remote{URL, Host, Owner, Repo, Protocol}`, `AuthStatus{Status: ok|missing|expired|unknown, Login, Source: cli|store|none}`, `ChangeRequest{Head, Base, Title, Body, Draft}`, `ChangeRef{URL, Number, Provider}`, `ChangeStatus{State, Draft, CI, Review, CheckedAt}`, interface `Provider`.
- `tools/swarmery/internal/repoprovider/exec.go` — `Exec` interface (`Run(ctx, dir, env, name, args...) (stdout, stderr string, err error)`, `Look(name) error`), `OSExec` production impl (copy of `execReview` in `internal/api/tasks_diff.go:70-95`, plus `env` appended to `os.Environ()`), `FakeExec` scripted by `binary+" "+firstArg` (port of `fakeReview` from `internal/api/tasks_review_test.go:28-80`, exported for other packages' tests).
- `tools/swarmery/internal/repoprovider/detect.go` — `ParseRemote(url string) (Remote, error)` for `https://host/owner/repo(.git)`, `git@host:owner/repo(.git)`, `ssh://git@host/owner/repo`; `Detect(ctx, repoDir string, cfg Config, probe Prober) (Detection, error)` — `git remote get-url <remote>` via Exec; `Prober` interface `IsGitLab(ctx, host) bool` with HTTP impl `GET https://<host>/api/v4/version` (200 or 401 with JSON body ⇒ GitLab; 3s timeout).
- `tools/swarmery/internal/repoprovider/errors.go` — sentinels `ErrNoRemote`, `ErrNotAuthenticated`, `ErrNoPushAccess`, `ErrRemoteDiverged`, `ErrBinaryMissing`, `ErrBaseRefused`, `ErrForkUnsupported`; `Classify(stderr string, err error) error` wraps by substring: `"not logged into"`/`"gh auth login"`/HTTP 401 ⇒ NotAuthenticated; `"Permission to"` + `"denied"` / 403 / `"protected branch"` ⇒ NoPushAccess; `"non-fast-forward"`/`"fetch first"`/`"[rejected]"` ⇒ RemoteDiverged; `exec.ErrNotFound` ⇒ BinaryMissing.
- `tools/swarmery/internal/repoprovider/config.go` — `Config{Provider, BaseBranch, ForkRemote string; AllowPushToBase bool}`; `LoadConfig(projectPath string) Config` merging `pluginreq.ReadProjectConfig(projectPath)["vcs"]` with `.claude/settings.local.json` → `swarmery.vcs` (local wins per key).
- `tools/swarmery/internal/repoprovider/github/github.go` — `New(exec Exec, env func(host) []string) *Provider`; `AuthStatus` = `gh auth status --hostname <host> --json …` is unavailable on older gh → use `gh api user --hostname <host>` exit code + `login` field; `Push` = `git push -u <remote> <branch>` (never `--force`); `OpenChangeRequest` = `gh pr create --head … --base … --title … --body … [--draft]`, URL via `FirstURL` (move `firstURL` from `tasks_review.go:414`); `Status` = `gh pr view <n> --repo owner/repo --json state,isDraft,mergedAt,reviewDecision,statusCheckRollup,url`; `Terms()` = {"GitHub","Pull Request","PR"}.
- `tools/swarmery/internal/repoprovider/credstore/credstore.go` — `Path(host) string` = `filepath.Join(claudeacct.SecretsDir(), "vcs-"+sanitize(host)+".env")`; `Write(host, key, token string) error` (0600, `O_EXCL` temp + rename, like `claudeacct/binding.go:611-641`); `Env(host string) []string` (`GH_TOKEN=`/`GITLAB_TOKEN=` from file + `GH_CONFIG_DIR=<SecretsDir>/vcs-gh-config` + `GLAB_CONFIG_DIR=<SecretsDir>/vcs-glab-config`, dirs created 0700); `ImportFromCLI(ctx, exec, kind, host) error` runs `gh auth token --hostname <host>` / `glab auth status --show-token` and `Write`s; `Redact(s string) string` replaces `ghp_|gho_|ghu_|ghs_|ghr_[A-Za-z0-9]{20,}`, `github_pat_[A-Za-z0-9_]{20,}`, `glpat-[A-Za-z0-9_-]{20,}` and every loaded token literal with `***`.
- Tests beside each file (`*_test.go`) using `FakeExec`; `credstore_test.go` uses `t.Setenv("SWARMERY_SECRETS_DIR", t.TempDir())`.

## Files to Modify
- none (additive phase). `internal/api/tasks_review.go` keeps its own `firstURL` until Phase 2 deletes it.

## Implementation Details
- Package must stay leaf-level: imports only stdlib, `internal/claudeacct` (SecretsDir), `internal/pluginreq`. No `internal/api`, no DB.
- `Detect` precedence: `cfg.Provider` explicit → host table (`github.com`, `*.github.com` enterprise suffix list via `cfg`? no — enterprise = explicit `github`) → `gitlab.com` → `probe.IsGitLab(host)` → `unknown`. Return `Detection{Kind, Remote, Terms, Source: "config"|"host"|"probe"|"unknown"}`.
- `Terms` for `unknown` = {"Repository","Change request","CR"} so the UI never has an empty label.
- Every string that leaves the package through an error (`Classify`, wrapped stderr tails ≤2048 bytes) passes `credstore.Redact`.
- `AuthStatus` semantics: store file present and `gh api user` 200 ⇒ `ok/store`; no store file but `gh auth token` works ⇒ `ok/cli` (Phase 2/3 will import it); 401 ⇒ `expired`; `gh` missing ⇒ `unknown`.

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — work in an isolated worktree on branch feat/landing-1-repoprovider-core from main. Go module: tools/swarmery.
Read first (conventions): tools/swarmery/internal/api/tasks_diff.go (reviewExec boundary, lines 1-100), tools/swarmery/internal/api/tasks_review.go (landBoardTask 260-380, firstURL 414), tools/swarmery/internal/api/tasks_review_test.go (fakeReview 28-80), tools/swarmery/internal/claudeacct/secrets.go (SecretsDir, secretEnvFromFile mode check), tools/swarmery/internal/claudeacct/binding.go:600-645 (0600 write pattern), tools/swarmery/internal/pluginreq/pluginreq.go:112-160 (ReadProjectConfig), tools/swarmery/CLAUDE.md.
Tasks:
1. Create package tools/swarmery/internal/repoprovider with provider.go, exec.go (OSExec + exported FakeExec), detect.go (ParseRemote, Detect, Prober + HTTP prober), errors.go (sentinels + Classify), config.go (LoadConfig: project.json "vcs" block, settings.local.json "swarmery.vcs" override, local wins per key). Doc comment on the package states the leaf-level import rule.
2. Create tools/swarmery/internal/repoprovider/credstore: Path, Write (0600, exclusive temp + rename), Env, ImportFromCLI, Redact. Refuse reading a store file whose mode has group/other bits (same rule as claudeacct secretEnvFromFile).
3. Create tools/swarmery/internal/repoprovider/github: Provider over gh (AuthStatus via `gh api user`, Push without --force, OpenChangeRequest via `gh pr create` + FirstURL, Status via `gh pr view --json`), Terms {GitHub, Pull Request, PR}.
4. Tests with FakeExec: ParseRemote table (https, git@, ssh://, .git suffix, trailing slash); Detect for github.com, gitlab.com, unknown+probe true, unknown+probe false, explicit config; Classify table for each sentinel; github Push/Open/Status happy + each failure; credstore Write mode == 0600, Env contents, Redact on ghp_/github_pat_/glpat- tokens and on the loaded literal. Target ≥80% coverage of the new packages.
5. Run gofmt, go vet, tests.
Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/repoprovider/...
  go vet -C /Volumes/Work/swarmery/tools/swarmery ./internal/repoprovider/...
  go test -C /Volumes/Work/swarmery/tools/swarmery -cover ./internal/repoprovider/...
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (at the path the execution contract gave you — the lent copy inside your worktree) and flip the matching Acceptance Criteria box `- [ ]` → `- [x]` immediately, one edit per task. Before your first code edit, add a `kind: posterior` yaml block under ## Forecast. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost**, **What would have made this cheaper** — one sentence; ≤50 lines).
Report back: commit list, `go test -cover` line per package, and end with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies
None.

## Acceptance Criteria
- [x] `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/repoprovider/...` passes and `ParseRemote`+`Detect` tests cover github.com, gitlab.com, unknown-host probe true/false and explicit config (SC-2).
- [x] `credstore` tests prove the store file is written 0600, a 0644 file is refused, `Env` yields `GH_TOKEN`+`GH_CONFIG_DIR`, and `Redact` masks `ghp_`, `github_pat_`, `glpat-` and the loaded literal (SC-3).
- [x] `github.Provider` tests cover Push (asserting no `--force` in args), OpenChangeRequest with and without `--draft`, Status JSON parsing, and `Classify` mapping for not-authenticated / no-push-access / diverged / binary-missing (SC-3, SC-11).
- [x] `Terms()` is implemented for `github` and `unknown`, and a test asserts no Terms value is empty (SC-11).
- [x] `go test -cover` reports ≥80% for `internal/repoprovider`, `…/github`, `…/credstore`.

## Notes
Keep `firstURL` in `tasks_review.go` untouched this phase; Phase 2 replaces it with `repoprovider.FirstURL` to avoid a cross-phase conflict.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: "tools/swarmery/internal/repoprovider/errors.go"
    criterion: "SC-3"
    test_caught: false
    evidence: "b69ee1a3 (PR #512); TestClassifyRedactsBeforeTruncating, TestRedactedTailTokenAtCutBoundary"
    note: "P1: tool output was truncated before it was redacted, so a token at the cut survived as a fragment."
  - id: R1-2
    type: plan-conformance
    file: "tools/swarmery/internal/repoprovider/github/github.go"
    criterion: "SC-3"
    test_caught: false
    evidence: "d296694b (PR #512); TestCallsUseNilEnvWithoutStore, TestCallsUseStoreEnvWhenTokenStored"
    note: "Plan gap: gh-CLI-only operators would lose auth under the isolated GH_CONFIG_DIR when no token is stored."
  - id: R1-3
    type: correctness
    file: "tools/swarmery/internal/repoprovider/credstore/credstore.go"
    criterion: "SC-3"
    test_caught: false
    evidence: "6c3f0a24 (PR #512); TestWriteRefusesOpenSecretsDir"
    note: "Listed among the review fixes: Write refuses a secrets dir open to group/other instead of writing a store Load rejects."
  - id: R1-4
    type: silent-failure
    file: "tools/swarmery/internal/repoprovider/detect.go"
    test_caught: false
    evidence: "fcfd8793 (PR #512); TestParseRemoteErrorHidesCredentials"
    note: "Listed among the review fixes: ParseRemote errors now strip userinfo and redact the remote URL."
resolves: []
ids: []
drift: []
checked_callers: []
source: backfill
written_at: "2026-10-22T17:30:00Z"
```

```yaml
# Round 2 = the fix round the Completion Report names ("Both fixed in round 2"),
# verified by the orchestrator's re-run of the tests cited in round 1.
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: [R1-1, R1-2, R1-3, R1-4]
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
areas: [internal/repoprovider, internal/repoprovider/github, internal/repoprovider/credstore]
files: [internal/repoprovider/*.go, internal/repoprovider/github/*.go, internal/repoprovider/credstore/*.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["gh auth status has no stable JSON — AuthStatus goes through gh api user", "exec env composition must not leak os.Environ tokens into tests"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-10-09T10:15:49Z
areas: [internal/repoprovider, internal/repoprovider/github, internal/repoprovider/credstore]
files: [provider.go, exec.go, detect.go, errors.go, config.go, credstore/credstore.go, github/github.go, plus 7 *_test.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["credstore↔repoprovider import cycle — resolved by credstore importing only stdlib+claudeacct with its own Runner interface", "Detect signature in the doc lacks the Exec param — adding it is a deviation", "gh pr create args must keep the 'pr create --head <branch>' prefix so Phase 2 TestLand* substring asserts survive", "unix-only O_NOFOLLOW, like claudeacct"]
confidence: 0.8
```
<!-- posterior written by the executor before its first edit; transcribed by the orchestrator (executors cannot edit workspace docs) -->

## Completion Report

_Written by the orchestrator from the executor's report after re-running every gate itself (executors cannot edit workspace docs)._

**What shipped:** new package `tools/swarmery/internal/repoprovider` (provider.go, exec.go with `OSExec`/exported `FakeExec`/`FirstURL`, detect.go with `ParseRemote`/`Detect`/`HTTPProber`, errors.go with sentinels + redacted `Classify`, config.go with `LoadConfig` local-wins-per-key), `credstore/` (0600 per-host store at `<SecretsDir>/vcs-<host>.env`, O_EXCL temp + rename, refuses symlink/non-regular/group-other file or dir, `Env`, `ImportFromCLI` gh+glab, `Redact`, `RedactedTail`) and `github/` (AuthStatus via `gh api user`, `git push -u` never forced and refspec-smuggling refused, `gh pr create` + `FirstURL`, `gh pr view --json` status). Nothing calls it yet. No existing file modified.

**Branch / commits:** `feat/landing-1-repoprovider-core` (base `2bc9b02d`): 9b3d493f credstore · 6d4550ee core · f697a4d6 github · review fixes b69ee1a3 (redact before truncate) · d296694b (nil env without stored token; `GH_ENTERPRISE_TOKEN` for GHES) · 6c3f0a24 (Write refuses an open secrets dir) · fcfd8793 (userinfo stripped + redacted in ParseRemote errors). Tip `fcfd8793`.

**Verification (orchestrator re-run at fcfd8793):**
- `gofmt -l internal/repoprovider` → empty; `go vet ./...` (whole module) → clean.
- `go test -count=1 -cover ./internal/repoprovider/...` → repoprovider 97.7%, credstore 91.9%, github 100.0%.
- `go test ./...` (whole module, at f697a4d6): only `internal/usage TestReadKeychainCreds` failed under load (8.5s); re-run alone → `ok 1.197s`. Known load flake, unrelated.
- Independent review (core:code-reviewer): REQUEST_CHANGES on round 1 (P1: truncate-before-redact leaked token fragments; plan gap: gh-CLI-only operators would lose auth under isolated `GH_CONFIG_DIR`). Both fixed in round 2 and covered by `TestClassifyRedactsBeforeTruncating`, `TestRedactedTailTokenAtCutBoundary`, `TestCallsUseNilEnvWithoutStore`, `TestCallsUseStoreEnvWhenTokenStored`.

**Deviations:**
- `Detect(ctx, ex Exec, repoDir, cfg, probe)` takes an `Exec` (the doc signature had no way to run git).
- Provider methods take `Target{RepoDir, RemoteName, Remote}`.
- `github` imports `credstore` (import direction credstore ← repoprovider ← github, documented in the package doc).
- `credstore.Env` returns nil when no token is stored, so calls fall back to the operator's own gh login exactly like today's board land; isolated config dirs apply only once a token is stored.
- GHES hosts also get `GH_ENTERPRISE_TOKEN`.
- `Write` refuses (`ErrInsecure`) an existing secrets dir open to group/other instead of chmod-ing a dir claudeacct shares.
- Extra sentinels/helpers: `ErrBadRemote`, `github.ErrNoURL`, `github.ErrInvalidRef`, `credstore.ErrInsecure`/`ErrNoStoreDir`, `credstore.Load`/`Has`, `RedactedTail`, `FakeExec.Fn`.

**Deferred:** credstore checks mode/type/symlink but not file uid (claudeacct does). The 422-body redaction test belongs to Phase 2/3. Real `gh`/`glab` output shapes (`gh api user --hostname` on old gh, `glab auth status --show-token` `Token:` line, `statusCheckRollup` fields) are verified only against fixtures.

**Hand-off notes for Phase 2:** `TestLandWhenGhFailsIs422` scripts `"git remote": "origin\n"`, which `Detect` now parses as no remote. The fixture value must become a real URL; the assertions stay unchanged.

**Blocked calls:** 2. The worktree-isolation guard refused two heredoc edits whose text contained "git"; the executor redid both with the Edit tool.
**Delegation cost:** 1 executor (initial run ~182k tokens + one resumed fix round) + 1 code-reviewer (~104k tokens).
**What would have made this cheaper:** full method signatures in the phase doc (the Detect exec parameter, the Target shape), and a written "redact before truncate" rule, would have saved a review round.
