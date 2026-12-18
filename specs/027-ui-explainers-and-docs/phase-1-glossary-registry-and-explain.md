# Phase 1 — Glossary registry, `useAnchoredLayer`, `<Explain>`, `<HowItWorks>`

**Repo:** `/Volumes/Work/swarmery` · module `tools/swarmery`
**Branch:** `feat/ui-explainers-and-docs` (off `dev`)
**Depends on:** —
**Estimate:** ~2h

---

## Objective

Land the mechanics: one typed registry of concept explanations, one shared anchored-layer
positioning hook, a click-to-open `<Explain>` affordance, and a `<HowItWorks>` component that
replaces the two duplicated page-local `HOW_IT_WORKS` arrays. **No UI placement in this phase** —
phase 2 does that. The only visible change here is that Planning Mode and Playbooks render their
step blocks from the registry.

## A note on testing

`tools/swarmery/web` has **no JavaScript test runner** — `package.json` declares only
`dev`/`build`/`preview`/`screenshots`. TDD in the red-green sense is not available in this package,
and adding vitest is explicitly out of scope (plan README, decision 8). The gates for this phase are
therefore:

1. `tsc --noEmit` (runs inside `npm run build`) — this is what makes the typed registry pay off: an
   unknown `ConceptId` is a build failure.
2. `node scripts/screenshot.mjs` in mock mode — the established visual gate in this tree.

The real automated test for this feature is the Go drift test in **phase 3**.

## Design

### File structure

| Action | Path | Responsibility |
|--------|------|----------------|
| Create | `web/src/lib/glossary.ts` | The concept registry + `Concept` / `ConceptId` types. Data only, no JSX. |
| Create | `web/src/components/useAnchoredLayer.ts` | Portal-layer positioning: capture an anchor rect, clamp to the viewport, close on scroll/resize. No rendering. |
| Create | `web/src/components/Explain.tsx` | The `(?)` / `(!)` button + its popover panel. |
| Create | `web/src/components/HowItWorks.tsx` | The numbered steps block, markup lifted verbatim from the two copies it replaces. |
| Modify | `web/src/components/HoverTip.tsx` | Rewritten on `useAnchoredLayer`; public `useHoverTip` signature unchanged. |
| Modify | `web/src/pages/PlanningMode.tsx` | Drop the local `HOW_IT_WORKS`; render `<HowItWorks id="planning-mode" …/>`. |
| Modify | `web/src/pages/Playbooks.tsx` | Drop the local `HOW_IT_WORKS`; render `<HowItWorks id="playbook-stages" …/>`. |

### Why `useAnchoredLayer` is extracted rather than copied

`HoverTip.tsx` already contains the only non-trivial part — the portal + viewport clamp
(`useLayoutEffect`, left-of-anchor with a right-side fallback, 8px edge padding). `<Explain>` needs
that identically. Copying it would make three positioning routines in one tree; extracting it makes
one, with `HoverTip` keeping its two `CallTree` call sites untouched.

The hook takes a **`DOMRect`**, not an element. React resets `event.currentTarget` to `null` after
the handler returns, so every caller must measure synchronously inside its own handler — encoding
that in the signature makes the pitfall unrepresentable.

---

## Tasks

### Task 1 — `useAnchoredLayer`

**Files:** Create `web/src/components/useAnchoredLayer.ts`

- [x] **Step 1: Write the hook**

