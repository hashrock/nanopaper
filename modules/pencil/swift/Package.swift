// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Pencil",
    platforms: [.macOS(.v13), .iOS(.v16)],
    products: [.library(name: "Pencil", type: .dynamic, targets: ["Pencil"])],
    dependencies: [],
    targets: [
        .target(name: "Pencil"),
    ],
    swiftLanguageModes: [.v5]
)
