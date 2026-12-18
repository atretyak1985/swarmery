# Phase 2 — Shared primitives: Tabs, Drawer, SplitPane, StatusStrip

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/canvas-v3-shell` (same branch as phase 1) · **Depends on:** — · **Estimate:** M (2–4 h)
**Artboards:** 2b (split-pane Inbox), 2c (Health tabs + status strip), 2d (phase drawer)

## Objective

Build the four layout primitives every later phase composes, so phases 3–8 stop hand-rolling tabs,
drawers and master/detail layouts. No page adopts them in this phase except where a test harness needs it.

## Design

Paths relative to `tools/swarmery/web/src/`. All accessible, token-only colours, no new deps.

- `components/Tabs.tsx` — `Tabs<T extends string>({ tabs: {id: T; label: string; count?: number|string}[], value: T, onChange, ariaLabel })`.
  `role="tablist"`/`tab`/`aria-selected`, roving tabindex, ←/→/Home/End. Active: `text-ink` + 2px
  `border-brand` underline; count as mono micro-label after the label (artboard 2c: "Agents 7",
  "Advisor 4 open"). Optional URL sync via a `useTabParam(name, ids, fallback)` hook exported from the
  same file (`?tab=`), so redirects in later phases can target a tab.
- `components/Drawer.tsx` — right overlay generalised from `pages/planning/HistoryDrawer.tsx`:
  `Drawer({ open, onClose, title, subtitle?, width = 640, children, footer? })`; `role="dialog"`
  `aria-modal`, focus trap via `containTab`/`FOCUSABLE_SELECTOR` from `components/ui.tsx:168-173`,
  Esc closes, focus returns to opener, shadow `-24px 0 48px rgba(0,0,0,.5)` (the one shadow in
  tokens.json), `bg-surface border-l border-line`. Optional `onPrev/onNext` (↑/↓, artboard 2d
  "↑↓ next phase").
- `components/SplitPane.tsx` — `SplitPane<T>({ items, getId, renderRow, renderDetail, selectedId, onSelect, keymap? })`:
  list left (fixed 380px, scrolls), detail right; j/k move selection, `keymap` maps extra single keys
  (e/x/s in the Inbox) to callbacks; keys ignored while focus is in input/textarea/contenteditable;
  footer hint row "j/k move · e approve · …" generated from the keymap labels.
- `components/StatusStrip.tsx` — sticky (`sticky top-0 z-10`) strip per artboard 2c:
  `StatusStrip({ title, subtitle, range?: {value, options, onChange}, cells: {label, value: ReactNode, delta?: ReactNode, href?: string, tone?: 'amber'|'green'|'neutral'}[] })`.
  Title in `font-display`, three cells ("this window" · "waiting on you" · "because of you"), range
  as segmented control (7 d · 14 d · 30 d · 90 d).

## Agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/canvas-v3-shell (continue after phase 1), isolated worktree.
Web app: tools/swarmery/web. Read first: src/components/ui.tsx (Card, Empty, containTab,
FOCUSABLE_SELECTOR, ConfirmDialog), src/pages/planning/HistoryDrawer.tsx, src/pages/system/SectionTabs.tsx,
src/pages/Plans.tsx lines 2500-2600 (DetailTabs, DetailShell), src/index.css,
/Volumes/Work/swarmery/.design-verify/tokens/canvas-v3/tokens.md, artboards 2b/2c/2d in
/Volumes/Work/swarmery/.design-verify/source/canvas-v3/index.html.
Tasks:
1. components/Tabs.tsx (+ useTabParam) per this doc.
2. components/Drawer.tsx per this doc.
3. components/SplitPane.tsx per this doc.
4. components/StatusStrip.tsx per this doc.
5. Component tests (vitest + RTL) for keyboard behaviour: Tabs arrows, Drawer Esc + focus return,
   SplitPane j/k + keymap + input-focus guard, StatusStrip range change.
Do NOT migrate existing pages onto them in this phase.
Verify: cd tools/swarmery/web && npm run lint && npx tsc --noEmit && npx vitest run && npm run build.
Never run npx prettier.
Report: files, test output, deviations.
```

