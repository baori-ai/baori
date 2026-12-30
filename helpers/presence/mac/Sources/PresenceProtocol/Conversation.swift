import Foundation

/// The public half of the key a device holds, as SubjectPublicKeyInfo.
public struct HeldKey {
    let publicKey: Data
    let id: String

    public init(publicKey: Data) {
        self.publicKey = publicKey
        id = "sha256:" + hexDigest(of: publicKey)
    }
}

/// Where a P-256 key sits and how it is used. Signing asks the person first, with the reason in the system's own prompt.
public protocol KeyDevice {
    /// The name of the key store as the protocol knows it.
    var store: String { get }
    func held() throws -> HeldKey?
    func make() throws -> HeldKey
    /// The DER signature over the bytes, once the person confirmed within the seconds given.
    func sign(_ bytes: Data, reason: String, within seconds: Double) throws -> Data
}

/// How long the person has to confirm. Baori stops the helper after 60 seconds.
public let confirmWithin = 55.0

private let mostBytes = 2 * 1024 * 1024

/// One run of the helper. With no argument it reads one request line and writes one reply line, and ends with 0 even
/// for a refusal. create is a person's own command: it makes the key of this device once and never replaces it.
public func run(on device: KeyDevice, within seconds: Double = confirmWithin) -> Int32 {
    let arguments = CommandLine.arguments.dropFirst()
    if arguments.isEmpty {
        write(answer(from: device, within: seconds))
        return 0
    }
    guard Array(arguments) == ["create"] else {
        say("Run this program with create to make the key of this device. Baori starts it with no word.")
        return 2
    }
    return create(on: device)
}

private func create(on device: KeyDevice) -> Int32 {
    do {
        if let key = try device.held() {
            say("This device already has a presence key, \(key.id). It was not changed.")
            return 1
        }
        let key = try device.make()
        print("Made the presence key of this device, \(key.id).\nNext: baori key:presence")
        return 0
    } catch {
        say("No key was made. " + refusal(for: error).sentence)
        return 1
    }
}

private func say(_ text: String) { FileHandle.standardError.write(Data((text + "\n").utf8)) }

private func refusal(for error: Error) -> Refusal { error as? Refusal ?? .deviceFailed }

private func answer(from device: KeyDevice, within seconds: Double) -> [String: Any] {
    do {
        return try reply(to: Request(line: try requestLine()), from: device, within: seconds)
    } catch {
        let no = refusal(for: error)
        return ["ok": false, "code": no.code, "sentence": no.sentence]
    }
}

private func reply(to request: Request, from device: KeyDevice, within seconds: Double) throws -> [String: Any] {
    let key = try device.held()
    var said: [String: Any] = ["ok": true, "scheme": "ecdsa-p256-sha256", "store": device.store]
    switch request {
    case .publicKey(let wanted):
        guard let key, wanted == nil || wanted == key.id else { throw Refusal.noKey }
        said["key_id"] = key.id
        said["public_key_base64"] = key.publicKey.base64EncodedString()
    case .sign(let wanted, let bytes, let reason):
        guard let key, wanted == key.id else { throw Refusal.noKey }
        said["key_id"] = key.id
        said["signature_base64"] = try device.sign(bytes, reason: reason, within: seconds)
            .base64EncodedString()
    }
    return said
}

/// The one request line, its newline taken off. More than one line, or more than Baori ever sends, is refused.
private func requestLine() throws -> Data {
    var read = Data()
    while let more = try? FileHandle.standardInput.read(upToCount: 65_536), !more.isEmpty {
        read.append(more)
        if read.count > mostBytes { throw Refusal.badRequest }
    }
    if read.last == 0x0A { read.removeLast() }
    guard !read.contains(0x0A) else { throw Refusal.badRequest }
    return read
}

private func write(_ reply: [String: Any]) {
    let options: JSONSerialization.WritingOptions = [.sortedKeys, .withoutEscapingSlashes]
    let line = (try? JSONSerialization.data(withJSONObject: reply, options: options)) ?? Data("{}".utf8)
    FileHandle.standardOutput.write(line + Data([0x0A]))
}
