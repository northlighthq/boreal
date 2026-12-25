import SwiftUI

struct SessionSwitcher: View {
    let current: String

    @Environment(AppStore.self) private var store

    var body: some View {
        ScrollViewReader { reader in
            ScrollView(.horizontal) {
                HStack(spacing: 4) {
                    ForEach(store.sessions) { session in
                        pill(session)
                    }
                }
                .padding(4)
            }
            .scrollIndicators(.hidden)
            .onAppear { reader.scrollTo(current) }
        }
        .frame(width: 220, height: 44)
        .clipShape(.capsule)
        .glassEffect(.regular.interactive(), in: .capsule)
        .buttonStyle(.plain)
    }

    private func pill(_ session: Session) -> some View {
        let selected = session.id == current

        return Button { store.change(to: session.id) } label: {
            HStack(spacing: 6) {
                StatusDot(phase: session.state)
                Text(session.title)
                    .font(.subheadline.weight(.semibold))
                    .lineLimit(1)
            }
            .foregroundStyle(selected ? Color(uiColor: .systemBackground) : Color.primary)
            .padding(.horizontal, 12)
            .frame(minWidth: 104, minHeight: 36)
            .background(selected ? Color.primary : Color.clear, in: .capsule)
            .contentShape(.capsule)
        }
        .accessibilityLabel("\(session.title), \(session.state.label)")
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}
