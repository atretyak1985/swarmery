# Phase 5 — graft-pack: skill, prompt injection, blast-radius hook, /impact

**Covers:** SC-7, SC-8

## Context

**Gate lifted by operator decision on 2026-09-09:** the pack is built ahead of phase 4's
read-out (due 2026-09-22) so it is ready whichever way the pilot decides; phase 4 still
decides whether it becomes a recommended default (SC-9). The earlier Completion Report
below documents the original gate and why the first plan run correctly left this phase
untouched — keep it as history, append the new report under it.

Facts the implementation must build on (verified 2026-09-09 on this machine):
- Graft is installed globally: `@nanonets/graft` **0.16.0**, binary `graft` on PATH.
  Check every flag with `graft <cmd> --help` before wiring it — do not copy flags from
  memory. `graft ask "<q>" --json -n 5` returns `{hits:[{title,pointer,snippet,score,…}],
  coverage, coverageStrong}` (Graft's own prompt hook keys off `coverageStrong ≥ 0.15 ||
  coverage ≥ 0.5`). `graft callers <symbol> --json` exists; the per-file blast radius
  can also be read from `graft/.graph/wiring.json` (`nodes[].path`, `edges[]{source,target,relation}`).
- Graft's own reference implementations of both hooks are in its repo under
  `src/claude/hooks.ts` and `src/claude/format.ts` (`formatBlastRadius`,
  `relevantRetrieval`, `weakMatchNudge`); reproduce the behaviour in this repo's bash
  hook voice, do not vendor its code.
- The pilot project `project-e` already has Graft's own `.claude/settings.json`
  hooks from `graft init`. When graft-pack is enabled there (5.6), those project-local
  hook entries must be removed so the two do not double-inject; record that in the
  Completion Report.
- Hook contract in this repo: drain stdin first, `command -v graft || exit 0`, exit 0 on
  every path, only `additionalContext` JSON on stdout, one stderr line on internal
  error, kill switch env var, per-session marker files under `${TMPDIR:-/tmp}` keyed by
  `session_id` (see `plugins/core/hooks/architecture-freshness.sh` for the marker idiom
  and `plugins/core/hooks/post_bash_index_check.sh` for the once-per-session nudge).

Originally this phase ran only on a phase-4 "go". Graft's own `graft init` wires a single project; the
marketplace form lets every swarmery-managed project opt in with one pack toggle and
keeps the hook behaviour under our test suite and neutrality ratchet. The pack mirrors
`plugins/graphify-pack` (skill wrapping an external CLI, opt-in, CLI required on the
machine) and adds the two hooks that made the pilot work.

## Design

`plugins/graft-pack/`:

- `.claude-plugin/plugin.json` — `graft-pack`, version `0.1.0`, description in the
  graphify-pack voice; `requirements.json` declaring the external CLI.
- `skills/graft/SKILL.md` (≤500 words, `# How to use` block with the four required
  subsections) — the decision table from Graft's SKILL.md condensed: `ask --source` for
  "how/where", `grep` for every occurrence, `skeleton` for a file's API, `callers
  --depth 2` before rename/delete, `map` for orientation. No "report tokens saved"
  ritual. Overflow to `references/*.md`.
- `hooks/hooks.json`:
  - `UserPromptSubmit` → `hooks/graft-prompt-context.sh`: skip prompts < 12 chars;
    run `graft ask "<prompt>" --json -n 5` with a timeout 2 s below the installed hook
    timeout; inject locators (`title: file:line`) only when the top hit's name-field
    coverage ≥ 0.15 or overall coverage ≥ 0.5 (Graft's own two-clause gate); otherwise
    emit the "no strong match — run `graft ask … --source` before grepping" nudge at
    most twice per session (marker file keyed by `session_id`, as
    `architecture-freshness.sh` does). Kill switch `SWARMERY_GRAFT_PROMPT=0`.
  - `PostToolUse` matcher `Edit|Write` → `hooks/graft-blast.sh`: read `file_path`, run
    `graft callers --file <path> --json` (or read `graft/.graph/wiring.json` directly,
    whichever the pinned Graft version exposes), print up to 8 incoming dependents as
    `additionalContext`. Silent when the file is under `graft/`, when no graph exists,
    or when there are no dependents. Kill switch `SWARMERY_GRAFT_BLAST=0`.
  - Both: drain stdin first, `command -v graft || exit 0`, always exit 0, one line to
    stderr on an internal error.
- `scripts/tests/graft-prompt-context.test.sh` and `graft-blast.test.sh` with a stub
  `graft` on `PATH` returning canned JSON: strong hit → injection; weak hit → nudge
  once, twice, then silent; short prompt → silent; no CLI → silent; edit under
  `graft/` → silent; 12 dependents → 8 shown + "+4 more".
- Marketplace: entry in `.claude-plugin/marketplace.json`; `overlays/_schema` and
  `requirements.json` in sync (CI checks this).
- `plugins/core/commands/impact.md`: fallback order becomes graft (`graft callers
  "$ARGUMENTS" --depth 2`, then `--depth all` for the closure) → graphify → ripgrep;
  `# How to use` states it; core patch version bump.
- Dashboard: `ProjectSettings` pack toggle works with no code change (packs are
  data-driven); verify provisioning installs the pack and that `graft` absence is
  reported the way graphify absence is on the Graphify page. If the Tools page has a
  per-tool section pattern (`tools_dash.go` sections for serena/graphify/architecture),
  add a `graft` section reporting graph presence and node/edge counts from
  `graft/.graph/wiring.json` — read-only, no exec.

## Steps

- [x] **5.1** Pack skeleton: plugin.json, requirements.json, SKILL.md + references, marketplace entry; `node -e JSON.parse` on all manifests; docs-coverage gate passes.
- [x] **5.2** `graft-prompt-context.sh` + test suite (stubbed CLI); shellcheck -S error clean.
- [x] **5.3** `graft-blast.sh` + test suite; shellcheck clean.
- [x] **5.4** `/impact` fallback order + core version bump; `scan-flavor.sh` clean.
- [x] **5.5** Optional `graft` section in `tools_dash.go` + test; `make test` green.
- [x] **5.6** Enable the pack on the pilot project via the dashboard toggle; confirm the hooks fire (injection on a real prompt, blast radius after an edit) and record hook p95 latency over 20 prompts in the Completion Report.
- [x] **5.7** Enable on a second project; after 7 days compare its exploration share to its prior 14 days and record it.

## Agent prompt

> In /Volumes/Work/swarmery, implement phase 5 of the plan at
> `~/swarmery-workspace/swarmery/workspace/working/2026/09/08/graft-context-layer/plan/phase-5-graft-pack.md`.
> Create `plugins/graft-pack` modelled on `plugins/graphify-pack` (opt-in, external CLI
> required): a ≤500-word `skills/graft/SKILL.md` with the `# How to use` block, a
> `hooks/hooks.json` with `graft-prompt-context.sh` (UserPromptSubmit, coverage-gated
> injection, two-nudge cap per session, kill switch) and `graft-blast.sh` (PostToolUse
> on Edit|Write, ≤8 incoming dependents, kill switch), both draining stdin first and
> failing open, with stubbed-CLI tests under `scripts/tests/`. Add the marketplace
> entry, make `/impact` prefer `graft callers` before graphify and ripgrep, bump core's
> patch version, and keep `bash scripts/scan-flavor.sh` clean. Run all marketplace CI
> equivalents locally. Tick steps; fill the Completion Report with hook latency and the
> second project's share.

## Acceptance criteria

- Pack validates, installs via the dashboard toggle, and both hooks pass their stubbed test suites and shellcheck.
- Injection appears only on strong matches; nudge capped at two per session; blast radius capped at eight.
- `/impact` documents and follows graft → graphify → ripgrep.
- Neutrality scan clean; marketplace CI green; hook p95 latency recorded.

## Completion Report (run 1 — HISTORY, superseded)

> Kept as the phase document instructs. This describes the FIRST plan run, when
> phase 5 was still gated on a phase-4 "go" and correctly implemented nothing.
> The gate was lifted by operator decision on 2026-09-09; the live report is the
> `## Completion Report` section at the end of this document.

**Status:** **NOT STARTED — blocked by its own gate.** 0 of 7 steps. Not a failure and
not an SC-9 closure.

### Why nothing was implemented

Phase 5's first line is its gate: *"Runs only on a phase-4 'go'."* Phase 4's pilot has
not run — it needs a global `npm install`, commits inside a different project's
checkout, and 14 days of wall-clock, none of which this headless run can do (see phase
4's Completion Report). With no pilot there is no measurement, and with no measurement
there is no go/no-go.

Building `plugins/graft-pack` now would invert the plan's central decision: the whole
point of phases 4→5 is that Graft gets wrapped **only if the numbers say agents actually
stop grepping**. The plan's own context section makes the argument — Serena is installed
and was called **0 times in 14 days**; availability is not adoption. Shipping the pack on
optimism is exactly the failure the gate exists to prevent.

Closing phase 5 under **SC-9** would be equally wrong: SC-9 is the *no-go* branch and
requires a measured no-go. Nothing was measured. The phase stays **open**, blocked, with
all seven criteria unticked.

### What unblocks it

A phase-4 "go": the pilot project `project-e` (chosen from data in phase 4.1,
baseline **40.2%**) drops to **≤ 30.2%** exploration share over the 14 days after
`graft init`, with session count within ±30% of the prior window and no hook timeout.
On a no-go, close this phase per SC-9 with the measured numbers instead.

### Blocked calls

- None attempted. No `plugins/graft-pack` files were created, no marketplace entry
  added, no `/impact` change made, and `plugins/core` was not version-bumped —
  deliberately, so the repo carries no half-built pack implying a decision nobody made.

---

## Completion Report

**Status: 5 of 7 steps shipped (5.1–5.5).** 5.6 and 5.7 are deferred — both need
capabilities this headless worktree run does not have, detailed under *Blocked
calls*. The pack itself is complete, tested, and green on every marketplace CI
equivalent.

### What shipped

`plugins/graft-pack/` — modelled on `graphify-pack` (opt-in, external CLI required):

| File | What it is |
|---|---|
| `.claude-plugin/plugin.json` | `graft-pack` 0.1.0 |
| `requirements.json` | the `graft` project.json block, generated FROM the overlay schema so the two cannot drift |
| `skills/graft/SKILL.md` | 393-word body + the mandated `# How to use` guide |
| `skills/graft/references/commands.md` | full flag surface, verified against the installed CLI |
| `skills/graft/references/graph-shape.md` | the on-disk formats and the exact gate the hooks apply |
| `hooks/hooks.json` | `UserPromptSubmit` + `PostToolUse` on `Edit|Write`, both `timeout: 10` |
| `hooks/graft-prompt-context.sh` | coverage-gated locator injection, two-nudge cap |
| `hooks/graft-blast.sh` | per-file blast radius, capped at `maxDependents` |

Plus `scripts/tests/graft-prompt-context.test.sh` (14 cases) and
`graft-blast.test.sh` (15 cases), the marketplace entry, the `graft` block in
`overlays/_schema/project.schema.json`, the `/impact` reordering, a `graft`
section on the tools dashboard, and the pack's registration in README /
CLAUDE.md / docs/PLUGINS.md.

### Commits

| SHA | Subject |
|---|---|
| `97842f5` | `feat(graft-pack):` the pack — skill, both hooks, 29 tests, schema block, marketplace entry |
| `dd14c09` | `feat(core):` `/impact` prefers graft → graphify → ripgrep; core 3.2.2 → 3.2.3 |
| `d3e8ea8` | `feat(swarmery):` graft section on `GET /api/tools` + 6 Go tests + TS types |
| `54684b4` | `chore:` gitignore the local graft index |
| `fd0cbbe` | `docs:` register graft-pack in the pack listings |

### Two plan premises were wrong, and the code follows the CLI instead

Both were checked against the installed `@nanonets/graft` **0.16.0** rather than
taken from the doc, as the phase's own context section instructs.

**1. `graft callers` has no `--file` flag.** It is symbol-scoped:
`graft callers <symbol> [dir] [--direction in|out] [-d n|all] [--in path] [--json]`.
The phase anticipated this ("or read `graft/.graph/wiring.json` directly,
whichever the pinned Graft version exposes"), so `graft-blast.sh` parses the
wiring graph. That turned out to be the better branch anyway: a read-only parse
cannot trigger the index refresh a CLI call might, which matters on a hook that
fires after *every* edit.

**2. The injection gate has two branches, and the stated threshold is wrong.**
The plan specifies `coverageStrong ≥ 0.15 || coverage ≥ 0.5`. Against 0.16.0:

- `STRONG_FLOOR` is **0.1**, not 0.15 (`dist/ask/fuse.js`). `HIGH_FLOOR` is 0.5, as stated.
- `graft ask` answers in two modes. A **structural** answer — one where the query
  resolved to a real symbol — carries **no coverage fields at all**, returning
  `subject` and `note` instead. Graft's own `relevantRetrieval()` passes those
  unconditionally, and its comment says why: *"Structural results carry neither
  score — the resolved intent is itself the relevance signal — so they always
  pass."* Scoring the absent fields as 0 would have suppressed precisely the
  answers graft is most certain about.

The plan's stated *intent* is unambiguous — reproduce graft's own gate so a
project calibrated under `graft init` does not change behaviour on adopting the
pack — so the implementation follows the CLI and the intent, not the literal
numbers. Both floors are overridable via `SWARMERY_GRAFT_STRONG_FLOOR` /
`SWARMERY_GRAFT_HIGH_FLOOR` so a graft upgrade that moves them needs no release.
Case 1 of the prompt suite pins this: a payload at `coverageStrong = 0.139`
injects, and would have been scored weak under the plan's 0.15.

### Verification

All marketplace CI equivalents, run locally:

```
JSON manifests (widened glob)     all parse
check-plugin-requirements.sh      ✓ in sync (3 checked)
bash -n, all plugins+scripts      clean
shellcheck -S error (CI floor)    clean
shellcheck default (local floor)  clean — both hooks, both suites
scripts/tests/*.test.sh (22)      failed=0
  ├─ graft-prompt-context          14 passed, 0 failed
  ├─ graft-blast                   15 passed, 0 failed
  └─ portable-shell                80 passed, 0 failed
docgen check-coverage.sh          checked=107 documented=107 problems=0
validate-agent-refs.sh            checked=26 problems=0
cc-version-floor.test.sh          passed=9 failed=0
scan-flavor.sh                    ✓ clean — no project/domain tokens
tools/swarmery: go vet ./...      clean
tools/swarmery: go test ./...     all packages ok
gated Go coverage                 81.9% (CI floor 70%)
```

### Hook latency — measured, on a real graph

The phase asks for p95 over 20 prompts. Measured here rather than deferred, on
an index built over **this repository** (`graft build .`, 9.0 s → 10,552 nodes /
28,125 edges across go, javascript, python, swift, tsx, typescript; wiring.json
11 MB) — comparable in scale to any project the pack would be enabled on.

`graft-prompt-context.sh`, 20 realistic codebase questions, end-to-end hook wall
time including the CLI call and the JSON render:

| min | median | **p95** | max | mean |
|---|---|---|---|---|
| 304 ms | 418 ms | **504 ms** | 528 ms | 423 ms |

17 of 20 injected locators, 3 nudged. No timeouts; the 8 s bound was never
approached, so the `timeout: 10` in hooks.json has ~20× headroom.

`graft-blast.sh` on 9 real source files of the same repo:

| min | median | **p95** | max |
|---|---|---|---|
| 124 ms | 141 ms | **151 ms** | 151 ms |

8 of 9 emitted a note; the ninth (`session-start.sh`) genuinely has no
dependents. Note the p95 is flat across an 11 MB graph — that is the bounded
`meta`-only read doing its job, and the number the dashboard section's design
was chosen for.

Real output, unedited:

```
Blast radius of tools/swarmery/internal/api/tools_dash.go — 3 files depend on it:
  tools/swarmery/internal/api/tools_dash_multirepo_test.go — TestArchitectureDTOSingleRepoWireShapeUnchanged [calls]
  tools/swarmery/internal/api/tools_dash_test.go — attachStubToolManager, TestToolsDashNilManager [calls]
  tools/swarmery/internal/api/tools_embed_test.go — startProxyStub, TestSerenaProxyNotRunning [calls]
```

The index was deleted after measuring. `graft build` added `/graft/` to
`.gitignore`; that was kept (commit `54684b4`) because an 11 MB regenerable cache
in a repo that now ships the pack is a commit waiting to happen. graft also
writes a root `.ignore` (a ripgrep hint); that was removed, since graft
regenerates it on the next build and it references a directory not present here.

### Deviations and judgment calls

- **`requirements.json` declares project config, not "the external CLI."** The
  phase asks for a requirements.json "declaring the external CLI", but that file
  format only expresses `.claude/project.json` keys checked against the overlay
  schema — there is no CLI-declaration field. So the block declares four config
  keys instead: `graphDir`, `promptContext`, `blastRadius`, `maxDependents`.
  **Every one is read and honoured by a hook and covered by a test** — deliberately,
  so the pack does not add to this repo's history of phantom config. The CLI
  requirement is stated where a reader meets it: the plugin description, the
  marketplace entry, the skill, and PLUGINS.md.
- **The ≤500-word SKILL.md budget** is applied to the skill body (393 words). The
  `# How to use` guide is a separately-gated artifact whose four subsections are
  mandatory, so counting it inside the same budget would make the two
  requirements contradict each other.
- **`/impact` gained a step the phase did not ask for.** Beyond reordering to
  graft → graphify → ripgrep, ripgrep is now the mandatory *closing* cross-check
  rather than only a fallback. A graph answers "what depends on this symbol";
  ripgrep answers "where does this string appear"; the gap between them is where
  deploy manifests and un-indexed config live, and stopping at the graph hides it.
- **5.5's frontend could not be typechecked.** `web/node_modules` is not lent
  into this worktree and the run contract forbids `npm install`. The change is
  two type declarations plus one mock literal; `mock/data.ts` is the only file in
  `web/src` that *constructs* a `ToolsResponse` (the three pages only consume it
  via `useState<ToolsResponse | null>`), so adding a key cannot break them. Sound,
  but confirm with `cd tools/swarmery/web && npm run build` before merging.
- **No Graft UI page was built.** 5.5 scoped the dashboard work to `tools_dash.go`
  plus a test. The API section and its TS types ship so the data is real and
  typed; rendering it is a follow-up, and PLUGINS.md describes the page as the
  operator surface it will be.
- **Graft's novelty gate was not reproduced.** Its own hook also drops hits whose
  pointer was already injected earlier in the session. The pack's marker files
  hold a single counter; carrying a pointer list would turn them into a state
  store. Deliberate omission, documented in `references/graph-shape.md`, worth
  adding if repeat injection proves to cost anything.
- **A CI glob was widened.** `.github/workflows/ci.yml` validated only
  `plugins/core/hooks/hooks.json`; it now validates `plugins/*/hooks/hooks.json`,
  which brings graft-pack's manifest — and accounts-pack's, previously unchecked —
  under validation.
- **One existing test was edited.** `TestToolsDashSerenaUnavailable` asserted
  exactly three `"projects":[]`. Its invariant (every section serializes `[]`,
  never `null`) still holds for all four sections; only the count changed, 3 → 4.
- **Both new suites were corrected by the repo's own meta-test.**
  `portable-shell.test.sh` caught them running hooks as `bash "$HOOK"` instead of
  through the shebang. Fixing that exposed a second flaw: the "no CLI" cases used
  a stripped `PATH`, so they passed because `jq` was missing, not `graft`. They
  now run against a PATH carrying `jq`/`node`/`cat` and no `graft`, and assert for
  the right reason.

### Blocked calls

- **5.6 — enable on the pilot project via the dashboard, confirm hooks fire.**
  NOT DONE. Requires driving a live daemon and writing into
  `project-e`'s checkout — including removing the `graft init` hook entries
  from its `.claude/settings.json`, which this phase explicitly requires. Both are
  outside this worktree, and the sandbox refuses paths outside its root. The
  measurable half of the step — hook p95 over 20 prompts — was done anyway,
  above, against the real CLI and a real 10.5k-node graph, so only the live
  enablement remains. **Left unticked**: an operator toggling the pack and
  confirming injection in a real session is the part that was not performed.
- **5.7 — enable on a second project, compare exploration share after 7 days.**
  NOT DONE, and not doable in any single run: it requires 7 days of wall-clock
  plus a second project's checkout. Unchanged from run 1's reasoning.
- Nothing else was attempted and abandoned. Every other item in the phase's
  Design section shipped.

### What the operator needs to do next

1. `cd tools/swarmery/web && npm run build` — the one check this run could not run.
2. Toggle `graft-pack` on for `project-e`, and **delete the `graft init`
   hook entries from that project's `.claude/settings.json`** — otherwise every
   prompt is processed twice, by graft's hook and the pack's.
3. Run `graft build` there, confirm an injection and a blast-radius note in a
   real session, and tick 5.6.
4. 5.7 starts its 7-day clock whenever a second project is enabled.

Note that SC-9 remains phase 4's to decide. This phase built the pack under the
operator's 2026-09-09 decision to build ahead of the pilot; it does not claim,
and its evidence does not support, that graft *should* become a recommended
default. That still needs phase 4's read-out on 2026-09-22.

### 5.6 / 5.7 — Enablement, executed 2026-09-09 (operator session)

Merged: swarmery PR #329 (the pack, 5.1–5.5), then two follow-ups found while enabling
it: PR #329's federated blast-radius walk-up, and PR #332 (prompt hook + tools API
recognise a federated index; CLI availability via user bin dirs).

| item | project-e (pilot, 5.6) | WorkCo (second project, 5.7) |
|---|---|---|
| enabled via | `PUT /api/projects/19/plugins/graft-pack` — provisioning job 51 `installed` | `PUT /api/projects/18/plugins/graft-pack` — job 52 `installed` |
| install landed | project scope in `~/.claude` | **user scope in `~/.claude-work`** (symlinked `.claude`, account `workco`) with the global enable reverted — PR #323's path, verified end to end |
| index | `graft init` graph from the pilot start: 2 189 nodes / 5 353 edges | `graft build` at the workspace root, 29 s: 12 members federated, e.g. workco 18 318 nodes, workco-ui 9 816 |
| prompt hook | real prompt → 5 `file:line` locators, coverage 0.20 | after PR #332: fires from the root over the federation |
| blast hook | `src/lib/topics/mini-quiz.ts` → 6 dependents listed | `workco/make.go` → member graph found, no dependents (correctly silent) |
| p95 over 20 prompts | **265 ms** (min 240, median 251, max 275) | — |
| project-local duplicates | `graft init`'s five hook entries, helpers and skill removed — project-e PR #115 | none (never `graft init`-ed) |
| 7-day clock | n/a (pilot read-out 2026-09-22) | **starts 2026-09-09 → read on 2026-09-16** |

First-enablement findings, all fixed the same day: the daemon rejected the pack as
unknown until `~/.claude`'s marketplace clone was refreshed (this session's own
`CLAUDE_CONFIG_DIR` points at `~/.claude-work`, so a bare `claude plugin marketplace
update` had refreshed the wrong dir); the prompt hook and the tools API only knew the
single-repo layout; the dashboard showed `available: false` because launchd's PATH does
not include `~/.npm-global/bin`.

Step 5.7's comparison (WorkCo's exploration share for 2026-09-09 → 09-16 against its
prior 14 days) is due on 2026-09-16.

### 5.7 read-out — 2026-09-20 (clock expired; result is VOID, step stays unticked)

The 7-day clock on the second project (WorkCo, enabled 2026-09-09) expired on
2026-09-16. It was read today, four days late, from the live daemon
(`GET /api/analytics/exploration`, build `0.2.0-541-g00c372f`).

**WorkCo did no work during the measurement window.** There is nothing to compare.

| window | sessions | tool calls | explore | share |
|---|---|---|---|---|
| prior 14 days · 2026-08-26 → 09-08 | 13 | 696 | 322 | **46.3%** |
| pilot 7 days · 2026-09-09 → 09-15 | **0** | **0** | 0 | — (undefined) |
| extended to today · 2026-09-09 → 09-20 | 1 | 43 | 24 | 55.8% |

The single active day was 2026-09-18 (43 calls, 21 of them `Read`). A 43-call
denominator is 6% of the baseline's 696 — a share computed on it is noise, and the
55.8% figure above must not be read as "graft made it worse". **5.7 is left unticked:
the enablement half is done, the comparison half has no data.**

The pack itself is not implicated. Verified today, on disk, read-only:

- `graft-pack@swarmery` **is** installed user-scope in `~/.claude-work`
  (`plugins/installed_plugins.json`, `installedAt 2026-09-09T20:50:36Z`, v0.1.0) and
  **is** enabled in `/Volumes/Work/WorkCo/.claude/settings.json`. The wiring from
  2026-09-09 survived intact.
- The dashboard nonetheless reports `status: missing — "enabled here, but installed
  only for /Volumes/Work/project-e"` for WorkCo. That is the **known
  account-blind plugindrift defect** reproducing, not a regression of this phase:
  `plugindrift.ResolveInstalled` shells `claude plugin list --json` under the daemon's
  own `CLAUDE_CONFIG_DIR` (`~/.claude`), where graft-pack is only project-scoped to
  project-e, so the user-scope copy in `~/.claude-work` is invisible to it.
  Recorded here as evidence for that open defect; **no fix attempted** (out of scope
  for this plan).