```ts
// Shared positioning for portal-rendered floating layers (tooltips, explainer
// popovers). Fixed positioning so the rail's overflow can never clip the layer;
// placed to the LEFT of the anchor (the rail hugs the right viewport edge) with
// a right-side fallback, and clamped to the viewport on both axes.
//
// Takes a DOMRect rather than an element on purpose: React nulls out
// event.currentTarget once the handler returns, so every caller must measure
// synchronously in its own handler.

import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';

/** Viewport padding kept around a positioned layer. */
const EDGE = 8;
/** Distance between the anchor and the layer. */
const GAP = 10;

export function useAnchoredLayer(): {
  /** The captured anchor rect, or null when the layer is closed. */
  anchor: DOMRect | null;
  /** Attach to the portal element — positioning reads its measured size. */
  layerRef: React.MutableRefObject<HTMLDivElement | null>;
  openAt: (rect: DOMRect) => void;
  close: () => void;
} {
  const [anchor, setAnchor] = useState<DOMRect | null>(null);
  const layerRef = useRef<HTMLDivElement | null>(null);

  const openAt = useCallback((rect: DOMRect): void => {
    setAnchor(rect);
  }, []);

  const close = useCallback((): void => {
    setAnchor(null);
  }, []);

  // Any scroll or resize invalidates the captured rect — just close.
  useEffect(() => {
    if (anchor === null) return;
    window.addEventListener('scroll', close, true);
    window.addEventListener('resize', close);
    return () => {
      window.removeEventListener('scroll', close, true);
      window.removeEventListener('resize', close);
    };
  }, [anchor, close]);

  // Position after render, once the layer's real size is measurable.
  useLayoutEffect(() => {
    const layer = layerRef.current;
    if (anchor === null || layer === null) return;
    const { offsetWidth: w, offsetHeight: h } = layer;
    let left = anchor.left - w - GAP;
    if (left < EDGE) left = Math.min(anchor.right + GAP, window.innerWidth - w - EDGE);
    const top = Math.max(
      EDGE,
      Math.min(anchor.top + anchor.height / 2 - h / 2, window.innerHeight - h - EDGE),
    );
    layer.style.left = `${String(left)}px`;
    layer.style.top = `${String(top)}px`;
    layer.style.opacity = '1';
  }, [anchor]);

  return { anchor, layerRef, openAt, close };
}
```

- [x] **Step 2: Type-check**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit`
Expected: no output (success). An unused-file warning is not produced by this config.

- [x] **Step 3: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/components/useAnchoredLayer.ts
git commit -m "refactor(swarmery): extract anchored-layer positioning into a shared hook"
```

---

### Task 2 — Rewrite `HoverTip` on the shared hook

**Files:** Modify `web/src/components/HoverTip.tsx`

The public `useHoverTip(content)` signature and return shape must not change — `CallTree.tsx`
calls it at two sites (search for `useHoverTip(` to confirm both still compile).

- [x] **Step 1: Replace the file body**

```tsx
// Lightweight hover tooltip: a styled details card rendered through a portal
// with fixed positioning (never clipped by the rail's overflow). Positioning is
// shared with the explainer popover via useAnchoredLayer.
//
// Pointer-only supplement — the same details stay reachable by expanding the
// row / opening the Timeline, so no focus handling is needed. (Deliberate
// contrast with <Explain>, which is click-driven and keyboard-reachable.)

import { useEffect, useRef } from 'react';
import { createPortal } from 'react-dom';
import { useAnchoredLayer } from './useAnchoredLayer';

const SHOW_DELAY_MS = 150;

export function useHoverTip(content: JSX.Element): {
  handlers: {
    onMouseEnter: (e: React.MouseEvent<HTMLElement>) => void;
    onMouseLeave: () => void;
  };
  portal: JSX.Element | null;
} {
  const { anchor, layerRef, openAt, close } = useAnchoredLayer();
  const timer = useRef<number | null>(null);

  const onMouseEnter = (e: React.MouseEvent<HTMLElement>): void => {
    // Measured synchronously — currentTarget is null by the time the timer fires.
    const rect = e.currentTarget.getBoundingClientRect();
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      openAt(rect);
    }, SHOW_DELAY_MS);
  };

  const onMouseLeave = (): void => {
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = null;
    close();
  };

  useEffect(() => {
    return () => {
      if (timer.current !== null) window.clearTimeout(timer.current);
    };
  }, []);

  const portal =
    anchor === null
      ? null
      : createPortal(
          <div
            ref={layerRef}
            role="tooltip"
            className="pointer-events-none fixed z-50 w-[264px] opacity-0 transition-opacity duration-100"
          >
            {content}
          </div>,
          document.body,
        );

  return { handlers: { onMouseEnter, onMouseLeave }, portal };
}
```

