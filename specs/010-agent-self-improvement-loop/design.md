# Design: Agent self-improvement loop

Task-id: `2026-07-23-agent-self-improvement-loop`
Status: approved in-session 2026-07-23 (brainstorming with user)
Repo: `/Volumes/Work/swarmery` (marketplace `plugins/core` + control plane `tools/swarmery`)

## Objective

Close the last mile of the retro loop: today the advisor only *recommends* agent
improvements (cards in the dashboard) and a human edits `plugins/core/agents/*.md`
by hand. Target state: the control plane generates a concrete, evidence-backed
diff for an agent definition via headless claude, the human approves the diff in
the dashboard, the daemon opens a PR, and the existing adoption/verify lifecycle
(migration 0019) measures whether the change actually helped.

Two prerequisite fixes ship first because the current signal is too noisy to
drive rewriting:

1. **Metric fix** — "failed-run share" counts error *events*, not outcomes.
   Live data (2026-07-23, `/api/retro/agents`): implementation-agent shows 91.7%
   failed-run share while `success_rate: 1.0` and `re_dispatch_rate: 0`. Top
   error groups are harness mechanics agents recover from: write-before-read
   (180×), connection errors (148×), exit code 1 (115×, includes normal failing
   tests), auto-mode permission denials (72×, an intentional guardrail).
2. **Assessment ledger** — tech-lead currently records only
   `agent | phase | verdict | artifact` per delegation
   (`plugins/core/agents/tech-lead.md:219`). No qualitative record of *how* a
   subagent worked exists anywhere, so neither the retrospective nor a rewriter
   has first-person evidence.

## Architecture decisions (approved with user)

- **Locus**: control plane + headless claude (`claude -p`), NOT tech-lead
  Phase 9.5 and NOT a manual slash command. Rationale: sees cross-task history
  (n>1), runs outside sessions, and the adoption/verify machinery already lives
  in the daemon. Tech-lead editing agent files mid-task would fight the
  marketplace rules (semver, neutrality, cache-vs-source).
- **Signal**: hybrid. Deterministic advisor decides WHEN and FOR WHOM
  (thresholds, dedup — `internal/advisor/rules.go`); headless claude decides
  WHAT to change, reading a curated evidence bundle rather than raw transcripts.
- **First-person evidence** (user requirement): tech-lead writes a structured
  per-subagent assessment into the delegation ledger; the retrospective must
  consume it; ingestion carries it into SQLite where the rewriter reads it.
- **Human gate**: the daemon never merges. Diff → dashboard approval → PR via
  `gh`. Rollback is a human decision prompted by a failed verify.

## Components

### 1. Assessment ledger (plugins/core + wsingest)

**tech-lead contract** (`plugins/core/agents/tech-lead.md:219`): the ledger row
grows from 4 to 7 cells:

```
agent | phase | verdict | loops | quality | mistakes | artifact
```

- `loops` — integer, re-dispatch rounds for this delegation (0 = first try).
- `quality` — 1–5 orchestrator score of the subagent's work.
- `mistakes` — short free text naming concrete mistakes ("ignored AC#3",
  "3× write-before-read", "heredoc broke bash"), `-` if none.

**retrospective-agent** (`plugins/core/agents/retrospective-agent.md`): reading
`logs/agents.md` assessments becomes a mandatory input; the Improvement
Recommendations section must cite per-agent quality/mistakes rows as evidence.
The agent still writes only the retro artifact — no agent-file edits (unchanged
constraint, line 18).

**Ingestion** (`tools/swarmery/internal/wsingest/artifacts.go`): `parseLedger`
(line 386) accepts both the legacy 4-cell and the new 7-cell format (cells
counted, positional). Migration **0020** adds nullable columns to
`task_delegations` (schema at `internal/store/migrations/0018_retro.sql:56`):
`loops INTEGER`, `quality INTEGER`, `mistakes TEXT`.

**Semver**: core plugin `2.1.0 → 2.2.0` (tech-lead + retrospective-agent prompt
changes).

### 2. Error classification (advisor + scorecards)

Deterministic pattern table in Go — new file `internal/advisor/classify.go` —
mapping normalized error-group keys to a class:

| class | examples (live top-10 groups) |
|---|---|
| `infra_noise` | `connection error.`, 529 overloaded |
| `harness_recoverable` | write-before-read, modified-since-read, file-does-not-exist, worktree isolation, auto-mode permission denial |
| `behavior_fixable` | heredoc EOF quoting, replace_all misuse, InputValidationError, subagents-should-return-text |
| `outcome_failure` | FAIL verdicts, re-dispatch ledger rows (from task_delegations/task_loops, not error events) |

Unmatched groups default to `behavior_fixable` (conservative: visible, but never
counted as infra noise silently).

- **R2** (`rules.go:436`) recomputes failed-run share counting only
  `behavior_fixable` events; fleet median baseline recomputed the same way.
  `outcome_failure` signal stays with R4 (re-dispatch share, `rules.go:623`).
- **Scorecards** (`/api/retro/agents`, `internal/api/retro.go:389`): response
  gains `errors_by_class` breakdown; the dashboard AgentScorecard shows the
  split instead of one scary number.
- Existing R2 baselines are metric-versioned (0019 `baseline` JSON) — bump the
  metric version so old baselines auto-rebaseline instead of comparing across
  definitions.

### 3. Rewriter (new daemon package `internal/improve`)

