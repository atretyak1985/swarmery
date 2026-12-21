# Plan 099 — Autopilot closes a phase itself: summary

Before this plan, autopilot stopped at the merge: it opened change requests and a
person merged them, and a red gate always came back to the operator. Now, on an
autopilot plan, the daemon merges a phase whose gates are all green, keeps
working on red work (a re-run, its own answers, a follow-up phase), and never
waives a gate. Only an item that spent its bounded budget reaches the operator.

| # | Phase | What shipped | Covers |
|---|-------|--------------|--------|
| 1 | Constitution amendment | C-5 gains the autopilot landing exception (D-1); `CLAUDE.md` "Working rhythm" matches | SC-1 |
| 2 | Stopped run is honest | `run_error` names a daemon stop, a signal or the stderr tail; uncommitted work is kept under `refs/swarmery/wip/phase-<id>/<uuid>` | SC-2, SC-3 |
| 3 | No fix after merge | no review/test-first fix run starts on a `merged` phase | SC-4 |
| 4 | Provider merge | `repoprovider.Provider.Merge`: `gh … --match-head-commit`, `glab … --sha --auto-merge=false`; never forced or admin | SC-5 |
| 5 | Autopilot merge | landpoll merge pass (tick and Refresh) gated by AD-7; records `(auto: merge)` | SC-6 |
| 6 | Auto follow-up | a phase merged with a failing verify verdict gets its follow-up phase once | SC-7 |
| 7 | TDD re-run once | a failed/errored test-first check is re-run once per tip before a fix round or hand-over | SC-8 |
| 8 | Daemon answers | the daemon answers `rerun-check` / `repeat-review` inside the 3-answer budget; a spent budget is marked on the one open item | SC-9 |
| 9 | Docs and skill | guide (en/uk), `landing.md` "Autopilot merge", the `autopilot.go` policy comment and run-plan's daemon-orchestration resource; core 4.2.0 | SC-10 |

**Decisions:**
- D-1 (the daemon merges green work under autopilot) is implemented in phases 1, 4 and 5.
- D-2 (never waive) holds on every daemon path: `accept`, `tdd-off`, `accept-as-is`, `allow-add-to-scope` and `raise-quality` stay the operator's.

**Open tail:**
- Each phase's `[LAND]` criterion.
- A first live autopilot plan that merges by itself.
- Consumers pick up the run-plan skill change only after `/plugin update`. An older skill still says "a human merges", which is harmless because the controller never merges.