- [x] **Step 2: Verify the call sites still compile**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit && grep -c "useHoverTip" src/pages/detail/CallTree.tsx`
Expected: no tsc output, then `3` (one import + two call sites).

- [x] **Step 3: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/components/HoverTip.tsx
git commit -m "refactor(swarmery): HoverTip rides the shared anchored-layer hook"
```

---

### Task 3 — The glossary registry

**Files:** Create `web/src/lib/glossary.ts`

Every `short`, `actions` and `facts` entry below is derived from source that exists on `dev` —
`internal/handoff/handoff.go:23-41`, `cmd/swarmery/main.go:913-958`,
`web/src/pages/detail/HandoffCard.tsx:13`, `web/src/components/ProcBadge.tsx`,
`web/src/components/StopButton.tsx:5-9`, `web/src/components/KillButton.tsx:6`,
`web/src/components/AttachModal.tsx:1-6`, `web/src/api/types.ts:161`,
`internal/worktree/worktree.go:13-22`. Do not invent additions.

- [x] **Step 1: Write the registry**

```ts
// The single source of explainer copy for the dashboard. <Explain id="…"/> and
// <HowItWorks id="…"/> both read from here; docs/concepts.md carries the long
// form and is kept in lockstep by internal/docsfs/glossary_drift_test.go.
//
// Copy budget, enforced by review: `short` ≤ 220 chars, `actions` ≤ 4 entries.
// Anything longer belongs in the doc behind "Read more →".
//
// `tone` lives here rather than at the call site on purpose — a concept is
// either reference ('explain', renders "?") or a demand for operator action
// ('action', renders "!"), and it must read the same everywhere it appears.

export type Tone = 'explain' | 'action';

export interface Concept {
  /** Display name, also the heading text in docs/concepts.md. */
  term: string;
  /** 1–2 sentences: what this is. Always visible when the popover opens. */
  short: string;
  tone: Tone;
  /** What the operator should do about it. */
  actions?: string[];
  /** Numbered walkthrough — the "how it works" block. */
  steps?: { title: string; body: string }[];
  /** Hard numbers, paths and env vars worth having in reach. */
  facts?: { label: string; value: string }[];
  /** Deep link into the docs pane: /docs/{slug}#{anchor}. */
  doc?: { slug: string; anchor: string };
}

export const CONCEPTS = {
  handoff: {
    term: 'Handoff',
    short:
      'The daemon pre-wrote a continuation brief because this session crossed 150k tokens of context. It is a parachute, not a problem — nothing is wrong with the session.',
    tone: 'explain',
    actions: [
      'Keep going if the session is still sharp — the chip is informational.',
      'Commit or stash your work first; the brief describes state, it does not save it.',
      'Open the rail’s Handoff section, read the brief, then "copy resume command".',
      'Stop the session and run that command in a fresh terminal.',
    ],
    facts: [
      { label: 'threshold', value: '150k ctx' },
      { label: 'regenerates after', value: '+75k ctx' },
      { label: 'written to', value: '~/.swarmery/handoffs/<uuid>.md' },
      { label: 'disable', value: 'SWARMERY_HANDOFF=off' },
    ],
    doc: { slug: 'concepts', anchor: 'handoff' },
  },

  'fat-session': {
    term: 'Context footprint',
    short:
      'How full the model’s window is on the newest assistant turn (input + cache read + cache write). At a near-full window every further turn re-reads almost everything — this is the main cost driver.',
    tone: 'explain',
    actions: [
      'Amber (150k): consider /compact or splitting the work.',
      'Red (300k): every turn is now expensive — restart on a clean context.',
      'Plan several short sessions rather than one marathon.',
    ],
    facts: [
      { label: 'chip appears', value: '≥150k (amber)' },
      { label: 'danger', value: '≥300k (red)' },
      { label: 'handoff trigger', value: '150k' },
    ],
    doc: { slug: 'concepts', anchor: 'context-footprint' },
  },

  'proc-badge': {
    term: 'Orphaned / dead',
    short:
      '"orphaned" means the transcript is still live but the daemon can no longer see a matching process; "dead" means the process is gone. Either way nothing is advancing this session.',
    tone: 'action',
    actions: [
      'Reattach in the terminal where it was started, if that terminal is still open.',
      'Otherwise Kill the row to close it out — an orphaned row stays killable.',
      'If the work matters, resume from the session’s Handoff brief instead.',
    ],
    doc: { slug: 'concepts', anchor: 'orphaned-dead' },
  },

  'kill-vs-stop': {
    term: 'Stop vs Kill',
    short:
      'Stop is graceful: SIGTERM, escalated to SIGKILL by the server after a grace period, and the row is recorded as completed. Kill is immediate and records the row as killed.',
    tone: 'explain',
    actions: [
      'Prefer Stop — it lets the agent finish its current write.',
      'Stop needs no PID, so it also closes out a zombie row that Kill cannot touch.',
      'Kill is offered only for running or orphaned sessions.',
    ],
    doc: { slug: 'concepts', anchor: 'stop-vs-kill' },
  },

  'attach-detach': {
    term: 'Attach / Detach',
    short:
      'Attach wires a project into swarmery — merged settings entries, project.json, statusline and hooks. Detach is its exact mirror. Both preview the change before writing anything.',
    tone: 'explain',
    actions: [
      'Read the dry-run preview before confirming — it lists every file that would change.',
      'Lines starting with "!" flag foreign values the merge refused to overwrite; resolve those by hand.',
      'Detach restores from the .bak the attach wrote.',
    ],
    doc: { slug: 'concepts', anchor: 'attach-detach' },
  },

  'session-outcome': {
    term: 'Session outcome',
    short:
      'Your verdict on a finished session — success, fail, or abandoned. It is set by hand and never inferred, which is what makes it trustworthy in the analytics.',
    tone: 'explain',
    actions: [
      'Label sessions as you close them; unlabelled sessions are invisible to outcome analytics.',
      'Use "abandoned" for work you walked away from — it is not the same signal as "fail".',
    ],
    doc: { slug: 'concepts', anchor: 'session-outcome' },
  },

  'playbook-stages': {
    term: 'Playbooks',
    short:
      'A playbook is a selectable execution recipe: an ordered chain of stages, each run as its own headless pass, all sharing the task’s single worktree.',
    tone: 'explain',
    steps: [
      {
        title: 'Pick a recipe on the board',
        body: 'Every board task can select a playbook in its drawer (or at quick-entry). No selection means the standard recipe — a single implementation pass, identical to pre-playbook dispatch.',
      },
      {
        title: 'Stages run sequentially',
        body: 'The dispatcher runs each stage as its own headless pass in the task’s one worktree. {task_prompt} injects the task text, and {previous_stage_output} hands one stage’s full reply to the next — that’s how plan-first feeds its plan into implement, and review-heavy critiques the diff it just produced.',
      },
      {
        title: 'The verify knob sets the bar',
        body: 'Each playbook declares strict, normal, or off. Strict keeps the trajectory verifier’s default-FAIL wording (review-heavy uses it), normal is the usual bar, off skips verification entirely — no verdict is stamped.',
      },
      {
        title: 'Make it your own',
        body: 'Built-ins ship inside the daemon and are read-only. “Duplicate to project” copies the markdown into <project>/.claude/playbooks/ where its prompts become editable; a project file with the same name overrides the built-in. Frontmatter takes name, description, verify, and an optional model override.',
      },
    ],
    doc: { slug: 'concepts', anchor: 'playbooks' },
  },

  'verify-knob': {
    term: 'Verify level',
    short:
      'How hard the trajectory verifier judges a stage. Strict keeps the verifier’s default-FAIL wording, normal is the usual bar, off skips verification and stamps no verdict at all.',
    tone: 'explain',
    actions: [
      'Use strict for review stages, where a false pass is the expensive error.',
      'Use off only for stages with no reviewable output — it means no verdict, not a passing one.',
    ],
    doc: { slug: 'concepts', anchor: 'verify-level' },
  },

  worktree: {
    term: 'Task worktree',
    short:
      'Each board task gets one git worktree on its own swarm/<task-id> branch. Every stage of the playbook runs in that same worktree, so later stages see earlier stages’ edits.',
    tone: 'explain',
    actions: [
      'If dispatch reports a busy branch, the task branch is checked out elsewhere — resolve it by hand; the daemon will not silently rename.',
      'Never point a task at the repo root; the daemon refuses that outright.',
    ],
    doc: { slug: 'concepts', anchor: 'task-worktree' },
  },

  'planning-mode': {
    term: 'Planning Mode',
    short:
      'A headless planner interviews you one question at a time and writes a phased plan into the private workspace.',
    tone: 'explain',
    steps: [
      {
        title: 'Describe the idea',
        body: 'A headless planner session starts in this project’s repo — it sees the code, CLAUDE.md, and the core-pack planning agents.',
      },
      {
        title: 'Answer structured questions',
        body: 'The planner interviews you one question at a time — pick an option (or write your own) while the running plan rebuilds beside it after every answer.',
      },
      {
        title: 'Refine or proceed',
        body: '«Уточнити» steers the plan and the next questions; «Продовжуйте за планом» ends the interview and the planner writes the full plan.',
      },
      {
        title: 'The plan lands in the workspace',
        body: 'Phase-N docs with acceptance checkboxes are written to the private workspace — never the repo — and appear on the Plans page within seconds.',
      },
    ],
    doc: { slug: 'concepts', anchor: 'planning-mode' },
  },
} satisfies Record<string, Concept>;

export type ConceptId = keyof typeof CONCEPTS;
```

