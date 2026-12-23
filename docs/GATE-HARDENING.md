# Gate hardening — the warn→block decision record

A guard that starts blocking on a **date** is a guard that gets switched off. This document is the
gate for every warn-mode hook rule in `plugins/core/hooks/`: a rule moves from `warn` to `block` when
its row here is filled from counted hits and a false-positive review — never because a date arrived.

The rule is deliberately conservative, and it comes from the guards' own experience: *a rule that is
too quiet costs one retro line, a rule that is too loud costs the whole guard.*

## How to fill a row

1. Read the counts:

   ```bash
   scripts/guard-hits.sh --from 2026-11-01        # per-rule hits + distinct sessions
   scripts/guard-hits.sh --rule glob-broad-path --raw   # the actual commands, to review
   ```

   The reader resolves the same log path the hook writes to (`search-scope-guard.jsonl` in the
   project's workspace metrics dir; override with `SEARCH_SCOPE_GUARD_LOG`, or `--log` for another hook's log).

2. Review **every** hit for that rule, or a documented sample if the count is large, and decide for
   each whether the command it refused was genuinely malformed. Record how many were not.
3. Fill the row: hits, sessions, false positives, decision, date reviewed.
4. Only then raise that rule's exit code in the hook. Enforcement is **per rule** — one noisy rule
   must not hold back the clean ones, and must not be dragged into blocking by them.

A rule with an unreviewed false positive stays in `warn`, independently of every other rule.

## `prod-deploy-guard.sh`

Log: `prod-deploy-guard.jsonl` · Reader: `scripts/guard-hits.sh --log <path>` · First read of the
`ask` row: **2026-11-06**. `deny-fallback` has no review deadline: it cannot fire until a mode is
measured where `ask` fails to block (see below), so a date would only start a clock on an empty log.

The override for the log path is
`PROD_DEPLOY_GUARD_LOG`; otherwise the log goes to the project's workspace metrics dir. The record
shape is the reader's own plus a `pattern` field, so the reader only needs the path:

```bash
scripts/guard-hits.sh --log "$AGENT_WORKSPACE_ROOT/$AGENT_PROJECT/workspace/metrics/prod-deploy-guard.jsonl"
scripts/guard-hits.sh --log <path> --rule ask --raw    # each matched command and the pattern that caught it
```

The `decision` column records the rule's mode (`block`
for `ask`, `warn` for `deny-fallback`), not the JSON the hook printed: an `ask` hit shows under
`BLOCK` because the rule is enforced, and the hook still printed `ask`.

| Rule | Hits | Sessions | False positives reviewed | Decision | Reviewed on |
|---|---|---|---|---|---|
| `ask` | new rule, enforced from release (core 3.11.0) | — | — | **enforced** — a false positive costs one local prompt | — |
| `deny-fallback` | new rule, burn-in starts with core 3.11.0 (2026-10-06) | — | — | stay in warn | — |

**Why `ask` is enforced from day one.** It is the only rule in this document that ships at `block`,
and that is deliberate. The cost of a false positive is one confirmation dialog in a terminal where
a person is already sitting. The cost of a false negative is a production deploy with nobody asked.
In a headless `-p` run, `ask` resolves to a denial because nobody can answer; that was measured
(`scripts/tests/fixtures/prod-deploy-ask/matrix.json`, claude 2.1.291) and is the intended outcome:
a headless run does not ship to production. The row is still filled from counted hits. A false
positive here does not argue for `warn`. It argues for narrowing the pattern list, and the list has
two copies: `plugins/core/hooks/lib/prod-deploy-patterns.txt` and the daemon's
`DefaultProdDeployPatterns`. Edit both together; the Go parity test fails when they differ.

**Why `deny-fallback` stays in `warn`, and what flips it.** The rule exists for a permission mode in
which `ask` does not stop the call. Phase 1 of the plan measured no such mode, so
`decision_for_mode()` never resolves to `deny` and the rule has never fired. An empty log for this
rule means nothing has been tested yet; it is not evidence that the rule is safe to flip. It moves to
`block` only when all of the following hold:

1. A mode is **measured** where `ask` fails to block. That can be an interactive `i-*` leg of
   `prod-deploy-ask-probe.sh` recorded as `ignored`, or a re-run on a newer CLI. The matrix is
   updated, and `decision_for_mode()` gains the row that resolves to `deny`.
2. The rule then burns in at `warn`. Each hit is logged and the hook still prints `ask`.
3. This row is filled from `--rule deny-fallback --raw`. Every hit is reviewed: was the command a
   real production deploy, in a session that could not have shown the prompt? Zero false positives
   are recorded.

A false `deny` breaks a headless plan run outright, with no prompt to fall back on. That is why this
rule waits for a filled row, while `ask` did not.

## `search-scope-guard.sh`

Log: `search-scope-guard.jsonl` · Reader: `scripts/guard-hits.sh` · Review deadline:
**2026-12-01** (`ENFORCE_FROM` in the hook is that deadline, not a trigger).

This is the log the reader opens by default. Its records carry `tool`/`pattern`/`path`/`glob` fields
instead of `cmd`.

This hook fires on every `Grep`/`Glob` tool call, independent of whether the `code-search` skill
(`disable-model-invocation: true`, read only by `researcher`/`implementation-agent`) was ever
loaded — it is what gives that skill's Mode 4a/4b/4c guidance reach beyond the two agents that
explicitly read it.

Warn-mode guidance here also travels to the model via `hookSpecificOutput.additionalContext` on
stdout, not just the log file, so the burn-in review below can henceforth also check whether the
model acted on the guidance (narrowed its next call), not only whether the same broad call
recurred.

| Rule | Hits | Sessions | False positives reviewed | Decision | Reviewed on |
|---|---|---|---|---|---|
| `glob-broad-path` | new rule, burn-in starts 2026-11-01 | — | — | stay in warn | — |
| `glob-dependency-tree` | new rule, burn-in starts 2026-11-01 | — | — | stay in warn | — |
| `grep-unscoped-root` | new rule, burn-in starts 2026-11-01 | — | — | stay in warn | — |

**What the false-positive review has to answer here.** `glob-dependency-tree` is the rule most
likely to be wrong in the other direction: it never suggests narrowing `path`, only the `Bash`
fallback, specifically because excluding `node_modules`/`vendor`/`.pnpm`/`dist`/`build`/`.git` would
exclude the thing being searched for when that tree is the deliberate target. If a sampled hit shows
the tree was walked *incidentally* rather than as the target, that is a true Mode 4c case this rule
is misclassifying as 4b — the fix is tightening `is_dep_tree_path`'s callers, not just relabeling the
row.

## Rules retired from this table

A `warn` that prints only to stderr reaches nobody: "Claude never sees stderr from a hook that exits
0" ([hooks reference](https://code.claude.com/docs/en/hooks#exit-code-0)). Two hooks worked that way
and were removed in core 4.3.0, after a count over 60 days of transcripts (read 2026-12-22):

| Hook | Warnings | Sessions | Calls stopped | Why it went |
|---|---|---|---|---|
| `bash-shape-guard.sh` | 52,694 | 1,413 | 0 | No model read a warning, every Bash call paid for the hook, and `heredoc`, its busiest rule, flagged a shape models now write reliably |
| `agent-routing-guard.sh` | 2 | 2 | 0 | It almost never matched; `tech-lead.md` and the subagent model setting cover the cost it was built for |

A new `warn` rule must hand its text to the model as `additionalContext`, as
`search-scope-guard.sh` does. When a rule reaches `block`, leave its row in place with the evidence
that justified the flip: the row is the record of *why*.
