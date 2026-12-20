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

## Design round (phases 8–15)

Round 1 shipped the right data in the wrong layout, because the executors could
not open the claude.ai mockup. Round 2 put the mockup in the plan (`mockup/`)
and rebuilt the page block by block against it.

| # | Phase | How it landed |
|---|-------|---------------|
| 8 | Mockup in the repo, `PhaseSection` card, comparable mock phase | daemon run, merged |
| 9 | Header, pipeline card and tabs | PR #1034 |
| 10 | Overview built block by block | PR #1053 |
| 11 | Criteria as one card with legend, counted filters, evidence rows | PR #1047 + #1052 |
| 12 | Runs: timeline card, coloured table, live run card | close-out PR (2026-12-20) |
| 13 | Forecast: two columns, plan-vs-change files, risks, similar phases | close-out PR (2026-12-20) |
| 14 | Document: contents card, article card, criteria as a link | PR #1046 |
| 15 | Design gate: side-by-side with the mockup | close-out PR (2026-12-20) |

Phases 10, 11 and 14 merged while their docs on main stayed unticked; the
close-out ticked them from the PRs' commits (each opened with a test-only red
commit) and a fresh run of the gates.

What the gate found and fixed: the Overview's run bars were all amber and its
«areas changed» disagreed with the Forecast tab on a live run; the Document tab
rendered raw `[x]` for a lower-case «Acceptance criteria» heading.

Gates on the close-out branch: web `npm test` 2809/2809, `npm run build`,
`npm run i18n:check` (0 missing), `npx biome lint src`, `make build`,
`scripts/scan-flavor.sh` ✓ clean. `make test` fails only in the Go tests that
fail in the cloud container on main too (it runs as root); no Go file changed.

Side by side: `mockup/compare/{overview,criteria,runs,forecast,doc}.png`, with
every difference left and its reason in `mockup/compare/README.md`. The main
ones kept on purpose: the Runs tab still shows the phase state card and the
landing ledger (they carry the operator's actions), durations use the app-wide
`6m` format, the fonts are the app's own.

### Left for the operator

- Merge the close-out PR (phases 12, 13, 15 `[LAND]`).
- Phase 15 `[MANUAL]`: open a running, a blocked and a done phase on the local
  dashboard and confirm each tab matches the mockup.
