// AttentionModel is a pure reducer, so every test here is
// state = reduce(state, event) + an assertion — no sleeping, no daemon, no
// clock. `now`/`at` are always literal Date values the test controls.
import XCTest
@testable import SwarmeryNotch

final class AttentionModelTests: XCTestCase {

    private func makeSession(id: Int, status: String = "active", procState: String? = "running") -> Session {
        Session(id: id, sessionUuid: "uuid-\(id)", projectName: "proj", status: status, title: "t", why: nil, procState: procState)
    }

    private func makeApproval(id: Int, sessionId: Int, status: String = "pending") -> PermissionRequest {
        PermissionRequest(
            id: id, sessionId: sessionId, toolName: "Bash", requestJson: "{}", status: status,
            requestedAt: "2026-01-01T00:00:00Z", resolvedAt: nil, resolvedVia: nil, reason: nil,
            expiresAt: "2026-01-01T00:02:00Z"
        )
    }

    // MARK: - pending approval ⇒ shouldExpand

    func testPendingApprovalExpandsThePanel() {
        let state = AttentionModel.reduce(AttentionState(), .permissionRequested(makeApproval(id: 1, sessionId: 10)))

        XCTAssertTrue(state.needsAttention)
        XCTAssertTrue(state.shouldExpand(now: Date(), linger: 3))
    }

    func testPendingApprovalSortsItsSessionIntoNeedsYou() {
        var state = AttentionModel.reduce(AttentionState(), .snapshot(sessions: [makeSession(id: 10)], approvals: [], usage: nil))
        state = AttentionModel.reduce(state, .permissionRequested(makeApproval(id: 1, sessionId: 10)))

        XCTAssertEqual(state.rows.first?.bucket, .needsYou)
    }

    // MARK: - resolved ⇒ collapses after linger

    func testResolvedApprovalCollapsesOnlyAfterTheLingerWindow() {
        var state = AttentionModel.reduce(AttentionState(), .permissionRequested(makeApproval(id: 1, sessionId: 10)))
        let resolvedAt = Date(timeIntervalSince1970: 1_000)
        state = AttentionModel.reduce(
            state, .permissionResolved(makeApproval(id: 1, sessionId: 10, status: "approved"), at: resolvedAt)
        )

        XCTAssertFalse(state.needsAttention)
        XCTAssertTrue(state.pendingApprovals.isEmpty)
        // Still inside the linger window: stays expanded.
        XCTAssertTrue(state.shouldExpand(now: resolvedAt.addingTimeInterval(1), linger: 3))
        // Past the linger window: collapses.
        XCTAssertFalse(state.shouldExpand(now: resolvedAt.addingTimeInterval(4), linger: 3))
    }

    func testANewerAttentionEventDuringTheLingerWindowKeepsItExpanded() {
        var state = AttentionModel.reduce(AttentionState(), .permissionRequested(makeApproval(id: 1, sessionId: 10)))
        let resolvedAt = Date(timeIntervalSince1970: 1_000)
        state = AttentionModel.reduce(
            state, .permissionResolved(makeApproval(id: 1, sessionId: 10, status: "approved"), at: resolvedAt)
        )
        state = AttentionModel.reduce(state, .permissionRequested(makeApproval(id: 2, sessionId: 11)))

        XCTAssertTrue(state.shouldExpand(now: resolvedAt.addingTimeInterval(10), linger: 3))
    }

    // MARK: - error session ⇒ expand

    func testDeadProcessOnAnActiveSessionExpandsThePanel() {
        let errored = makeSession(id: 5, status: "active", procState: "dead")
        let state = AttentionModel.reduce(AttentionState(), .snapshot(sessions: [errored], approvals: [], usage: nil))

        XCTAssertTrue(state.needsAttention)
        XCTAssertEqual(state.rows.first?.bucket, .error)
        XCTAssertTrue(state.shouldExpand(now: Date(), linger: 3))
    }

    func testOrphanedProcStateIsNotTreatedAsAnError() {
        // Headless/background runs routinely report `orphaned` — see the
        // comment on AttentionState.erroredSessions. This must NOT expand.
        let orphaned = makeSession(id: 6, status: "active", procState: "orphaned")
        let state = AttentionModel.reduce(AttentionState(), .snapshot(sessions: [orphaned], approvals: [], usage: nil))

        XCTAssertFalse(state.needsAttention)
        XCTAssertEqual(state.rows.first?.bucket, .working)
        XCTAssertFalse(state.shouldExpand(now: Date(), linger: 3))
    }

