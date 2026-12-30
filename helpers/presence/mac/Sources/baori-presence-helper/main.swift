import Foundation
import PresenceProtocol

let home = FileManager.default.homeDirectoryForCurrentUser
let file = home.appendingPathComponent("Library/Application Support/Baori/presence-key")
exit(run(on: SecureEnclaveDevice(file: KeyFile(file))))