> Every `doc.anchor` is `slugify(term)` — lowercase, each run of non-alphanumeric characters
> collapsed to a single `-`, ends trimmed. So `Orphaned / dead` → `orphaned-dead` and
> `Attach / Detach` → `attach-detach`. Phase 3 generates heading ids with exactly that function and
> the drift test enforces the match, so a hand-written anchor that disagrees fails the build.

> The two `steps` arrays are **byte-identical copies** of the strings currently in
> `PlanningMode.tsx` and `Playbooks.tsx`, including the Ukrainian button labels in
> `planning-mode` step 3 — those quote real on-screen buttons
> (`web/src/pages/planning/RunningPlanPanel.tsx:125,133`) and must not be translated.

- [x] **Step 2: Type-check**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit`
Expected: no output.

- [x] **Step 3: Prove the type guard works**

Temporarily append `const _bad: ConceptId = 'nope';` to the file and re-run `npx tsc --noEmit`.
Expected: `Type '"nope"' is not assignable to type ...`. **Delete the line again.**

- [x] **Step 4: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/lib/glossary.ts
git commit -m "feat(swarmery): concept glossary registry for in-UI explainers"
```

---

### Task 4 — `<Explain>`

**Files:** Create `web/src/components/Explain.tsx`

- [x] **Step 1: Write the component**