**Trigger**: `POST /api/retro/recommendations/{id}/improve` for accepted R2/R4
cards targeting an agent, plus an "Improve agent" button on the scorecard
(creates an ad-hoc trigger with the same pipeline). One open proposal per agent
max (dedup on `agent, status IN (proposed, approved)`).

**Evidence bundle** (assembled by the daemon, written to a temp dir):
- current agent source `.md` (resolved from the sysscan registry path);
- scorecard numbers + `errors_by_class` for the trailing 14 days;
- classified recurring error groups attributable to this agent;
- `task_delegations` rows for this agent with `quality <= 3` or non-empty
  `mistakes` (component 1's output);
- matching `retro_improvements` rows;
- 2–3 transcript excerpts around the agent's worst error events (bounded, not
  full transcripts).

**Generation**: spawn `claude -p` (same pattern as the graphify label flow, and
`procwatch` already manages child processes) with a fixed prompt: "produce a
minimal unified diff against this agent file addressing these observed
problems; keep frontmatter valid; do not add brand/domain tokens; explain each
hunk". Output contract: unified diff + rationale, parsed and stored.

**Storage**: migration **0021** — table `agent_change_proposals`:
`id, recommendation_id (nullable FK), agent, agent_path, base_sha256, diff,
rationale, status (proposed|approved|applied|rejected|failed), pr_url,
created_at, decided_at`. `base_sha256` guards against applying a diff over a
file that changed since generation.

### 4. Human gate, apply, verify (api + web + existing advisor lifecycle)

- **Dashboard**: proposals list + detail on the Retro page — rendered diff
  (`internal/textdiff` already exists), rationale, evidence links. Actions:
  approve / reject.
- **Apply on approve**: daemon verifies `base_sha256`, applies the diff in the
  repo checkout on branch `agent-improve/<agent>-<date>`, runs guardrails,
  commits (`feat(core): improve <agent> — advisor R2/R4 evidence`), pushes,
  opens PR via `gh pr create`. Guardrails (hard, in order):
  1. `scripts/scan-flavor.sh` on the changed file — must stay "✓ clean";
  2. frontmatter check mirroring CI (name/description within first 15 lines);
  3. diff size cap (≤120 changed lines) — larger means the model tried a
     rewrite, not an improvement → status `failed`;
  4. reminder line in the PR body to bump `plugins/core/.claude-plugin/plugin.json`
     semver (the PR includes the bump itself when only core agents changed).
- **Never auto-merge.** Merge is the human's move in GitHub.
- **After merge**: nothing new needed — sysscan registry detects the new agent
  version, the linked recommendation flips to `adopted`
  (`internal/advisor/advisor.go:330`), and after 7 days verify requires ≥20%
  improvement on the *reclassified* metric. A failed verify surfaces the
  existing "rollback candidate" note with the PR link (proposal row keeps
  `pr_url`).

## Flow

```
task ends → tech-lead assessment ledger → retro cites it
  → wsingest (0020) → advisor R2/R4 on classified metric → user accepts card
  → rewriter: evidence bundle → claude -p → diff proposal (0021)
  → user approves in dashboard → guardrails → branch + PR (gh)
  → human merges → registry detects version → adopted
  → +7 days → verified (≥20% on clean metric) | rollback candidate
```

## Error handling

- `claude -p` failure/timeout (cap 10 min) or unparseable output → proposal
  `failed` with stderr captured; retriable from the dashboard.
- Guardrail failure → `failed` with the specific gate named; never a partial PR.
- `base_sha256` mismatch at approve time → `failed` ("agent changed since
  proposal"); regenerate.
- Ledger parser: malformed 7-cell rows fall back to 4-cell parsing (best
  effort, warn) — a bad tech-lead row must not break task ingestion.
- `gh` absent/unauthenticated → proposal stays `approved` with an actionable
  error; apply is idempotent and re-runnable.

## Testing

- Go: table tests for `classify.go` (every live top-10 group pinned to its
  class); `parseLedger` 4-cell/7-cell/malformed fixtures; proposal lifecycle +
  sha256 guard; guardrail runner with a fake repo (coverage floor 70% applies).
- Prompt changes: promptfoo eval cases in `evals/` for tech-lead (ledger row
  format contract — regex assert on 7 cells) per the repo convention.
- E2E smoke (manual, like the toolproc one): seed a fake accepted R2 →
  generate → approve → assert branch+PR created against a scratch remote.

## Out of scope (YAGNI)

- Auto-merge or auto-rollback PRs.
- Rewriting skills/commands/hooks — agents only, this iteration.
- LLM-driven discovery of problems without an advisor trigger (full transcript
  audit) — rejected during brainstorming as expensive and noise-prone.
- Multi-repo consumer rollout mechanics — PR lands in the marketplace repo;
  consumers adopt via `/plugin update` as usual.

## Definition of done

1. Scorecards show `errors_by_class`; implementation-agent's headline metric no
   longer counts connection errors or write-before-read as failures.
2. A task run with the new tech-lead produces 7-cell ledger rows, ingested into
   `task_delegations.quality/mistakes/loops`; the retro artifact cites them.
3. Accepting an R2/R4 card exposes "Generate improvement"; the pipeline
   produces a diff proposal with rationale visible in the dashboard.
4. Approving a proposal yields a green-guardrail PR on GitHub; merging it flips
   the recommendation to `adopted` without manual steps.
5. All Go tests green, coverage floor holds, promptfoo ledger-contract case
   passes; core plugin semver bumped.
