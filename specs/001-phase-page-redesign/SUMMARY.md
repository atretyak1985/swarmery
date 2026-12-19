# Plan summary — Phase page redesign (quality gate)

Phase 7 closed the plan: every gate on the combined branch (phases 1–6) is
green, and the docs still naming the old phase tabs were brought up to date.

## Gates (all exit 0 / clean)

- `cd tools/swarmery && make build && make test`
- `cd tools/swarmery/web && npm test && npm run i18n:check` (en/uk fully in sync — 0 missing across all four catalogs)
- `bash scripts/scan-flavor.sh` → `✓ clean`
- `bash scripts/docgen/apply-counts.sh --check`
- `bash scripts/docgen/check-coverage.sh` → `checked=112 documented=112 problems=0`
- `bash scripts/validate-agent-refs.sh` → `checked=15 problems=0`
- `rg -ln "Story tab|Plain words tab|Report tab" tools/swarmery/docs docs` → no output

## Docs updated

- `tools/swarmery/docs/landing.md`: the "Review tab" section was split to
  match the current five-tab layout — the commits/diff/verdict/landing-status
  view lives on the **Runs** tab, the three landing buttons (Push, Push+open
  PR/MR, Return to agent) live next to the open `[LAND]` criterion on the
  **Criteria** tab. The dated Dogfood-log entry was left as-is (historical
  record).

## Left for the operator

- `[MANUAL]` — open a running, a blocked and a done phase on the local
  dashboard and confirm the pipeline, the five tabs and their bodies match
  the mockup.
- `[LAND]` — merge this phase's PR into main.

## Not done / out of scope this phase

- `tools/swarmery/README.md` and `specs/**` docs that still say "Review tab"
  were left untouched: outside both rg's target dirs and outside this
  phase's scope (gate-driven code fixes and the named docs only).
