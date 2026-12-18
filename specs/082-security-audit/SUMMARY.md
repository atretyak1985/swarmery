# Summary — 2026-10-22 security audit remediation

**Objective.** Close the seven P1s and the medium/low findings of the 2026-10-22 full-repo audit (main @ 8967f57c, four parallel `core:security-auditor` runs, all FAIL), then re-audit independently.

**Outcome.** Every P1 is fixed and merged. The deployed daemon is `0.2.2-143-g2f955fae` (main). Re-audit 1 (`../reaudit.md`) found one High (H1, a forged own-Origin from another local user). Phase 14 closed it, and re-audit 2 (`../reaudit-2.md`) passed with no High or Critical open. Spec: SC-1…SC-20 and SC-22…SC-25 are ticked after a spot-check on main on 2026-10-25. SC-21 is the operator's publish decision.

## Shipped per phase

| # | Phase | PR | Notes |
|---|-------|----|-------|
| 1 | Artifact embed isolation + SPA headers | #629 | operator browser check still [MANUAL] |
| 2 | Worktree symlink confinement | #630 | |
| 3 | Core hooks injection | #627 (core 3.17.0) | |
| 4 | Core hooks confinement + fail-closed guard | #627 / #633 (core 3.18.0) | |
| 5 | Ingest redaction + store file modes | #631 (+ #640 test fix) | rescrub done, count 0 |
| 6 | Signed link auth + client-side prod match | #632 (swarmery-link 0.8.0) | live check blocked, see below |
| 7 | guard-pack fence roots | #625 (guard-pack 0.1.3) | |
| 8 | Headless permission spike | #656 (probe) | matrix under `../spike/` |
| 9 | Headless permission defaults | #638 | live verified run still [MANUAL] |
| 10 | Daemon API hardening | #634 | |
| 11 | Origin-less requests need link auth | #655 | |
| 12 | Re-audit gate | — (workspace) | this summary |
| 13 | Approval request redaction | #641 | |
| 14 | Dashboard session token (H1) | #660 | |
| 15 | Exposed listener: signed only (M1, M2) | #661 | Bearer removal → v0.3.0 |
| 16 | Redaction gaps, deny list, dompurify (M3–M5) | #658 | |

## Verification (2026-10-25, main 2f955fae)

- `make test` → exit 0. `make build` → exit 0. Web: `npm test` 132 files, 1296 tests passed; `npm run build` exit 0. `npm audit --omit=dev` → 0 vulnerabilities. `swift test` (notch) → 128 tests, 0 failures.
- `scan-flavor.sh` clean, `check-plugin-versions.sh` exit 0, `validate-agent-refs.sh` exit 0, `docgen/check-coverage.sh` exit 0, `shellcheck -S error` exit 0.
- **Red:**
  - `docgen/apply-counts.sh --check`: `site/index.html` and `site/uk/index.html` say 272 REST routes, while the tree has 274 (the routes were added by #660/#661). Main CI `CI/validate` fails on this, and `secret-scan` is red on the security-audit commits.
  - `scripts/tests/run-suites.sh`: `mods-ci` fails, with 2 of 241 swarmery-link tests red (`approvals off …`, `claimConflicts ask: the claim is made after the call ran …`). They fail identically at d0a43d77, so the cause is drift in the Claude Code 2.1.310 test harness (a tool call under an `ask` verdict no longer runs in `$.tool.call`), not a product regression. `accounts-preflight` and `accounts-shim` fail only inside a Claude session and pass with `env -i`.
- Live store: `redaction_progress` is `done` at rules v2 for all 10 passes. `rescrub-count.sh` on a `.backup` copy → `total 0 (rows read 501368)`. `~/.swarmery` is 0700 and the DB files are 0600.

## Closed 2026-10-25

- **Gates:** main CI is fully green on `f211cf56` after PR #664 (count drift, swarmery-link harness drift), PR #665 (phase-guard lent-doc ticks, core 3.27.0) and PR #666 (gitleaks test-vector allowlists).
- **Phase 9:** a live `Verify: normal` run ended `done` / `pass`, with the executor ticking its own criterion.
- **Phase 6:** `live-link-signed.sh` passed on main (signed path works; the fake listener's unsigned allow was not honoured).
- **Phase 12 / SC-21:** the operator decided to keep the report private; it was moved to `../SECURITY-AUDIT-2026-10-22.md` (0600). The operator confirmed the end-to-end checks.
- Archived 2026-10-25.

## Follow-ups

- Remove the legacy Bearer-scheme credential in swarmery-v0.3.0 (phase 15).
- CI/supply-chain items from README "Deferred": the gitleaks image digest, `.gitleaks.toml` allowlists, release signing and provenance, `curl | bash` on the landing page, the `install.sh` quarantine strip, the notch cache `restore-keys`, `check-latest`, and `robfig/cron/v3`.
- Areas the audit did not cover (approvals internals, console, SSRF in landpoll/repoprovider) need a separate pass.
- Re-audit 2 findings below High (see `../reaudit-2.md`).
- (Done 2026-10-25: core 3.27.0 installed in both scopes.) The installed core cache was registered at 3.16.0 (user scope), while main is 3.26.0. The hook fixes from phases 3/4 reach sessions only after `claude plugin update core@swarmery --scope user`.
