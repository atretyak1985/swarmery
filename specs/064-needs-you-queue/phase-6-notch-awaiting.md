# Phase 6 — Notch expands on awaiting_reply
Status: Pending
**Covers:** SC-6
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/needs-you-p6-notch` off `main` (after phase 1 merged) · **Depends on:** 1 · **Parallel with:** 3, 4, 5 · **Estimate:** 2–3 h

## Goal

The notch treats a session in `awaiting_reply` as needing the operator: it auto-expands, buckets the row as "needs you", and labels it "awaiting reply" — exactly like a pending approval. Zero package dependencies.

## Files to Create / Files to Modify

- Modify `tools/notch/Sources/SwarmeryNotch/Core/AttentionModel.swift` (`erroredSessions` ~L100, `needsAttention` ~L104, `bucket(for:)` ~L138, `shouldExpand` ~L149)
- Modify `tools/notch/Sources/SwarmeryNotch/UI/SessionRow.swift` (label for the new state)
- Modify `tools/notch/Sources/SwarmeryNotch/Daemon/Models.swift` only if `Session.status` is an enum (if it is a `String`, leave it)
- Modify `tools/notch/Tests/SwarmeryNotchTests/AttentionModelTests.swift`, `ModelsTests.swift` (if a fixture enumerates statuses)

## Implementation Details

```swift
/// Sessions that ended their turn and wait for a plain-text reply (daemon status, phase 1).
public var awaitingReplySessions: [Session] {
    sessions.values.filter { $0.status == "awaiting_reply" }
}
public var needsAttention: Bool {
    !pendingApprovals.isEmpty || !erroredSessions.isEmpty || !awaitingReplySessions.isEmpty
}
private func bucket(for session: Session, awaitingApproval: Bool) -> RowBucket {
    if awaitingApproval || session.status == "awaiting_reply" { return .needsYou }
    …
}
```
`erroredSessions` must also count `status == "awaiting_reply" && procState == "dead"` as errored (the daemon flips such rows to completed within one procwatch tick, but a stale snapshot must not show "needs you" for a dead process). Keep `shouldExpand`'s existing linger semantics; if it reads `needsAttention`, no change is needed — verify by test. Data source is unchanged: `GET /api/sessions` snapshot + `session_updated` WS frames already carry `status`.

## Copy-paste Agent Prompt

```
You are implementing phase 6 of the needs-you-queue plan in /Volumes/Work/swarmery, SwiftPM macOS package tools/notch
(macOS 14+, Package.swift dependencies MUST stay []). Phase 1 (daemon status 'awaiting_reply') is merged.
Fresh worktree: git worktree add ../swarmery-p6 -b feat/needs-you-p6-notch main

READ FIRST: tools/notch/Sources/SwarmeryNotch/Core/AttentionModel.swift, tools/notch/Sources/SwarmeryNotch/App.swift (L160-190,
shouldExpand usage), tools/notch/Sources/SwarmeryNotch/UI/SessionRow.swift, tools/notch/Sources/SwarmeryNotch/Daemon/Models.swift,
tools/notch/Tests/SwarmeryNotchTests/AttentionModelTests.swift, tools/notch/README.md.
Design: this phase doc.

TASKS
1. AttentionModel: awaitingReplySessions, needsAttention, bucket, erroredSessions dead-process case.
2. SessionRow: "awaiting reply" label for status awaiting_reply.
3. Tests in AttentionModelTests.swift: (a) snapshot with one awaiting_reply session → needsAttention true and
   shouldExpand(now:linger:) true; (b) row bucket .needsYou; (c) session_updated moving it to "active" → needsAttention false;
   (d) awaiting_reply + procState "dead" → errored, not needsYou; (e) existing approval/failed tests unchanged and green.
4. README.md: one line in the "when it expands" description adding awaiting reply.

DO NOT: add package dependencies; add a new daemon endpoint call (keep /api/sessions, /api/approvals, /api/ws, /api/usage);
install hooks.

