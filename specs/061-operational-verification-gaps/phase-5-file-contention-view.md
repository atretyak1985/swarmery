# Phase 5 — File contention view
Status: Done (1 criterion deferred)
**Covers:** SC-7

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/file-contention` (worktree off `origin/main`) · **Depends on:** — · **Estimate:** 2–3 h

## Goal

Show the operator when two or more non-finished sessions have touched the same file inside a
time window. That is the shared-checkout collision the fleet keeps hitting when parallel
sessions commit in one repo. The phase adds visibility only, with no locking.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/api/contention.go` and `contention_test.go`.
- Modify `tools/swarmery/internal/api/routes.go` (next to line 299, `GET /api/files/sessions`).
- Modify `tools/swarmery/web/src/api/types.ts` (DTO) and `tools/swarmery/web/src/api.ts` (fetcher, next to line ~2040).
- Create `tools/swarmery/web/src/components/FileContentionBanner.tsx`.
- Modify the sessions list page. Locate it with `grep -rln "sessions" tools/swarmery/web/src/pages | head` and pick the page that renders the session list for a project/global scope.

## Implementation Details

1. **Endpoint** `GET /api/files/contention?project=<slug|id>&hours=<n>`. `hours` defaults to 6 and is clamped to [1, 72].
   - A session counts when `s.status NOT IN ('completed','killed') AND s.hidden = 0 AND p.archived = 0`.
   - A touch counts when `e.ts >= now - hours`. Use the `events` join exactly as `internal/api/files.go:40` does.
   - **Normalise the path** before grouping: when `fc.file_path` is not absolute, join it with `s.cwd`. Do it in Go after the query, not in SQL. First sample the live shape with `sqlite3 ~/.swarmery/swarmery.db "SELECT file_path FROM file_changes ORDER BY id DESC LIMIT 20"` (read-only) and write down what you found in the Completion Report.
   - Group by normalised path and keep groups with ≥2 distinct session ids. Sort by the newest touch, descending, and limit to 50 paths.
   - DTO:
     ```go
     type contentionSessionDTO struct { SessionID int64 `json:"sessionId"`; Title *string `json:"title"`; Status string `json:"status"`; ProjectSlug string `json:"projectSlug"`; Changes int64 `json:"changes"`; LastTouched string `json:"lastTouched"` }
     type contentionPathDTO    struct { Path string `json:"path"`; Sessions []contentionSessionDTO `json:"sessions"` }
     type contentionResponseDTO struct { Hours int `json:"hours"`; Paths []contentionPathDTO `json:"paths"` }
     ```
     `Paths` is always a non-nil slice (`[]`).
   - Project scoping reuses `projectScopePredicate` / `scopeArgs` from `scope.go`, as `files.go` does.
   - Because worktrees have distinct absolute paths, a headless run in its worktree never collides with the main checkout. That is correct: it only flags a truly shared checkout.
2. **Tests** (`contention_test.go`) seed an in-memory store the way the existing api tests do (grep a `_test.go` in `internal/api` that seeds `file_changes`).
   - Two active sessions on one absolute path give 1 group.
   - One active and one completed session give 0.
   - A relative path plus a cwd that resolve to the same absolute path as another session's absolute path give 1 group.
   - A touch older than the window gives 0.
   - A hidden session is excluded.
   - `hours=0` is clamped to 1.
3. **Web**:
   - The `types.ts` DTO carries the comment `/** Go: contentionResponseDTO — GET /api/files/contention. */`. The `api.ts` fetcher is `getFileContention(project?: string, hours?: number)`.
   - `FileContentionBanner` renders nothing when `paths.length === 0`. Otherwise it shows a compact warning: "N files are being edited by more than one live session". It expands into a list of path, then session titles as links to the session detail route the page already uses.
   - Use design tokens only (no raw colours) and keep it keyboard accessible (the expand is a `<button aria-expanded>`).
   - Poll with the same interval or hook the page already uses for live data. Do not add a new polling mechanism.
   - Mount it at the top of the sessions list page.
   - Lint with biome (`npm --prefix …/web run lint`). **Never run `npx prettier`.** The web app has no test runner (no vitest/RTL in `package.json`); do not add one here.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery. Create a worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-file-contention -b feat/file-contention origin/main
