import Foundation

enum VaultStatus: String, Decodable, Sendable {
    case open, locked, needsPassword, unreadable
}

enum SignIn: String, Codable, Sendable, CaseIterable {
    case password, key, agent
}

enum SessionPhase: String, Decodable, Sendable {
    case connecting, connected, closed, failed
}

enum CursorShape: String, Codable, Sendable, CaseIterable {
    case block, bar, underline
}

struct Host: Decodable, Identifiable, Hashable, Sendable {
    let id: String
    let label: String
    let title: String
    let detail: String
    let address: String
    let port: Int
    let username: String
    let auth: String
    let hasPassword: Bool
    let keyId: String
    let jumpId: String
    let folder: String
    let tags: [String]
    let startupCommand: String
    let os: String
    let lastUsed: Date?

    var initials: String {
        let words = title.split { !$0.isLetter && !$0.isNumber }
        guard let first = words.first?.first else { return "?" }
        guard words.count > 1, let last = words.last else { return String(title.filter { $0.isLetter || $0.isNumber }.prefix(2)).uppercased() }

        let second = last.allSatisfy(\.isNumber) ? last.last : last.first
        return (String(first) + String(second ?? first)).uppercased()
    }

    func matches(_ query: String) -> Bool {
        ([title, address, username, folder] + tags).contains { $0.localizedCaseInsensitiveContains(query) }
    }
}

struct SSHKey: Decodable, Identifiable, Hashable, Sendable {
    let id: String
    let label: String
    let type: String
    let `public`: String
    let fingerprint: String
    let hasPassphrase: Bool

    var kind: String {
        type.replacingOccurrences(of: "ssh-", with: "").uppercased()
    }
}

struct Snippet: Codable, Identifiable, Hashable, Sendable {
    var id: String
    var label: String
    var command: String

    var title: String {
        label.isEmpty ? String(command.prefix { $0 != "\n" }) : label
    }
}

struct Session: Decodable, Identifiable, Hashable, Sendable {
    let id: String
    let hostId: String
    let title: String
    let detail: String
    let state: SessionPhase
    let problem: String?
    let hint: String?
    let step: String?
    let opened: Date
}

struct Preferences: Codable, Equatable, Sendable {
    var fontSize: Double = 13
    var cursorStyle: String = CursorShape.block.rawValue
    var cursorBlink = true
    var hideAddresses = false
    var lockAfterMinutes = 15
}

struct TerminalTheme: Decodable, Identifiable, Hashable, Sendable {
    let name: String
    let label: String
    let dark: Bool
    let background: UInt32
    let foreground: UInt32
    let accent: UInt32
    let ansi: [UInt32]

    var id: String { name }
}

struct AppState: Decodable, Sendable {
    let status: VaultStatus
    let problem: String?
    let resettable: Bool
    let hasPassword: Bool
    let version: String
    let hosts: [Host]
    let keys: [SSHKey]
    let snippets: [Snippet]
    let folders: [String]
    let sessions: [Session]
    let settings: Preferences
}

struct Prompt: Decodable, Identifiable, Hashable, Sendable {
    enum Kind: String, Decodable, Sendable {
        case hostKey, changedHostKey, password, passphrase
    }

    let id: String
    let kind: Kind
    let subject: String
    let keyType: String?
    let fingerprint: String?
    let oldFingerprint: String?
}

struct CoreEvent: Decodable, Sendable {
    enum Kind: String, Decodable, Sendable {
        case changed, session, output, prompt, notice
    }

    let type: Kind
    let id: String?
    let title: String?
    let message: String?
    let prompt: Prompt?
}

struct Created: Decodable, Sendable {
    let id: String
}

struct PasteQuestion: Decodable, Sendable {
    let lines: Int
    let preview: String
}

struct CopiedText: Decodable, Sendable {
    let text: String
}

struct HostDraft: Encodable, Identifiable, Sendable {
    var id = ""
    var label = ""
    var address = ""
    var port = 22
    var username = ""
    var auth = SignIn.password
    var password: String?
    var keyId = ""
    var jumpId = ""
    var folder = ""
    var startupCommand = ""
    private(set) var savedPassword = false

    private enum CodingKeys: String, CodingKey {
        case id, label, address, port, username, auth, password, keyId, jumpId, folder, startupCommand
    }

    init() {}

    init(_ host: Host) {
        id = host.id
        label = host.label
        address = host.address
        port = host.port
        username = host.username
        auth = SignIn(rawValue: host.auth) ?? .password
        keyId = host.keyId
        jumpId = host.jumpId
        folder = host.folder
        startupCommand = host.startupCommand
        savedPassword = host.hasPassword
    }
}
