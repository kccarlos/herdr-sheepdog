#if os(iOS)
import AppleScreenSharing
import Darwin
import RemoteDesktopCore
import RemoteDesktopTransport
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// High Performance only failure reporting (design "Failure table"): every
/// `ConnectionFailure`, `UnavailableReason` and `DisconnectReason` gets its
/// page and buttons, and no page offers Standard.
final class ScreenFailurePageTests: XCTestCase {
    private let refused = String(describing: POSIXErrorCode.ECONNREFUSED)

    private func kind(_ failure: ConnectionFailure) -> ScreenFailurePage.Kind? { ScreenFailurePage(failure)?.kind }

    func testEachFailureHasItsPage() {
        XCTAssertNil(kind(.cancelled))
        XCTAssertEqual(kind(.authenticationFailed(detail: nil)), .wrongPassword)
        XCTAssertEqual(kind(.unreachable(host: "192.0.2.20", detail: refused)), .screenSharingOff)
        XCTAssertEqual(kind(.unreachable(host: "192.0.2.20", detail: "EHOSTUNREACH")), .cantReach)
        XCTAssertEqual(kind(.unreachable(host: "192.0.2.20", detail: "The Mac closed the connection.")), .cantReach)
        XCTAssertEqual(kind(.timedOut(phase: .reachingHost)), .cantReach)
        XCTAssertEqual(kind(.busy(detail: "x")), .busy)
        XCTAssertEqual(kind(.otherProtocol(detail: "RFB 003.008")), .notAMac)
        XCTAssertEqual(kind(.permissionDenied(detail: nil)), .turnedAway)
        XCTAssertEqual(kind(.unsupportedServer(detail: "the server offers no login that proves its identity (offered [2])")), .noSafeSignIn)
        XCTAssertEqual(kind(.unsupportedServer(detail: "something else")), .stoppedHalfway)
        XCTAssertEqual(kind(.serverNotAuthenticated(detail: "x")), .notProven)
        XCTAssertEqual(kind(.notEncrypted(detail: "x")), .notProven)
        XCTAssertEqual(kind(.localNetworkDenied), .localNetworkOff)
        for phase: ConnectionPhase in [.openingTunnel, .negotiating, .authenticating, .waitingForRemoteUser, .preparingDisplays, .startingMedia] {
            XCTAssertEqual(kind(.timedOut(phase: phase)), .stoppedHalfway, "\(phase)")
        }
        for other: ConnectionFailure in [.protocolViolation(detail: "x"), .hostKeyRejected(host: "x"), .tunnelFailed(detail: "x"), .identityUnverifiable(detail: "x")] {
            XCTAssertEqual(kind(other), .stoppedHalfway, "\(other)")
        }
    }

    func testEveryUnavailableReasonIsAHighPerformancePage() {
        let reasons: [UnavailableReason] = [.notSupportedByBackend, .notSupportedByServer, .tunnelled, .requiresMode(.standard), .notPermitted,
                                            .notSupportedByDevice, .notConfigured(detail: "x"), .unreliableNetwork, .mediaBlocked, .lowBandwidth, .remoteScreenLocked]
        for reason in reasons {
            let page = ScreenFailurePage(.modeUnavailable(mode: .highPerformance, reason: reason))
            let expected: ScreenFailurePage.Kind = switch reason {
            case .notSupportedByServer: .highPerformanceOff
            case .mediaBlocked, .unreliableNetwork: .pictureBlocked
            default: .stoppedHalfway
            }
            XCTAssertEqual(page?.kind, expected, "\(reason)")
            XCTAssertTrue(page?.buttons.contains(.tryAgain) ?? false, "\(reason)")
        }
    }

    /// Buttons from the design's table, never "connect in Standard".
    func testButtonsFollowTheTable() {
        XCTAssertEqual(ScreenFailurePage(.screenSharingOff).buttons, [.tryAgain, .showMeHow(.screenSharing)])
        XCTAssertEqual(ScreenFailurePage(.cantReach).buttons, [.tryAgain])
        XCTAssertEqual(ScreenFailurePage(.asleep).buttons, [.tryAgain])
        XCTAssertEqual(ScreenFailurePage(.highPerformanceOff).buttons, [.tryAgain, .showMeHow(.highPerformance)])
        XCTAssertEqual(ScreenFailurePage(.pictureBlocked).buttons, [.tryAgain, .showMeHow(.highPerformance)])
        XCTAssertEqual(ScreenFailurePage(.busy).buttons, [.tryAgain, .done])
        XCTAssertEqual(ScreenFailurePage(.notAMac).buttons, [.done])
        XCTAssertEqual(ScreenFailurePage(.turnedAway).buttons, [.tryAgain, .showMeHow(.screenSharing)])
        XCTAssertEqual(ScreenFailurePage(.noSafeSignIn).buttons, [.done])
        XCTAssertEqual(ScreenFailurePage(.notProven).buttons, [.done])
        XCTAssertEqual(ScreenFailurePage(.localNetworkOff).buttons, [.openSettings])
        XCTAssertEqual(ScreenFailurePage(.stoppedHalfway).buttons, [.tryAgain, .done])
        XCTAssertEqual(ScreenFailurePage(.endedOnMac).buttons, [.connectAgain, .done])
    }

