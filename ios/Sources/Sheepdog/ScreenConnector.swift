import AppleScreenSharing
import ARDProtocol
import Foundation
import Observation
import os
import RemoteDesktopCore
import RemoteDesktopTransport
import SheepdogKit

/// Why no session came: the failure of each address tried, in order.
struct ScreenConnectFailure: Error {
    var failures: [ConnectionFailure]
}

/// Asks the Mac's Screen Sharing for a session (design PR 3), named
/// "Sheepdog" on the Mac: High Performance where it works, else Standard
/// (ScreenModeRule). Tries each address (Wi-Fi, then Tailscale) while the Mac
/// cannot be reached; a refusal or any later failure is the Mac's answer and
/// stops there, except that a High Performance failure tries Standard once
/// on the same address. A refusal comes back in about 3 s (the transport redials at 1 s
/// and 2 s, then reports it); only a silent address costs the 30 s connect
/// timeout.
struct ScreenConnector: Sendable {
    static let name = "Sheepdog"

    var backend: any RemoteDesktopBackend = ScreenConnector.appleBackend
    /// The fallback's log line (tests read it in order with the requests).
    var log: @Sendable (String) -> Void = { ScreenSessionLog.write($0) }
    var transport: @Sendable (String) -> any TransportProvider = { host in
        direct(host, port: AppleScreenSharingBackend().descriptor.defaultPort)
    }

    /// Screen Sharing on another port: the closed-port UI test.
    static func port(_ port: UInt16) -> ScreenConnector {
        ScreenConnector(transport: { direct($0, port: port) })
    }

    /// Straight to the Mac, with the device runs' test switches in debug builds.
    static func direct(_ host: String, port: UInt16) -> any TransportProvider {
        let base = DirectTransportProvider(peer: Endpoint(host: host, port: port))
        #if DEBUG
        if ProcessInfo.processInfo.environment["SHEEPDOG_SCREEN_TEST_NO_UDP"] == "1" { return NoDatagrams(base: base) }
        if let control = udpLoss { return ImpairedTransportProvider(base, control: control) }
        #endif
        return base
    }

    static var appleBackend: AppleScreenSharingBackend {
        var backend = AppleScreenSharingBackend()
        backend.viewerName = name
        return backend
    }

    /// Requires Apple's SRP login and encryption on every connection (Q6);
    /// the Mac says when its clipboard changes, and content moves only on a tap
    /// (ScreenClipboard). AppleScreenSharing ignores wantsAudio; sound is ScreenSound's choice.
    /// `.automatic` gives High Performance unless the Mac or the path can't,
    /// then Standard on the same signed-in connection; Standard shows the
    /// Mac's own displays.
    static func options(start: ScreenModeStart = .highPerformanceFirst, displays: [VirtualDisplayRequest]) -> SessionOptions {
        let standard = start == .standard
        return SessionOptions(
            mode: standard ? .require(.standard) : .automatic, displays: standard || displays.isEmpty ? .physical(.all) : .virtual(displays),
            wantsAudio: false, wantsClipboard: true, clientName: name,
            requiresServerAuthentication: true, requiresEncryption: true)
    }

    /// A failure's case for the log, never its detail text (which may hold an address).
    static func cause(_ failure: ConnectionFailure) -> String {
        guard case .modeUnavailable(_, let reason) = failure else { return ScreenFailurePage.caseName(failure) }
        return "modeUnavailable(\(ScreenFailurePage.caseName(reason)))"
    }

    #if DEBUG
    /// SHEEPDOG_SCREEN_TEST_UDP_LOSS (0…1), from SHEEPDOG_SCREEN_TEST_UDP_AFTER
    /// seconds after the first connect: one control for the process, so a
    /// restart or a reconnect's new datagram channels meet the same network.
    private static let udpLoss: ImpairmentControl? = {
        let environment = ProcessInfo.processInfo.environment
        guard let loss = environment["SHEEPDOG_SCREEN_TEST_UDP_LOSS"].flatMap(Double.init) else { return nil }
        let control = ImpairmentControl(NetworkImpairment())
        let after = environment["SHEEPDOG_SCREEN_TEST_UDP_AFTER"].flatMap(Double.init) ?? 0
        control.play([.init(after: .seconds(after), impairment: NetworkImpairment(inboundLoss: loss))])
        return control
    }()
    #endif

    /// The Mac's limits for a High Performance virtual display, for the
    /// connect-time request (`ScreenSizerDriver.request`) before a session
    /// reports its own.
    static let highPerformanceLimits = DisplayConfigurationLimits(
        maximumVirtualDisplays: 1,
        minimumPointSize: PixelSize(width: Int(VirtualDisplayMode.minimumPointSideAt1x), height: Int(VirtualDisplayMode.minimumPointSideAt1x)),
        minimumHiDPIPointSize: PixelSize(width: Int(VirtualDisplayMode.minimumPointWidth), height: Int(VirtualDisplayMode.minimumPointHeight)),
        maximumPixelSize: PixelSize(width: Int(VirtualDisplayMode.maximumPixelWidth), height: Int(VirtualDisplayMode.maximumPixelHeight)),
        canSelectPhysicalDisplays: false)

