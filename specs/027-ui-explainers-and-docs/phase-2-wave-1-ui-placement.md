# Phase 2 — Wave-1 placement + `title=` migration

**Repo:** `/Volumes/Work/swarmery` · module `tools/swarmery`
**Branch:** `feat/ui-explainers-and-docs`
**Depends on:** Phase 1 (needs `<Explain>` and the registry)
**Estimate:** ~1.5h

---

## Objective

Put the ten wave-1 explainers where the vocabulary actually appears, and remove the native
`title=` tooltips that would otherwise fire alongside them.

## Ground rule: verify before editing

Another session commits to this repo concurrently — during planning the checkout moved from
`feat/phase-run-diagnostics` to `feat/plugin-drift-visibility` and a component disappeared between
two directory listings. **Every task below starts with a grep that proves the target still exists.**
If a grep returns nothing, stop and report rather than improvising a new location.

## Placement principle

Where a concept has its own component (`ContextBadge`, `HandoffChip`, `ProcBadge`), the explainer
goes **inside that component**, not at its call sites. `SessionCard` renders `HandoffChip` and
`ProcBadge` from two different layouts (a stacked card and a wide row); putting the explainer inside
means one edit covers both and they can never drift apart. Only one layout is mounted at a time, so
there is never a duplicate popover.

---

## Tasks

### Task 1 — `handoff` and `fat-session` in `SessionCard.tsx`

**Files:** Modify `web/src/components/SessionCard.tsx`

- [x] **Step 1: Confirm both targets exist**

Run:
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web
grep -n "function ContextBadge\|function HandoffChip" src/components/SessionCard.tsx
```
Expected: two lines, one per function. If either is missing, stop and report.

- [x] **Step 2: Add the import**

```tsx
import { Explain } from './Explain';
```

- [x] **Step 3: Wrap `ContextBadge`'s return and drop its `title`**

`ContextBadge` returns a single `<span>` carrying both a `title=` and a conditional className. Keep
the className expression exactly as it is, delete the `title` attribute (its text is now the
concept's `short` plus `actions`), and append the explainer:

```tsx
  return (
    <>
      <span
        className={`shrink-0 rounded-full border px-[7px] py-0.5 font-mono text-[10px] whitespace-nowrap ${
          danger ? 'border-red/40 bg-red/10 text-red' : 'border-amber/40 bg-amber/10 text-amber'
        }`}
      >
        {k}k ctx
      </span>
      <Explain id="fat-session" />
    </>
  );
```

Note the chip only renders past `CONTEXT_WARN` (150k), so this explainer never becomes a column of
icons down the list.

- [x] **Step 4: Rewrite `HandoffChip`**

Remove the `title=` attribute — its text is now the concept's `short` — and append the explainer:

```tsx
function HandoffChip({ session }: { session: Session }): JSX.Element | null {
  if (session.handoff == null) return null;
  return (
    <>
      <span className="shrink-0 rounded-full border border-violet-500/40 bg-violet-500/15 px-[7px] py-0.5 font-mono text-[10px] whitespace-nowrap text-violet-400">
        Handoff
      </span>
      <Explain id="handoff" />
    </>
  );
}
```

- [x] **Step 5: Verify both native tooltips are gone**

Run:
```bash
grep -n "A continuation handoff brief is ready\|Context window ~" src/components/SessionCard.tsx
```
Expected: no output. Both strings moved into `glossary.ts` in phase 1.

- [x] **Step 6: Type-check and commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/components/SessionCard.tsx
git commit -m "feat(swarmery): explainers on the handoff and context chips"
```

---

### Task 2 — `proc-badge` inside `ProcBadge.tsx`

**Files:** Modify `web/src/components/ProcBadge.tsx`

This is the one `tone: 'action'` explainer in wave 1 — it renders `!`, in amber.

- [x] **Step 1: Confirm the target**

Run: `grep -n "export function ProcBadge" src/components/ProcBadge.tsx`
Expected: one line.

- [x] **Step 2: Edit the component**

```tsx
import { Explain } from './Explain';

/** Renders an orphaned / dead badge, or null when the session is clean. */
export function ProcBadge({ session }: { session: Session }): JSX.Element | null {
  const kind = procBadgeKind(session);
  if (!kind) return null;
  return (
    <>
      <span
        className={`inline-flex items-center rounded border px-1.5 py-px font-mono text-[10px] font-medium ${BADGE_STYLES[kind]}`}
      >
        {kind}
      </span>
      <Explain id="proc-badge" />
    </>
  );
}
```

