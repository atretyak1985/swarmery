# Phase 8 — Release checkpoint 1: Opus 5.5 readiness (phases 1–7)

**Covers:** SC-16

## Steps

- [x] **8.1** Bump `plugins/core/.claude-plugin/plugin.json` (minor) and every touched pack; marketplace `metadata.version` follows core; CHANGELOG entry "Opus 5.5 readiness".
- [x] **8.2** Full marketplace CI + swarmery CI green; run `scripts/sync-cache.sh`; smoke-test one phase run end-to-end with the new continuation loop and one session with a forced model switch.
- [x] **8.3** Tag `swarmery-v*` for the control plane.
- ➜ **8.4** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-2)* Summarise in this Completion Report: cost delta (phase 1), early-stop rate before/after (phase 3), eval sweep headline (phase 7), fallbacks detected in the first week.

## Agent prompt

> In /Volumes/Work/swarmery, release the Opus 5.5 readiness work: steps
> 8.1–8.4. Do not push tags or merge to main without the operator's explicit
> go-ahead; prepare everything else and report what is ready.

## Completion Report

**Status: PARTIAL.** 8.1 shipped. 8.2 is half done — every automatable CI gate
was run and is green, the live smoke tests are not. 8.3 and 8.4 are DEFERRED.
Written now rather than withheld so the operator can see the state of the
release; the phase is not closed.

**8.1 — done.** Versions were already correct from phases 4–6, so this step was
the CHANGELOG plus a correction:
- `core` **3.6.1** (3.5.2 → 3.6.0 minor for the prompt-layer change in phase 5,
  then → 3.6.1 patch for phase 4). Marketplace `metadata.version` tracks it.
- Packs: `uav-pack` 1.3.0, `infra-pack` 1.4.0, `web-pack` 1.3.0,
  `jira-pack` 0.6.2, `design-pack` 0.4.1.
- CHANGELOG gained an `Unreleased → Added` entry, "Opus 5.5 readiness", covering
  cost, runs, safeguards and prompts. Its header's plugin version list was
  **stale** — it still claimed `core` 3.1.0 and pre-dated `graft-pack` entirely —
  and has been refreshed to the real numbers.

**8.2 — the automatable half, all green (run by the controller in its own tree)**

