# Phase 5 — Header chip + per-operator preferences

Status: **LANDED** — 12/12 criteria ticked, reviewed clean after one fix round (spec APPROVED / quality
APPROVED, 0 remaining findings), browser-verified by instrumented Playwright probes. Round-1 review
caught a real defect the headless executor could not see: opening the modal only re-armed the poll
interval without fetching, so the panel could show ~120s-old data. Fixed with a staleness-gated on-open
fetch (5s freshness skip) and measured: +1 fetch when stale within 3ms of the click, +0 when fresh, 0 on
close, single poller preserved.
**LANDED** — 12/12 criteria ticked (the header previously read 11/12; the last one has since been ticked
in the body). The chip and the preference layer are live on `origin/dev` **and `origin/main`**:
`components/usage/UsageChip.tsx` and `lib/usagePrefs.ts` are both present on the tip.
**Landing caveat — read before citing a sha.** `f010ce2`, the commit this doc's report names, is an
**unreachable git object** (`git branch -a --contains f010ce2` is empty; an ancestor of neither `dev` nor
`main`). The work reached `dev` re-committed inside the operator's `ef36e20` and was advanced by
`fbb2de3`. The code is landed; the cited commit is not the vehicle.
*(Status header refreshed 2026-07-30, run 6.)*

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (`tools/swarmery/web`) |
| **Branch** | `feat/usage-modal-live-quotas` — fast-forward to it; never assume you are already on it |
| **Depends on** | Phase 4 (Usage modal) |
| **Blocks** | Phase 6 (quality gate) |
| **Estimate** | ~3h — MEDIUM confidence. Basis: analogous to the existing `lib/notifications.ts` prefs module and `lib/theme.tsx` context. |

