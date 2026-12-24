import CryptoKit
import Security
import XCTest
@testable import SheepdogKit

final class DeviceKeyTests: XCTestCase {
    /// The daemon's pairing link (internal/pair Link): the raw fragment,
    /// "+" and "%26" decoded, addresses in order without duplicates.
    func testPairingCodeReadsTheDaemonsLink() throws {
        let link = "https://100.101.102.103:7777/voice#pair=1&d=AAAAAAAAAAAAAAAAAAAAAA&e=c0de&k=pin_-x&n=Studio+Mac+%26+co&u=100.101.102.103%3A7777&u=192.168.1.20%3A7777&u=192.168.1.20%3A7777"
        let code = try XCTUnwrap(PairingCode(link))
        XCTAssertEqual(code.daemonID, "AAAAAAAAAAAAAAAAAAAAAA")
        XCTAssertEqual(code.name, "Studio Mac & co")
        XCTAssertEqual(code.pin, "pin_-x")
        XCTAssertEqual(code.code, "c0de")
        XCTAssertEqual(code.addresses, ["100.101.102.103:7777", "192.168.1.20:7777"])
        // The voice page's hand-off to the app carries the same fragment.
        XCTAssertEqual(PairingCode("sheepdog://pair#" + link.split(separator: "#")[1]), code)
    }

    /// The address a camera opens follows the choice on the computer (same
    /// Wi-Fi, Tailscale, its certificate's name); the app reads the same code
    /// from each. These are the links of TestFrontFollowsTheChoice
    /// (internal/pair), so both sides fail when the format changes.
    func testPairingCodeIsTheSameForEveryOpenedAddress() throws {
        for front in ["192.168.1.20:7777", "100.101.102.103:7777", "studio.tail1234.ts.net:7777"] {
            let code = try XCTUnwrap(PairingCode("https://\(front)/voice#pair=1&d=AAAAAAAAAAAAAAAAAAAAAA&e=c0de&k=pin_-x&n=Studio+Mac&u=100.101.102.103%3A7777&u=192.168.1.20%3A7777"))
            XCTAssertEqual(code, PairingCode(daemonID: "AAAAAAAAAAAAAAAAAAAAAA", name: "Studio Mac", pin: "pin_-x", code: "c0de", addresses: ["100.101.102.103:7777", "192.168.1.20:7777"]))
        }
    }

    func testPairingCodeRejects() {
        XCTAssertNil(PairingCode("https://1.2.3.4:7777/voice"))
        XCTAssertNil(PairingCode("https://1.2.3.4:7777/voice#pair=1&d=x&k=y"))
        XCTAssertNil(PairingCode("sheepdog://pair?u=http://1.2.3.4:7777&t=tok"))
        XCTAssertNil(PairingCode("https://1.2.3.4:7777/voice#pair=1&d=x&k=y&e=z"))
    }

    /// Only a plain host:port is an address; a code with none is no code.
    func testAnAddressIsAPlainHostAndPort() throws {
        func code(_ u: String) throws -> PairingCode? {
            PairingCode("sheepdog://pair#pair=1&d=x&k=y&e=z&u=" + (try XCTUnwrap(u.addingPercentEncoding(withAllowedCharacters: .alphanumerics))))
        }
        for good in ["192.168.1.20:7777", "Studio-2.local.:7777", "home.example.com:443", "[fd7a:115c:a1e0::1]:7777"] {
            XCTAssertEqual(try code(good)?.addresses, [good])
        }
        for bad in ["10.0.0.2:7777@example.com", "me@10.0.0.2:7777", "example.com?.local:7777", "example.com#.local:7777", "example.com%23.local:7777",
                    "10.0.0.2:7777x", "10.0.0.2:7777 x", "10.0.0.2", "10.0.0.2:", "10.0.0.2:0", "10.0.0.2:70000", "fe80::1:7777", "10.0.0.2:7777\n"] {
            XCTAssertNil(try code(bad), bad)
        }
    }

    /// The name is one short line, whatever the code holds.
    func testThePairingCodesNameIsOneShortLine() throws {
        func name(_ n: String) throws -> String? {
            PairingCode("sheepdog://pair#pair=1&d=x&k=y&e=z&u=10.0.0.2%3A7777&n=" + (try XCTUnwrap(n.addingPercentEncoding(withAllowedCharacters: .alphanumerics))))?.name
        }
        XCTAssertEqual(try name("Kim’s Mac (büro) 書斎"), "Kim’s Mac (büro) 書斎")
        XCTAssertEqual(try name("Studio\nMac\u{2028}2"), "Studio Mac 2")
        XCTAssertEqual(try name("\u{202E}Studio\u{2069}"), "Studio")
        XCTAssertEqual(try name(" \n\t"), "")
        XCTAssertEqual(try name(String(repeating: "a", count: 500)), String(repeating: "a", count: 60))
        XCTAssertEqual(try name("a" + String(repeating: "\u{301}", count: 500))?.unicodeScalars.count, 60)
    }

