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
        paired(secrets).recordScreenSharing(.available, at: when)
        let reloaded = DeviceCredentials(daemonID: "d1", secrets: secrets)
        XCTAssertEqual(reloaded.computer?.screenSharing, ScreenSharingCheck(result: .available, checkedAt: when))
    }

    func testARecordSavedBeforeTheFieldExistedStillLoads() throws {
        let old = #"{"daemonID":"d1","name":"Studio","addresses":["192.0.2.10:7777"],"pin":"p","deviceID":"x","pairedAt":0}"#
        let computer = try JSONDecoder().decode(PairedComputer.self, from: Data(old.utf8))
        XCTAssertNil(computer.screenSharing)
    }

    /// Away from home the probe cannot reach the computer, or Local Network
    /// is off: that says nothing about the computer, so the last answer it
    /// gave is kept.
    func testOnlyAnAnswerFromTheComputerReplacesTheSavedOne() {
        let secrets = InMemorySecretStore()
        let credentials = paired(secrets)
        let first = Date(timeIntervalSince1970: 1_000)
        credentials.recordScreenSharing(.available, at: first)
        credentials.recordScreenSharing(.unreachable, at: first.addingTimeInterval(60))
        credentials.recordScreenSharing(.localNetworkDenied, at: first.addingTimeInterval(120))
        XCTAssertEqual(credentials.computer?.screenSharing, ScreenSharingCheck(result: .available, checkedAt: first))
        let later = first.addingTimeInterval(180)
        credentials.recordScreenSharing(.notAMac, at: later)
        XCTAssertEqual(credentials.computer?.screenSharing, ScreenSharingCheck(result: .notAMac, checkedAt: later))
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
