# Needs-you queue + production-deploy approval class — Summary

**Task-id:** `2026-10-06-needs-you-queue` · **Closed:** 2026-10-06 · **Final main:** `965f4480`

## Objective

(A) Make a session that ended its turn with a plain-text question visible (`awaiting_reply`), optionally summarise the question with Haiku, and show everything blocked on the operator in one Needs-you queue (API, web, notch). (B) A remote yes can let a session build, never ship: a `prod-deploy` approval class that only the session's own terminal can confirm.

## What shipped

| # | Phase | PR | Merge commit |
|---|---|---|---|
| 1 | `awaiting_reply` detector + `sessions.entrypoint` (migration 0095) | #470 | `6bba71b9` |
| 2 | `prod-deploy` approval class (migration 0096) | #471 | `1804dd3f` |
| 3 | `GET /api/needs-you` | #473 | `f1c66941` |
| 4 | Flag-gated Haiku reply extractor (migration 0099; off by default) | #475 | `f4cfe3a8` |
| 5 | Web Needs-you page + confirm-locally everywhere | #476 | `5e493569` |
| 6 | Notch expands on `awaiting_reply` | #474 | `3f4fc0bc` |
| 7 | Quality gate (this doc) | — | verified on `965f4480` |

## Verification (on `main` 965f4480, detached gate worktree)

- `make -C tools/swarmery test` — PASS; three load-flaky tests in untouched code (`api TestListApprovals`, `api TestAccountsListBindingDiscoveryIsCached`, `claudeprobe TestProbeTimeoutKillsProcessGroup`) passed on `-count=1` re-run.
- Go coverage with the CI filter — **84.1%** (floor 70%).
- Web `npm run build` PASS; `npm test` 683 passed.
- Notch `swift build` PASS; `swift test` 96 passed.
- `scan-flavor.sh` clean; `apply-counts.sh --check` exit 0.
- Migration-collision tests (`TestMigrateRefusesAVersionClaimedByAnotherFile`, `…IsIdempotentWhenNamesMatch`, `…CatchesUpFromAnOlderVersion`) PASS; no duplicate migration numbers on main.
- Live: daemon build `0.2.1-161-g965f4480` (migration 99) answered `GET /api/needs-you` with a real `awaiting_reply` session; `/needs-you` rendered it (desktop and 375 px); notch reinstalled from main and running.

## SC traceability

| SC | Proving tests (on main) |
|---|---|
| SC-1 | `internal/ingest/awaiting_test.go`: `TestAwaitingReplyDetector`, `…IgnoresSubagentTurns`, `…AwaitAfterKnob`, `…EntrypointFirstWins` |
| SC-2 | `TestAwaitingReplyClearsOnNextBatch`; `internal/procwatch/ticker_awaiting_test.go`: `TestCheckAll_AwaitingReplyDeadPidCompletes`, `…HeuristicMatch_BindsAwaitingReply`; detector case (b) sdk-cli |
| SC-3 | `internal/replyextract/replyextract_test.go`: `TestNewIsOffByDefault`, `TestExtractCachesPerTurn`, `TestExtractDailyCap`, `TestExtractConcurrentTransitionIsDropped`, `TestParseValidates` |
| SC-4 | `internal/api/needs_you_test.go`: `TestNeedsYouOrderAndKinds`, `…JSONShape`, `…Dedupe`, `…ProjectScope`, `…Exclusions` |
| SC-5 | `web/src/pages/NeedsYou.test.tsx`: "copies the reply prefix…", "refetches on a WS permission_resolved frame", "renders rows oldest blocker first" |
| SC-6 | `tools/notch/Tests/SwarmeryNotchTests/AttentionModelTests.swift`: `testAwaitingReplySessionExpandsThePanel`, `…SortsIntoNeedsYou`, `…MovingToActiveClearsAttention`, `…WithDeadProcessIsErroredNotNeedsYou`; `Package.swift` `dependencies: []` |
| SC-7 | `internal/api/approvals_prod_deploy_test.go`: `TestProdDeployHookAnswers204AndRefusesRemoteDecisions`, `TestProdDeployPendingRowRefused`; `internal/approvals/rules_test.go`: `TestOpenProdDeployHandsOffToTerminal`, `TestOpenProdDeployIgnoresApproveRules` |
| SC-8 | `internal/approvals/prodguard_test.go`: `TestProdGuardDefaults`, `…Extras`, `…ProjectFile`, `…MalformedProjectFileKeepsDefaults`; scan-flavor clean, no `plugins/**` change |
| SC-9 | `NeedsYou.test.tsx`: "offers no allow / approve / deny on a prod_deploy_local row", "renders an approval with the Approvals card, and hides approve for a prod-deploy request" |
| SC-10 | Gates above |

## Follow-ups

1. **PreToolUse `ask` hook** for allowlisted / bypass-mode deploys — separate plan `../../prod-deploy-pretooluse-ask/plan/`.
2. **Resume-based reply delivery** for headless sessions (deliberately out of scope).
3. **Turn `--reply-extract` on** after about a week of `awaiting_reply` data, then judge the suggestion quality.
4. **False positives from finished runs**: in this repo every run closes with the four-heading report, so every finished interactive session shows as `awaiting_reply` (the first live item was exactly that, `asksQuestion: false`). Consider ranking or filtering on `asksQuestion`, or letting the extractor return "no question" and hide those rows.
5. `acctops/move.go:201-202` — guard `awaiting_reply` (and maybe `orphaned`) sessions against account moves without `--force`.
6. `ingest/status.go` status `UPDATE` without compare-and-set on the scanned status (pre-existing race).
7. Approvals: `riskClassLocked` reads `project.json` under the approvals mutex; a failed hand-off can leave a pending prod row for ~120 s.
8. Web: `Timeline.tsx:212` still labels a prod-deploy event "approve"; no tests for the Inbox / Today / Overview guards; mobile bottom nav (11 entries) overflows at 375 px — "Knowledge" is cut off; the Needs-you card shows raw markdown (`**Unverified**`).
9. Load-flaky tests to fix as their own task: `dispatch`, `toolproc`, `phaserun`, `claudeprobe`, `usage`, `acctops`, `api TestListApprovals`, `scripts/tests/accounts-preflight.test.sh` (i5, also on CI).
10. Migration numbers are handed out by parallel sessions without coordination (0099 collided with PR #477; fixed by renumbering it to 0100).
11. **Notch on-screen check still not done** (2026-10-07): `screencapture` from the agent terminal has no Screen Recording permission. Live API check at the time: 5 items (2 `awaiting_reply`, 3 `prod_deploy_local`). One `awaiting_reply` ("Команда чекає на завершення у фоні…") is the known background-task false positive.
12. `prod_deploy_local` items for ended or cancelled sessions linger up to 24 h — see the prod-deploy plan SUMMARY follow-up 9.
