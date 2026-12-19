#if DEBUG
import Darwin
import Foundation

/// `-sheepdogStallLog <path>`: a watchdog thread pings the main queue about
/// every 25 ms and appends a line to <path> for every ping the main thread
/// took 75 ms or more to answer (so every stall of 100 ms or more shows),
/// with the main thread's stack taken at 75 ms (a SIGUSR2 to the main
/// thread, whose handler only calls backtrace).
/// UI tests attach the file, so a missed tap on a CI runner can be told
/// apart from a main thread that was busy at the time. Debug builds only.
enum MainThreadStallRecorder {
    static let threshold: TimeInterval = 0.075

    static func start(path: String) {
        guard Thread.isMainThread, handle == nil else { return }
        FileManager.default.createFile(atPath: path, contents: nil)
        guard let file = FileHandle(forWritingAtPath: path) else { return }
        file.seekToEndOfFile()
        handle = file
        mainThread = pthread_self()
        // Allocated here, not on first use inside the signal handler.
        _ = stallFrames
        stallFrameCount.pointee = -1
        var action = sigaction()
        action.__sigaction_u.__sa_handler = { _ in
            stallFrameCount.pointee = backtrace(stallFrames, frameCapacity)
        }
        action.sa_flags = SA_RESTART
        sigaction(SIGUSR2, &action, nil)
        write("start pid \(getpid())")
        Thread.detachNewThread { watch() }
    }

    private static var handle: FileHandle?
    private static var mainThread: pthread_t?
    private static let lock = NSLock()
    private static var answeredAt: TimeInterval?

    private static func now() -> TimeInterval { ProcessInfo.processInfo.systemUptime }

    private static func watch() {
        while true {
            let sent = now(), wall = Date()
            lock.withLock { answeredAt = nil }
            DispatchQueue.main.async { lock.withLock { answeredAt = now() } }
            var stack: [String] = []
            while true {
                usleep(5_000)
                if let at = lock.withLock({ answeredAt }) {
                    if at - sent >= threshold {
                        write("stall \(Int((at - sent) * 1000)) ms from \(stamp(wall))" + stack.map { "\n    " + $0 }.joined())
                    }
                    break
                }
                if stack.isEmpty, now() - sent >= threshold { stack = sampleMain() }
            }
            usleep(20_000)
        }
    }

    private static func sampleMain() -> [String] {
        guard let main = mainThread else { return [] }
        stallFrameCount.pointee = -1
        pthread_kill(main, SIGUSR2)
        for _ in 0 ..< 50 where stallFrameCount.pointee < 0 { usleep(1_000) }
        let count = stallFrameCount.pointee
        guard count > 0, let symbols = backtrace_symbols(stallFrames, count) else { return ["(no stack)"] }
        defer { free(symbols) }
        return (0 ..< Int(count)).compactMap { symbols[$0].map { String(cString: $0) } }
    }

    static func stamp(_ date: Date) -> String {
        let f = DateFormatter()
        f.dateFormat = "HH:mm:ss.SSS"
        return f.string(from: date)
    }

    static func write(_ line: String) {
        lock.withLock { handle?.write(Data((stamp(Date()) + " " + line + "\n").utf8)) }
    }
}

private let frameCapacity: Int32 = 256
private let stallFrames = UnsafeMutablePointer<UnsafeMutableRawPointer?>.allocate(capacity: Int(frameCapacity))
private let stallFrameCount: UnsafeMutablePointer<Int32> = {
    let p = UnsafeMutablePointer<Int32>.allocate(capacity: 1)
    p.pointee = -1
    return p
}()
#endif
