# Phase 1 — Bash command-shape guard

**Covers:** SC-1, SC-2, SC-3, SC-4
**Depends on:** —
**Repo:** `/Volumes/Work/swarmery`
**Estimated:** ~1 day

## Objective

Add a `PreToolUse` hook on `Bash` in the core plugin that deterministically refuses the
three malformed command shapes the retro measured, with an explanation and the correct
alternative — before the auto-mode classifier refuses them with none.

## Agent prompt (copy-paste)

> You are working in the swarmery repository at `/Volumes/Work/swarmery`. Read
> `CLAUDE.md` first — this repo is a Claude Code plugin marketplace with hard vendor-neutrality rules.
>
> **Task:** add a new `PreToolUse` hook on the `Bash` tool to the core plugin that refuses
> malformed command shapes.
>
> **Context — read these before you write anything:**
> - `plugins/core/hooks/hooks.json` — the hook registry. It currently has exactly one
>   `PreToolUse` entry (matcher `Edit|Write`). You are adding a second entry with matcher
>   `Bash`.
> - `plugins/core/hooks/protect-sensitive-files.sh` — the house style for a blocking hook:
>   read JSON from stdin, extract with `jq`, print the reason to **stderr** (only stderr
>   reaches the model), `exit 2` to block, `exit 0` to allow. Note its `WARN-MODE BURN-IN`
>   comment block near the end — that is the pattern you will copy for this guard.
> - `scripts/tests/protect-sensitive-files.test.sh` — the framework-free test harness
>   style you will mirror: feed a JSON payload on stdin, assert the exit code.
>
> **Create `plugins/core/hooks/bash-shape-guard.sh`.** It reads the hook payload on stdin
> and takes the command from `.tool_input.command`. It implements exactly three rules,
> each with its own rule id printed in the message so burn-in hits can be counted per
> rule:
>
> 1. `heredoc` — the command contains an inline heredoc operator (`<<EOF`, `<<'EOF'`,
>    `<<-EOF`, any delimiter word). Message: writing file content through a heredoc is
>    what produced 18 EOF errors in the last retro window; use the Write tool for file
>    content, or `Edit` for a change to an existing file.
> 2. `multi-mutation` — the command splits on `&&`, `;` or `||` into segments, and **two
>    or more** segments start with a mutating operation. Treat as mutating: `git commit`,
>    `git add`, `git push`, `git checkout`, `git reset`, `git merge`, `git rebase`, `rm`,
>    `mv`, `cp`, `mkdir`, `touch`, `chmod`, `chown`, `ln`, `sed -i`, `tee`, `npm install`,
>    `npm ci`, `pip install`, `go install`, `make install`, and any redirection into a file
>    (`>` / `>>`) in that segment. Message: one operation per call; name the offending
>    segments; state that this is what the auto-mode classifier refuses with "this bash
>    command contains multiple operations".
>    **Not** mutating for this rule's purpose: a leading `cd <dir>` prefix, and every
>    read-only command (`cat`, `ls`, `grep`, `rg`, `find`, `head`, `tail`, `wc`, `git log`,
>    `git status`, `git diff`, `make test`, `make build`, `go test`, `npm run`, …).
> 3. `sleep-before-read` — a segment is a bare `sleep <n>` and a later segment in the same
>    command reads a file or log (`cat`, `tail`, `head`, `less`, `grep` on a path).
>    Message: make the read a separate call; waiting inside the command burns wall-clock
>    that the retro measured at 420 minutes.
>
> **Pipes (`|`) are never a reason to block on their own.** A pipe chain is one operation
> for this guard's purposes.
>
> **Ship it in warn mode.** Every rule prints its message to stderr prefixed
> `⚠️  WARN (enforce from <today + 7 days>): [<rule-id>]` and exits **0**. Add a comment
> block at the top of the file, in the same words `protect-sensitive-files.sh` uses,
> stating the burn-in policy and the date on which the `exit 0` becomes `exit 2`. Put the
> allow/block decision behind a single shell variable (e.g. `BLOCK_EXIT=0`) so flipping the
> gate is a one-line change, and make the tests assert the *decision*, not the exit code
> path, so they keep working after the flip.
>
> **Register it** in `plugins/core/hooks/hooks.json` as a new `PreToolUse` entry with
> matcher `"Bash"`. Do not touch the existing `Edit|Write` entry.
>
> **Write `scripts/tests/bash-shape-guard.test.sh`** modelled on
> `scripts/tests/protect-sensitive-files.test.sh` (framework-free, `set -uo pipefail`,
> pass/fail counters, exits non-zero on any failure). It must cover, at minimum:
> - BLOCK-decision: `cat <<EOF > f.txt` … ; `git add -A && git commit -m x` ;
>   `mkdir -p a && touch a/b && chmod +x a/b` ; `sleep 5 && tail -n 50 /tmp/run.log`.
> - ALLOW-decision: `cd tools/swarmery && make test` ;
>   `find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error` ;
>   `git log --oneline | head -20` ; `grep -rn foo . | head` ; `npm run build` ;
>   a payload with no `.tool_input.command` at all.
>
> **Do not** change any agent markdown, any other hook, or anything under
> `tools/swarmery/`. **Do not** bump the plugin version — Phase 2 owns the single bump for
> both hooks.
>
> **Verify before you finish** (each as its own command, one operation per call — this is
> the rule you are shipping):
> - `bash -n plugins/core/hooks/bash-shape-guard.sh`
> - `shellcheck -S error plugins/core/hooks/bash-shape-guard.sh`
> - `bash scripts/tests/bash-shape-guard.test.sh`
> - `bash scripts/tests/protect-sensitive-files.test.sh`
> - `node -e "JSON.parse(require('fs').readFileSync('plugins/core/hooks/hooks.json'))"`
> - `bash scripts/scan-flavor.sh`
>
> Commit with a conventional-commit message, one sentence, no attribution trailers.

