import SwiftUI

struct PasswordEditor: View {
    @Environment(AppStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @AppStorage(BiometricStore.enabledKey) private var usesBiometrics = false
    @State private var current = ""
    @State private var next = ""
    @State private var repeated = ""
    @State private var problem: String?
    @State private var working = false
    @State private var removing = false

    var body: some View {
        NavigationStack {
            Form {
                if store.hasPassword {
                    SecureField("Current Password", text: $current)
                        .textContentType(.password)
                }

                Section {
                    SecureField("New Password", text: $next)
                        .textContentType(.newPassword)
                    SecureField("Repeat It", text: $repeated)
                        .textContentType(.newPassword)
                } footer: {
                    Text(problem ?? "Use at least 10 characters. Windgate can't recover it if you forget it.")
                        .foregroundStyle(problem == nil ? AnyShapeStyle(.secondary) : AnyShapeStyle(.red))
                }

                if store.hasPassword {
                    Button("Remove the Password", role: .destructive) { removing = true }
                        .disabled(working)
                }
            }
            .navigationTitle("Master Password")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(role: .close) { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(role: .confirm) { change(to: next, repeated) }
                        .mainAction()
                        .disabled(working || next.isEmpty)
                }
            }
            .confirmationDialog("Remove the master password?", isPresented: $removing, titleVisibility: .visible) {
                Button("Remove Password", role: .destructive) { change(to: "", "") }
            } message: {
                Text("Windgate will open without asking for it.")
            }
        }
    }

    private func change(to password: String, _ repeated: String) {
        working = true

        Task {
            defer { working = false }

            do {
                try await store.setPassword(current: current, next: password, repeated: repeated)
                keepBiometrics(password)
                dismiss()
            } catch {
                problem = error.localizedDescription
            }
        }
    }

    private func keepBiometrics(_ password: String) {
        guard usesBiometrics else { return }
        usesBiometrics = !password.isEmpty && BiometricStore.save(password)

        if !usesBiometrics {
            BiometricStore.forget()
        }
    }
}

struct BiometricSetup: View {
    @Environment(AppStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @AppStorage(BiometricStore.enabledKey) private var usesBiometrics = false
    @State private var password = ""
    @State private var problem: String?
    @State private var working = false

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    SecureField("Master Password", text: $password)
                        .textContentType(.password)
                } footer: {
                    Text(problem ?? "Windgate keeps it in this iPhone's keychain, where only \(BiometricStore.name) can open it.")
                        .foregroundStyle(problem == nil ? AnyShapeStyle(.secondary) : AnyShapeStyle(.red))
                }
            }
            .navigationTitle(BiometricStore.name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(role: .close) { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(role: .confirm, action: enable)
                        .mainAction()
                        .disabled(working || password.isEmpty)
                }
            }
        }
    }

    private func enable() {
        working = true

        Task {
            defer { working = false }

            do {
                try await store.setPassword(current: password, next: password, repeated: password)
            } catch {
                problem = error.localizedDescription
                return
            }

            guard BiometricStore.save(password) else {
                problem = "The iPhone couldn't save it. Check that it has a passcode."
                return
            }

            usesBiometrics = true
            dismiss()
        }
    }
}
