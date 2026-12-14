import AppleScreenSharing
import Foundation
import RemoteDesktopCore
import RemoteDesktopTransport
import SheepdogKit

/// Finds whether a paired computer offers Apple Screen Sharing, without the
/// daemon: it connects to host:5900, reads the version the server opens
/// with through the vendored `ARDConnection.expectAppleServer()` (Apple
/// answers "RFB 003.889"), writes nothing, and closes.
struct ScreenSharingProbe: Sendable {
    /// For the connect and, again, for the banner.
    var timeout: Duration = .seconds(3)

    static var port: UInt16 { AppleScreenSharingBackend().descriptor.defaultPort }

    /// Probes the hosts in order and stops at the first Mac.
    func check(hosts: [String], port: UInt16 = Self.port) async -> ScreenSharingResult {
        var results: [ScreenSharingResult] = []
        for host in hosts {
            let result = await check(host: host, port: port)
            if result == .available { return result }
            results.append(result)
        }
        return Self.combine(results)
    }

    /// Probes the computer's daemon addresses (the one in use first) and
    /// saves an answer from the computer on its record.
    func checkAndRecord(_ credentials: DeviceCredentials, addressInUse: String?) async -> ScreenSharingResult {
        let hosts = ScreenSharingHosts.hosts(addresses: credentials.computer?.addresses ?? [], inUse: addressInUse)
        let result = await check(hosts: hosts)
        credentials.recordScreenSharing(result)
        return result
    }

    func check(host: String, port: UInt16 = Self.port) async -> ScreenSharingResult {
        let stream: any ByteStream
        do {
            stream = try await DirectTransportProvider(peer: Endpoint(host: host, port: port), connectTimeout: timeout)
                .openStream(port: port)
        } catch {
            return Self.result(for: error)
        }
        let connection = ARDConnection(stream: stream)
        let timeout = timeout
        return await withTaskGroup(of: ScreenSharingResult.self) { group in
            group.addTask {
                do {
                    try await connection.expectAppleServer()
                    return .available
                } catch {
                    return Self.result(for: error)
                }
            }
            group.addTask {
                // Accepted but silent: something on 5900 that is not a Mac.
                try? await Task.sleep(for: timeout)
                return .notAMac
            }
            let first = await group.next() ?? .unreachable
            group.cancelAll()
            await stream.close()
            return first
        }
    }

    /// The answer over several addresses: one from the computer beats
    /// Local Network off, which beats no answer.
    static func combine(_ results: [ScreenSharingResult]) -> ScreenSharingResult {
        for wanted in [ScreenSharingResult.available, .notAMac, .localNetworkDenied] where results.contains(wanted) {
            return wanted
        }
        return .unreachable
    }

    /// What a failure means. The vendored transport reports a refused
    /// connection only as `unreachable(detail:)` with the errno's name, so
    /// "ECONNREFUSED" (nothing listens: the computer answered) is read from
    /// that text; ScreenSharingProbeTests pins it.
    static func result(for error: any Error) -> ScreenSharingResult {
        let transport: TransportError
        switch error {
        case let error as TransportError: transport = error
        case ARDError.transport(let error): transport = error
        case is ARDError: return .notAMac
        default: return .unreachable
        }
        switch transport {
        case .localNetworkDenied: return .localNetworkDenied
        case .unreachable(let detail) where detail == String(describing: POSIXErrorCode.ECONNREFUSED): return .notAMac
        case .closed: return .notAMac
        default: return .unreachable
        }
    }
}