> **Tooltip convention (changed under this plan's feet).** `dev`'s tip commit `8194097` replaced every
> native `title=` tooltip with a themed layer: the attribute is now `data-tip="…"` (optional
> `data-tip-place`), drawn by the global `TooltipLayer` in `web/src/main.tsx`
> (`web/src/components/Tooltip.tsx`). **Every `title=` in this doc's original chip design has been
> rewritten to `data-tip=` below** — a native `title` would reintroduce exactly what that commit removed.

> **Pace semantics** are fixed by the plan README's pace contract: delta = `percentUsed − percentElapsed`,
> ±5-point dead band, **`ahead` = over-pace = red**, `behind` = under-pace = green. Do not invert.

## Objective

Turn the plain `usage` button into a **live compact chip** showing the session-window percentage with
a state colour, and persist the modal's per-operator preferences (view mode, hidden windows) in
`localStorage` so they survive reloads.

## Design

### Shared data source

The chip and the modal must not poll independently — two 30-second timers against the same endpoint
would double the Anthropic call rate. Introduce a single hook:

```
web/src/lib/usageData.tsx     # UsageProvider (context) + useUsage()
```

```ts
interface UsageState {
  providers: UsageProvider[];   // from api/types
  error: string | null;
  loading: boolean;
  lastUpdated: number | null;   // epoch ms
  refresh: (fresh?: boolean) => Promise<void>;
}
```

Naming caution: the API type `UsageProvider` (a provider card) and a React context provider are
different things — name the context component `UsageDataProvider` to avoid the collision.

Polling policy (deliberately cheaper than Fusion, which only polls while its modal is open):

- Poll every **120 s** while the chip is mounted, so the chip stays meaningful without the modal.
- Poll every **30 s** while the modal is open (`setOpen` bumps the interval).
- Pause polling entirely when `document.visibilityState === 'hidden'`; refetch once on the
  `visibilitychange` back to visible if the data is older than the current interval.
- `refresh(true)` (the modal's Refresh button) appends `?fresh=1` and bypasses the daemon cache.

Mount `<UsageDataProvider>` once, high enough to cover both shells — `web/src/App.tsx` around the
existing top-level providers.

### The chip — `web/src/components/usage/UsageChip.tsx`

Replaces the plain `usage` button placed by Phase 3 in `App.tsx` and `WorkspaceShell.tsx`.

- Source window: the first window of the first `status === 'ok'` provider whose `key` starts with
  `session`; fall back to that provider's first window; fall back to no percentage.
- Rendering: `◔ 28%` in the existing header button style
  (`rounded-lg border border-line bg-surface px-2.5 py-1 font-mono text-[11px]`), matching
  `ThemeToggle` and the old `UsagePopover` trigger so the header chrome does not shift.
- Colour: the glyph and the percentage take `text-red` when `percentUsed > 90` **or** the window's
  pace status is `ahead`; `text-amber` when `percentUsed > 70`; otherwise `text-ink-2`.
- Degraded states: no data yet → `◔ usage` (no percentage, no colour); every provider `no-auth` →
  `◔ usage` with `data-tip="Claude usage unavailable — run \`claude\` to log in"`; a fetch error →
  `◔ usage` in `text-ink-dim`.
- `aria-label="Subscription usage"`, `aria-haspopup="dialog"`, `aria-expanded={open}`, and a `data-tip`
  carrying the full label + percentage + reset text so hover gives the detail without opening.
  (`data-tip`, **not** `title` — see the tooltip note at the top of this doc. The themed layer already
  wires `aria-describedby`, so the accessible name still comes from `aria-label`.)
- The chip owns `open` state and renders `<UsageModal open={open} onClose={…} anchorRef={…} />`.

### Preferences — `web/src/lib/usagePrefs.ts`

Follow the existing pattern in `web/src/lib/notifications.ts` (a small module with a typed
read/write pair over one `localStorage` key, every access wrapped in `try/catch`).

```ts
const KEY = 'swarmery.usage.prefs';

interface UsagePrefs {
  mode: 'used' | 'remaining';
  /** Hidden window keys, per provider name. */
  hidden: Record<string, string[]>;
}
```

- Preferences are **global**, not per-project — quota is an account-level fact, and swarmery's
  `lastProject.ts` is the only precedent for scoped storage. Do not port Fusion's project-scoped
  `getScopedItem`.
- Hide keys use the server-supplied `window.key` (stable across refreshes), **not** the label — this
  avoids the label-versus-index migration mess Fusion carries in
  `UsageIndicator.tsx:184-243` (`getWindowIdentity`, `matchesHiddenWindowEntry`).
- Malformed or absent stored JSON returns the default `{ mode: 'used', hidden: {} }` — never throws.
- A hidden key with no matching live window is dropped silently on read, so the
  `show hidden (N)` count never counts ghosts.

Wire the prefs into `UsageModal`: initial `mode` and `hidden` come from `readUsagePrefs()`; every
toggle writes back immediately.

**Not ported:** Fusion's resizable-popover size persistence (`kb-usage-modal-size`) and its provider
drag-order persistence (`kb-usage-provider-order`). The modal has a fixed width and at most two
providers; both features are cost without benefit here. Record the omission in a comment.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   Branch: feat/usage-modal-live-quotas (Phases 1-3 merged)
Web commands run from /Volumes/Work/swarmery/tools/swarmery/web.

Read first:
  - tools/swarmery/web/src/components/usage/ (the Phase 3 modal you are extending)
  - tools/swarmery/web/src/lib/notifications.ts (the localStorage-prefs pattern to follow)
  - tools/swarmery/web/src/lib/theme.tsx and notifyPrefsContext.tsx (the context pattern to follow)
  - tools/swarmery/web/src/components/ThemeToggle.tsx (header button styling to match)
  - tools/swarmery/web/src/App.tsx (header region ~line 270 and the top-level provider stack)
  - tools/swarmery/web/src/workspace/WorkspaceShell.tsx (~line 41)
  - /Volumes/Work/Fusion/packages/dashboard/app/hooks/useUsageData.ts (reference polling hook)

Task: implement the shared usage-data context, the header chip, and localStorage preferences per
<workspace>/2026/07/28/usage-modal-live-quotas/plan/phase-4-header-chip-and-preferences.md.

Numbered tasks:
 1. web/src/lib/usageData.tsx — UsageDataProvider + useUsage(). Single shared fetch; 120s interval
    while mounted, 30s while the modal is open, paused while the tab is hidden with a catch-up fetch
    on return; refresh(fresh) for the modal's Refresh button. Abort in-flight requests on unmount.
 2. web/src/lib/usagePrefs.ts — typed read/write over the 'swarmery.usage.prefs' localStorage key
    ({mode, hidden}), defaulting safely on malformed JSON, dropping hidden keys that no longer match
    a live window.
 3. web/src/components/usage/UsageChip.tsx — the live header chip per the plan doc (session-window
    percentage, state colouring, degraded states, a11y attributes, owns the modal open state).
 4. Refactor UsageModal to consume useUsage() instead of fetching directly, and to initialise
    mode/hidden from usagePrefs and write back on every toggle.
 5. Mount UsageDataProvider once in App.tsx and replace the Phase 3 plain buttons in both App.tsx and
    WorkspaceShell.tsx with <UsageChip />.

Hard constraints:
 - Exactly one poller for the whole app — verify in the network panel that opening the modal does not
   produce two concurrent /api/usage request streams.
 - Name the React context component UsageDataProvider; UsageProvider is already an API type.
 - No new npm dependency. Theme tokens only, no hard-coded hex.
 - Every localStorage access is wrapped in try/catch (private-browsing safety), matching
   web/src/lib/notifications.ts.
 - Header height and horizontal layout must not shift versus the pre-change header.

Verify (all must pass):
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && VITE_MOCK=1 npm run dev  +  node scripts/screenshot.mjs

Report back: a network-panel note proving a single poll stream, and the chip's rendered text in each
of these states — ok / over-pace / no-auth / fetch error.
```

## Acceptance criteria

> **Reading of criteria 6 and 7 (`title` → `data-tip`).** Per this doc's own tooltip note, every
> hover-text attribute in the chip design is `data-tip=`, drawn by the global `TooltipLayer`. Criteria 6
> and 7 still say `title` — leftovers from before that rewrite. They are implemented and read as
> `data-tip`; a native `title` would reintroduce exactly what dev's commit `8194097` removed.

> **Headless executor.** The implementing agent had no browser and no human, so the observable-only
> criteria below are marked `DEFERRED (headless — controller will probe)`. Nothing is ticked on intent.

- [x] `web/src/lib/usageData.tsx` and `web/src/lib/usagePrefs.ts` exist; `UsageModal` no longer
      fetches directly.
      Verified: both files on disk; `grep -n "fetchUsage\|UsageResp" components/usage/UsageModal.tsx`
      → no matches; the modal reads `useUsage()`. `npm run build` resolves all imports.
- [x] Exactly one `/api/usage` poll stream exists app-wide; opening the modal changes the cadence
      from 120 s to 30 s rather than adding a second poller (verified in the network panel).
      OBSERVED — the network panel is inapplicable here (mock mode issues no HTTP for usage at all), so
      the probe instrumented `window.setInterval`/`clearInterval` and attributed every timer by creation
      stack. Measured across two independent runs: modal CLOSED → exactly one `usageData.tsx` timer at
      **120000ms**; modal OPEN → that timer **CLEARED** and exactly one at **30000ms** active (never both
      at once); CLOSED again → back to a single 120000ms. Not additive. `UsageModal.tsx`'s own 30000ms
      timer is a display-only `setNow` clock, distinguished by stack frame, and issues no fetch.
      StrictMode's double-mount appeared as a create→clear pair, netting to one live poller.
- [x] Polling stops while the tab is hidden and performs one catch-up fetch on return.
      OBSERVED, both branches, with the modal open: short absence (~1 s) → the 30000ms timer was cleared
      while hidden (zero active usage timers) and on return the fetch counter stayed at 1 — correctly NO
      catch-up, because the snapshot was younger than the cadence. Long absence (**34 s**) → timer
      cleared, and on return the counter went **1 → 2, exactly one catch-up**, plus exactly one new
      30000ms timer.
- [x] The chip shows the live session percentage, e.g. `◔ 28%`, and updates after a refresh.
      OBSERVED — the chip renders `◔ 28%` from the `session-5h` window and re-renders to `◔ 75%` / `◔ 95%`
      when the fixture is varied. Evidence: `screenshots/03-phase5-default-chip.png`.
- [x] The chip is `text-red` when the session window is over 90% used or its pace status is `ahead`,
      `text-amber` over 70%, otherwise `text-ink-2`.
      OBSERVED for all four branches, and the controller verified the critical one BY EYE rather than
      trusting the report: 28% → `text-ink-2`; 75% → `text-amber`; 95% → `text-red`; and — the case that
      proves the rule is a genuine OR rather than just a threshold — `percentUsed` left at **28** with
      `pace.status: 'ahead'` → the chip reads `◔ 28%` in **`text-red`**. The controller opened
      `screenshots/03-phase5-red-by-pace-chipcrop.png` and confirms a red `◔ 28%` at only 28% used.
      Thresholds match `UsageWindowRow`'s `fillClass` exactly, so chip and bar cannot disagree.
- [x] With no credentials the chip reads `◔ usage` with an actionable `data-tip`, and the modal shows
      the `no-auth` card.
      OBSERVED — with every provider forced to `status:'no-auth'` the chip reads `◔ usage` (no
      percentage) with `data-tip` exactly `` Claude usage unavailable — run `claude` to log in ``.
      Evidence: `screenshots/03-phase5-no-auth.png`. The tip deliberately requires ALL providers to be
      no-auth, which matches production: the daemon omits the estimate card when `SWARMERY_USAGE_LIMITS`
      is unset, so a logged-out operator has exactly one provider. The fetch-error branch was induced
      separately and renders `◔ usage` in `text-ink-dim`.
- [x] The chip's `data-tip` carries the window label, percentage and reset text.
      OBSERVED verbatim: `Session (5h) — 28% used · resets in 3h 30m · On pace with time elapsed` — all
      three required parts present. `aria-haspopup="dialog"` is set and `aria-expanded` tracks
      false→true→false across open and Escape; the accessible name still comes from `aria-label`.
- [x] Switching to Remaining, reloading the page, and reopening the modal preserves Remaining.
      OBSERVED **including the reload leg** — after clicking `Remaining`, storage held verbatim
      `{"mode":"remaining","hidden":{}}`; after a FULL page reload and reopening the modal, `Remaining`
      was still `aria-pressed="true"`.
- [x] Hiding a window, reloading, and reopening keeps it hidden, with `show hidden (1)` offered.
      OBSERVED **including the reload leg** — after hiding Session, storage held verbatim
      `{"mode":"used","hidden":{"Claude":["session-5h"]}}`: keyed by the server window **key**
      `session-5h`, NOT the label `Session (5h)` and NOT an index — exactly the label-versus-index
      migration trap the Design set out to avoid. The row collapsed, `show hidden (1)` appeared, and
      after a full reload and reopen the row was still hidden with `show hidden (1)` still offered.
- [x] Clearing `localStorage` restores the defaults with no console error; setting
      `swarmery.usage.prefs` to `"{{{"` also degrades to defaults with no throw.
      Verified by executing the REAL module (tsc-transpiled `lib/usagePrefs.ts`, not a copy) under a
      stubbed `localStorage`: 22/22 checks pass, including cleared-key → defaults, `"{{{"` → defaults,
      and the hostile payloads `null` / `[1,2]` / `"a string"` / `42` / `{"mode":"sideways"}` /
      `{"hidden":7}` / `""`. Also covers the private-browsing case where the storage accessors THROW.
      The module contains no `console` call, so "no console error" holds by construction.
- [x] Header layout is pixel-identical to the pre-change header apart from the chip content
      (compare `scripts/screenshot.mjs` output before/after).
      OBSERVED, by a SUBSTITUTED METHOD — stated plainly because the criterion's own method is
      unavailable: `scripts/screenshot.mjs` cannot produce a before/after comparison, since it dies on
      its first route from a pre-existing `dev` overflow (see the criterion below). Instead the probe
      measured geometry directly, which is stronger than a pixel diff for this question because it
      isolates layout from unrelated page churn:
        fleet shell `/`      → `<header>` box x=0 y=0 w=1440 h=56, computed height 56px;
                               chip box x=1279.3 y=14.3 w=55 h=26.5
        workspace shell      → chip present, box **identical** (x=1279.3 y=14.3 w=55 h=26.5);
                               header box identical, computed height 56px
      Header height is the same 56px in BOTH shells, and the chip is vertically centred with equal
      14.25px slack. Corroborated in code by the reviewer: every box-affecting class is byte-identical to
      the button it replaced (`rounded-lg border border-line bg-surface px-2.5 py-1 font-mono
      text-[11px] font-semibold`); the only additions are `tabular-nums` (numeral kerning, non-box) and
      the dynamic tone colour. Evidence: `screenshots/03-phase5-header-1440.png`,
      `screenshots/03-phase5-workspace.png`.
- [x] `npm run build` passes; `node scripts/screenshot.mjs` reports no overflow.
      — **BOTH LEGS CLOSED in RUN 4 (2026-07-30).** Build leg re-verified on PR #148's tip: `tsc --noEmit`
      + `vite build` clean. Screenshot leg now runs and passes **13/13 assertions** at 390 and 1440, after
      `43c19c6` fixed the pre-existing Overview overflow that had been blocking it (see
      `phase-4`/`phase-6` for the diagnosis). Run 4 also re-ran the toggle behaviour this phase owns in a
      real browser: `Used` → `Remaining` flips both the bars and the header/footer text, persists to
      `localStorage` `swarmery.usage.prefs` as `{"mode":"remaining","hidden":{}}`, and survives a full
      reload. The chip's warning rule is code-verified at `UsageChip.tsx:54`
      (`percentUsed > 90 || pace.status === 'ahead'` → `text-red`).
      Superseded run-2/3 note: Build leg PASSES (`tsc --noEmit` + `vite build`, "✓ built in 247ms"). Screenshot leg NOT RUN:
      `scripts/screenshot.mjs` fails on its FIRST route from a horizontal overflow in `<main>` at
      390 px (494 > 390) that reproduces on `dev` WITHOUT any of this plan's code — a pre-existing
      breakage, out of scope for this phase.
      — CONTROLLER CONFIRMATION: the build leg was re-run independently on the RECONCILED tree (not the
      executor's isolate) after the review fix landed — `tsc --noEmit` + `vite build` green, and
      `package.json`/`package-lock.json` untouched, so no dependency crept in. The screenshot leg's
      failure was reproduced by the controller on a pristine worktree at `9c7694c` with none of this
      plan's code, so it is attributed to `dev`, not to Phase 5. Left UNTICKED because the criterion
      conjoins the two clauses and one genuinely fails; ESCALATED to the operator as a pre-existing
      breakage that also blocks the plan's Definition-of-Done screenshot item.
      — RUN 3 (2026-07-30), on the landed `dev` tip: build leg re-verified GREEN (`npm run build` =
      `tsc --noEmit` + `vite build`, exit 0). Screenshot leg re-run and still failing, now diagnosed to
      the exact element — `web/src/pages/Overview.tsx:425`, a `w-[108px] shrink-0` column in an
      approvals row (full mechanism in `phase-6-hardening-and-release.md` under the same criterion).
      Confirms the run-2 attribution: the defect is in a file no phase of this plan touches. Criterion
      stays UNTICKED because it conjoins both clauses and the second is genuinely, if not our own, broken.

## Completion Report

Status: Implemented, verification partially deferred (headless executor)
Completed by: @implementation-agent
Date: 2026-07-30
Commit: not committed by executor (controller owns commits)

Base: Phase 4 was NOT reachable from the isolate's base, so
`reports/phases-3-4-cumulative.patch` was applied unstaged; all 9 expected paths confirmed.

Changes made:
- `web/src/lib/usageData.tsx` (new, 174 lines): `UsageDataProvider` + `useUsage()` — the app's single
  `/api/usage` poller. 120 s mounted / 30 s with the modal open / paused while hidden with one
  catch-up fetch on return; `refresh(true)` → `?fresh=1`.
- `web/src/lib/usagePrefs.ts` (new, 117 lines): typed read/write over `swarmery.usage.prefs`
  (`{mode, hidden}`), every access try/caught, plus `pruneHiddenPrefs()` for ghost keys.
- `web/src/components/usage/UsageChip.tsx` (new, 128 lines): the live header chip; owns the modal's
  `open` state and registers it to bump the shared cadence.
- `web/src/components/usage/UsageModal.tsx` (+89/−73): consumes `useUsage()` instead of fetching;
  `mode`/`hidden` now come from and write back to `usagePrefs`; `hidden` is per provider name.
- `web/src/main.tsx` (+13/−2): mounts `UsageDataProvider` once in `RootProviders`.
- `web/src/App.tsx` (+2/−2), `web/src/workspace/WorkspaceShell.tsx` (+2/−2): both header slots
  collapse to `<UsageChip />`.

Verification:
- `npm run build` (`tsc --noEmit` + `vite build`) PASSES. `tsconfig` has `strict`,
  `noUnusedLocals`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes` all on.
- `package.json` / `package-lock.json` diff is EMPTY (`npm ci` was needed; the lockfile is untouched).
- No `any`, no native `title=`, no hard-coded hex in the new/changed files.
- 22/22 headless contract checks pass against the real transpiled `usagePrefs.ts`.
- NOT run: `scripts/screenshot.mjs` (pre-existing 390 px overflow on the first route, present on
  `dev` without this code) and every browser-observable criterion.

Issues / deviations:
1. **`UsageDataProvider` mounted in `main.tsx`, not `App.tsx`** (the Design said App.tsx). App.tsx is
   NOT high enough: `App` and `WorkspaceShell` are SIBLING routes under `RootProviders`, so an
   App.tsx mount would leave the workspace chip with no poller and re-poll on every mode switch.
   `RootProviders` is the documented shared-provider seam and satisfies the Design's stated intent
   ("once, high enough to cover both shells").
2. **Automatic polls send no `?fresh=1`.** Phase 4's modal polled with `fresh=true` every 30 s,
   bypassing the daemon cache and so hitting Anthropic every 30 s. Only the explicit Refresh button
   is `fresh` now, per the Design's "`refresh(true)` (the modal's Refresh button) … bypasses the
   daemon cache".
3. **No on-open fetch.** Phase 4 fetched on open (skipping a <5 s-old payload). The cadence policy
   replaces it: opening restarts the timer at 30 s. Removed rather than kept, so the "one poll
   stream" probe has no confounding request at open.
4. **`UsageState` carries `setModalOpen`** beyond the Design's interface — the Design says "`setOpen`
   bumps the interval" without saying how. Reference-counted, so StrictMode's double mount nets out.
5. **No `AbortController`.** The Design asked to abort in flight on unmount, but `api.ts`'s shared
   `get()` takes no signal and widening it is outside this phase's file list. Used the
   alive+sequence guard instead (Phase 4's own idiom): externally equivalent — no state write after
   unmount, no stale response clobbering a newer one.
6. **No `anchorRef` prop** on `UsageModal`, contrary to the Design's sketch: Phase 4 anchors the
   popover with CSS inside a `relative` wrapper, which the chip now provides.
7. Criteria 6/7 implemented as `data-tip`, not `title` — see the note above the criteria.
8. Fusion's resizable-size and provider drag-order persistence deliberately NOT ported; the omission
   is recorded in a comment at the top of `usagePrefs.ts`.

Next step ready: Yes — pending the controller's Playwright probe of the 10 deferred criteria.
