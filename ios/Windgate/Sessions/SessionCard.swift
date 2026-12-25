import SwiftUI

struct SessionCards: View {
    private static let width: CGFloat = 264

    @Environment(AppStore.self) private var store

    var body: some View {
        if store.sessions.count == 1, let session = store.sessions.first {
            SessionCard(session: session)
                .padding(.horizontal, 16)
        } else {
            ScrollView(.horizontal) {
                HStack(spacing: 12) {
                    ForEach(store.sessions) { session in
                        SessionCard(session: session)
                            .frame(width: Self.width)
                    }
                }
                .padding(.horizontal, 16)
            }
            .scrollIndicators(.hidden)
        }
    }
}

struct SessionCard: View {
    let session: Session

    @Environment(AppStore.self) private var store

    var body: some View {
        Button { store.open(session.id) } label: {
            VStack(alignment: .leading, spacing: 0) {
                screen
                    .frame(height: 124)
                    .padding(.horizontal, 8)
                    .padding(.top, 8)

                HStack(spacing: 8) {
                    StatusDot(phase: session.state)
                    Text(session.title)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Color.white)
                    Spacer(minLength: 0)
                    detail
                        .font(.footnote)
                        .foregroundStyle(Color.white.opacity(0.6))
                }
                .lineLimit(1)
                .padding(.horizontal, 16)
                .padding(.vertical, 12)
            }
            .background(Color.sessionCard, in: .rect(cornerRadius: 24))
            .contentShape(.rect(cornerRadius: 24))
        }
        .buttonStyle(.plain)
        .contextMenu {
            Button("Disconnect", systemImage: "xmark", role: .destructive) { store.close(session.id) }
        }
        .accessibilityLabel("Open \(session.title), \(session.state.label)")
    }

    @ViewBuilder
    private var screen: some View {
        if session.state == .failed {
            VStack(alignment: .leading, spacing: 4) {
                Text(session.problem ?? "Connection failed")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Color.white)
                Text(session.hint ?? "")
                    .font(.footnote)
                    .foregroundStyle(Color.white.opacity(0.6))
                Spacer(minLength: 0)
            }
            .multilineTextAlignment(.leading)
            .padding(8)
            .frame(maxWidth: .infinity, alignment: .leading)
        } else {
            SessionPreview(id: session.id)
        }
    }

    @ViewBuilder
    private var detail: some View {
        if session.state == .connected {
            Text(session.opened, style: .time)
        } else {
            Text(session.state == .failed ? "Failed" : session.state.label)
        }
    }
}

struct StatusDot: View {
    let phase: SessionPhase

    var body: some View {
        Circle()
            .fill(phase.tint)
            .frame(width: 8, height: 8)
            .accessibilityHidden(true)
    }
}
