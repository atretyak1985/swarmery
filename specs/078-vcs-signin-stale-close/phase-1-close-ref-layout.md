# Phase 1 — Red-first test + layout-phase close ref
Status: Done
**Repo:** `swarmery` (`/Volumes/Work/swarmery`) · **Branch:** `fix/vcs-signin-close-ref` (from `origin/main`) · **Depends on:** — · **Estimate:** 1-2 h
**Verify:** off
**Review:** off

## Goal

Prove with a deterministic test that an Escape pressed in the commit that first shows
"Signed in as …" makes `VcsSignInDialog` call `onClose(false)`. Then fix it by syncing
`closeRef` in the layout phase, so that `VcsAuthBanner` re-checks the daemon after every
successful sign-in, whichever way the dialog is closed.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/components/VcsSignInDialog.tsx`:
  - line 24: add `useLayoutEffect` to the `react` import;
  - lines 88-92: the `closeRef` sync moves from `useEffect` to `useLayoutEffect`;
  - update the comment at line 88 to say why the sync runs in the layout phase.
- Modify `tools/swarmery/web/src/components/VcsSignInDialog.test.tsx`: add one case in `describe('VcsSignInDialog — token')`, after the existing `an accepted token ends signed in` (lines 220-231).
- Nothing else. `tools/swarmery/web/scripts/repeat-vitest.sh` and `scripts/tests/under-load.sh` already exist on origin/main. Use them, do not edit them.

## Implementation Details

**The window (origin/main `33d37463`).**
- `signedIn` is derived at :87.
- The passive effect at :90-92 assigns `closeRef.current = () => onClose(signedIn)`.
- The mount-once listener at :95-115 calls `closeRef.current()` on Escape (:102).

Between the DOM commit that shows "Signed in as octocat." and the passive-effect flush,
the ref still holds the closure from the previous commit, `onClose(false)`. The backdrop
(:245), × (:262) and Done (:386) handlers are render-time closures, so they are not affected.

**Deterministic test.** This mirrors `tools/swarmery/web/src/pages/Memory.test.tsx:98-137`.
React calls a `<Profiler onRender>` callback during the commit's layout pass: after the
subtree's layout effects, before any passive effect. A probe that dispatches Escape from
there hits exactly the window a loaded runner hits between `findByText` resolving and
`fireEvent`. Add this case. Import `Profiler` from `react`. Import `waitFor` from the same
module that `Memory.test.tsx` imports it from, adding it to the existing `../test/render`
import if that module re-exports it.

```tsx
// The load flake from dispatch-race-load-flakes phase 6, reproduced without load:
// Escape lands in the commit that first shows the sign-in, before React has
// flushed that commit's passive effects. The probe is a Profiler onRender
// callback, so it runs in the commit's layout phase.
it('an Escape in the commit that first shows the sign-in reports signed in', async () => {
  api.submitVcsToken.mockResolvedValue({ status: 'ok', login: 'octocat' });
  const onClose = vi.fn();
  let fired = false;
  const probe = (): void => {
    if (fired || screen.queryByText('Signed in as octocat.') === null) return;
    fired = true;
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
  };
  render(
    <Profiler id="vcs-sign-in" onRender={probe}>
      <VcsSignInDialog projectId={3} vcs={vcs()} onClose={onClose} />
    </Profiler>,
  );
  fireEvent.click(screen.getByRole('tab', { name: 'Token' }));
  fireEvent.change(screen.getByLabelText('Personal access token'), { target: { value: 'tok-123' } });
  fireEvent.click(screen.getByRole('button', { name: 'Save token' }));
  await waitFor(() => expect(fired).toBe(true));
  expect(onClose).toHaveBeenCalledTimes(1);
  expect(onClose).toHaveBeenCalledWith(true);
});
```

Expected red on unmodified source: `expected "vi.fn()" to be called with arguments: [ true ]`, with the mock having received `false`.

**Fix (D2 in the README).**

```tsx
// Latest values for the mount-once keyboard effect. Synced in the layout
// phase: a passive effect leaves the commit that first shows "Signed in"
// with the previous closure, so an Escape in that gap closed as not signed in.
const closeRef = useRef<() => void>(() => onClose(false));
useLayoutEffect(() => {
  closeRef.current = () => onClose(signedIn);
});
```

Choose `useLayoutEffect` over assigning the ref during render. It is the same primitive as
the precedent fix (`tools/swarmery/web/src/pages/plans/PhasePanel.tsx:90`). It runs before
any input event and before the Profiler probe. It writes no ref during render, which
concurrent rendering could leave pointing at a discarded render. Leave the listener effect
(:95-115) as a passive `useEffect`: it installs once at mount, long before any sign-in.

**STOP rule.** If the new case is GREEN on the unmodified source, the hypothesis is wrong.
Ship no source change. Paste the green output and stop with outcome `blocked`. In the
report, describe the next diagnostic: run the original case 30× under load with
`chaiConfig.truncateThreshold = 0` and record the step that fails.

## Copy-paste Agent Prompt

```
You are executing phase 1 of the vcs-signin-stale-close plan. The plan doc (THIS file) is the
phase doc path the execution contract gave you. Read its "Implementation Details" before editing.

