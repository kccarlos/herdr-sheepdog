import Foundation

/// Whether a paired computer offers Apple Screen Sharing, as the app found
/// it itself: a banner probe on port 5900 (`ScreenSharingProbe` in the app).
/// No daemon change; a Linux computer simply answers "not a Mac".
public enum ScreenSharingResult: String, Codable, Equatable, Sendable {
    /// Apple's Screen Sharing answered ("RFB 003.889").
    case available
    /// Something else answered on 5900 (another RFB server, garbage,
    /// silence), or nothing listens there (refused): Screen Sharing is off,
    /// or the computer is not a Mac.
    case notAMac
    /// No answer at all: asleep, away, or no path to it.
    case unreachable
    /// iOS refused: Local Network access is off for the app.
    case localNetworkDenied

    /// Whether the computer itself gave this answer. Only such answers
    /// replace the one on the record.
    public var isFromTheComputer: Bool { self == .available || self == .notAMac }
}

/// The last answer the computer gave, kept on its record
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
    /// Saves a probe's answer on the record. "Unreachable" and "Local
    /// Network off" say nothing about the computer, so they keep the last
    /// answer it gave.
    public func recordScreenSharing(_ result: ScreenSharingResult, at date: Date = Date()) {
        guard result.isFromTheComputer else { return }
        update { $0.screenSharing = ScreenSharingCheck(result: result, checkedAt: date) }
    }
}
