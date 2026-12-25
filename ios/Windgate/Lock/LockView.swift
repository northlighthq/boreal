import SwiftUI

struct LockView: View {
    @Environment(AppStore.self) private var store

    var body: some View {
        ZStack {
            Color(uiColor: .systemBackground)
                .ignoresSafeArea()

            VStack(spacing: 28) {
                Mark()
                    .fill(.primary)
                    .aspectRatio(Mark.aspectRatio, contentMode: .fit)
                    .frame(width: 128)
                    .accessibilityHidden(true)

                content
            }
            .padding(32)
            .frame(maxWidth: 440)
        }
        .tint(Color.primary)
    }

    @ViewBuilder
    private var content: some View {
        switch store.status {
        case .locked: UnlockForm()
        case .needsPassword: SetupForm()
        case .unreadable: UnreadableVault()
        case .open: EmptyView()
        }
    }
}

private struct UnlockForm: View {
    @Environment(AppStore.self) private var store
    @AppStorage(BiometricStore.enabledKey) private var usesBiometrics = false
    @State private var password = ""
    @State private var problem: String?
    @State private var working = false
    @FocusState private var focused: Bool

    var body: some View {
        VStack(spacing: 20) {
            LockTitle(title: "Windgate Is Locked", message: problem ?? "Enter your master password to open your hosts and keys.", failed: problem != nil)

            GlassField(title: "Master Password", text: $password, content: .password)
                .focused($focused)
                .onSubmit { unlock(password) }

            Button { unlock(password) } label: {
                Text("Unlock")
                    .frame(maxWidth: .infinity)
            }
            .mainAction()
            .controlSize(.large)
            .disabled(working || password.isEmpty)

            if usesBiometrics {
                Button("Use \(BiometricStore.name)", systemImage: BiometricStore.name == "Touch ID" ? "touchid" : "faceid") {
                    Task { await readBiometrics() }
                }
                .buttonStyle(.glass)
            }
        }
        .task {
            guard usesBiometrics else {
                focused = true
                return
            }

            await readBiometrics()
        }
    }

    private func readBiometrics() async {
        guard !working, let saved = await BiometricStore.read() else {
            focused = true
            return
        }

        unlock(saved)
    }

    private func unlock(_ password: String) {
        guard !working, !password.isEmpty else { return }
        working = true

        Task {
            defer { working = false }

            do {
                try await store.unlock(password)
            } catch {
                problem = error.localizedDescription
                self.password = ""
                focused = true
            }
        }
    }
}

private struct SetupForm: View {
    @Environment(AppStore.self) private var store
    @State private var password = ""
    @State private var repeated = ""
    @State private var problem: String?

    var body: some View {
        VStack(spacing: 20) {
            LockTitle(title: "Create a Master Password", message: problem ?? "This iPhone has no keychain Windgate can use, so your hosts and keys need a password.", failed: problem != nil)
            GlassField(title: "At Least 10 Characters", text: $password, content: .newPassword)
            GlassField(title: "Repeat It", text: $repeated, content: .newPassword)

            Button {
                Task {
                    do {
                        try await store.setPassword(current: "", next: password, repeated: repeated)
                    } catch {
                        problem = error.localizedDescription
                    }
                }
            } label: {
                Text("Continue")
                    .frame(maxWidth: .infinity)
            }
            .mainAction()
            .controlSize(.large)
        }
    }
}

private struct UnreadableVault: View {
    @Environment(AppStore.self) private var store
    @State private var resetting = false

    var body: some View {
        VStack(spacing: 20) {
            LockTitle(title: "Your Vault Can't Be Opened", message: store.problem, failed: true)

            Button { store.retryVault() } label: {
                Text("Try Again")
                    .frame(maxWidth: .infinity)
            }
            .mainAction()
            .controlSize(.large)

            if store.canReset {
                Button("Start a New Vault") { resetting = true }
                    .buttonStyle(.glass)
            }
        }
        .confirmationDialog("Start a new vault?", isPresented: $resetting, titleVisibility: .visible) {
            Button("Start a New Vault", role: .destructive) { store.resetVault() }
        } message: {
            Text("The old one is set aside, not deleted, but this iPhone can't open it.")
        }
    }
}

private struct LockTitle: View {
    let title: LocalizedStringKey
    let message: String
    let failed: Bool

    var body: some View {
        VStack(spacing: 8) {
            Text(title)
                .font(.title2.bold())
            Text(message)
                .font(.subheadline)
                .fixedSize(horizontal: false, vertical: true)
                .foregroundStyle(failed ? AnyShapeStyle(.red) : AnyShapeStyle(.secondary))
        }
        .multilineTextAlignment(.center)
    }
}

private struct GlassField: View {
    let title: LocalizedStringKey
    @Binding var text: String
    let content: UITextContentType

    var body: some View {
        SecureField(title, text: $text)
            .textContentType(content)
            .submitLabel(.go)
            .padding(.horizontal, 20)
            .frame(height: 52)
            .glassEffect(.regular.interactive(), in: .capsule)
    }
}
