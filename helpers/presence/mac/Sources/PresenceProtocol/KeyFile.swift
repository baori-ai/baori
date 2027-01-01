import Foundation

/// The one file a device keeps beside its key. It is made once, for this user only, and never written over.
public struct KeyFile {
    private let path: URL

    public init(_ path: URL) { self.path = path }

    public func read() -> Data? { try? Data(contentsOf: path) }

    public func write(_ data: Data) throws {
        try FileManager.default.createDirectory(
            at: path.deletingLastPathComponent(), withIntermediateDirectories: true,
            attributes: [.posixPermissions: 0o700])
        let file = open(path.path, O_WRONLY | O_CREAT | O_EXCL, 0o600)
        guard file >= 0 else { throw Refusal.deviceFailed }
        let handle = FileHandle(fileDescriptor: file, closeOnDealloc: true)
        try handle.write(contentsOf: data)
        try handle.synchronize()
    }
}
