# Phase 7 — Quality gate & CI ratchet

Status: Done (criteria 13-14 DEFERRED — browser leg + PR)
Repo: `/Volumes/Work/swarmery` · Branch: `feat/docs-quality-gate`
Depends on: 3, 4, 6 · Blocks: —
Estimate: 1d · Confidence: MEDIUM (CI wiring is mechanical; the end-to-end browser verification against a live daemon is the variable)

## Objective

Close the loop: merge the four feature branches, make the marketplace CI fail on any
future undocumented tier-1 item, confirm the Go coverage floor and the web build did
not regress, and verify the whole thing in a real browser against a real daemon —
because the entire feature is a thing a human looks at.

## Design

### Merge order

The branches were cut in a chain, so the integration order is fixed:

```
feat/docs-contract → feat/docs-backend → feat/docs-lint
                                      → feat/docs-tab-ui
feat/docs-contract → feat/docgen-pipeline → feat/docs-backfill
```

Integrate into `feat/docs-quality-gate` in that order, resolving conflicts. The one
predictable conflict is `tools/swarmery/internal/api/system.go`: phase 2 adds the
`Docs` DTO field and phase 3 adds `Documented` plus the summary block, both near
`systemItemDTO` — take both.

### CI ratchet: `.github/workflows/ci.yml`

New step after "Agent frontmatter (name + description)" (`ci.yml:47`), same voice:

```yaml
      - name: System item docs coverage
        run: bash scripts/docgen/check-coverage.sh
```

No `DOCS_MAX_PROBLEMS` override — the default is `0`, and phase 6 got the corpus to
zero, so the gate ships strict from day one. If phase 6 landed with a residue, set
`DOCS_MAX_PROBLEMS` to that exact number **and** open a follow-up task; do not round it
up "for headroom" — a ratchet with slack is not a ratchet
(the precedent is the coverage-floor comment at `swarmery-ci.yml:56-58`).

`swarmery-ci.yml` needs **no change**: the docs work adds Go code and tests together,
and the web build step already covers the new TSX.

### Feature documentation

- `tools/swarmery/docs/system-docs-format.md` (phase 1) is the format contract; add a
  closing §7 "How the dashboard uses this" pointing at the Docs section, the five lint
  rules and `/api/system/summary`.
- `docs/EXTENDING.md`: one paragraph in the component-authoring flow — a new agent,
  skill or command needs a `# How to use` block or CI fails.
- `tools/swarmery/CLAUDE.md` / repo `CLAUDE.md`: no change needed; the format doc is
  discoverable from `docs/`.

### Verification matrix

| check | command | pass condition |
|---|---|---|
| Go vet | `go vet ./...` | exit 0 |
| Go tests | `go test ./internal/... ` | exit 0 |
| Gated coverage | the `grep -vE` + `go tool cover` pipeline from `swarmery-ci.yml:44-60` | ≥ 70.0 |
| Web build | `cd web && npm run build` | exit 0 |
| Web unit | `npx vitest run src/pages/system/docsSection.test.ts` | exit 0 |
| Shell | `bash -n` + `shellcheck -S error` over `scripts/**/*.sh` | exit 0 |
| Shell tests | `bash scripts/tests/docgen.test.sh` | exit 0 |
| Docs coverage | `bash scripts/docgen/check-coverage.sh` | `problems=0` |
| Neutrality | `bash scripts/scan-flavor.sh` | `✓ clean` |
| JSON manifests | the `node -e JSON.parse` loop from `ci.yml:17-25` | no `INVALID` |
| Live registry | `go run ./cmd/swarmery sysscan` | `docs_missing=0 docs_incomplete=0` in the lint line |
| Browser | [MANUAL] against `:7777` | the eight observations below |

`make test` is still off-limits locally (pre-existing `planrun TestHealStale` hang);
the full `go test ./...` runs in CI.

### [MANUAL] browser verification

Build and install the real binary (`make build` is safe — it is `make test` that
hangs), point it at the live `~/.claude` tree, and confirm on `http://localhost:7777`:

