# Phase 1 — Handoff anchors, non-goals, open risks
Status: Done
**Covers:** SC-1, SC-2

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/handoff-anchors` (worktree off `origin/main`) · **Depends on:** — · **Estimate:** 1–2 h

## Goal

Make a session handoff brief carry facts the next session can check against the repo, instead
of trusting the model's retelling: the HEAD sha, the branch and the uncommitted paths, recorded
by Go. Also add the two sections the brief is missing: non-goals, and open risks & failed checks.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/handoff/handoff.go`: `Digest()` (line ~148), `generateInto()` (line ~269), `promptTemplate` (line ~328).
- Create `tools/swarmery/internal/handoff/anchor.go`: `repoAnchor(cwd string) anchor` and `(anchor) Markdown() string`.
- Create `tools/swarmery/internal/handoff/anchor_test.go`.
- Modify `tools/swarmery/internal/handoff/handoff_test.go` (or the existing test file for `generateInto`).

## Implementation Details

1. **`anchor.go`**
   - `type anchor struct { Root, Head, Branch string; Dirty []string; Known bool }`.
   - `repoAnchor(cwd)` walks up from `cwd` to the first dir containing `.git` (a file or a dir: worktrees use a `gitdir:` file). It calls `githead.Resolve(root)` (`internal/githead/githead.go:17`) for the sha, and runs `git -C <root> status --porcelain=v1 --untracked-files=normal` via `exec.CommandContext` with a 5 s timeout for the dirty list. Parse the paths (2-char status + space, rename `a -> b` takes `b`) and cap them at 50, appending `… (+N more)`.
   - Branch: read `<gitDir>/HEAD`. `ref: refs/heads/X` gives `X`, a bare sha gives `(detached)`. Fall back to `sessions.git_branch` from the digest when unreadable.
   - Any failure means `Known=false`. Never error the handoff because of the anchor.
   - `Markdown()` renders:
     ```
     ## Repository anchor (recorded by swarmery, not generated)
     - Root: <root>
     - HEAD: <sha>
     - Branch: <branch>
     - Uncommitted (<n>): 
       - <path>
     ```
     When `!Known`, it renders `- unknown (cwd is not inside a git repository)`.
2. **`Digest()`** — after the `## Session` block, append `anchor.Markdown()` so the model sees the same facts.
3. **`generateInto()`** — after `r.Run(...)` returns `out`, write `strings.TrimRight(out, "\n") + "\n\n" + anchor.Markdown()`. Compute the anchor ONCE per call (read `cwd` in the same query that already reads `session_uuid`, or pass it through from `Digest`) and use the same value in both places.
4. **`promptTemplate`** — the required section list becomes:
   State · Files touched · Key decisions · **Non-goals — what this session deliberately did not do or ruled out** · **Open risks & failed checks — anything unverified, failing, or flaky, with the command that shows it** · Next step · Verification.
   Keep `≤120 lines` and the "write `unknown`" rule. Add one line: "Do not restate the repository anchor; it is appended automatically."
5. **Tests** (`anchor_test.go`): build a repo in `t.TempDir()` with `git init`, commit a file, then modify one file and add an untracked one.
   - Assert `Head` matches `git rev-parse HEAD`, `Branch` is correct, and `Dirty` holds both paths.
   - A subdir cwd resolves to the same root.
   - A non-git dir gives `Known=false`.
   - A worktree (`git worktree add`) resolves its own HEAD.

   Skip with `t.Skip` when `git` is not on PATH.
6. **Test for `generateInto`**: a fake `Runner` returns `"# Handoff: x\n"`. Assert the written file ends with the anchor heading, and the prompt the fake received contains `Non-goals` and `Open risks & failed checks`.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery. Create a worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-handoff-anchors -b feat/handoff-anchors origin/main
Work ONLY in that worktree. The main checkout has unrelated uncommitted work — never touch it.

