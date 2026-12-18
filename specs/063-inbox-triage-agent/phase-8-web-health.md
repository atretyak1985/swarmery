# Phase 8 — Web Health: friction states and count
Status: Done
**Covers:** SC-19, SC-20
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/inbox-triage-p8-web-health` off `main` (after phases 5 and 7 merged) · **Depends on:** 5, 7 · **Estimate:** 0.5 day

## Goal

On Health, every recurring error group shows what happened to it — untriaged, muted as noise, tracked, or fix proposed — the Friction tab counts only what is still untriaged, and the operator can unmute a group.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/api/types.ts` (`RetroErrorGroup`, `:1115`; the `Recommendation.rule` doc comment, `:1243`)
- Modify `tools/swarmery/web/src/api.ts` (add `unmuteFrictionGroup`, beside `fetchRetroFriction` at `:708`) and `tools/swarmery/web/src/mock/data.ts` (`retroFriction`, `:2503`)
- Modify `tools/swarmery/web/src/pages/health/healthModel.ts` (`repeatedErrors` `:180`, `frictionCount` `:185`) + `healthModel.test.ts`
- Modify `tools/swarmery/web/src/pages/Retro.tsx` (`ErrorGroupsPanel`, `:1496-1533`; its call site `:1795`)
- Modify `tools/swarmery/web/src/pages/health/HealthOverview.tsx` (the "Friction you can remove today" section, `:136-137`, `:162-197`) + `Health.test.tsx`

## Implementation Details

Types:
```ts
export type FrictionTriageState = 'untriaged' | 'muted' | 'tracked' | 'fix_proposed';
export interface FrictionTriage {
  state: FrictionTriageState;
  reason?: string;
  mutedUntil?: string;
  recommendationId?: number;
}
// RetroErrorGroup gains — optional, so a daemon older than phase 7 still renders:
//   triage?: FrictionTriage;
```
`api.ts`:
```ts
/** DELETE /api/retro/friction/mute?key= — the operator's "this is not noise". */
export async function unmuteFrictionGroup(key: string): Promise<void>;
```
Follow `patchRecommendation`'s error handling (`api.ts:843`); under `MOCK` it resolves at once.

`healthModel.ts`:
```ts
/** A group with no triage block (older daemon) counts as untriaged. */
export function triageStateOf(g: RetroErrorGroup): FrictionTriageState;
/** Repeated groups nobody has dealt with yet — what the tab counts and the overview offers. */
export function untriagedErrors(f: RetroFrictionResp): RetroErrorGroup[];
// frictionCount = uncoveredDenied(f).length + untriagedErrors(f).length
```
`repeatedErrors` keeps its meaning (count ≥ 2, any state) because the panel still lists every group; `untriagedErrors` filters it.

`ErrorGroupsPanel` (`Retro.tsx`):
- Order: untriaged first (by count), then `fix_proposed`, `tracked`, `muted`.
- One chip per row after the count, text + colour token, never colour alone:

| State | Chip | Extra |
|---|---|---|
| untriaged | none | — |
| muted | `noise · until <date>` (`text-ink-faint`) | expanded row shows the reason and a button `not noise` → `unmuteFrictionGroup(key)` then refetch |
| tracked | `tracked` (`text-blue`) | link `open in Inbox →` to `inbox?tab=advisor` under the current scope |
| fix_proposed | `fix proposed` (`text-green`) | same link |

- Muted rows render dimmed (`opacity-60`) and stay expandable.
- The panel needs an `onChanged: () => void` prop to refetch after an unmute; `Retro` passes its friction loader.
- An unmute error uses the inline dismissable `role="alert"` pattern (`src/pages/Board.tsx:345-360`).

`HealthOverview.tsx`: the "Same error N times in this window" card takes its group from `untriagedErrors(friction)[0]` instead of `repeatedErrors(friction)[0]`, so the overview never offers a group that is already muted or has a fix in the Inbox.

The Inbox link target: `Health` knows the project slug (`Health.tsx:127-128`, `placeHref('inbox', projectSlug)` at `:67`); pass the href down or rebuild it the same way.

