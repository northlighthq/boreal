import SwiftUI

struct TerminalScreen: View {
    let id: String

    @Environment(AppStore.self) private var store
    @State private var controller: TerminalController

    init(id: String) {
        self.id = id
        _controller = State(initialValue: TerminalController(id: id))
    }

    var body: some View {
        TerminalSurface(controller: controller, preferences: store.preferences, dark: store.theme?.dark ?? true, revision: store.themeRevision)
            .background(background)
            .overlay { status }
            .safeAreaBar(edge: .bottom, spacing: 0) {
                if session?.state == .connected {
                    KeyBar(controller: controller)
                }
            }
            .navigationTitle(session?.title ?? "Terminal")
            .navigationBarTitleDisplayMode(.inline)
            .toolbarVisibility(.hidden, for: .tabBar)
            .toolbar {
                ToolbarItem(placement: .principal) { heading }
                ToolbarOverflowMenu { menu }
            }
            .alert("Paste \(controller.pendingPaste?.question.lines ?? 0) Lines?", isPresented: asking, presenting: controller.pendingPaste) { paste in
                Button("Paste") { controller.confirm(paste) }
                Button("Cancel", role: .cancel) {}
            } message: { paste in
                Text("Each line runs as soon as it arrives.\n\n\(paste.question.preview)")
            }
            .onAppear { store.listen(to: id, in: .terminal) { controller.view?.refresh() } }
            .onDisappear { store.listen(to: id, in: .terminal, nil) }
            .onChange(of: session?.state, initial: true) { _, state in
                guard state == .connected else { return }
                controller.showKeyboard()
            }
    }

    private var session: Session? { store.session(id) }

    private var background: Color {
        store.theme.map { Color(packed: $0.background) } ?? .black
    }

    private var asking: Binding<Bool> {
        Binding(get: { controller.pendingPaste != nil }, set: { shown in
            if !shown { controller.pendingPaste = nil }
        })
    }

    @ViewBuilder
    private var heading: some View {
        if store.sessions.count > 1 {
            SessionSwitcher(current: id)
        } else {
            VStack(spacing: 0) {
                Text(session?.title ?? "Terminal")
                    .font(.headline)
                Text(session?.state.label ?? "")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            }
            .lineLimit(1)
        }
    }

    @ViewBuilder
    private var status: some View {
        switch session?.state {
        case .connecting:
            VStack(spacing: 12) {
                ProgressView()
                Text(session?.step ?? "Connecting…")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .padding(24)
            .glassEffect(.regular, in: .rect(cornerRadius: 28))
        case .failed:
            problem(session?.problem ?? "Connection Failed", session?.hint ?? "")
        case .closed:
            VStack {
                Spacer()
                Button("Reconnect", systemImage: "arrow.clockwise") { store.reconnect(id) }
                    .mainAction()
                    .controlSize(.large)
                    .padding()
            }
        default:
            EmptyView()
        }
    }

    private func problem(_ title: String, _ hint: String) -> some View {
        VStack(spacing: 16) {
            Image(systemName: "exclamationmark.triangle")
                .font(.largeTitle)
                .foregroundStyle(.red)
            Text(title)
                .font(.headline)
            Text(hint)
                .font(.subheadline)
                .foregroundStyle(.secondary)
            Button("Try Again") { store.reconnect(id) }
                .mainAction()
        }
        .multilineTextAlignment(.center)
        .padding(28)
        .glassEffect(.regular, in: .rect(cornerRadius: 32))
        .padding(24)
    }

    @ViewBuilder
    private var menu: some View {
        Button("Paste", systemImage: "doc.on.clipboard") { controller.paste() }
        Button("Copy Screen", systemImage: "doc.on.doc") { controller.copyScreen() }

        if !store.snippets.isEmpty {
            Menu("Run a Snippet", systemImage: "curlybraces") {
                ForEach(store.snippets) { snippet in
                    Button(snippet.title) { store.run(snippet, in: id) }
                }
            }
        }

        Section {
            Button("Larger Text", systemImage: "textformat.size.larger") { zoom(1) }
            Button("Smaller Text", systemImage: "textformat.size.smaller") { zoom(-1) }
        }

        Section {
            Button("Reconnect", systemImage: "arrow.clockwise") { store.reconnect(id) }
                .disabled(session?.state == .connected || session?.state == .connecting)
            Button("Disconnect", systemImage: "xmark", role: .destructive) { store.close(id) }
        }
    }

    private func zoom(_ step: Double) {
        store.preferences.fontSize = min(max(store.preferences.fontSize + step, SettingsView.fontSizes.lowerBound), SettingsView.fontSizes.upperBound)
    }
}

struct TerminalSurface: UIViewRepresentable {
    let controller: TerminalController
    let preferences: Preferences
    let dark: Bool
    let revision: Int

    func makeUIView(context: Context) -> TerminalView {
        TerminalView(controller: controller)
    }

    func updateUIView(_ view: TerminalView, context: Context) {
        view.configure(
            fontSize: preferences.fontSize,
            cursor: CursorShape(rawValue: preferences.cursorStyle) ?? .block,
            blinks: preferences.cursorBlink,
            dark: dark
        )
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: TerminalView, context: Context) -> CGSize? {
        proposal.replacingUnspecifiedDimensions()
    }
}