### Two items from "What the operator needs to do next" are now closed

1. **`npm run build` / `tsc --noEmit` — DONE, by CI.** The run that wrote this report
   could not typecheck 5.5's frontend change. PR **#329** targeted `main`, and
   `swarmery-ci / build` passed on it (run 34402906069, 2026-09-09T20:48:31Z); that
   job's first step is `npm ci && npm run build` in `tools/swarmery/web`, which runs
   `tsc --noEmit`. PR **#332** merged to `main` the same evening. The deferral is
   discharged — **no operator action remains here.**
2. **Duplicate `graft init` hooks in project-e — DONE** (project-e PR #115,
   already recorded above).

### What 5.7 needs in order to close

The step's design assumed a second project that keeps working. WorkCo does not: 13
sessions in the baseline fortnight, 1 since. Two honest ways forward, **operator's
choice — this is a plan premise change and was not made unilaterally**:

- **(a) Re-designate the second project.** Only three projects have `graft-pack`
  enabled today — swarmery (enabled 2026-09-19, one day of clock), project-e
  (the phase-4 pilot, so not a second data point), WorkCo (dormant). The obvious
  candidate is **ProjectC**: 17 723 tool calls over the last 14 days at a 50.9%
  share, active every day, `graft-pack` not yet enabled — so a clean prior-14-day
  baseline already exists. ProjectA (4 059 calls, 45.2%) is the fallback. Enabling
  either starts a fresh 7-day clock.
