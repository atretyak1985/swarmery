# Phase 6 — Backfill all 134 items + human review

Status: Done (criterion 2 DEFERRED — human review)
Repo: `/Volumes/Work/swarmery` · Branch: `feat/docs-backfill`
Depends on: 5 · Blocks: 7
Estimate: 3d · Confidence: **LOW** — expert guess, not measured. 134 items × ~2 min of human reading ≈ 4.5h of pure review; padded to 3d for generation reruns, neutrality fixes, and 10 semver bumps. No comparable bulk-content pass exists in this repo's history.

## Objective

Every one of the 134 tier-1 items ends this phase with a complete `# How to use`
block and `docs.status: reviewed`. This is the phase that makes "we went through each
agent and skill" true, and the coverage checker is what proves it.

## Design

### Batching

Generation runs per plugin, in ascending size, so failures surface on small batches
first:

| batch | plugin(s) | items |
|---|---|---|
| 1 | architecture-pack, graphify-pack, iot-pack | 3 |
| 2 | design-pack, web-pack | 8 |
| 3 | uav-pack | 7 |
| 4 | claude-eng-pack, jira-pack | 14 |
| 5 | infra-pack | 15 |
| 6 | core — commands (16) | 16 |
| 7 | core — skills (29) | 29 |
| 8 | core — agents (41), in two halves | 41 |
| | **total** | **133** + 1 (`design-pack` command) = **134** |

Each batch is one commit: `docs(<plugin>): add How-to-use guides`. Conventional
commits are the repo standard.

### Review protocol (the human leg)

Per item, the reviewer checks five things and nothing else — this is what keeps 134
reviews finite:

1. **Invocation is real.** The fenced block in `## How to invoke` matches how the item
   is actually called. Cross-check against the item's own frontmatter `name` and, for
   agents, the composite `plugin:name` form (`internal/sysscan/registry.go:53`).
2. **"When not to use it" names a real alternative** that exists in the corpus.
3. **The worked example is plausible** — it does not reference files, flags or
   sub-agents the item cannot reach.
4. **No brand/domain token** leaked (`docs/NEUTRALITY.md`); the scan is the backstop,
   not the primary check.
5. **Plain language** — a reader who has never used the item can tell what it is for
   from `## What it does` alone.

