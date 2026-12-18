# Step 01 — `onboard.Attach` core + tests

**Repo:** /Volumes/Work/swarmery · branch: current working tree (on top of full-detach WIP) · depends on: — · estimate: 2–3 h

## Objective
Single source of truth for re-attaching a detached project: `internal/onboard/attach.go` with `AttachConfig` + `Attach(cfg) (*Result, error)`, plus table tests in `attach_test.go`.

## Design
- `AttachConfig{ProjectDir, WorkspaceRoot, MarketplaceRepo, StatuslineSrc string; DryRun bool}` — slug/packs are NOT inputs; they come from project.json (decision #4 in README).
- Order of operations:
  1. `project.json`: absent + `.bak` present → restore (copy `.bak` → file); absent + no `.bak` → skeleton via existing `writeProject` (needs slug first — derive from dir base name, sanitized to `slugRe`); present → untouched (step notes `.bak` if it exists).
  2. Read project.json → `name` (slug), `enabledPacks ∩ KnownPacks` (via `knownPack`).
  3. `settings.json`: missing → exact `writeSettings` shape; present → merge only missing swarmery keys (enabledPlugins/@swarmery, extraKnownMarketplaces.swarmery, env.AGENT_PROJECT, env.AGENT_WORKSPACE_ROOT, statusLine, permissions.deny missing entries, permissions.additionalDirectories append WorkspaceRoot). Conflicting foreign values → keep + `!` warning step. Backup `.bak` before write.
  4. `deployStatusline` (existing, skip-if-present), `carveWorkspace` (existing, idempotent).
- `Result.Attached bool` field added next to `Detached` (set when ≥1 change written/planned).
- DryRun: collect steps + planned ops, write nothing (same pattern as `Detach` `fullOps`).

## Agent prompt
> In /Volumes/Work/swarmery on the current working tree, read `tools/swarmery/internal/onboard/onboard.go` (all) and `detach_test.go` first. Create `tools/swarmery/internal/onboard/attach.go` implementing the design above, reusing writeProject/deployStatusline/carveWorkspace/writeJSON/KnownPacks/marketplaceSuffix/statuslineMarker. Add `Attached bool` to `Result`. Then `tools/swarmery/internal/onboard/attach_test.go` with the cases listed in acceptance criteria. Verify: `cd tools/swarmery && go test ./internal/onboard/ && go vet ./internal/onboard/`. Report pass/fail counts.

## Acceptance criteria
- [ ] ProjectA fixture (stripped settings.json + project.json.bak with `enabledPacks:["uav-pack"]` + no statusline) → managed: plugins core+uav-pack, env, statusLine, additionalDirectories restored; project.json == .bak content.
- [ ] Fresh empty dir → behaves like onboard (skeleton + full settings.json).
- [ ] Second Attach run → `Attached=false`, "nothing to attach" step, no file writes (mtime unchanged).
- [ ] Foreign keys survive: custom `env.MY_VAR`, foreign `statusLine`, `env.AGENT_PROJECT=other` are untouched; warning steps emitted for the latter two.
- [ ] Existing project.json + stale .bak → file untouched, informational step.
- [ ] DryRun writes nothing, steps identical to a real run's plan.
- [ ] `go test ./internal/onboard/` green including existing detach WIP tests.
