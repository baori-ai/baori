import CryptoKit
import Foundation

/// A refusal as the protocol answers it: a code and a sentence for the person.
public struct Refusal: Error {
    let code: String
    let sentence: String

    public init(_ code: String, _ sentence: String) {
        self.code = code
        self.sentence = sentence
    }

    public static let cancelled = Refusal("cancelled", "You cancelled, so nothing was signed.")
    public static let noKey = Refusal("no-key", "This device does not hold that key.")
    public static let timedOut = Refusal(
        "timed-out", "Nobody confirmed in time, so nothing was signed.")
    public static let deviceFailed = Refusal(
        "device-failed", "The device could not use its key. Unlock this Mac, then try again.")
    static let badRequest = Refusal(
        "bad-request", "The helper was asked something it cannot read. Update Baori and the helper.")
    static let badPayload = Refusal(
        "payload-refused", "The bytes to sign are not what they were said to be, so nothing was signed.")
}

/// What Baori asks, once it was read and checked.
enum Request {
    case publicKey(keyID: String?)
    case sign(keyID: String, bytes: Data, reason: String)

    private static let known: Set<String> = ["protocol", "op", "key_id", "payload_type", "pae_base64"]

    /// Reads one request line. Anything the protocol does not name is refused, and so are bytes to sign that are not
    /// the payload type they were announced as. No key is touched before this.
    init(line: Data) throws {
        guard let object = try? JSONSerialization.jsonObject(with: line) as? [String: Any],
            Set(object.keys).isSubset(of: Self.known),
            let version = object["protocol"] as? NSNumber, CFGetTypeID(version) != CFBooleanGetTypeID(),
            version == 1,
            let operation = object["op"] as? String
        else { throw Refusal.badRequest }
        let keyID = object["key_id"] as? String
        guard (keyID == nil) == (object["key_id"] == nil), keyID.map(Self.isKeyID) ?? true else {
            throw Refusal.badRequest
        }
        switch operation {
        case "public-key" where object["payload_type"] == nil && object["pae_base64"] == nil:
            self = .publicKey(keyID: keyID)
        case "sign":
            guard let keyID, let type = object["payload_type"] as? String,
                let text = object["pae_base64"] as? String, let bytes = Data(base64Encoded: text)
            else { throw Refusal.badRequest }
            self = .sign(keyID: keyID, bytes: bytes, reason: try Self.reason(for: bytes, announced: type))
        default:
            throw Refusal.badRequest
        }
    }

    private static func isKeyID(_ text: String) -> Bool {
        let hex = text.dropFirst(7)
        return text.hasPrefix("sha256:") && hex.count == 64
            && hex.allSatisfy { "0123456789abcdef".contains($0) }
    }

    /// What the system prompt says is signed, read from the bytes themselves and never from what was announced.
    private static func reason(for bytes: Data, announced: String) throws -> String {
        guard let (type, body) = signedParts(of: bytes), type == announced, let title = payloadTitles[type]
        else { throw Refusal.badPayload }
        return "sign the Baori \(title) \(hexDigest(of: body).prefix(12))"
    }
}

/// The payload type and body inside the exact bytes of a DSSE signature: DSSEv1, then each part after its length.
private func signedParts(of bytes: Data) -> (String, Data)? {
    var rest = bytes[...]
    guard take(until: " ", from: &rest) == "DSSEv1", let type = sized(&rest), rest.popFirst() == 0x20,
        let body = sized(&rest), rest.isEmpty
    else { return nil }
    return String(data: type, encoding: .utf8).map { ($0, body) }
}

private func take(until mark: Character, from rest: inout Data.SubSequence) -> String? {
    guard let end = rest.firstIndex(of: mark.asciiValue ?? 0) else { return nil }
    let text = String(data: rest[..<end], encoding: .utf8)
    rest = rest[rest.index(after: end)...]
    return text
}

private func sized(_ rest: inout Data.SubSequence) -> Data? {
    guard let text = take(until: " ", from: &rest), let size = Int(text), String(size) == text, size >= 0,
        rest.count >= size
    else { return nil }
    let part = Data(rest.prefix(size))
    rest = rest.dropFirst(size)
    return part
}

func hexDigest(of bytes: Data) -> String {
    SHA256.hash(data: bytes).map { String(format: "%02x", $0) }.joined()
}