```tsx
// The in-UI explainer affordance: a small "?" (reference) or "!" (needs action)
// circle that opens a popover with the concept's short definition, what to do
// about it, its hard numbers, and a deep link into /docs.
//
// Click-driven, not hover: this is something the user deliberately opens, so it
// is a real <button> with keyboard access and Escape-to-close. Hover-on-dense-
// data-rows stays HoverTip's job.

import { useCallback, useEffect, useId, useRef } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import { CONCEPTS, type Concept, type ConceptId } from '../lib/glossary';
import { useAnchoredLayer } from './useAnchoredLayer';

const TONE = {
  explain: {
    glyph: '?',
    button: 'border-line text-ink-faint hover:border-ink-dim hover:text-ink-dim',
    eyebrow: 'text-violet-400',
    card: 'border-violet-500/30',
  },
  action: {
    glyph: '!',
    button: 'border-amber-500/50 text-amber-500 hover:border-amber-500 hover:text-amber-400',
    eyebrow: 'text-amber-500',
    card: 'border-amber-500/40',
  },
} as const;

export function Explain({ id }: { id: ConceptId }): JSX.Element {
  // Annotated as Concept, NOT `(typeof CONCEPTS)[ConceptId]`: the latter is a
  // union of the literal entry types, and reading `.actions` off a member that
  // has no `actions` key is a type error. Widening to Concept makes every
  // optional field readable, which is exactly what this component needs.
  const concept: Concept = CONCEPTS[id];
  const tone = TONE[concept.tone];
  const panelId = useId();
  const btnRef = useRef<HTMLButtonElement | null>(null);
  const { anchor, layerRef, openAt, close } = useAnchoredLayer();
  const open = anchor !== null;

  const toggle = useCallback(
    (e: React.MouseEvent<HTMLButtonElement>): void => {
      // These chips live inside clickable cards and <Link> rows — never let the
      // explainer double as a navigation click.
      e.preventDefault();
      e.stopPropagation();
      if (open) close();
      else openAt(e.currentTarget.getBoundingClientRect());
    },
    [open, close, openAt],
  );

  // Escape + outside-pointer close. The guard keeps the button's own pointerdown
  // (which precedes its click) from closing the panel the click is about to open.
  useEffect(() => {
    if (!open) return;
    const onKey = (ev: KeyboardEvent): void => {
      if (ev.key === 'Escape') close();
    };
    const onPointerDown = (ev: PointerEvent): void => {
      const target = ev.target as Node | null;
      if (target !== null && (btnRef.current?.contains(target) === true || layerRef.current?.contains(target) === true)) return;
      close();
    };
    window.addEventListener('keydown', onKey);
    window.addEventListener('pointerdown', onPointerDown, true);
    return () => {
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('pointerdown', onPointerDown, true);
    };
  }, [open, close, layerRef]);

  const panel = !open
    ? null
    : createPortal(
        <div
          ref={layerRef}
          id={panelId}
          role="dialog"
          aria-label={concept.term}
          className={`fixed z-50 w-[300px] rounded-xl border ${tone.card} bg-surface px-3.5 py-3 opacity-0 shadow-lg transition-opacity duration-100`}
        >
          <div className={`font-mono text-[10.5px] tracking-[0.08em] uppercase ${tone.eyebrow}`}>
            {concept.term}
          </div>
          <p className="mt-1.5 text-[12px] leading-relaxed text-ink-2">{concept.short}</p>

          {concept.actions !== undefined && (
            <ul className="mt-2.5 space-y-1 border-t border-line pt-2.5">
              {concept.actions.map((a) => (
                <li key={a} className="flex gap-1.5 text-[11.5px] leading-relaxed text-ink-dim">
                  <span aria-hidden="true" className="text-ink-faint">
                    •
                  </span>
                  <span className="min-w-0">{a}</span>
                </li>
              ))}
            </ul>
          )}

          {concept.steps !== undefined && (
            <ol className="mt-2.5 space-y-1.5 border-t border-line pt-2.5">
              {concept.steps.map((s, i) => (
                <li key={s.title} className="text-[11.5px] leading-relaxed">
                  <span className="font-mono text-[10px] text-ink-faint">{i + 1}. </span>
                  <span className="font-semibold text-ink">{s.title}</span>
                  <span className="text-ink-dim"> — {s.body}</span>
                </li>
              ))}
            </ol>
          )}

          {concept.facts !== undefined && (
            <dl className="mt-2.5 flex flex-wrap gap-x-3 gap-y-1 border-t border-line pt-2.5 font-mono text-[10.5px]">
              {concept.facts.map((f) => (
                <div key={f.label} className="flex gap-1">
                  <dt className="text-ink-faint">{f.label}</dt>
                  <dd className="text-ink-dim">{f.value}</dd>
                </div>
              ))}
            </dl>
          )}

          {concept.doc !== undefined && (
            <Link
              to={`/docs/${concept.doc.slug}#${concept.doc.anchor}`}
              onClick={close}
              className="mt-2.5 inline-block font-mono text-[10.5px] text-brand hover:underline"
            >
              Read more →
            </Link>
          )}
        </div>,
        document.body,
      );

  return (
    <>
      <button
        ref={btnRef}
        type="button"
        onClick={toggle}
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        aria-label={`What is ${concept.term}?`}
        className={`inline-flex h-[15px] w-[15px] shrink-0 items-center justify-center rounded-full border align-middle font-mono text-[9.5px] leading-none transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand/60 ${tone.button}`}
      >
        {tone.glyph}
      </button>
      {panel}
    </>
  );
}
```

- [x] **Step 2: Type-check**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit`
Expected: no output.