Work ONLY in that worktree; the main checkout has unrelated uncommitted web work.
Install web deps in the worktree: npm --prefix /Volumes/Work/swarmery-file-contention/tools/swarmery/web ci

Read first for conventions:
  tools/swarmery/internal/api/files.go, internal/api/scope.go, internal/api/routes.go (~299)
  an internal/api *_test.go that seeds sessions + file_changes + events (grep -l file_changes internal/api/*_test.go)
  tools/swarmery/web/src/api.ts (~2040) and web/src/api/types.ts (~2697)
  tools/swarmery/web/src/components/CommandPalette.tsx (how file sessions are rendered/linked)
  the sessions list page under web/src/pages

Tasks (exact shapes in the phase doc Implementation Details):
 1. Sample live file_path shape read-only; note it for the report (§1).
 2. Implement GET /api/files/contention with path normalisation + window + scoping (§1).
 3. Handler tests, six cases (§2).
 4. DTO + fetcher + FileContentionBanner, mounted on the sessions list page (§3). biome only.

Verify (all must pass):
  go -C /Volumes/Work/swarmery-file-contention/tools/swarmery vet ./...
  go -C /Volumes/Work/swarmery-file-contention/tools/swarmery test ./internal/api/ -run Contention -count=1
  go -C /Volumes/Work/swarmery-file-contention/tools/swarmery test ./internal/api/ -count=1
  npm --prefix /Volumes/Work/swarmery-file-contention/tools/swarmery/web run build
  npm --prefix /Volumes/Work/swarmery-file-contention/tools/swarmery/web run lint
  go -C /Volumes/Work/swarmery-file-contention/tools/swarmery test ./internal/docsfs/ -count=1

Commit on feat/file-contention: feat(swarmery): surface files edited by more than one live session.
Stage explicit paths. Do NOT push, do NOT open a PR, do NOT run make install.

TICK CONTRACT: at phase start set this doc's `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc (the path the execution contract gave you) and flip
each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]` — one edit per task,
immediately. When the last box is ticked, fill `## Completion Report` (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper; ≤50 lines).

Report back: commit sha, the observed file_path shape, test + build output tails.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `go -C …/tools/swarmery test ./internal/api/ -run Contention -count=1` passes all six cases.
- [x] `go -C …/tools/swarmery test ./internal/api/ -count=1` passes, with no regression in the files/search handlers.
- [x] `npm --prefix …/web run build` (tsc included) and `run lint` (biome) succeed, and `go test ./internal/docsfs/` (the glossary drift test) passes.
- [ ] `FileContentionBanner` returns `null` when `paths` is empty (visible in the source), and the Completion Report pastes the API response from a 2-session repro against a `make dev` daemon. The web app has no component-test runner, so none is added in this phase.
- [x] One commit on `feat/file-contention`, not pushed.

## Notes

`idx_fc_path` and `idx_fc_session` already exist (`0001_init.sql:156-157`). The window filter is on `events.ts`. If `EXPLAIN QUERY PLAN` shows a full events scan on the live DB, note it; do not add a migration in this phase.

## Forecast

```yaml
kind: prior
written_at: 2026-09-29T07:00:00Z
areas: [tools/swarmery/internal/api, tools/swarmery/web/src]
files: [tools/swarmery/internal/api/contention.go, tools/swarmery/web/src/components/FileContentionBanner.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["file_path shape mixed absolute/relative", "sessions page has several scope variants", "glossary drift test on new UI strings"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-09-29T09:17:00Z
areas: [tools/swarmery/internal/api, tools/swarmery/web/src]
files: [internal/api/contention.go, internal/api/contention_test.go, internal/api/routes.go, web/src/api/types.ts, web/src/api.ts, web/src/components/FileContentionBanner.tsx, web/src/pages/Sessions.tsx]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["worktree-isolation guard may refuse go -C / npm --prefix against the sibling worktree", "Sessions.tsx layout contract says nothing is hoisted above the timeline", "live refresh must reuse useLiveUpdates without spamming the endpoint"]
confidence: 0.8
```

## Completion Report

**Shipped.** `GET /api/files/contention?project=&hours=` returns the paths that 2 or more non-finished sessions touched inside the window.
- A non-finished session has a status other than `completed` or `killed`, is not hidden, and belongs to a project that is not archived.
- `hours` defaults to 6 and is clamped to [1,72]. A non-integer returns 400.
- Relative paths are normalised against the session cwd. The endpoint returns at most 50 paths, newest first, and the list is never nil.

`FileContentionBanner` sits on the Sessions page. It renders `null` when there is nothing to report. It refreshes off the existing `useLiveUpdates` socket, with a 2 s trailing debounce and a 10 s max-wait. The expand control is a `<button aria-expanded>`, and the live region covers only the headline.

**Commit.** `ce824a36` on `feat/file-contention` (base `a2163494`), not pushed. 7 files, +687.

**Live data** (read-only sample): all 14,037 `file_changes.file_path` values are absolute, so relative-path joining is defensive only. `events.ts` looks like `…T09:15:53.364Z`, and the cutoff is formatted to match. `EXPLAIN QUERY PLAN` shows `SCAN fc` (about 14k rows), with events, sessions and projects looked up by primary key. No migration was needed.

**Verification** (re-run by the controller):
- `go test ./internal/api/ -run Contention` → ok. That is 8 cases: the 6 from the spec plus the 50-path cap and a merge of two spellings of the same path.
- The full `go test ./internal/api/` → `ok 80.9s`.
- `go test ./internal/docsfs/` → ok.
- `web run build` succeeded (tsc; the existing >500 kB chunk warning remains).
- `run lint` → "Checked 275 files, no fixes".

**Review.**
- Round 1: SPEC PASS, QUALITY FAIL. The trailing debounce was re-armed on every `session_updated`, which ingest publishes for each tailed batch, so with streaming sessions the refetch could be postponed indefinitely.
- Fix round 1 added the 10 s max-wait, cleared the timer on a scope change, narrowed the live region, and added 2 tests.
- Round 2: SPEC PASS, QUALITY PASS. One minor note remains: the banner's first appearance may not be announced, because the live region mounts together with its text.

**Deviations.**
- The banner sits below the heading and count line, above the filters. The exception is noted in the Sessions.tsx layout contract.
- A non-integer `hours` returns 400.
- The 2-session repro is an httptest, not a `make dev` daemon. Its output: `{"hours":6,"paths":[{"path":"/work/alpha/internal/reactor/reactor.go","sessions":[{"sessionId":2,…,"status":"idle",…},{"sessionId":1,…,"status":"active",…}]}]}`.

**DEFERRED.** Criterion 4 (a 2-session repro against a running daemon) stays unticked. Check it after `make install`: open two sessions in one checkout, edit one file from both, and `curl :7777/api/files/contention`.

**Where reality diverged.** Faster than forecast (30-90m against the prior's 90m-4h). The refresh design needed one extra review round.

**Blocked calls.** The executor's `git -C <wt> status` calls were refused by the worktree-isolation guard; the controller ran them instead.

**Delegation cost.**
- `@core:implementation-agent`: 417 s + 79 s (fix round), 141k + 151k tokens.
- `@core:code-reviewer`: 62 s + 31 s, 56k + 63k tokens.

**What would have made this cheaper.** A phase-doc line saying that `session_updated` fires for every ingest batch would have prevented the debounce defect and the second review round.