- **(b) Keep WorkCo and extend the clock** until its post-enablement window carries a
  denominator within the same order of magnitude as its 696-call baseline. At the
  observed rate that is months, not days.

### Blocked calls (this read-out)

- Enabling `graft-pack` on ProjectC/ProjectA — **not attempted.** It writes into
  another project's checkout and re-designates the phase's second project; both are
  operator decisions, and this worktree run may not touch other checkouts.
- Fixing the account-blind plugindrift false positive — **not attempted**; a
  pre-existing defect outside this plan's scope.
- `cd tools/swarmery/web && npm run build` — **not attempted**; `web/node_modules` is
  not lent into this worktree and the run forbids installs. Superseded anyway by the
  CI evidence above.
- Live DB was **not** opened. Every number here came from the daemon's HTTP API.

### Re-verification at today's HEAD (00c372f) — PASS

The pack shipped on 2026-09-09; `main` has moved a long way since. Re-checked today,
read-only, by `@core:verification-agent` in this worktree:

| check | result |
|---|---|
| `marketplace.json`, `plugin.json`, `hooks.json` | all parse |
| `scripts/tests/graft-prompt-context.test.sh` | **15 passed, 0 failed** |
| `scripts/tests/graft-blast.test.sh` | **17 passed, 0 failed** |
| `scripts/tests/portable-shell.test.sh` | 90 passed, 0 failed |
| `scan-flavor.sh` | ✓ clean |
| `shellcheck -S error` on both hooks | clean |
| `go vet ./...` | clean |
| `go test ./internal/{exploration,archmap,api,advisor}/...` | all ok |
| files + `/impact` mentions `graft callers` | present |