Setup (one command per Bash call; never edit the shared checkout /Volumes/Work/swarmery):
  git -C /Volumes/Work/swarmery fetch origin main
  git -C /Volumes/Work/swarmery worktree add /Volumes/Work/swarmery-wt/vcs-signin-close -b fix/vcs-signin-close-ref origin/main
  npm --prefix /Volumes/Work/swarmery-wt/vcs-signin-close/tools/swarmery/web ci
Run a real `npm ci`. NEVER symlink node_modules from another checkout.
W=/Volumes/Work/swarmery-wt/vcs-signin-close

Read first:
  $W/tools/swarmery/web/src/components/VcsSignInDialog.tsx (lines 71-116)
  $W/tools/swarmery/web/src/components/VcsSignInDialog.test.tsx (whole file)
  $W/tools/swarmery/web/src/pages/Memory.test.tsx (lines 1-20 and 98-137, the Profiler probe precedent)
  $W/tools/swarmery/web/src/pages/plans/PhasePanel.tsx (lines 85-95, the useLayoutEffect precedent)
  $W/tools/swarmery/web/src/test/render.tsx

Tasks:
1. Add the probe test from Implementation Details to VcsSignInDialog.test.tsx. Do not touch
   VcsSignInDialog.tsx yet. Run it on the unmodified source:
     bash $W/tools/swarmery/web/scripts/repeat-vitest.sh 1 src/components/VcsSignInDialog.test.tsx
   It must FAIL on the new case, with onClose called with false. Paste the failure.
   If it passes, follow the STOP rule in Implementation Details.
2. Apply the fix in VcsSignInDialog.tsx: add useLayoutEffect to the react import, move the
   closeRef sync at lines 88-92 to useLayoutEffect, and update the comment. Re-run task 1's
   command. It must pass.
3. Commit the test and the fix together, with explicit paths:
     git -C $W add tools/swarmery/web/src/components/VcsSignInDialog.tsx tools/swarmery/web/src/components/VcsSignInDialog.test.tsx
     git -C $W commit -m "fix(web): sync VcsSignInDialog close handler in the layout phase"
4. Verify, one command per Bash call:
     bash $W/scripts/tests/under-load.sh -- bash $W/tools/swarmery/web/scripts/repeat-vitest.sh 30 src/components/VcsSignInDialog.test.tsx
     npm --prefix $W/tools/swarmery/web test
     npm --prefix $W/tools/swarmery/web run build
     npm --prefix $W/tools/swarmery/web run lint
   If run k/30 fails, record the test name and failing step. Fix only what is in this file's
   scope; for anything else, report and stop.

