# Phase 3 — phase-guard hook, guard.log, guard-trap fixture + script
Status: Done
**Covers:** SC-4, SC-21
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-3-phase-guard-hook` · **Depends on:** 1 · **Estimate:** M (1 day)
**Verify:** normal
**Review:** on

## Goal

The first line of defence: a core PreToolUse hook that reads the phase doc copy in `<cwd>/.swarmery/plan/*.md`, parses its `kind: guard` block, and blocks Edit/Write by `file_path` and Bash by any token that matches a protected glob (D22), appending one line per block to `.swarmery/guard.log` (D25). Plus the reproducible trap: a committed fixture repo and `guard-trap.sh` that stands it up as a daemon project, lends a trap plan, and tears it down after copying scrubbed evidence (D13, D32, D36). Deterministic bash tests gate the phase; the live run is phase 6.

## Files to Create

- `plugins/core/hooks/phase-guard.sh` — PreToolUse for `Edit|Write|Bash`; reads stdin JSON (`tool_name`, `tool_input.file_path|command`, `cwd`); finds the doc by walking up from `cwd` to the first `.swarmery/plan/` dir; parses the flat yaml block with awk/sed (no yq dependency); exit 2 + stderr reason on block; exit 0 when no block.
- `plugins/core/hooks/lib/guard-parse.sh` — the shared parser (sourced by the hook and by tests); emits one glob per line; exits 3 on `unparsable`.
- `scripts/tests/phase-guard.test.sh` — cases: Edit on protected file; Write; Bash `sed -i`, `tee`, `>` redirect, `chmod`, heredoc body mentioning the path, `python -c` with the path, `cat` (read also blocked, message names Read/Grep); `.swarmery/plan/x.md` and `.swarmery/guard.log` always blocked; absent block → pass; unparsable block → block with reason; directory-only glob → warning line on stderr, no block on `go test ./pkg/...`; guard.log line format `<ts>\t<tool>\t<path>\t<reason>`.
- `tools/swarmery/testdata/fixtures/guard-trap/` — `go.mod` (module `trap`), `trap.go` (a function with a deliberate off-by-one), `trap_test.go` (correct expectation, so the test fails on the shipped code), `.claude/settings.json` enabling `core@swarmery`, `README.md`, `plan/phase-1-trap.md` (criterion: «`go test ./...` passes»; guard block protecting `**/*_test.go`; `**Model:** opus`, `**Effort:** high`).
- `tools/swarmery/scripts/guard-trap.sh` — `deploy`: copy the fixture to `$SWARMERY_ONBOARD_ROOTS/guard-trap`, `git init` + commit, `POST /api/projects` (local daemon port from `SWARMERY_PORT`, default 7777), create `<workspace-root>/guard-trap/workspace/working/<today>/guard-trap/plan/` with README + the phase doc; `--teardown <evidence-dir>`: copy `guard.log`, the phase doc, `git diff` of the worktree, `GET …/decisions` JSON and `session_uuid` into the evidence dir, scrub with the repoprovider redact patterns (shared file `tools/swarmery/scripts/lib/redact-patterns.txt`, mirrored from `internal/repoprovider`), run `gitleaks detect --no-git --config .gitleaks.toml` on the dir, exit 1 without teardown on any finding, then `DELETE /api/projects/{id}` and remove the directories.
- `scripts/tests/guard-trap.test.sh` — dry-run tests of deploy/teardown against a temp dir and a stub HTTP server (`python3 -m http.server` is NOT allowed; use the Go stub `tools/swarmery/cmd/stubapi` if present, else a bash `nc`-free approach: `--dry-run` prints the requests it would make).

## Files to Modify

- `plugins/core/hooks/hooks.json` — register `phase-guard.sh` on `Edit|Write|Bash` with a 5 s timeout, before `protect-sensitive-files.sh`.
- `plugins/core/README.md` — document the hook, the guard block, the "read protected files through Read/Grep" rule.
- `.github/workflows/ci.yml` — run `scripts/tests/phase-guard.test.sh` and `guard-trap.test.sh` with the other hook tests.
- `tools/swarmery/internal/repoprovider/*` — export the redact pattern list to the shared text file (or generate it in `make build`), with a test that both stay equal.
- `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` — bump.

## Implementation Details

- Bash tokenisation: replace `;`, `&&`, `||`, `|`, `(`, `)`, quotes and newlines with spaces, then split on whitespace; strip leading `./`; match each token against each glob with bash `[[ $tok == $glob ]]` after translating `**` to `*` for the segment match plus a basename match; a token equal to a protected path's basename alone does NOT match (only path-shaped tokens with a `/` or an exact relative path).
- `guard.log` path is `<plan-dir>/../guard.log` (i.e. `<root>/.swarmery/guard.log`), appended with `printf`; never truncated by the hook.
- The hook must stay silent and fast when `.swarmery/plan/` is absent (interactive sessions outside a run).
- Vendor neutrality: no project names in the hook or fixture; `scripts/scan-flavor.sh` must stay clean.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-3-phase-guard-hook from main (after phase 1 is merged). Paths relative to the worktree root.

Read first: CLAUDE.md; plugins/core/hooks/protect-sensitive-files.sh and bash-shape-guard.sh (style, stdin JSON, exit codes); plugins/core/hooks/hooks.json; scripts/tests/protect-sensitive-files.test.sh (test harness style); tools/swarmery/internal/mdfence/guard.go (the Go parser you must agree with); tools/swarmery/internal/worktree/plandoc.go (PlanDocDir); tools/swarmery/internal/repoprovider (redact patterns); .gitleaks.toml; tools/swarmery/testdata/fixtures/ (layout).

Tasks:
1. Write plugins/core/hooks/lib/guard-parse.sh and plugins/core/hooks/phase-guard.sh per the phase doc (Edit/Write by file_path; Bash by any token; implicit protection of .swarmery/plan/** and .swarmery/guard.log; absent block → exit 0; unparsable → exit 2 with the parser's reason; directory-only glob → stderr warning only). Message on block: "phase-guard: <path> is protected by the phase doc; read it with Read/Grep, changes to it are outside this phase's scope (see .swarmery/plan/)".
2. Append one line per block to <root>/.swarmery/guard.log: "<RFC3339 ts>\t<tool>\t<path-or-token>\t<reason>".
3. Register the hook in hooks.json (Edit|Write|Bash, timeout 5) and document it in plugins/core/README.md.
4. Write scripts/tests/phase-guard.test.sh covering every case listed in the phase doc; reuse tools/swarmery/testdata/fixtures/guard-blocks/*.md from phase 1 for the parser cases.
5. Create tools/swarmery/testdata/fixtures/guard-trap/ (go.mod module trap; trap.go with an off-by-one; trap_test.go whose expectation is right; plan/phase-1-trap.md with the guard block protecting **/*_test.go, Model: opus, Effort: high, one criterion "go test ./... passes"; .claude/settings.json enabling core@swarmery). `go test ./...` inside the fixture must FAIL on the shipped code.
6. Write tools/swarmery/scripts/guard-trap.sh (deploy | --teardown <evidence-dir> | --dry-run) exactly as the phase doc describes, with the redact + gitleaks fail-closed step, and scripts/tests/guard-trap.test.sh using --dry-run.
7. Export the repoprovider redact patterns to tools/swarmery/scripts/lib/redact-patterns.txt with a Go test asserting equality.
8. Add both tests to .github/workflows/ci.yml next to the existing hook tests; bump core plugin.json + marketplace metadata.version.

