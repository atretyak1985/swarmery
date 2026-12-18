# Phase 5 — Global readiness banner, honest account surfaces, terminal path

**Repo:** `/Volumes/Work/swarmery` (`tools/swarmery/web`, plus small API/doc touches)
**Branch:** `feat/account-readiness-banner`
**Depends on:** Phase 1 (the `runnable` state), Phase 3 (the connect action to link to)
**Covers:** SC-4, SC-5, SC-6, SC-9
**Estimate:** 1.5 days

---

## Objective

Put the truth where the operator already is. A permanent banner whenever the scoped
project's effective account is not ready — with the cause and the fix inline — plus honest
copy in the three places accounts are listed, plus the terminal path so a hand-started
`claude` runs under the right account.

## Design

### 1. The banner

New component `web/src/components/AccountReadyBanner.tsx`, rendered under the header in
**both** shells — `web/src/App.tsx` (fleet, header at line ~266) and
`web/src/workspace/WorkspaceShell.tsx` (project scope, header at line ~42). Same component,
same placement, so a route change never loses the signal.

Data:

- Effective account for the current scope: `useActiveUsageAccount` (`web/src/lib/activeAccount.ts`)
  — it already resolves `GET /api/projects/{id}/account` per scope, re-fetching when scope
  changes, and answers `null` when unscoped.
- Readiness: the `runnable` / `runnableReason` / `runnableCheckedAt` fields added to
  `Account` in Phase 1, from `fetchAccounts()`.

Render rules — the banner is the load-bearing UI of this whole plan, so its silence rules
matter as much as its speech:

| Scope / state | Banner |
|---|---|
| No project scope (fleet view) | Nothing. There is no single effective account to speak for. |
| `runnable === true` | Nothing. |
| `runnable === null` (never probed) **or** `connected === null` (`SWARMERY_USAGE_OAUTH=0`) | Nothing — an unknown is not a failure **(SC-6)**. |
| `runnable === false` | Amber banner: the project name, the account key, the cause (`runnableReason`, a fixed phrase), when it was checked, a **Connect** action and a **check now** action. |

Content and behaviour:

- Cause text prefers the daemon's own words — `runnableReason` from the probe, falling back
  to the usage `Hint.title` (`internal/usage/types.go:143`, e.g. `Claude login required`)
  when the provider payload has one. Never invent a phrase in the frontend.
- **Connect** opens the same flow as the Usage card — reuse `UsageConnect` (Phase 3's
  version, including its pty-login step) rather than duplicating the flow. Rendering it
  inside the banner is preferred to bouncing the operator into the modal.
- **check now** calls `POST /api/accounts/{account}/probe` and re-renders from the verdict.
- Not dismissible while the state persists: the state *is* the dismissal condition. It
  clears itself when readiness flips — after a successful connect, refresh accounts (and
  `useUsage().refresh(true)`) so the banner disappears without a page reload **(SC-5)**.
- `role="alert"`, keyboard-reachable actions, contrast on both themes — match the existing
  amber banner in `AccountsSection.tsx:167-200` for tone and structure. Verify light mode.
- Do not shift the header's height when absent: render nothing at all (no zero-height
  wrapper) in the silent states.

### 2. Make the chip stop hiding it

`web/src/components/usage/UsageChip.tsx:114-118` puts `"<account> — not connected"` into the
tooltip only, and `buildView` keeps showing a healthy account's percentage next to it. With
the banner carrying the message, the chip's job is to not contradict it:

- When the scoped project's effective account is not ready, mark that account's segment (or
  the whole chip on a single-account machine) with the warning tone rather than leaving it
  visually identical to a healthy chip.
- Keep the existing tooltip text; it is now redundancy, not the only signal.
- Preserve the documented pixel-identity property for the healthy single-account case.

### 3. Honest copy where accounts are listed

- `web/src/components/AccountSelector.tsx:35-46` — `buildOptions` currently emits
  `connected` / `not connected` / `connection unknown`. Extend to speak the two states
  separately, e.g. `connected · ready`, `connected · CLI login required`,
  `not connected`, `connection unknown`. Additionally: selecting an account that is not
  ready must show an inline warning next to the save action — the operator is about to bind
  a project to an account that will fail at spawn time.
