# Phase 2 — Plans UI + guide
Status: Done
**Covers:** SC-6, SC-7, SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/phase-reverify` (on top of phase 1) · **Depends on:** 1 · **Estimate:** 90m-4h
**Verify:** normal
**Review:** on

## Goal

The operator sees **Verify again** («Перевірити ще раз») wherever a phase is
re-gradable, presses it, sees a busy state until the verdict lands, and reads the
server's refusal when there is one. The plans guide documents the action.

## Files to Create

- `tools/swarmery/web/src/api/phasereport.reverify.test.ts` (or extend the existing `phasereport` test file if one exists — match its location)

## Files to Modify

- `tools/swarmery/web/src/api/phasereport.ts` — `reverifyPhase(taskId, phaseId)`.
- The phase type (where `completionState` is declared for the web, `grep -rn "completionState" web/src/api`) — `canReverify?: boolean; verifyRunning?: boolean`.
- `tools/swarmery/web/src/pages/Plans.tsx` — row button beside `Retry run` (≈2408) and panel action (≈3172).
- `tools/swarmery/web/src/components/RunOutcomeModal.tsx` — action on the `unverified` blocker.
- `tools/swarmery/web/src/mock/data.ts` — one mock phase with `canReverify: true`.
- `tools/swarmery/web/src/locales/uk/plans.po` (+ compiled `plans.mjs` via the project's Lingui extract/compile scripts).
- `tools/swarmery/docs/guides/guide-plans.md` and `tools/swarmery/docs/guides/uk/guide-plans.md` — "Verification measures reality" section (≈453).

## Implementation Details

**Client.** Same shape as `reopenPhase`:
```ts
/** POST …/verify — grade the phase's run branch again, read-only. */
export async function reverifyPhase(taskId: number, phaseId: number): Promise<{ status: 'verifying' }> {
  if (MOCK) return { status: 'verifying' };
  const res = await fetch(phasePath(taskId, phaseId, 'verify'), { method: 'POST' });
  if (!res.ok) throw new Error(await errorText(res, t`verify again failed`));
  return (await res.json()) as { status: 'verifying' };
}
```

**Row and panel.** When `phase.canReverify`, render a secondary button **Verify again**
(`t\`Verify again\``, uk «Перевірити ще раз») next to the existing run button; tooltip
`t\`grade this phase's run branch again with the read-only verifier — no executor runs\``.
While the request is in flight or `phase.verifyRunning`, show `t\`verifying…\`` and disable it.
On error, show the message in the same place `onRun` errors surface today. Do not change
`primary` for `status !== 'done'` phases beyond adding the button; a `done` phase never
has `canReverify` (verdict `pass` is refused).

**Modal.** On the blocker of kind `unverified`, an action button calling the same
handler (lift a shared `useReverify(taskId)` hook into the page or a small hook file
next to `Plans.tsx` — follow where existing phase-action hooks live).

**Guide.** Add a paragraph: an `unverified` phase (no verdict, or `inconclusive`) and a
`fail` phase can be graded again with **Verify again**; it reuses the run branch and the
recorded start point, runs no executor, and is refused while a run holds the phase.
Append to the diff-bound paragraph: raising `SWARMERY_VERIFY_MAX_DIFF_FILES` applies to
new verifications only — press **Verify again** on phases already refused. Mirror in `uk`
(«Перевірити ще раз»; skill → скіл convention per the uk guides).

## Copy-paste Agent Prompt

```text
You are implementing Phase 2 of the plan at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/18/phase-reverify/plan/
in /Volumes/Work/swarmery (isolated worktree), branch feat/phase-reverify with phase 1's commits on it.

Read first:
- plan/README.md (D8), plan/spec.md (SC-6..SC-8), phase-1-reverify-backend.md (the endpoint + JSON fields)
- tools/swarmery/web/src/api/phasereport.ts (reopenPhase, errorText, phasePath, MOCK)
- tools/swarmery/web/src/pages/Plans.tsx around the `Retry run` buttons (≈2400–2430, ≈3160–3185) and how onRun errors are shown
- tools/swarmery/web/src/components/RunOutcomeModal.tsx blocker rendering
- tools/swarmery/web/package.json scripts (Lingui extract/compile, test, biome) — never run npx prettier
- tools/swarmery/docs/guides/guide-plans.md ≈440–480 and its uk twin

Tasks:
1. Client function + type fields; vitest for the client (mock fetch: 202 → resolves; 409 with {"error"} → rejects with that message).
2. Row + panel button with busy and error states; component test: shown when canReverify, hidden otherwise, disabled while verifyRunning, calls reverifyPhase.
3. Modal action on the unverified blocker; component test.
4. uk strings via the Lingui extract/compile scripts; mock data entry.
5. Guide paragraphs en + uk.
6. Commit with conventional messages, explicit paths only.

Verification:
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run lint
(Use your worktree path if isolated. Do not symlink node_modules into a tree where make build runs; npm ci there instead.)

TICK CONTRACT: the platform renders this doc live. At start flip Status: to In progress.
The moment a task's verification passes, edit THIS phase doc (by the path your execution
contract gave you) and flip every Acceptance Criteria checkbox it satisfies - [ ] → - [x],
one edit per task, never batched. [LAND]/[MANUAL] criteria are not yours. When the last
executable checkbox is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper — ≤50 lines).

Report back: commits, test/build output summary, screenshots path if you took any.
```

