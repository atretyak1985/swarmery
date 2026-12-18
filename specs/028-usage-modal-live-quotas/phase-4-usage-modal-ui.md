# Phase 4 — Usage modal UI

Status: **LANDED** — 14/14 criteria ticked, reviewed clean (spec APPROVED / quality APPROVED, 0 findings),
browser-verified by an automated Playwright probe. No contract violations found — pace semantics verified
non-inverted. This phase's UI is live on `origin/dev` **and `origin/main`**: `components/usage/UsageChip.tsx`,
`UsageModal.tsx`, `UsageProviderCard.tsx`, `UsageSetupHint.tsx`, `UsageWindowRow.tsx`, `format.ts`,
`lib/usageData.tsx`, `lib/usagePrefs.ts` are all present and `web/src/components/UsagePopover.tsx` is
deleted, as designed.
**Landing caveat — read before citing a sha.** The commit this doc's report names, `18aeab3`, is an
**unreachable git object**: `git branch -a --contains 18aeab3` is empty and it is an ancestor of neither
`dev` nor `main`. The work reached `dev` re-committed inside the operator's `ef36e20`
(*wip(swarmery): usage modal with live Anthropic quotas — preserved from an agent worktree*) and was
advanced further by `fbb2de3`. The code is landed; the cited commit is not the vehicle.
*(Status header refreshed 2026-07-30, run 6 — the previous header said 12/14 while the body is now fully
ticked, and claimed completion without recording where the code actually went.)*

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (`tools/swarmery/web`) |
| **Branch** | `feat/usage-modal-live-quotas` — created and pushed by Phase 3; fast-forward to it, never assume you are already on it |
| **Depends on** | Phase 3 (consolidated + pushed base carrying Phases 1–2) |
| **Blocks** | Phase 5 (the chip replaces this phase's plain button) |
| **Estimate** | ~5h — MEDIUM confidence. Basis: analogous to existing modal work (`AttachModal.tsx`, `ProjectPlugins.tsx`), scaled by four new files. `[LOW-CONFIDENCE]` on the screenshot/theme leg. |

> **Tooltip convention (changed under this plan's feet).** `dev`'s tip commit `8194097` replaced every
> native `title=` tooltip with a themed layer: the attribute is now `data-tip="…"` (optional
> `data-tip-place`), drawn by the global `TooltipLayer` mounted in `web/src/main.tsx`
> (`web/src/components/Tooltip.tsx`). Use `data-tip`, never `title`, for hover text. `title` stays
> legitimate only as a component *prop* name.

> **Pace semantics** are fixed by the plan README's pace contract: delta = `percentUsed − percentElapsed`,
> ±5-point dead band, **`ahead` = over-pace = red**, `behind` = under-pace = green, `on-track` = green.
> Do not re-derive them and do not invert the colours.

## Objective

Build the Usage modal: provider cards, per-window rows with a progress bar and an elapsed-time pace
marker, a Used ⇄ Remaining toggle, "resets in …" plus the absolute reset instant, pace lines, error
and skeleton states, and a footer with last-updated + Refresh + Close. Wire it into both shells and
delete `UsagePopover.tsx`.

## Design

### Reference layout

Reproduce the information architecture of the Fusion screenshot, rendered in swarmery's own visual
language (hairline `border-line`, `bg-surface`, mono micro-labels) — **not** Fusion's CSS:

```
┌────────────────────────────────────────────────┐
│ ◔ Usage            [ Used | Remaining ]    ✕   │   ← header
├────────────────────────────────────────────────┤
│ ┌────────────────────────────────────────────┐ │
│ │ ◆ Claude                            Max    │ │   ← provider card
│ │ Session (5h)                 28% used  👁   │ │   ← window row
│ │ ▓▓▓▓▓▓▓▓│░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░ │ │   ← bar + elapsed marker
│ │ 72% left      resets in 3h 30m [1:50 PM]   │ │
│ │ ✓ On pace with time elapsed                │ │   ← pace line
│ │ …                                          │ │
│ └────────────────────────────────────────────┘ │
│ ┌────────────────────────────────────────────┐ │
│ │ ◆ Telemetry estimate           [ ERROR ]   │ │
│ │ │ SWARMERY_USAGE_LIMITS not set …          │ │   ← error block
│ └────────────────────────────────────────────┘ │
├────────────────────────────────────────────────┤
│ Last updated: 1:08:41 PM      [Refresh] [Close]│   ← footer
└────────────────────────────────────────────────┘
```

### New files

```
web/src/components/usage/
  UsageModal.tsx        # shell: trigger-less dialog, header, body, footer, data plumbing
  UsageProviderCard.tsx # one provider: name, plan, status badge, error block, window list
  UsageWindowRow.tsx    # one window: header, bar + marker, footer, pace line
  format.ts             # fmtResetAt, fmtClock  (pure, no React)
```

`web/src/components/UsagePopover.tsx` is **deleted** in this phase.

### `format.ts`

`fmtResetAt(iso: string, now: number): string` — ported from
`Fusion/packages/dashboard/app/components/UsageIndicator.tsx:45`:

- same calendar day → `"1:50 PM"`
- 1–7 calendar days out → `"Sat 4:59 PM"`
- beyond → `"Jul 27, 1:50 PM"`

Compute the day distance from **midnight boundaries**, not raw millisecond division — Fusion has a
comment explaining the off-by-one this avoids; keep an equivalent comment.

`fmtClock(ms: number): string` → `toLocaleTimeString()` for the footer's "Last updated".

Relative countdown text comes from the server (`window.resetText`). Recompute client-side **only** as
a fallback when `resetText` is absent but `resetAt` is present, so the countdown stays live between
30-second polls.

### `UsageWindowRow.tsx`

Props: `{ w: UsageWindow; mode: 'used' | 'remaining'; hidden: boolean; onToggleHidden: () => void; now: number }`.

- **Header:** label (mono, `text-ink`) + `28% used` / `72% remaining` per `mode` + an eye toggle
  button (`aria-label="Hide {label}"`). When `hidden`, the row collapses to just the label and the
  eye button (dimmed) — matching Fusion's `usage-window--hidden`.
- **Bar:** `h-[8px] rounded-full bg-field` track; fill width = `mode==='remaining' ? percentLeft : percentUsed`.
  Fill colour keys off **actual usage**, never the display mode (Fusion `getUsageColorClass`,
  `UsageIndicator.tsx:89`): `> 90 → bg-red/80`, `> 70 → bg-amber/80`, else `bg-green/80`.
  `role="progressbar"` with `aria-valuenow`/`min`/`max` and an `aria-label` of `"{label}: {header text}"`.
- **Elapsed marker:** when `w.pace` exists, an absolutely-positioned 2px `bg-ink-faint` tick at
  `left: ${mode==='remaining' ? 100 - pace.percentElapsed : pace.percentElapsed}%`, `aria-hidden`.
  This is the vertical line in the screenshot — the visual "you are here in the window".
- **Footer:** `72% left` (inverse of the header per mode) on the left; on the right a group of
  `resets in 3h 30m` (italic, `text-ink-faint`) and, when `resetAt` is present, the absolute instant
  in a `bg-field` chip.
- **Pace line:** icon + message, coloured by `pace.status` — `ahead` → `text-red` with a `!` glyph,
  `behind` → `text-green` with a `↗` glyph, `on-track` → `text-green` with a `✓` glyph. Use inline
  SVG or the existing glyph vocabulary; **no `lucide-react`** (not a dependency).

> Read the status vocabulary carefully: `ahead` = burning quota faster than time elapses (bad, red);
> `behind` = under pace (good, green). Add a comment so the next reader does not invert it.

### `UsageProviderCard.tsx`

Props: `{ p: UsageProvider; mode; hidden: string[]; onToggleWindow(key); onShowAllHidden(); now }`.

- Header: a provider glyph + name (`text-ink`, semibold), plan chip when present, status badge for
  non-`ok` (`ERROR` in `text-red` on `bg-red/10`, `NOT CONNECTED` in `text-ink-dim` for `no-auth`),
  and a `show hidden (N)` button when any of this provider's windows are hidden.
- `p.error` renders as a left-bordered block (`border-l-2 border-red bg-red/8 px-2 py-1.5 text-red`),
  matching the screenshot's Grok card.
- `p.windows.length === 0 && p.status === 'ok'` → `"No usage data available"`.
- Windows render in server order. Provider drag-reorder is **not** ported — with two providers it is
  cost without benefit; note the omission in a comment.

### `UsageModal.tsx`

```ts
export function UsageModal({ open, onClose }: { open: boolean; onClose: () => void }): JSX.Element | null
```

The trigger lives in the header (Phase 4); this component is presentation + data only.

- **Data:** `fetchUsage(fresh)` on open and every 30 s while open; a separate 30 s tick drives the
  `now` used by countdown fallbacks and `fmtResetAt`. Skip the on-open fetch when the last successful
  fetch is under 5 s old (Fusion `UsageIndicator.tsx:668`). Abort/ignore in-flight results after
  unmount.
- **Presentation:** `≥ 768px` → anchored popover under the header trigger, `w-[380px]`, `rounded-xl
  border border-line bg-surface`, capped `max-h-[70vh]` with the body scrolling. `< 768px` →
  centred modal over `fixed inset-0 z-50 … bg-bg/70` — reuse the overlay pattern from
  `web/src/components/AttachModal.tsx:59`.
- **Dismissal:** Escape key, backdrop click, the header `✕`, and the footer `Close`.
- **A11y:** `role="dialog"`, `aria-label="Subscription usage"`, `aria-modal` on the mobile variant,
  focus moved into the dialog on open and restored to the trigger on close.
- **Header toggle:** a two-button segmented control (`Used` / `Remaining`) with `aria-pressed`,
  styled like the existing `ModeToggle`.
- **States:** skeleton (three shimmering provider blocks) until the first response; a full-body error
  box with a Retry button when the fetch fails **and** no providers have ever loaded; otherwise stale
  data stays visible and only the footer shows the failure.
- **Footer:** `Last updated: {fmtClock}` left; `Refresh` (calls `fetchUsage(true)`, disabled while
  loading) and `Close` right.

### Wiring

- `web/src/App.tsx:274` — replace `<UsagePopover />` with the Phase-4 chip; **for this phase** use a
  plain button labelled `usage` that sets `open`, and render `<UsageModal />`. Phase 4 upgrades the
  button into the live chip.
- `web/src/workspace/WorkspaceShell.tsx:41` — same replacement.
- Delete `web/src/components/UsagePopover.tsx`.

## Agent prompt (copy-paste)

```
Repo: swarmery (module tools/swarmery; web app under tools/swarmery/web).
WORKING DIRECTORY: your own isolate. Run `pwd` and `git rev-parse --show-toplevel` and resolve every
path against THAT. Do NOT cd to any absolute path quoted in this document or in any brief — the
harness provisions your isolate itself and its isolation guard will refuse commands aimed at another
worktree. Web commands run from <your-root>/tools/swarmery/web.

 0. PRE-FLIGHT — base-commit gate. Do this BEFORE reading or writing anything else.
    Required base: the tip of branch `feat/usage-modal-live-quotas` (pushed by Phase 3; its sha is
    recorded as LANDED-BASE in phase-3-consolidate-and-land.md's Completion Report).
      a. git fetch origin 2>/dev/null; git rev-parse --verify feat/usage-modal-live-quotas
         # must print a sha. If the branch does not exist, Phase 3 has not run — STOP (see e).
      b. git merge-base --is-ancestor feat/usage-modal-live-quotas HEAD && echo IN_BASE || echo NEEDS_FF
      c. if NEEDS_FF:  git merge --ff-only feat/usage-modal-live-quotas
         Branch refs and objects are shared across worktrees of this repo, so this is a
         fast-forward — not a merge, not a cherry-pick, and it does not require checking the
         branch out.
      d. Positive check that the consumed contract is really on disk before writing any code:
           ls tools/swarmery/internal/usage/types.go tools/swarmery/web/src/components/UsagePopover.tsx
           grep -q "UsageProvider" tools/swarmery/web/src/api/types.ts && echo TYPES_OK
           cd tools/swarmery/web && npm run build      # must pass on the untouched base
      e. HARD STOP: if (a) finds no branch, (c) fails (divergent history), or (d) shows the
         provider-array types missing, STOP IMMEDIATELY, change nothing, and report NEEDS_CONTEXT
         with the output of `git log --oneline -3`, `git status --short` and
         `git merge-base HEAD feat/usage-modal-live-quotas`. Never implement against a tree without
         the base, and never report a green verification that did not exercise this phase's work.

Read first:
  - /Volumes/Work/Fusion/packages/dashboard/app/components/UsageIndicator.tsx
    (reference implementation — lines 45-81 formatResetAt, 255-389 the window row,
     420-555 the provider card, 585-1064 the shell)
  - tools/swarmery/web/src/components/UsagePopover.tsx (the component you are replacing/deleting)
  - tools/swarmery/web/src/components/AttachModal.tsx (this repo's modal/overlay conventions)
  - tools/swarmery/web/src/components/ui.tsx (Card, Loading, ErrorBox, Empty, ConfirmDialog)
  - tools/swarmery/web/src/index.css (theme tokens: ink / ink-2 / ink-dim / ink-faint / surface /
    surface2 / field / line / brand / green / amber / red — both light and dark blocks)
  - tools/swarmery/web/src/api/types.ts (the Phase 2 UsageProvider/UsageWindow/UsagePace types)

Task: build web/src/components/usage/{UsageModal,UsageProviderCard,UsageWindowRow,format}.tsx|ts
exactly as specified in
<workspace>/2026/07/28/usage-modal-live-quotas/plan/phase-3-usage-modal-ui.md, then wire it into
App.tsx and WorkspaceShell.tsx and delete UsagePopover.tsx.

Numbered tasks:
 1. format.ts — fmtResetAt (same-day / within-7-days / beyond tiers, day distance computed from
    midnight boundaries) and fmtClock. Pure functions, no React import.
 2. UsageWindowRow.tsx — header (label, percentage per mode, eye toggle), progress bar with
    usage-keyed colour and an elapsed-time marker driven by pace.percentElapsed, footer (inverse
    percentage, resets-in text, absolute reset chip), pace line with ahead/on-track/behind states.
    Collapsed rendering when hidden.
 3. UsageProviderCard.tsx — provider name + plan chip + status badge, error block, window list,
    "show hidden (N)" restore button, "No usage data available" empty state.
 4. UsageModal.tsx — anchored popover >=768px / centred modal below, Used|Remaining segmented
    toggle, skeleton + error + empty states, 30s auto-refresh and 30s countdown tick while open,
    5s freshness skip on open, footer with last-updated + Refresh + Close, Escape/backdrop/✕
    dismissal, focus management.
 5. Wire into web/src/App.tsx (line ~274) and web/src/workspace/WorkspaceShell.tsx (line ~41) with a
    plain `usage` button that opens the modal, and delete web/src/components/UsagePopover.tsx.

Hard constraints:
 - No new npm dependency. No lucide-react — use inline SVG or the repo's existing glyph vocabulary.
 - Hover text uses data-tip="…" (the themed layer), never the native title= attribute.
 - Pace: ahead = over-pace = red; behind = under-pace = green; on-track = green. Do not invert.
 - Tailwind theme tokens only (text-ink, text-ink-dim, text-ink-faint, bg-surface, bg-surface2,
   bg-field, border-line, text-red/text-green/text-amber, bg-brand). No hard-coded hex.
 - Progress-bar colour keys off percentUsed even in Remaining mode.
 - Every interactive element is keyboard reachable and has an accessible name.
 - The dialog body scrolls; the page must never scroll horizontally at any viewport width.
 - TypeScript strict — no `any`, no non-null assertions on optional Window fields.

Verify (all must pass):
  cd tools/swarmery/web && npm run build        # includes tsc --noEmit
  cd tools/swarmery/web && VITE_MOCK=1 npm run dev   # terminal 1
  cd tools/swarmery/web && node scripts/screenshot.mjs  # terminal 2 — must not report overflow

Also capture, by hand, screenshots of: the modal open in dark theme, the modal open in light theme,
and the modal at a 400px-wide viewport. [MANUAL] — these three need a live browser.

TICK CONTRACT. The phase document for this phase is
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/28/usage-modal-live-quotas/plan/phase-4-usage-modal-ui.md
(it lives in the WORKSPACE, not in the repo — editing it is expected and is not a repo change). At
phase start, flip its `Status:` header line to `In progress`. Then, the moment a numbered task's
verification passes, edit that document and flip every acceptance-criteria checkbox that task
satisfies from `- [ ]` to `- [x]` — one edit per completed task, never batched at the end. If a
criterion cannot be met, leave it unticked and write why underneath it; never tick on intent. When
the last checkbox is ticked, fill the document's `## Completion Report` section (what shipped,
commits, verification output, deviations).

Report back: the three screenshot paths, the commit sha, and anything in the Fusion reference you
deliberately did not port.
```

## Acceptance criteria

- [x] `web/src/components/usage/` contains `UsageModal.tsx`, `UsageProviderCard.tsx`,
      `UsageWindowRow.tsx`, `format.ts`; `web/src/components/UsagePopover.tsx` no longer exists and
      nothing imports it.
      Verified: `ls src/components/usage/` → the four files; `ls src/components/UsagePopover.tsx` →
      "No such file or directory"; `grep -rn UsagePopover src/` → one prose comment in
      UsageModal.tsx's header, zero imports.
- [x] `npm run build` passes (`tsc --noEmit` included) with no `any` and no new dependency.
      Verified: `tsc --noEmit && vite build` → "✓ 855 modules transformed / ✓ built in 271ms", exit 0
      (also green on the untouched base first). `grep -rnE ': any|as any|any\[\]|!\.'
      src/components/usage/` → no match. `git diff --stat -- package.json package-lock.json` → empty.
- [x] In mock mode the modal renders a Claude card with `Session (5h)`, `Weekly` and `Weekly (Fable)`
      rows, and a second card in the error state with a red error block.
      OBSERVED (automated Playwright probe against a mock-mode dev server built from this tree, plus
      controller review of the captured PNGs): clicking the header `◔ usage` button (accessible name
      "Subscription usage") opens `role="dialog"` named "Subscription usage". Two cards: **Claude**
      with a `Max` plan chip and exactly the rows `Session (5h)`, `Weekly`, `Weekly (Fable)`; and
      **Telemetry estimate** with an `ERROR` badge and a red left-bordered block reading
      `SWARMERY_USAGE_LIMITS not set — no quota to compare against`. Evidence:
      `screenshots/01-phase4-1440-dark-dialog.png` (verified by the controller directly, not only via
      the probe's report).
- [x] Each window row shows: label, percentage, progress bar, elapsed marker, inverse percentage,
      "resets in …", an absolute reset chip, and a pace line.
      OBSERVED — all eight elements present and laid out, verbatim from the live DOM:
      `Session (5h)` / `28% used` / bar (`bg-green/80`, width 28%, `aria-valuenow=28`) / elapsed marker
      at `left: 30%` / `72% left` / `resets in 3h 30m` / chip `4:33 AM` / `✓ On pace with time elapsed`.
      Likewise `Weekly` (`19% used`, `81% left`, `resets in 5d 6h`, `Tue 7:03 AM`, `↗ 6% under pace`)
      and `Weekly (Fable)`. Visually confirmed in `screenshots/01-phase4-1440-dark-dialog.png`.
- [x] The Used ⇄ Remaining toggle flips both the header and footer percentages and the bar width,
      while the bar colour stays keyed to actual usage.
      OBSERVED — clicking `Remaining`: Session `28% used`/`72% left` → header `72% remaining`, footer
      `28% used`, bar width 28%→72%, `aria-valuenow` 28→72; Weekly → `81% remaining`/`19% used`/81%;
      Fable → `72% remaining`/`28% used`/72%. The colour invariant was tested where the stock mock
      cannot reach it (every stock row is <70%): with a synthetic 95/75/20 payload the 95% row in
      **Remaining** mode shows header `5% remaining`, width `5%`, and the fill stays **`bg-red/80`** —
      i.e. colour keyed to real usage, not to the displayed number. Evidence:
      `screenshots/01-phase4-1440-thresholds-remaining.png`.
- [x] The elapsed marker mirrors correctly in Remaining mode (`100 - percentElapsed`).
      OBSERVED — marker `left` before→after the toggle: Session `30%`→`70%`, Weekly `25%`→`75%`,
      Weekly (Fable) `25%`→`75%`. Exactly `100 − percentElapsed` in all three rows.
- [x] A row with `percentUsed > 90` renders red, `> 70` amber, otherwise green — verified by
      temporarily editing the mock.
      OBSERVED, by a method STRICTLY BETTER than the criterion's own: rather than editing the mock
      file (which would dirty the tree and leave a fixture change to forget), the probe intercepted the
      mock ES module in-flight and served `percentUsed` of 95 / 75 / 20. Result: 95 → `bg-red/80`
      (valuenow 95, width 95%), 75 → `bg-amber/80`, 20 → `bg-green/80`. Matches `>90` red / `>70`
      amber / else green. No repo file was modified to obtain this.
- [x] `ahead` renders red, `behind` and `on-track` render green.
      OBSERVED, and independently confirmed by the controller looking at the PNG — this was the
      plan's single highest-risk inversion, so it was not taken on a subagent's word. The stock mock has
      no `ahead` row, so one was forced by module interception: it rendered `! 6% over pace` in
      `text-red` (computed `rgb(184,56,47)`), while `↗ 6% under pace` (`behind`) and
      `✓ On pace with time elapsed` (`on-track`) both rendered `text-green` (`rgb(35,122,78)`).
      Evidence: `screenshots/01-phase4-1440-pace-ahead.png`, in which the red over-pace line and the
      green under-pace line are visible side by side. The vocabulary is NOT inverted.
- [x] The eye button hides a row, the provider header then offers `show hidden (1)`, and clicking it
      restores the row.
      OBSERVED — clicking `Hide Weekly` collapses the row (bar, footer, reset chip and pace line all
      removed; the label remains, gaining `opacity-55`), and the button becomes `Show Weekly` with
      `aria-pressed="true"`. The provider header then shows a button reading exactly `show hidden (1)`;
      clicking it restores the Weekly row with its progress bar.
- [x] Escape, backdrop click, the header `✕`, and the footer `Close` all dismiss; focus returns to
      the trigger.
      OBSERVED — all four dismissal paths verified independently, each with a fresh re-open: Escape ✓,
      backdrop click at (60,700) ✓, header `✕` (`Close usage`) ✓, footer `close` ✓. After the Escape
      dismissal `document.activeElement` was the BUTTON with aria-label "Subscription usage" / text
      `◔ usage` — focus returned to the trigger as specified.
- [x] `Refresh` issues a `?fresh=1` request (verified in the network panel) and updates the
      "Last updated" time.
      **SETTLED 2026-07-30 (run 3) — NETWORK-PROVEN, exactly by the method predicted below.** The
      controller built the daemon and ran it against an EMPTY temp `HOME` (no credential, so the
      Claude card is `no-auth` and no request ever leaves the machine for Anthropic), served the
      embedded SPA from it on port 7794, and drove it with a real browser. The captured network log:
        23. [GET] http://localhost:7794/api/usage           => [200]   (page load, no `fresh`)
        26. [GET] http://localhost:7794/api/usage           => [200]   (modal open, no `fresh`)
        27. [GET] http://localhost:7794/api/usage           => [200]   (30s modal cadence tick)
        28. [GET] http://localhost:7794/api/usage?fresh=1   => [200]   (**the `refresh` click**)
      Request 28 is the literal `?fresh=1` wire request the criterion asks for, and ONLY the refresh
      click produced it — the three automatic fetches did not, which also proves the "automatic polls
      never send `?fresh=1`" contract. Footer read `Last updated: 12:38:39 PM` immediately after,
      matching the refresh; the mock-mode run below had already shown the same field advancing
      (`12:27:21 PM` → `12:28:06 PM`). Both halves of the criterion are therefore observed, not inferred.
      Request 26 additionally network-proves the on-open catch-up fetch that run 3 had to RESTORE
      (see `25bdd31`) — it fired 24s after page load, i.e. past the 5s freshness gate.
      Superseded reasoning from run 2, kept for the record:
      A browser DID drive this: clicking
      `refresh` demonstrably re-fetched (footer `Last updated: 1:03:15 AM` → `1:03:18 AM`). What could
      NOT be observed is the literal `?fresh=1` **request**, because in mock mode `fetchUsage` returns
      `mockApi.usage()` at `src/api.ts:489` without issuing any HTTP at all — a `page.route`
      interception on `**/api/usage*` logged 0 hits across a whole session, confirming no wire request
      exists to inspect. So the criterion's own method (the network panel) is not merely inconvenient
      here, it is inapplicable. Static half confirmed: `load(true)` → `fetchUsage(true)` →
      `` `/api/usage?fresh=1` `` (`src/api.ts:491`). SETTLES when the modal is opened against a real
      daemon (`make build && ./swarmery --port 7788 --no-ingest`) rather than the mock layer.
- [x] `node scripts/screenshot.mjs` completes with no horizontal-overflow failure.
      — **CLOSED in RUN 4 (2026-07-30).** Run 3's diagnosis was exact; run 4 took the fix the operator had
      to authorise. `43c19c6` (PR #148) wraps the Overview row below the `desk` breakpoint — the tool key
      takes its own line and the four fixed columns fit in 318 of 358px — and restores the original
      single-line layout at `desk`+ via `flex-nowrap`. `node scripts/screenshot.mjs` now passes **13/13
      assertions** across 390 and 1440. The usage modal itself was additionally asserted clean at 390 and
      1440 in **both** themes (dialog `scrollWidth == clientWidth`); see
      `../screenshots/usage-modal-*.png`.
      Superseded run-3 note: **RE-RUN 2026-07-30 (run 3) on the landed `dev` tip — still fails, and the cause is now pinned to
      a file this plan does not touch:** `horizontal overflow in <main> on /: 494 > 390`, caused by
      `web/src/pages/Overview.tsx:425` (a `w-[108px] shrink-0` "stop asking" column in an approvals row
      that cannot compress, ending at x=494 in a 390px viewport). Not this phase's code, not this
      plan's code. Full diagnosis and the escalation are recorded once, under the identical criterion
      in `phase-6-hardening-and-release.md`.
      Superseded run-2 note: DEFERRED (headless run — no browser): attempted ONCE. It found *a* dev server already listening
      on `localhost:5173` that this run did not start and could not attribute to this isolate (probing
      `/src/components/usage/format.ts` returned the SPA `index.html` fallback, and a control probe of
      a file that exists in every checkout did the same — so the probe cannot discriminate). It then
      died at an unrelated step:
        `locator.evaluate: Timeout 30000ms exceeded. waiting for locator('[role="tabpanel"]')`
      on `/sessions/1?tab=timeline` — session-detail tabs, nothing this phase touches. The six
      overflow assertions that DID pass (`/`, `/docs`, `/sessions`, `/approvals`, `/sessions/1`,
      `/sessions/1?tab=timeline`, all at 390px) are NOT claimed as evidence: they may have exercised
      another worktree's code, and the script never reached completion. Worse: all six emitted PNGs
      were byte-identical (164108 bytes each), so that server returned the SAME page for every route
      and the overflow assertions passed trivially on it. The artifacts were deleted rather than
      attached, since presenting them would imply verification that did not happen. Settles when a
      dev server built from THIS tree is reachable and the script runs green end to end.
      — **CONTROLLER RE-RUN (2026-07-30) — and the answer is NOT a Phase-4 defect.** The controller
      started its own mock dev server from THIS tree on a private port and pointed the script at it via
      `BASE_URL`. It fails for real:
        `Error: horizontal overflow in <main> on /: 494 > 390`
      The script dies on the FIRST route, so it never reaches any screen this phase touches. To
      attribute the failure, the controller cut a throwaway pristine worktree at `9c7694c` (base `dev`,
      WITHOUT any Phase-4 code — `UsagePopover.tsx` still present), ran the identical gate against it,
      and got the **identical failure: `494 > 390` on `/`**. The overflow is therefore **PRE-EXISTING
      ON `dev`** and independent of this phase. Left UNTICKED because the criterion as written
      ("completes with no horizontal-overflow failure") is genuinely not met — but it is unmeetable by
      Phase 4 alone, and no amount of modal work turns it green.
      Positive evidence that the modal itself is clean at that width: inside the dialog element,
      `scrollWidth == clientWidth == 356` at a 390px viewport — zero horizontal overflow contributed by
      this phase's component. See `screenshots/01-phase4-390-dialog.png`.
      **ESCALATED to the operator as a pre-existing `dev` breakage** (see the run ledger and SUMMARY).
      It also blocks the plan's Definition-of-Done item "`node scripts/screenshot.mjs` passes with no
      horizontal overflow", which Phase 6 therefore cannot satisfy either. Fixing `<main>`'s 390px
      overflow is outside this plan's scope and needs its own change.
- [x] The modal reads correctly in both light and dark theme, at 1440px and at 400px width
      (screenshots attached to the phase report). `[MANUAL]`
      OBSERVED and controller-verified. The theme toggle (`role="switch"`, aria-label "switch to dark
      theme") was driven to capture BOTH themes; `data-theme` was confirmed empty (light) then `dark`,
      so the two shots are genuinely different themes and not the same one twice. Eight PNGs are
      attached under `screenshots/`, and all eight have **distinct** SHA-256 hashes — checked
      explicitly because an earlier attempt was fooled by a server that returned one identical page for
      every route. The controller opened `01-phase4-1440-dark-dialog.png` and
      `01-phase4-1440-pace-ahead.png` directly and confirms the modal reproduces the §Design reference
      layout (header + toggle + ✕, provider card with plan chip, per-window rows with bar/marker/
      `N% left`/`resets in …`/absolute chip/pace line, error card with red block, footer with
      last-updated + refresh + close).
      The literal **400px** width is also covered: the executor had in fact captured
      `1440x900` and `400x844` shots (left as untracked files at the repo root and initially reported as
      "not captured"); the controller found them, verified them, and preserved them as
      `screenshots/02-phase4-1440x900-executor.png` and
      `screenshots/02-phase4-400x844-executor-remaining.png` before cleaning the repo. The controller
      opened the 400x844 one: it shows the centred-modal variant at exactly 400px in **Remaining** mode,
      independently corroborating the inversion (`72% remaining` header over `28% used` footer, marker
      mirrored to ~70% on the Session bar) and showing no modal overflow. So this criterion is met at
      both 390px and the specified 400px, in light and dark.
- [x] No native `title=` tooltip is introduced: `grep -rn 'title=' web/src/components/usage/` returns
      no hover-text usage (component props excepted).
      Verified: `grep -rn 'title=' src/components/usage/` → exit 1, zero matches (not even as a prop).
      Hover text uses `data-tip=` on the eye toggle, the header ✕ and both shells' usage buttons.
      Also verified no hard-coded hex and no `lucide` import:
      `grep -rnE '#[0-9a-fA-F]{3,8}|lucide' src/components/usage/` → exit 1.

## Completion Report

Commit: **not committed by executor (controller owns commits)** — the tree is left dirty and
unstaged (`M App.tsx`, `M WorkspaceShell.tsx`, ` D UsagePopover.tsx`, `?? src/components/usage/`).

### Base gate (controller-substituted CONTENT-BASE gate, not the doc's PRE-FLIGHT step 0)

The doc's step 0 required branch `feat/usage-modal-live-quotas`, which does not exist; Phases 1–2
landed on `dev` and are in ordinary history. Run from the isolate root:

```
toplevel: /Volumes/Work/swarmery/.claude/worktrees/agent-af349770267285b58
HEAD:     86e3e9a  Merge pull request #141 from atretyak1985/dev
git merge-base --is-ancestor 2b86eeb HEAD   → CONTRACT_IN_BASE
grep -q UsageProvider src/api/types.ts      → TYPES_OK
ls src/components/UsagePopover.tsx          → present (pre-deletion)
npm run build (UNTOUCHED base)              → ✓ built in 271ms
```

`npm ci` was needed first — the isolate had no `node_modules`, so `tsc` was not on PATH. That is an
environment step, not a repo change (`package.json` / `package-lock.json` are untouched).

### What shipped

| File | Change |
|---|---|
| `web/src/components/usage/format.ts` (new, 79 ln) | `fmtResetAt` (same-day / ≤7-day / beyond tiers, calendar distance from midnight boundaries), `fmtResetsIn` (countdown fallback), `fmtClock`. Pure, no React. |
| `web/src/components/usage/UsageWindowRow.tsx` (new, 153 ln) | Header (label · mode percentage · eye toggle), bar with usage-keyed fill + elapsed marker, footer (inverse % · resets-in · absolute reset chip), pace line. Collapses to label + dimmed eye when hidden. |
| `web/src/components/usage/UsageProviderCard.tsx` (new, 108 ln) | Glyph + name + plan chip + status badge, `show hidden (N)`, left-bordered red error block, window list, "No usage data available". |
| `web/src/components/usage/UsageModal.tsx` (new, 274 ln) | Anchored popover ≥768px / centred modal below, Used⇄Remaining segmented toggle, skeleton + fatal-error + empty states, 30s poll + 30s countdown tick, 5s freshness skip, stale-response guard, Escape/backdrop/✕/Close dismissal, focus save+restore, footer with last-updated + Refresh + Close. |
| `web/src/App.tsx` (+21/−4) | `UsagePopover` → `relative`-wrapped plain `usage` button + `usageOpen` state + `<UsageModal/>`. |
| `web/src/workspace/WorkspaceShell.tsx` (+21/−4) | Same replacement. |
| `web/src/components/UsagePopover.tsx` | Deleted (210 ln). |

### Verification

- `npm run build` → `tsc --noEmit && vite build`, **exit 0**, "✓ 855 modules transformed / ✓ built in
  250ms". Green on the untouched base first, then green after the change.
- `grep -rnE ': any|as any|any\[\]|!\.' src/components/usage/` → no match (no `any`, no non-null
  assertions).
- `grep -rn 'title=' src/components/usage/` → no match.
- `grep -rnE '#[0-9a-fA-F]{3,8}|lucide' src/components/usage/` → no match (theme tokens only, no new
  dependency).
- `git diff --stat -- package.json package-lock.json` → empty.
- No lint script exists in `web/package.json` (`dev|build|preview|screenshots`), so `build` is the
  whole automated gate.
- **11 of 14 criteria are UNTICKED**: they are browser-settled (rendering, colours, toggle, eye,
  dismissal+focus, network panel, screenshots, themes) and this was a headless run with no human. See
  the per-criterion `DEFERRED` notes above. Nothing was ticked on intent.

### Deviations from the Design

1. **`fmtResetsIn` added to `format.ts`** — the Design names only `fmtResetAt` and `fmtClock`, but it
   also requires a client-side countdown fallback when `resetText` is absent and `resetAt` is present.
   It belongs with the other pure formatters rather than inline in the row.
2. **Eye-button `aria-label` is state-accurate** — `Hide {label}` / `Show {label}` instead of the
   Design's fixed `Hide {label}`, because the collapsed row keeps its (dimmed) eye button as a second
   restore path, so a fixed "Hide" would lie in that state. `aria-pressed` carries the state too.
3. **Desktop backdrop is a real element** — an invisible `fixed inset-0 z-30` div under the `z-40`
   popover, rather than a document `mousedown` listener, so "backdrop click" is one mechanism in both
   presentations. It is `aria-hidden` and out of the tab order; Escape / ✕ / Close are the keyboard
   paths. Side effect: clicking the trigger while open closes via the backdrop, so toggle-off works.
4. **No global "estimate" disclaimer in the footer** — the old popover's "estimated from indexed token
   telemetry…" line was true when telemetry was the only source. Live OAuth windows are now primary
   and the estimate is one clearly-labelled provider card, so a global disclaimer would misdescribe
   the Claude card. Per-provider identity carries it instead.
5. **Provider card sits on `bg-surface2/40`**, not `bg-surface` — the modal body is already
   `bg-surface`, so a `bg-surface` card would have no separation from it.
6. **Glyphs are text, not inline SVG** — `◔ ◆ ◉ ✓ ↗ !` from the repo's existing glyph vocabulary
   (as the Design permits), which keeps the bundle and the markup smaller than four inline SVGs.

### Not ported from the Fusion reference

- **Provider drag-reorder** and its persisted order (`PROVIDER_ORDER_KEY`, the touch
  up/down reorder controls, all the drag props on the card) — the Design calls this out as cost
  without benefit at two providers. Noted in a comment in `UsageProviderCard.tsx`.
- **localStorage persistence** of view mode and hidden windows (`kb-usage-view-mode`,
  `kb-usage-hidden-windows`, `getScopedItem`/`setScopedItem`) — the Design specifies neither, and
  swarmery has no project-scoped storage helper. `mode` and `hiddenKeys` are session state that
  survives close/reopen (the component stays mounted) but not a reload.
- **Resizable modal** (`MODAL_SIZE_STORAGE_KEY`, the resize handles) — not in the Design.
- **The `embedded` presentation** for a right-dock host — swarmery has no right dock.
- **`i18next`** — swarmery ships no i18n layer; all strings are literals.
- **`lucide-react` icons** and **`ProviderIcon`/`inferProviderIconKey`** — explicitly forbidden /
  absent; replaced by the glyph vocabulary.
- **Fusion's anchoring maths** (`anchorRect`, `DESKTOP_POPOVER_NEAR_TOP_MAX` and friends) — swarmery
  anchors with plain CSS (`absolute right-0` inside the header's `relative` wrapper), so none of it is
  needed.
