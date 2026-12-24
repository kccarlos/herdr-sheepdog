import Foundation

/// The pairing code the daemon shows (dev/reference/ws-contract.md "Pairing"):
///
///     https://100.101.102.103:7777/voice#pair=1&d=<daemon id>&n=<name>&k=<pin>&e=<code>&u=<host:port>&u=…
///
/// A camera opens it in the browser; the app's scanner reads the same link
/// (or the `sheepdog://pair#…` hand-off the voice page offers on iPhone).
/// Everything is in the fragment, form-encoded.
public struct PairingCode: Equatable, Sendable {
    /// The daemon id: the computer the app keys everything by.
    public var daemonID: String
    /// The computer's name (the daemon's `computer.name`).
    public var name: String
    /// The TLS key's pin, base64url(SHA-256(SubjectPublicKeyInfo)).
    public var pin: String
    /// The one-time enroll code.
    public var code: String
    /// `host:port` addresses in the code's order (Tailscale, LAN, advertised).
    public var addresses: [String]

    public init(daemonID: String, name: String, pin: String, code: String, addresses: [String]) {
        self.daemonID = daemonID
        self.name = name
        self.pin = pin
        self.code = code
        self.addresses = addresses
    }

    /// Reads a scanned code; nil when it is not a pairing code.
    public init?(_ text: String) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let hash = trimmed.firstIndex(of: "#") else { return nil }
        let head = trimmed[trimmed.startIndex ..< hash].lowercased()
        guard head.hasPrefix("https://") || head.hasPrefix("sheepdog://pair") else { return nil }
        var fields: [String: [String]] = [:]
        for part in trimmed[trimmed.index(after: hash)...].split(separator: "&") {
            let kv = part.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
            guard let key = Self.decode(kv[0]) else { continue }
            let value = kv.count > 1 ? Self.decode(kv[1]) ?? "" : ""
            fields[key, default: []].append(value)
        }
        guard fields["pair"]?.first == "1",
              let d = fields["d"]?.first, !d.isEmpty,
              let k = fields["k"]?.first, !k.isEmpty,
              let e = fields["e"]?.first, !e.isEmpty
        else { return nil }
        var addresses: [String] = []
        for u in fields["u"] ?? [] where Self.hostAndPort(u) != nil && !addresses.contains(u) {
            addresses.append(u)
        }
        guard !addresses.isEmpty else { return nil }
        self.init(daemonID: d, name: Self.oneLine(fields["n"]?.first ?? ""), pin: k, code: e, addresses: addresses)
    }

    /// A name to show: one line of at most 60 characters, without control
    /// characters and direction marks.
    private static func oneLine(_ raw: String) -> String {
        let line = raw.components(separatedBy: .controlCharacters.union(.newlines)).joined(separator: " ")
            .trimmingCharacters(in: .whitespaces)
        return String(String.UnicodeScalarView(line.unicodeScalars.prefix(60)))
    }

    /// The parts of a plain `host:port` (IPv6 in brackets), nil for any other
    /// text, so everything that reads an address reads the same host.
    private static func hostAndPort(_ address: String) -> (host: String, port: UInt16)? {
        guard let match = address.wholeMatch(of: #/([A-Za-z0-9._-]+|\[[0-9A-Fa-f:.]+\]):([0-9]+)/#),
              let port = UInt16(match.2), port > 0 else { return nil }
        return (match.1.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "[]")), port)
    }

    /// Form decoding, as the daemon writes it (Go's url.Values): "+" is a
    /// space.
    private static func decode(_ raw: Substring) -> String? {
        String(raw).replacingOccurrences(of: "+", with: " ").removingPercentEncoding
    }

    /// The first address, in the code's order, that answers `probe` within
    /// `timeout`. All are tried at once, so an unreachable LAN address away
    /// from home costs one timeout, not one per address.
    public func firstReachable(
        timeout: Duration = .seconds(4),
        probe: @escaping @Sendable (String) async -> Bool
    ) async -> String? {
        let ordered = addresses
        let answered = await withTaskGroup(of: (Int, Bool).self) { group -> Set<Int> in
            for (index, address) in ordered.enumerated() {
                group.addTask { (index, await Self.withTimeout(timeout) { await probe(address) } ?? false) }
            }
            var ok = Set<Int>()
            for await (index, reached) in group where reached { ok.insert(index) }
            return ok
        }
        guard let best = answered.min() else { return nil }
        return ordered[best]
    }

    /// False when `address` can only be on this device, the local network
    /// or a tailnet; anything the app cannot place may be on the internet.
    public static func mayBeOnInternet(_ address: String) -> Bool {
        guard let (name, port) = hostAndPort(address) else { return true }
        let host = name.hasSuffix(".") ? String(name.dropLast()) : name
        if DaemonEndpoint.isLoopback(host) || host.hasSuffix(".local") { return false }
        // Tailscale Funnel can make a tailnet name public, on these ports only.
        if host.hasSuffix(".ts.net") { return [443, 8443, 10000].contains(port) }
        var v4 = in_addr()
        if inet_pton(AF_INET, host, &v4) == 1 {
            let ip = UInt32(bigEndian: v4.s_addr)
            return !(ip >> 24 == 10 || ip >> 20 == 0xAC1 || ip >> 16 == 0xC0A8 // RFC 1918
                || ip >> 16 == 0xA9FE // link-local
                || ip >> 22 == 0x6440 >> 6) // 100.64/10: CGNAT, Tailscale
        }
        var v6 = in6_addr()
        guard inet_pton(AF_INET6, host, &v6) == 1 else { return true }
        let (first, second) = withUnsafeBytes(of: &v6) { ($0[0], $0[1]) }
        return !(first & 0xFE == 0xFC || (first == 0xFE && second & 0xC0 == 0x80)) // ULA, link-local
    }

    /// The result of `body`, or nil when it takes longer than `timeout`.
    static func withTimeout<T: Sendable>(_ timeout: Duration, _ body: @escaping @Sendable () async -> T) async -> T? {
        await withTaskGroup(of: T?.self) { group in
            group.addTask { await body() }
            group.addTask {
                try? await Task.sleep(for: timeout)
                return nil
            }
            let first = await group.next() ?? nil
            group.cancelAll()
            return first
        }
    }
}
