# Step 03 — Overview hero counts only running; stuck surfaced; spine tri-state

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/swarmery-session-tri-state` · **Depends on:** step 02 (`lib/sessionState.ts`) · **Estimate:** 2 h

⚠️ `Overview.tsx` has foreign uncommitted edits in the primary checkout (33 insertions, another workstream). Work in the worktree off `main`; if those edits land on `main` first, rebase and re-verify the touched regions — the line numbers below are from `main` as of 2026-07-21 and the shapes (not offsets) are what matters.

## Objective

The hero sentence stops lying: "N agents are still working" counts only `running`; stuck sessions get their own amber fragment; the ad-hoc zombie heuristics (`LIVE_STATUSES`, `LIVE_STALE_MS`, `isLiveNow`) are replaced by the shared `sessionState` helper; spine rows use the same tri-state.

## Read first

- `tools/swarmery/web/src/pages/Overview.tsx` — regions: freshness heuristics (lines 45-62), `HeroHeadline` (89-131), `spineKind`/`statusLabel` (243-280), spine filter (~426), `activeCount` + hero usage (~767-776)
- `tools/swarmery/web/src/lib/sessionState.ts` — from step 02

## Steps

- [ ] **1. Replace the freshness heuristics** (Overview.tsx lines 45-62). Delete `LIVE_STATUSES`, `LIVE_STALE_MS`, and `isLiveNow`; keep `sessionDay`. Add:

```ts
import { sessionState, useNowMs, type SessionState } from '../lib/sessionState';

// Tri-state replaces the old status-set + 12h-zombie heuristic: stuck/done
// now come from procwatch liveness + quiet time, so no startedAt cutoff.
```

Every former `isLiveNow(s)` call site becomes a check against `sessionState(s, nowMs)` (see steps 3-5). The component already re-renders via WS pushes; add `const nowMs = useNowMs();` in `OverviewPage` (and pass it down where needed) so the 30-min stuck boundary shows up without an event.

- [ ] **2. HeroHeadline gains a stuck fragment** (lines 89-131). Add a `stuck: number` prop and render it between `activePart` and `pendingPart`:

```tsx
function HeroHeadline({
  active,
  stuck,
  pending,
  errors,
}: {
  active: number;
  stuck: number;
  pending: number;
  errors: number;
}): JSX.Element {
  const activePart =
    active === 0 ? (
      'Nothing is running.'
    ) : active === 1 ? (
      <>
        One agent is <em className="not-italic text-green">still working</em>.
      </>
    ) : (
      <>
        {active} agents are <em className="not-italic text-green">still working</em>.
      </>
    );
  const stuckPart =
    stuck === 0 ? null : (
      <span className="text-amber">
        {' '}
        {stuck === 1 ? 'One session looks stuck.' : `${String(stuck)} sessions look stuck.`}
      </span>
    );
  // pendingPart / errorsPart unchanged
  return (
    <h1 className="mt-3.5 max-w-[20ch] text-balance font-display text-[28px] leading-[1.16] font-medium tracking-[-0.015em] desk:text-[38px]">
      {activePart}
      {stuckPart}
      {pendingPart}
      {errorsPart}
    </h1>
  );
}
```

- [ ] **3. Counts** (near line 767). Replace `const activeCount = (sessions ?? []).filter(isLiveNow).length;` with:

```ts
const states = (sessions ?? []).map((s) => sessionState(s, nowMs));
const activeCount = states.filter((st) => st === 'running').length;
const stuckCount = states.filter((st) => st === 'stuck').length;
```

and pass it: `<HeroHeadline active={activeCount} stuck={stuckCount} pending={pendingCount} errors={stats.errors} />`.

- [ ] **4. Spine kind + label** (lines 243-280). Derive from the tri-state, keeping killed visibly red:

```ts
type SpineKind = 'active' | 'stuck' | 'error' | 'done';

function spineKind(s: Session, nowMs: number): SpineKind {
  if (s.status === 'killed') return 'error';
  const st = sessionState(s, nowMs);
  if (st === 'running') return 'active';
  if (st === 'stuck') return 'stuck';
  return 'done';
}

function statusLabel(s: Session, nowMs: number): string {
  if (s.status === 'waiting_approval') return 'waiting';
  if (s.status === 'killed') return 'error';
  const st = sessionState(s, nowMs);
  return st === 'running' ? 'working' : st === 'stuck' ? 'stuck' : 'done';
}
```

`NodeDot`: add the stuck arm — `kind === 'stuck' ? 'border-amber' : …` (no pulse). `chipTone` in `SpineRow`: add `kind === 'stuck' ? 'border-amber/40 text-amber' : …`. Thread `nowMs` into `SpineRow` via props.

- [ ] **5. Spine filter** (~line 426). Replace `(isLiveNow(s) || sessionDay(s) === today)` with:

```ts
.filter((s) => (sessionState(s, nowMs) !== 'done' || sessionDay(s) === today) && matchesQuery(s))
```

Running and stuck rows always show (a stuck overnight session is exactly what you want to see and kill); done rows only if they belong to today. This deletes the "12h zombie" comment block for good.

- [ ] **6. Typecheck + build**

Run: `cd tools/swarmery/web && npm run build`
Expected: clean. `grep -n "isLiveNow\|LIVE_STALE_MS\|LIVE_STATUSES" src/pages/Overview.tsx` → no matches.

- [ ] **7. Manual verification on :7777**

- Hero counts match your intuition: only genuinely-active sessions in "still working"; open-but-abandoned terminals appear as the amber stuck fragment.
- Spine: stuck rows amber with a Kill available via their detail page; yesterday-started stuck sessions visible, yesterday's done sessions absent.

- [ ] **8. Commit, push, PR**

```bash
git add tools/swarmery/web/src/pages/Overview.tsx
git commit -m "feat(swarmery-web): overview hero counts running only; stuck sessions surfaced"
git push -u origin feat/swarmery-session-tri-state
gh pr create --base main --title "feat(swarmery): tri-state session model + graceful stop" \
  --body "running/stuck/done derived from procwatch liveness + quiet time; POST /sessions/{id}/stop; hero no longer counts idle zombies. Plan: workspace 2026-07-21-session-states-simplification."
```

## Copy-paste agent prompt

```
Repo /Volumes/Work/swarmery, branch feat/swarmery-session-tri-state (steps 01-02 already on it).

Read first: tools/swarmery/web/src/pages/Overview.tsx (lines 40-70, 87-135, 240-360, 420-445, 755-780)
and tools/swarmery/web/src/lib/sessionState.ts.

Task: implement the 8 checkbox steps in
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/session-states-simplification/plan/step-03-overview-hero-spine.md.
Line numbers are from main@2026-07-21 — match on code shape if drifted.

Verify: npm run build clean; grep proves isLiveNow/LIVE_STALE_MS/LIVE_STATUSES are gone;
manual hero + spine checks on localhost:7777.
Report back: build tail, hero sentence before/after with live counts, PR URL.
```

## Acceptance criteria

- [ ] Hero "still working" count excludes idle/stuck sessions (verified live against /sessions)
- [ ] Stuck sessions produce the amber hero fragment and amber spine rows
- [ ] `grep -n "isLiveNow\|LIVE_STALE_MS\|LIVE_STATUSES" src/pages/Overview.tsx` → empty
- [ ] `npm run build` green; PR open against main with steps 01-03
