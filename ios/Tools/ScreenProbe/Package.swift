// swift-tools-version: 6.2
// A command-line probe that connects to a Mac's Screen Sharing with the vendored Marionette packages
// and prints what the two sides negotiated. Run it on a Mac; see README.md.

import PackageDescription

let package = Package(
    name: "ScreenProbe",
    platforms: [.macOS(.v26)],
    products: [
        .executable(name: "screen-probe", targets: ["ScreenProbe"]),
    ],
    dependencies: [
        .package(path: "../../Vendor/Marionette/AppleScreenSharing"),
        .package(path: "../../Vendor/Marionette/RemoteDesktopCore"),
        .package(path: "../../Vendor/Marionette/RemoteDesktopTransport"),
    ],
    targets: [
        .target(
            name: "ScreenProbeCore",
            dependencies: [.product(name: "RemoteDesktopCore", package: "RemoteDesktopCore")]
        ),
        .executableTarget(
            name: "ScreenProbe",
            dependencies: [
                "ScreenProbeCore",
                .product(name: "AppleScreenSharing", package: "AppleScreenSharing"),
                .product(name: "ARDProtocol", package: "AppleScreenSharing"),
                .product(name: "RemoteDesktopCore", package: "RemoteDesktopCore"),
                .product(name: "RemoteDesktopTransport", package: "RemoteDesktopTransport"),
            ]
        ),
        .testTarget(
            name: "ScreenProbeCoreTests",
            dependencies: [
                "ScreenProbeCore",
                .product(name: "RemoteDesktopCore", package: "RemoteDesktopCore"),
                .product(name: "RemoteDesktopSimulated", package: "RemoteDesktopCore"),
            ]
        ),
    ],
    swiftLanguageModes: [.v6]
)