## Copy-paste Agent Prompt

```
You are implementing phase 8 of the inbox-triage-agent plan in /Volumes/Work/swarmery (tools/swarmery/web).
Phases 5 and 7 are merged on main: GET /api/retro/friction returns a `triage` block per error group
({state, reason?, mutedUntil?, recommendationId?}) and DELETE /api/retro/friction/mute?key= unmutes.
Fresh worktree: git worktree add /Volumes/Work/swarmery-triage-p8 -b feat/inbox-triage-p8-web-health main

READ FIRST: tools/swarmery/web/src/pages/Retro.tsx lines 1410-1540 and 1554-1630 and 1770-1812;
tools/swarmery/web/src/pages/health/{Health.tsx,HealthOverview.tsx,healthModel.ts,healthModel.test.ts,Health.test.tsx};
tools/swarmery/web/src/api.ts lines 700-712 and 833-858; tools/swarmery/web/src/api/types.ts lines 1100-1140;
tools/swarmery/web/src/mock/data.ts around line 2503; tools/swarmery/web/src/pages/Board.tsx lines 340-362;
tools/swarmery/internal/api/retro.go (frictionTriageDTO from phase 7). Design: this phase doc.

TASKS
1. Types + unmuteFrictionGroup + mock friction data with one group in each of the four states.
2. healthModel: triageStateOf, untriagedErrors, frictionCount. Tests: a group without a triage block is
   untriaged; muted/tracked/fix_proposed groups are not counted; uncovered denials are still counted.
3. ErrorGroupsPanel: ordering, chips, muted reason, "not noise" button, Inbox link, onChanged refetch.
   Tests in Health.test.tsx: each state renders its chip text; clicking "not noise" calls unmuteFrictionGroup
   with the group key and refetches; a failed unmute shows the alert.
4. HealthOverview uses untriagedErrors; test that a muted top group is not offered.
5. Update the Recommendation.rule doc comment to mention T1/T2.

RULES: biome only — NEVER npx prettier. No new dependency. Keep every existing Health and Retro test green
without weakening it.

VERIFY:
  npm --prefix /Volumes/Work/swarmery-triage-p8/tools/swarmery/web run lint
  npm --prefix /Volumes/Work/swarmery-triage-p8/tools/swarmery/web run build
  npm --prefix /Volumes/Work/swarmery-triage-p8/tools/swarmery/web test

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, test counts, a text rendering of the panel with one group per state (VITE_MOCK=1).
No push/PR unless told.
```

## Dependencies

Phase 7 (the `triage` block and the unmute route) and phase 5 (shared Inbox link conventions; both phases edit `web/src/api/types.ts`).

## Acceptance Criteria

- [x] `frictionCount` counts uncovered denials plus untriaged repeated groups only, and a group with no `triage` block counts as untriaged (`npm test -- healthModel`).
- [x] The Friction panel shows a state chip for muted, tracked and fix-proposed groups, lists untriaged groups first, and shows a muted group's reason (`npm test -- Health`).
- [x] `not noise` calls `unmuteFrictionGroup` with the group key and the panel refetches; a failure is shown as an alert (`npm test -- Health`).
- [x] The overview's "same error" card never shows a group that is muted, tracked or fix-proposed (`npm test -- Health`).
- [x] `npm run lint`, `npm run build` and `npm test` exit 0 in `tools/swarmery/web` of the phase worktree.

## Notes

