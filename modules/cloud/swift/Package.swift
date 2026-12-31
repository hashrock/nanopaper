// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Cloud",
    platforms: [.macOS(.v13), .iOS(.v16)],
    products: [.library(name: "Cloud", type: .dynamic, targets: ["Cloud"])],
    dependencies: [],
    targets: [
        .target(name: "Cloud"),
    ],
    swiftLanguageModes: [.v5]
)