- [x] **Step 3: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/components/Explain.tsx
git commit -m "feat(swarmery): <Explain> click-to-open concept popover"
```

---

### Task 5 — `<HowItWorks>` and the two page migrations

**Files:**
- Create `web/src/components/HowItWorks.tsx`
- Modify `web/src/pages/PlanningMode.tsx`
- Modify `web/src/pages/Playbooks.tsx`

- [x] **Step 1: Write the component**

Markup below is lifted **verbatim** from the two `<li>` blocks it replaces
(`PlanningMode.tsx` and `Playbooks.tsx` render identical `<li>` trees today). Only the `<ol>`
wrapper's outer classes differ between the two pages, so they come in through `className`.

```tsx
// The numbered "how it works" block that makes a feature page double as its own
// documentation. Steps come from the glossary so the copy has one home; the
// markup is unchanged from the two page-local copies this replaces.

import { CONCEPTS, type Concept, type ConceptId } from '../lib/glossary';

export function HowItWorks({
  id,
  className = '',
}: {
  id: ConceptId;
  className?: string;
}): JSX.Element | null {
  // Widened to Concept for the same reason as <Explain>: `steps` is optional,
  // and the union of literal entry types does not expose it on every member.
  const { steps }: Concept = CONCEPTS[id];
  if (steps === undefined) return null;
  return (
    <ol className={`grid gap-3 border-t border-line pt-5 sm:grid-cols-2 ${className}`}>
      {steps.map((step, i) => (
        <li key={step.title} className="flex gap-2.5">
          <span
            aria-hidden="true"
            className="mt-[1px] inline-flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-full border border-line font-mono text-[10px] text-ink-dim"
          >
            {i + 1}
          </span>
          <div className="min-w-0">
            <div className="text-[12.5px] font-semibold text-ink">{step.title}</div>
            <p className="mt-0.5 text-[12px] leading-relaxed text-ink-dim">{step.body}</p>
          </div>
        </li>
      ))}
    </ol>
  );
}
```

- [x] **Step 2: Migrate `PlanningMode.tsx`**

Delete the whole `const HOW_IT_WORKS: { title: string; body: string }[] = [ … ];` declaration
together with its two-line comment above it (`// How a planning run actually works, step by step …`).
Add the import next to the other component imports:

