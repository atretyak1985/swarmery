# Summary — phaserun follow-ups (2026-10-10)

**Objective.** Close the three follow-ups the phase-run outcomes review left outside any phase: a plan review that never starts when the last criterion is ticked by hand or by landpoll, graders (verifier/reviewer) that can reach the daemon's own API, and an installer that leaves the daemon down when `launchctl bootstrap` keeps failing. Run them as the first headless phase runs under the active router with `Verify: normal` to generate router and verifier data for the outcomes review.

**Shipped (PR #529, branch `feat/phaserun-followups`, 23 files, +744/−35).**
- Phase 1 — `phaserun.Service.MaybePlanReview` (exported) wired into `api.patchPlanDoc` (Criteria-tab tick) and `landpoll.tickLand` (`[LAND]` tick on merge) through `PlanReviewHook` interfaces; fires only when the request flipped an open line and the doc is then fully ticked. Tests: `epics_planreview_test.go`, `landpoll_land_test.go`.
- Phase 2 — `verify.DaemonDenyPatterns(port)` (`Bash(curl|wget|http *127.0.0.1:<port>*|*localhost:<port>*)`) on the verifier, phase reviewer and plan branch reviewer spawns; `Config.DaemonPort` from `serve --port`; one prompt sentence per grader. Deviation from the plan: the `curl:*…*` form matches nothing mid-rule, so the space-wildcard form is used.
- Phase 3 — `installer.bootstrapWithRetry`: after exhausted bootstrap attempts, kickstart a still-registered service (`launchctl kickstart -k`), otherwise fail with the exact manual recovery command.

**Verification.** Each phase: daemon review stage pass (phases 1–2), daemon verifier pass (all three), criteria 3/3, 3/3, 2/2. Merged tree: Go all ok (toolproc load-flakes pass alone), web 951/951, scan clean, docgen + refs + hooks gates ok.

**Spec.** SC-1..SC-5 ticked. SC-6 open: the runs were headless, `Verify: normal`, visible in `/api/phaseruns/report`, but the router placed them in XL/XL/L (decisions 79–81, applied=1), not tier M — the policy's risk/history weights escalate every swarmery phase with risk lines; operator decides whether to accept or re-run a no-risk phase.

**Follow-ups.** (1) The daemon's `SWARMERY_ROUTE_*` env leaks into executor children; phaserun model/effort tests are not hermetic (`t.Setenv`). (2) Deny rules don't cover `/usr/bin/curl`, `sh -c`, `[::1]` or python/node clients — prompt sentence only. (3) `internal/api/handlers.go` and three phaserun test files have gofmt drift on main. (4) A hand tick on a phase whose own run is still running can cost one extra plan review.