    /// The pairing question marks the addresses that may not be on this
    /// device, the local network or a tailnet.
    func testWhichAddressesMayBeOnTheInternet() {
        for near in ["10.0.0.2:7777", "172.16.0.1:7777", "172.31.255.254:7777", "192.168.1.20:7777", "169.254.3.4:7777",
                     "100.64.0.1:7777", "100.127.255.254:7777", "127.0.0.1:9", "localhost:9", "[::1]:9",
                     "[fd7a:115c:a1e0::1]:7777", "[fe80::1]:7777",
                     "Studio.local:7777", "studio.local.:7777", "studio.tail1234.ts.net:7777"] {
            XCTAssertFalse(PairingCode.mayBeOnInternet(near), near)
        }
        for far in ["8.8.8.8:7777", "172.15.0.1:7777", "172.32.0.1:7777", "192.169.0.1:7777", "100.63.0.1:7777", "100.128.0.1:7777",
                    "[2001:db8::1]:7777", "[fec0::1]:7777", "home.example.com:7777", "10.0.0.2.example.com:7777", "xts.net:7777",
                    // Ports a tailnet name can answer on for everyone.
                    "studio.tail1234.ts.net:443", "studio.tail1234.ts.net:8443", "studio.tail1234.ts.net.:10000", "studio.tail1234.ts.net"] {
            XCTAssertTrue(PairingCode.mayBeOnInternet(far), far)
        }
    }

    /// The pin is SHA-256 over the P-256 SubjectPublicKeyInfo, as Go's
    /// x509 writes it: CryptoKit's DER export is the reference.
    func testPinMatchesTheDaemonsDefinition() throws {
        let key = P256.Signing.PrivateKey()
        let want = SPKIPin.base64url(Data(SHA256.hash(data: key.publicKey.derRepresentation)))
        XCTAssertEqual(SPKIPin.pin(rawP256: key.publicKey.x963Representation), want)
        XCTAssertEqual(want.count, 43)
        XCTAssertNil(SPKIPin.pin(rawP256: Data([1, 2, 3])))
    }

    /// The signed text has the daemon's exact form.
    func testSignedText() {
        XCTAssertEqual(SignedText.session(daemonID: "d", pin: "p", deviceID: "dev", nonce: "n", unix: 1_700_000_000),
                       "sheepdog-auth-v1\nd\np\ndev\nn\n1700000000\nsession")
    }

#if os(iOS)
    /// A device key signs so the daemon's ECDSA check passes (CryptoKit
    /// verifies the same DER signature), and is gone after delete.
    func testDeviceKeySignsAndDeletes() throws {
        let id = "test-\(UUID().uuidString)"
        defer { DeviceKey.delete(daemonID: id) }
        let key = try DeviceKey.loadOrCreate(daemonID: id)
        XCTAssertNotNil(DeviceKey.load(daemonID: id))
        let pub = try XCTUnwrap(DeviceKey.publicKey(key))
        var b64 = pub.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        while b64.count % 4 != 0 { b64 += "=" }
        let raw = try XCTUnwrap(Data(base64Encoded: b64))
        let verifier = try P256.Signing.PublicKey(x963Representation: raw)
        let text = SignedText.session(daemonID: "d", pin: "p", deviceID: "dev", nonce: "n", unix: 1)
        let sig = try P256.Signing.ECDSASignature(derRepresentation: DeviceKey.sign(key, text))
        XCTAssertTrue(verifier.isValidSignature(sig, for: Data(text.utf8)))
        DeviceKey.delete(daemonID: id)
        XCTAssertNil(DeviceKey.load(daemonID: id))
    }
#endif

    func testProblemsSayWhy() {
        XCTAssertEqual(PairingProblem(reason: "device_revoked"), .revoked)
        XCTAssertEqual(PairingProblem(reason: "unknown_device"), .unknownDevice)
        XCTAssertNil(PairingProblem(reason: "session_expired"))
        XCTAssertEqual(PairingProblem.codeUsed.title, "This code has expired or was used")
        XCTAssertTrue(PairingProblem.pinMismatch.message.contains("do not continue on this network"))
    }
}
