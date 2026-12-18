# Phase 6 — Sensitive-files hook: template and temp-dir exemptions

Status: Done
**Repo:** /Volumes/Work/swarmery · **Branch:** the run branch the daemon mints off `main` (manual run: `fix/inbox-triage-6-hook-exemptions`) · **Depends on:** — · **Estimate:** 2–3 h
**Covers:** SC-15

## Goal

Remove the two observed false positives of `protect-sensitive-files.sh` — a
dotenv template in a repo and a lock file in a scratchpad worktree — with two
narrow exemptions, and nothing wider.

## Files to Create / Files to Modify

- Modify `plugins/core/hooks/protect-sensitive-files.sh`.
- Modify `scripts/tests/protect-sensitive-files.test.sh`.
- Modify `plugins/core/.claude-plugin/plugin.json` (`3.9.4` → `3.9.5`) and `.claude-plugin/marketplace.json` (`metadata.version` and the core entry, `3.9.4` → `3.9.5`). Re-read both first; if `main` has moved past `3.9.4`, bump the patch of whatever is there.
- Modify any prose under `plugins/core/` that states `.env.example` is blocked (grep for it).

## Implementation Details

Current behaviour: the `.env*` rule is a basename prefix match (line 86, its
comment lists `.env.example` as covered); lock files match by exact basename
with no regard to the path (lines 30–34, 52–60). Two weeks of live data: three
blocks — one `.env*` in a repo, one `package-lock.json` under
`/private/tmp/…/scratchpad/…`, one `settings.local.json` (a true positive).

**Exemption 1 — dotenv templates.** Before the `.env*` block:

```bash
# Template dotenv files document variable NAMES and are committed; they hold no
# secrets. Only a TRAILING suffix counts: .env.example.local stays blocked.
case "$base_name" in
  .env*.example|.env*.sample|.env*.template) env_template=1 ;;
  *) env_template=0 ;;
esac
```

and the `.env*` block runs only when `env_template` is 0. No other rule reads
this flag: `*.pem`, `*.key`, `id_rsa*`, `.npmrc`, `credentials*`, `*.tfvars`,
`settings.local.json` and the rest stay exactly as they are.

**Exemption 2 — lock files under the OS temp dir.** Move the existing
"canonicalize a relative file_path against the hook's cwd" block (lines 167–175)
above the lock-file loop so `abs_file_path` is available, then:

```bash
# A lock file in a scratch copy under the OS temp dir is not the project's lock
# file. A path with a ".." segment never qualifies.
under_os_tmp=0
case "$abs_file_path" in
  */../*|*/..) ;;
  /tmp/*|/private/tmp/*) under_os_tmp=1 ;;
esac
tmp_root="${TMPDIR%/}"
if [ "$under_os_tmp" -eq 0 ] && [ -n "$tmp_root" ] && [ "$tmp_root" != "/" ]; then
  case "$abs_file_path" in
    */../*|*/..) ;;
    "$tmp_root"/*|/private"$tmp_root"/*) under_os_tmp=1 ;;
  esac
fi
```

The lock-file loop is skipped when `under_os_tmp` is 1. The protected-directory
loop (`.git`, `node_modules`, `dist`, `build`, `.next`, `coverage`), the
credential block and every later block ignore the flag.

