// "Phases waiting on you: N" — the needs-you phase items in one row: the
// count, then the oldest one (plan · phase, and its blocker's one-liner).
// Clicking opens the dashboard on that phase, where its one action lives;
// the notch itself answers nothing (see the phase doc's Notes). An item that
// names no plan renders as plain text — not a disabled button.
import SwiftUI

struct PhaseItemsRow: View {
    let items: [NeedsYouItem]
    let actions: WidgetActions

    var body: some View {
        if let first = items.first {
            VStack(alignment: .leading, spacing: 4) {
                Text("Phases waiting on you: \(items.count)")
                    .font(.callout.bold())
                if first.hasDashboardLink {
                    Button {
                        actions.openPhase(first)
                    } label: {
                        label(for: first)
                    }
                    .buttonStyle(.plain)
                    .accessibilityHint("Opens this phase on the dashboard")
                } else {
                    label(for: first)
                }
            }
            .padding(8)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
        }
    }

    private func label(for item: NeedsYouItem) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 4) {
                Text(Self.title(of: item))
                    .font(.caption)
                    .lineLimit(1)
                if item.hasDashboardLink {
                    Image(systemName: "arrow.up.right.square")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                }
            }
            if let preview = item.preview, !preview.isEmpty {
                Text(preview)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }
        }
        .contentShape(Rectangle())
    }

    /// "<plan> · Phase <seq>: <name>" — built from the phase when the daemon
    /// sends one, else the item's own `sessionName` (the daemon composes the
    /// same string there).
    static func title(of item: NeedsYouItem) -> String {
        if let phase = item.phase {
            let plan = phase.planTitle.flatMap { $0.isEmpty ? nil : $0 } ?? phase.planExternalId ?? ""
            let head = plan.isEmpty ? "" : "\(plan) · "
            return "\(head)Phase \(phase.seq): \(phase.name)"
        }
        return item.sessionName ?? "Phase"
    }
}