```tsx
import { HowItWorks } from '../components/HowItWorks';
```

Replace the `<ol …>{HOW_IT_WORKS.map(…)}</ol>` block — keeping the comment that precedes it — with:

```tsx
      {/* How it works — outside the state branches so the explainer stays visible
          during active runs and after the plan lands, not just on the intake screen. */}
      <HowItWorks id="planning-mode" className="mt-6 max-w-[80ch]" />
```

The original wrapper was `className="mt-6 grid max-w-[80ch] gap-3 border-t border-line pt-5 sm:grid-cols-2"`;
`grid gap-3 border-t border-line pt-5 sm:grid-cols-2` now comes from the component, leaving exactly
`mt-6 max-w-[80ch]` to pass in.

- [x] **Step 3: Migrate `Playbooks.tsx`**

Delete its `HOW_IT_WORKS` declaration and the three-line comment above it. Add:

```tsx
import { HowItWorks } from '../components/HowItWorks';
```

Replace its `<ol className="mt-6 grid gap-3 border-t border-line pt-5 sm:grid-cols-2">…</ol>` with:

```tsx
      <HowItWorks id="playbook-stages" className="mt-6" />
```

- [x] **Step 4: Verify no local copies survive**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && grep -rn "HOW_IT_WORKS" src/ | wc -l`
Expected: `0`.

- [x] **Step 5: Full build**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build`
Expected: `tsc --noEmit` silent, then a successful vite build.

