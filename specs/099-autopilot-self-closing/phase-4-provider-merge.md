# Phase 4 — The daemon can merge a change request through the code host
Status: Pending
**Covers:** SC-5
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard — the first code in the daemon that merges

## In plain words

Демон уже вміє відправити гілку фази на сервер і відкрити запит на злиття, а от злити його не вміє зовсім — тому сьогодні це робить людина. Ця фаза додає саму можливість злиття для обох підтримуваних хостингів коду. Злиття відбувається лише для того самого коміту, який перевіряли, без жодного примусу і без прав адміністратора. Якщо запит — чернетка, закритий, має конфлікт або його голова змінилася, демон отримує зрозумілу помилку й нічого не робить. Коли саме зливати, вирішить наступна фаза.

## Goal

`repoprovider.Provider.Merge` exists for GitHub and GitLab, merging only at a given head SHA.

## Out of scope

- No caller: nothing merges yet (phase 5).
- No API route, no UI.
- No force, no `--admin`, no `--auto`, no branch deletion beyond what the host's settings do.
- No change to `Push`, `OpenChangeRequest`, `Status`, `FindChangeRequest`.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/repoprovider/provider.go` — add to `Provider`: `Merge(ctx context.Context, t Target, ref ChangeRef, req MergeRequest) error`; `type MergeRequest struct { HeadSHA string; Method string }` (`Method`: `squash` default, `merge`, `rebase`); `const MergeSquash/MergeCommit/MergeRebase`.
- Modify `tools/swarmery/internal/repoprovider/errors.go` — `ErrMergeDraft`, `ErrMergeClosed`, `ErrMergeConflict`, `ErrMergeHeadMoved`, `ErrMergeBlocked` (branch protection / required review), each matched by `errors.Is`.
- Modify `tools/swarmery/internal/repoprovider/github/github.go` — `gh pr merge <number> --repo <owner/name> --squash|--merge|--rebase --match-head-commit <sha>`; classify stderr into the typed errors.
- Modify `tools/swarmery/internal/repoprovider/gitlab/gitlab.go` — `glab mr merge <iid> --repo … --squash (when squash) --sha <sha> --yes`; same classification.
- Create/modify tests: `github/merge_test.go`, `gitlab/merge_test.go` (scripted `repoprovider.FakeExec`, as `github_test.go` does).
- Modify every other `Provider` implementation the compiler names (test fakes included) with a `Merge` method.

## Implementation Details

Reuse each provider's `callEnv(host)`, `netCtx`, `repoArg` and its existing error classifier pattern (see how `OpenChangeRequest` maps `gh` output). An empty `HeadSHA` is refused before any call (`ErrMergeHeadMoved` wrapping "no head SHA given") — a merge without a pinned head is never issued. Read `gh pr merge --help` and `glab mr merge --help` on this machine to confirm the flag names; record the CLI versions in the Completion Report.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/099-autopilot-self-closing/README.md (AD-5) and spec.md (SC-5), this doc.
Then read: tools/swarmery/internal/repoprovider/provider.go (Provider, ChangeRef, ChangeStatus, Target), errors.go, github/github.go (OpenChangeRequest 165, Status 237), gitlab/gitlab.go (OpenChangeRequest 172), github/github_test.go (FakeExec scripting), exec.go (FakeExec).
Tasks: the Files and Implementation sections. Tests first, committed alone and failing; tag tests SC-5.
Do NOT: add any caller of Merge, any route, any --admin/--auto/force flag, or run a real merge against any host.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test -count=1 ./internal/repoprovider/...
  cd /Volumes/Work/swarmery/tools/swarmery && go build ./...
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

None.

## Acceptance Criteria

- [ ] First commit holds only test files, and `cd tools/swarmery && go test ./internal/repoprovider/... -run Merge` fails on it
- [ ] `go test ./internal/repoprovider/github -run TestMerge` passes: the scripted call is exactly `gh pr merge 42 --repo o/r --squash --match-head-commit abc123` for `Method: squash`; `--merge` / `--rebase` for the other methods; the argv never contains `--admin`, `--auto` or `--force`
- [ ] `go test ./internal/repoprovider/gitlab -run TestMerge` passes: the argv contains `mr merge 7`, `--sha abc123` and `--yes`, and `--squash` only for `Method: squash`
- [ ] For each provider, scripted host answers for draft, closed, merge conflict, head mismatch and branch protection map to `ErrMergeDraft`, `ErrMergeClosed`, `ErrMergeConflict`, `ErrMergeHeadMoved`, `ErrMergeBlocked` (`errors.Is`), 5 cases per provider
- [ ] `Merge` with an empty `HeadSHA` returns an error and the FakeExec records 0 calls
- [ ] `cd tools/swarmery && go vet ./... && go build ./... && go test -count=1 ./internal/repoprovider/...` exit 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `repoprovider.Provider` is implemented by `internal/repoprovider/github/github.go:51` and `gitlab/gitlab.go`, built by `providers.Factory` and used by 32 non-test sites (landpoll `landpoll.go:130`, `landpoll.go:535`, `cmd/swarmery/landpoll.go:76`, the API land/refresh handlers, `repoprovider/adopt.go`); adding a method breaks every other implementation (test fakes) until each gains `Merge` (sources: rg)
- `gh`/`glab` error texts vary by version: classify on stable substrings and keep an unclassified error as a plain wrapped error, never as success.

## Notes

Test globs are not in the guard: this phase creates `_test.go` files and may add `Merge` to test fakes in existing `_test.go` files.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-20T12:00:00Z
areas: [tools/swarmery/internal/repoprovider]
files: [tools/swarmery/internal/repoprovider/provider.go, tools/swarmery/internal/repoprovider/errors.go, tools/swarmery/internal/repoprovider/github/github.go, tools/swarmery/internal/repoprovider/gitlab/gitlab.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["glab's --sha flag name may differ by version", "several test fakes implement Provider"]
confidence: 0.7
```

## Completion Report