- [x] **Step 3: Type-check and commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/components/ProcBadge.tsx
git commit -m "feat(swarmery): action explainer on the orphaned/dead badge"
```

---

### Task 3 — `kill-vs-stop` in the Sessions page header

**Files:** Modify `web/src/pages/Sessions.tsx`

**Deliberately not on the row.** The obvious placement is beside each row's Stop/Kill control — and
that is wrong: `SessionCard`'s action slot renders for every live row *and* for every finished row
with a known PID, so a per-row explainer would stamp a `?` down the whole list for a distinction the
reader needs explained exactly once. `SessionDetail.tsx` renders neither button (verified: `grep -n
"StopButton\|KillButton" src/pages/SessionDetail.tsx` is empty), so the page header is the one place
that is both visible and singular.

This is also why `handoff`, `fat-session` and `proc-badge` *are* safe on the row: each of those chips
renders only in an exceptional state — `handoff` only when a brief exists, `proc-badge` only when the
process is orphaned or dead, `ContextBadge` only past 150k — so they are never a column of icons.

- [x] **Step 1: Confirm the heading**

Run: `grep -n "<h1" src/pages/Sessions.tsx`
Expected: one line (~247).

- [x] **Step 2: Add the import and the explainer**

```tsx
import { Explain } from '../components/Explain';
```

Add `inline-flex items-center gap-2` to the existing `<h1>` className and make the explainer its last
child:

```tsx
      <h1 className="inline-flex items-center gap-2 font-display text-[26px] font-medium tracking-[-0.01em] desk:text-[30px]">
        {/* existing heading content, unchanged */}
        <Explain id="kill-vs-stop" />
      </h1>
```

- [x] **Step 3: Type-check and commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/pages/Sessions.tsx
git commit -m "feat(swarmery): explain the stop-vs-kill distinction on the sessions header"
```

---

### Task 4 — `session-outcome` in the session detail header

**Files:** Modify `web/src/pages/SessionDetail.tsx`

- [x] **Step 1: Confirm the target**

Run: `grep -n "<OutcomePicker" src/pages/SessionDetail.tsx`
Expected: one line (around 509).

- [x] **Step 2: Add the import and the explainer**

```tsx
import { Explain } from '../components/Explain';
```

Wrap the picker in an inline-flex row:

```tsx
              <span className="inline-flex items-center gap-1">
                <OutcomePicker value={detail.outcome ?? null} onChange={setOutcome} />
                <Explain id="session-outcome" />
              </span>
```

- [x] **Step 3: Type-check and commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/pages/SessionDetail.tsx
git commit -m "feat(swarmery): explain the session outcome verdict"
```

---

### Task 5 — `attach-detach` in `ProjectActions.tsx`

**Files:** Modify `web/src/components/ProjectActions.tsx`

- [x] **Step 1: Confirm the targets**

Run: `grep -n "DetachModal\|AttachModal" src/components/ProjectActions.tsx`
Expected: two imports plus two render sites (~245 and ~256).

- [x] **Step 2: Find the trigger button that opens either modal**

Run: `grep -n "attach\|detach" src/components/ProjectActions.tsx`
Locate the button whose click sets the modal open (not the modal element itself).

- [x] **Step 3: Add the explainer beside that trigger**

```tsx
import { Explain } from './Explain';
```

Place `<Explain id="attach-detach" />` as the immediate sibling **after** the trigger button, inside
whatever flex row already holds it. If the trigger sits alone, wrap the pair:

```tsx
<span className="inline-flex items-center gap-1">
  {/* the existing trigger button, unchanged */}
  <Explain id="attach-detach" />
</span>
```

- [x] **Step 4: Remove a competing native tooltip, if that trigger has one**

Run: `grep -n 'title=' src/components/ProjectActions.tsx`

If — and only if — one of the hits is on the element that just received the `<Explain>`, delete that
`title` attribute. Leave every other `title=` in the file untouched.

- [x] **Step 5: Type-check and commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/components/ProjectActions.tsx
git commit -m "feat(swarmery): explain attach/detach on the project actions row"
```

---

### Task 6 — `playbook-stages`, `worktree`, `verify-knob`

**Files:**
- Modify `web/src/pages/Playbooks.tsx`
- Modify `web/src/workspace/PlaybookPicker.tsx`

- [x] **Step 1: Confirm the targets**

Run:
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web
grep -n "Playbooks</h1>" src/pages/Playbooks.tsx
grep -n "<VerifyChip verify={pb.verify} />" src/workspace/PlaybookPicker.tsx
```
Expected: one line each.

- [x] **Step 2: `Playbooks.tsx` — header explainer**

```tsx
import { Explain } from '../components/Explain';
```

```tsx
        <h1 className="inline-flex items-center gap-1.5 text-[15px] font-semibold text-ink">
          Playbooks
          <Explain id="playbook-stages" />
        </h1>
```

- [x] **Step 3: `Playbooks.tsx` — worktree explainer in the description**

The description paragraph already ends with "…runs its stages sequentially in one worktree.".
Append the explainer inside that `<p>`, after the final period:

```tsx
          Selectable execution recipes. A task picks one on the board; the dispatcher runs its stages
          sequentially in one worktree. <Explain id="worktree" /> Built-ins are read-only — duplicate
          one to edit its prompts.
```

- [x] **Step 4: `PlaybookPicker.tsx` — verify explainer**

```tsx
import { Explain } from '../components/Explain';
```

```tsx
    <div className="mt-1 flex items-start gap-1.5">
      <VerifyChip verify={pb.verify} />
      <Explain id="verify-knob" />
      <span className="font-mono text-[10px] leading-snug text-ink-faint">{pb.description}</span>
    </div>
