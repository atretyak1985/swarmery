# Step 03 — `swarmery attach` CLI

**Repo:** /Volumes/Work/swarmery · depends on: step 01 · parallelizable with step 02 · estimate: 0.5 h

## Objective
CLI pair for `offboard`: `swarmery attach [--dir <path>] [--workspace-root <path>] [--statusline-src <path>] [--dry-run]`.

## Design
- `cmd/swarmery/main.go`: new `case "attach"` next to `offboard`; flags default `--dir` to CWD, workspace-root to `SWARMERY_WORKSPACE_ROOT`/default (same resolution offboard/onboard use), statusline-src to `SWARMERY_STATUSLINE_SRC`.
- Runs `onboard.Attach`, prints `Result.Steps`; on a real run also `hookcfg.Install(dir, 0)` with stdout Out.
- Update the `usage()` block.

## Agent prompt
> Read `cmd/swarmery/main.go` (`cmdOnboard`/`cmdOffboard` and `usage`). Add `cmdAttach` per design. Verify: `cd tools/swarmery && go build ./... && go run ./cmd/swarmery attach --dry-run --dir <tempdir fixture>` prints a plan.

## Acceptance criteria
- [ ] `swarmery attach --dry-run --dir <detached-fixture>` prints the plan, writes nothing.
- [ ] Real run restores the fixture and installs hooks; usage text updated.
