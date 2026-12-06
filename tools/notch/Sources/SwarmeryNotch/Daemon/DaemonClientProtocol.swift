// The subset of DaemonClient's surface AppCoordinator depends on -- a seam
// so tests can inject a fake without a real daemon on :7777. DaemonClient
// itself conforms for free below (it already has these exact method
// signatures, see DaemonClient.swift -- default parameter values are not
// part of a protocol requirement's signature, so they carry over unchanged).
import Foundation

public protocol DaemonClientProtocol: Sendable {
    func snapshot() async throws -> DaemonSnapshot
    /// `GET /api/usage`; `fresh` bypasses the daemon's 30-second cache
    /// (`?fresh=1`, what the dashboard's refresh button sends).
    func usage(fresh: Bool) async throws -> UsageReport
    /// `GET /api/needs-you` — re-read on every `plan_updated` frame.
    func fetchNeedsYou() async throws -> [NeedsYouItem]
    func approve(id: Int, decision: ApprovalDecision, reason: String?) async throws
    func stop(sessionId: Int) async throws
    func kill(sessionId: Int, force: Bool) async throws
}

extension DaemonClient: DaemonClientProtocol {}
