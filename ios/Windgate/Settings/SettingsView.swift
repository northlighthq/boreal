import SwiftUI

struct SettingsView: View {
    static let fontSizes = 8.0...28.0

    private static let source = URL(string: "https://github.com/windgatesh/windgate")!
    private static let lockTimes = [0, 1, 5, 15, 30, 60]

    @Environment(AppStore.self) private var store
    @AppStorage(BiometricStore.enabledKey) private var usesBiometrics = false
    @State private var settingPassword = false
    @State private var enablingBiometrics = false

    var body: some View {
        @Bindable var store = store

        NavigationStack {
            Form {
                Section("Terminal") {
                    NavigationLink {
                        ThemePicker()
                    } label: {
                        LabeledContent("Theme", value: store.themeName == AppStore.automaticTheme ? "Automatic" : store.theme?.label ?? "")
                    }
                    Stepper(value: $store.preferences.fontSize, in: Self.fontSizes) {
                        LabeledContent("Text Size", value: store.preferences.fontSize, format: .number)
                    }
                    Picker("Cursor", selection: $store.preferences.cursorStyle) {
                        Text("Block").tag(CursorShape.block.rawValue)
                        Text("Bar").tag(CursorShape.bar.rawValue)
                        Text("Underline").tag(CursorShape.underline.rawValue)
                    }
                    Toggle("Blinking Cursor", isOn: $store.preferences.cursorBlink)
                        .tint(.green)
                    NavigationLink {
                        SnippetsView()
                    } label: {
                        LabeledContent("Snippets", value: store.snippets.count, format: .number)
                    }
                }

                privacy

                Section {
                    LabeledContent("Version", value: store.version)
                    Link("Source Code", destination: Self.source)
                }
            }
            .navigationTitle("Settings")
            .sheet(isPresented: $settingPassword) {
                PasswordEditor()
            }
            .sheet(isPresented: $enablingBiometrics) {
                BiometricSetup()
            }
        }
    }

    private var privacy: some View {
        @Bindable var store = store

        return Section {
            Button(store.hasPassword ? "Change Master Password" : "Set a Master Password") { settingPassword = true }

            if store.hasPassword {
                if BiometricStore.isAvailable {
                    Toggle("Unlock with \(BiometricStore.name)", isOn: biometrics)
                        .tint(.green)
                }

                Picker("Lock When Away", selection: $store.preferences.lockAfterMinutes) {
                    ForEach(lockTimes, id: \.self) { minutes in
                        Text(minutes == 0 ? "Never" : Duration.seconds(minutes * 60).formatted(.units(allowed: [.hours, .minutes], width: .wide)))
                            .tag(minutes)
                    }
                }

                Button("Lock Now") { store.lock() }
            }

            Toggle("Hide IP Addresses", isOn: $store.preferences.hideAddresses)
                .tint(.green)
        } header: {
            Text("Privacy")
        } footer: {
            Text(store.hasPassword ? "Your hosts and keys are encrypted with your master password." : "Your hosts and keys are encrypted with a key kept in the iPhone's keychain.")
        }
    }

    private var lockTimes: [Int] {
        Set(Self.lockTimes + [store.preferences.lockAfterMinutes]).sorted()
    }

    private var biometrics: Binding<Bool> {
        Binding(get: { usesBiometrics }, set: { enabled in
            if enabled {
                enablingBiometrics = true
                return
            }

            BiometricStore.forget()
            usesBiometrics = false
        })
    }
}

struct ThemePicker: View {
    @Environment(AppStore.self) private var store

    var body: some View {
        ScrollView {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 104), spacing: 16)], spacing: 20) {
                option(AppStore.automaticTheme, "Automatic", store.theme)

                ForEach(store.themes) { theme in
                    option(theme.name, theme.label, theme)
                }
            }
            .padding()
        }
        .navigationTitle("Theme")
        .navigationBarTitleDisplayMode(.inline)
    }

    private func option(_ name: String, _ label: String, _ theme: TerminalTheme?) -> some View {
        let selected = store.themeName == name

        return Button { store.themeName = name } label: {
            VStack(spacing: 8) {
                ThemePreview(theme: theme)
                    .overlay {
                        RoundedRectangle(cornerRadius: 18)
                            .strokeBorder(selected ? AnyShapeStyle(.tint) : AnyShapeStyle(.separator), lineWidth: selected ? 3 : 1)
                    }
                Text(label)
                    .font(.footnote.weight(selected ? .semibold : .regular))
                    .foregroundStyle(selected ? .primary : .secondary)
                    .lineLimit(1)
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

private struct ThemePreview: View {
    let theme: TerminalTheme?

    private static let lines: [(color: Int, width: CGFloat)] = [(2, 0.5), (7, 0.8), (4, 0.6), (5, 0.4)]

    var body: some View {
        GeometryReader { proxy in
            VStack(alignment: .leading, spacing: 7) {
                ForEach(Self.lines, id: \.color) { line in
                    Capsule()
                        .fill(color(line.color))
                        .frame(width: (proxy.size.width - 28) * line.width, height: 5)
                }
            }
            .padding(14)
        }
        .frame(height: 76)
        .background(theme.map { Color(packed: $0.background) } ?? .black, in: .rect(cornerRadius: 18))
    }

    private func color(_ index: Int) -> Color {
        guard let theme, theme.ansi.indices.contains(index) else { return .gray }
        return Color(packed: theme.ansi[index])
    }
}

struct SnippetsView: View {
    @Environment(AppStore.self) private var store
    @State private var editing: Snippet?

    var body: some View {
        List {
            ForEach(store.snippets) { snippet in
                Button { editing = snippet } label: {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(snippet.title)
                            .foregroundStyle(Color.primary)
                        Text(snippet.command)
                            .font(.footnote.monospaced())
                            .foregroundStyle(Color.secondary)
                            .lineLimit(1)
                    }
                }
            }
            .onDelete { offsets in
                offsets.map { store.snippets[$0] }.forEach(store.delete)
            }
        }
        .overlay {
            if store.snippets.isEmpty {
                ContentUnavailableView("No Snippets", systemImage: "curlybraces", description: Text("Save the commands you use most and run them from a session's menu."))
            }
        }
        .navigationTitle("Snippets")
        .toolbar {
            ToolbarItem(placement: .topBarPinnedTrailing) {
                Button("Add Snippet", systemImage: "plus") { editing = Snippet(id: "", label: "", command: "") }
            }
        }
        .sheet(item: $editing) { snippet in
            SnippetEditor(snippet: snippet)
        }
    }
}

private struct SnippetEditor: View {
    @Environment(AppStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State var snippet: Snippet
    @State private var problem: String?

    var body: some View {
        NavigationStack {
            Form {
                TextField("Name (optional)", text: $snippet.label)
                Section {
                    TextField("sudo systemctl status nginx", text: $snippet.command, axis: .vertical)
                        .font(.body.monospaced())
                        .lineLimit(4...12)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                } header: {
                    Text("Command")
                } footer: {
                    Text(problem ?? "Each line runs when you choose the snippet.")
                }
            }
            .navigationTitle(snippet.id.isEmpty ? "New Snippet" : "Edit Snippet")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(role: .close) { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(role: .confirm, action: save)
                        .mainAction()
                }
            }
        }
    }

    private func save() {
        do {
            try store.save(snippet)
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }
}
