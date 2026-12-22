import Network
import XCTest

/// A local TCP server that greets each connection the way an RFB server
/// speaks first, and counts what the client sends.
final class FakeRFBServer: @unchecked Sendable {
    let listener: NWListener
    private(set) var port: UInt16 = 0
    private let lock = NSLock()
    private var received = 0
    private var accepted = 0
    private var ends = 0
    private var greeted = 0
    private var cancelled = false
    private var open: [NWConnection] = []
    var bytesReceived: Int { lock.withLock { received } }
    var connections: Int { lock.withLock { accepted } }

    init(greeting: Data?, closeAfterGreeting: Bool = false) async throws {
        let parameters = NWParameters.tcp
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        listener = try NWListener(using: parameters)
        listener.newConnectionHandler = { [weak self] connection in
            self?.lock.withLock { self?.accepted += 1; self?.open.append(connection) }
            connection.start(queue: .global())
            self?.count(connection)
            guard let greeting else { return }
            // To close, the greeting goes out with a FIN after it (never a
            // reset), so the client reads every byte before the end.
            connection.send(content: greeting, contentContext: closeAfterGreeting ? .finalMessage : .defaultMessage,
                            isComplete: closeAfterGreeting, completion: .contentProcessed { [weak self] _ in
                                self?.lock.withLock { self?.greeted += 1 }
                            })
        }
        port = try await withCheckedThrowingContinuation { continuation in
            let once = NSLock()
            var resumed = false
            listener.stateUpdateHandler = { [listener, weak self] state in
                if case .cancelled = state { self?.lock.withLock { self?.cancelled = true } }
                let result: Result<UInt16, Error>? = switch state {
                case .ready: .success(listener.port?.rawValue ?? 0)
                case .failed(let error): .failure(error)
                default: nil
                }
                guard let result else { return }
                once.lock()
                defer { once.unlock() }
                if !resumed { resumed = true; continuation.resume(with: result) }
            }
            listener.start(queue: .global())
        }
    }

    private func count(_ connection: NWConnection) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 4096) { [weak self] data, _, done, error in
            if let data { self?.lock.withLock { self?.received += data.count } }
            if !done, error == nil { self?.count(connection) } else { self?.lock.withLock { self?.ends += 1 } }
        }
    }

    /// Waits until `count` connections have ended on the client's side.
    func untilEnded(_ count: Int, file: StaticString = #filePath, line: UInt = #line) async {
        await until("connections the client ended", count, file: file, line: line) { ends }
    }

    /// Waits until `count` greetings have gone out (with their end, if the server closes).
    func untilGreeted(_ count: Int, file: StaticString = #filePath, line: UInt = #line) async {
        await until("greetings sent", count, file: file, line: line) { greeted }
    }

    /// Stops listening and waits until the port is closed.
    func stopListening(file: StaticString = #filePath, line: UInt = #line) async {
        listener.cancel()
        await until("the listener closed", 1, file: file, line: line) { cancelled ? 1 : 0 }
    }

    /// A deadline only bounds a failure.
    private func until(_ what: String, _ count: Int, file: StaticString, line: UInt, _ value: () -> Int) async {
        let deadline = ContinuousClock.now + .seconds(5)
        while lock.withLock(value) < count, ContinuousClock.now < deadline { try? await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(lock.withLock(value), count, what, file: file, line: line)
    }

    deinit {
        listener.cancel()
        for connection in open { connection.cancel() }
    }
}