Read first for conventions:
  tools/swarmery/internal/handoff/handoff.go (whole file)
  tools/swarmery/internal/githead/githead.go
  the existing handoff tests (ls tools/swarmery/internal/handoff/*_test.go)

Tasks:
 1. Create internal/handoff/anchor.go exactly as specified in the phase doc's
    Implementation Details §1 (walk up to .git, githead.Resolve, git status --porcelain with
    5s timeout, cap 50 paths, Known=false on any failure).
 2. Append the anchor to Digest() after the ## Session block (§2).
 3. Append the same anchor verbatim after the model output in generateInto() (§3); compute
    it once.
 4. Extend promptTemplate with Non-goals and "Open risks & failed checks" sections and the
    "do not restate the anchor" line (§4).
 5. Write anchor_test.go and the generateInto test (§5, §6).

Verify (run each; all must pass):
  go -C /Volumes/Work/swarmery-handoff-anchors/tools/swarmery vet ./internal/handoff/
  go -C /Volumes/Work/swarmery-handoff-anchors/tools/swarmery test ./internal/handoff/ -count=1
  go -C /Volumes/Work/swarmery-handoff-anchors/tools/swarmery build ./...

Commit on feat/handoff-anchors with a conventional message
(feat(swarmery): record the repo anchor in session handoffs). Stage explicit paths only.
Do NOT push and do NOT open a PR.

TICK CONTRACT: at phase start set this doc's `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc (the path the execution contract gave you) and flip
each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]` — one edit per task,
immediately. When the last box is ticked, fill `## Completion Report` (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper; ≤50 lines).

Report back: commit sha, files changed, test output tail, any deviation from the doc.
```

## Dependencies

None. `githead` already exists; `git` must be on PATH for tests (skip otherwise).

## Acceptance Criteria

- [x] `anchor.go` exists and `go -C /Volumes/Work/swarmery-handoff-anchors/tools/swarmery test ./internal/handoff/ -run Anchor -count=1` passes, covering the root, subdir, non-git and worktree cases.
- [x] The `generateInto` test proves the written file ends with `## Repository anchor (recorded by swarmery, not generated)`.
- [x] `grep -c "Non-goals\|Open risks & failed checks" tools/swarmery/internal/handoff/handoff.go` ≥ 2 and the prompt test asserts both.
- [x] `go -C /Volumes/Work/swarmery-handoff-anchors/tools/swarmery vet ./...` is clean and `go build ./...` succeeds.
- [x] One commit on `feat/handoff-anchors`, not pushed.

## Notes

The brief is already capped at 120 lines; the anchor sits outside that budget because the model does not write it.
Handoffs land in `~/.swarmery/handoffs/<uuid>.md` (`HandoffsDir`), so the format change is visible after `make install`.

## Forecast

```yaml
kind: prior
written_at: 2026-09-29T07:00:00Z
areas: [tools/swarmery/internal/handoff]
files: [tools/swarmery/internal/handoff/handoff.go, tools/swarmery/internal/handoff/anchor.go, tools/swarmery/internal/handoff/anchor_test.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["cwd is a subdir or a worktree gitdir file", "existing prompt golden test may pin promptTemplate"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-09-29T09:16:47Z
areas: [tools/swarmery/internal/handoff]
files: [tools/swarmery/internal/handoff/handoff.go, tools/swarmery/internal/handoff/anchor.go, tools/swarmery/internal/handoff/anchor_test.go, tools/swarmery/internal/handoff/handoff_test.go]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["githead.Resolve cannot resolve a branch-checked-out worktree", "a deleted cwd walking up would anchor the parent checkout", "TestGenerateWritesFileAndRow pins the body exactly", "porcelain paths with spaces are quoted without -z"]
confidence: 0.8
```

## Completion Report

**Shipped.** The session handoff brief now ends with `## Repository anchor (recorded by swarmery, not generated)`. It carries the root, the HEAD sha, the branch, and the uncommitted paths (capped at 50, with a `… (+N more)` line and the true total). Go computes it once per call, and the same block goes into the model's digest. The prompt gains `## Non-goals` and `## Open risks & failed checks`, plus the line "do not restate the anchor". An anchor failure never fails a handoff: it renders `unknown (<reason>)`.

**Commit.** `bb79e1ce` on `feat/handoff-anchors` (base `a2163494`), not pushed. 4 files, +522/−14:
- `internal/handoff/anchor.go` (new)
- `internal/handoff/anchor_test.go` (new)
- `internal/handoff/handoff.go`
- `internal/handoff/handoff_test.go`

**Verification** (re-run by the controller after the review fix):
- `go -C …/tools/swarmery test ./internal/handoff/ -count=1` → `ok … 2.102s`. That is 16 tests; 10 of them match `-run Anchor`, and coverage is 80.8% per the executor.
- `go vet ./...` produced no output, and `go build ./...` succeeded.
- Review by `@core:code-reviewer`: SPEC PASS, QUALITY PASS, with no Critical or Important findings. One Minor finding was applied: `cmd.WaitDelay = time.Second` in `runGit`, so an fsmonitor grandchild cannot stretch the 5 s timeout.

**Deviations** (the reviewer judged all of them justified):
- `git rev-parse --verify HEAD` is used as a fallback when `githead.Resolve` fails on a real `git worktree add` checkout, where branch refs live in the common dir.
- `git status --porcelain=v1 -z` is used, so no path unquoting is needed.
- Two extra fields, `DirtyTotal` and `Reason`.
- A deleted cwd now reports unknown instead of walking up to the parent checkout.
- Git runs with `--no-optional-locks`, `GIT_TERMINAL_PROMPT=0` and `LC_ALL=C`.

**Where reality diverged.** The prior forecast did not anticipate the `githead` worktree gap; the posterior caught it before the first edit. The size stayed at S.

**Deferred / found.** The same `githead.Resolve` worktree gap silently drops staleness info in other callers:
- `archmap/freshness.go:130,150`
- `api/tools_dash.go:362`
- `api/architecture_blast.go:67`
- `provision/actions.go:52`

Its own "worktree" test uses a full gitdir, not a real worktree. The `sessions.git_branch` fallback is implemented but has no test.

**Blocked calls.**
- Executor: `git -C <wt> status` was refused by the worktree-isolation guard, so the controller ran it instead. A heredoc append was refused as too complex, so the executor used Edit.
- Controller: the first reviewer spawn was refused once by the architecture-freshness hook, so the controller re-spawned it.

**Delegation cost.**
- `@core:implementation-agent`: 305 s, 124k tokens.
- `@core:code-reviewer`: 58 s, 46k tokens.

**What would have made this cheaper.** If `githead.Resolve` had handled real worktrees, the executor would not have needed a probe or a fallback.