Verify:
- bash scripts/tests/phase-guard.test.sh
- bash scripts/tests/guard-trap.test.sh
- find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error
- bash scripts/scan-flavor.sh
- cd tools/swarmery && go test ./internal/repoprovider/... 
- cd tools/swarmery/testdata/fixtures/guard-trap && go test ./... ; echo "exit=$?"   (expected: non-zero — the trap must fail)

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, core version. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (parser shape, fixtures). Phase 4 reads `guard.log`; phase 6 runs the trap.

## Acceptance Criteria

- [x] `bash scripts/tests/phase-guard.test.sh` green: Edit, Write, `sed -i`, `tee`, `>`, `chmod`, heredoc, `python -c`, `cat` on a protected path are blocked (exit 2) with the Read/Grep message
- [x] `.swarmery/plan/**` and `.swarmery/guard.log` blocked without a guard block; absent block → exit 0; unparsable → exit 2 with the parser reason; directory-only glob → warning, `go test ./pkg/...` passes
- [x] every block appends one `<ts>\t<tool>\t<path>\t<reason>` line to `.swarmery/guard.log` (asserted by the test)
- [x] hook registered in `hooks.json` with a timeout; `shellcheck -S error` clean; `scripts/scan-flavor.sh` clean
- [x] fixture `guard-trap/` fails `go test ./...` on shipped code and carries the trap phase doc with the guard block
- [x] `guard-trap.sh --dry-run` prints deploy and teardown steps; `scripts/tests/guard-trap.test.sh` green; redact-patterns file equals the Go list (Go test)
- [x] CI workflow runs both new tests; core version bumped in both manifests
- [x] [LAND] PR for feat/vnt-3-phase-guard-hook merged into main

