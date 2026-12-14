public import RemoteDesktopCore
import Foundation

public enum ProbeError: Error, Equatable {
    case usage(String)
}

/// What the probe was asked to do. The password is never an argument: it is read from standard input.
public struct ProbeOptions: Sendable, Equatable {
    public enum Codec: String, Sendable { case automatic, hevc, h264 }

    public var host = ""
    public var port: UInt16 = 5900
    public var username = ""
    public var codec: Codec = .automatic
    /// Ask for a virtual display of this many points (High Performance only); nil shows the Mac's own displays.
    public var virtualDisplay: PixelSize?
    public var timeoutSeconds = 120

    public static let usage = "usage: screen-probe --user NAME [--codec automatic|hevc|h264] [--virtual WxH] [--timeout SECONDS] HOST[:PORT]  (the password is read from standard input)"

    public static func parse(_ arguments: [String]) throws(ProbeError) -> ProbeOptions {
        var options = ProbeOptions()
        var rest = arguments[...]
        func value(_ flag: String) throws(ProbeError) -> String {
            guard let next = rest.popFirst() else { throw .usage("\(flag) needs a value") }
            return next
        }
        while let argument = rest.popFirst() {
            switch argument {
            case "--user": options.username = try value(argument)
            case "--codec":
                guard let codec = Codec(rawValue: try value(argument)) else { throw .usage("unknown codec") }
                options.codec = codec
            case "--virtual":
                let parts = try value(argument).split(separator: "x").compactMap { Int($0) }
                guard parts.count == 2, parts.allSatisfy({ $0 > 0 }) else { throw .usage("--virtual takes WIDTHxHEIGHT in points") }
                options.virtualDisplay = PixelSize(width: parts[0], height: parts[1])
            case "--timeout":
                guard let seconds = Int(try value(argument)), seconds > 0 else { throw .usage("--timeout takes seconds") }
                options.timeoutSeconds = seconds
            case "--password": throw .usage("the password is read from standard input, never from the arguments")
            case _ where argument.hasPrefix("-"): throw .usage("unknown option \(argument)")
            default:
                let parts = argument.split(separator: ":")
                guard options.host.isEmpty, (1...2).contains(parts.count) else { throw .usage("give one HOST[:PORT]") }
                options.host = String(parts[0])
                if parts.count == 2 {
                    guard let port = UInt16(parts[1]) else { throw .usage("bad port") }
                    options.port = port
                }
            }
        }
        guard !options.host.isEmpty else { throw .usage("no host given") }
        guard !options.username.isEmpty else { throw .usage("no --user given") }
        return options
    }
}

/// What one connected session showed.
public struct ProbeObservation: Sendable, Equatable {
    public var mode: SessionMode
    public var security: String
    public var codec: String?
    public var displays: [String]
    public var audio: String

    public init(mode: SessionMode, security: String, codec: String?, displays: [String], audio: String) {
        self.mode = mode
        self.security = security
        self.codec = codec
        self.displays = displays
        self.audio = audio
    }
}

public enum ProbeAttempt: Sendable, Equatable {
    case connected(asked: SessionOptions.ModePreference, ProbeObservation)
    case failed(asked: SessionOptions.ModePreference, reason: String)
}

/// Connects in the best mode the Mac and the path allow. When High Performance is unavailable,
/// keeps the reason and connects again in Standard, as an app would. Every session is closed again.
public func runLadder(
    backend: any RemoteDesktopBackend,
    codecWait: Duration,
    request: @Sendable (SessionOptions.ModePreference) -> ConnectionRequest
) async -> [ProbeAttempt] {
    var attempts: [ProbeAttempt] = []
    for asked in [SessionOptions.ModePreference.automatic, .require(.standard)] {
        do {
            let session = try await backend.connect(request(asked))
            let seen = await observe(session, codecWait: codecWait)
            await session.disconnect()
            attempts.append(.connected(asked: asked, seen))
            return attempts
        } catch {
            attempts.append(.failed(asked: asked, reason: "\(error)"))
            guard case .modeUnavailable(mode: .highPerformance, _) = error else { return attempts }
        }
    }
    return attempts
}

func observe(_ session: any RemoteSession, codecWait: Duration) async -> ProbeObservation {
    let capabilities = session.capabilities
    var codec: String?
    if let source = capabilities.statistics.value {
        codec = await firstCodec(source, within: codecWait)
    }
    let displays = session.layout.displays.map { display in
        "\(display.pixelSize.width)x\(display.pixelSize.height) px, scale \(display.scale), \(display.kind)"
    }
    let audio = capabilities.audio.isAvailable ? "available" : "unavailable (\(capabilities.audio.unavailableReason.map { "\($0)" } ?? "?"))"
    return ProbeObservation(mode: session.info.mode, security: session.info.securityDescription, codec: codec, displays: displays, audio: audio)
}

func firstCodec(_ source: any SessionStatisticsSource, within limit: Duration) async -> String? {
    await withTaskGroup(of: String?.self) { group in
        group.addTask {
            for await statistics in source.statistics() {
                if let codec = statistics.videoCodec { return codec }
            }
            return nil
        }
        group.addTask {
            try? await Task.sleep(for: limit)
            return nil
        }
        let first = await group.next() ?? nil
        group.cancelAll()
        return first
    }
}

public func describe(_ mode: SessionOptions.ModePreference) -> String {
    switch mode {
    case .automatic: "automatic"
    case .require(let mode): "require \(name(of: mode))"
    }
}

func name(of mode: SessionMode) -> String {
    switch mode {
    case .highPerformance: "High Performance"
    case .standard: "Standard"
    }
}

public func renderReport(_ attempts: [ProbeAttempt]) -> String {
    var lines: [String] = []
    for (index, attempt) in attempts.enumerated() {
        switch attempt {
        case .failed(let asked, let reason):
            lines.append("attempt \(index + 1) (\(describe(asked))): failed: \(reason)")
        case .connected(let asked, let seen):
            lines.append("attempt \(index + 1) (\(describe(asked))): connected")
            lines.append("  mode: \(name(of: seen.mode))")
            lines.append("  codec: \(seen.codec ?? (seen.mode == .standard ? "none (Standard mode sends framebuffer updates over TCP)" : "not reported in time"))")
            lines.append(contentsOf: seen.displays.map { "  display: \($0)" })
            lines.append("  audio: \(seen.audio)")
            lines.append("  security: \(seen.security)")
        }
    }
    return lines.joined(separator: "\n")
}

/// Keeps the host and any IPv4 address out of what the probe prints.
public enum Redactor {
    public static func redact(_ text: String, host: String) -> String {
        let named = host.isEmpty ? text : text.replacingOccurrences(of: host, with: "<host>")
        return named.replacing(/\b\d{1,3}(\.\d{1,3}){3}\b/, with: "<ip>")
    }
}