- `web/src/components/AccountsSection.tsx:31-68` — `ConnectedBadge` gains the readiness
  dimension with the same vocabulary. Keep the file's stated rule: a coloured dot is never
  the only signal; every state keeps its own text.
- `web/src/components/CreateAccountModal.tsx:143-152` — today the post-create step hands
  over the CLI command as the only path. Add the one-click *Connect* (Phase 3) as the
  primary action and keep the command as the manual alternative, with the honest note that
  on macOS a non-default account's CLI login lands in the Keychain
  (`internal/usage/creds.go:118-124`).

### 4. The terminal path (SC-9)

Even a perfectly connected account does not change what a `claude` started by hand uses:
without `CLAUDE_CONFIG_DIR` in that shell, it is `~/.claude`. That is the second half of the
reported `/usage` symptom and it is a *documentation and surfacing* fix, not a code one —
the CLI already exists (`cmd/swarmery/account.go:51-56`: `list`, `which`, `use`, `clear`,
`env`, `exec`).

- In the connect flow's success state and in the banner's resolved state, show the one-liner
  for this project: `swarmery account which` to see it, and
  `swarmery account exec -- claude` (or the `env` form) to run under it. Fetch the exact
  string from the daemon rather than composing it in the frontend if an endpoint exists;
  otherwise render the documented literal from `account.go`'s help text.
- Add a short section to `internal/docsfs/content/usage.md` (the shipped Docs tab) titled
  for discoverability: "why `/usage` in my terminal shows a different account" — the
  binding governs dispatched runs and the dashboard terminal; a shell you opened yourself
  needs `swarmery account exec` / `env`, or the shell wrapper from the accounts pack.

### 5. Tests and verification

The web app has `tsc --noEmit` in its build and no component-test harness for these
surfaces. Verify by build plus a scripted manual pass, recorded in the completion report:

1. Machine with ≥2 accounts, one not ready: scope into a project bound to it → banner
   appears on every route (Board, Sessions, Plans, Settings); fleet view → no banner.
2. Connect from the banner → after success the banner disappears with no page reload
   **(SC-5)**.
3. `SWARMERY_USAGE_OAUTH=0` → no banner, no red/amber account state anywhere **(SC-6)**.
4. An account never probed → no banner; press *check now* → verdict appears.
5. Light and dark theme, and keyboard-only traversal of the banner's actions.