- [x] **Step 6: Visual check in mock mode**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npm run screenshots`
Compare the Planning Mode and Playbooks captures against the same pages before the change — the
step blocks must be pixel-identical.

- [x] **Step 7: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/components/HowItWorks.tsx tools/swarmery/web/src/pages/PlanningMode.tsx tools/swarmery/web/src/pages/Playbooks.tsx
git commit -m "refactor(swarmery): one HowItWorks component sourced from the glossary"
```

---

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   (Go + React control plane lives in tools/swarmery)
Branch: create feat/ui-explainers-and-docs off dev before touching anything.

Read first, in this order:
  - <task-dir>/plan/README.md                       (design decisions 1–10)
  - tools/swarmery/web/src/components/HoverTip.tsx  (the hook you are refactoring)
  - tools/swarmery/web/src/pages/Playbooks.tsx      (lines ~20–40 and ~111–126)
  - tools/swarmery/web/src/pages/PlanningMode.tsx   (lines ~44–62 and ~598–616)

Execute Tasks 1–5 of phase-1-glossary-registry-and-explain.md in order, committing after each.

Rules:
  - tools/swarmery/web has NO JS test runner. Do not add vitest, jest, or any
    test dependency. The gates are `npx tsc --noEmit` and `npm run build`.
  - Copy the code blocks from the phase doc as written. They encode decisions
    (DOMRect not element; tone in the registry not the props; click not hover).
  - The <HowItWorks> markup must stay byte-identical to what the two pages
    render today — this is a deduplication, not a redesign.
  - Do not place <Explain> anywhere in the UI yet. That is phase 2.
  - The Ukrainian strings inside the planning-mode steps quote real on-screen
    buttons. Leave them exactly as they are.

Verify before reporting:
  cd tools/swarmery/web && npm run build
  grep -rn "HOW_IT_WORKS" src/ | wc -l     # must be 0
  grep -c "useHoverTip" src/pages/detail/CallTree.tsx   # must be 3

Report back: the five commit SHAs, the output of the three verification
commands, and anything in the codebase that contradicted this plan.
```

## Acceptance criteria

- [x] `web/src/components/useAnchoredLayer.ts` exists and is the only place viewport-clamp positioning is implemented; `HoverTip.tsx` contains no `useLayoutEffect`.
- [x] `useHoverTip`'s exported signature is unchanged and `CallTree.tsx` is not modified.
- [x] `web/src/lib/glossary.ts` exports `Concept`, `CONCEPTS` (ten entries) and a derived `ConceptId`.
- [x] Assigning an unknown string to `ConceptId` fails `npx tsc --noEmit` (proven and reverted in Task 3 step 3).
- [x] Exactly one concept has `tone: 'action'` — `proc-badge`.
- [x] Every `short` is ≤ 220 characters and every `actions` array has ≤ 4 entries.
- [x] `<Explain>` renders a `<button>` with `aria-expanded`, `aria-label`, and `aria-controls` when open.
- [x] The popover closes on Escape and on an outside pointer-down, and does not close-then-reopen when its own button is clicked.
- [x] `<Explain>`'s click never triggers navigation on a card that wraps it (`preventDefault` + `stopPropagation` present).
- [x] `grep -rn "HOW_IT_WORKS" src/` returns nothing.
- [x] Planning Mode and Playbooks render their step blocks identically to before the change (screenshot comparison).
- [x] `npm run build` passes.