    // MARK: - awaiting reply ⇒ needs you

    func testAwaitingReplySessionExpandsThePanel() {
        let awaiting = makeSession(id: 7, status: "awaiting_reply", procState: "running")
        let state = AttentionModel.reduce(AttentionState(), .snapshot(sessions: [awaiting], approvals: [], usage: nil))

        XCTAssertTrue(state.needsAttention)
        XCTAssertEqual(state.awaitingReplySessions.map(\.id), [7])
        XCTAssertTrue(state.shouldExpand(now: Date(timeIntervalSince1970: 1_000), linger: 3))
    }

    func testAwaitingReplySessionSortsIntoNeedsYou() {
        let working = makeSession(id: 1, status: "active", procState: "running")
        let awaiting = makeSession(id: 2, status: "awaiting_reply", procState: "orphaned")
        let state = AttentionModel.reduce(AttentionState(), .snapshot(sessions: [working, awaiting], approvals: [], usage: nil))

        XCTAssertEqual(state.rows.map(\.session.id), [2, 1])
        XCTAssertEqual(state.rows.first?.bucket, .needsYou)
    }

    func testAwaitingReplyMovingToActiveClearsAttention() {
        var state = AttentionModel.reduce(
            AttentionState(), .snapshot(sessions: [makeSession(id: 7, status: "awaiting_reply")], approvals: [], usage: nil)
        )
        XCTAssertTrue(state.needsAttention)

        state = AttentionModel.reduce(state, .sessionUpdated(makeSession(id: 7, status: "active", procState: "running")))

        XCTAssertFalse(state.needsAttention)
        XCTAssertTrue(state.awaitingReplySessions.isEmpty)
        XCTAssertEqual(state.rows.first?.bucket, .working)
        XCTAssertFalse(state.shouldExpand(now: Date(timeIntervalSince1970: 1_000), linger: 3))
    }

    func testAwaitingReplyWithDeadProcessIsErroredNotNeedsYou() {
        // A stale snapshot can still carry awaiting_reply for a process the
        // daemon is about to flip to completed — nobody can reply to it.
        let dead = makeSession(id: 8, status: "awaiting_reply", procState: "dead")
        let state = AttentionModel.reduce(AttentionState(), .snapshot(sessions: [dead], approvals: [], usage: nil))

        XCTAssertEqual(state.erroredSessions.map(\.id), [8])
        XCTAssertTrue(state.awaitingReplySessions.isEmpty)
        XCTAssertEqual(state.rows.first?.bucket, .error)
    }

    // MARK: - dismissed by the operator ⇒ stays closed until something new

    func testDismissingAnAwaitingReplySessionClosesThePanel() {
        // awaiting_reply lasts until the operator answers — hours, sometimes.
        // The × button has to win over it or the panel can never be closed.
        let state = AttentionModel.reduce(
            AttentionState(), .snapshot(sessions: [makeSession(id: 7, status: "awaiting_reply")], approvals: [], usage: nil)
        )
        var dismissal = AttentionDismissal()
        dismissal.dismiss(state)

        XCTAssertTrue(state.needsAttention)
        XCTAssertFalse(state.shouldExpand(now: Date(timeIntervalSince1970: 1_000), linger: 3, dismissal: dismissal))
    }

    func testDismissalCoversApprovalsAndErroredSessionsToo() {
        var state = AttentionModel.reduce(
            AttentionState(), .snapshot(sessions: [makeSession(id: 5, status: "active", procState: "dead")], approvals: [], usage: nil)
        )
        state = AttentionModel.reduce(state, .permissionRequested(makeApproval(id: 1, sessionId: 10)))
        var dismissal = AttentionDismissal()
        dismissal.dismiss(state)

        XCTAssertFalse(state.shouldExpand(now: Date(timeIntervalSince1970: 1_000), linger: 3, dismissal: dismissal))
    }

    func testSomethingNewAfterADismissalExpandsThePanelAgain() {
        var state = AttentionModel.reduce(
            AttentionState(), .snapshot(sessions: [makeSession(id: 7, status: "awaiting_reply")], approvals: [], usage: nil)
        )
        var dismissal = AttentionDismissal()
        dismissal.dismiss(state)

        state = AttentionModel.reduce(state, .permissionRequested(makeApproval(id: 1, sessionId: 10)))
        dismissal.observe(state)

        XCTAssertTrue(state.shouldExpand(now: Date(timeIntervalSince1970: 1_000), linger: 3, dismissal: dismissal))
    }

