// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Systemprobe",
    platforms: [.macOS(.v13)],
    products: [.library(name: "Systemprobe", type: .dynamic, targets: ["Systemprobe"])],
    dependencies: [],
    targets: [
        .target(name: "Systemprobe"),
        .testTarget(name: "SystemprobeTests", dependencies: ["Systemprobe"]),
    ],
    swiftLanguageModes: [.v5]
)
