# mods-link-followups — SUMMARY

## Objective

Close the 14 follow-ups left by the mods-swarmery-link plan: the link-ingest stall,
primary-checkout hygiene, CI migration numbers + CodeQL, the core planning/landing
contract, the settings-criterion lint, auth on `/api/hooks/*`, swarm correctness and
panel UX, MODS.md + bootstrap, opt-in claim-conflict blocking, a calibration
checkpoint, and a quality gate.

## Per-phase result

| # | Phase | PR → merge sha | Versions | State |
|---|-------|----------------|----------|-------|
| 1 | Link-ingest stall: instrument, reproduce, root-cause | #602 → `015e27b3` | — | Done |
| 2 | Link-ingest stall: fix | #609 → `302be574` | — | Done; 24 h live watch moved (see below) |
| 3 | Primary-checkout hygiene | #598 → `3cbc967e`, #605 → `7402c0b9` (#599 closed, superseded) | core 3.13.1 | Done |
| 4 | CI migration-number check + CodeQL | #595 → `9391a967` | — | Done |
| 5 | Core planning & landing contract | #598, #600 → `7618b71a` | core 3.14.0 | Done |
| 6 | Dashboard lint: settings-file criteria | #596 → `33d37463` | — | Done |
| 7 | Auth on `/api/hooks/*` + shim live leg | #610 → `5e04824b` | — | Done |
| 8 | Swarm correctness | #597 → `1f49da56` | — | Done |
| 9 | Swarm panel: late delivery + classifier hint | #601 → `b3c2cb83` | — | Done |
| 10 | Docs & bootstrap, G1 | #603 → `26dcac88`, #615 → `475c4c2d` | — | Done (both [MANUAL] closed 2026-10-20) |
| 11 | Opt-in claim-conflict blocking | #608 → `571aef14` | swarmery-link 0.7.0 | Done |
| 12 | Calibration checkpoint | — | — | **Moved** to `2026-10-20-mods-link-live-checks` phase 2 (earliest 2026-11-09) |
| 13 | Quality gate | — | — | Done 2026-10-20 |

Landed alongside, outside this plan's phases: #612 (`b2867bec`, AskUserQuestion
dashboard deny, swarmery-link 0.7.1), #613 (SessionCard conflict-badge test),
#616 (`0f745b58`, `/plan` → `/phase`, swarmery-link 0.7.2 — Claude Code 2.1.304
ships its own `/plan`, which broke `mods-ci`). Final main tip: `0f745b58`.

## Verification (2026-10-20, fresh worktree at origin/main)

- `check-landing-gates.sh` on `a5c69b08`: all 11 gates PASS — make build; go vet;
  go test (0 isolated retries); gated Go coverage 84.8%; web build; web test 1121/1121;
  web lint; check-no-provider-branching; scan-flavor; no "gitlab not supported yet";
  token prefixes only where allowed.
- On `a5c69b08`: `scan-flavor.sh` ✓ clean; `check-plugin-versions.sh` ✓ 16 plugins;
  `validate-agent-refs.sh` 26/0; `apply-counts.sh --check` exit 0;
  `check-coverage.sh` 111/111; `check-migration-numbers.sh --base origin/main` ✓.
- `run-suites.sh`: 43/1 on `a5c69b08` (mods-ci: `/plan` reserved by Claude Code
  2.1.304) → fixed by #616 → **44 passed, 0 failed** on `0f745b58`;
  `claude plugin validate --strict plugins/swarmery-link` ✔.
- `make install` from the primary checkout at `0f745b58` (see phase 13 report).

## Open operator items

- None in this plan. The two time-gated checks live in
  `working/2026/10/20/mods-link-live-checks/`:
  - phase 1 — 24 h link-ingest live watch + writer-pool wait-rate decision;
  - phase 2 — calibration checkpoint (was phase 12), earliest 2026-11-09.

## Follow-ups

- **F-11a** — surface the claim-conflict reason to the person (Claude Code does not
  render a `tool.check` ask reason in the native dialog).
- **Security (pre-existing):** `POST /api/approvals/{id}` is gated only by the
  Host/Origin fence, which admits requests with no `Origin`; needs a credential
  design for the dashboard's browser requests and its own plan.
- `.claude-plugin/marketplace.json` still says "/plan opens it"; changing it needs
  `apply-counts.sh` + a site rebuild in one PR.
- `db.waitDurationMs` grows ≈442 ms/s live (vs ≈17 700 ms/s in the phase 1 repro)
  with `SetMaxOpenConns(1)` — judged in the follow-up plan's phase 1.
- `swarmery.err.log` is ~1 GB with untimestamped lines.
- `internal/phaserun` tests pick up `SWARMERY_ROUTE_*` from the environment.
- 14 i18n tests fail in any `.claude/worktrees/…` checkout (dynamic import under a
  dot directory).
