import Observation
import SwiftUI
import UIKit

enum AppTab: Hashable {
    case hosts, keys, settings, search
}

enum OutputPlace: Hashable {
    case terminal, card
}

private struct OutputListener: Hashable {
    let session: String
    let place: OutputPlace
}

struct Notice: Identifiable {
    let id = UUID()
    let title: String
    let message: String
}

private struct Identified: Encodable, Sendable {
    let id: String
}

private struct ThemeName: Encodable {
    let name: String
}

private struct PasswordInput: Encodable, Sendable {
    var current = ""
    var next = ""
    var `repeat` = ""
}

private struct UnlockInput: Encodable, Sendable {
    let password: String
}

private struct KeyInput: Encodable, Sendable {
    let label: String
    var `private` = ""
    let passphrase: String
}

private struct AnswerInput: Encodable {
    let id: String
    let ok: Bool
    let text: String
}

private struct OpenInput: Encodable {
    let hostId: String
}

private struct SnippetInput: Encodable {
    let id: String
    let snippetId: String
}

@MainActor
@Observable
final class AppStore {
    static let automaticTheme = "automatic"

    private static let darkTheme = "midnight"
    private static let lightTheme = "paper"
    private static let themeKey = "terminalTheme"

    private(set) var status = VaultStatus.locked
    private(set) var problem = ""
    private(set) var canReset = false
    private(set) var hasPassword = false
    private(set) var version = ""
    private(set) var hosts: [Host] = []
    private(set) var keys: [SSHKey] = []
    private(set) var snippets: [Snippet] = []
    private(set) var folders: [String] = []
    private(set) var sessions: [Session] = []
    private(set) var themes: [TerminalTheme] = []
    private(set) var themeRevision = 0
    private(set) var shielded = false

    var tab = AppTab.hosts
    var terminals: [String] = []
    var prompts: [Prompt] = []
    var notice: Notice?

    var themeName = UserDefaults.standard.string(forKey: AppStore.themeKey) ?? AppStore.automaticTheme {
        didSet {
            UserDefaults.standard.set(themeName, forKey: Self.themeKey)
            applyTheme()
        }
    }

    var preferences = Preferences() {
        didSet {
            guard !loading, preferences != oldValue else { return }
            attempt("Couldn't save the settings") { try Core.call("settings.save", preferences) }
        }
    }

    @ObservationIgnored private var loading = false
    @ObservationIgnored private var dark = true
    @ObservationIgnored private var background = UIBackgroundTaskIdentifier.invalid
    @ObservationIgnored private var listeners: [OutputListener: () -> Void] = [:]

    init() {
        Core.start { [weak self] event in
            Task { @MainActor in self?.receive(event) }
        }
        themes = (try? Core.get("themes")) ?? []
        applyTheme()
        reload()
    }

    var theme: TerminalTheme? {
        themes.first { $0.name == resolvedTheme }
    }

    private var resolvedTheme: String {
        guard themeName == Self.automaticTheme else { return themeName }
        return dark ? Self.darkTheme : Self.lightTheme
    }

    func isConnected(_ host: Host) -> Bool {
        sessions.contains { $0.hostId == host.id && $0.state == .connected }
    }

    func session(_ id: String) -> Session? {
        sessions.first { $0.id == id }
    }

    func use(_ scheme: ColorScheme) {
        guard dark != (scheme == .dark) else { return }
        dark = scheme == .dark
        applyTheme()
    }

    func listen(to id: String, in place: OutputPlace, _ handler: (() -> Void)?) {
        listeners[OutputListener(session: id, place: place)] = handler
    }

    func move(to phase: ScenePhase) {
        shielded = phase != .active

        switch phase {
        case .background:
            keepAlive()
            try? Core.call("app.background")
        case .active:
            endKeepAlive()
            attempt("Couldn't lock Windgate") { try Core.call("app.foreground") }
            reload()
        default:
            break
        }
    }

    func reload() {
        guard let state: AppState = try? Core.get("state") else { return }

        loading = true
        defer { loading = false }

        status = state.status
        problem = state.problem ?? ""
        canReset = state.resettable
        hasPassword = state.hasPassword
        version = state.version
        preferences = state.settings
        hosts = state.hosts.sorted { $0.title.localizedStandardCompare($1.title) == .orderedAscending }
        keys = state.keys
        snippets = state.snippets
        folders = state.folders

        guard state.status == .open else { return }

        sessions = state.sessions
        terminals.removeAll { id in !state.sessions.contains { $0.id == id } }
    }

