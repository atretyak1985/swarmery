# Canvas v3 — merge checklist (for the operator)

Seven stacked PRs on `atretyak1985/swarmery`. They were prepared on 2026-09-28 and **none is merged**; merging is yours.
All seven branches had `main` merged forward on 2026-09-28 (a normal merge, no force-push). The reason was #402 (routing report), which conflicted with phase 6 in `LessonsCalibration.tsx`. The resolution keeps #402's forecast/routing tabs and phase 6's "How honest forecasts are" heading. After that, the top of the stack merges cleanly into `main` (`git merge-tree` exits 0).

## Order and state

| # | PR | Phases | Base ← head | Files (`gh pr diff --name-only`) | CI (after merge-forward) |
|---|---|---|---|---|---|
| 1 | #395 | 1+2 shell, primitives | `main` ← `feat/canvas-v3-shell` | 21 | green (all checks pass) |
| 2 | #396 | 3 Inbox | `feat/canvas-v3-shell` ← `feat/canvas-v3-inbox` | 15 | green (all checks pass) |
| 3 | #397 | 4 Today | `feat/canvas-v3-inbox` ← `feat/canvas-v3-today` | 9 | green (all checks pass) |
| 4 | #398 | 5 Health | `feat/canvas-v3-today` ← `feat/canvas-v3-health` | 11 | green (all checks pass) |
| 5 | #401 | 6 Learning | `feat/canvas-v3-health` ← `feat/canvas-v3-learning` | 14 | green (all checks pass) |
| 6 | #403 | 7 Plans | `feat/canvas-v3-learning` ← `feat/canvas-v3-plans` | 11 | green (all checks pass) |
| 7 | #404 | 8 Knowledge/System/Settings | `feat/canvas-v3-plans` ← `feat/canvas-v3-knowledge-system` | 12 | green (all checks pass) |

CI note: all seven were green again after the merge-forward (checked 2026-09-28: #395 11/11 incl. CodeQL, the rest 5/5). Re-check just before merging with `gh pr checks <n> --repo atretyak1985/swarmery`. The known flake is `TestRunReportsATimeoutAsSuch`, which you re-run with `gh run rerun <run-id> --failed`.
#395 needs a review approval (`reviewDecision: REVIEW_REQUIRED`). The rest are based on feature branches, so they don't need one until they are retargeted to `main`.

## Commands

Use **merge commits, not squash.** A squash rewrites the commits, and every PR stacked above would then show the whole stack as its diff.

```bash
export GH_TOKEN=$(gh auth token --user atretyak1985)
R=atretyak1985/swarmery

gh pr checks 395 --repo $R            # green + approved first
gh pr merge 395 --repo $R --merge     # NOT --squash; keep the branch (no --delete-branch) until the next PR is retargeted
gh pr edit 396 --repo $R --base main
gh pr checks 396 --repo $R            # wait for CI on the retargeted PR
gh pr merge 396 --repo $R --merge
gh pr edit 397 --repo $R --base main
gh pr merge 397 --repo $R --merge     # after checks
gh pr edit 398 --repo $R --base main
gh pr merge 398 --repo $R --merge
gh pr edit 401 --repo $R --base main
gh pr merge 401 --repo $R --merge
gh pr edit 403 --repo $R --base main
gh pr merge 403 --repo $R --merge
gh pr edit 404 --repo $R --base main
gh pr merge 404 --repo $R --merge
```

If `main` moves between steps and a retargeted PR conflicts, merge `main` into that PR's branch (a normal merge), push, and continue. Never force-push.

## After the last merge: deploy the daemon (operator)

```bash
cd /Volumes/Work/swarmery
git switch main
git pull
cd tools/swarmery
rm -rf web/dist/assets          # stale hashed assets are go:embed'ed and bloat the binary (memory: daemon-binary-bloat-and-syspolicyd)
make build
make test                       # planrun TestHealStale may hang locally — known, pre-existing
make install                    # swaps the launchd binary, restarts the daemon
ls -lh ~/.swarmery/bin/swarmery # sanity: size in the tens of MB, not ~240 MB
curl -s localhost:7777/api/sessions -o /dev/null -w '%{http_code}\n'
```

Then open `http://localhost:7777/`. The sidebar should show 9 places and the Inbox badge.

## Rollback

Each PR is one feature commit plus merge-forward commits. To undo after merging, revert that PR's merge commit on `main` with `git revert -m 1 <merge-sha>`, reverting from the top of the stack down.

## Known follow-ups (not blockers)

- **Waiting on you.** It is dominated by 67-day-old Advisor findings (a data backlog).
- **Today in detail.** The old hero there says "Nothing waited on you today", which contradicts the Inbox count.
- **Run card.** The Today Run card has an amber border; artboard 1a colours only the text.
- **Health load time.** Health Overview waits about 20–30 s for `/api/retro/agents` on a large DB, the same as the old Retro page.
- **Forecast story.** The "why" row renders raw markdown (`**…**`).
- **Knowledge → Docs.** The tab uses react-router's `UNSAFE_RouteContext`. The cleaner fix is a `docSlug` prop on `Docs.tsx`.
- **Settings → Projects.** The header name filter is lost there; `lib/pageSearch.tsx` keys it on `/projects`.
- **`?idea=` hand-off.** A cold visit to `/p/<slug>/planning?idea=x` does not seed the New plan box. This was already the case before the redesign, because of the scope URL churn.
- **Design diffs.** They were recorded as evidence only. The mock data differs from the artboards, so the numbers measure content, not layout.
