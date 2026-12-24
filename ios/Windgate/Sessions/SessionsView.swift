import SwiftUI

struct SessionsView: View {
    @Environment(AppStore.self) private var store

    var body: some View {
        @Bindable var store = store

        NavigationStack(path: $store.terminals) {
            List(store.sessions) { session in
                NavigationLink(value: session.id) {
                    SessionRow(session: session)
                }
                .swipeActions(edge: .trailing) {
                    Button("Disconnect", systemImage: "xmark", role: .destructive) { store.close(session.id) }
                }
            }
            .overlay {
                if store.sessions.isEmpty { empty }
            }
            .navigationTitle("Sessions")
            .navigationDestination(for: String.self) { id in
                TerminalScreen(id: id)
                    .id(id)
            }
        }
    }

    private var empty: some View {
        ContentUnavailableView {
            Label("No Open Sessions", systemImage: "apple.terminal")
        } description: {
            Text("Choose a host to start one.")
        } actions: {
            Button("Show Hosts") { store.tab = .hosts }
                .buttonStyle(.glass)
        }
    }
}

struct SessionRow: View {
    let session: Session

    var body: some View {
        HStack(spacing: 12) {
            StatusDot(phase: session.state)

            VStack(alignment: .leading, spacing: 2) {
                Text(session.title)
                Text(session.state.label)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .lineLimit(1)

            Spacer(minLength: 0)

            Text(session.opened, style: .time)
                .font(.footnote)
                .foregroundStyle(.tertiary)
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

struct SessionAccessory: View {
    let session: Session
    let others: Int

    @Environment(AppStore.self) private var store
    @Environment(\.tabViewBottomAccessoryPlacement) private var placement

    var body: some View {
        Button { store.open(session.id) } label: {
            HStack(spacing: 10) {
                StatusDot(phase: session.state)

                Text(session.title)
                    .font(.subheadline.weight(.semibold))

                if placement != .inline {
                    Text(others > 0 ? "\(others) more open" : session.state.label)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }

                Spacer(minLength: 0)

                Image(systemName: "chevron.up")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(.secondary)
            }
            .lineLimit(1)
            .padding(.horizontal, 16)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Open \(session.title), \(session.state.label)")
    }
}
