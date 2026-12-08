// swift-tools-version:5.9
// PandaMenu is the macOS menu bar app for panda (spec #41). It is a separate
// Swift package so the panda Go binary stays CGO-free (ADR 0013); the app talks
// to the daemon only through $PANDA_HOME files and the loopback HTTP API.
import PackageDescription

let package = Package(
    name: "PandaMenu",
    platforms: [.macOS(.v13)],
    products: [
        .executable(name: "PandaMenu", targets: ["PandaMenu"]),
    ],
    targets: [
        .target(name: "PandaMenuCore"),
        .executableTarget(name: "PandaMenu", dependencies: ["PandaMenuCore"]),
        .testTarget(name: "PandaMenuCoreTests", dependencies: ["PandaMenuCore"]),
    ]
)
