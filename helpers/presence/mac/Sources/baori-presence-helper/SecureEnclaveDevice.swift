import CryptoKit
import Foundation
import LocalAuthentication
import PresenceProtocol

/// The key of this Mac in its Secure Enclave. The private half never leaves the chip: the file beside it holds only what
/// this chip alone can open. Every signature needs Touch ID or the password of the Mac.
struct SecureEnclaveDevice: KeyDevice {
    let store = "secure-enclave"
    let file: KeyFile

    private typealias Key = SecureEnclave.P256.Signing.PrivateKey

    func held() throws -> HeldKey? {
        guard let kept = file.read() else { return nil }
        guard SecureEnclave.isAvailable, let key = try? Key(dataRepresentation: kept) else {
            throw Refusal.deviceFailed
        }
        return HeldKey(publicKey: key.publicKey.derRepresentation)
    }

    func make() throws -> HeldKey {
        guard SecureEnclave.isAvailable else {
            throw Refusal("device-failed", "This Mac has no Secure Enclave.")
        }
        let key = try Key(accessControl: try Self.presence())
        try file.write(key.dataRepresentation)
        return HeldKey(publicKey: key.publicKey.derRepresentation)
    }

    private static func presence() throws -> SecAccessControl {
        guard
            let control = SecAccessControlCreateWithFlags(
                nil, kSecAttrAccessibleWhenUnlockedThisDeviceOnly, [.privateKeyUsage, .userPresence], nil)
        else { throw Refusal.deviceFailed }
        return control
    }

    func sign(_ bytes: Data, reason: String, within seconds: Double) throws -> Data {
        guard let kept = file.read() else { throw Refusal.noKey }
        let context = LAContext()
        context.touchIDAuthenticationAllowableReuseDuration = 0
        try confirm(context, reason: reason, within: seconds)
        let key = try Key(dataRepresentation: kept, authenticationContext: context)
        return try key.signature(for: bytes).derRepresentation
    }

    private func confirm(_ context: LAContext, reason: String, within seconds: Double) throws {
        let answered = DispatchSemaphore(value: 0)
        var failure: Error?
        context.evaluateAccessControl(
            try Self.presence(), operation: .useKeySign, localizedReason: reason
        ) { confirmed, error in
            if !confirmed { failure = error ?? Refusal.cancelled }
            answered.signal()
        }
        guard answered.wait(timeout: .now() + seconds) == .success else {
            context.invalidate()
            throw Refusal.timedOut
        }
        guard let failure else { return }
        if let refusal = failure as? Refusal { throw refusal }
        let stopped: [LAError.Code] = [.userCancel, .appCancel, .systemCancel, .userFallback]
        guard let code = (failure as? LAError)?.code, stopped.contains(code) else { throw Refusal.deviceFailed }
        throw Refusal.cancelled
    }
}