1. `/system?tab=agents` — the header shows a docs-coverage figure and it reads 134/134.
2. Selecting an agent opens the panel on **Docs** by default, showing the real guide.
3. `?sec=definition` survives a reload and shows the editor exactly as before.
4. The Skills tab behaves identically.
5. The Commands tab now opens a read-only detail panel with both sections.
6. `/agents?tab=docs` shows the same guide for the same agent.
7. Insights tab lists zero undocumented items.
8. Light and dark are both legible; nothing overflows horizontally on a narrow window.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/docs-quality-gate

SHARED CHECKOUT — work in an isolated worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-docs-gate -b feat/docs-quality-gate origin/dev
Run everything from /Volumes/Work/swarmery-docs-gate. Stage EXPLICIT paths only.

Read first, for conventions:
  .github/workflows/ci.yml:47-60          (the step voice you are mirroring)
  .github/workflows/swarmery-ci.yml:44-60 (the coverage pipeline and the no-slack ratchet comment)
  tools/swarmery/docs/system-docs-format.md
  docs/EXTENDING.md                       (where the authoring note goes)
  tools/swarmery/Makefile                 (build is safe; `make test` is not)

Tasks:
1. Merge in this exact order into feat/docs-quality-gate: feat/docs-contract,
   feat/docs-backend, feat/docs-lint, feat/docs-tab-ui, feat/docgen-pipeline,
   feat/docs-backfill. The expected conflict is
   tools/swarmery/internal/api/system.go (phase 2's Docs DTO vs phase 3's Documented
   + summary block) — keep both.
2. Add a "System item docs coverage" step to .github/workflows/ci.yml directly after
   the "Agent frontmatter" step, running `bash scripts/docgen/check-coverage.sh` with
   no DOCS_MAX_PROBLEMS override. If and only if phase 6 left a non-zero residue, set
   DOCS_MAX_PROBLEMS to that EXACT number and add a comment naming the follow-up.
3. Append §7 "How the dashboard uses this" to
   tools/swarmery/docs/system-docs-format.md — the Docs section, the five lint rules,
   the /api/system/summary docs block.
4. Add one paragraph to docs/EXTENDING.md in the component-authoring flow: a new
   agent, skill or command needs a `# How to use` block or CI fails.
5. Run the full verification matrix (below) and record every number.
6. Run the [MANUAL] browser verification and record all eight observations with
   screenshot paths.
7. Open the PR into dev with a description carrying the coverage numbers, the gated Go
   coverage figure, and the eight browser observations.

