// swift-tools-version: 6.2
// Copyright © 2026 Turing Software, LLC
// SPDX-License-Identifier: Apache-2.0
// Modified for Sheepdog (2026-12-13): the SwiftSSH2 dependency is removed, with SSHConnection.swift,
// SFTPFileTransfer.swift and SSHTunnelTests.swift (see ../README.md).

import PackageDescription

let package = Package(
    name: "RemoteDesktopTransport",
    defaultLocalization: "en",
    platforms: [.iOS(.v26), .macOS(.v26), .visionOS(.v26)],
    products: [
        .library(name: "RemoteDesktopTransport", targets: ["RemoteDesktopTransport"]),
    ],
    dependencies: [
        .package(path: "../RemoteDesktopCore"),
    ],
    targets: [
        .target(
            name: "RemoteDesktopTransport",
            dependencies: [
                .product(name: "RemoteDesktopCore", package: "RemoteDesktopCore"),
            ],
            resources: [.process("Resources")]
        ),
        .testTarget(
            name: "RemoteDesktopTransportTests",
            dependencies: [
                "RemoteDesktopTransport",
            ]
        ),
    ],
    swiftLanguageModes: [.v6]
)
