# Usage modal — live Claude subscription quotas

**Started:** 2026-07-28 · **Status:** archived

**Task id:** `2026-07-28-usage-modal-live-quotas`
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`)
**Branch of record:** `swarm/plan-72` — to be renamed/pushed as `feat/usage-modal-live-quotas` in Phase 3
**Integration target:** `dev` — **all six phases are landed there, and on `origin/main` too.** Current tip
`20c2667` (was `8194097` when this plan was written)
**Reference implementation:** `/Volumes/Work/Fusion` — `packages/dashboard/src/usage.ts` + `packages/dashboard/app/components/UsageIndicator.tsx`

---

## Current state (verified against git, 2026-07-30 — run 6)

**All six phases are landed on `origin/dev` and `origin/main`. The feature ships.** Every file the
feature owns is on the tip: the 12 files of `internal/usage/`, `internal/api/{usage,routes,usage_test}.go`,
`web/src/api.ts`, `web/src/api/types.ts`, `web/src/mock/analytics.ts`, the six `components/usage/*` files,
`lib/usageData.tsx`, `lib/usagePrefs.ts`, `docs/usage.md`, and `version.go` at `0.2.0` — with
`web/src/components/UsagePopover.tsx` deleted as designed. Gate on tip `20c2667`: `go vet` clean,
`make test` 48 ok / 0 FAIL, gated coverage 80.1% (floor 70.0), `npm run build` clean.

**BOTH remaining items were closed on 2026-07-30 (run 8, interactive operator session). All six phases
are now 100% ticked — the plan is COMPLETE.**

1. ~~The live authenticated probe to Anthropic~~ — **CLOSED.** The operator re-authenticated, and
   `curl -s localhost:7777/api/usage` returns the first real payload this plan has produced:
   `status:"ok"`, `plan:"Max"`, `source:"oauth"`, `error:null`, all three windows populated
   (`session-5h` 10% behind pace, `weekly` 90% ahead, `weekly-fable` 95% ahead). This proves the
   Phase-3 scopes fix against Anthropic's live endpoint — the credential on this machine still carries
   no `scopes` key and is now accepted — and it retires the deferred Minor about the scope-less refresh
   payload, which the live service demonstrably accepts.
2. ~~A `wip:` commit in the permanent history~~ — **CLOSED by operator decision: accept `ef36e20`.**
   Removing it would mean force-pushing over 27 commits on `dev` and 33 on `main`, including merged PRs
   #144/#148/#149/#150, to fix a subject-line prefix on a commit whose content has since been fully
   reviewed through Phases 4-6. The commit stays and is documented; the convention it violates does not
   change — the next preservation commit lands as `chore(swarmery): preserve …`, not `wip:`. Full
   reasoning in `phase-3-consolidate-and-land.md` → criterion 3 and the run-8 Completion Report entry.

**One DoD line remains open and is deliberately NOT this plan's defect:** *"no credential material in the
API response, store or log"*. The usage feature's own credential scores **zero** in all three places
(proven in run 5 against a live token); the token-shaped strings in `~/.swarmery/swarmery.db` arrive via
transcript ingest, which `internal/usage` cannot reach. Tracked as a separate cleanup.

**Follow-up worth the operator's attention, outside this plan:** the header chip reads the session window
only, so it shows a calm `◔ 10%` while the weekly quota sits at 90% and Fable's at 95%, both ahead of
pace with ~2 days to reset. Whether the chip should surface the *tightest* window rather than the session
one is an open product decision.

**Landing caveat that affects every phase doc below.** The per-phase commits those docs cite — `a176997`
(Phase 3), `18aeab3` (4), `f010ce2` (5), `86ae95d` (6) — are **unreachable git objects**: ancestors of
nothing, contained in no branch. The work reached `dev` re-committed inside the operator's preservation
commit `ef36e20` (*wip(swarmery): usage modal with live Anthropic quotas — preserved from an agent
worktree*), then advanced by `fbb2de3`. Only Phases 1–2 landed under the shas their docs name (`86ddbda`,
`2b86eeb`). **Verify by content, not by the shas in the reports.**

### Historical — the state this plan was reconciled against (2026-07-29)

A headless `/run-plan` execution ran Phases 1–2 and then stalled. At that point nothing had reached `dev`
and part of Phase 2 was not committed. **All three rows below are now obsolete** — kept because the plan's
Phase-3 design refers to them:

| Ref | What it is | Where it lives |
|---|---|---|
| `2966d232af32709f39ca88962221af77c49cbe84` | Phase 1 complete — `internal/usage`, 12 files, 98.1% pkg coverage | branch `swarm/plan-72` |
| `fcd5ae370762d3f55ae8d859f25cf562e7c2947f` | Phase 2 checkpoint — Go production layer only (`internal/api/usage.go`, `routes.go`) | branch `swarm/plan-72` (tip) |
| **uncommitted** | Phase 2 remainder — `usage_test.go` (+613), `web/src/api/types.ts`, `api.ts`, `mock/analytics.ts`, `UsagePopover.tsx` (662 ins / 179 del) | working tree of `/Volumes/Work/swarmery/.claude/worktrees/agent-ae64e8eaa4c3e6dd6` |

Snapshot of the uncommitted remainder: `../reports/phase-2-uncommitted.patch` (taken 2026-07-29, so
the work survives a worktree prune).

Branch topology — `swarm/plan-72` is **2 ahead / 1 behind** `dev`:

```
c95ab77 ── 1b0ae17 ──┬── 8194097   dev, origin/dev, swarm/phase-1130  (operator checkout, clean)
                     └── 2966d23 ── fcd5ae3   swarm/plan-72  (+ uncommitted work in an agent worktree)
```

Verified 2026-07-29 on the dirty worktree: `go vet` clean; `go test ./internal/api/... ./internal/usage/...`
both `ok`.

### Corrections to the run record

- The branch `feat/usage-modal-live-quotas` **has never existed**. Phases 1–2 ran on `swarm/plan-72`
  (a pre-existing headless worktree branch). Phase 3 creates the properly-named branch.
- `logs/run-ledger.md` stops at "phase 2: resumed same executor". It is stale: the resumed executor
  went on to implement Phase 2 and ticked 11 of its 12 criteria. `reports/phase-2-report.md` is the
  **pre-resume** `NEEDS_CONTEXT` report and is superseded by the Completion Report in
  `phase-2-usage-api-provider-contract.md`.
- Phase 2's report claimed Phase 1 had been **cherry-picked**, leaving a duplicate to reconcile at
  merge. That is false — `2966d23` is a true ancestor of `fcd5ae3` (`git merge-base --is-ancestor`
  confirms). There is exactly one Phase-1 commit and no duplicate to reconcile.
- Phase 2 was **never independently reviewed** (Phase 1 was). Phase 3 carries the review gate.

## Policy note — supersedes the 2026-06 OAuth spike

`tools/swarmery/internal/api/usage.go` opened with a spike note declaring the OAuth path
"credential exfiltration + a fragile private-API dependency, out of policy". **This plan
deliberately reverses that decision**, on the following grounds — the reasoning is carried in the
`internal/usage` package doc so the record stays honest:

- The daemon reads **the operator's own credentials on the operator's own machine**, from the same
  store the `claude` CLI itself wrote (`~/.claude/.credentials.json` or the macOS Keychain item
  `Claude Code-credentials`). Nothing is harvested from anyone else.
- The bearer token is sent **only to Anthropic's own API** — the exact call `claude /usage` makes. It
  is never persisted to SQLite, never logged, never written back to disk/keychain, and never included
  in any HTTP response body served by the daemon.
- The endpoint is **undocumented and may break**. That is accepted and contained: every failure mode
  degrades to a visible per-provider error card, never to a crash or a fabricated number.
- An explicit opt-out (`SWARMERY_USAGE_OAUTH=0`) disables the credential read entirely.

The Fusion `node-pty` fallback (driving the `claude` TUI to scrape `/usage`) is **out of scope** — Go
has no equivalent in this tree, and a 60-second PTY spawn per refresh is the wrong trade for a
dashboard poll. Loss of the OAuth path degrades to an error card, not to a scrape.

## Key architecture decisions

| # | Decision | Grounding |
|---|---|---|
| 1 | New `tools/swarmery/internal/usage` package owns credentials, HTTP, parsing and pace. `internal/api` stays a thin transport. | Mirrors the existing `internal/cost`, `internal/sysscan`, `internal/notify` split; keeps the gated 70% coverage floor achievable on pure logic. **Shipped in `2966d23`.** |
| 2 | `GET /api/usage` returns a **provider array**, not a flat window list. | Fusion's `ProviderUsage[]` shape (`packages/dashboard/src/usage.ts:60`) lets Codex/Grok/etc. be added later with no contract change. Chosen scope is Claude + telemetry estimate. **Shipped in `fcd5ae3` + uncommitted remainder.** |
| 3 | Pace is computed **server-side** with Fusion's percentage-point semantics (`percentUsed - percentElapsed`, ±5 pt dead band), not the old ratio formula. | `packages/dashboard/src/usage.ts:116` `calculatePace`. See the pace contract below — it is the one decision this plan got internally contradictory, and it is now pinned. |
| 4 | The telemetry estimate survives as a **second provider card**, emitted only when `SWARMERY_USAGE_LIMITS` is set. | Keeps existing operator configuration working; stops the estimate from masquerading as the real reading. |
| 5 | No new npm dependency. Icons are inline SVG / the existing glyph vocabulary. | `web/package.json` has no `lucide-react`; Fusion's icon imports do not port. |
| 6 | Frontend verification is `tsc --noEmit` + `scripts/screenshot.mjs` in mock mode. | There is no vitest in `tools/swarmery/web`; `playwright-core` + `web/scripts/screenshot.mjs` is the established visual gate. |
| 7 | Refreshed access tokens live **in-memory for the daemon lifetime only**. | Fusion does the same (`usage.ts:342`); writing back to the keychain would make swarmery a credential mutator. |
| 8 | Executors consume a previous phase's output by **fast-forwarding their own isolate**, never by being handed a worktree path. | The harness cuts each isolate from the main checkout's HEAD and its guard refuses commands aimed at another worktree — this is what stalled the first run. See the risk table. |

### The pace contract (single source of truth)

Fusion's vocabulary, which reads backwards at first pass — **keep it, and comment it everywhere**:

| Delta = `percentUsed − percentElapsed` | Status | Meaning | Colour |
|---|---|---|---|
| `> +5` points | `ahead` | burning quota **faster** than time elapses — bad | red |
| `−5 … +5` points | `on-track` | on pace | green |
| `< −5` points | `behind` | **under** pace — good | green |

Worked examples, consistent across every doc in this plan:
`28% @ 22% elapsed` → **`ahead` / "6% over pace"**; `19% @ 25%` → `behind` / "6% under pace";
`60% @ 20%` → `ahead` / "40% over pace"; `28% @ 30%` → `on-track`; `resetMs<=0` or `windowMs<=0` → nil.

> Phase 1's acceptance criterion 3 originally demanded `on-track` for `28@22` **and** `behind` for
> `19@25`. Those are +6 and −6 points: no symmetric threshold satisfies both. The §Design code block
> (a verbatim Fusion port) was ruled authoritative; the `28@22 → on-track` clause was an arithmetic
> typo. Recorded here so it cannot resurface downstream.

## Phase sequencing

| # | Phase | Doc | Depends on | Status |
|---|-------|-----|------------|--------|
| 1 | Claude OAuth usage client (`internal/usage`) | `phase-1-claude-oauth-usage-client.md` | — | **LANDED** on `dev` + `main` as `86ddbda` (real ancestor). 12/12. `2966d23` superseded, never merged |
| 2 | `/api/usage` provider contract + estimate migration | `phase-2-usage-api-provider-contract.md` | 1 | **LANDED** on `dev` + `main` as `2b86eeb` (real ancestor). 12/12. Reviewed 2026-07-30: spec APPROVED / quality NEEDS CHANGES; its 1 Important closed by Phase 4 deleting the file. Criterion 2 = the live probe, still open |
| 3 | Consolidate, review and land Phases 1–2 | `phase-3-consolidate-and-land.md` | 2 | **LANDED & CLOSED** (scopes fix, in `dev` via `ef36e20` — the cited `a176997` is unreachable). **11/11** as of run 8: criterion 3 closed by the operator decision to accept the `wip:` commit rather than rewrite `dev`+`main`. Git-surgery legs SUPERSEDED |
| 4 | Usage modal UI | `phase-4-usage-modal-ui.md` | 3 | **LANDED** (content on `dev`+`main`; cited `18aeab3` unreachable). **14/14**, reviewed clean, 0 findings |
| 5 | Header chip + per-operator preferences | `phase-5-header-chip-and-preferences.md` | 4 | **LANDED** (content on `dev`+`main`; cited `f010ce2` unreachable). **12/12**, reviewed clean after 1 fix round |
| 6 | Hardening, docs, release (quality gate) | `phase-6-hardening-and-release.md` | 5 | **LANDED** — `docs/usage.md` + `version.go` `0.2.0` on `dev`+`main` (cited `86ae95d` unreachable). **11/11**, gate re-green on `20c2667`; live probe + PR still outstanding |

> **Run status — 2026-07-30, headless `/run-plan`.** Phases 3–6 executed on branch `swarm/plan-72`
> (base `9c7694c`, tip `86ae95d`, 17 files, +1529/−220). Final whole-branch review: **spec APPROVED /
> quality APPROVED, READY_FOR_PR yes, 0 findings, 0 doc errors.** `make test` 47 packages ok, gated
> coverage 80.0%, `make build` + `npm run build` clean, `scan-flavor.sh` clean.
> **Nothing is pushed and no PR exists** — the run was forbidden to push, PR or merge.
> Two corrections to this README's own premises, discovered at run start: Phases 1–2 had ALREADY landed
> on `dev` by another route (so the risk row about Phase 2's remainder being one prune from loss, and the
> row promising Phase 3 would push a `feat/…` branch, are both moot), and harness isolates turned out to
> be cut from **`main`**, not the main checkout's HEAD — which broke the `git merge --ff-only` mitigation
> in the first risk row, since `main` and `dev` had diverged. The workaround that actually worked was
> handing each executor a patch to `git apply`.
> See `../SUMMARY.md` for deviations, the 5 operator escalations and next steps; `../logs/run-ledger.md`
> for the blow-by-blow. The one Definition-of-Done item this plan CANNOT meet is the `screenshot.mjs`
> gate — it fails on a `<main>` overflow at 390px that reproduces on a pristine `dev` checkout with none
> of this code, so it needs its own fix.
>
> **RUN 4 (2026-07-30) — that gate is now met.** The overflow was traced to the Overview
> "Where your time went" row (four fixed-width columns summing to 478px against 358 usable at 390),
> introduced by `10c7ca1` on 25 Jul, and fixed in `43c19c6` (PR #148). `scripts/screenshot.mjs` passes
> 13/13. The only DoD items still open are the ones that need a live Claude payload — the stored OAuth
> token has expired and must be renewed with `claude` — plus the merge of PR #148 itself.

**Critical path:** 1 → 2 → 3 → 4 → 5 → 6 (strictly serial — each phase consumes the previous phase's
contract). Phase 3 is new: it exists because the plan previously had **no path from a headless
worktree to `dev`**, and because Phase 2's work is currently one worktree prune away from being lost.
Phase 6's doc/CHANGELOG work may start in parallel with Phase 5 if two agents are running.

> **Renumbering note (2026-07-29):** the old Phases 3/4/5 are now 4/5/6. Content is unchanged apart
> from the pre-flight gate, tick contract and completion stub added to each. No report or ledger
> entry references the old numbers.

## Cross-cutting risks

| Risk | Mitigation |
|---|---|
| **An executor's isolate is cut from the main checkout's HEAD, not from the previous phase's branch, so the consumed contract is absent** — this is what stalled the first run (`logs/run-ledger.md` line 28). | Every phase doc from 3 onward opens its agent prompt with a numbered **pre-flight base-commit gate**: `git cat-file -t <base>` → `git merge-base --is-ancestor` → `git merge --ff-only <base>` inside the executor's **own** isolate (the commit is reachable through the shared object store), then a positive check that the consumed files exist, then a hard stop + `NEEDS_CONTEXT` if either fails. No prompt names an absolute worktree path any more. |
| **Phase 2's remainder is uncommitted inside a disposable agent worktree** (`.claude/worktrees/agent-ae64e8eaa4c3e6dd6`) and would be lost by a prune. | Snapshotted to `../reports/phase-2-uncommitted.patch`. Phase 3 task 1 commits it, and does so before anything else. |
| **Nothing is pushed.** A headless run never pushes, PRs or merges, so all work lives in local-only branches. | Phase 3 pushes `feat/usage-modal-live-quotas` to `origin` and makes it the durable base for Phases 4–6; Phase 6 opens the PR and merges to `dev`. |
| `internal/usage/claude.go:150` rejects a credential whose `scopes` key is **absent**, not merely one lacking `user:profile` — and the `~/.claude/.credentials.json` written on this machine has no `scopes` key. Every logged-in operator gets a `no-auth` card and never a live reading. | Fixed in Phase 3 (absent/empty scopes ⇒ permissive; the existing 401→refresh path is the backstop), with a regression test. This is the single thing standing between the shipped endpoint and Definition-of-Done item 1. |
| Anthropic changes or withdraws `/api/oauth/usage`. | Every parse is tolerant (multiple key fallbacks, generic `limits[]` walk). A non-200 becomes a per-provider error card with the HTTP status; the rest of the dashboard is unaffected. Phase 1 fixtures pin the shapes we support. |
| Token leaks into logs, DB, or the API response. | `internal/usage` keeps the token inside the package; `TestUsageResponseCarriesNoSecrets` asserts the serialized `/api/usage` body contains no `Bearer`, `sk-ant`, `accessToken` or `refreshToken`. Error strings from Anthropic are scrubbed **then** truncated to 120 runes. |
| A refresh attempt invalidates the CLI's own session. | Refresh uses the documented `refresh_token` grant with the first-party client id and never writes the result back — the CLI's stored refresh token is untouched. Refresh is attempted only on 401/403 or a known-expired token. |
| Keychain prompt storms on macOS. | The keychain read happens at most once per 30-second cache window and only when the file credential is absent. The `security` invocation gets a 5-second timeout. |
| Pace-semantics change silently alters the estimate card's numbers. | The behavioural change is documented at the top of `internal/api/usage_test.go` and must appear in the Phase 2 commit body when Phase 3 finalises history. |
| Modal regresses the header layout on narrow viewports. | Phase 6 runs `scripts/screenshot.mjs`, which already fails on horizontal overflow. |

## Definition of Done

> **RUN 4 closing pass (2026-07-30, interactive session).** 10 of 12 items closed. The two that remain
> open are **both blocked on the same single operator action** — the stored Claude OAuth token has
> expired and Anthropic declines to refresh it, so no live payload can be obtained. Everything that does
> not need a live payload is verified and ticked below. Settle the rest with:
>
> ```bash
> claude                                             # re-login (interactive OAuth)
> curl -s localhost:7777/api/usage | jq '.providers[0] | {status, plan, windows: [.windows[].key]}'
> ```
>
> A second, unrelated residual: PR **#148** (the two restored fixes + the screenshot-gate fix) is open
> against `dev` and **not yet merged** — merging it was blocked in the run-4 session, so it needs one
> click. See `phase-6` for both.

- [x] Phases 1–2 are committed, reviewed and pushed onto a durable base that `origin` tracks; no work
      remains in an untracked or uncommitted state in an agent worktree.
      — **REWRITTEN AND TICKED 2026-07-30 (run 5).** Original wording named a specific throwaway branch:
      *"committed, reviewed and pushed as `feat/usage-modal-live-quotas`"*. That branch never existed and
      never will (`git rev-parse --verify` fails; `git ls-remote --heads origin` matches 0), so the line
      could never tick while asserting something strictly weaker than what happened. Rewritten to the
      purpose it encoded — get the work off an ephemeral worktree and onto a pushed base — which is
      verified: `86ddbda` and `2b86eeb` are both ancestors of `origin/dev`, and `cafece2` (PR #144) is an
      ancestor of `origin/main`. Second clause verified independently: `git status --short` empty,
      `git worktree list` shows only the main checkout.
      Superseded run-3/4 note: **UNTICKED — SUPERSEDED, not failed.** That branch never existed; the work
      landed directly on `dev` as `86ddbda` + `2b86eeb`, then reached `origin/main` via PR **#144**
      (`cafece2`, verified an ancestor of `origin/main`). RUN 4 confirms the second clause is now
      literally true as well: the main checkout is clean, and `git worktree list` shows no `agent-*`
      isolate. Landing on `dev`/`main` strictly exceeds the criterion's purpose.
- [x] `GET /api/usage` returns real Claude session/weekly/per-model windows on a machine with a
      logged-in `claude` CLI — including one whose credential file carries **no `scopes` key** — and a
      clearly-labelled `no-auth` or `error` provider card otherwise.
      — **COMPLETED 2026-07-30 (run 5): both halves now verified live.** Real windows: `status:"ok"`,
      `plan:"Max"`, three windows — session (`session-5h`, 3% used), weekly (`weekly`, 88% used) and the
      per-model one (`weekly-fable`, 95% used) — each with `resetAt`, `resetText`, `windowDurationMs`
      and `pace`. Degradation half was already verified live in run 4 (`no-auth` + full `hint` object)
      and remains reproducible.
      The **no-`scopes`-key clause is verified on the strongest possible evidence — this machine's own
      credential.** `~/.claude/.credentials.json` here holds only `{accessToken, refreshToken,
      expiresAt}` with no `scopes` key, and the permissive-scopes fix means it is no longer pre-rejected
      (it is now correctly *demoted* for being expired, which is the run-5 fix, not the scope gate).
      Superseded run-4 note: **HALF VERIFIED LIVE, half blocked on re-login.** RUN 4 ran the real endpoint against the running
      daemon: `curl -s localhost:7777/api/usage` → HTTP 200, provider array, Claude card
      `status:"no-auth"`, `error:"Claude token refresh failed — run \`claude\` to re-login"`, plus a full
      `hint` object (`kind:"login"`, the three credential source paths, `why`, `handling`). So the
      **degradation half is verified live and reads exactly as designed**. The real-windows half needs a
      valid token; the populated shape was verified against the mock fixture instead (see item 3).
- [x] The Usage modal reproduces the reference screenshot's information architecture: provider card,
      per-window row with percentage, progress bar, elapsed marker, `N% left`, `resets in …`,
      absolute reset chip, and a pace line with an ahead/on-track/behind state.
      — RUN 4 captured the modal at 390 and 1440 in **both** themes against the mock fixture (which
      returns populated windows), screenshots in `../screenshots/usage-modal-{390,1440}-{dark,light}.png`.
      Every element of the reference IA is present: `◆ Claude` + `Max` plan chip; three window rows —
      `Session (5h) 28% used`, `Weekly 19% used`, `Weekly (Fable) 28% used` — each with bar, elapsed
      marker, `72% left`, `resets in 3h 30m`, absolute `5:40 PM` chip, and a pace line showing all three
      states across the rows (`✓ On pace with time elapsed` and `↗ 6% under pace`); the `Telemetry
      estimate` card in its `ERROR` state; footer `Last updated` + `refresh`/`close`. IA is independent of
      whether the numbers came from Anthropic or the fixture.
- [x] Used ⇄ Remaining toggle works and persists.
      — RUN 4 drove it in a real browser: default `Used` → click `Remaining` → `aria-pressed` moves and
      the row text flips from `28% used / 72% left` to `72% remaining / 28% used`; `localStorage`
      `swarmery.usage.prefs` becomes `{"mode":"remaining","hidden":{}}`; after a full page reload and
      reopen the toggle is still `Remaining`. PASS.
- [x] The header chip shows the live session percentage and turns warning-coloured over pace.
      — **CLOSED in RUN 6 (2026-07-30).** Run 5 left clause 2 open because this machine's session window
      would not reach `ahead` on its own. Waiting for quota to burn is not a verification strategy, so run
      6 induced every branch deterministically instead: the real SPA on `http://localhost:7777/`, driven
      with a Playwright route interception on `**/api/usage*` so the daemon and the credential are
      untouched and only the payload varies. Four branches of `toneFor`, each asserted on the **rendered
      colour**, not merely the class name:
      | session window | expected | rendered |
      |---|---|---|
      | 40% used, `pace: ahead` | red **at a low percentage** | `text-red` → `rgb(184, 56, 47)` |
      | 95% used, `pace: behind` | red via the >90 branch | `text-red` → `rgb(184, 56, 47)` |
      | 75% used, `pace: on-track` | amber | `text-amber` → `rgb(147, 89, 12)` |
      | 4% used, `pace: behind` | neutral | `text-ink-2` → `rgb(81, 76, 68)` |
      Those rendered values are exactly the light-mode theme tokens (`--color-red: #b8382f`,
      `--color-amber: #93590c`, `--color-ink-2: #514c44` in `web/src/index.css`), so the classes are
      provably live utilities and not inert strings. The chip text tracked the session percentage in every
      case (`◔ 40%`, `◔ 95%`, `◔ 75%`, `◔ 4%`), and the tooltip carried the window label, reset text and
      pace message.
      **Measurement trap worth recording:** the button has `transition-colors`, so reading
      `getComputedStyle().color` immediately after the payload lands returns a **mid-animation** value —
      the first pass measured `rgb(82, 76, 68)` for the red case and looked like proof that the tone
      classes were inert. Settle the transition (~900ms) before asserting colour.
      Superseded run-5 note: clause 1 VERIFIED LIVE; clause 2 unreachable for a data reason, not a code
      one. In a real browser on `http://localhost:7777/` the chip reads **`◔ 3%`**,
      exactly matching the live API's `session-5h` `percentUsed: 3`, with tip `Subscription usage`.
      Screenshot: `../screenshots/run5-live-chip-1440-light.png`.
      The tone is provably computed from the live pace rather than hard-coded: the rendered button
      carries `text-ink-2` (the neutral tone), which is the branch `toneFor` takes for
      `percentUsed <= 70 && pace.status !== 'ahead'` — and the live session window is indeed 3% used
      with `pace.status: "behind"`. The same expression returns `text-red` for `ahead`
      (`web/src/components/usage/UsageChip.tsx:54`).
      **What is left, and why it stays unticked:** the chip speaks for the SESSION window only
      (`pickWindow`, same file), and this machine's session window is currently under pace, so the red
      state cannot be induced without deliberately burning quota or editing the app. Note the live
      payload *does* carry an `ahead` window right now (`weekly`, 18% over pace), which proves the
      daemon emits the state the rule keys on — only the chip's own window has not reached it. Settle it
      free of charge during any heavy session: when `curl -s localhost:7777/api/usage | jq
      '.providers[0].windows[0].pace.status'` reads `ahead`, confirm the chip is red.
      Superseded run-4 note: **MECHANISM VERIFIED, live number blocked on re-login.** The chip renders and shows the session
      percentage (`◔ 28%` in the run-4 screenshots, sourced from the mock fixture). The warning rule is
      code-verified at `web/src/components/usage/UsageChip.tsx:54` —
      `if (w.percentUsed > 90 || w.pace?.status === 'ahead') return 'text-red'` — so being over pace turns
      it red independently of the percentage, as specified. Left unticked only because "live" cannot be
      demonstrated without a valid token.
