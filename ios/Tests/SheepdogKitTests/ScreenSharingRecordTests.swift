import XCTest
@testable import SheepdogKit

/// Whether a paired computer offers Screen Sharing is found by the app
/// itself (a banner probe on port 5900, `ScreenSharingProbe`) and kept on
/// the computer's record, so the computer page knows it after a cold launch.
final class ScreenSharingRecordTests: XCTestCase {
    private func paired(_ secrets: InMemorySecretStore, addresses: [String] = ["192.0.2.10:7777"]) -> DeviceCredentials {
        let credentials = DeviceCredentials(daemonID: "d1", secrets: secrets)
        credentials.computer = PairedComputer(daemonID: "d1", name: "Studio", addresses: addresses, pin: "pin",
                                              deviceID: "dev", pairedAt: Date(timeIntervalSince1970: 0))
        return credentials
    }

    func testTheResultSurvivesAStoreReload() {
        let secrets = InMemorySecretStore()
        let when = Date(timeIntervalSince1970: 1_000)
        paired(secrets).recordScreenSharing(.mac, at: when)
        let reloaded = DeviceCredentials(daemonID: "d1", secrets: secrets)
        XCTAssertEqual(reloaded.computer?.screenSharing, ScreenSharingCheck(result: .mac, checkedAt: when))
    }

    func testARecordSavedBeforeTheFieldExistedStillLoads() throws {
        let old = #"{"daemonID":"d1","name":"Studio","addresses":["192.0.2.10:7777"],"pin":"p","deviceID":"x","pairedAt":0}"#
        let computer = try JSONDecoder().decode(PairedComputer.self, from: Data(old.utf8))
        XCTAssertNil(computer.screenSharing)
    }

    /// Only a banner says what the computer is. Away from home the probe
    /// cannot reach it, Local Network may be off, and a refusal, silence or
    /// garbage can be a Mac with Screen Sharing off for now: all keep the
    /// saved answer, so a Mac once seen keeps its row. Another server's
    /// banner replaces it.
    func testOnlyABannerReplacesTheSavedAnswer() {
        let secrets = InMemorySecretStore()
        let credentials = paired(secrets)
        XCTAssertNil(credentials.computer?.screenSharing, "never seen with Apple's banner: no row")
        credentials.recordScreenSharing(.notFound)
        XCTAssertNil(credentials.computer?.screenSharing, "a refusal before any banner saves nothing")
        let first = Date(timeIntervalSince1970: 1_000)
        credentials.recordScreenSharing(.mac, at: first)
        for (i, result) in [ScreenSharingResult.unreachable, .localNetworkDenied, .notFound].enumerated() {
            credentials.recordScreenSharing(result, at: first.addingTimeInterval(Double(i + 1) * 60))
        }
        XCTAssertEqual(credentials.computer?.screenSharing, ScreenSharingCheck(result: .mac, checkedAt: first))
        let later = first.addingTimeInterval(600)
        credentials.recordScreenSharing(.otherServer, at: later)
        XCTAssertEqual(credentials.computer?.screenSharing, ScreenSharingCheck(result: .otherServer, checkedAt: later))
    }

    /// The hosts to probe come from the addresses the app reaches the daemon
    /// on (LAN or Tailscale `host:port`): the one the link uses now first,
    /// each host once, IPv6 without brackets.
    func testHostsComeFromTheDaemonAddressesTheOneInUseFirst() {
        let addresses = ["192.0.2.10:7777", "100.101.1.1:7777", "[fd7a:115c::1]:7777", "192.0.2.10:8443"]
        XCTAssertEqual(ScreenSharingHosts.hosts(addresses: addresses, inUse: "100.101.1.1:7777"),
                       ["100.101.1.1", "192.0.2.10", "fd7a:115c::1"])
        XCTAssertEqual(ScreenSharingHosts.hosts(addresses: addresses, inUse: nil),
                       ["192.0.2.10", "100.101.1.1", "fd7a:115c::1"])
        XCTAssertEqual(ScreenSharingHosts.hosts(addresses: ["not an address at all"], inUse: nil), [])
    }
}
