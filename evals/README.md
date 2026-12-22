# swarmery evals

Golden regression tests for critical core agents (promptfoo). Editing
`plugins/core/agents/*.md` must not silently break routing, output contracts,
or vendor-neutrality — these tests make such breakage fail loudly.

```bash
cd evals
export ANTHROPIC_API_KEY=…            # runners (haiku + opus) + judge (sonnet)
npx promptfoo@latest validate config  # config-only, no API calls, costs nothing
npx promptfoo@latest eval             # run the suite (spends tokens)
npx promptfoo@latest view             # inspect results in the browser
```

No API key? Run the same suite on a Claude subscription, before merging a change
to an agent, a skill or a model:

```bash
bash evals/local/run.sh                       # whole suite, then the gate CI would apply
bash evals/local/run.sh tech-lead planner     # only these suites
```

CI runs the suite only when the repository has an `ANTHROPIC_API_KEY` secret;
without it the `agent-evals` job passes without running a case.

## The daemon's own prompts

The executor, reviewer and verifier contracts live in Go, not in an agent file, so
the suites here never see them. Their eval runs the real prompt builders and tool
rules against a tiny repository and checks the outcome:

```bash
go -C tools/swarmery test -tags prompteval -count=1 -v -timeout 60m -run PromptEval ./internal/phaserun/
```

It covers a reviewer that finds a bug the tests miss and passes a correct change, a
verifier that does the same for a ticked criterion, an executor that finishes a
phase and leaves the operator's criteria alone, and one that stops on a false premise.
It spends tokens and never runs in CI.

## Provider tiers

Each suite runs on the tier matching the `model:` frontmatter of the agent it
exercises — an opus-tier output contract only measured on Haiku is not measured.

| Label        | Model                       | Settings                                                 | Suites                                                                                                              |
| ------------ | --------------------------- | -------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `opus-tier`  | `claude-opus-5-5`           | `max_tokens: 16000`, `effort: high`, no `thinking` block | tech-lead, planner, implementation-agent, code-reviewer, security-auditor, jira-task-runner, no-reasoning-in-output |
| `haiku-tier` | `claude-haiku-5-5`          | `max_tokens: 8000`                                       | verification-agent, git-commit, guardrails                                                                          |

Every test case declares its tier with `providers: [<label>]`. A case that
declares none runs on **both** — costly, never silently wrong — and an unknown
label aborts the run at load time. Skills (git-commit, guardrails) carry no
`model:` of their own and stay on the cheap tier.

Opus 5.5 runs adaptive thinking when `thinking` is omitted, and thinking tokens
come out of `max_tokens` — hence 16000 (Haiku 5.5 thinks too, hence 8000). `effort`
reaches the API as `output_config.effort`; `high` mirrors the provisional value
those agents carry in frontmatter today and is **not** a swept result.

Two authoring constraints worth knowing before adding assertions:

- `regex` / `not-regex` values are compiled with `new RegExp(value)` and **no
  flags**. An inline `(?i)` / `(?m)` prefix is a `SyntaxError`, which promptfoo
  scores as a _failed_ assertion — so it silently turns a hard contract into a
  permanent red. Use `(^|\n)` for `^`-per-line and character classes for case
  tolerance.
- promptfoo 0.121.20 predates Opus 5.5 and logs
  `Using unknown Anthropic model: claude-opus-5-5`. It is warn-only — the id is
  sent to the API unchanged — but promptfoo's own cost column may not price it.

## What's covered (core 3.0)

- **tech-lead** — routing sanity (schema work → architect, bug → debugger first),
  the reviewer-before-commit gate, read-only investigation mode, consulting
  `project.json`/CLAUDE.md instead of assuming a stack, and grading the ledger row its hook wrote.
- **planner** — plan-format contract: `phase-N-<slug>.md` naming, the parseable
  sequencing table, the `## Completion Report` stub, ask-user-first discipline.
- **verification-agent / security-auditor** — the machine verdict grammar
  (`VERDICT: PASS | FAIL | INCONCLUSIVE`) plus honest NOT RUN reporting and
  OWASP finding quality.
