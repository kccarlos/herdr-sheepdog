// swift-tools-version: 6.2
// Copyright © 2026 Turing Software, LLC
// SPDX-License-Identifier: Apache-2.0
// Modified for Sheepdog (2026-12-14): libsrtp's AES-ICM and HMAC-SHA1 come from Apple's CommonCrypto
// (aes_icm_cc.c, hmac_cc.c) in place of its built-in aes.c, aes_icm.c, sha1.c and hmac.c, which are
// no longer compiled; and CLibSRTPTestSupport, a test-only C target that reaches libsrtp's cipher and
// auth types for SwiftSRTPTests' RFC 3711 vectors (see ../README.md).

import PackageDescription

let package = Package(
    name: "SwiftSRTP",
    platforms: [.iOS(.v26), .macOS(.v26), .visionOS(.v26)],
    products: [
        .library(name: "SwiftSRTP", targets: ["SwiftSRTP"]),
    ],
    targets: [
        // cisco/libsrtp, copied at the commit Marionette pins and compiled from source. Its cipher
        // and HMAC are CommonCrypto's (aes_icm_cc.c, hmac_cc.c, after libsrtp's OpenSSL backend
        // files): libsrtp's own AES and SHA-1 are not compiled, so no cipher or hash of its own is
        // in the app.
        .target(
            name: "CLibSRTP",
            sources: [
                "libsrtp/srtp/srtp.c",
                "libsrtp/crypto/cipher/cipher.c",
                "libsrtp/crypto/cipher/cipher_test_cases.c",
                "libsrtp/crypto/cipher/null_cipher.c",
                "libsrtp/crypto/cipher/aes_icm_cc.c",
                "libsrtp/crypto/hash/auth.c",
                "libsrtp/crypto/hash/auth_test_cases.c",
                "libsrtp/crypto/hash/null_auth.c",
                "libsrtp/crypto/hash/hmac_cc.c",
                "libsrtp/crypto/kernel/alloc.c",
                "libsrtp/crypto/kernel/crypto_kernel.c",
                "libsrtp/crypto/kernel/err.c",
                "libsrtp/crypto/kernel/key.c",
                "libsrtp/crypto/math/datatypes.c",
                "libsrtp/crypto/replay/rdb.c",
                "libsrtp/crypto/replay/rdbx.c",
            ],
            publicHeadersPath: "include",
            cSettings: [
                .define("HAVE_CONFIG_H"),
                .headerSearchPath("config"),
                .headerSearchPath("libsrtp/include"),
                .headerSearchPath("libsrtp/crypto/include"),
            ]
        ),
        .target(name: "SwiftSRTP", dependencies: ["CLibSRTP"]),
        // Test-only: libsrtp's cipher and auth types and derived session keys, through libsrtp's
        // own API, for the RFC 3711 and RFC 6188 vectors. Not a product; the app never links it.
        .target(
            name: "CLibSRTPTestSupport",
            dependencies: ["CLibSRTP"],
            path: "Tests/CLibSRTPTestSupport",
            cSettings: [
                .define("HAVE_CONFIG_H"),
                .headerSearchPath("../../Sources/CLibSRTP/config"),
                .headerSearchPath("../../Sources/CLibSRTP/libsrtp/include"),
                .headerSearchPath("../../Sources/CLibSRTP/libsrtp/crypto/include"),
            ]
        ),
        .testTarget(name: "SwiftSRTPTests", dependencies: ["SwiftSRTP", "CLibSRTPTestSupport"]),
    ],
    swiftLanguageModes: [.v6]
)