## Acceptance criteria

- [x] `components/Tabs.tsx` with `useTabParam`; arrow/Home/End keyboard test passes
- [x] `components/Drawer.tsx`; Esc closes and focus returns to the opener (test)
- [x] `components/SplitPane.tsx`; j/k and keymap work, suppressed while typing in an input (test)
- [x] `components/StatusStrip.tsx`; sticky, three cells, range control fires `onChange` (test)
- [x] No existing page changed; `npm run lint`, `npx tsc --noEmit`, `npx vitest run`, `npm run build` green

## Completion Report

**Status:** done. Uncommitted, in the same worktree as phase 1: `/Volumes/Work/swarmery/.claude/worktrees/agent-a7fbfde411252d0f9` (branch `worktree-agent-a7fbfde411252d0f9`, to be renamed `feat/canvas-v3-shell` by the operator). No page adopts the primitives yet, and `src/pages/**` is untouched.

**Shipped (tools/swarmery/web/src/components/):**
- `Tabs.tsx`: `Tabs<T>({tabs:{id,label,count?}[], value, onChange, ariaLabel})`.
  - Accessibility: `role=tablist/tab`, `aria-selected`, roving tabindex, ←/→ with wrap, Home/End. Selection follows focus.
  - Style: the active tab is `text-ink` with a 2px `border-brand` underline. The count is a mono 10px faint micro-label.
  - Exports: `nextTabIndex`, plus `useTabParam(name, ids, fallback)`, which mirrors `?<name>=` with replace-history and drops the param when the tab is the fallback.
- `Drawer.tsx`: `Drawer({open,onClose,title,subtitle?,width=640,children,footer?,onPrev?,onNext?})`.
  - Accessibility: `role=dialog` `aria-modal`, labelled by its title. Focus moves in on open and returns to the opener on close.
  - Keys: Tab is trapped with `containTab` from ui.tsx. Esc, the backdrop and the esc button all close it. ↑/↓ call onPrev/onNext except while typing, and the footer shows a "↑↓ next" hint.
  - Style: `bg-surface border-l border-line`, shadow `-24px 0 48px rgba(0,0,0,.5)`.
- `SplitPane.tsx`: `SplitPane<T>({items,getId,renderRow,renderDetail,selectedId,onSelect,keymap?,ariaLabel})`.
  - Layout: a fixed 380px scrolling listbox beside the detail.
  - Keys: a window-level j/k (clamped) and single-key keymap bindings on the selected item. Keys are ignored in input/textarea/select/contenteditable or with a modifier held.
  - The footer hints ("j/k move · e approve …") are generated from the keymap.
- `StatusStrip.tsx`: `StatusStrip({title,subtitle?,range?:{value,options,onChange},cells:{label,value,delta?,href?,tone?}[],tabs?})`.
  - Layout: `sticky top-0 z-10`, `font-display` 26px title, auto-fit cells. Tones: neutral, green, and amber (`border-amber/40 bg-amber/5`).
  - The range is a segmented `radiogroup` that fires `onChange` only for a new value. There is an optional docked `tabs` slot.
- Tests: `Tabs.test.tsx`, `Drawer.test.tsx`, `SplitPane.test.tsx`, `StatusStrip.test.tsx`.

**Verification (real output, tail):**
- `npm run lint` → `Checked 236 files in 48ms. No fixes applied.`
- `npx tsc --noEmit` → exit 0, no output. The test files were also strict-typechecked through a scratch tsconfig: exit 0.
- `npm run build` → `✓ built in 797ms`.
- `npx vitest run` on the 6 new files → `Test Files 6 passed (6) · Tests 38 passed (38)`.

**Deviations:**
- The StatusStrip range uses `role=radiogroup`/`radio` for accessibility (the ThemePicker segment idiom) rather than plain buttons.
- StatusStrip takes an extra optional `tabs` slot, so artboard 2c's tab bar can dock under the cells.
- Drawer puts `role=dialog` on the panel itself, not on the backdrop as HistoryDrawer does, so its accessible name and focus trap cover only the panel.
- These are pixel-verified against neither 2c nor 2d. No page renders them yet, so there is no route to diff.