The Agents tab count stays what it is — the number of agents with runs in the window. A failing agent now becomes a `T2` recommendation, which the Advisor tab count and the Inbox already show; no second counter is added.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T07:10:00Z
areas: [web/src/pages/health, web/src/pages, web/src/api]
files: [web/src/pages/Retro.tsx, web/src/pages/health/healthModel.ts, web/src/pages/health/HealthOverview.tsx, web/src/api/types.ts, web/src/api.ts, web/src/mock/data.ts]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["Retro.tsx is 1800 lines and the panel shares state with the section loader", "Health tests fix a friction fixture without a triage block"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-10-06T19:15:00Z
note: written by the controller at close — the executor was told not to edit plan docs
files: [web/src/pages/Retro.tsx, web/src/pages/health/healthModel.ts, web/src/pages/health/HealthOverview.tsx, web/src/pages/health/Health.tsx, web/src/api/types.ts, web/src/api.ts, web/src/mock/data.ts]
size_band: M
duration_band: 30-90m
outcome: done
```

## Completion Report

**What shipped.** On Health → Friction every recurring error group shows what happened to it. A text chip after the count reads `noise · until <day>`, `tracked` or `fix proposed`; untriaged groups carry no chip and are listed first (then fix proposed, tracked, muted). A muted group's collapsed line is dimmed; expanded, it shows the reason and a `not noise` button that lifts the mute and reloads both the panel and the tab count. Tracked and fix-proposed groups link to the Inbox's advisor tab under the current scope (`/inbox?tab=advisor`, `/p/<slug>/inbox?tab=advisor`). The Friction tab counts uncovered denials plus untriaged groups only, and the overview's "Same error N times" card never offers a group that is muted, tracked or has a fix proposed. A daemon that sends no `triage` block still renders: every group is untriaged.

**Files (branch `feat/inbox-triage-p8-web-health`, worktree `/Volumes/Work/swarmery-triage-p8`; 9 paths; commit 66d0c5ad after the rebase onto main a50f0441; PR #494).** `web/src/api/types.ts` (`FrictionTriageState`, `FrictionTriage`, optional `RetroErrorGroup.triage`, T1/T2 in the rule comment), `web/src/api.ts` (`unmuteFrictionGroup`), `web/src/mock/data.ts`, `web/src/pages/health/healthModel.ts` (+test), `web/src/pages/Retro.tsx` (`ErrorGroupsPanel`, `TriageChip`), `web/src/pages/health/Health.tsx`, `HealthOverview.tsx`, `Health.test.tsx`. Diff: `reports/phase-8-diff.txt`.

**Verification (2026-10-06, on the reconciled tree).** `npm run lint` → "Checked 291 files … No fixes applied"; `npm run build` (`tsc --noEmit` + vite) → built; `npm test` → 56 files, 696 tests passed. Review: round 1 SPEC PASS / QUALITY FAIL, round 2 SPEC PASS / QUALITY PASS.

**Deviations.**
- Based on `main` instead of "after phases 5 and 7 merged": the phase touches no file phase 5 touched and reads the phase-7 block as optional, so it stands alone. The `not noise` button needs the phase 7 route to do anything.
- `Retro` gained two optional props, `inboxHref` and `onFrictionChanged`, and a narrow `loadFriction`: `Health` keeps its own friction state for the tab count, which would otherwise stay stale after an unmute.
- A triage state this client does not know (a newer daemon) is treated as untriaged — no chip, counted (review 1: it rendered as "fix proposed" and left the count).
- `unmuteFrictionGroup` resolves on a 404: the group is not muted, which is what was asked for, and the panel refetches (review 1: a stale row and a repeating error).
- One unmute at a time: every `not noise` button is disabled while one is in flight.
- The "until" day is the viewer's local day of the instant the mute ends.

**Where reality diverged.** The first dispatch landed in the primary checkout instead of an isolated worktree; the executor noticed, stopped without changing anything, and was re-dispatched with explicit worktree isolation.

**Follow-ups (not fixed).** The 404 branch of `unmuteFrictionGroup`, the local-day conversion and the "only the collapsed line is dimmed" rule have no direct test. A window or scope change while a DELETE is in flight can let the old-range refetch land last (pre-existing pattern in `Retro.tsx`). Not looked at in a browser.

**Blocked calls.** One: the first executor's `git checkout --detach` in the primary checkout failed on `index.lock` — which is what stopped it from detaching the operator's branch.

**Delegation cost.** Two executor dispatches (the first stopped at step 0: 60k tokens; the second did the work: 96k), two reviews (54k and about 50k); the fix round was done by the controller.

**What would have made this cheaper.** Passing `isolation: "worktree"` on the first dispatch, and stating in the plan how an unknown triage state must render.
