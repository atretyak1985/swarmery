# VcsSignInDialog: Escape right after sign-in reports "not signed in"

**Started:** 2026-10-19 · **Status:** archived

## Objective

Close the stale-closure window in the dashboard's code-host sign-in dialog. Prove the
window with a deterministic red-first test, then fix it. Today an Escape pressed in the
commit that first shows "Signed in as …" can call `onClose(false)`. The banner then skips
its fresh re-check and keeps saying "not signed in" until the next ordinary reload.

Source: follow-up 1 of the archived plan
`/Volumes/Work/swarmery-workspace/swarmery/workspace/archive/2026/10/18/dispatch-race-load-flakes/plan/SUMMARY.md`.
Under load (about 170 on 16 CPUs), `VcsSignInDialog.test.tsx > VcsSignInDialog — token > an accepted token ends signed in`
failed once at line 229: `expected "vi.fn()" to be called with arguments: [ true ]`, but the mock got `false`.
Run alone, the same test passed 20/20.

## Verified facts (origin/main `33d37463`, read with `git show`)

- `tools/swarmery/web/src/components/VcsSignInDialog.tsx`:
  - :87 `const signedIn = device.kind === 'ok' || tokenState.kind === 'ok';` is derived during render.
  - :89 `const closeRef = useRef<() => void>(() => onClose(false));`
  - :90-92 a passive `useEffect` with no deps assigns `closeRef.current = () => onClose(signedIn);`.
  - :95-115 a mount-once passive `useEffect` installs a capture-phase `window` `keydown` listener. Escape calls `closeRef.current()` (:102).
  - :245, :262 and :386: the backdrop, the × button and Done call `onClose` directly from render-time closures, so they are always current. **Only the Escape path reads the ref.**
- Root cause: **confirmed from the code; not yet reproduced.** The commit that renders "Signed in as octocat." has already updated the DOM, but the effect at :90 has not run until React flushes passive effects. The `tokenState` update arrives on a default lane from a promise callback, so React schedules that flush as a separate Scheduler task. RTL's `findByText` resolves from a MutationObserver tick and runs a `setTimeout(0)` drain. On a loaded runner that drain can finish before the Scheduler task. Escape then reads the ref from the previous commit and calls `onClose(false)`. The phase must prove this red-first before shipping any fix.
- Callers that act on the boolean. There is one product caller, `tools/swarmery/web/src/components/VcsAuthBanner.tsx:122-128`:
  `onClose={(signedIn) => { setDialogOpen(false); if (signedIn) recheck(); }}`.
  `recheck` (:89-92) sets `checking` and calls `reload()` from `useProjectVcs`, which re-asks the daemon past its 60 s cache. On `false`, the dialog closes with no re-check, so a user who just signed in still sees the "not signed in" banner. The only other caller is `VcsSignInDialog.test.tsx:71`.
- Precedent: the flaky-tests plan, `archive/2026/10/14/flaky-tests/plan/phase-2-web-races.md`.
  - `PhasePanel.tsx:89-91` now syncs `handlers.current` in `useLayoutEffect`.
  - `Memory.test.tsx:98-137` proves this kind of race deterministically with a `<Profiler onRender>` probe. The probe acts inside the commit's layout phase, before passive effects flush.

## Architecture decisions

- **D1 — the test uses a Profiler probe, not timing.** Wrap the dialog in `<Profiler id="vcs" onRender={probe}>`. The probe dispatches one `Escape` `keydown` on `window` in the first commit whose DOM shows "Signed in as octocat.". React calls `onRender` in the commit's layout pass, after the children's layout effects and before any passive effect. So the test is red against :90's `useEffect` and green against `useLayoutEffect`, with no fake timers and no load.
- **D2 — the fix uses `useLayoutEffect`, not a render-time assignment.**
  - It is the same primitive as the precedent fix in `PhasePanel.tsx:90`, for the same class of bug.
  - It runs before the browser can deliver any input event and before the Profiler probe.
  - It writes no ref during render. React discourages render-time ref writes, and under concurrent rendering a discarded render could leave the ref pointing at a closure that never committed.
  - The codebase does contain render-time writes (`PluginConfigModal.tsx:268`, `lib/ws.ts:115`). They are tolerated here, not a precedent to extend.
- **D3 — the scope is this one component.** The rest of the web app has the same ref-in-passive-effect pattern (listed below). This plan records those instances and fixes none of them.

## Scope note: same pattern elsewhere (NOT fixed here)

These components assign a ref that a listener or callback reads later, inside a passive `useEffect`, on origin/main:

| File:line | Ref | Reader |
|---|---|---|
| `tools/swarmery/web/src/components/Drawer.tsx:58-60` | `handlers.current = { onClose, onPrev, onNext }` | keyboard handler |
| `tools/swarmery/web/src/components/SplitPane.tsx:58-60` | `state.current = { items, index, selected, getId, onSelect, keymap }` | keymap handler |
| `tools/swarmery/web/src/components/ui.tsx:245-248` | `cancelHandler.current = onCancel; busyRef.current = busy` | dialog Escape/cancel |
| `tools/swarmery/web/src/components/ui.tsx:437-439` | `toggleRef.current = onToggle` | listener |
| `tools/swarmery/web/src/components/ui.tsx:583-585` | `expandedRef.current = expanded` | listener |
| `tools/swarmery/web/src/pages/SessionDetail.tsx:271-273` | `detailIdRef.current = detail?.id ?? null` | ws/reload callback |
| `tools/swarmery/web/src/pages/plans/useReverify.ts:47-49` | `handlersRef.current = handlers` | async completion |

Each one deserves its own red-first proof before any change. A follow-up plan can take them on.

## Sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Red-first test + layout-phase close ref | `phase-1-close-ref-layout.md` | — |

Critical path: phase 1. Its `[LAND]` criterion closes when the operator merges the PR.

## Risks

1. **The probe is green on unmodified code.** That would mean the hypothesis is wrong, for example because React flushed the passive effects synchronously for this lane. Mitigation: phase 1 has a STOP rule. Ship no source change. Record the probe output, then run the original test 30× under load with `chaiConfig.truncateThreshold = 0` to find the real failing step.
2. **The probe fires on the wrong commit.** If it dispatches before `tokenState` is `ok`, the result is a false red. Mitigation: the probe gates on `screen.queryByText('Signed in as octocat.')`, fires once, and the test asserts it fired.
3. **Load-flake noise in the 30× loop.** The repeat run can fail on something unrelated, such as a cold-render `findBy` timeout. Mitigation: the executor records the failing test name and step, and fixes nothing outside this file.

## Definition of Done

- The probe test failed on unmodified `VcsSignInDialog.tsx`, and the failure is pasted in the Completion Report. It is green after the fix.
- `closeRef` syncs in `useLayoutEffect`. No passive `useEffect` assigns `closeRef.current`.
- `under-load.sh -- repeat-vitest.sh 30 src/components/VcsSignInDialog.test.tsx` prints `repeat-vitest: 30/30 green`.
- `npm test`, `npm run build` and `npm run lint` in `tools/swarmery/web` exit 0.
- One conventional commit on `fix/vcs-signin-close-ref`, with the PR merged by the operator (`[LAND]`).
