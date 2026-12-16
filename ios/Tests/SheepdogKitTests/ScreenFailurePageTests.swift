#if os(iOS)
import AppleScreenSharing
import Darwin
import RemoteDesktopCore
import RemoteDesktopTransport
import os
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
        XCTAssertEqual(kind(.unreachable(host: "192.0.2.20", detail: String(describing: POSIXErrorCode.EHOSTUNREACH))), .cantReach)
        XCTAssertEqual(kind(.unreachable(host: "192.0.2.20", detail: "The Mac closed the connection.")), .cantReach)
        XCTAssertEqual(kind(.timedOut(phase: .reachingHost)), .cantReach)
        XCTAssertEqual(kind(.busy(detail: "x")), .busy)
        XCTAssertEqual(kind(.otherProtocol(detail: "RFB 003.008")), .notAMac)
        XCTAssertEqual(kind(.permissionDenied(detail: nil)), .turnedAway)
        XCTAssertEqual(kind(.unsupportedServer(detail: "the server offers no login that proves its identity (offered [2])")), .noSafeSignIn)
        // The simulated back end's words for it.
        XCTAssertEqual(kind(.unsupportedServer(detail: "The server offers no login that proves its identity.")), .noSafeSignIn)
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

    /// Every page says what happened and the fix (boards 7, 8, 13), names
    /// the Mac where it is about the Mac, and never offers Standard.
    func testEveryPageSaysWhatHappenedAndTheFix() {
        let aboutTheNetworkOrServer: Set<ScreenFailurePage.Kind> = [.notAMac, .localNetworkOff]
        for kind in ScreenFailurePage.Kind.allCases {
            let page = ScreenFailurePage(kind)
            let title = page.title(computer: "Studio Mac")
            let message = page.message(computer: "Studio Mac")
            XCTAssertFalse(title.isEmpty, "\(kind)")
            XCTAssertGreaterThan(message.count, 30, "\(kind)")
            XCTAssertFalse((title + message).contains("Standard"), "\(kind)")
            if !aboutTheNetworkOrServer.contains(kind) {
                XCTAssertTrue((title + message).contains("Studio Mac"), "\(kind)")
            }
        }
        XCTAssertEqual(ScreenFailurePage(.screenSharingOff).title(computer: "Studio Mac"), "Screen Sharing is off on Studio Mac")
        XCTAssertTrue(ScreenFailurePage(.localNetworkOff).message(computer: "x").contains("Settings ▸ Privacy & Security ▸ Local Network"))
    }

    /// The fix sentences people act on, word for word (the accepted texts).
    func testTheFixSentencesAreTheAcceptedOnes() {
        let busy = ScreenFailurePage(.busy)
        XCTAssertEqual(busy.title(computer: "Studio Mac"), "Studio Mac is busy")
        XCTAssertEqual(busy.message(computer: "Studio Mac"),
                       "Someone else is sharing Studio Mac's screen in a way that can't be shared now. Try again when they are done.")
        XCTAssertEqual(ScreenFailurePage(.screenSharingOff).message(computer: "Studio Mac"),
                       "Studio Mac answered, but refused the screen sharing connection. On the Mac, open System Settings ▸ General ▸ Sharing and turn on Screen Sharing.")
        XCTAssertEqual(ScreenFailurePage(.wrongPassword).message(computer: "Studio Mac"),
                       "Studio Mac didn't accept that account name and password. Use the ones you sign in to the Mac with.")
    }

    /// Board 14 c: how long the person was away, in minutes.
    func testBackAfterAMinuteSaysHowLongAndWhatComesNext() {
        let three = ScreenSessionMachine.backAfter(180, computer: "Studio Mac", unlock: "Face ID")
        XCTAssertEqual(three.title, "Connecting to Studio Mac again")
        XCTAssertEqual(three.message, "You were away for 3 minutes, so the session ended. Face ID first, then the screen comes back.")
        XCTAssertTrue(ScreenSessionMachine.backAfter(61, computer: "Studio Mac", unlock: "Face ID").message.hasPrefix("You were away for 1 minute,"))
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
        let noRoute = ConnectionFailure.unreachable(host: "100.64.0.9", detail: String(describing: POSIXErrorCode.EHOSTUNREACH))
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

    /// A refused connection through the real back end is "Screen Sharing is
    /// off", and the connector takes it as the Mac's answer: it does not try
    /// the computer's other addresses. The transport refuses at once with the
    /// error the vendored TCP transport gives once its redials are refused, so
    /// no clock is involved. ScreenSharingProbeTests.testAClosedPortIsNotFound
    /// pins that error through a real socket; the redials themselves are
    /// tested only in the vendored package's own (opt-in) tests.
    func testAClosedPortThroughTheRealBackEndIsScreenSharingOff() async throws {
        let dialled = OSAllocatedUnfairLock(initialState: [String]())
        let connector = ScreenConnector(transport: { host in
            RefusingTransport(peer: Endpoint(host: host, port: 5900)) { port in dialled.withLock { $0.append("\(host):\(port)") } }
        })
        do {
            _ = try await connector.connect(hosts: ["192.0.2.10", "192.0.2.11"], displays: [], prompts: ScreenPrompts(account: "a", password: "p", ask: { _ in .cancel }))
            XCTFail("nothing listens there")
        } catch let error as ScreenConnectFailure {
            XCTAssertEqual(ScreenFailurePage(failures: error.failures, daemonReachable: true)?.kind, .screenSharingOff, "\(error.failures)")
        }
        XCTAssertEqual(dialled.withLock { $0 }, ["192.0.2.10:5900"], "one attempt, and the other address is not tried after a refusal")
    }

    /// A Mac that offers only Diffie-Hellman, no SRP: the real back end
    /// refuses it before any credential is sent, and the page says why
    /// (13 d). Fails if a re-vendor rewords the back end's text.
    func testAMacWithoutSRPThroughTheRealBackEndIsNoSafeSignIn() async throws {
        let port = try fakeMac(offering: [30])
        let connector = ScreenConnector(transport: { host in DirectTransportProvider(peer: Endpoint(host: host, port: port), connectTimeout: .seconds(5)) })
        let asked = OSAllocatedUnfairLock(initialState: false)
        let prompts = ScreenPrompts(account: "a", password: "p", ask: { _ in asked.withLock { $0 = true }; return .cancel })
        do {
            _ = try await connector.connect(hosts: ["127.0.0.1"], displays: [], prompts: prompts)
            XCTFail("the fake Mac never lets anyone in")
        } catch let error as ScreenConnectFailure {
            XCTAssertEqual(ScreenFailurePage(failures: error.failures, daemonReachable: true)?.kind, .noSafeSignIn, "\(error.failures)")
        }
        XCTAssertFalse(asked.withLock { $0 })
    }

    /// A loopback server that answers as Apple's Screen Sharing, reads the
    /// client's version and offers the given security types, once.
    private func fakeMac(offering types: [UInt8]) throws -> UInt16 {
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        var addr = sockaddr_in()
        addr.sin_family = sa_family_t(AF_INET)
        addr.sin_addr.s_addr = inet_addr("127.0.0.1")
        var len = socklen_t(MemoryLayout<sockaddr_in>.size)
        let bound = withUnsafeMutablePointer(to: &addr) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { bind(fd, $0, len) == 0 && getsockname(fd, $0, &len) == 0 }
        }
        guard bound, listen(fd, 1) == 0 else { close(fd); throw XCTSkip("no loopback socket") }
        Thread.detachNewThread {
            defer { close(fd) }
            let client = accept(fd, nil, nil)
            guard client >= 0 else { return }
            defer { close(client) }
            let banner = Array("RFB 003.889\n".utf8)
            _ = write(client, banner, banner.count)
            var version = [UInt8](repeating: 0, count: 12)
            _ = read(client, &version, 12)
            let offer = [UInt8(types.count)] + types
            _ = write(client, offer, offer.count)
            var rest = [UInt8](repeating: 0, count: 64)
            _ = read(client, &rest, 64)
        }
        return UInt16(bigEndian: addr.sin_port)
    }

}

/// Refuses every connection as a closed port does, and says which port was dialled.
private struct RefusingTransport: TransportProvider {
    let peer: Endpoint
    let dialled: @Sendable (UInt16) -> Void
    var isTunnelled: Bool { false }
    var supportsDatagrams: Bool { true }
    func openStream(port: UInt16) async throws -> any ByteStream {
        dialled(port)
        throw TransportError.unreachable(detail: String(describing: POSIXErrorCode.ECONNREFUSED))
    }
    func openDatagramChannel(_ options: DatagramOptions) async throws -> any DatagramChannel {
        throw TransportError.unreachable(detail: String(describing: POSIXErrorCode.ECONNREFUSED))
    }
}
#endif
