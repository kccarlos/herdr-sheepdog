import AppleScreenSharing
import Foundation
import RemoteDesktopCore
import RemoteDesktopTransport
import SheepdogKit

/// Finds whether a paired computer offers Apple Screen Sharing, without the
/// daemon: it connects to host:5900, reads the version the server opens
/// with through the vendored `ARDConnection.expectAppleServer()` (Apple
/// answers "RFB 003.889"), writes nothing, and closes. It runs in the
/// background, so nothing waits on it.
struct ScreenSharingProbe: Sendable {
    /// One budget per host for the connect and the banner together. A
    /// sleeping Mac takes 9–11 s to answer a connection.
    var budget: Duration = .seconds(12)

    static var port: UInt16 { AppleScreenSharingBackend().descriptor.defaultPort }

    /// Probes the hosts in order and stops at the first Mac.
    func check(hosts: [String], port: UInt16 = Self.port) async -> ScreenSharingResult {
        await Self.firstMac(hosts: hosts) { await check(host: $0, port: port) }
    }

    /// Probes the computer's daemon addresses (the one in use first) and
    /// saves the answer on its record when it replaces the saved one.
    func checkAndRecord(_ credentials: DeviceCredentials, addressInUse: String?,
                        port: UInt16 = Self.port) async -> ScreenSharingResult {
        let hosts = ScreenSharingHosts.hosts(addresses: credentials.computer?.addresses ?? [], inUse: addressInUse)
        let result = await check(hosts: hosts, port: port)
        credentials.recordScreenSharing(result)
        return result
    }

    func check(host: String, port: UInt16 = Self.port) async -> ScreenSharingResult {
        let deadline = ContinuousClock.now + budget
        let stream: any ByteStream
        do {
            stream = try await DirectTransportProvider(peer: Endpoint(host: host, port: port), connectTimeout: budget)
                .openStream(port: port)
        } catch {
            return Self.result(for: error)
        }
        let connection = ARDConnection(stream: stream)
        return await withTaskGroup(of: ScreenSharingResult.self) { group in
            group.addTask {
                do {
                    try await connection.expectAppleServer()
                    return .mac
                } catch {
                    return Self.result(for: error)
                }
            }
            group.addTask {
                // Accepted but silent until the budget ran out.
                try? await Task.sleep(until: deadline)
                return .notFound
            }
            let first = await group.next() ?? .unreachable
            group.cancelAll()
            await stream.close()
            return first
        }
    }

    /// Asks `probe` about each host in order, stops at the first Mac, and
    /// otherwise combines the answers.
    static func firstMac(hosts: [String], probe: (String) async -> ScreenSharingResult) async -> ScreenSharingResult {
        var results: [ScreenSharingResult] = []
        for host in hosts {
            let result = await probe(host)
            if result == .mac { return result }
            results.append(result)
        }
        return combine(results)
    }

    /// The answer over several addresses: a banner beats a refusal, which
    /// beats Local Network off, which beats no answer.
    static func combine(_ results: [ScreenSharingResult]) -> ScreenSharingResult {
        let order: [ScreenSharingResult] = [.mac, .otherServer, .notFound, .localNetworkDenied]
        return order.first(where: results.contains) ?? .unreachable
    }

    /// What a failure means. The vendored transport reports a refused
    /// connection only as `unreachable(detail:)` with the errno's name, so
    /// "ECONNREFUSED" (nothing listens) is read from that text;
    /// ScreenSharingProbeTests pins it.
    static func result(for error: any Error) -> ScreenSharingResult {
        let transport: TransportError
        switch error {
        case let error as TransportError: transport = error
        case ARDError.transport(let error): transport = error
        case ARDError.otherProtocol: return .otherServer
        case is ARDError: return .notFound
        default: return .unreachable
        }
        switch transport {
        case .localNetworkDenied: return .localNetworkDenied
        case .unreachable(let detail) where detail == String(describing: POSIXErrorCode.ECONNREFUSED): return .notFound
        case .closed: return .notFound
        default: return .unreachable
        }
    }
}
