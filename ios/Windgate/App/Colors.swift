import SwiftUI
import UIKit

extension UIColor {
    convenience init(packed value: UInt32) {
        self.init(
            red: CGFloat(value >> 24 & 0xff) / 255,
            green: CGFloat(value >> 16 & 0xff) / 255,
            blue: CGFloat(value >> 8 & 0xff) / 255,
            alpha: CGFloat(value & 0xff) / 255
        )
    }
}

extension Color {
    init(packed value: UInt32) {
        self.init(uiColor: UIColor(packed: value))
    }
}

extension View {
    func mainAction() -> some View {
        buttonStyle(.glassProminent)
            .tint(Color.primary)
            .foregroundStyle(Color(uiColor: .systemBackground))
    }
}

extension SessionPhase {
    var tint: Color {
        switch self {
        case .connecting: .orange
        case .connected: .green
        case .failed: .red
        case .closed: .secondary
        }
    }

    var label: String {
        switch self {
        case .connecting: "Connecting…"
        case .connected: "Connected"
        case .failed: "Connection failed"
        case .closed: "Disconnected"
        }
    }
}
