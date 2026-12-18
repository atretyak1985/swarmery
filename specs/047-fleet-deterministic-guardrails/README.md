# Fleet-wide deterministic guardrails — retro window 2026-08-11 → 2026-08-24

**Started:** 2026-08-24 · **Status:** archived

**Task id:** `2026-08-24-fleet-deterministic-guardrails`
**Repo:** `/Volumes/Work/swarmery` (branch `main`)
**Spec:** [`spec.md`](./spec.md)
**Size:** M (≈3-4 days, 3 phases)

## Objective

Convert three retrospective recommendations from prompt prose into **executable gates
with binary tests**: the shape of a Bash command, the read-before-write precondition,
and the one-root worktree contract. Each gate must fail a test when it regresses, and
none of them may fire on the commands this repo already documents as canonical.

Explicitly *not* in this plan: retro items 4-8 (search budget, session-length policy,
agent quarantine, reviewer brief, architecture-map routine). They are deferred to a
follow-up plan so this one establishes a clean baseline for the next retro window.

## Architecture decisions

### D1 — Two hooks in the core plugin, not in the daemon

`plugins/core/hooks/hooks.json` currently registers exactly one `PreToolUse` entry,
matcher `Edit|Write` → `protect-sensitive-files.sh`. Both new guards go here, because
the core plugin is what every consumer enables (`.claude/settings.json` →
`"core@swarmery": true`) and therefore the only fleet-wide surface. Consequence: they
ship through a semver bump and `/plugin update`, not through a daemon release.

### D2 — Block protocol is `exit 2` + stderr, reusing the house pattern

`plugins/core/hooks/protect-sensitive-files.sh:46-48` documents it: *"Block messages go
to STDERR because only STDERR reaches the model."* This is also the mechanism that makes
SC-5 possible — the read-before-write guard exits 2 and prints **the file's contents** to
stderr, so the model receives the file it failed to read and its retry succeeds. There is
no need for a new hook protocol.

### D3 — Bash guard mirrors the classifier, and burns in as a warning first

See spec §"Scope decisions" item 2 and 3. The predicate blocks compound calls with ≥2
mutating segments, inline heredocs, and `sleep`-before-read; it allows read-only pipe
chains and `cd <dir> && <one command>`. Ships in warn mode (`exit 0` + stderr note) with
a dated flip-to-`exit 2` comment, exactly as
`protect-sensitive-files.sh` does for the generated-wiki rule.

### D4 — Hook ordering inside the `Edit|Write` matcher is explicit

Claude Code runs the hooks of a matcher in array order and the first `exit 2` wins.
`read-before-write.sh` must therefore be registered **after**
`protect-sensitive-files.sh`, so a protected path is refused as protected (SC-6) rather
than being answered with its own contents — which for `.env` would be an outright
disclosure of the file the protection exists to hide.

### D5 — The worktree contract is one class across three sites, not one string

The instruction "the document is outside the repo; use the absolute path" exists in
**two** prompt builders — `tools/swarmery/internal/dispatch/prompt.go:25` and
`tools/swarmery/internal/phaserun/prompt.go:33` — and the same absolute path is exposed
to playbook bodies as the `{task_doc}` template variable
(`tools/swarmery/internal/playbooks/render.go:15-33`). Fixing only the dispatch site
would leave the plan-run path broken in exactly the same way. Phase 3 changes all three
and adds a scanner test over the package so a fourth site cannot reintroduce it.

### D6 — Materializing the doc reuses the `syncUntrackedConfig` precedent

`tools/swarmery/internal/worktree/configsync.go` already lends files from the source
checkout into a fresh worktree at the tail of `Acquire`, precisely because
`git worktree add` only materializes committed files. The plan document is lent the same
way — copied to a fixed in-tree location — and, unlike a config file, must be **copied
back** when the run finishes, because the dashboard reads the workspace copy. Without the
copy-back the Plans page would show "no summary of the work written" over work that
shipped; that is the single largest risk in this plan (R1).

