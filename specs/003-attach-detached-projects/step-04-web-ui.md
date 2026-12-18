# Step 04 — dashboard attach button + modal

**Repo:** /Volumes/Work/swarmery · depends on: step 02 · estimate: 1–2 h

## Objective
A not-enabled project under an onboard root gets a working **attach** action instead of a permanently disabled detach button.

## Design
- `web/src/api/types.ts`: `AttachResponse {attached, dryRun, steps, backup?}`.
- `web/src/api.ts`: `attachProject(id, dryRun)` → `POST /api/projects/{id}/attach(?dryRun=1)` (mirror `detachProject`).
- `web/src/components/AttachModal.tsx`: copy of DetachModal's phase machine (loading → plan → applying → done/error), no "full" checkbox, green/brand confirm button ("confirm attach"), copy explains merge + `.bak` backup + "open a fresh Claude session to install plugins".
- `web/src/components/ProjectActions.tsx`: when `!project.archived`: `plugin?.managed` → detach+archive (as today); `plugin && !plugin.managed && plugin.underOnboardRoot` → **attach**+archive; otherwise (telemetry-only / outside roots) → archive only with title explaining why.

## Agent prompt
> Read `web/src/components/DetachModal.tsx`, `ProjectActions.tsx`, `web/src/api.ts`, `web/src/api/types.ts` (WIP versions). Implement per design, matching existing Tailwind token classes. Verify: `cd tools/swarmery/web && npx tsc --noEmit && npm run build`.

## Acceptance criteria
- [ ] Not-enabled + under-root project row shows attach; click → dry-run plan → confirm → done state; list reload flips badge to managed.
- [ ] Managed project unchanged (detach visible); telemetry-only shows no attach.
- [ ] Typecheck + build green.
