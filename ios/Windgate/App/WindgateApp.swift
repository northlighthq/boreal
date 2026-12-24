import SwiftUI

@main
struct WindgateApp: App {
    @State private var store = AppStore()
    @Environment(\.scenePhase) private var phase

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(store)
                .onChange(of: phase, initial: true) { _, phase in store.move(to: phase) }
        }
    }
}