## Phase sequencing

| # | Phase | Doc | Depends on |
| --- | --- | --- | --- |
| 1 | Bash command-shape guard | [`phase-1-bash-shape-guard.md`](./phase-1-bash-shape-guard.md) | — |
| 2 | Read-before-write guard + core release | [`phase-2-read-before-write.md`](./phase-2-read-before-write.md) | 1 |
| 3 | One-root worktree contract in the daemon | [`phase-3-worktree-contract.md`](./phase-3-worktree-contract.md) | — |

**Critical path:** 1 → 2. Phase 2 owns the single semver bump that ships *both* hooks, so
it must run after Phase 1 rather than in parallel with it. **Phase 3 is independent** —
it touches only `tools/swarmery/**` and can run concurrently with 1 and 2 in its own
worktree with zero file overlap.

## Risks

| # | Risk | Mitigation |
| --- | --- | --- |
| R1 | The in-worktree plan doc is edited but never synced back → dashboard shows "no summary of the work written" over shipped work, which is the exact failure `E:rec:94` already recorded 3 times. | Copy-back is an acceptance criterion of Phase 3 (SC-8) with its own test, and it runs on the blocked/failed path too, not only on success. |
| R2 | The Bash guard's predicate is an assumption, not an answered question (spec §2). If the operator wanted strict one-operation-per-call, Phase 1 ships the wrong gate. | The predicate lives in one place in the guard; the phase prompt says so explicitly and lists what changes for the strict variant. Warn-mode burn-in means a wrong predicate costs log noise, not blocked work. |
| R3 | A false positive on a consumer's idiom that this repo does not use — the guard ships to every consumer, but its test corpus is this repo's commands. | Warn mode first (D3); the warn line names the rule id so a burn-in review can count hits per rule before the flip. |
| R4 | The read-before-write guard needs per-session state ("was this file read?"). Getting session identity wrong makes it either always-fire or never-fire. | Key the state on the hook payload's session id under a per-session temp dir, and cover both directions in the test: first attempt blocks, immediate retry passes. |
| R5 | Printing file contents to stderr on a large file floods the model's context. | Cap the echoed content (head -N lines + explicit truncation note); the cap is an assertion in the test. |
| R6 | Phase 3 changes the prompt text that `internal/dispatch` and `internal/phaserun` tests already pin, so unrelated tests fail. | Expected and desirable — the phase prompt instructs updating those pinned expectations as part of the change, and the new scanner test (SC-9) is what prevents silent regression afterwards. |

## Definition of Done

- All eleven SC items in [`spec.md`](./spec.md) are ticked.
- `bash -n` and `shellcheck -S error` clean over `plugins scripts`; every
  `scripts/tests/*.test.sh` passes; `bash scripts/scan-flavor.sh` reports `✓ clean`.
- `cd tools/swarmery && make test` passes, and the gated Go coverage floor (70%) holds.
- `plugins/core/.claude-plugin/plugin.json` version bumped; `.claude-plugin/marketplace.json`
  `metadata.version` matches.
- Every phase doc's `## Completion Report` section is filled in.
- Work is committed, pushed, a PR is opened and merged into `main` — nothing left on a
  local branch.
- A baseline note is recorded for the next retro window: which error groups this plan is
  expected to move (`rec:18`, `rec:9`, `rec:96`, `rec:80`, `rec:16`, `rec:15`, `rec:52`)
  so the effect is measurable rather than asserted.

## Baseline for the next retro window (Definition of Done)

Recorded 2026-08-24, at the close of this plan, so the next window measures the
effect rather than asserting it. Window that produced these numbers:
**2026-08-11 → 2026-08-24**.