```

- [x] **Step 5: Type-check and commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/pages/Playbooks.tsx tools/swarmery/web/src/workspace/PlaybookPicker.tsx
git commit -m "feat(swarmery): explainers for playbook stages, worktrees and the verify level"
```

---

### Task 7 — `planning-mode` header explainer

**Files:** Modify `web/src/pages/PlanningMode.tsx`

Phase 1 already made this page render its steps from the registry. This adds the compact popover to
the page header, so the concept is reachable while the wizard occupies the screen.

- [x] **Step 1: Confirm the header exists**

Run: `grep -n "Planning Mode" src/pages/PlanningMode.tsx | head -3`
Expected: at least one heading hit.

- [x] **Step 2: Add `<Explain id="planning-mode" />` beside that heading**

```tsx
import { Explain } from '../components/Explain';
```

Put it inside the heading element as the last child, adding `inline-flex items-center gap-1.5` to
whatever className that heading already carries:

```tsx
        <h1 className="inline-flex items-center gap-1.5 /* …existing classes, unchanged… */">
          Planning Mode
          <Explain id="planning-mode" />
        </h1>
```

- [x] **Step 3: Type-check and commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/pages/PlanningMode.tsx
git commit -m "feat(swarmery): planning-mode explainer in the page header"
```

---

### Task 8 — Whole-wave verification

- [x] **Step 1: Every concept is placed exactly once per surface**

Run:
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web
grep -rn '<Explain id=' src/ | sort
```
Expected: ten lines, each with a distinct `id=` value.

- [x] **Step 2: No orphaned concepts**

Every id in `glossary.ts` must be placed. Run:
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web
for id in handoff fat-session proc-badge kill-vs-stop attach-detach session-outcome playbook-stages verify-knob worktree planning-mode; do
  n=$(grep -rho "<Explain id=\"$id\"" src/ | wc -l | tr -d ' ')
  echo "$id: $n"
done
```
Expected: every line reports `1`.

- [x] **Step 3: Build**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build`
Expected: clean.

- [x] **Step 4: Manual interaction pass**

Run `make dev` from `tools/swarmery`, open the dashboard, and check on a real session card:
1. Clicking `?` on the Handoff chip opens the popover and **does not navigate** into the session.
2. Escape closes it; clicking elsewhere closes it; clicking the same `?` again closes it (no flicker).
3. Tab reaches the `?` button and Enter opens it.
4. The `!` on an orphaned badge is amber and visually distinct from every `?`.
5. "Read more →" navigates to `/docs/concepts#…` (the anchor itself only resolves after phase 3).

- [x] **Step 5: Commit any fixes**

```bash
cd /Volumes/Work/swarmery
git commit -am "fix(swarmery): explainer placement follow-ups"   # only if step 4 found something
```

---

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   (control plane in tools/swarmery)
Branch: feat/ui-explainers-and-docs  (phase 1 must already be committed on it)

Read first:
  - <task-dir>/plan/README.md
  - <task-dir>/plan/phase-1-glossary-registry-and-explain.md  (the <Explain> API)
  - tools/swarmery/web/src/lib/glossary.ts                    (the ten ids)

Execute Tasks 1–8 of phase-2-wave-1-ui-placement.md in order, committing after each.

Rules:
  - ANOTHER SESSION IS COMMITTING TO THIS REPO. Every task starts with a grep
    that proves the target still exists. If a grep comes back empty, STOP and
    report — do not invent a substitute location.
  - Where a concept owns a component (ContextBadge, HandoffChip, ProcBadge),
    the explainer goes INSIDE that component, never at its call sites.
  - Remove a native title= ONLY on an element that is getting an <Explain>.
    Leave every other title= in the codebase alone.
  - Do not restyle anything. The explainer is an addition, not a redesign.
  - Do not add concepts to glossary.ts. Ten ids, all of them already there.

Verify before reporting:
  cd tools/swarmery/web && npm run build
  grep -rn '<Explain id=' src/ | sort            # ten distinct ids, one each
  grep -rn 'A continuation handoff brief' src/   # must be empty

Report back: commit SHAs, the grep outputs, and the result of the manual
interaction pass in Task 8 step 4 (all five checks, pass/fail each).
```

## Acceptance criteria

- [x] All ten wave-1 concepts are placed; `grep -rn '<Explain id=' src/` shows each id exactly once.
- [x] `handoff`'s explainer lives inside `HandoffChip`, so both `SessionCard` layouts get it from one edit.
- [x] `SessionCard.tsx` no longer contains `A continuation handoff brief is ready` or `Context window ~`.
- [x] `kill-vs-stop` sits in the Sessions page header, **not** on the row — no explainer repeats down a list.
- [x] No `title=` attribute was removed from an element that did not receive an `<Explain>`.
- [x] Clicking an explainer inside a session card opens the popover without navigating to the session.
- [x] The popover closes on Escape, on outside click, and on a second click of its own button, with no flicker.
- [x] The `?` button is reachable by keyboard and opens on Enter.
- [x] `proc-badge` renders `!` in amber; all nine others render `?` in the neutral treatment.
- [x] `npm run build` passes.
