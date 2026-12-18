# Phase 3 — Close-no-change action in the card UI

**Repo:** /Volumes/Work/swarmery (subtree `tools/swarmery/web`)
**Branch:** executor worktree branch based on the phase-2 commits, cherry-picked onto `feat/triage-stale-nochange-close`
**Depends on:** 2
**Estimate:** S

## Objective

The operator can close a board card as "no change needed" from the card's action bar: pick a reason, write the evidence, confirm. The card moves to Done. Without this, the phase-2 endpoint is reachable only with curl.

## Design

- `tools/swarmery/web/src/api.ts` (where `discardBoardTask` / `landBoardTask` live): add `closeBoardTaskNoChange(id: number, body: { reason: 'already_fixed' | 'not_a_defect' | 'duplicate'; evidence: string })` that POSTs to `/api/board/tasks/${id}/close-no-change`, mirroring `discardBoardTask`'s result shape and error handling.
- `tools/swarmery/web/src/workspace/task/TaskActions.tsx`: a "Close — no change needed" action, shown for cards that are not running and not already done or archived. It opens an inline form (not an overlay drawer — the operator wants details inline): a reason `<select>` with three options, a required evidence `<textarea>`, and Confirm/Cancel. Confirm stays disabled while the evidence is blank. Errors render through the same path the land/discard actions use. Everything must be keyboard-reachable with labelled controls.
- Strings go through the existing `t` macro. Add the uk translations the same way the neighbouring land/discard strings are (find where those keys are translated; the dashboard has an uk locale with a glossary drift test).
- Formatter is biome (`npm run lint` / the repo's biome script). Never run `npx prettier`.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, web app tools/swarmery/web (React 19 + Vite + Tailwind 4, vitest). You run in an isolated git worktree; work only there. Commit immediately after each logical step (the worktree janitor deletes uncommitted worktrees), conventional commits, e.g. "feat(swarmery): close a board card as no change from the card".

Backend contract (already implemented in phase 2): POST /api/board/tasks/{id}/close-no-change, JSON body {"reason":"already_fixed"|"not_a_defect"|"duplicate","evidence":string}. 200 → the board task JSON (now board_column "done"). 400 {"error":…} on blank evidence or bad reason. 409 when running. 404 when not a board card.

Read first: tools/swarmery/web/src/workspace/task/TaskActions.tsx and TaskActions.test.tsx; the discardBoardTask/landBoardTask functions in tools/swarmery/web/src/api.ts (grep for them); how land/discard strings are translated into uk (grep the repo's web/src for the "discard" message key and its uk catalog).

Tasks:
1. Add closeBoardTaskNoChange to the api module, mirroring discardBoardTask.
2. Add the inline "Close — no change needed" action to TaskActions: visible when the card is not running and not done/archived; reason select (3 options), required evidence textarea, Confirm disabled while evidence is blank, Cancel collapses the form; errors shown like the land/discard errors. Labelled controls, keyboard reachable. No overlay drawer.
3. uk translations for every new string, the same way the neighbouring strings are done.
4. Tests in TaskActions.test.tsx: the action is hidden for a running card and for a done card; Confirm is disabled with blank evidence; submitting calls closeBoardTaskNoChange with {reason, evidence}; a 400 error renders.
5. Verify from tools/swarmery/web: npm run build ; npm test. Use the repo's biome formatter if formatting is needed — NEVER npx prettier. Do NOT run npm install / npm ci (node_modules is lent).

Do not push, do not open a PR, do not touch Go code.
Report back: commits, files changed, exact build/test summary lines, deviations. List anything you could not confirm under Unverified:.
```

## Acceptance criteria

- [x] `closeBoardTaskNoChange` exists in the web api module and posts the phase-2 contract.
- [x] `TaskActions` shows the inline close-no-change form only for not-running, not-done cards, with Confirm disabled on blank evidence.
- [x] New strings have uk translations; the glossary/locale tests pass.
- [x] `npm run build` and `npm test` pass in `tools/swarmery/web`.

## Completion Report

**Shipped.** The card action bar has an inline "Close: no change needed" form: a reason select, a required evidence textarea, and Confirm/Cancel.
- It shows only for cards that are not running (`in_progress` or status `running`) and not done or archived.
- Confirm stays disabled while the evidence is blank.
- Opening the form focuses the reason select. Cancel returns focus to the button.
- Server errors render with `role="alert"`.
- `closeBoardTaskNoChange` is in `web/src/api.ts`. It reads the camelCase board-task JSON, which matches the Go handler.
- uk translations are in `web/src/locales/{en,uk}/shared.po`.
- Branch `feat/triage-stale-nochange-close`, PR https://github.com/atretyak1985/swarmery/pull/667.

**Commits**
- `4a8bc3fd` api client
- `ad59015f` TaskActions form + 8 tests
- `70445075` label without an em dash; uk term "докази"

**Verification**
- `npm run build`: ✓ built.
- `npm test`: Test Files 132 passed (132), Tests 1304 passed (1304).
- `biome lint`: clean. `i18n:check`: 0 missing uk strings.
- Round-2 code review: PASS for contract, visibility and accessibility.

**Deviations**
- The label uses a colon instead of an em dash, because the existing no-em-dash modal test fails on any em dash.
- The evidence is trimmed before it is sent.

**Unverified**
- Not checked in a live browser: focus order and the uk wording.