| Evidence | Baseline | Which gate should move it | Enforcing from |
| --- | --- | --- | --- |
| `rec:18` — auto-mode classifier refusals | 91 | `bash-shape-guard` / multi-mutation | warn now, **2026-08-31** |
| error group "this bash command contains multiple operations" | 39 blocks | `bash-shape-guard` / multi-mutation | warn now, **2026-08-31** |
| `rec:9` — unterminated-heredoc EOF errors | 18 | `bash-shape-guard` / heredoc | warn now, **2026-08-31** |
| error group "permission … denied by the auto mode classifier" | 420 min waiting | all three Bash rules | warn now, **2026-08-31** |
| `rec:96` — worktree isolation errors | 56 | lent plan doc + one-root contract | immediate |
| `rec:80` — plan-read refusals | 4 | lent plan doc | immediate |
| `rec:94` — HANDOFF writes the dashboard never reads | 3 | `ReturnPlanDoc` copy-back | immediate |
| `agent:implementation-agent` error rate | 81% | one-root contract (dominated by the isolation class) | immediate |
| `rec:16` + `rec:15` — edit-before-read | 23 + 5 | `read-before-write` | immediate |
| `rec:52` — top error group for `tech-lead` | read-before-write class | `read-before-write` | immediate |

Two things to read carefully at the next retro, because a naive reading will
mislead:

1. **The Bash rules ship in WARN mode.** Until the flip on 2026-08-31 they
   change nothing an agent experiences, so the four Bash-related rows above
   should be expected to move roughly not at all in the next window. What the
   window CAN answer is the burn-in question: count the `⚠️  WARN … [rule-id]`
   lines per rule and check that no canonical command produced one. That is the
   evidence for or against flipping.
2. **The worktree and read-before-write changes are immediate**, so their rows
   are the ones with something to say. `rec:94` is the sharpest single signal:
   it should reach zero, because the report now travels back by construction
   rather than by the agent remembering to put it somewhere.

Deferred to the follow-up plan, deliberately, and NOT expected to move: search
budget (`rec:28`), session-length policy (`rec:93`, `rec:31`, `rec:90`,
`rec:97`, `rec:82`), agent quarantine, reviewer acceptance criteria
(`rec:25`), architecture-map refresh (`rec:61`, `rec:86`).

### Correction to this baseline, 2026-08-24 (same day)

The deferred item 4 ("search budget") rested on `rec:28` — *"main hit search-loop
557 times in-window"* — and that number turned out not to measure searching.

`detectSearchLoop` accepted **any** tool name, so four consecutive calls to the
same tool with no `file_change` between them counted as a loop. On the live
corpus **83% of the 557 findings were runs of `Bash`** and 3% were runs of
`Edit`. Building is not searching, and a run of `Edit` calls is the agent
producing work.

Worse, it was about to become self-inflicted: Phase 1's Bash guard asks for one
operation per call, which raises consecutive `Bash` calls **by design**. Left
alone, the gate this plan shipped would have inflated the number the next retro
reads as "the searching got worse".

Fixed separately (branch `fix/search-loop-detector`): the run is restricted to
`Grep` / `Glob` / `Read` / `NotebookRead` / `WebSearch` / `WebFetch`, and a call
to a work-producing tool counts as progress. Measured on a copy of the live
corpus: **557 → 255**, survivors 97% `Read` + 3% `WebFetch`.

**Consequences for the next retro window:**

- The `rec:28` baseline of 552–557 is **void**. The comparable number under the
  corrected detector is **255**. Comparing the next window against 557 would
  show a spectacular improvement that is entirely a definition change.
- Item 4 (search budget) should be **re-derived from the corrected metric**
  before any policy is written for it. On the corrected reading the signal is
  "repeated `Read` with nothing to show for it", which is a different problem
  from the one the analysis described.

**Also checked and deliberately NOT acted on:** item 6 (quarantine broken agent
definitions) rested on agents with **1–2 runs** at a 100% error rate. The
advisor's own R2 rule requires ≥10 runs before it will speak, precisely because
a 100% rate over one run is noise — and no quarantine candidate appears among
the open agent-kind recommendations. Acting on it would have been acting on
n=1. It stays deferred, and should be re-checked when those agents have runs.