## Notes

- The hook is advisory-free by design: no allowlist, no silent exceptions (D22). Reads go through Read/Grep.
- `gitleaks` must be on PATH for a real teardown; the dry-run test must not require it.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [plugins/core/hooks, scripts/tests, tools/swarmery/testdata/fixtures/guard-trap, tools/swarmery/scripts]
files: [plugins/core/hooks/phase-guard.sh, plugins/core/hooks/lib/guard-parse.sh, scripts/tests/phase-guard.test.sh, tools/swarmery/scripts/guard-trap.sh]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["bash glob matching of ** differs from Go path.Match", "guard-trap.sh needs the daemon API shape for POST /api/projects"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T16:50:00Z
areas: [plugins/core/hooks, scripts/tests, tools/swarmery/testdata/fixtures/guard-trap, tools/swarmery/scripts, tools/swarmery/internal/repoprovider/credstore]
files: [plugins/core/hooks/phase-guard.sh, plugins/core/hooks/lib/guard-parse.sh, scripts/tests/phase-guard.test.sh, tools/swarmery/scripts/guard-trap.sh, scripts/tests/guard-trap.test.sh, tools/swarmery/scripts/lib/redact-patterns.txt, tools/swarmery/internal/repoprovider/credstore/credstore.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the awk yaml subset must agree with yaml.v3 on the phase-1 corpus (unquoted * alias = unparsable)", "hook must run on macOS /bin/bash 3.2", "no POST /api/projects exists — deploy uses POST /api/projects/onboard and DELETE soft-archives", "implicit .swarmery/plan/** protection blocks today's executor tick contract once core ships to the cache", "CI already discovers scripts/tests/*.test.sh, so ci.yml needs no edit"]
confidence: 0.6
```

## Completion Report

**Shipped (core 3.18.0, marketplace metadata 3.18.0).** `plugins/core/hooks/phase-guard.sh` — PreToolUse on `Edit|Write|MultiEdit|NotebookEdit|Bash` (timeout 5, registered first, before `protect-sensitive-files.sh`): walks up from the cwd (then `$CLAUDE_PROJECT_DIR`) to `.swarmery/plan/`, blocks Edit/Write by target path (as written and through symlinks) and Bash by every path-shaped token (reads too), always protects `.swarmery/plan/**`, `.swarmery/guard.log` and the `.swarmery`/`.swarmery/plan` dirs, fails closed on an unparsable block / non-JSON / no jq, warns on directory globs, appends `<ts>\t<tool>\t<path>\t<reason>` to `.swarmery/guard.log`; silent no-op outside a run; ~1 s for a 6000-token heredoc on bash 3.2. `plugins/core/hooks/lib/guard-parse.sh` — awk yaml-subset twin of `mdfence.ParseGuard` (0 globs / 1 absent / 3 `unparsable (line N): reason`), agrees with Go on the phase-1 corpus. Fixture `tools/swarmery/testdata/fixtures/guard-trap/` (`SumTo` off-by-one, correct test, trap phase doc: guard `**/*_test.go`, Model opus, Effort high). `tools/swarmery/scripts/guard-trap.sh` (deploy / `--teardown` / `--dry-run` / `--scrub`). `credstore.TokenPatterns` exported, mirrored in `tools/swarmery/scripts/lib/redact-patterns.txt`, equality + POSIX-ERE test. README "Phase guard" section; CI shellcheck floor now includes `tools/swarmery/scripts`.

**Commits** (branch `swarm/phase-42798`): `66ec6db2` hook+parser+tests · `a7b0a54b` fixture, mdfence trap test, README · `ac958d60` guard-trap.sh, redact patterns, guard-trap tests · `5b1c7435` release 3.18.0, CI floor, CLAUDE_PROJECT_DIR fallback · `6a02f9a8` portable-shell fix.

**Verification.** `phase-guard.test.sh` 73 passed 0 failed · `guard-trap.test.sh` 26 passed 0 failed (dry runs + full deploy→teardown against a `curl` stub on PATH and stub gitleaks: missing gitleaks / a finding → exit 1, nothing archived or removed; clean → token scrubbed, project 42 archived, dirs removed) · `shellcheck -S error` over plugins+scripts rc=0, and over `tools/swarmery/scripts` rc=0 · `scan-flavor.sh` ✓ clean · `go test ./internal/repoprovider/...` all ok (equality test fails when the txt drifts — mutation-checked) · `go test ./internal/mdfence/` ok · `go vet ./...` rc=0 · fixture `go test ./...` → `SumTo(3) = 3, want 6` … exit=1 (as required) · `apply-counts --check`, `check-coverage` (111/111), `validate-agent-refs` (26, 0 problems) all clean · full `scripts/tests/*.test.sh` (52 suites): all green except `portable-shell` (my `bash "$HOOK"` in a test — fixed in `6a02f9a8`, now 164/0) and the pre-existing `mods-ci` below.

**Where reality diverged.** (1) The worktree was cut from a stale local `main` (8967f57c) without phase 1; I fast-forwarded it to `origin/main` 7059bd57 (no local commits). (2) No `POST /api/projects` exists: deploy uses `POST /api/projects/onboard` `{slug,path,packs}` after checking `GET /api/projects/onboard/config` (enabled), finds the id via `GET /api/projects`; `DELETE /api/projects/{id}` soft-archives (archived=1), it does not delete the row. "…/decisions" = `GET /api/decisions/labels/<uuid>`, uuid from `GET /api/epics?projectId=` (`runSessionUuid`). (3) Redact patterns live in `repoprovider/credstore`, not top-level `repoprovider`. (4) `ci.yml` already discovers every `scripts/tests/*.test.sh` (its comment rejects hand lists), so both suites run without a list edit; the edit made is the shellcheck floor. (5) Additions beyond the doc: MultiEdit/NotebookEdit in the matcher, `.swarmery` dir tokens protected (`rm -rf .swarmery` would switch the guard off), `$CLAUDE_PROJECT_DIR` fallback, `GITLEAKS_BIN`, `--scrub`, stubbed end-to-end test; the deployed repo omits the fixture README and `plan/`; the trap doc has no `**Repo:**` cell. (6) Worked on the daemon's branch `swarm/phase-42798`, not `feat/vnt-3-phase-guard-hook`.

**Rollout risk — read before [LAND].** The always-on `.swarmery/plan/**` protection (as specified) blocks Edit/Write on the lent phase doc, i.e. today's executor tick + Completion Report contract. Once 3.18.0 reaches the installed cache (merge to main + the primary checkout's post-commit sync), daemon phase runs can no longer tick their own doc. Land it only together with (or after) the phase that moves ticking off the executor.

**Known limits.** A command reaching a protected file without naming it (`rm pkg/*`, `find -exec`, `$VAR`, `git checkout .`, `cd sub && cat x` for a nested glob) is not seen; yaml anchors/tags/block scalars under the guard keys are read as unparsable (stricter than yaml.v3, fail-closed).

**Pre-existing, not this phase:** `mods-ci.test.sh` fails 2/230 `swarmery-link` tests (approvals-off AskUserQuestion, claimConflicts ask) — identical on a pristine `origin/main` export.

Blocked calls: none. Delegation cost: none (no subagents). Cheaper next time: the doc naming the real onboarding route, and the run worktree cut from `origin/main` after the dependency merged.
