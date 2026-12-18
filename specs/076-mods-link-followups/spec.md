# Spec — mods-link-followups

## Problem

The mods-swarmery-link plan shipped and closed with ten open follow-ups, four
close-out findings, six retro lessons, and one unexplained live incident: a daemon
stall in which link ingest timed out and `/api/health` took 18–60 s. This plan
closes the items that swarmery code, docs or CI can fix, and states why the rest
are excluded (see README "Excluded").

## User stories

- As the operator, I want the daemon to stay responsive under load, so that mods
  never lose events and the dashboard never hangs.
- As a plan runner, I want stacked PRs, migration numbers, engine guarantees and
  live checks handled by the contract, so that the 2026-10 incidents do not recur.
- As a mod user, I want swarm messages attributed correctly, with clear failure
  reasons, and hook endpoints that a random local process cannot drive.

## Acceptance criteria

- [x] **SC-1** — The link-ingest stall has a stated root cause backed by evidence (or a documented non-reproduction plus the instrumentation to catch it next time), and a committed reproduction script.
- [x] **SC-2** — The reproduction script exits 0 after the fix: `/api/health` p95 < 1000 ms and zero `link ingest: begin: context canceled` under the scripted load.
- [x] **SC-3** — No daemon or core-statusline `git` read takes optional locks (`GIT_OPTIONAL_LOCKS=0` everywhere, guarded by a test).
- [x] **SC-4** — `make build-web` skips `npm ci` when the lockfile is unchanged, and refuses a reinstall while a live worktree borrows `web/node_modules`.
- [x] **SC-5** — swarmery-ci fails a PR that adds a migration numbered ≤ the highest one on `origin/main`, or a duplicate number.
- [x] **SC-6** — Advanced CodeQL uploads SARIF on main (default setup disabled).
- [x] **SC-7** — run-plan landing guidance and `plugins/core/bin/land-stack.sh` emit a bottom-up stacked merge sequence with an explicit merged/base-is-main wait between PRs.
- [x] **SC-8** — The core planning contract requires: a permission-mode axis in spike matrices; a pre-[LAND] dev-daemon live check for engine-boundary phases; live-check evidence appended right after each check; a cited read channel for settings-file criteria; migration numbers allocated at landing.
- [x] **SC-9** — The Plans Criteria tab hints on a settings-file criterion whose phase doc cites no config channel.
- [x] **SC-10** — `/api/hooks/{permission-request,stop,session-start}` require the bearer token. The shim sends it and fails open without it. The shim leg is verified live on a dev daemon.
- [x] **SC-11** — A retried failed ack no longer overwrites a late send's verdict. Identical-text dashboard sends never swap their command ids. A recycled pid never credits a dead session. Each has a regression test, and a live two-session re-check passes.
- [x] **SC-12** — SwarmPanel shows "delivered" when a send that first acked failed is delivered late, and gives an actionable hint on a classifier "no verdict" failure.
- [x] **SC-13** — `scripts/init.sh` and `overlays/_schema/project.schema.json` accept every pack in `plugins/` (including swarmery-link and guard-pack), guarded by a drift test.
- [x] **SC-14** — MODS.md and its uk translation appear in the dashboard Docs. MODS.md documents the dev-daemon live-check recipe, user-scope plugin updates, and the classifier send limit.
- [x] **SC-15** — G1 is confirmed live: a mod option takes effect from `~/.claude/settings.json` and is ignored in a project `settings.local.json`.
- [x] **SC-16** — swarmery-link `claimConflicts` (off|ask|deny, default off) asks where a person can answer, denies in auto/dontAsk/bypass, and is verified live.
- ~~**SC-17** — After ≥3 weeks of data, the turn-forecast hit threshold (`HitBelow`) and drift reporting are recalibrated or kept, with numbers and a written decision.~~ — MOVED 2026-10-20 to `2026-10-20-mods-link-live-checks` phase 2 (time-gated, earliest 2026-11-09).
- [ ] **SC-18** — All repo gates are green on the integrated tip and SUMMARY.md is written.
