# Phase 2 — Read-before-write guard + core plugin release

**Covers:** SC-5, SC-6, SC-10, SC-11
**Depends on:** Phase 1 (this phase owns the single semver bump that ships both hooks)
**Repo:** `/Volumes/Work/swarmery`
**Estimated:** ~1 day

## Objective

Turn "read the file before you edit it" from a prompt instruction into a recovery
mechanism: when an agent edits a file it has not read in this session, hand it the file's
contents on stderr and let the retry through — instead of the bare error that produced
23 + 5 cases and the top error group for `tech-lead`. Then ship both hooks to the fleet
with one version bump.

## Agent prompt (copy-paste)

> You are working in the swarmery repository at `/Volumes/Work/swarmery`. Read `CLAUDE.md`
> first. Phase 1 of this plan has already added `plugins/core/hooks/bash-shape-guard.sh`
> and registered it — read it, and read `plugins/core/hooks/protect-sensitive-files.sh`,
> before you write anything: you are following their house style exactly.
>
> **Task A — the guard.** Create `plugins/core/hooks/read-before-write.sh`, a `PreToolUse`
> hook for `Edit|Write`.
>
> Behaviour:
> - Extract the target path from `.tool_input.file_path` (fall back to `.tool_input.path`).
>   No path ⇒ `exit 0`.
> - Extract the session id from the hook payload (`.session_id`). Maintain a per-session
>   marker directory under `${TMPDIR:-/tmp}/swarmery-rbw/<session-id>/`, one marker file
>   per target path (hash the absolute path to make a safe filename).
> - If a marker for this path already exists ⇒ `exit 0` (the agent has been shown this
>   file; do not block twice).
> - If the target file does not exist on disk ⇒ `exit 0`. Creating a new file has nothing
>   to read; blocking there would be pure friction.
> - Otherwise: write the marker, print to **stderr** a short explanation plus the file's
>   current contents (capped — see below), and `exit 2`.
>
> The stderr payload is the whole point of this hook: the model's next attempt must
> succeed because it now has the file. Cap the echoed content at 400 lines and ~40 KB,
> whichever comes first, and when truncated say so explicitly and tell the agent to Read
> the remainder with an offset. Never echo the contents of a path that looks sensitive
> (`.env*`, `*.tfstate`, `*.populated.*`) — for those, print the reason and the path only.
>
> **Task B — ordering.** Register the hook in `plugins/core/hooks/hooks.json` in the
> **existing** `Edit|Write` `PreToolUse` entry, **after**
> `protect-sensitive-files.sh` in the array. Hooks in a matcher run in array order and the
> first non-zero exit wins; this ordering is what makes a protected path get refused as
> *protected* rather than answered with its own contents — which for `.env` would disclose
> exactly what the protection exists to prevent. Add a one-line comment-equivalent note in
> the phase's commit message about why the order matters (JSON has no comments — do not
> invent a `_comment` key).
>
> **Task C — tests.** Write `scripts/tests/read-before-write.test.sh` in the same
> framework-free style as `scripts/tests/protect-sensitive-files.test.sh`. Because this
> hook is stateful, the test must create real temp files and a real fake session id, and
> must clean up after itself. Cover:
> - First `Edit` against an existing, unread file ⇒ exit 2, **and** stderr contains a line
>   of the file's actual content.
> - Immediately repeating the same payload ⇒ exit 0.
> - `Write` to a path that does not exist ⇒ exit 0.
> - A different session id against the same path ⇒ exit 2 again (state is per session).
> - A file longer than the cap ⇒ exit 2 and stderr contains the truncation notice.
> - `.env` ⇒ exit 2 with **no** file content echoed.
> - Ordering assertion: feed `/repo/.env` through `protect-sensitive-files.sh` and assert
>   it still exits 2 with the protection message, proving the new hook did not replace it.
>
> **Task D — release.** Bump `version` in `plugins/core/.claude-plugin/plugin.json` (minor
> bump — two new hooks are additive behaviour; current version is `2.15.0`) and set
> `metadata.version` in `.claude-plugin/marketplace.json` to the same value, per the repo's
> convention that the marketplace metadata version tracks core.
>
> **Verify before you finish** (one operation per call):
> - `bash -n plugins/core/hooks/read-before-write.sh`
> - `shellcheck -S error plugins/core/hooks/read-before-write.sh`
> - `bash scripts/tests/read-before-write.test.sh`
> - `bash scripts/tests/bash-shape-guard.test.sh`
> - `bash scripts/tests/protect-sensitive-files.test.sh`
> - `node -e "JSON.parse(require('fs').readFileSync('plugins/core/hooks/hooks.json'))"`
> - `node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))"`
> - `bash scripts/scan-flavor.sh`
>
> Commit with a conventional-commit message, one sentence, no attribution trailers.