VERIFY:
  swift build --package-path /Volumes/Work/swarmery-p6/tools/notch
  swift test --package-path /Volumes/Work/swarmery-p6/tools/notch

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, swift test summary line. No push/PR unless told.
```

## Dependencies

Phase 1 merged (the daemon must emit the status). Independent of phases 2–5.

## Acceptance Criteria

- [x] `grep -n "awaiting_reply" /Volumes/Work/swarmery/tools/notch/Sources/SwarmeryNotch/Core/AttentionModel.swift` matches in `needsAttention` and `bucket`.
- [x] `swift test --package-path /Volumes/Work/swarmery/tools/notch` passes, including new cases (a)–(d).
- [x] `grep -n "dependencies: \[\]" /Volumes/Work/swarmery/tools/notch/Package.swift` still matches.
- [x] `swift build --package-path /Volumes/Work/swarmery/tools/notch` exits 0.

## Notes

Installing the rebuilt notch (`make -C tools/notch install`) is an operator step after merge, not part of this phase.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T12:00:00Z
areas: [tools/notch/Sources/SwarmeryNotch/Core, tools/notch/Tests]
files: [tools/notch/Sources/SwarmeryNotch/Core/AttentionModel.swift, tools/notch/Tests/SwarmeryNotchTests/AttentionModelTests.swift]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["Session.status decoded as a closed enum rejects the new value"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-06T00:00:00Z
areas: [tools/notch/Sources/SwarmeryNotch/Core, tools/notch/Sources/SwarmeryNotch/UI, tools/notch/Tests]
files: [tools/notch/Sources/SwarmeryNotch/Core/AttentionModel.swift, tools/notch/Sources/SwarmeryNotch/UI/SessionRow.swift, tools/notch/Tests/SwarmeryNotchTests/AttentionModelTests.swift, tools/notch/README.md]
size_band: S
duration_band: <30m
outcome: done
risks: ["Session.status is already a String (Models.swift L43) — prior's enum risk is void", "erroredSessions dead-process clause must also drive bucket(.error) so a dead awaiting_reply row is not needsYou"]
confidence: 0.9
```

## Completion Report

**Shipped** — the notch expands for sessions in `awaiting_reply`, lists them in the "needs you" group and labels them "awaiting reply". 4 files, +85/−5: `Core/AttentionModel.swift` (`awaitingReplySessions`, joins `needsAttention`; a dead-process awaiting session counts as errored), `UI/SessionRow.swift` (orange "awaiting reply" text label, only in the needs-you bucket), `Tests/AttentionModelTests.swift` (cases a–d), `README.md`. `Models.swift` unchanged (`status` is a `String`). Commit and PR: pending operator approval.

**Verification** (reconciled tree `/Volumes/Work/swarmery-wt-needs-you-p6`, base `6bba71b9`)
- `swift test --package-path tools/notch` → `Executed 96 tests, with 0 failures`.
- `swift build --package-path tools/notch` → `Build complete!`.
- `Package.swift` → `dependencies: []` at L13 and L17.
- Review: PASS on spec and quality (no double counting; panel collapses when the status clears; label is text, not colour only).

**Deviations**
- `bucket(for:)` checks errored before `awaiting_reply` — the design snippet's order would put a dead awaiting row in needs-you, contradicting the doc's own `erroredSessions` rule and test (d).
- Criterion 1 is met by intent, not literally: `needsAttention` reaches `awaiting_reply` through `awaitingReplySessions` (the same indirection as the phase doc's own snippet), so the string sits in that helper and in `bucket`, not on the `needsAttention` line. Test (a) proves `needsAttention`/`shouldExpand` fire for it. Ticked on that basis; reviewer concurred.
- Executor worked on branch `feat/needs-you-p6-notch-agent` in the harness worktree (planned branch was checked out in the controller worktree); reconciled onto `feat/needs-you-p6-notch`.

**Deferred** — orange `caption2` label contrast in light mode: visual check on install (phase 7 manual leg).

**Blocked calls**
- Executor: one `git -C <worktree> status` refused by the worktree guard; re-run as plain `git status`. One `git checkout -B feat/needs-you-p6-notch` failed (branch checked out elsewhere); used a sibling branch name.
- Controller: none.

**Delegation cost**
- implementation-agent: ~2.3 min wall-clock.
- code-reviewer: ~0.6 min.

**What would have made this cheaper** — giving the executor a branch name that is not already checked out in the controller's worktree would have saved one failed checkout.