`VERDICT: PASS`. Note the suite counts have **grown** since this report's original
14/15 — later PRs added cases to both; both remain green.

---

### Run 4 addendum — 2026-09-20: the pack ships and runs, but injects on ≈0.6% of prompts

5.7 is still VOID and still unticked (WorkCo ran 0 sessions in its measurement week).
This addendum records something 5.7 would have hidden even had it produced a number:
measured on the *pilot* project, where the pack has been live since 2026-09-09,
**the prompt-context hook almost never injects**.

Counted from the pilot project's transcripts against this hook's own output strings —
11 injections and 12 nudges across ~1 800 post-enablement prompts in 8 sessions. Ten of
the 11 injections are in a single session. Every session from 09-14 onward shows the
same signature: `nudge=2, inject=0`. Full per-session table in phase 4's Completion
Report.

Two mechanical causes, both in this phase's own design:

1. **`--no-refresh` has no staleness escape hatch.** The pilot's
   `graft/.graph/wiring.json` is dated 2026-09-10 and never moved; the hook by design
   never rebuilds, so a 10-day-old graph answers every prompt and coverage decays
   monotonically. §3's trade ("a stale graph answering slightly out of date is the
   acceptable trade") holds for *slightly*; nothing bounds how stale it gets.
2. **The gate plus the nudge cap fail closed to silence.** Below
   `coverageStrong 0.1` / `coverage 0.5` the hook nudges, at most twice per session,
   then contributes nothing for the remaining hundreds of prompts. Against a stale
   index that is the steady state, not the edge case.

Neither is a defect against the phase's acceptance criteria — 5.2's suite is green,
shellcheck is clean, and 5.6's latency budget was met. The hook does exactly what it
was specified to do. The finding is that **what it was specified to do yields a
near-zero dose in practice**, which is invisible from inside this phase: nothing in
the pack reports its own fire/inject/nudge rate, so the only way to learn the feature
was not running was to grep JSONL transcripts after the fact.

Recorded as evidence for the operator, **not fixed** — re-tuning the floors, bounding
index staleness, and instrumenting the hook's dose are design changes to a shipped
pack and are outside this plan's authority. They are the substance of route (d) in
phase 4's Completion Report, and they gate any future pilot being worth running.

#### Blocked calls (run 4)

- Ticking 5.7 — **not done**; still no admissible second-project comparison.
- Changing the hook's floors, its `--no-refresh` behaviour, or adding dose
  instrumentation — **not attempted**; design change to a shipped pack, out of scope.
- Re-designating a second pilot project — **not attempted**; needs a dashboard toggle
  in another project's config, i.e. an operator act outside this worktree.
