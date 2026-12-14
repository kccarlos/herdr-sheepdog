import ARDProtocol
import AppleScreenSharing
import Darwin
import Foundation
import RemoteDesktopCore
import RemoteDesktopTransport
import ScreenProbeCore

// Connects to a Mac's Screen Sharing, prints what was negotiated, and disconnects.

func fail(_ message: String, code: Int32) -> Never {
    FileHandle.standardError.write(Data((message + "\n").utf8))
    exit(code)
}

func readPassword() -> String? {
    guard isatty(STDIN_FILENO) != 0 else { return readLine(strippingNewline: true) }
    var buffer = [CChar](repeating: 0, count: 256)
    guard readpassphrase("Mac account password: ", &buffer, buffer.count, RPP_REQUIRE_TTY) != nil else { return nil }
    return String(cString: buffer)
}

func sysctlString(_ name: String) -> String {
    var size = 0
    sysctlbyname(name, nil, &size, nil, 0)
    var value = [CChar](repeating: 0, count: max(size, 1))
    sysctlbyname(name, &value, &size, nil, 0)
    return String(cString: value)
}

let options: ProbeOptions
do {
    options = try ProbeOptions.parse(Array(CommandLine.arguments.dropFirst()))
} catch {
    fail("\(error)\n\(ProbeOptions.usage)", code: 64)
}
guard let password = readPassword(), !password.isEmpty else { fail("no password on standard input", code: 64) }
let host = options.host
let say: @Sendable (String) -> Void = { print(Redactor.redact($0, host: host)) }

Task.detached {
    try? await Task.sleep(for: .seconds(options.timeoutSeconds))
    say("timed out after \(options.timeoutSeconds) s")
    exit(2)
}

say("client: \(sysctlString("hw.model")), \(sysctlString("machdep.cpu.brand_string")), macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
let endpoint = Endpoint(host: options.host, port: options.port)
let transport: @Sendable () -> DirectTransportProvider = { DirectTransportProvider(peer: endpoint, connectTimeout: .seconds(10)) }

// What the Mac says it can do, before any mode is chosen.
do {
    let connection = ARDConnection(stream: try await transport().openStream(port: options.port))
    let established = try await connection.handshake(username: options.username, password: password)
    let server = established.serverInit
    let accepted = server.acceptedMessages
    say("server: offers High Performance: \(server.supportsHighPerformance ? "yes" : "no")"
        + " (accepts SetDisplayConfiguration: \(accepted?.contains(ClientMessageType.setDisplayConfiguration) ?? false),"
        + " MediaOffer: \(accepted?.contains(ClientMessageType.mediaOffer) ?? false),"
        + " maximum virtual displays: \(server.flags?.maximumVirtualDisplays ?? 0),"
        + " framebuffer \(server.framebufferWidth)x\(server.framebufferHeight))")
    say("server: login types \(established.offeredSecurityTypes.map(\.description)), used \(established.usedSecurityType), encrypted: \(established.isEncrypted)")
    await connection.close()
} catch {
    say("server: could not read what it offers: \(error)")
}

var backend = AppleScreenSharingBackend()
backend.viewerName = "Sheepdog probe"
backend.videoCodec = switch options.codec {
case .automatic: .automatic
case .hevc: .hevc
case .h264: .h264
}
backend.diagnostics = { say("  diagnostics: \($0)") }
let displays: SessionOptions.DisplayPreference = options.virtualDisplay.map { .virtual([VirtualDisplayRequest(pointSize: $0)]) } ?? .physical(.all)
let username = options.username
let attempts = await runLadder(backend: backend, codecWait: .seconds(5)) { mode in
    ConnectionRequest(
        options: SessionOptions(mode: mode, displays: displays, clientName: "Sheepdog probe"),
        transport: transport(),
        prompts: StaticPromptHandler(username: username, password: password),
        progress: { say("  phase: \($0)") }
    )
}
say(renderReport(attempts))
exit(attempts.contains { if case .connected = $0 { true } else { false } } ? 0 : 1)
