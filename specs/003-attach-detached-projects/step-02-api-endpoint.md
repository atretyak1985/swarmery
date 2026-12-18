# Step 02 — `POST /api/projects/{id}/attach` + tests

**Repo:** /Volumes/Work/swarmery · depends on: step 01 · parallelizable with step 03 · estimate: 1–2 h

## Objective
HTTP surface for attach, fenced exactly like detach, with dry-run support and hook reinstall.

## Design
- `tools/swarmery/internal/api/attach.go`, mirror of `detach.go`: resolve project path by id from store (same lookup detachProject uses), 403 when `onboardCfg.Roots` empty, `resolveUnderRoots` fence, `?dryRun=1|true` or JSON body `{dryRun}`.
- Call `onboard.Attach{ProjectDir: target, WorkspaceRoot: onboardCfg.WorkspaceRoot, StatuslineSrc: onboardCfg.StatuslineSrc}`.
- After a real (non-dry) attach: `hookcfg.System{Home, Out: io.Discard}.Install(target, 0)` — non-fatal, appends a `✓/!` step (mirror of detach WIP's hook removal). Dry run appends the planned hook step when `Inspect` reports not-installed.
- Response `{attached, dryRun, steps, backup?}`; route `mux.HandleFunc("POST /api/projects/{id}/attach", requireLocalOrigin(h.attachProject))` in `routes.go`.

## Agent prompt
> Read `tools/swarmery/internal/api/detach.go` and `detach_test.go` (current WIP versions) first. Create `attach.go` + `attach_test.go` in the same package per the design; register the route in `routes.go` next to detach. Verify: `cd tools/swarmery && go test ./internal/api/ && go vet ./internal/api/`.

## Acceptance criteria
- [ ] 403 with roots unset; 403 for a project path outside roots (same wording style as detach).
- [ ] `?dryRun=1` returns the plan, filesystem untouched.
- [ ] Happy path on a detached fixture returns `attached:true`, steps include settings/project/hook lines, settings.json actually restored.
- [ ] `go test ./internal/api/` green.