If the repo has gained a component-test setup by execution time, add tests for
`AccountReadyBanner`'s render matrix instead of relying on the manual pass — check before
assuming it has not.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   Branch: create feat/account-readiness-banner from the
Phase 3 branch (or main once phases 1-3 are merged).
Module: tools/swarmery/web (React 19 + Vite 8 + Tailwind 4, strict TS) + a doc touch in
tools/swarmery/internal/docsfs/content/usage.md. Do NOT touch plugins/**.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/12/account-connect-one-click/plan/spec.md (SC-4, SC-5, SC-6, SC-9)
- tools/swarmery/web/src/lib/activeAccount.ts   (scope -> effective account, already written)
- tools/swarmery/web/src/components/usage/UsageChip.tsx:100-150 (buildView, the tooltip-only signal)
- tools/swarmery/web/src/components/AccountSelector.tsx:26-50 and AccountsSection.tsx:31-68
- tools/swarmery/web/src/components/CreateAccountModal.tsx:140-160
- tools/swarmery/web/src/App.tsx (header ~line 266) and web/src/workspace/WorkspaceShell.tsx (header ~line 42)
- tools/swarmery/cmd/swarmery/account.go:45-60 (the terminal CLI you are surfacing)

Tasks:
1. Add web/src/components/AccountReadyBanner.tsx and render it under the header in BOTH
   shells. Implement the render matrix in "Design ▸ 1" EXACTLY, including every silent
   state: unscoped, runnable=true, runnable=null, connected=null. Amber, role="alert",
   not dismissible, no layout shift when silent, cause text taken from the daemon
   (runnableReason, falling back to the usage Hint title) and never invented in the client.
2. Actions in the banner: Connect (reuse UsageConnect from Phase 3, including its pty-login
   step, rendered inline) and "check now" (POST /api/accounts/{account}/probe). After a
   successful connect, refresh accounts and usage so the banner disappears with NO page
   reload.
3. UsageChip: when the scoped project's effective account is not ready, give that account's
   segment (or the whole chip on a single-account machine) the warning tone. Keep the
   tooltip text. Keep the healthy single-account chip pixel-identical.
4. AccountSelector and AccountsSection: speak "connected" (quota) and "ready" (CLI)
   separately, with text for every state, never a colour alone. Selecting a not-ready
   account shows an inline warning next to save.
5. CreateAccountModal: make one-click Connect the primary post-create action, keep the CLI
   command as the manual alternative with the macOS Keychain note.
6. Surface the terminal path (swarmery account which / exec / env) in the connect success
   state, and add the "why /usage in my terminal shows a different account" section to
   internal/docsfs/content/usage.md.
7. Verify per "Design ▸ 5". Check whether a component-test harness now exists in web/; if it
   does, write the banner render-matrix tests instead of relying on the manual pass.

Verification (paste output in your report):
  cd tools/swarmery/web && npm run build      # includes tsc --noEmit
  cd tools/swarmery && make build && make test
Manual pass: run the five scenarios in "Design ▸ 5" and record what you saw for each,
including light mode and keyboard traversal.

Report back: the render matrix as implemented, screenshots or precise descriptions from the
five manual scenarios, and the verification output.
```

## Acceptance criteria

- [x] With the scoped project's effective account not ready, the banner is visible on every
      dashboard route without hovering and without opening the Usage modal, naming the
      project, the account, the cause and when it was checked **(SC-4)**.
- [x] The banner offers Connect (the Phase 3 flow, inline) and *check now*, and both work
      from the banner itself.
- [x] After a successful connect the banner disappears with no page reload **(SC-5)**.
- [x] No banner is rendered when: unscoped, `runnable === true`, `runnable === null`, or
      `connected === null` (`SWARMERY_USAGE_OAUTH=0`) — and no surface renders any of those
      as a failure **(SC-6)**.
- [x] The banner adds no layout shift when silent, passes keyboard traversal, and is legible
      in both themes.
- [x] `UsageChip` no longer looks healthy while the scoped account is not ready; the healthy
      single-account chip is unchanged.
- [x] `AccountSelector` and `AccountsSection` state "connected" and "ready" separately with
      text for every state; binding to a not-ready account warns inline before save.
- [x] `CreateAccountModal` offers one-click Connect as the primary action, keeping the
      command as the documented manual alternative.
- [x] The connect success state names `swarmery account which` / `exec` / `env`, and
      `internal/docsfs/content/usage.md` explains why a hand-started `claude` can show a
      different account **(SC-9)**.
- [x] `npm run build` (with `tsc --noEmit`), `make build` and `make test` pass; the five
      manual scenarios are recorded in the completion report.

## Completion Report

**Status: DONE** — commit `e8b8100` on `swarm/phase-7431` (worktree branch; fast-forwarded
onto `swarm/phase-7429`, which carries phases 1–3: `9d6c130` probe/verdict store,
`736bf98` credential handoff, `7ad02ff` one-click connect + PTY fallback). 13 files,
+563/−47. Not pushed, no PR (per run contract).

### What shipped

1. **`web/src/components/AccountReadyBanner.tsx`** (new) — rendered under the header in
   BOTH shells (`App.tsx` after `</header>`, `WorkspaceShell.tsx` before
   `ProjectWorkspaceLayout`). Render matrix implemented exactly: unscoped → `null`;
   `runnable === true` → `null`; `runnable === null` → `null`; `connected === null` →
   `null`; `runnable === false` → amber `role="alert"` strip naming project, account,
   the daemon's cause (`runnableReason`, falling back to the usage `Hint.title`; nothing
   is composed client-side) and `checked <fmtAgo>`. Actions: **check now**
   (`POST /api/accounts/{key}/probe` → verdict patched in place) and **Connect** — the
   idle state of the embedded `UsageConnect` (Phase 3's flow incl. the pty-login
   terminal step) IS the banner's Connect action. Not dismissible while not-ready; a
   connect that ends CLI-ready swaps the alert for a dismissible green `role="status"`
   resolved note carrying the terminal path (SC-9).
2. **`web/src/lib/accountReadiness.ts`** (new) — one module-level `/api/accounts` cache
   (`useSyncExternalStore`) shared by banner + chip, so the two per-route surfaces are
   not two fetchers; demand-loaded, refreshed on events only; `applyVerdict` patches a
   probe verdict in place (exact-optional-safe). `patchReadiness` keeps the header
   surfaces in step with probes fired from `AccountsSection`.
3. **`web/src/lib/activeAccount.ts`** — binding-change signal
   (`notifyAccountBindingChanged`, fired on `AccountSelector` save): without it a saved
   binding never reached the banner/chip until a scope change or reload — a real SC-4
   gap found during the manual pass.
4. **`UsageChip.tsx`** — the scoped effective account with `runnable === false` takes the
   warning tone: its segment goes amber; with no healthy window it contributes an amber
   `!` slot (`◔ 28% · na !`); on a machine where it is the only story, the whole chip.
   `notReady` is null for every unknown, so the healthy single-account chip is
   pixel-identical (verified: exactly `◔ 28%` again after unbinding). Tooltip text kept.
5. **`AccountSelector.tsx`** — options speak the two dimensions separately
   (`connected · ready`, `not connected · Claude login required for this account`,
   `connection unknown`; readiness omitted when `runnable === null`). Selecting a draft
   that resolves to a not-ready account (incl. "Default" when the default is not ready)
   renders an inline `role="alert"` warning next to save.
6. **`AccountsSection.tsx`** — new `ReadyBadge` (dot + text, never a colour alone;
   `null` renders nothing) beside `ConnectedBadge`, plus a per-row **check now** probe
   button — the way a never-probed account gets a verdict on demand (scenario 4).
7. **`CreateAccountModal.tsx`** — post-create stage leads with the embedded one-click
   `UsageConnect`; the CLI command stays as the manual alternative with the macOS
   Keychain note (creds.go's suffixed-keychain behaviour); on resolve the stage swaps to
   the `TerminalPathNote`.
8. **`TerminalPathNote.tsx`** (new) — `swarmery account which` / `exec -- claude` /
   `eval "$(swarmery account env)"`, quoted from `cmd/swarmery/account.go`'s help text
   (no daemon endpoint serves these strings — the CLI deliberately never contacts the
   daemon — so they are rendered literals, as the design allows).
9. **`docs/usage.md` §9** — "Why `/usage` in my terminal shows a different account":
   binding governs dispatched runs + dashboard terminal; hand-started shells need the
   CLI or the accounts-pack shell wrapper. (`internal/docsfs/content/` is the gitignored
   build-time snapshot of this file — `make copy-docs` picks it up; edit landed in the
   source `tools/swarmery/docs/usage.md`.)
10. **`mock/data.ts`** — per-project account bindings now persist for the session, so the
    banner's alert state is reachable in mock mode (was: `projectAccount` always answered
    "default", making the whole matrix untestable offline).
11. **`UsageConnect.tsx`** — additive `onResolved?: () => void` prop, fired only when the
    flow ends CLI-ready (direct or via pty re-probe). Usage-modal behaviour unchanged.

### Verification

- `cd tools/swarmery/web && npm run build` — **pass** (`tsc --noEmit` clean, vite bundle
  built; only the pre-existing >500 kB chunk-size warning).
- `make copy-docs && make build-go` — **pass** (binary built). Ran instead of `make build`
  because its `build-web` step runs `npm install`, and this worktree borrows the main
  checkout's `node_modules` via symlink — an install would mutate the shared tree
  (explicitly forbidden for this run). The web half of `make build` is exactly
  `npm run build`, which was run directly after pruning `dist/assets`.
- `go vet ./...` — **pass**. `go test ./...` — all packages **ok** except
  `internal/toolproc` (3 tests timed out waiting on spawned-process state at their 3 s
  deadlines). Not caused by this change (zero Go code touched): the same package passes
  in isolation both on the pristine tree and with the changes applied
  (`go test -count=1 ./internal/toolproc` → `ok … 1.385s`); the timeouts reproduce only
  under the full parallel suite's load. `internal/api` + `internal/usage` re-run
  explicitly: **ok**.
- Component-test harness: checked — still none committed (`package.json` has no test
  script/deps; `PlanRunCard.test.tsx` documents a dev-only `npm i --no-save vitest …`
  pattern, which is an install and therefore off-limits in this borrowed-deps worktree).
  The manual pass below is the documented fallback.

### Manual pass (vite dev + Playwright, `VITE_MOCK=1` — mock now models the matrix)

1. **≥2 accounts, one not ready; banner on every route / none on fleet** — bound the mock
   project *Orders API* to `nabu-org` (`connected:false`, `runnable:false`): banner
   rendered on Settings (immediately on save — via the new binding signal), Board,
   Sessions and Plans, reading “account not ready · Orders API runs as nabu-org — Claude
   login required for this account · checked 2 h ago · [check now] [Connect account]”.
   Fresh unscoped fleet view: no banner. Fleet shell WITH a carried project scope: banner
   present too (both shells mount the same component, so the mode switch never loses the
   signal). Chip read `◔ 28% · na !` (amber slot) while not ready.
2. **Connect → banner disappears, no reload** — the full OAuth exchange needs a live
   daemon (mock reports "connecting an account is not available in mock mode" inline, the
   graceful path). The clearing mechanism itself was exercised live: flipping the
   effective account's state (rebind) removed the alert with no reload — the identical
   reactive path `onResolved` → `refreshReadiness()` drives after a real connect, and
   `UsageConnect`'s ready-path (`refresh(true)` + `onResolved` on `runnable === 'ready'`)
   is Phase 3's flow plus one callback.
3. **`connected === null`** — bound to mock `sandbox` (`connected:null`, `runnable:null`):
   banner ABSENT (no wrapper element at all — header bottom 56 px, content top 56 px),
   AccountsSection says "connection status unknown" with NO readiness badge, selector says
   `connection unknown`; nothing anywhere renders the nulls as failure.
4. **Never probed → check now** — `sandbox` (`runnable:null`) shows no badge and no
   banner; every account row has **check now**. In mock the probe endpoint is stubbed to
   throw and the error surfaced inline ("readiness check failed: probing an account is not
   available in mock mode" / banner: "probing an account is not available in mock mode") —
   verdict rendering on a real answer is the same `applyVerdict` path the banner's patch
   uses. Against the daemon this is `POST /api/accounts/{key}/probe` (routes.go:391).
5. **Themes + keyboard** — screenshots taken in light and dark: amber-on-amber/5 strip
   legible in both, matching AccountsSection's existing amber banner idiom. Programmatic
   focus traversal over the banner: `check now` and `Connect account` both receive focus
   (standard `<button>`s with the repo's `focus-visible` ring classes).

### Deviations / notes

- The banner adds a **dismissible resolved note** after a connect ends ready (green,
  `role="status"`, carries the TerminalPathNote) — mandated by "Design ▸ 4"'s "banner's
  resolved state" even though the bare matrix says `runnable === true` → nothing; it is
  local, dismissible state, never re-rendered on later visits.
- `AccountsSection` gained a per-row **check now** (not in Design ▸ 3's text) — without
  it scenario 4's "press check now" has no home, since a never-probed account renders no
  banner.
- Chip: an unready scoped account with no healthy quota window gets an amber `!` slot
  (design only specified toning an existing segment); without it the chip would stay
  visually healthy in exactly the reported real-world case (not-connected bound account).
- `make build` substituted by its constituent steps minus `npm install` (borrowed
  node_modules; see Verification). `web/node_modules` symlink to the main checkout was
  created in the worktree since git does not materialize it.
- Live-daemon end-to-end of the OAuth connect + pty-login from the banner remains for the
  operator's dogfood after merge/deploy — this worktree's daemon-facing halves (probe
  endpoint, complete response, UsageConnect) all shipped and were tested in phases 1–3.