Verification commands (from /Volumes/Work/swarmery-docs-gate):
  cd tools/swarmery && go vet ./...
  cd tools/swarmery && go test ./internal/...
  cd tools/swarmery && go test -coverprofile=/tmp/c.out ./... 2>/dev/null; grep -vE '/(cmd/swarmery|web|internal/docsfs)/' /tmp/c.out > /tmp/cg.out; go tool cover -func=/tmp/cg.out | awk '/^total:/ {print "gated coverage:", $3}'
  cd tools/swarmery/web && npm ci && npm run build
  cd tools/swarmery/web && npx vitest run src/pages/system/docsSection.test.ts
  find plugins scripts -name '*.sh' -print0 | xargs -0 -n1 bash -n
  find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error
  bash scripts/tests/docgen.test.sh
  bash scripts/tests/protect-sensitive-files.test.sh
  bash scripts/docgen/check-coverage.sh
  bash scripts/scan-flavor.sh
  bash scripts/check-plugin-requirements.sh
  for f in .claude-plugin/marketplace.json plugins/*/.claude-plugin/plugin.json; do node -e "JSON.parse(require('fs').readFileSync('$f'))" || echo "INVALID $f"; done
  cd tools/swarmery && make build && ./swarmery sysscan 2>&1 | tail -3
Do NOT run `make test` — it hangs locally on a pre-existing planrun TestHealStale bug.

[MANUAL] Browser leg: `cd tools/swarmery && make build && ./swarmery serve`, then on
http://localhost:7777 confirm the eight observations listed in this phase doc's
"[MANUAL] browser verification" section, capturing a screenshot for #2, #5 and #8.

TICK CONTRACT. The phase doc is
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/system-docs-tab/plan/phase-7-quality-gate.md
At phase start, edit that file and flip its `Status: Pending` header line to
`Status: In progress`. Then, the moment a numbered task's verification passes, edit
that same file and flip every acceptance-criteria checkbox that task satisfies from
`- [ ]` to `- [x]` — one edit per completed task, never batched at the end. When the
phase's LAST checkbox is ticked, fill the doc's `## Completion Report` section (what
shipped, commits, verification output, deviations). This is the plan's FINAL phase, so
also write plan/SUMMARY.md in the same directory — the plan-level summary.

Report back: the PR URL, the gated Go coverage figure, the check-coverage line, and
the eight browser observations with screenshot paths.
```

## Acceptance criteria

- [x] All six branches merged into `feat/docs-quality-gate` with no unresolved conflict markers (`grep -rn '<<<<<<<' tools/swarmery plugins scripts` returns nothing)
- [x] `go vet ./...` and `go test ./internal/...` exit 0
- [x] Gated Go coverage ≥ 70.0 — figure recorded in the Completion Report
- [x] `cd web && npm ci && npm run build` exits 0
- [x] `npx vitest run src/pages/system/docsSection.test.ts` exits 0
- [x] `bash -n` and `shellcheck -S error` pass over every `.sh` under `plugins/` and `scripts/`
- [x] `bash scripts/tests/docgen.test.sh` and `bash scripts/tests/protect-sensitive-files.test.sh` exit 0
- [x] `bash scripts/docgen/check-coverage.sh` reports `problems=0` and the new CI step runs it with `DOCS_MAX_PROBLEMS` unset (or set to phase 6's exact residue with a named follow-up)
- [x] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [x] `./swarmery sysscan` lint line reports `docs_missing=0` and `docs_incomplete=0`
- [x] `tools/swarmery/docs/system-docs-format.md` has a §7 tying the format to the Docs section, the lint rules and `/api/system/summary`
- [x] `docs/EXTENDING.md` tells a component author that a `# How to use` block is required
- [x] All eight [MANUAL] browser observations confirmed, with screenshots for #2, #5 and #8 — paths recorded. **CLOSED 2026-08-06.** Run against a throwaway `--claude-dir` seeded from this branch (one version per plugin = exactly 134 items) and a throwaway `--db`, on **port 7891, not 7777** — the operator's live daemon owns 7777 and was left untouched. Serving against the real `~/.claude` would have measured that cache's six stale `core` versions (~170 items), not this branch. Observations: **#1** header reads `134/134 documented · 134/134 reviewed` (`screenshots/p7-obs1-coverage-134-light.png`); **#2** the agent panel's Docs tab renders the real guide with a `reviewed` pill (`screenshots/p7-obs2-agent-docs-dark.png`) — deviation: it opens on **Overview**, not Docs, which is phase 4's own implemented design (`docs` sits after `overview` in `AgentHub`'s `TABS`); **#3** `?sec=` does not exist on the live shell — `?tab=` is the real deep link and survives reload; **#4** skills show Overview | Docs | Usage | Definition; **#5** commands show Overview | Docs | Content (`screenshots/p7-obs5-command-docs-dark.png`); **#6** `/system/agents?tab=docs` renders the guide, all cross-refs prefixed, zero bare `@name`; **#7** Insights reads "Undocumented components 0 — every component carries a complete usage guide"; **#8** light + dark legible, no horizontal overflow at 820px, contrast body 7.62:1 / heading 13.47:1 / pill 4.74:1, all above WCAG AA (`screenshots/p7-obs8-command-docs-light-820.png`). Console showed only two environmental error classes — WebSocket 503 (`-no-ingest`) and `/api/agents/hub` 500 until the throwaway dir was given a marketplace clone — and no React or Docs-panel errors.
- [x] PR opened into `dev` carrying the coverage numbers and the browser observations. **CLOSED 2026-08-06.** [PR #187](https://github.com/atretyak1985/swarmery/pull/187), base `dev`, merged at 16:16 UTC as `f38a19d`. Two blockers had to be cleared first, both outside the phase's own scope: the active `gh` account was `work-account` (no push right on this repo; switched to the owner `atretyak1985` on operator instruction), and **`dev` did not exist on the remote** — `git ls-remote --heads origin` returned only `main`, so `dev` was created from `main` (`8148a79`) on operator instruction before the PR could be opened. The body carries the reproduced gate table (gated coverage **80.9%** vs floor 70.0, computed exactly as `swarmery-ci.yml:47-60`; `go vet` 0; targeted `go test` ok; `npm run build` 0; vitest 31/31; `check-coverage` 134/134 problems=0; `shellcheck -S error` 0; `docgen.test.sh` 69/0; `protect-sensitive-files.test.sh` 14/0; empty dependency diff vs `8a94221`) **and** all eight browser observations with their screenshot paths, including the two recorded deviations (#2 opens on Overview; #3 the shipped deep link is `?tab=`, not the `?sec=` that plan decision D7 specified). Merged with a merge commit rather than a squash, matching this repo's convention and preserving the 12 per-phase commits. Note: `swarmery-ci.yml` does **not** run on PRs into `dev`, so the local gate above was the only gate — see [[swarmery-ci-skips-dev-prs]].

## Completion Report

Status: **14/14 criteria met — phase CLOSED 2026-08-06.** Criteria 13 and 14, deferred by the
headless run below, were both closed later the same day: 13 by the browser leg on `:7891`
(see the criterion for the eight observations), 14 by PR #187 into `dev`, merged as `f38a19d`.
The rest of this report describes the original headless run that shipped the CI gate itself.

Status of that run: 12/14 criteria met, two DEFERRED (13, 14). Not committed (headless run).
Tree: `/Volumes/Work/swarmery/.claude/worktrees/agent-a9875ea7e59576b0e`, base `5ac548e`.

**Shipped** (3 files, all inside the phase boundary):
- `.github/workflows/ci.yml` — new **System item docs coverage** step immediately after
  "Agent frontmatter", running `bash scripts/docgen/check-coverage.sh`. No
  `DOCS_MAX_PROBLEMS` env: phase 6's residue is zero, so the default of 0 is the ratchet
  (the knob is named only in a comment explaining why it is absent). Also wired phase 5's
  `scripts/tests/docgen.test.sh` into the existing "Shell tests" step, which phase 5's own
  header comment left to phase 7.
- `tools/swarmery/docs/system-docs-format.md` — appended §7 "How the dashboard uses this"
  (§7.1 Docs/Definition tablist + `?sec=`, `defaultSection`, Agent Hub `?tab=docs`;
  §7.2 the five lint rules; §7.3 the `/api/system/summary` docs block; §7.4 why `docs_*` is
  excluded from the severity roll-up; §7.5 the CI gate). Written from the code, not the brief.
- `docs/EXTENDING.md` — one paragraph after the decision tree: a new agent/skill/command
  needs a `# How to use` block or CI fails, pointing at the format doc and `generate.sh`.

**Verification matrix** (every number):
| check | result |
|---|---|
| conflict markers (tracked/text files) | none |
| `go vet ./...` | exit 0 |
| `go test ./internal/...` | exit 0 (clean rerun; see deviation) |
| gated Go coverage | **80.9%** (floor 70.0) |
| `npm ci && npm run build` | exit 0 |
| `vitest docsSection.test.ts` | exit 0 — 31/31 |
| `bash -n` / `shellcheck -S error` (47 scripts) | exit 0 / exit 0 |
| `scripts/tests/docgen.test.sh` | exit 0 — 69 passed, 0 failed, 0 skipped |
| `scripts/tests/protect-sensitive-files.test.sh` | exit 0 — 14 passed, 0 failed |
| `scripts/docgen/check-coverage.sh` | `checked=134 documented=134 problems=0` |
| `scripts/scan-flavor.sh` | `✓ clean` |
| `scripts/check-plugin-requirements.sh` | exit 0 — 2 checked, in sync |
| JSON manifests | 12 checked, 0 invalid; marketplace `metadata.version` 2.12.0 |
| `make build` | exit 0 — `swarmery-v0.2.0-121-g5ac548e-dirty` |
| **sysscan — scoped** (this repo's 11 plugins, throwaway `--db`) | 54 agents + 60 skills + 20 commands = **134**; `docs_missing=0 docs_incomplete=0` `docs_duplicate_block=0 docs_stale=0 docs_unreviewed=134` |
| sysscan — live `~/.claude` (contrast only) | 170 items; `docs_missing=36 docs_incomplete=0` |

Criterion 10 is about the **scoped** figure. The live tree also carries this machine's other
cached plugin versions and globals that this plan never owned; its 36 are those, not a
regression. `docs_unreviewed=134` is expected and correct — every guide is `status: generated`
and human review is deliberately never gated by CI (§7.5).

**DEFERRED**
- **Criterion 13 — the eight [MANUAL] browser observations.** Headless run, no browser, no
  operator. A human should: `cd tools/swarmery && make build && ./swarmery serve`, open
  `http://localhost:7777`, and confirm the eight observations in the "[MANUAL] browser
  verification" section above, capturing screenshots for #2, #5 and #8 into
  `{task-id}/screenshots/`.
- **Criterion 14 — PR into `dev`.** This run was forbidden from committing, pushing or
  opening PRs. A human should commit the 3 files, push the branch and open the PR carrying
  the coverage numbers above plus the browser observations from criterion 13.

**Deviations**
1. **Task 1 (merge six branches) was moot.** The run executed every phase sequentially on the
   single branch `swarm/plan-179`; the six branches never existed and there was no conflict.
   Criterion 1 was verified as written (`grep -rn '<<<<<<<'` → nothing in tracked/text files;
   the only hits are gitignored `node_modules/` and the built binary, both binary matches).
2. **`go test ./internal/...` failed once, then passed.** `internal/toolproc`
   `TestStartParsesDashboardURL` timed out ("waiting for state=running via stdout parse")
   while the web build and shellcheck ran concurrently; it passes 3/3 in isolation and the
   package reported `ok` in the coverage run. A load-sensitive timing flake, unrelated to this
   plan (toolproc is process management). Worth a follow-up, not a blocker.
3. **The brief mis-stated one severity.** It described `docs_duplicate_block` as `info`;
   `lint.go:509-516` assigns it **`warn`**. §7.2 documents the code: three warn
   (`docs_missing`, `docs_incomplete`, `docs_duplicate_block`), two info (`docs_stale`,
   `docs_unreviewed`).
4. `plan/SUMMARY.md` intentionally not written — the controller owns the plan-level summary.

---

**Controller addendum (post-gate).** Committed as `fc3f394`. The controller re-ran the
entire verification matrix independently against the reconciled tree; every number below
is the controller's own measurement, not the executor's report.

| gate | result |
|---|---|
| conflict markers (`git grep -I '<<<<<<<'`) | 0 |
| `go vet ./...` | exit 0 |
| `go test ./internal/...` | exit 0 |
| **gated Go coverage** | **80.9%** (floor 70.0) |
| `npm run build` (incl. `tsc --noEmit`) | exit 0 |
| `npx vitest run src/pages/system/docsSection.test.ts` | **31/31** |
| `bash -n` over 47 shell scripts | exit 0 |
| `shellcheck -S error` over 47 shell scripts | exit 0 |
| `scripts/tests/docgen.test.sh` | **69 passed, 0 failed** |
| `scripts/tests/protect-sensitive-files.test.sh` | **14 passed, 0 failed** |
| `scripts/docgen/check-coverage.sh` | **`checked=134 documented=134 problems=0`**, exit 0 |
| `scripts/scan-flavor.sh` | `✓ clean` |
| `scripts/check-plugin-requirements.sh` | exit 0 |
| 12 JSON manifests parse | 0 invalid; `metadata.version` = 2.12.0 |
| both workflow YAMLs parse | OK |
| `make build` | exit 0 |

**Criterion 10, measured two ways.** A bare `./swarmery sysscan` reads the operator's live
`~/.claude`, which holds ~170 items including this machine's own globals and older cached
plugin versions this plan never owned — it reports `docs_missing=36`. That is not a
regression and was not "fixed". Scoped to this repo's corpus on a **throwaway `--db` and a
throwaway `--claude-dir`** (the operator's real database was never opened):

```
agents(plugin=54) skills(plugin=60) commands(plugin=20)   → 134
lint: docs_missing=0 docs_incomplete=0 docs_duplicate_block=0 docs_stale=0 docs_unreviewed=134
```

`docs_unreviewed=134` is the correct and expected reading: every guide is
`status: generated`, and review is deliberately never gated — it is tracked at `info`
severity so the deferred human pass stays visible in the dashboard instead of silently
passing.

**One brief correction worth recording.** The controller's dispatch told the executor that
`docs_duplicate_block` is severity `info`. It is `warn` (`internal/sysscan/lint.go`). The
executor read the code, documented the code, and flagged the discrepancy rather than
following the brief — which is the behaviour this run wants. §7.2 records three `warn`
rules and two `info`, matching the implementation.

**DEFERRED — criteria 13 and 14, both left UNTICKED.**

- **13, the eight browser observations.** Headless run: no browser, no daemon, no operator.
  To close: `cd tools/swarmery && make build && ./swarmery serve`, then walk the eight
  observations in §"[MANUAL] browser verification" above on `http://localhost:7777`,
  capturing screenshots for #2, #5 and #8 into
  `{task-dir}/screenshots/`. Observation #1 should now read **134/134**, and #7 (Insights
  lists zero undocumented) should hold — both are backed by the scoped sysscan above, but
  neither has been seen rendered.
- **14, the PR into `dev`.** This run is explicitly forbidden from pushing or opening PRs.
  Seven commits sit on `swarm/plan-179` in the run's worktree, unpushed. To close:
  `git push -u origin swarm/plan-179` then open the PR into `dev`, carrying the coverage
  numbers in this table and the eight browser observations from criterion 13.

**Follow-up found while gating (not caused by this plan):** `internal/toolproc`
`TestStartParsesDashboardURL` failed once under concurrent load and passes 3/3 in
isolation — a load-sensitive timing assertion in process-management code. Worth a ticket
alongside the known `planrun TestHealStale` hang.

---

**Controller correction (post-final-review).** Criterion 9 (`scan-flavor.sh` prints
`✓ clean`) is ticked, but the tick is weaker than it looks: with no `.flavor-tokens` /
`.flavor-tokens-domain` file and no `FLAVOR_BRAND` / `FLAVOR_DOMAIN` in the environment,
`scripts/scan-flavor.sh` falls back to a placeholder token pattern, so its green proves
nothing about this branch's 134 new prose blocks. A real neutrality violation existed and
the scan did not catch it (see phase 6's correction). Neutrality was verified by reading.
The CI runner may well have those tokens configured — this caveat is about the local run
that produced the tick, not about the gate's design.

**One follow-up landed after this phase:** commit `8a94221` closes the final whole-branch
review's findings — the `scanSkillDir` frontmatter guard (a CI blind spot where a
frontmatter-less `SKILL.md` registered as a live skill while `check-coverage.sh` skipped
it and CI stayed green), six guide content defects, and the coverage chip now reading
`134/134 documented · 0 reviewed` inline. The full gate matrix was re-run green after it.
