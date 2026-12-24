import SwiftUI
import UIKit

@MainActor
final class ShieldWindow {
    private var window: UIWindow?

    func show(_ visible: Bool, store: AppStore) {
        guard visible else {
            close()
            return
        }

        guard let shield = window ?? open(store) else { return }

        window = shield
        shield.isHidden = false

        if store.status != .open {
            shield.makeKey()
        }
    }

    private func open(_ store: AppStore) -> UIWindow? {
        guard let scene = UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene }).first else { return nil }

        let shield = UIWindow(windowScene: scene)
        shield.windowLevel = .alert + 1
        shield.rootViewController = UIHostingController(rootView: LockView().environment(store))
        return shield
    }

    private func close() {
        guard let shield = window else { return }

        window = nil
        shield.isHidden = true
        shield.windowScene?.windows.first { $0 !== shield }?.makeKey()
    }
}