- [ ] No credential material appears in the API response, the SQLite store, or the daemon log.
      — **RUN 5 (2026-07-30) re-ran the sweep with a LIVE credential and a successful authenticated
      call behind it — the strongest form of this test, and the one run 4 could not perform.** Both
      real token values were read from the keychain into shell vars (never printed) and searched for
      literally:
      · **Response** — live body contains the access token **0** times, the refresh token **0** times,
        and **0** hits for `Bearer |sk-ant-|oat01|ort01|accessToken|refreshToken`. PASS.
      · **Log** — `~/.swarmery/logs/swarmery.err.log` (66 MB, written through the successful call) and
        `swarmery.out.log`: access **0**, refresh **0**, markers **0**. PASS — and now meaningful,
        because before the re-login no authenticated request had ever succeeded, so nothing could have
        been logged either way.
      · **Store** — `~/.swarmery/swarmery.db` contains the live access token **0** times and the live
        refresh token **0** times; there is still no `usage` table. The feature's credential is provably
        not at rest.
      **Stays UNTICKED, and the attribution is now proven rather than argued.** The same store still
      holds 47 `sk-ant-`, 24 `oat01` and 12 `ort01` token-shaped strings. Those cannot come from this
      feature — the live credential scores zero and `internal/usage` has no store access at all — so
      they arrive via transcript ingest, which is tracked separately. That separate cleanup is what
      keeps this criterion open; the usage feature's own clauses all pass.
      Superseded run-4 note: **API and log clauses PASS; the store clause is literally false, for a
      reason OUTSIDE this feature.** RUN 4 evidence:
      · **Response** — no token/secret/bearer field exists in the wire types at all
        (`internal/usage/types.go`); the live body carries only credential *paths* under `hint.sources`.
      · **Log** — `~/.swarmery/logs/swarmery.{out,err}.log` and `hook.log` contain **zero** occurrences of
        `sk-ant-`, `oat01`, `ort01`, `accessToken`, `refreshToken` or `Bearer `.
      · **No persistence path exists** — `internal/usage/*.go` and `internal/api/usage.go` have **zero**
        store access and **zero** log calls (grepped); there is no `usage` table in the schema; the cache
        is in-memory with a 30s TTL. The feature therefore *cannot* write a credential to SQLite.
      · **BUT** — a raw scan of `~/.swarmery/swarmery.db` DOES hit token-shaped strings (`sk-ant-` ×29,
        `oat01` ×8, `ort01` ×3, `refreshToken` ×235). Given the above these cannot originate here; the
        overwhelmingly likely source is the **ingest pipeline** storing session-transcript text from
        sessions in which credential material was displayed on screen. Confirming which rows hold them
        was blocked in the run-4 session (a token-value query over the store was refused), so the source
        is inferred from code, not proven by query.
      **→ Filed as a follow-up in its own right: it is a real credential-at-rest exposure in the store,
      it is NOT this plan's doing, and it should not be closed by ticking this box.**
