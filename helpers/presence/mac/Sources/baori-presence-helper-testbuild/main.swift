import CryptoKit
import Foundation
import PresenceProtocol

/// A key in a plain file, for tests of the protocol only. It names its store software, which Baori never takes for a
/// person's presence, and the release build does not contain it.
struct SoftwareDevice: KeyDevice {
    let store = "software"
    let marker = "baori-software-key-test-build"
    let file: KeyFile
    let asked: [String: String]

    private func key() throws -> P256.Signing.PrivateKey? {
        try file.read().map { try P256.Signing.PrivateKey(rawRepresentation: $0) }
    }

    func held() throws -> HeldKey? {
        try key().map { HeldKey(publicKey: $0.publicKey.derRepresentation) }
    }

    func make() throws -> HeldKey {
        let key = P256.Signing.PrivateKey()
        try file.write(key.rawRepresentation)
        return HeldKey(publicKey: key.publicKey.derRepresentation)
    }

    func sign(_ bytes: Data, reason: String, within seconds: Double) throws -> Data {
        if let shown = asked["BAORI_TEST_SHOWN"] {
            try Data("\(marker): \(reason)".utf8).write(to: URL(fileURLWithPath: shown))
        }
        switch asked["BAORI_TEST_PERSON"] {
        case "confirms":
            guard let key = try key() else { throw Refusal.noKey }
            return try key.signature(for: bytes).derRepresentation
        case "cancels": throw Refusal.cancelled
        case "waits":
            Thread.sleep(forTimeInterval: seconds)
            throw Refusal.timedOut
        default: throw Refusal.deviceFailed
        }
    }
}

let asked = ProcessInfo.processInfo.environment
let file = KeyFile(URL(fileURLWithPath: asked["BAORI_TEST_KEY"] ?? "/dev/null"))
exit(run(on: SoftwareDevice(file: file, asked: asked), within: 0.2))