## Acceptance criteria

- [x] `plugins/core/hooks/read-before-write.sh` exists, is executable, passes `bash -n` and `shellcheck -S error`.
- [x] First `Edit`/`Write` against an existing unread file exits 2 and prints the file's contents to stderr; the immediate retry with the same payload exits 0. **(SC-5)**
- [x] `Write` to a non-existent path exits 0 — creating a new file is never blocked.
- [x] State is per session: the same path under a different `session_id` blocks again.
- [x] Content echo is capped at 400 lines / ~40 KB with an explicit truncation notice; sensitive paths (`.env*`, `*.tfstate`, `*.populated.*`) print the reason without content. **(SC-5)**
- [x] The hook is registered **after** `protect-sensitive-files.sh` in the `Edit|Write` `PreToolUse` array, and a test proves a protected path is still refused with the protection reason. **(SC-6)**
- [x] `plugins/core/.claude-plugin/plugin.json` version bumped from `2.15.0`; `.claude-plugin/marketplace.json` `metadata.version` matches; both files parse as JSON. **(SC-10)**
- [x] All of `scripts/tests/*.test.sh` pass; `shellcheck -S error` clean over `plugins scripts`; `bash scripts/scan-flavor.sh` reports `✓ clean`. **(SC-11)**

## Completion Report

**Status:** done. Commit `190f4ce` on `feat/fleet-guardrails`.

**What shipped**

- `plugins/core/hooks/read-before-write.sh` — blocks the first `Edit`/`Write`
  against an existing unread file, prints its contents to stderr, lets the
  immediate retry through. Per-session marker dir under
  `${TMPDIR}/swarmery-rbw/<session>/`, one sha256-keyed marker per path.
  Echo capped at 400 lines / 40 KB with an explicit truncation notice naming
  the Read-with-offset remedy.
- Registered **after** `protect-sensitive-files.sh` in the existing `Edit|Write`
  entry. The order is asserted in the test against `hooks.json` itself, not just
  described in prose.
- `scripts/tests/read-before-write.test.sh` — 31 assertions, stateful, running
  against a scratch `TMPDIR` that is torn down on exit.
- `plugins/core` `2.16.0` → `2.17.0`, `marketplace.json metadata.version` synced.

**Scope change agreed with the operator before execution**

SC-5 as written echoed file contents with only hook ordering to protect
credential material — and `protect-sensitive-files.sh` did not know about
`*.pem`, `*.key`, `id_rsa*`, `.npmrc`, `.netrc`, `credentials`, `kubeconfig`,
`*.tfvars` or `settings.local.json`. A first `Write` to any of those would have
printed them into the model's context.

The operator chose "extend the protected set, then echo". So:

- those patterns are now blocked by `protect-sensitive-files.sh` (12 new BLOCK
  assertions, plus 3 ALLOW assertions proving the match is basename-anchored —
  `keyboard.ts` is not a `.key`, `settings.json` is not `settings.local.json`);
- `read-before-write.sh` suppresses the echo for the same set **independently**,
  plus anything under `.ssh/`, `.aws/`, `.gnupg/`. The two locks are deliberate:
  a registration-order mistake alone cannot turn the recovery path into a
  disclosure path.

**The leak assertions were watched failing**

`is_sensitive` was temporarily forced to return false; the suite went to
`24 passed, 7 failed` naming each leaked path, then the change was reverted and
it returned to `31 passed, 0 failed`. A guard that has never failed is not known
to work.

**Fail-open, deliberately**

No `session_id`, no available hasher, an unwritable marker directory — each
exits 0. A hook that cannot tell a first attempt from a retry must not be the
reason work stops; the failure mode of blocking there is an unrecoverable edit.

**Deviation from the plan**

The plan said to bump from `2.15.0`; core was already at `2.16.0` because PR #259
(the retro-improve loop) merged first. Bumped `2.16.0` → `2.17.0`.

**Verification**

```
bash -n / shellcheck -S error over plugins scripts   → clean
bash scripts/tests/read-before-write.test.sh          → 31 passed, 0 failed
bash scripts/tests/protect-sensitive-files.test.sh    → 29 passed, 0 failed
bash scripts/tests/bash-shape-guard.test.sh           → 34 passed, 0 failed
every other scripts/tests/*.test.sh                   → passed
hooks.json / marketplace.json / plugin.json           → parse; versions in sync
bash scripts/scan-flavor.sh                           → ✓ clean
```