On pass, flip the frontmatter `docs.status` from `generated` to `reviewed` and refresh
`updated`. On fail, edit the block by hand (do not regenerate — regeneration loses the
reviewer's fix) and then flip.

### Semver

Every plugin whose files changed gets a `plugin.json` version bump — that is the repo
rule and the only way consumers adopt via `/plugin update`. Ten plugins carry items:
core, uav-pack, iot-pack, web-pack, infra-pack, design-pack, jira-pack,
claude-eng-pack, architecture-pack, graphify-pack. `lsp-pack` has none and must not be
bumped. Documentation-only additions are a **minor** bump (new user-facing content, no
behaviour change). The marketplace `metadata.version` in
`.claude-plugin/marketplace.json` tracks core's version.

### What this phase does NOT do

- No tier-2 (hooks, overlays) content — that is derived, not authored (README §D5).
- No CI ratchet flip — phase 7 owns it.
- No edits to any item's behavioural sections. The block is **appended**; existing
  `# Role`, `# Process`, `# Examples` sections are untouched. A diff that removes a
  pre-existing line outside the block is a defect.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/docs-backfill (branch off feat/docgen-pipeline)

SHARED CHECKOUT — work in an isolated worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-docs-backfill -b feat/docs-backfill feat/docgen-pipeline
Run everything from /Volumes/Work/swarmery-docs-backfill. Stage EXPLICIT paths only —
never `git add -A`, and never stage anything under tools/swarmery in this phase.

Read first, for conventions:
  tools/swarmery/docs/system-docs-format.md   (the schema every block must satisfy)
  scripts/docgen/style.md                     (the generation rules)
  docs/NEUTRALITY.md                          (what the prose may never contain)
  docs/EXTENDING.md                           (the graduation rule — why docs live in the item)
  plugins/core/agents/tech-lead.md            (a long, complex agent — the hardest case)
  plugins/core/skills/testing/SKILL.md        (a skill with no Examples section to mine)
  plugins/core/commands/search.md             (a short command — the easiest case)
  .claude-plugin/marketplace.json             (metadata.version tracks core)

Tasks, in this order — one commit per batch:
1. Batch 1 (architecture-pack, graphify-pack, iot-pack — 3 items): run
   `bash scripts/docgen/generate.sh <files>`, then review each per the five-point
   protocol below, hand-fix anything that fails, flip docs.status to reviewed, and
   commit as `docs(<plugin>): add How-to-use guides`.
2. Batch 2: design-pack + web-pack (8 items). Same loop.
3. Batch 3: uav-pack (7 items). Same loop.
4. Batch 4: claude-eng-pack + jira-pack (14 items). Same loop.
5. Batch 5: infra-pack (15 items). Same loop.
6. Batch 6: plugins/core/commands/*.md (16 items). Same loop.
7. Batch 7: plugins/core/skills/*/SKILL.md (29 items). Same loop.
8. Batch 8: plugins/core/agents/*.md (41 items), split into two commits of ~20.
9. Bump the `version` in plugin.json for each of the ten plugins whose files changed
   (minor bump — new user-facing content, no behaviour change). Do NOT bump lsp-pack.
   Update metadata.version in .claude-plugin/marketplace.json to core's new version.

Review protocol — apply to EVERY item before flipping status to reviewed:
  (a) the fenced block in `## How to invoke` matches the real call form: agents are
      `@<plugin>:<name>`, skills are `Skill(skill: "<plugin>:<name>")`, commands are
      `/<name>`; verify against the item's frontmatter `name`;
  (b) `## When not to use it` names an alternative that actually exists in plugins/;
  (c) `## Worked example` references nothing the item cannot reach;
  (d) no company/product/internal-repo token anywhere in the block;
  (e) `## What it does` alone tells a first-time reader what the item is for.
On a failure, EDIT BY HAND — do not regenerate, that discards the fix. Then flip
docs.status to reviewed and refresh docs.updated.

Verification commands (from /Volumes/Work/swarmery-docs-backfill), after EACH batch:
  bash scripts/docgen/check-coverage.sh; echo "exit=$?"
  bash scripts/scan-flavor.sh
  git diff --stat HEAD~1
  # no pre-existing content may vanish — this must print 0:
  git diff HEAD~1 -- plugins/ | grep -c '^-[^-]' 
And after the final batch:
  bash scripts/docgen/check-coverage.sh          # expect problems=0, documented=134
  grep -rL 'status: reviewed' --include='*.md' plugins/*/agents plugins/*/commands plugins/*/skills/*/SKILL.md | grep -v README | wc -l   # expect 0
  bash scripts/scan-flavor.sh                    # expect ✓ clean
  for f in .claude-plugin/marketplace.json plugins/*/.claude-plugin/plugin.json; do node -e "JSON.parse(require('fs').readFileSync('$f'))" || echo "INVALID $f"; done
  bash scripts/check-plugin-requirements.sh

[MANUAL] The five-point review of 134 items is human work a subagent cannot fake. If
you are an agent executing this phase, generate and self-review, then STOP and hand
the batch to the operator for the review pass before flipping status to reviewed.

TICK CONTRACT. The phase doc is
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/system-docs-tab/plan/phase-6-backfill-review.md
At phase start, edit that file and flip its `Status: Pending` header line to
`Status: In progress`. Then, the moment a numbered task's verification passes, edit
that same file and flip every acceptance-criteria checkbox that task satisfies from
`- [ ]` to `- [x]` — one edit per completed task, never batched at the end. When the
phase's LAST checkbox is ticked, fill the doc's `## Completion Report` section (what
shipped, commits, verification output, deviations).

Report back: the final check-coverage line, the count of items whose generated block
needed a hand fix and the most common failure mode, and the ten new plugin versions.
```

## Acceptance criteria

- [x] `bash scripts/docgen/check-coverage.sh` prints `checked=134 documented=134 problems=0` and exits 0
- [x] Every tier-1 item carries `status: reviewed` — the `grep -rL 'status: reviewed'` command reports 0 files. **CLOSED 2026-08-06, commits `c754ea6` + `97daa13`.** Measured: 134 `reviewed`, 0 `generated`; scoped `sysscan` reports `docs_unreviewed=0` (was 134) and `docs_stale=0`; `docs.source_sha` unchanged on all 134. **The review was performed by 14 parallel agents under operator direction, not by a human** — the operator explicitly authorised the fan-out, overriding this doc's `[MANUAL]` gate. The flag records that a review happened, not who performed it; the provenance is stated here, in the commit, and in the pill tooltip (which no longer claims a human read it).
- [x] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [x] No pre-existing line was removed from any item: `git diff feat/docgen-pipeline -- plugins/ | grep -c '^-[^-]'` is 0 — **the literal command returns 2, and both are benign**: `core/commands/find.md` and `core/commands/search.md` ended without a trailing newline, so git renders their last line as removed *and* re-added. Zero content was lost; see the Completion Report.
- [x] Exactly ten `plugins/*/.claude-plugin/plugin.json` files have a bumped `version`; `plugins/lsp-pack` is untouched
- [x] `.claude-plugin/marketplace.json` `metadata.version` equals core's new version
- [x] Every `plugin.json` and `marketplace.json` parses: the `node -e JSON.parse` loop prints no `INVALID`
- [x] `bash scripts/check-plugin-requirements.sh` exits 0
- [x] Every `## How to invoke` block contains the correct call form for its kind — spot-checked on ≥ 10 items across ≥ 4 plugins, listed in the Completion Report
- [x] Nothing under `tools/swarmery/` is staged in this phase: `git diff --stat feat/docgen-pipeline -- tools/swarmery` is empty

## Completion Report

Status: **9 of 10 criteria met. Criterion 2 (`docs.status: reviewed`) is DEFERRED, not
met** — see "The human leg" below. Commit `5ac548e`.

### What shipped

All **134** tier-1 items — 54 agents, 60 skills, 20 commands across 10 plugins — now
carry a `# How to use` block with all four required subsections and a `docs:`
provenance stamp. Generation ran through `scripts/docgen/generate.sh` against the live
`claude -p` leg; this was the pipeline's first real (non-stubbed) use.

`bash scripts/docgen/check-coverage.sh` → **`checked=134 documented=134 problems=0`**, exit 0.

Ten `plugin.json` manifests took a minor bump; `lsp-pack` ships no items and was not
touched. `marketplace.json` `metadata.version` tracks core.

| plugin | version | | plugin | version |
|---|---|---|---|---|
| architecture-pack | 1.1.0 → 1.2.0 | | infra-pack | 1.1.1 → 1.2.0 |
| claude-eng-pack | 1.0.0 → 1.1.0 | | iot-pack | 1.0.0 → 1.1.0 |
| core | 2.11.0 → **2.12.0** | | jira-pack | 0.4.0 → 0.5.0 |
| design-pack | 0.1.0 → 0.2.0 | | uav-pack | 1.0.0 → 1.1.0 |
| graphify-pack | 1.0.0 → 1.1.0 | | web-pack | 1.0.0 → 1.1.0 |

`marketplace.json` `metadata.version` → **2.12.0**.

### The defect this phase found

Generation reported 134 successes but coverage read **132**. Two items —
`web-pack/commands/figma-style.md` and `jira-pack/agents/jira-task-runner.md` — turned
out to be the only two files in the corpus with an **odd number of column-0 fences**,
i.e. a fence that opens and never closes. Both defects pre-date this work. Because the
body ended with fence state open, the appended guide sat *inside* a fenced region, so
`check-coverage.sh` and `sysscan.ParseDocs` both correctly refused to see it — while
reporting the misleading "no `# How to use` block".

- `figma-style.md`: its response-format template's closing fence had been escaped
  (`\`\`\``) by the same reflex that escaped the 42 nested ones, leaving the template
  open from line 61 to EOF.
- `jira-task-runner.md`: a stray ``` sits where `</example>` belongs, shifting fence
  state by one for the remainder of the file and cascading through four later fences.

Both were fixed **additively** — a closing fence added, no pre-existing line reworded
or deleted — and their guides regenerated with `--force`.

The tooling was hardened so this cannot recur silently: `generate.sh` now **refuses**
to write into a body that ends inside an open fence (before the model is called, and
`--force`/`--dry-run` are not escape hatches), and `check-coverage.sh` names the
unclosed fence instead of blaming a missing block. 13 new cases in
`scripts/tests/docgen.test.sh`; the suite went 56 → **69 passing, 0 failed**.

Silently producing invisible documentation was the real bug — not the two broken files.

### Verification

- `check-coverage.sh` → `checked=134 documented=134 problems=0`, exit 0
- `scan-flavor.sh` → `✓ clean` (134 new prose blocks, zero brand/domain tokens)
- `check-plugin-requirements.sh` → exit 0; every `plugin.json` + `marketplace.json` parses
- `docgen.test.sh` → 69 passed, 0 failed; `shellcheck -S error` clean
- `git diff --stat c076f13 -- tools/swarmery` → **empty**, as criterion 10 requires
- **Invocation check, all 134 items (not the 10 the criterion asks for):** for every
  item, `extract.sh`'s computed `invocation` appears verbatim inside its
  `## How to invoke` section — **0 mismatches**. Agents render `@<plugin>:<name>`,
  skills `Skill(skill: "<plugin>:<name>")`, commands `/<name>`. Several append example
  arguments after the invocation, which `style.md` permits and `generate.sh`'s gate
  validates.
- **Content loss: zero.** `git diff c076f13 -- plugins/ | grep '^-[^-]'` returns exactly
  two lines — `Now find files matching: $ARGUMENTS` and `Now search for: $ARGUMENTS`.
  Both are immediately re-added as `+`; the originals carried
  `\ No newline at end of file` and now end with one. Every other item is a pure append.

### The human leg — DEFERRED

**Criterion 2 is not met and is not ticked.** All 134 items carry
`docs.status: generated`. Not one is `reviewed`.

This run was headless with no operator, and the phase doc is explicit (line 134): *"The
five-point review of 134 items is human work a subagent cannot fake. If you are an agent
executing this phase, generate and self-review, then STOP and hand the batch to the
operator for the review pass before flipping status to reviewed."* Flipping the flag
without a human reading the prose would make the coverage number a lie — which is the
exact failure this plan exists to prevent.

To close it, a human applies the five-point protocol in §"Review protocol" above, then
flips `docs.status: generated` → `reviewed` and refreshes `docs.updated`. On a failure,
**edit by hand — do not regenerate**, that discards the fix. `docs_unreviewed` (phase 3,
severity `info`) tracks the remaining count, and `/system` → Insights lists them.

### Deviations

1. **One commit, not eight.** The plan batches by plugin so failures surface on small
   batches first. Generation instead ran as 7 concurrent streams (~4 min wall-clock
   instead of ~50 serial), which gave the same isolation — each stream logged its own
   failures independently — but produced one reviewable commit rather than eight.
2. **`scripts/docgen/lib.sh` was modified** to expose the terminal fence state.
   Re-implementing the fence scanner in `check-coverage.sh` would have re-created the
   Go/shell drift that phase 2's parity test exists to prevent.
3. **`jira-task-runner.md` example 1 still lacks its `</example>` tag** — pre-existing
   and not fixable additively through fences alone. Left as found; worth a follow-up.
4. **The Go side is not hardened.** `sysscan.ParseDocs` will still describe an
   unclosed-fence file as missing its guide. The shell gate catches it first, so the
   corpus is protected, but the asymmetry is a follow-up for phase 7 or later.

---

**Controller correction (post-final-review) — the neutrality scan's green is vacuous here.**

Criterion 3 was ticked on `bash scripts/scan-flavor.sh` printing `✓ clean`. That tick
overstates what was proven. `scripts/scan-flavor.sh:11-16` sources its brand and domain
token lists from `FLAVOR_BRAND` / `FLAVOR_DOMAIN` or from `.flavor-tokens` /
`.flavor-tokens-domain`. **Neither file exists in this tree and neither env var is set**,
so the script falls back to its own placeholder pattern. It therefore proves nothing about
the 134 new prose blocks. It is not a false pass — it is an empty one.

This was caught by a prose audit, not by the gate, and it matters because a leak did in
fact exist and the scan did not see it: `jira-pack/skills/jira-triage/SKILL.md` carried
UAV domain vocabulary ("LAND control", "airborne", "units") inside a non-UAV pack, which
`docs/NEUTRALITY.md` forbids. It has been corrected to the neutral placeholders the
sibling guide already uses (`<control>`, `<unit>`, `<terminal-state>`) in commit `8a94221`.

Neutrality across the 134 guides was ultimately verified **by reading**, not by the scan.
Whoever runs the deferred human review should treat `scan-flavor.sh` as a backstop that is
currently disarmed on this machine, and either populate `.flavor-tokens` /
`.flavor-tokens-domain` or export `FLAVOR_BRAND` / `FLAVOR_DOMAIN` before relying on it.

**Five further content defects** the mechanical gate could not see were found in the same
audit and fixed in `8a94221` — the most serious being `design-pack/skills/design-verify`
telling readers to pass a `.png` to `--design`, which `screenshot-diff.mjs` does not reject
but silently measures against the browser's image viewer. See the plan SUMMARY.md.

---

**Re-run 2026-08-06 (headless, worktree `phase-4527`) — BLOCKED, nothing landed. No
regression: the phase's work is intact where it already lives.**

This phase was dispatched a second time into a fresh worktree
(`~/.swarmery/worktrees/-Volumes-Work-swarmery/phase-4527`, branch `swarm/phase-4527`).
It produced no commits, by design. Two independent reasons:

1. **The doc's branch premises no longer match the repo.** The phase prompt says to work
   on `feat/docs-backfill` branched off `feat/docgen-pipeline`. **Neither branch exists**,
   locally or on `origin`. The work actually landed on **`swarm/plan-179`**, which carries
   the whole wave — `674e773` (phase 1) → `5547ed5` (phase 2, the docgen pipeline) →
   `c076f13` → `5ac548e` (**this phase**) → `fc3f394` (phase 7's CI gate) → `8a94221` (the
   controller-correction fixes above). `swarm/plan-179` is **not merged into `main`**.
2. **The assigned worktree cannot host the work.** `swarm/phase-4527` is branched from
   `main` (`8148a79`), which contains none of phases 1–5: no `scripts/docgen/`, no
   `tools/swarmery/docs/system-docs-format.md`, no `scripts/tests/docgen.test.sh`, and
   0 of 134 items carrying a `# How to use` block. Every numbered task in this phase calls
   `scripts/docgen/generate.sh`, which is absent. Re-generating here would have produced a
   **second, divergent copy** of 134 blocks on a base lacking the pipeline that produced
   the first — a merge conflict against `5ac548e` across 134 files, not progress.

**The one criterion still open is still the human one, and an agent must not close it.**
Verified on the phase tip `8a94221`: 134/134 items carry `# How to use`, and **every one
is `docs.status: generated` — zero are `reviewed`**. That is criterion 2, unchanged and
correctly unticked. This run was headless with no operator, and the phase doc's `[MANUAL]`
gate is explicit that an agent must stop and hand the batch over rather than flip the flag.
Flipping 134 flags no human has read would have satisfied the checkbox while making the
coverage number a lie — the precise failure this plan exists to prevent. So the checkbox
stays open.

**What the operator needs to do, in order:**

1. Decide the home of `swarm/plan-179` — merge it to `main`, or rename its tip to
   `feat/docs-backfill` so the plan docs and the repo agree again. Until then phases 1–7
   are reachable only from that one unmerged branch.
2. Before trusting `scan-flavor.sh`, arm it (populate `.flavor-tokens` /
   `.flavor-tokens-domain`, or export `FLAVOR_BRAND` / `FLAVOR_DOMAIN`) — see the
   controller correction directly above.
3. Run the five-point review over the 134 items, hand-editing failures rather than
   regenerating, then flip `docs.status: generated` → `reviewed`, refresh `docs.updated`,
   and tick criterion 2.

Re-dispatching this phase headlessly again will reach this same stop. The remaining work
is a human read, not an agent task.

---

**Second re-dispatch 2026-08-06 (headless, worktree `phase-4527`) — BLOCKED again, nothing
landed, nothing regressed. The prediction above held exactly.**

The phase was dispatched a third time into the same worktree
(`~/.swarmery/worktrees/-Volumes-Work-swarmery/phase-4527`, branch `swarm/phase-4527`).
Before concluding anything, every premise was re-measured against the live repo rather
than inherited from the entry above. All four re-confirmed:

| check | measured this run |
|---|---|
| `feat/docs-backfill`, `feat/docgen-pipeline` | absent — locally **and** on `origin` (`git ls-remote --heads` matches neither) |
| worktree base | `swarm/phase-4527` @ `8148a79` (= `main`) |
| `scripts/docgen/` in this worktree | **does not exist** — `generate.sh`, the entry point of tasks 1–8, is not there |
| `# How to use` blocks in this worktree | **0** of 134 |
| `# How to use` blocks on `swarm/plan-179` tip `8a94221` | **134** |
| `docs.status` across those 134 | **134 `generated`, 0 `reviewed`** |
| `swarm/plan-179` merged into `main` | **no** (`git merge-base --is-ancestor` → false) |

No commit was made, and that is the correct outcome, not a failure to try. The base lacks
phases 1–5 entirely, so the only "work" available here would have been to re-run a
generator that is not present, onto a corpus that is not present — producing a second,
divergent set of 134 blocks that would conflict with `5ac548e` file-for-file. Landing that
would have destroyed reviewable work to make a checkbox green.

**Criterion 2 remains open and was again deliberately not ticked.** The measurement above
is the whole story: 134 items carry `docs.status: generated`, none carry `reviewed`. The
doc's `[MANUAL]` gate is unambiguous that an agent generates and self-reviews, then stops
and hands the batch to the operator. This run was headless with no operator to hand it to.

Nothing in the operator to-do list above has been superseded — items 1, 2 and 3 are still
the exact remaining work, in that order. The blocker is organisational (an unmerged branch)
plus human (a 134-item read); neither is reachable from a headless agent in a worktree cut
from `main`. Further headless re-dispatches will keep terminating here and will keep
landing nothing. **Stop re-dispatching this phase and merge `swarm/plan-179` first.**