## Acceptance criteria

- [x] `plugins/core/hooks/bash-shape-guard.sh` exists, is executable, passes `bash -n` and `shellcheck -S error`.
- [x] An inline heredoc command produces a BLOCK decision with a message naming the Write tool. **(SC-1)**
- [x] A command with two or more mutating segments produces a BLOCK decision naming the offending segments and stating "one operation per call". **(SC-2)**
- [x] `cd tools/swarmery && make test`, `find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error`, and `git log --oneline | head -20` all produce an ALLOW decision. **(SC-3)**
- [x] `sleep 5 && tail -n 50 /tmp/run.log` produces a BLOCK decision stating the read must be a separate call. **(SC-4)**
- [x] A payload with no `.tool_input.command` exits 0 without error.
- [x] The hook is registered in `plugins/core/hooks/hooks.json` under a new `PreToolUse` entry with matcher `Bash`; the file still parses as JSON.
- [x] `scripts/tests/bash-shape-guard.test.sh` passes and fails loudly if any rule regresses.
- [x] The warn-mode burn-in comment names an explicit flip date and the gate is a single variable.
- [x] `bash scripts/scan-flavor.sh` reports `✓ clean`.

## Completion Report

**Status:** done. Commit `24faf05` on `feat/fleet-guardrails`.

**What shipped**

- `plugins/core/hooks/bash-shape-guard.sh` — three rules, each with its own id in
  the message so burn-in hits can be counted per rule:
  `heredoc` (any `<<DELIM`, `<<'DELIM'`, `<<-DELIM`; a `<<<` herestring is not one),
  `multi-mutation` (segments split on `&&` / `;` / `||`, two or more of them
  mutating), `sleep-before-read` (a bare `sleep N` segment followed by a read).
- Registered in `plugins/core/hooks/hooks.json` as a second `PreToolUse` entry with
  matcher `Bash`. The existing `Edit|Write` entry is untouched.
- `scripts/tests/bash-shape-guard.test.sh` — 34 assertions.

**The predicate that shipped (operator decision)**

"Mirror the classifier", confirmed before execution — the spec flagged it as an
unanswered assumption (§2, R2). Concretely:

- a **pipe is never a reason to block**: a pipe chain is one operation;
- a leading `cd <dir>` prefix is stripped before the mutation test, so
  `cd tools/swarmery && make test` is allowed;
- a redirection into a file counts as a mutation, but `>/dev/null` does not —
  it discards, it does not produce an artefact;
- two or more mutating segments are required; one is always fine.

Every command this repo's `CLAUDE.md` documents as canonical has an explicit
ALLOW test. That is the point of the leniency: a guard that breaks
`cd tools/swarmery && make test` gets switched off rather than used (R3).

**Decision-based tests, not exit-code-based**

The suite recognises a refusal by its rule tag on stderr, which is byte-identical
in warn and enforce mode. A suite pinned to the exit code would go red the day the
gate hardens and get "fixed" by loosening it. Both modes were exercised before
committing: with `BLOCK_EXIT=2` the blocked command exits 2, the canonical command
exits 0, and all 34 assertions still pass — then the flip was reverted.

**Verification**

```
bash -n plugins/core/hooks/bash-shape-guard.sh              → ok
find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error → clean
bash scripts/tests/bash-shape-guard.test.sh                 → 34 passed, 0 failed
bash scripts/tests/protect-sensitive-files.test.sh          → 14 passed, 0 failed
node -e "JSON.parse(…hooks.json)"                           → parses; matchers Edit|Write, Bash
bash scripts/scan-flavor.sh                                 → ✓ clean
```