    /// The generic page names the case for a bug report, never its detail.
    func testTheGenericPageNamesTheCaseOnly() {
        let page = ScreenFailurePage(.timedOut(phase: .preparingDisplays))
        XCTAssertEqual(page?.detail, "timedOut(preparingDisplays)")
        let secret = ScreenFailurePage(ConnectionFailure.protocolViolation(detail: "studio at 192.0.2.20"))
        XCTAssertEqual(secret?.detail, "protocolViolation")
        let mode = ScreenFailurePage(.modeUnavailable(mode: .highPerformance, reason: .notConfigured(detail: "192.0.2.20")))
        XCTAssertEqual(mode?.detail, "modeUnavailable(notConfigured)")
    }

    /// Refused vs timed out, over every address tried (7 b, c, e).
    func testEveryAddressDecidesBetweenOffUnreachableAndAsleep() {
        let off = ConnectionFailure.unreachable(host: "192.0.2.20", detail: refused)
        let noRoute = ConnectionFailure.unreachable(host: "100.64.0.9", detail: "EHOSTUNREACH")
        let slow = ConnectionFailure.timedOut(phase: .reachingHost)
        XCTAssertEqual(ScreenFailurePage(failures: [slow, off], daemonReachable: false)?.kind, .screenSharingOff)
        XCTAssertEqual(ScreenFailurePage(failures: [slow, slow], daemonReachable: false)?.kind, .asleep)
        XCTAssertEqual(ScreenFailurePage(failures: [slow, slow], daemonReachable: true)?.kind, .cantReach)
        XCTAssertEqual(ScreenFailurePage(failures: [slow, noRoute], daemonReachable: false)?.kind, .cantReach)
        XCTAssertEqual(ScreenFailurePage(failures: [], daemonReachable: true)?.kind, .cantReach)
        // Cancelling (the sign-in asked again) is no page at all.
        XCTAssertNil(ScreenFailurePage(failures: [.cancelled], daemonReachable: true))
        XCTAssertNil(ScreenFailurePage(failures: [slow, .cancelled], daemonReachable: true))
        // A failure past reaching the Mac decides by itself.
        XCTAssertEqual(ScreenFailurePage(failures: [slow, .busy(detail: "x")], daemonReachable: false)?.kind, .busy)
    }

    func testEachDisconnectReason() {
        XCTAssertNil(ScreenFailurePage(DisconnectReason.userInitiated))
        XCTAssertEqual(ScreenFailurePage(DisconnectReason.remoteClosed(detail: nil))?.kind, .endedOnMac)
        XCTAssertEqual(ScreenFailurePage(DisconnectReason.connectionLost(detail: "x"))?.kind, .cantReach)
        XCTAssertEqual(ScreenFailurePage(DisconnectReason.mediaStalled(.silent))?.kind, .pictureBlocked)
        XCTAssertEqual(ScreenFailurePage(DisconnectReason.mediaStalled(.lossy))?.kind, .pictureBlocked)
        XCTAssertEqual(ScreenFailurePage(DisconnectReason.protocolViolation(detail: "x"))?.kind, .stoppedHalfway)
    }

    func testConnectionPhasesAreTheStepsShown() {
        XCTAssertEqual(ScreenStep(.openingTunnel), .reaching)
        XCTAssertEqual(ScreenStep(.reachingHost), .reaching)
        XCTAssertEqual(ScreenStep(.negotiating), .signingIn)
        XCTAssertEqual(ScreenStep(.authenticating), .signingIn)
        XCTAssertEqual(ScreenStep(.waitingForRemoteUser), .waitingForMac)
        XCTAssertEqual(ScreenStep(.preparingDisplays), .preparing)
        XCTAssertEqual(ScreenStep(.startingMedia), .starting)
    }

    /// Pins the vendored transport's text for a refused connection through
    /// the real back end: a closed port on this device is "Screen Sharing is off".
    func testAClosedPortThroughTheRealBackEndIsScreenSharingOff() async throws {
        let port = try closedPort()
        let connector = ScreenConnector(transport: { host in DirectTransportProvider(peer: Endpoint(host: host, port: port), connectTimeout: .seconds(3)) })
        do {
            _ = try await connector.connect(hosts: ["127.0.0.1"], displays: [], prompts: ScreenPrompts(account: "a", password: "p", ask: { _ in .cancel }))
            XCTFail("nothing listens there")
        } catch let error as ScreenConnectFailure {
            XCTAssertEqual(ScreenFailurePage(failures: error.failures, daemonReachable: true)?.kind, .screenSharingOff, "\(error.failures)")
        }
    }

    /// A loopback port that was free a moment ago.
    private func closedPort() throws -> UInt16 {
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        defer { close(fd) }
        var addr = sockaddr_in()
        addr.sin_family = sa_family_t(AF_INET)
        addr.sin_addr.s_addr = inet_addr("127.0.0.1")
        var len = socklen_t(MemoryLayout<sockaddr_in>.size)
        let bound = withUnsafeMutablePointer(to: &addr) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { bind(fd, $0, len) == 0 && getsockname(fd, $0, &len) == 0 }
        }
        guard bound else { throw XCTSkip("no loopback socket") }
        return UInt16(bigEndian: addr.sin_port)
    }
}
#endif