    func testADismissedSessionThatAsksAgainExpandsThePanelAgain() {
        var state = AttentionModel.reduce(
            AttentionState(), .snapshot(sessions: [makeSession(id: 7, status: "awaiting_reply")], approvals: [], usage: nil)
        )
        var dismissal = AttentionDismissal()
        dismissal.dismiss(state)

        // The operator replied, the session went back to work…
        state = AttentionModel.reduce(state, .sessionUpdated(makeSession(id: 7, status: "active")))
        dismissal.observe(state)
        XCTAssertFalse(state.shouldExpand(now: Date(timeIntervalSince1970: 1_000), linger: 3, dismissal: dismissal))

        // …and ended its next turn with another question: that one is new.
        state = AttentionModel.reduce(state, .sessionUpdated(makeSession(id: 7, status: "awaiting_reply")))
        dismissal.observe(state)
        XCTAssertTrue(state.shouldExpand(now: Date(timeIntervalSince1970: 1_000), linger: 3, dismissal: dismissal))
    }

    func testDismissingDuringTheLingerWindowClosesAtOnce() {
        var state = AttentionModel.reduce(AttentionState(), .permissionRequested(makeApproval(id: 1, sessionId: 10)))
        let resolvedAt = Date(timeIntervalSince1970: 1_000)
        state = AttentionModel.reduce(
            state, .permissionResolved(makeApproval(id: 1, sessionId: 10, status: "approved"), at: resolvedAt)
        )
        var dismissal = AttentionDismissal()
        dismissal.dismiss(state)

        XCTAssertFalse(state.shouldExpand(now: resolvedAt.addingTimeInterval(1), linger: 3, dismissal: dismissal))

        // A later resolution is a new outcome and lingers as usual.
        state = AttentionModel.reduce(state, .permissionRequested(makeApproval(id: 2, sessionId: 10)))
        let secondResolvedAt = resolvedAt.addingTimeInterval(60)
        state = AttentionModel.reduce(
            state, .permissionResolved(makeApproval(id: 2, sessionId: 10, status: "approved"), at: secondResolvedAt)
        )
        dismissal.observe(state)
        XCTAssertTrue(state.shouldExpand(now: secondResolvedAt.addingTimeInterval(1), linger: 3, dismissal: dismissal))
    }

    func testWithoutADismissalNothingChanges() {
        let state = AttentionModel.reduce(
            AttentionState(), .snapshot(sessions: [makeSession(id: 7, status: "awaiting_reply")], approvals: [], usage: nil)
        )

        XCTAssertTrue(state.shouldExpand(now: Date(timeIntervalSince1970: 1_000), linger: 3, dismissal: AttentionDismissal()))
    }

    // MARK: - reconnect ⇒ snapshot replaces

    func testSnapshotReplacesRatherThanMergesStaleState() {
        var state = AttentionModel.reduce(AttentionState(), .permissionRequested(makeApproval(id: 1, sessionId: 10)))
        state = AttentionModel.reduce(state, .sessionUpdated(makeSession(id: 10)))
        XCTAssertEqual(state.pendingApprovals.count, 1)
        XCTAssertEqual(state.sessions.count, 1)

        // A fresh snapshot after reconnect REPLACES state — the daemon never
        // replays frames missed while offline (docs/ws-protocol.md).
        state = AttentionModel.reduce(state, .snapshot(sessions: [], approvals: [], usage: nil))

        XCTAssertTrue(state.pendingApprovals.isEmpty)
        XCTAssertTrue(state.sessions.isEmpty)
        XCTAssertFalse(state.needsAttention)
    }

    func testSnapshotOnlyKeepsApprovalsStillPending() {
        // A snapshot can legitimately include resolved rows (the REST
        // endpoint's default filters to pending, but the reducer must not
        // assume that — it filters defensively itself).
        let stillPending = makeApproval(id: 1, sessionId: 10, status: "pending")
        let alreadyResolved = makeApproval(id: 2, sessionId: 11, status: "approved")
        let state = AttentionModel.reduce(AttentionState(), .snapshot(sessions: [], approvals: [stillPending, alreadyResolved], usage: nil))

        XCTAssertEqual(state.pendingApprovals.count, 1)
        XCTAssertNotNil(state.pendingApprovals[1])
        XCTAssertNil(state.pendingApprovals[2])
    }

    // MARK: - rows ordering

