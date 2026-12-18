import Foundation

#if DEBUG
/// `SHEEPDOG_STALL_LOG=<file>`: appends a line to that file when the main
/// thread stops answering for over 2 s, and another when it answers again.
/// XCTest evaluates each UI query on the app's main thread, so when a query
/// times out ("Timed out while evaluating UI query") this tells a stalled
/// app from a stalled test runner. `ios/scripts/ci-xctest.sh` sets it for the
/// UI tests in CI. Debug builds only.
enum StallProbe {
    private static var timer: DispatchSourceTimer?

    static func startIfAsked() {
        guard timer == nil, let path = ProcessInfo.processInfo.environment["SHEEPDOG_STALL_LOG"], !path.isEmpty else { return }
        let lock = NSLock()
        var lastAnswer = Date()
        var stalledSince: Date?
        var lastTick = Date()
        let pid = ProcessInfo.processInfo.processIdentifier
        let source = DispatchSource.makeTimerSource(queue: DispatchQueue(label: "stall-probe", qos: .userInteractive))
        source.schedule(deadline: .now(), repeating: .milliseconds(250))
        source.setEventHandler {
            // A tick much later than 250 ms means the whole app was suspended
            // (in the background), not that its main thread was busy.
            let now = Date()
            defer { lastTick = now }
            if now.timeIntervalSince(lastTick) > 1 {
                lock.withLock { lastAnswer = now }
                return
            }
            DispatchQueue.main.async { lock.withLock { lastAnswer = Date() } }
            let answered = lock.withLock { lastAnswer }
            let late = Date().timeIntervalSince(answered)
            if stalledSince == nil, late > 2 {
                stalledSince = answered
                append(path, "pid \(pid): the main thread has not answered since \(stamp(answered))")
            } else if let since = stalledSince, late < 1 {
                stalledSince = nil
                append(path, "pid \(pid): the main thread answered again at \(stamp(answered)), after \(String(format: "%.1f", answered.timeIntervalSince(since))) s")
            }
        }
        source.resume()
        timer = source
    }

    private static func stamp(_ date: Date) -> String {
        date.formatted(.iso8601.year().month().day().time(includingFractionalSeconds: true))
    }

    private static func append(_ path: String, _ line: String) {
        let data = Data((line + "\n").utf8)
        if let handle = FileHandle(forWritingAtPath: path) {
            handle.seekToEndOfFile()
            handle.write(data)
            handle.closeFile()
        } else {
            FileManager.default.createFile(atPath: path, contents: data)
        }
    }
}
#endif
