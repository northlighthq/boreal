import Foundation
import LocalAuthentication
import Security

enum BiometricStore {
    static let enabledKey = "unlocksWithBiometrics"

    private static let service = "Windgate master password"
    private static let account = "vault"

    static var isAvailable: Bool {
        LAContext().canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil)
    }

    static var name: String {
        let context = LAContext()
        _ = context.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil)
        return context.biometryType == .touchID ? "Touch ID" : "Face ID"
    }

    static func save(_ password: String) -> Bool {
        forget()

        guard let access = SecAccessControlCreateWithFlags(nil, kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly, .biometryCurrentSet, nil) else { return false }

        var item = query
        item[kSecAttrAccessControl] = access
        item[kSecValueData] = Data(password.utf8)
        return SecItemAdd(item as CFDictionary, nil) == errSecSuccess
    }

    static func read() async -> String? {
        await Task.detached {
            let context = LAContext()
            context.localizedReason = "Unlock your hosts and keys"

            var request = query
            request[kSecReturnData] = true
            request[kSecUseAuthenticationContext] = context

            var found: CFTypeRef?

            guard SecItemCopyMatching(request as CFDictionary, &found) == errSecSuccess, let data = found as? Data else { return nil }

            return String(decoding: data, as: UTF8.self)
        }.value
    }

    static func forget() {
        SecItemDelete(query as CFDictionary)
    }

    private static var query: [CFString: Any] {
        [kSecClass: kSecClassGenericPassword, kSecAttrService: service, kSecAttrAccount: account]
    }
}