## Dependencies

Phase 1: `POST …/verify`, `canReverify`, `verifyRunning`.

## Acceptance Criteria

- [x] `reverifyPhase` exists in `web/src/api/phasereport.ts`; its vitest covers the 202 and coded-refusal paths.
- [x] Plans row and panel render **Verify again** only when `canReverify`, disable it while in flight or `verifyRunning`, and surface the refusal message — component test green.
- [x] `RunOutcomeModal` offers the action on the `unverified` blocker — component test green.
- [x] `uk` catalog carries «Перевірити ще раз» and the tooltip/busy/error strings; `grep -c "Перевірити ще раз" web/src/locales/uk/plans.po` ≥ 1 and the glossary drift test passes.
- [x] `guide-plans.md` (en + uk) describe the action and say a raised diff bound needs a re-verification for existing phases.
- [x] `npm test`, `npm run build` (incl. `tsc --noEmit`) and `npm run lint` green in `web/`.

## Notes

- `fail` phases are `done` in the status pill (decision D5) yet re-gradable; check the row still shows the button there.

## Forecast

```yaml
kind: prior
written_at: 2026-10-18T16:30:00Z
areas: [web/src/pages, web/src/components, web/src/api, docs/guides]
files: [web/src/pages/Plans.tsx, web/src/components/RunOutcomeModal.tsx, web/src/api/phasereport.ts, docs/guides/guide-plans.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["Plans.tsx is large; two button sites can drift", "Lingui compile step may need the extract script first"]
confidence: 0.7
```

## Completion Report

**Shipped.** `reverifyPhase(taskId, phaseId)` in `web/src/api/phasereport.ts`; `canReverify`/`verifyRunning` on `EpicPhase` and `'unverified'` added to `PhaseBlocker.kind` (matches `phasediag.KindUnverified`). One hook + action builder in `web/src/pages/plans/useReverify.ts` drives every site: phase row (done and not-done branches), panel Story card secondary action, panel Runs tab, and the `unverified` blocker in `RunOutcomeModal`. Gated only on the server's `canReverify` (a `fail`-verdict phase reading `done` shows it). Busy («verifying…», disabled) while in flight, through a 2s grace after the 202 (with a second refetch), and while `verifyRunning`; the 5s reconcile poll now also runs while any phase `verifyRunning`. Refusals render in the existing run-message strip. uk strings «Перевірити ще раз», «перевіряється…», tooltip, error. Mock epic 7010 gains an unverified phase 6. Guides en + uk: "Verification measures reality" section describes the action and that a raised `SWARMERY_VERIFY_MAX_DIFF_FILES` needs **Verify again** for phases already refused.

**Commit:** `097feb38` feat(web): offer Verify again on re-gradable plan phases (16 files; on top of phase 1 `a469733c`).

**Verification** (reconciled tree, `tools/swarmery/web`, `node_modules` lent by symlink, no install): `npm test` → Test Files 97 passed, Tests 1018 passed; `npm run build` (i18n compile + `tsc --noEmit` + vite) → ✓ built; `npm run lint` → Checked 368 files, no fixes; `grep -c "Перевірити ще раз" src/locales/uk/plans.po` → 1; glossary drift `go test ./internal/docsfs` → ok. Earlier full runs under load average 86 showed 1–99 unrelated failures that vary per run (LanguageToggle, Health, StatusStrip…); each passed alone and the final run was 1018/1018.

**Deviations.** Panel has two action sites (Story card + Runs tab), both offer the action. Modal button is not disabled during a whole-plan run (server refuses `plan-running`, message shows). Grace-period busy state + poll extension added after review (Minor 1: the button flashed enabled because `verifyRunning` is written from the server goroutine). Handlers read through a ref so the delayed refetch never calls a stale `reload` after a project switch (re-review P1).

**Found (not fixed).** The diagnosis modal opens only from noop/partial/failed outcome chips or a branch-dirty refusal, so a typical `completed`+`unverified` phase reaches the action via row/panel, not the modal. The `verify-failed` blocker offers no modal button (spec scoped SC-7 to `unverified`) — one-line follow-up. uk wording not proofread by a native speaker.

**DEFERRED:** live browser check of the busy→verdict transition over the WS stream (phase 3 dogfood, needs the installed daemon).

**Where reality diverged.** Size M as forecast; two extra review rounds on the hook's async state, not on the button sites the plan flagged as the risk.

**Blocked calls:** executor force-isolated into a harness worktree; seeded with `git am` of the phase-1 patch series and reconciled by copy. `make build` deliberately avoided (it runs `npm ci`, which through the lent symlink would wipe the main checkout's `web/node_modules`).
**Delegation cost:** @implementation-agent 11m53s, 227k tok · @code-reviewer r1 2m16s, 101k tok · @code-reviewer r2 (grace fix) 50s, 37k tok · @code-reviewer r3 (ref fix) 31s, 32k tok. The two follow-up fixes (≈30 lines) were done inline by the controller. Dollar cost not reported by the platform.
**What would have made this cheaper:** stating in D6 that `verifyRunning` flips asynchronously after the 202 would have let the executor build the grace state in its first pass.
