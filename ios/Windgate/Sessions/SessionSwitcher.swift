import SwiftUI

struct SessionSwitcher: View {
    private static let width: CGFloat = 248
    private static let longest: CGFloat = 180
    private static let longTitle = 20

    let current: String

    @Environment(AppStore.self) private var store

    var body: some View {
        content
            .frame(width: Self.width, height: 44)
            .clipShape(.capsule)
            .background {
                Color.clear
                    .glassEffect(.regular, in: .capsule)
            }
            .buttonStyle(.plain)
    }

    private var content: some View {
        ViewThatFits(in: .horizontal) {
            pills

            ScrollViewReader { reader in
                ScrollView(.horizontal) { pills }
                    .scrollIndicators(.hidden)
                    .onAppear { reader.scrollTo(current) }
            }
        }
    }

    private var pills: some View {
        HStack(spacing: 4) {
            ForEach(store.sessions) { session in
                pill(session)
            }
        }
        .padding(4)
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
            .padding(.horizontal, 10)
            .frame(maxWidth: session.title.count > Self.longTitle ? Self.longest : nil, minHeight: 36)
            .background(selected ? Color.primary : Color.clear, in: .capsule)
            .contentShape(.capsule)
        }
        .accessibilityLabel("\(session.title), \(session.state.label)")
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}
