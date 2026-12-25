import SwiftUI

struct HostEditor: View {
    private static let defaultPort = 22

    @Environment(AppStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State private var draft: HostDraft
    @State private var port: String
    @State private var password = ""
    @State private var clearsPassword = false
    @State private var problem: String?
    private let hasPassword: Bool

    init(draft: HostDraft) {
        _draft = State(initialValue: draft)
        _port = State(initialValue: draft.port == Self.defaultPort ? "" : String(draft.port))
        hasPassword = draft.savedPassword
    }

    var body: some View {
        NavigationStack {
            List {
                connection
                signIn
                options
            }
            .listStyle(.plain)
            .navigationTitle(draft.id.isEmpty ? "New Host" : "Edit Host")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(role: .close) { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(role: .confirm, action: save)
                        .mainAction()
                        .disabled(draft.address.isEmpty)
                }
            }
            .alert("Couldn't Save the Host", isPresented: failing) {
                Button("OK") {}
            } message: {
                Text(problem ?? "")
            }
        }
    }

    @ViewBuilder
    private var connection: some View {
        TextField("server.example.com", text: $draft.address)
            .font(.title2.bold())
            .keyboardType(.URL)
            .textContentType(.URL)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .padding(.vertical, 8)
            .accessibilityLabel("Address")
        LabeledContent("Username") {
            TextField("root", text: $draft.username)
                .textContentType(.username)
                .modifier(PlainEntry())
        }
        LabeledContent("Port") {
            TextField(String(Self.defaultPort), text: $port)
                .keyboardType(.numberPad)
                .modifier(PlainEntry())
        }
        LabeledContent("Name") {
            TextField("Optional", text: $draft.label)
                .modifier(PlainEntry())
        }
    }

    @ViewBuilder
    private var signIn: some View {
        ListTitle("Sign In")
        Picker("Method", selection: $draft.auth) {
            Text("Password").tag(SignIn.password)
            Text("SSH Key").tag(SignIn.key)

            if draft.auth == .agent {
                Text("SSH Agent").tag(SignIn.agent)
            }
        }
        .pickerStyle(.segmented)
        .listRowSeparator(.hidden)

        if draft.auth == .password {
            SecureField(hasPassword && !clearsPassword ? "Saved — type to replace it" : "Ask each time", text: $password)
                .textContentType(.password)

            if hasPassword {
                Toggle("Forget the Saved Password", isOn: $clearsPassword)
                    .tint(.green)
            }
        }

        if draft.auth == .key {
            Picker("Key", selection: $draft.keyId) {
                Text("Choose").tag("")
                ForEach(store.keys) { key in
                    Text(key.label).tag(key.id)
                }
            }
        }
    }

    @ViewBuilder
    private var options: some View {
        ListTitle("More")
        LabeledContent("Folder") {
            TextField("None", text: $draft.folder)
                .modifier(PlainEntry())
        }
        LabeledContent("On Connect") {
            TextField("cd /srv/app", text: $draft.startupCommand)
                .font(.body.monospaced())
                .modifier(PlainEntry())
        }
        Picker("Jump Host", selection: $draft.jumpId) {
            Text("None").tag("")
            ForEach(store.hosts.filter { $0.id != draft.id }) { host in
                Text(host.title).tag(host.id)
            }
        }
    }

    private var failing: Binding<Bool> {
        Binding(get: { problem != nil }, set: { shown in
            if !shown { problem = nil }
        })
    }

    private func save() {
        var host = draft
        host.port = port.isEmpty ? Self.defaultPort : Int(port) ?? -1

        if !password.isEmpty {
            host.password = password
        }

        if password.isEmpty, clearsPassword {
            host.password = ""
        }

        do {
            try store.save(host)
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }
}

struct PlainEntry: ViewModifier {
    func body(content: Content) -> some View {
        content
            .multilineTextAlignment(.trailing)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
    }
}
