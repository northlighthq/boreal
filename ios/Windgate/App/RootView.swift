import SwiftUI

struct RootView: View {
    @Environment(AppStore.self) private var store
    @Environment(\.colorScheme) private var scheme
    @State private var shield = ShieldWindow()
    @State private var secret = ""

    var body: some View {
        @Bindable var store = store

        TabView(selection: $store.tab) {
            Tab("Hosts", systemImage: "server.rack", value: AppTab.hosts) {
                HostsView()
            }

            Tab("Sessions", systemImage: "apple.terminal", value: AppTab.sessions) {
                SessionsView()
            }
            .badge(store.sessions.count)

            Tab("Keys", systemImage: "key", value: AppTab.keys) {
                KeysView()
            }

            Tab("Settings", systemImage: "gearshape", value: AppTab.settings) {
                SettingsView()
            }

            Tab("Search", systemImage: "magnifyingglass", value: AppTab.search) {
                HostSearchView()
            }
        }
        .tint(Color.primary)
        .tabBarMinimizeBehavior(.onScrollDown)
        .tabViewBottomAccessory(isEnabled: store.latestSession != nil && !store.showsTerminal) {
            if let session = store.latestSession {
                SessionAccessory(session: session, others: store.sessions.count - 1)
            }
        }
        .onChange(of: scheme, initial: true) { _, scheme in store.use(scheme) }
        .onChange(of: [covered, store.status != .open], initial: true) { shield.show(covered, store: store) }
        .alert(promptTitle, isPresented: asking, presenting: store.prompts.first, actions: promptActions, message: promptMessage)
        .alert(store.notice?.title ?? "", isPresented: noticing, presenting: store.notice) { _ in
            Button("OK") {}
        } message: { notice in
            Text(notice.message)
        }
    }

    private var covered: Bool {
        store.shielded || store.status != .open
    }

    private var asking: Binding<Bool> {
        Binding(get: { !store.prompts.isEmpty && !covered }, set: { _ in })
    }

    private var noticing: Binding<Bool> {
        Binding(get: { store.notice != nil && store.prompts.isEmpty && !covered }, set: { shown in
            if !shown { store.notice = nil }
        })
    }

    private var promptTitle: String {
        guard let prompt = store.prompts.first else { return "" }

        switch prompt.kind {
        case .hostKey: return "Trust \(prompt.subject)?"
        case .changedHostKey: return "The server key changed"
        case .password: return "Password"
        case .passphrase: return "Key passphrase"
        }
    }

    @ViewBuilder
    private func promptActions(_ prompt: Prompt) -> some View {
        switch prompt.kind {
        case .hostKey:
            Button("Trust and Connect") { reply(prompt, true) }
            Button("Cancel", role: .cancel) { reply(prompt, false) }
        case .changedHostKey:
            Button("Trust the New Key", role: .destructive) { reply(prompt, true) }
            Button("Cancel", role: .cancel) { reply(prompt, false) }
        case .password, .passphrase:
            SecureField(promptTitle, text: $secret)
            Button("Continue") { reply(prompt, true) }
            Button("Cancel", role: .cancel) { reply(prompt, false) }
        }
    }

    private func promptMessage(_ prompt: Prompt) -> Text {
        switch prompt.kind {
        case .hostKey:
            return Text("This is the first time you connect to this server. Check that its fingerprint matches before you continue.\n\n\(prompt.keyType ?? "")\n\(prompt.fingerprint ?? "")")
        case .changedHostKey:
            return Text("The key of \(prompt.subject) isn't the one Windgate saved. Someone could be intercepting the connection. Only continue if you know the server was reinstalled.\n\nBefore: \(prompt.oldFingerprint ?? "")\nNow: \(prompt.fingerprint ?? "")")
        case .password:
            return Text(prompt.subject)
        case .passphrase:
            return Text("Enter the passphrase for \(prompt.subject).")
        }
    }

    private func reply(_ prompt: Prompt, _ ok: Bool) {
        store.answer(prompt, ok: ok, text: secret)
        secret = ""
    }
}