**Neutrality.** `plugins/**` must not name a consumer project, a company or a
machine path. Comments use neutral wording ("a scratch copy under the OS temp
dir"); the test uses `/repo/…` and `/tmp/…` paths. `bash 3.2` compatible
(macOS): no `realpath -m`, no associative arrays.

## Copy-paste Agent Prompt

```
You are executing phase 6 of the plan "inbox-triage-fixes" in the swarmery repo
(a Claude Code plugin marketplace; this phase touches plugins/core and scripts).
Work only inside your run root.

Read first: plugins/core/hooks/protect-sensitive-files.sh (whole file);
scripts/tests/protect-sensitive-files.test.sh (the assert/jp helpers);
docs/NEUTRALITY.md; CLAUDE.md sections "Commands" and "Hard rules";
.github/PULL_REQUEST_TEMPLATE.md (the Gates list).

Tasks
1. Implement exemption 1 and exemption 2 exactly as scoped in this doc. Update
   the comment on the .env* block so it no longer claims .env.example is covered.
2. Tests — add to scripts/tests/protect-sensitive-files.test.sh (add a helper
   that also sets `cwd` in the JSON, and one that runs the hook with TMPDIR set):
   allow (0): /repo/.env.example, /repo/.env.sample, /repo/.env.template,
     /repo/.env.local.example, /tmp/w/package-lock.json,
     /private/tmp/s/u/scratchpad/wt/yarn.lock, /tmp/w/pnpm-lock.yaml,
     $TMPDIR/w/package-lock.json (TMPDIR=/var/folders/x/T/),
     relative package-lock.json with cwd /tmp/w.
   block (2): /repo/.env, /repo/.env.production, /repo/.env.example.local,
     /repo/package-lock.json, relative package-lock.json with cwd /repo,
     /tmp/../repo/package-lock.json, /tmp/w/.env, /tmp/w/server.pem,
     /tmp/w/.git/config, /tmp/w/node_modules/x/package-lock.json,
     /repo/package-lock.json with TMPDIR=/ and with TMPDIR unset.
   Every pre-existing assertion must still pass unchanged.
3. Grep plugins/core for prose that says .env.example is blocked and align it.
4. Bump core's semver (patch) in plugins/core/.claude-plugin/plugin.json and the
   marketplace manifest's metadata.version and core entry to match.
5. Run every gate in the Verify block and paste the real output in the report.

Verify (from <root>)
  bash -n plugins/core/hooks/protect-sensitive-files.sh
  shellcheck -S error plugins/core/hooks/protect-sensitive-files.sh scripts/tests/protect-sensitive-files.test.sh
  bash scripts/tests/protect-sensitive-files.test.sh
  bash scripts/scan-flavor.sh
  bash scripts/docgen/apply-counts.sh --check
  bash scripts/docgen/check-coverage.sh
  bash scripts/validate-agent-refs.sh
  python3 -m json.tool plugins/core/.claude-plugin/plugin.json
  python3 -m json.tool .claude-plugin/marketplace.json

TICK CONTRACT — the platform renders this doc live. At phase start flip
`Status:` to `In progress`. Before your first code edit add a `kind: posterior`
yaml block beside the prior in `## Forecast`. The moment a task's verification
passes, edit THIS phase doc by the path your execution contract gave you (never
an absolute path outside your root) and flip each criterion it satisfies
`- [ ]` → `- [x]`, one edit per task, never batched, never for an unmet
criterion. When the last box is ticked fill `## Completion Report` (≤ 50 lines):
what shipped, commits, verification output, deviations, then **Blocked calls**,
**Delegation cost**, **What would have made this cheaper** (one sentence) — each
written out even when "none".

Note: this session runs the INSTALLED hook from the plugin cache, not your
edit. If the hook blocks your own edit of a test fixture, that is the old
behaviour — report it under Blocked calls; do not work around a guardrail.

Report back: commits, the full test output, the new version numbers. Do not
push, open a PR or merge unless your run contract says so.
```

## Dependencies

None. Independent of every other phase; phase 8 checks the consumer-side effect.

## Acceptance Criteria

- [x] **6.1** `bash scripts/tests/protect-sensitive-files.test.sh` passes with the nine allow cases and twelve block cases listed in task 2, and every assertion that existed before.
- [x] **6.2** `bash -n` and `shellcheck -S error` on the hook and its test report nothing.
- [x] **6.3** `bash scripts/scan-flavor.sh` reports `✓ clean`.
- [x] **6.4** `bash scripts/docgen/apply-counts.sh --check`, `bash scripts/docgen/check-coverage.sh` and `bash scripts/validate-agent-refs.sh` pass.
- [x] **6.5** `plugins/core/.claude-plugin/plugin.json` and the marketplace manifest carry the same bumped core version and both pass `python3 -m json.tool`.

## Notes

- A symlink under the temp dir that points into a repo is not resolved; the
  exemption covers lock files only, so the exposure is a lock-file edit.
- Consumers get the change through `/plugin update`; the operator's own sessions
  through `scripts/sync-cache.sh`. Until then advisor rule R3 keeps counting.

## Forecast

```yaml
kind: prior
written_at: 2026-09-30T12:45:00Z
areas: [plugins/core/hooks, scripts/tests, plugins/core/.claude-plugin, .claude-plugin]
files: [plugins/core/hooks/protect-sensitive-files.sh, scripts/tests/protect-sensitive-files.test.sh, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["bash 3.2 case-pattern quoting with $TMPDIR", "the installed hook may block the executor's own fixture edits", "core version may have moved on main"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-09-30T13:42:34Z
areas: [plugins/core/hooks, scripts/tests, plugins/core/.claude-plugin, .claude-plugin]
files: [plugins/core/hooks/protect-sensitive-files.sh, scripts/tests/protect-sensitive-files.test.sh, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json]
size_band: S
duration_band: 15-45m
outcome: done
risks: ["marketplace.json core entry carries no version field — only metadata.version can be bumped there", "fresh worktree has no .flavor-tokens* files, so the neutrality scan may be vacuous here", "the test prints only failures, so naming the 21 new cases in the output needs an opt-in verbose line in the assert helper", "no prose under plugins/core claims .env.example is blocked besides the hook's own comment — task 3 is likely a no-op"]
confidence: 0.85
```

## Completion Report

**Shipped** (headless plan run, 2026-09-30; commit `6d068cd3` on `swarm/plan-566`, not pushed).
- `plugins/core/hooks/protect-sensitive-files.sh`: (1) a `.env*` basename ending in `.example`, `.sample` or `.template` skips the `.env*` rule — trailing suffix only, `.env.example.local` stays blocked, no other rule reads the flag; (2) lock files under `/tmp`, `/private/tmp`, `$TMPDIR` or `/private$TMPDIR` skip the lock-file loop — a path with a `..` segment never qualifies, `TMPDIR` unset/empty/`/` widens nothing. The cwd-canonicalize block moved above the lock-file loop, logic unchanged.
- `scripts/tests/protect-sensitive-files.test.sh`: 9 allow + 12 block cases, helpers `record`, `assert_tmpdir` (TMPDIR pinned or unset), `jpc` (payload with `cwd`), opt-in `VERBOSE=1`.
- core `3.9.4` → `3.9.5` in `plugins/core/.claude-plugin/plugin.json` and `.claude-plugin/marketplace.json` `metadata.version`.

**Verification** (controller, on the reconciled plan tree):
```
$ VERBOSE=1 bash scripts/tests/protect-sensitive-files.test.sh   → protect-sensitive-files: 50 passed, 0 failed
$ bash -n plugins/core/hooks/protect-sensitive-files.sh          → (silent)
$ shellcheck -S error <hook> <test>                              → (silent)
$ bash scripts/scan-flavor.sh                                    → ✓ clean — no project/domain tokens remain
$ bash scripts/docgen/apply-counts.sh --check                    → (silent, exit 0)
$ bash scripts/docgen/check-coverage.sh                          → checked=109 documented=109 problems=0
$ bash scripts/validate-agent-refs.sh                            → checked=26 problems=0
$ plugin.json / marketplace.json                                 → both parse; 3.9.5 / 3.9.5
```
Review (@code-reviewer, security lens): SPEC PASS, QUALITY PASS — no input found that defeats the guard beyond what this doc accepts; all nine allow cases exit 2 against the old hook.

**Deviations.** The marketplace manifest has no per-plugin `version` field, so only `metadata.version` was bumped. `assert`'s body now calls a shared `record()` (the 29 pre-existing assertion lines are untouched). Task 3 was a no-op: no prose under `plugins/core` claims `.env.example` is blocked.

**Found.**
- **The fix is already live on this machine.** The repo's post-commit hook ran `scripts/sync-cache.sh` on this commit: 35 installed plugin dirs (`~/.claude`, `~/.claude-work`) now hold 3.9.5 content under their old version labels. Consumers elsewhere still need `/plugin update`.
- `scan-flavor.sh` ran on its default patterns: no `.flavor-tokens*` file exists in this worktree or in the main checkout, so "✓ clean" is the same result CI's local equivalent gives, not a scan against the real token list.
- Review MINORs, not fixed (outside the doc's exact scope): `TMPDIR=///` with a `///repo/...` path slips the `!= "/"` guard (needs a degenerate operator env); a broad `TMPDIR` (e.g. `$HOME`) or a repo cloned under `/tmp` exempts its lock files — the stated design; `.envrc.example` and `.env.production.example` are allowed by the pattern; no test for the `/private$TMPDIR` arm.

**DEFERRED:** nothing in this phase. The consumer-side effect (SC-18, advisor rule R3) is phase 8's date-gated check.

**Where reality diverged.** It did not: S-sized, four files, ~5 minutes of executor time against a 30–90 min prior.

**Blocked calls:** executor — `/bin/bash --version` refused by the worktree-isolation guard (informational, not retried). Controller — none.

**Delegation cost:** @implementation-agent 4 min 49 s, 116k tokens, 53 tool calls; @code-reviewer 1 min 24 s, 54k tokens, 8 tool calls (dollar cost not reported by the platform).

**What would have made this cheaper:** Nothing, it was already minimal.
