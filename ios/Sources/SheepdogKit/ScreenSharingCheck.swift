import Foundation

/// Whether a paired computer offers Apple Screen Sharing, as the app found
/// it itself: a banner probe on port 5900 (`ScreenSharingProbe` in the app).
/// No daemon change. The computer page shows the Screen Sharing row only for
/// a computer once seen answering with Apple's banner (a saved `.mac`).
public enum ScreenSharingResult: String, Codable, Equatable, Sendable {
    /// Apple's Screen Sharing answered ("RFB 003.889").
    case mac
    /// Another RFB server answered with its own version: not a Mac's
    /// Screen Sharing.
    case otherServer
    /// Nothing usable on 5900: refused (Screen Sharing off, or a computer
    /// without it), accepted but silent, garbage, or closed early.
    case notFound
    /// No answer at all: asleep, away, or no path to it.
    case unreachable
    /// iOS refused: Local Network access is off for the app.
    case localNetworkDenied

    /// Whether this answer replaces the one on the record. Only a banner
    /// says what the computer is; a refusal or silence can be a Mac with
    /// Screen Sharing off for now, which keeps its row (and its "Screen
    /// Sharing is off" page).
    public var replacesSaved: Bool { self == .mac || self == .otherServer }
}

/// The last banner answer the computer gave, kept on its record
/// (`PairedComputer.screenSharing`) so it survives a cold launch.
public struct ScreenSharingCheck: Codable, Equatable, Sendable {
    public var result: ScreenSharingResult
    public var checkedAt: Date

    public init(result: ScreenSharingResult, checkedAt: Date) {
        self.result = result
        self.checkedAt = checkedAt
    }
}

/// The hosts to probe: those of the addresses the app reaches the daemon
/// on (LAN or Tailscale `host:port`), the one in use first, each once.
public enum ScreenSharingHosts {
    public static func hosts(addresses: [String], inUse: String?) -> [String] {
        var hosts: [String] = []
        for address in [inUse].compactMap({ $0 }) + addresses {
            guard let host = DaemonEndpoint(text: address)?.host, !host.isEmpty, !host.contains(" "),
                  !hosts.contains(host) else { continue }
            hosts.append(host)
        }
        return hosts
    }
}

extension DeviceCredentials {
    /// Saves a probe's answer on the record when it replaces the saved one
    /// (`replacesSaved`); any other answer keeps the last one.
    public func recordScreenSharing(_ result: ScreenSharingResult, at date: Date = Date()) {
        guard result.replacesSaved else { return }
        update { $0.screenSharing = ScreenSharingCheck(result: result, checkedAt: date) }
    }
}
