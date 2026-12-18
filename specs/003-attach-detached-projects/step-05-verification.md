# Step 05 — verification

**Repo:** /Volumes/Work/swarmery · depends on: steps 01–04 · estimate: 0.5 h

## Objective
Prove the whole chain green before reporting done.

## Commands
```bash
cd /Volumes/Work/swarmery/tools/swarmery
go vet ./...
go test ./...
cd web && npx tsc --noEmit && npm run build
```
Plus an end-to-end smoke on a temp fixture reproducing the ProjectA state (stripped settings.json + project.json.bak + removed hooks): `go run ./cmd/swarmery attach --dry-run --dir <fixture>` then a real run, asserting settings.json contains `core@swarmery` after.

## Acceptance criteria
- [ ] All commands exit 0; no skipped/failing tests.
- [ ] Fixture smoke shows plugins restored and hooks installed.
