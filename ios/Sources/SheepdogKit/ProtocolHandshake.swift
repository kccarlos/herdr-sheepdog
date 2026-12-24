import Foundation

/// The `/ws` protocol handshake, client side (the daemon's
/// dev/ws-contract.md "Protocol version and handshake").
///
/// On every open the socket sends `client-ready` first; the daemon answers
/// `bot-ready` with the protocol it speaks and its features. Nothing waits
/// for that answer: audio and the mute state go out right behind
/// `client-ready`. This is the one place that says "please update":
///
/// * a daemon that refuses this app as too old sends its words as an
///   `error`, then `status closed` with reason `protocol_too_old`, and
///   closes — the socket must not reconnect in a loop;
/// * a `bot-ready` below `minDaemonProtocol` or from a release before
///   `minDaemonVersion`, or a daemon that does not know `client-ready`, is too
///   old for this app: close, and say so.
///
/// A computer that does not hold the voice has no `/ws`: the link's probe and
/// the Mac's menu ask `isTooOld` about the version in `/api/state`.
///
/// Pure, so `ProtocolHandshakeTests` walks every transition.
public struct ProtocolHandshake: Equatable, Sendable {
    /// The `/ws` protocol this app speaks.
    public static let protocolVersion = 1
    /// The oldest daemon protocol this app works with.
    public static let minDaemonProtocol = 1
    /// The oldest daemon release this app works with.
    static let minDaemonVersion = [0, 2, 26]
    public static let daemonTooOldMessage = "Sheepdog on your computer is too old for this app. Update it there."

    /// A release (`0.1.42`, `v0.2.25`) before `minDaemonVersion`. A
    /// development build or an unreadable version is never called old.
    public static func isTooOld(version: String?) -> Bool {
        var text = version ?? ""
        if text.hasPrefix("v") { text.removeFirst() }
        let parts = text.split(separator: ".", omittingEmptySubsequences: false)
        let numbers = parts.compactMap { Int($0) }
        return parts.count == 3 && numbers.count == 3 && numbers.lexicographicallyPrecedes(minDaemonVersion)
    }

    /// The `status` reason a daemon refuses a too-old client with.
    public static let reasonTooOld = "protocol_too_old"
    /// The reason `VoiceSocket` reports when it closes over a mismatch.
    public static let closeReason = "protocol"

    public enum State: Equatable, Sendable {
        /// No connection.
        case idle
        /// `client-ready` sent, nothing back yet.
        case waiting
        /// `bot-ready` arrived.
        case ready(protocol: Int, daemonVersion: String, features: [String])
        /// The daemon refused this app; the words are the daemon's, or ours.
        case appTooOld(String)
        /// The daemon is older than this app supports.
        case daemonTooOld(protocol: Int)
    }

    /// What the socket does with a message after the handshake saw it.
    public enum Action: Equatable, Sendable {
        /// Hand it on as usual.
        case forward
        /// Handled here; the session never sees it.
        case swallow
        /// Close, do not reconnect, and show `mismatchMessage`.
        case close
    }

    public private(set) var state: State = .idle
    /// The last `error` text while waiting: a refusal's own words.
    private var lastError: String?

    public init() {}

    /// A new connection: `client-ready` is going out.
    public mutating func start() {
        state = .waiting
        lastError = nil
    }

    /// The connection is gone. A mismatch is kept, so the chip and Health
    /// can keep saying what to update.
    public mutating func reset() {
        if !isMismatch { state = .idle }
        lastError = nil
    }

    /// Folds one control message in.
    public mutating func receive(_ message: WSMessage) -> Action {
        switch message.type {
        case .botReady:
            let p = message.protocol ?? 0
            guard p >= ProtocolHandshake.minDaemonProtocol, !ProtocolHandshake.isTooOld(version: message.daemon?.version) else {
                state = .daemonTooOld(protocol: p)
                return .close
            }
            state = .ready(
                protocol: min(p, ProtocolHandshake.protocolVersion),
                daemonVersion: message.daemon?.version ?? "",
                features: message.features ?? []
            )
            return .swallow
        case .error:
            guard state == .waiting, let text = message.message else { return .forward }
            if text.contains("client-ready") {
                state = .daemonTooOld(protocol: 0)
                return .close
            }
            lastError = text
            return .forward
        case .status:
            guard message.voice == .closed, message.reason == ProtocolHandshake.reasonTooOld else { return .forward }
            state = .appTooOld(lastError ?? "This app is older than the daemon's /ws protocol. Update the app.")
            return .close
        default:
            return .forward
        }
    }

    public var isMismatch: Bool { state.isMismatch }
}

/// Resolves an optional daemon feature while preferring the live handshake,
/// then the pre-voice REST hello, then a previously observed handshake.
public enum DaemonFeatureSupport {
    public static func has(_ feature: String, handshake: ProtocolHandshake.State,
                           helloFeatures: [String]?, remembered: [String]?) -> Bool {
        if case let .ready(_, _, features) = handshake { return features.contains(feature) }
        if let helloFeatures { return helloFeatures.contains(feature) }
        return remembered?.contains(feature) ?? false
    }
}

extension ProtocolHandshake.State {
    /// The protocol in use, once known.
    public var negotiatedProtocol: Int? {
        switch self {
        case let .ready(p, _, _): return p
        default: return nil
        }
    }

    /// The daemon's features from `bot-ready` (empty until it arrives).
    public var features: [String] {
        if case let .ready(_, _, f) = self { return f }
        return []
    }

    public var isMismatch: Bool {
        switch self {
        case .appTooOld, .daemonTooOld: return true
        default: return false
        }
    }

    /// What to tell the user about a mismatch, or nil.
    public var mismatchMessage: String? {
        switch self {
        case let .appTooOld(text): return text
        case .daemonTooOld: return ProtocolHandshake.daemonTooOldMessage
        default: return nil
        }
    }

    /// One line for Health: "1 (daemon 0.4.2)".
    public var summary: String {
        switch self {
        case .idle: return "—"
        case .waiting: return "Waiting for the daemon"
        case let .ready(p, version, _): return version.isEmpty ? "\(p)" : "\(p) (daemon \(version))"
        case .appTooOld: return "Update the app"
        case .daemonTooOld: return "Update the daemon"
        }
    }
}
