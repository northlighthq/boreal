import SwiftUI

struct KeyBar: View {
    let controller: TerminalController

    var body: some View {
        GlassEffectContainer(spacing: 8) {
            HStack(spacing: 8) {
                ScrollView(.horizontal) {
                    HStack(spacing: 0) {
                        ForEach(BarKey.all) { key in
                            KeyButton(key: key, latched: isLatched(key)) { controller.perform(key.action) }
                        }
                    }
                    .padding(.horizontal, 6)
                }
                .scrollIndicators(.hidden)
                .clipShape(.capsule)
                .glassEffect(.regular.interactive(), in: .capsule)

                Button(controller.keyboardShown ? "Hide the Keyboard" : "Show the Keyboard", systemImage: controller.keyboardShown ? "keyboard.chevron.compact.down" : "keyboard") {
                    controller.toggleKeyboard()
                }
                .labelStyle(.iconOnly)
                .frame(width: 44, height: 44)
                .contentShape(.circle)
                .glassEffect(.regular.interactive(), in: .circle)
            }
        }
        .buttonStyle(.plain)
        .padding(.horizontal, 12)
        .padding(.vertical, 6)
    }

    private func isLatched(_ key: BarKey) -> Bool {
        guard case let .latch(modifier) = key.action else { return false }
        return controller.latched.contains(modifier)
    }
}

private struct KeyButton: View {
    let key: BarKey
    let latched: Bool
    let press: () -> Void

    var body: some View {
        Button(action: press) {
            label
                .font(.callout.weight(.medium))
                .foregroundStyle(latched ? Color(uiColor: .systemBackground) : Color.primary)
                .frame(minWidth: 38, minHeight: 36)
                .background(latched ? Color.primary : Color.clear, in: .capsule)
                .frame(minHeight: 44)
                .contentShape(.rect)
        }
        .buttonRepeatBehavior(.enabled)
        .accessibilityLabel(key.name)
        .accessibilityAddTraits(latched ? .isSelected : [])
    }

    @ViewBuilder
    private var label: some View {
        if let symbol = key.symbol {
            Image(systemName: symbol)
        } else {
            Text(key.name)
        }
    }
}