    func testRowsSortNeedsYouThenErrorThenWorkingThenIdle() {
        let idle = makeSession(id: 1, status: "completed", procState: "dead")
        let working = makeSession(id: 2, status: "active", procState: "running")
        let errored = makeSession(id: 3, status: "active", procState: "dead")
        let needsYou = makeSession(id: 4, status: "waiting_approval", procState: "running")
        var state = AttentionModel.reduce(
            AttentionState(), .snapshot(sessions: [idle, working, errored, needsYou], approvals: [], usage: nil)
        )
        state = AttentionModel.reduce(state, .permissionRequested(makeApproval(id: 100, sessionId: 4)))

        XCTAssertEqual(state.rows.map(\.bucket), [.needsYou, .error, .working, .idle])
    }

    // MARK: - phase items (GET /api/needs-you, kind == "phase")

    private func needsYouFixture() throws -> [NeedsYouItem] {
        let url = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("Fixtures")
            .appendingPathComponent("needs-you.json")
        return try JSONDecoder().decode(NeedsYouResponse.self, from: Data(contentsOf: url)).items
    }

    private let dashboard = URL(string: "http://localhost:7777")!

    func testPhaseItemsCountsOnlyPhaseKindItems() throws {
        let items = try needsYouFixture()
        let state = AttentionModel.reduce(AttentionState(), .needsYouUpdated(items))

        XCTAssertEqual(items.count, 3)
        XCTAssertEqual(state.phaseItems.count, 2)
        XCTAssertTrue(state.needsAttention)
    }

    func testPhaseItemsFirstIsTheOldestBlocker() throws {
        let state = AttentionModel.reduce(AttentionState(), .needsYouUpdated(try needsYouFixture()))

        let first = try XCTUnwrap(state.phaseItems.first)
        XCTAssertEqual(first.phase?.name, "Ship the API")
        XCTAssertEqual(first.phase?.seq, 3)
        XCTAssertEqual(first.preview, "A decision is waiting for your answer")
        XCTAssertEqual(PhaseItemsRow.title(of: first), "Line items rollout · Phase 3: Ship the API")
    }

    func testPhaseItemURLIsBuiltFromSlugPlanAndSeq() throws {
        let state = AttentionModel.reduce(AttentionState(), .needsYouUpdated(try needsYouFixture()))

        let first = try XCTUnwrap(state.phaseItems.first)
        XCTAssertTrue(first.hasDashboardLink)
        XCTAssertEqual(
            first.dashboardURL(base: dashboard)?.absoluteString,
            "http://localhost:7777/p/orders/plans/2026-12-01-line-items-rollout/phase/3"
        )
    }

    func testPhaseItemWithoutPlanExternalIdHasNoURL() throws {
        let state = AttentionModel.reduce(AttentionState(), .needsYouUpdated(try needsYouFixture()))

        let second = try XCTUnwrap(state.phaseItems.last)
        XCTAssertEqual(second.phase?.planExternalId, "")
        XCTAssertFalse(second.hasDashboardLink)
        XCTAssertNil(second.dashboardURL(base: dashboard))

        let absent = NeedsYouItem(
            kind: "phase", projectSlug: "orders",
            phase: NeedsYouPhase(planExternalId: nil, seq: 2, name: "x")
        )
        XCTAssertNil(absent.dashboardURL(base: dashboard))
        XCTAssertFalse(absent.hasDashboardLink)
    }

    func testANewPhaseItemExpandsThePanelLikeANewApproval() throws {
        let items = try needsYouFixture()
        var state = AttentionModel.reduce(AttentionState(), .needsYouUpdated(Array(items.prefix(2))))
        var dismissal = AttentionDismissal()
        XCTAssertTrue(state.shouldExpand(now: Date(), linger: 3, dismissal: dismissal))

        dismissal.dismiss(state)
        XCTAssertFalse(state.shouldExpand(now: Date(), linger: 3, dismissal: dismissal))

        state = AttentionModel.reduce(state, .needsYouUpdated(items))
        dismissal.observe(state)
        XCTAssertTrue(state.shouldExpand(now: Date(), linger: 3, dismissal: dismissal),
                      "a phase item the operator has not seen reopens the panel")
    }

    func testANeedsYouUpdateReplacesThePreviousList() throws {
        var state = AttentionModel.reduce(AttentionState(), .needsYouUpdated(try needsYouFixture()))
        state = AttentionModel.reduce(state, .needsYouUpdated([]))

        XCTAssertTrue(state.phaseItems.isEmpty)
        XCTAssertFalse(state.needsAttention)
    }
}