    /// `displays` is the sizer's connect-time request (PR 4). `onFallback`
    /// runs when High Performance failed and Standard is tried next.
    func connect(hosts: [String], displays: [VirtualDisplayRequest], start: ScreenModeStart = .highPerformanceFirst, prompts: any PromptHandler,
                 progress: @escaping @Sendable (ConnectionPhase) -> Void = { _ in },
                 onFallback: @escaping @Sendable () -> Void = {}) async throws -> any RemoteSession {
        var failures: [ConnectionFailure] = []
        for host in hosts {
            let request = ConnectionRequest(options: Self.options(start: start, displays: displays), transport: transport(host), prompts: prompts, progress: progress)
            do throws(ConnectionFailure) {
                return try await backend.connect(request)
            } catch {
                failures.append(error)
                if start == .highPerformanceFirst, ScreenModeRule.fallsBack(after: error), !Task.isCancelled {
                    // The only record of why High Performance failed, if Standard fails too.
                    log("screen fallback standard after=\(Self.cause(error))")
                    onFallback()
                    let standard = ConnectionRequest(options: Self.options(start: .standard, displays: []), transport: transport(host), prompts: prompts, progress: progress)
                    do throws(ConnectionFailure) {
                        return try await backend.connect(standard)
                    } catch {
                        failures.append(error)
                        break
                    }
                }
                // A refusal is the Mac's answer: Screen Sharing is off.
                guard error.isReachingFailure, ScreenFailurePage(error)?.kind != .screenSharingOff else { break }
            }
        }
        throw ScreenConnectFailure(failures: failures)
    }
}

extension ConnectionFailure {
    /// The Mac did not answer on this address; another may reach it.
    var isReachingFailure: Bool {
        switch self {
        case .unreachable, .timedOut(.reachingHost): true
        default: false
        }
    }
}

/// Answers the back end's questions: the first credential request from
/// memory, a rejected one and "someone is at the Mac" from the person, and
/// nothing SSH-shaped. Never prints the password. A password typed again
/// answers the next connection's first request (the Standard try after a
/// failed High Performance one), shared by every copy.
struct ScreenPrompts: PromptHandler, CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    let account: String
    let password: String
    var ask: @Sendable (SessionPrompt) async -> PromptResponse
    let retyped = OSAllocatedUnfairLock<(account: String, password: String)?>(initialState: nil)

    func resolve(_ prompt: SessionPrompt) async -> PromptResponse {
        switch prompt {
        case .credentials(let request) where request.attempt == 1:
            let typed = retyped.withLock { $0 }
            return .credentials(username: typed?.account ?? account, password: typed?.password ?? password)
        case .credentials:
            let answer = await ask(prompt)
            if case .credentials(let account, let password) = answer { retyped.withLock { $0 = (account, password) } }
            return answer
        case .sessionSelect: return await ask(prompt)
        case .hostKey, .keyPassphrase, .keyboardInteractive: return .cancel
        }
    }

    var description: String { "ScreenPrompts(redacted)" }
    var debugDescription: String { description }
    var customMirror: Mirror { Mirror(self, children: [:]) }
}

extension ScreenStep {
    init(_ phase: ConnectionPhase) {
        switch phase {
        case .openingTunnel, .reachingHost: self = .reaching
        case .negotiating, .authenticating: self = .signingIn
        case .waitingForRemoteUser: self = .waitingForMac
        case .preparingDisplays: self = .preparing
        case .startingMedia: self = .starting
        }
    }
}

extension ScreenFailurePage {
    /// The vendored transport's detail for a refused connection: the Mac is
    /// up and nothing listens on 5900. Pinned through a real socket by
    /// ScreenSharingProbeTests.testAClosedPortIsNotFound.
    static let refusedDetail = String(describing: POSIXErrorCode.ECONNREFUSED)
    /// The back end's words for a Mac with no SRP login (13 d), in either
    /// case: "the server offers no login that proves its identity".
    static let noSafeSignInDetail = "proves its identity"

    /// nil for `cancelled`: back to the computer page, no page.
    init?(_ failure: ConnectionFailure) {
        switch failure {
        case .cancelled: return nil
        case .authenticationFailed: self.init(.wrongPassword)
        case .unreachable(_, let detail) where detail == Self.refusedDetail: self.init(.screenSharingOff)
        case .unreachable, .timedOut(.reachingHost): self.init(.cantReach)
        case .modeUnavailable(.highPerformance, .mediaBlocked), .modeUnavailable(.highPerformance, .unreliableNetwork): self.init(.pictureBlocked)
        case .otherProtocol: self.init(.notAMac)
        case .permissionDenied: self.init(.turnedAway)
        case .unsupportedServer(let detail) where detail.localizedCaseInsensitiveContains(Self.noSafeSignInDetail): self.init(.noSafeSignIn)
        case .serverNotAuthenticated, .notEncrypted: self.init(.notProven)
        case .localNetworkDenied: self.init(.localNetworkOff)
        case .modeUnavailable(_, let reason): self.init(.stoppedHalfway, detail: "modeUnavailable(\(Self.caseName(reason)))")
        case .timedOut(let phase): self.init(.stoppedHalfway, detail: "timedOut(\(phase))")
        default: self.init(.stoppedHalfway, detail: Self.caseName(failure))
        }
    }