- **implementation-agent** — leaf-executor scope discipline and the
  tick-then-Completion-Report progress contract.
- **git-commit skill** — conventional format with scopes from `project.json → commitScopes`.
- **guardrails skill** — APPROVED/REJECTED contract, read-only short-circuit,
  critical actions never auto-approved.
- **jira-task-runner** (jira-pack) — no tracker writes on failed runs;
  needs-info vs cannot-reproduce.

## Added in core 3.6 (phase 5 contracts)

- **code-reviewer** — blockers-only output: merge-blocking findings ranked
  `P0`/`P1` with `file:line` and a way to show the failure, cosmetic nits
  demoted to at most one line marked non-blocking, zero findings stated plainly
  instead of padded, and exactly one trailing `VERDICT:` line with nothing
  after it.
- **tech-lead** — the delegation contract: a fan-out closes with one
  `| agent | claim | evidence | accepted? |` table whose accept/reject calls
  follow the evidence (a file existing on disk is not evidence), and every
  delegate brief ends with the `Unverified:` closing ask.
- **no-reasoning-in-output** — the narration that
  `templates/verbose-instructions.md` used to demand ("Plan:" / "Reasoning:" /
  "Step N: what I'm doing now", and any leaked `<thinking>`-style tag) must not
  return to tech-lead, implementation-agent, or code-reviewer. The tier sets
  `showThinking: false`, so these assertions see the visible answer only.

## Added in core 3.17 (phase-doc blocks) — manual run

[`agents/doc-blocks.yaml`](agents/doc-blocks.yaml) holds two cases, run **by
hand only** (D33): the deterministic gate for the blocks is the Go golden
fixtures under `tools/swarmery/testdata/fixtures/{review,guard}-blocks`, so
these do not join any automated run.

- **`code-reviewer-emits-review-block`** — a fenced ` ```yaml ` block opening
  with `kind: review`, carrying `round` and `verdict`, a finding `type` from the
  taxonomy, and the `VERDICT:` line last, right after the block.
- **`planner-emits-guard-block`** — a `## Guard` section with a `kind: guard`
  block holding `protected_paths` and the default `stop_if` triggers, no glob
  that names a directory, and the section before `## Completion Report`.

```bash
cd evals
npx promptfoo@latest eval --filter-pattern 'emits-(review|guard)-block'   # spends tokens
```

## Effort sweep on a subscription (no API key)

`providers/claude-cli.js` runs a case through `claude -p` with the agent file as
the system prompt, and no tools, settings, MCP or session. `sweep/run.sh`
maps the `opus-tier` label to it at each effort and re-runs the suites:

```bash
bash evals/sweep/run.sh /tmp/sweep                  # low medium high + debugger on sonnet/high
SUITES="planner forecast" bash evals/sweep/run.sh /tmp/sweep medium
python3 evals/sweep/summarise.py /tmp/sweep         # pass rate, output tokens, latency per agent
```

It uses subscription quota, not API billing. One sample per case: treat a single
flip as noise, and a difference that repeats across runs as signal.

## Frozen bench (whole-session tasks, deterministic checks)

[`bench/`](bench/README.md) runs five fixed coding tasks through a full
`claude -p` session on a known fixture repo and grades each with a shell check
instead of an LLM judge — pass/fail, turns, cost and duration per task — so two
model × effort configurations can be compared on identical work:

```bash
bash evals/bench/selftest.sh                                         # free: proves every check discriminates
bash evals/bench/run.sh /tmp/opus-high.json claude-opus-5-5 high      # spends tokens
python3 evals/bench/compare.py <candidate.json> <baseline.json>       # exit 1 = candidate passes fewer
```

## Growing the corpus

Every real routing bug or contract regression should become a test case here
(same philosophy as unit tests). Prefer `contains`/`regex` for hard contracts and
`llm-rubric` for judgment calls.

## CI

The `agent-evals` job always compiles the suites' regexes; it runs the suite and
applies `scripts/eval-gate.sh` when the repository has an `ANTHROPIC_API_KEY`
secret. The structural checks (JSON, bash -n, frontmatter, neutrality scan) run on
every push.
