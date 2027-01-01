// swift-tools-version:5.9
import PackageDescription

let package = Package(
    name: "baori-presence-helper",
    platforms: [.macOS(.v13)],
    products: [
        .executable(name: "baori-presence-helper", targets: ["baori-presence-helper"]),
        .executable(name: "baori-presence-helper-testbuild", targets: ["baori-presence-helper-testbuild"]),
    ],
    targets: [
        .target(name: "PresenceProtocol"),
        .executableTarget(name: "baori-presence-helper", dependencies: ["PresenceProtocol"]),
        .executableTarget(name: "baori-presence-helper-testbuild", dependencies: ["PresenceProtocol"]),
    ]
)