    /// Over every address tried: any refusal means Screen Sharing is off
    /// (7 b); only timeouts, with sheepdog silent too, means asleep (7 e);
    /// otherwise no direct path (7 c). nil when the attempt was cancelled.
    init?(failures: [ConnectionFailure], daemonReachable: Bool) {
        if let last = failures.last, !last.isReachingFailure {
            guard let page = ScreenFailurePage(last) else { return nil }
            self = page
        } else if failures.contains(where: { ScreenFailurePage($0)?.kind == .screenSharingOff }) {
            self.init(.screenSharingOff)
        } else if !failures.isEmpty, !daemonReachable, failures.allSatisfy({ $0 == .timedOut(phase: .reachingHost) }) {
            self.init(.asleep)
        } else {
            self.init(.cantReach)
        }
    }

    /// nil when the person ended it.
    init?(_ reason: DisconnectReason) {
        switch reason {
        case .userInitiated: return nil
        case .remoteClosed: self.init(.endedOnMac)
        case .connectionLost: self.init(.cantReach)
        case .mediaStalled: self.init(.pictureBlocked)
        case .protocolViolation: self.init(.stoppedHalfway, detail: "protocolViolation")
        }
    }

    /// An enum case's name without its values, which may hold addresses.
    static func caseName(_ value: Any) -> String {
        Mirror(reflecting: value).children.first?.label ?? String(describing: value)
    }
}

#if DEBUG
/// SHEEPDOG_SCREEN_TEST_NO_UDP=1: the direct path, except that it says
/// datagrams can't follow, so `.automatic` picks Standard on the first
/// connection. Not tunnelled, so encryption is still required.
private struct NoDatagrams: TransportProvider {
    let base: DirectTransportProvider
    var peer: Endpoint { base.peer }
    var isTunnelled: Bool { false }
    var supportsDatagrams: Bool { false }
    func openStream(port: UInt16) async throws -> any ByteStream { try await base.openStream(port: port) }
    func openDatagramChannel(_ options: DatagramOptions) async throws -> any DatagramChannel { try await base.openDatagramChannel(options) }
}

/// The screen log lines so far, for the opt-in real-Mac UI test to read.
@MainActor @Observable
final class ScreenLogTail {
    static let shared = ScreenLogTail()
    var lines: [String] = []
}
#endif

/// One line per session or failed attempt in the app's log (design decision
/// 14): mode, codec, display, failure case and phase timings, public.
/// Never the account, the password, an address or screen content.
enum ScreenSessionLog {
    private static let logger = Logger(subsystem: "com.github.kccarlos.herdr-sheepdog-ios", category: "screen")

    static func text(mode: SessionMode?, codec: String?, display: VirtualDisplayRequest?, failure: ConnectionFailure?,
                     phases: [(ConnectionPhase, Duration)]) -> String {
        let size = display.map(size)
        let failed = failure.map { ScreenFailurePage($0)?.detail ?? ScreenFailurePage.caseName($0) }
        let timings = phases.map { phase, time in
            "\(phase)=\(time.components.seconds * 1000 + time.components.attoseconds / 1_000_000_000_000_000)ms"
        }
        return (["screen mode=\(mode?.rawValue ?? "-")", "codec=\(codec ?? "-")", "display=\(size ?? "-")", "failure=\(failed ?? "-")"]
            + timings).joined(separator: " ")
    }

    static func size(_ request: VirtualDisplayRequest) -> String {
        "\(request.pointSize.width)x\(request.pointSize.height)@\(request.scale)x"
    }

    /// The display the Mac made, after a connect or a display change.
    static func shown(_ display: RemoteDisplay) -> String {
        let scale = max(display.scale, 1)
        let points = VirtualDisplayRequest(pointSize: PixelSize(width: Int(Double(display.pixelSize.width) / scale),
                                                                height: Int(Double(display.pixelSize.height) / scale)), scale: Int(scale))
        return "screen display shown=\(size(points)) pixels=\(display.pixelSize.width)x\(display.pixelSize.height)"
    }

    /// The pane a display is sized for: the connecting page's, then the
    /// session page's, so a log shows why the two ask for different sizes.
    static func pane(_ page: String, container: CGSize, insets: ScreenSizerDriver.PaneInsets) -> String {
        "screen pane \(page) container=\(Int(container.width))x\(Int(container.height))"
            + " insets=\(Int(insets.top)),\(Int(insets.leading)),\(Int(insets.bottom)),\(Int(insets.trailing))"
    }

    static func write(_ line: String) {
        logger.log("\(line, privacy: .public)")
        #if DEBUG
        Task { @MainActor in ScreenLogTail.shared.lines.append(line) }
        #endif
    }
}