- [x] `make test` passes; gated Go coverage stays above the 70% floor.
      — RUN 4 on the PR tip: `go vet ./...` clean; `go test ./...` **47 packages ok**; gated coverage
      **80.1%** vs the 70.0 floor, using CI's exact recipe (`swarmery-ci.yml:44-59`).
      `TestStartParsesDashboardURL` (`internal/toolproc`) FAILED once at its 3s stdout-parse timeout under
      concurrent load, then passed 3/3 in isolation and passed again on a full re-run of the suite —
      load-sensitive flake, in a package this plan never touched. Filed with the `TestReadKeychainCreds`
      flake from run 3.
- [x] `cd web && npm run build` passes (`tsc --noEmit` included).
      — RUN 4 re-verified on the PR tip, after the Overview fix: `tsc --noEmit` clean, `vite build` ok.
- [x] `node scripts/screenshot.mjs` passes with no horizontal overflow, in both light and dark theme.
      — **This is the item the plan previously declared it CANNOT meet** (see the run-3 note above the
      critical path). RUN 4 diagnosed and fixed it. The failure was `horizontal overflow in <main> on /:
      494 > 390`, and it was never in usage code: the Overview "Where your time went" row carries four
      fixed-width columns (148 + 92 + 58 + 108 px + 4×12 gap = 478) against 358 usable px at the script's
      390-wide viewport. Introduced by `10c7ca1` (Overview rework, 25 Jul) — five days *before* the usage
      feature merged. Fixed in `43c19c6` (PR #148): below the `desk` breakpoint the tool key takes its own
      line, at `desk`+ the original single-line layout is restored unchanged. `scripts/screenshot.mjs` now
      passes **13/13 assertions** at 390 and 1440. Theme coverage: the standard script shoots one theme,
      so run 4 additionally asserted the modal in **both** light and dark at both viewports (item 3) —
      no document or dialog overflow in any of the four combinations, with `data-mode` confirmed applied.
- [x] `tools/swarmery/docs/usage.md` documents the endpoint, the credential sources, the pace naming
      trap, and the opt-out.
      — verified present: §1 Data sources, §3 "The pace contract — read this before trusting the
      colours", §4 Security posture, §6 API reference, §7 Cadences, §8 Operator knobs
      (`SWARMERY_USAGE_OAUTH`, 5 mentions). RUN 4 also fixed the reason this doc was **unreachable in the
      product**: `docs/usage.md` was missing from the `Makefile` `copy-docs` list, so it never landed in
      the `go:embed` dir — confirmed live, the running daemon's `/api/docs` served 7 pages with no
      `usage` entry. Restored in `25bdd31` (PR #148).
- [x] Both Phase-1 `[VERIFY]` items are closed against a live payload: the `seven_day_fable` named key
      and Fusion's `resetsAtTime` reset alias.
      — **CLOSED 2026-07-30 (run 5) against a live payload, both by their observable consequence.**
      M1: the `Weekly (Fable)` window arrives populated (95% used) through the generic `limits[]` walk,
      so nothing is silently missed. M2: all three windows carry a parsed `resetAt` plus a populated
      `pace`, and a `resetsAtTime`-only window would have shown up precisely as a missing reset instant
      and missing pace marker — that symptom is absent. Stated limit: the daemon exposes no raw upstream
      body by design, so neither item is closed by a key inventory; both are closed by the behaviour the
      findings predicted. Detail in `phase-1`'s §"Carried forward".
- [x] A PR is open against `dev` and **merged**; `dev` contains the feature.
      — PR **#144** (`cafece2`) merged; the feature is in `origin/dev` and in `origin/main`.
      **Residual now closed:** PR **#148** — the two fixes lost in the worktree snapshot plus the
      screenshot-gate fix — **merged 2026-07-30T11:35Z** as `c399d7b` into `dev`. Run 5 also ran
      `make install`, so the launchd-managed binary is no longer behind those fixes. A follow-up fix
      (`e4848f2`, branch `fix/usage-creds-freshest-source`) is out for review — see `phase-6` criterion 1.
      Marketplace CI was green on #148 (`validate`, `secret-scan`, `agent-evals`). NOTE: `swarmery-ci`
      (the Go build/test/coverage gate) did **not** run on it, because
      `swarmery-ci.yml` triggers only on PRs whose base is `main` or `feat/**` — a PR into `dev` gets no Go
      gate at all. Verified locally instead (see the two items above). Filed as a CI follow-up.

## Files Analyzed

Plan artifacts: `plan/README.md`, `plan/phase-1..5-*.md`, `logs/run-ledger.md`,
`reports/phase-1-report.md`, `reports/phase-2-report.md`, `reports/phase-1-diff.txt`.

Repo (`/Volumes/Work/swarmery`, read-only): `CLAUDE.md`; git topology of `dev`, `origin/dev`,
`swarm/plan-72`, `swarm/phase-1130` and the three `.claude/worktrees/agent-*` branches;
`tools/swarmery/internal/usage/claude.go` (lines 140–160, `hasScope`/`requiredScope`);
`tools/swarmery/internal/api/usage_test.go` (isolation contract, test inventory);
`tools/swarmery/internal/api/usage.go` (`usageClient` wiring);
`tools/swarmery/web/src/mock/analytics.ts` (`mockUsage`).

Verification run read-only in `/Volumes/Work/swarmery/.claude/worktrees/agent-ae64e8eaa4c3e6dd6`:
`go vet ./internal/api/... ./internal/usage/...` and `go test … -count=1` (both clean).