    func connect(_ host: Host) {
        attempt("Couldn't connect") {
            let session: Created = try Core.get("session.open", OpenInput(hostId: host.id))
            reload()
            open(session.id)
        }
    }

    func open(_ session: String) {
        tab = .hosts
        terminals = [session]
    }

    func change(to session: String) {
        var transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) { terminals = [session] }
    }

    func close(_ session: String) {
        terminals.removeAll { $0 == session }
        attempt("Couldn't close the session") { try Core.call("session.close", Identified(id: session)) }
    }

    func reconnect(_ session: String) {
        attempt("Couldn't reconnect") { try Core.call("session.reconnect", Identified(id: session)) }
    }

    func run(_ snippet: Snippet, in session: String) {
        attempt("Couldn't run the snippet") {
            try Core.call("session.snippet", SnippetInput(id: session, snippetId: snippet.id))
        }
    }

    func save(_ host: HostDraft) throws {
        try Core.call("host.save", host)
        reload()
    }

    func save(_ snippet: Snippet) throws {
        try Core.call("snippet.save", snippet)
        reload()
    }

    func delete(_ host: Host) {
        delete("host.delete", host.id)
    }

    func delete(_ key: SSHKey) {
        delete("key.delete", key.id)
    }

    func delete(_ snippet: Snippet) {
        delete("snippet.delete", snippet.id)
    }

    func generateKey(label: String, passphrase: String) async throws {
        try await offMain("key.generate", KeyInput(label: label, passphrase: passphrase))
        reload()
    }

    func importKey(label: String, text: String, passphrase: String) async throws {
        try await offMain("key.import", KeyInput(label: label, private: text, passphrase: passphrase))
        reload()
    }

    func unlock(_ password: String) async throws {
        try await offMain("vault.unlock", UnlockInput(password: password))
        reload()
    }

    func setPassword(current: String, next: String, repeated: String) async throws {
        try await offMain("vault.password", PasswordInput(current: current, next: next, repeat: repeated))
        reload()
    }

    func lock() {
        attempt("Couldn't lock Windgate") { try Core.call("vault.lock") }
        reload()
    }

    func retryVault() {
        try? Core.call("vault.retry")
        reload()
    }

    func resetVault() {
        attempt("Couldn't start a new vault") { try Core.call("vault.reset") }
        reload()
    }

    func answer(_ prompt: Prompt, ok: Bool, text: String = "") {
        prompts.removeAll { $0.id == prompt.id }
        try? Core.call("prompt.answer", AnswerInput(id: prompt.id, ok: ok, text: text))
    }

    func show(_ title: String, _ error: any Error) {
        notice = Notice(title: title, message: error.localizedDescription)
    }

    private func delete(_ method: String, _ id: String) {
        attempt("Couldn't delete it") { try Core.call(method, Identified(id: id)) }
        reload()
    }

    private func attempt(_ title: String, _ action: () throws -> Void) {
        do {
            try action()
        } catch {
            show(title, error)
        }
    }

    private func offMain(_ method: String, _ input: some Encodable & Sendable) async throws {
        try await Task.detached { try Core.call(method, input) }.value
    }

    private func applyTheme() {
        try? Core.call("theme.use", ThemeName(name: resolvedTheme))
        themeRevision += 1
    }

    private func receive(_ event: CoreEvent) {
        switch event.type {
        case .changed, .session:
            reload()
        case .output:
            guard let id = event.id else { return }
            listeners[OutputListener(session: id, place: .terminal)]?()
            listeners[OutputListener(session: id, place: .card)]?()
        case .prompt:
            guard let prompt = event.prompt else { return }
            prompts.append(prompt)
        case .notice:
            notice = Notice(title: event.title ?? "Windgate", message: event.message ?? "")
        }
    }

    private func keepAlive() {
        guard background == .invalid, sessions.contains(where: { $0.state == .connected }) else { return }

        background = UIApplication.shared.beginBackgroundTask(withName: "SSH sessions") { [weak self] in
            self?.endKeepAlive()
        }
    }

    private func endKeepAlive() {
        guard background != .invalid else { return }

        UIApplication.shared.endBackgroundTask(background)
        background = .invalid
    }
}