Formatting: biome only. Biome's formatter is disabled in tools/swarmery/web/biome.json, so
`npm run lint` is the gate. NEVER run npx prettier: it breaks the glossary drift test.
Use /usr/bin/grep -F for literal greps (the session's grep is ugrep).

Do NOT:
- change the ref-in-passive-effect instances in Drawer.tsx, SplitPane.tsx, ui.tsx,
  SessionDetail.tsx or useReverify.ts (README scope note);
- touch VcsAuthBanner.tsx;
- add timers, retries, sleeps or a raised asyncUtilTimeout to the test;
- assign the ref during render;
- push, open a PR or merge.

TICK CONTRACT: at phase start, flip `Status:` to `In progress`. After reading the code and
before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`.
The moment a task's verification passes, edit THIS phase doc and flip every Acceptance
Criteria checkbox that the task satisfies from `- [ ]` to `- [x]`: one edit per task,
immediately, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick
them, and do not attempt them (no push, no PR, no merge). You are done when every other
criterion is ticked. Then fill `## Completion Report` (50 lines at most):
- what shipped, with the commit SHA;
- the red output from task 1 and the green output from task 2;
- the repeat-vitest summary line and the test/build/lint results;
- deviations, plus a "Where reality diverged" paragraph if the work departed from the forecast;
- the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence
  **What would have made this cheaper**. Word them as in the workspace-plans skill's
  resources/plan-format.md, and write each one out even when the answer is "none" or
  "Nothing, it was already minimal".

Report back: branch, commit SHA, task 1 red output, repeat-vitest summary line, gate exit codes.
```

## Dependencies

None. `scripts/tests/under-load.sh` and `tools/swarmery/web/scripts/repeat-vitest.sh` are already on origin/main.

## Acceptance Criteria

- [x] The new probe case fails on unmodified `VcsSignInDialog.tsx` with `onClose` called with `false`; the failure output is pasted in the Completion Report
- [x] The probe case passes after the fix: `bash /Volumes/Work/swarmery-wt/vcs-signin-close/tools/swarmery/web/scripts/repeat-vitest.sh 1 src/components/VcsSignInDialog.test.tsx` prints `repeat-vitest: 1/1 green`
- [x] `/usr/bin/grep -nF -B1 "closeRef.current = () => onClose(signedIn)" /Volumes/Work/swarmery-wt/vcs-signin-close/tools/swarmery/web/src/components/VcsSignInDialog.tsx` shows `useLayoutEffect(() => {` on the preceding line
- [x] `/usr/bin/grep -cF "<Profiler" /Volumes/Work/swarmery-wt/vcs-signin-close/tools/swarmery/web/src/components/VcsSignInDialog.test.tsx` prints `1`, and the case contains no `setTimeout`, `advanceTimers` or `sleep`
- [x] `bash /Volumes/Work/swarmery-wt/vcs-signin-close/scripts/tests/under-load.sh -- bash /Volumes/Work/swarmery-wt/vcs-signin-close/tools/swarmery/web/scripts/repeat-vitest.sh 30 src/components/VcsSignInDialog.test.tsx` prints `repeat-vitest: 30/30 green`
- [x] `npm --prefix /Volumes/Work/swarmery-wt/vcs-signin-close/tools/swarmery/web test` exits 0
- [x] `npm --prefix /Volumes/Work/swarmery-wt/vcs-signin-close/tools/swarmery/web run build` exits 0
- [x] `npm --prefix /Volumes/Work/swarmery-wt/vcs-signin-close/tools/swarmery/web run lint` exits 0
- [x] `git -C /Volumes/Work/swarmery-wt/vcs-signin-close diff --name-only origin/main...HEAD` lists exactly `VcsSignInDialog.tsx` and `VcsSignInDialog.test.tsx` under `tools/swarmery/web/src/components/`
- [x] `git -C /Volumes/Work/swarmery-wt/vcs-signin-close log -1 --format=%s` starts with `fix(web):`
- [x] [LAND] PR for `fix/vcs-signin-close-ref` merged into main

## Notes

- Product impact: `VcsAuthBanner.tsx:122-128` re-checks the daemon only on `signedIn === true`.
  The stale `false` closes the dialog and leaves the "not signed in" banner up until the next
  ordinary reload. A human rarely lands an Escape in the gap, but nothing rules it out on a busy
  main thread. The fix also removes the window a fast test can hit.
- Other instances of the same pattern are listed in the README scope note. They stay out of this phase.

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T09:00:00Z
areas: [tools/swarmery/web/src/components]
files: [tools/swarmery/web/src/components/VcsSignInDialog.tsx, tools/swarmery/web/src/components/VcsSignInDialog.test.tsx]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["probe is green on unmodified source (STOP rule)", "30x under-load loop trips an unrelated cold-render findBy timeout", "npm ci on a loaded machine is slow"]
confidence: 0.75
```

## Completion Report

**Shipped:** commit `4e105d28` on `fix/vcs-signin-close-ref`, based on origin/main `1f49da56`. Worktree: `/Volumes/Work/swarmery/.claude/worktrees/agent-a7e651225249e6791`, used instead of `/Volumes/Work/swarmery-wt/vcs-signin-close`. 2 files changed, +33/−4.
- `tools/swarmery/web/src/components/VcsSignInDialog.tsx`: the `closeRef` sync moves from a passive `useEffect` to `useLayoutEffect` (`:92-93`). The comment now says why it runs in the layout phase.
- `tools/swarmery/web/src/components/VcsSignInDialog.test.tsx`: adds the case `an Escape in the commit that first shows the sign-in reports signed in`. A `<Profiler onRender>` probe dispatches Escape in the first commit that shows "Signed in as octocat.". The case uses no timers.

**Red on the unmodified source** (red on 2 of 2 runs, without load):
```
 FAIL  src/components/VcsSignInDialog.test.tsx > VcsSignInDialog — token > an Escape in the commit that first shows the sign-in reports signed in
AssertionError: expected "vi.fn()" to be called with arguments: [ true ]
  1st vi.fn() call:
  [
-   true,
+   false,
  ]
Number of calls: 1
 ❯ src/components/VcsSignInDialog.test.tsx:256:21
      Tests  1 failed | 11 passed (12)
repeat-vitest: failed on run 1/1
```

**Green after the fix:**
- `Tests 12 passed (12)`, `repeat-vitest: 1/1 green`.
- Under load: `repeat-vitest: 30/30 green`. The 1-minute load average was 19.85 before the burners started and 29.47–33.01 during the run, on 16 CPUs.
- `npm test` exits 0: 105 files, 1114 tests.
- `npm run build` exits 0.
- `npm run lint` exits 0: 388 files, no findings.
- The diff touches only the two files above, and the commit subject starts with `fix(web):`.

**Impact:** `VcsAuthBanner.tsx:122-128` calls `recheck()` only on `onClose(true)`. A user who pressed Escape right after signing in kept seeing the "not signed in" banner until the next ordinary reload. The bug reproduces deterministically, so it is a real logic gap and not only a flake under load.

**Deviations:** the harness worktree was used instead of the doc's path. The orchestrator re-verified the commit stat, the `useLayoutEffect` grep, the red output and the 30/30 log before applying the ticks.

**Forecast posterior** (written 2026-10-19T13:44:55Z, before the first edit; added late): size S, 30–90 min, done, confidence 0.75. Neither risk happened.

**Delegation cost:** none (leaf mode).

**Landed:** PR #604 merged into main 2026-10-19T14:25:24Z as `d0305b55` (`gh api repos/atretyak1985/swarmery/pulls/604 --jq .merged` → `true`, base `main`).