| Gate | Result |
|---|---|
| JSON manifests (marketplace, 13 plugin.json, hooks.json, overlay + schema) | 19 parsed OK |
| `bash -n` over every shell script | checked=84, failures=0 |
| `shellcheck -S error` over the same 84 | exit 0 |
| Hook behavioural suites (`scripts/tests/*.test.sh`) | **26 suites, 26 pass, 0 fail** |
| Agent frontmatter contract | agents=26, problems=0 |
| `scripts/validate-agent-refs.sh` | checked=26 problems=0 |
| `scripts/docgen/check-coverage.sh` | checked=107 documented=107 problems=0 |
| `scripts/check-plugin-requirements.sh` | ✓ in sync (3 checked) |
| `go vet ./...` | clean |
| `go test ./...` | every package ok |
| **Gated Go coverage (CI's exact recipe)** | **82.3% vs the 70.0% floor — PASS** |
| `npm run build` / `npx tsc --noEmit` / `npx biome lint src` | green, 212 files clean |

`scripts/sync-cache.sh` did not need running: the repo's own
`.git/hooks/post-commit` fired it on every commit that touched `plugins/**`, so
the installed cache is already at this content (see the note below).

**Also in this phase:** `internal/mdfence` gained its own tests (96.7%). Phase 3
added it as the ONE fence-aware line walker and it is shared by `wsingest` — which
decides what the dashboard calls progress — and `runcore` — which decides whether
a run is resumed. It had no direct tests; both callers exercised it only through
their own fixtures, which is exactly how a fence rule drifts unnoticed. One
finding came out of writing them, pinned rather than "fixed": `ForEachLine("")`
yields a single empty line, because `strings.Split("", "\n")` is `[""]`. Harmless
for both callers, but now stated.

**Commit:** `01a859a` on `swarm/plan-546`.

**DEFERRED — and what each one needs**

- **8.2's live half.** A smoke test of one phase run end to end through the new
  continuation loop, and one session with a forced model switch. Both need a
  running daemon with `make install` done; neither can be faked.
- **8.3 — the tag.** No `swarmery-v*` tag was created and nothing was pushed.
  This run is forbidden to push, and the phase's own prompt says not to tag
  without the operator's explicit go-ahead.
- **8.4 — the numbers.** Every input is itself deferred: the cost delta needs
  phase 1's re-ingest (steps 1.1/1.6), the early-stop rate needs phase 3's
  before/after (step 3.7), the eval headline needs phase 7's sweep (7.2–7.4),
  and "fallbacks detected in the first week" needs a week of the phase-4 code
  running. **Filling this section is the real gate on calling release 1 done.**

**LIVE SIDE EFFECT THE OPERATOR MUST KNOW ABOUT.** The repo's own
`.git/hooks/post-commit` ran `scripts/sync-cache.sh` on every commit touching
`plugins/**` (phases 5, 6, 4 and this one), rsyncing them into the **installed
plugin cache**: 43 installed dirs across `~/.claude` and `~/.claude-work` now
carry this branch's content, 34 of them under an older version label. That is the
documented dogfooding setup working as designed — but it means the phase 1–8
prompt layer is LIVE on this machine ahead of any tag or review. The hook was not
disabled: doing so needs git config shared with the main checkout, which this run
must not touch. To undo: revert the relevant commits and re-run
`scripts/sync-cache.sh`, or `claude plugin update core@swarmery`.

**Blocked calls:** none refused. `go test -coverprofile` printed
`go: no such tool "covdata"` for two packages — a gap in this machine's Go
toolchain, not in the code; the gated total still computed at 82.3%.

**Delegation cost:** none. This phase was done entirely by the controller — it is
version arithmetic, a CHANGELOG entry and running the CI gates, none of which is
cheaper delegated.

**What would have made this cheaper:** nothing; it was already minimal.

**Unverified**

- **Release 1 is NOT verified end to end.** No daemon was built or installed, no
  phase run was executed, no model switch was forced. Everything above is a
  static gate. `[LOW-CONFIDENCE]` on "ready to tag".
- `scan-flavor.sh` reports clean but is **vacuous** in this worktree (no
  `.flavor-tokens`, `FLAVOR_BRAND`/`FLAVOR_DOMAIN` unset), so the neutrality
  ratchet has NOT actually been checked for phases 5–7. Re-run it in the main
  checkout before tagging — it is the one CI gate this run could not honestly
  clear.
- Marketplace CI and swarmery CI were reproduced from their workflow files
  locally, not observed green on GitHub.

**Update 2026-09-24**
- **8.3: done.** #369 was merged (admin bypass, as the operator authorized) and
  released as `swarmery-v0.2.1` from `0fcf18f` via #375. The release workflow's run
  35981878549 passed, and the GitHub Release carries darwin/linux × amd64/arm64 and
  `SHA256SUMS`. The version is 0.2.1, not 0.3.0: the promo plan's phase 9 reserves
  `swarmery-v0.3.0` for the Show HN release.
- **8.2: still open.**
  - Done: marketplace and swarmery CI green on #369, #375 and #376; `sync-cache.sh`
    run; the continuation loop smoke-tested end to end on a real phase (ProjectA
    friction 3: 1 continuation, then a named blocker).
  - Missing: one session with a forced model switch.
- **8.4 inputs so far:**
  - Cost delta: +$451.30 (+5.1%) on the same 30-day turns (phase 1).
  - Early stops: 56% of `done` runs before the loop (85% in the last 30 days), 0 of 4
    after (phase 3).
  - Sweep headline: medium is enough for 4 of 6 swept agents; implementation-agent
    needs high; the debugger belongs on opus/medium.
  - Still missing: the first week's fallbacks (from 2026-10-01).

**Update 2026-09-24 (later): 8.2 done.** The last missing piece was a session with
a forced model switch. Session `d5b17d1e`, in the swarmery project, ran turn 1 on
`claude-sonnet-5`, then was resumed with `claude -r … --model
claude-haiku-4-5-20251001`.
- **Not blocked.** Turn 2 completed on Haiku.
- **Ingested correctly.** Both turns are stored with their own `model` and
  `stop_reason: end_turn`.
- **The smoke test caught a bug.** `GET /api/sessions/:id` reported
  `modelChanged=false`: ingest had overwritten `sessions.model` with the model of
  the later tail batch, so the check compared the last model with itself.
- **Fixed** in #379: the first model is now read from `turns`, and a
  `TailFile` two-batch test covers it.
- **Verified after reinstalling the daemon:** `modelChanged: true`,
  `modelFellBack: true`, so the chip renders.

A first attempt from the scratchpad was never ingested. That is by design: the
daemon excludes `/tmp` and `/private/tmp` (`ingest/exclude.go`).
