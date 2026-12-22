#if os(iOS)
import XCTest
@testable import SheepdogKit

/// A computer has several addresses, and away from home some are dead. Each
/// address signs in for itself, so one that answers never waits for one that
/// does not.
final class SignInPerAddressTests: XCTestCase {
    private let lan = URL(string: "https://lan.test/")!
    private let remote = URL(string: "https://remote.test/")!
    private var credentials: DeviceCredentials!

    override func setUp() async throws {
        let id = "test-sign-in-\(UUID().uuidString)"
        let key = try DeviceKey.loadOrCreate(daemonID: id)
        addTeardownBlock { DeviceKey.delete(daemonID: id) }
        credentials = DeviceCredentials(daemonID: id, secrets: InMemorySecretStore())
        credentials.computer = PairedComputer(daemonID: id, name: "Mac", addresses: ["lan.test", "remote.test"], pin: "pin", deviceID: "dev", pairedAt: Date())
        credentials.signInForTests = { base in
            let config = URLSessionConfiguration.ephemeral
            config.protocolClasses = [SignInStub.self]
            let session = URLSession(configuration: config)
            defer { session.finishTasksAndInvalidate() }
            return try await DeviceAuth(base: base, session: session).signIn(daemonID: id, pin: "pin", deviceID: "dev", key: key)
        }
        SignInStub.reset()
    }

    /// Starts a LAN sign-in that ends only when the test says how, even
    /// after it was cancelled: the moments a real one can end late.
    private func signInAtLAN(endingWith end: AsyncStream<Result<SessionTicket, Error>>) async -> Task<SessionTicket, Error> {
        let asked = expectation(description: "the LAN address was asked")
        credentials.signInForTests = { base in
            guard base.host == "lan.test" else { return Self.ticket("remote") }
            asked.fulfill()
            // Detached: a cancelled task would end the stream early.
            return try await Task.detached { try await end.first { _ in true }!.get() }.value
        }
        let task = Task { [credentials, lan] in try await credentials!.ticket(base: lan) }
        await fulfillment(of: [asked], timeout: 5)
        return task
    }

    private static func ticket(_ name: String) -> SessionTicket {
        SessionTicket(ticket: name, expires: Date().addingTimeInterval(43_200))
    }

    func testABeatenCallerGetsTheTicketEvenWhenItIsDroppedAtOnce() async throws {
        let (end, lanEnds) = AsyncStream.makeStream(of: Result<SessionTicket, Error>.self)
        let beaten = await signInAtLAN(endingWith: end)
        let won = try await credentials.ticket(base: remote)
        credentials.dropTicket()
        lanEnds.yield(.failure(URLError(.cancelled)))
        let shared = try await beaten.value
        XCTAssertEqual(shared, won)
    }

    func testAnAddressRefusedAfterAnotherWonReportsItsOwnError() async throws {
        let (end, lanEnds) = AsyncStream.makeStream(of: Result<SessionTicket, Error>.self)
        let refused = await signInAtLAN(endingWith: end)
        _ = try await credentials.ticket(base: remote)
        XCTAssertNotNil(credentials.header(), "a ticket is stored when the refusal arrives")
        lanEnds.yield(.failure(PairingProblem.revoked))
        do {
            _ = try await refused.value
            XCTFail("a refused address must not get another address's ticket")
        } catch {
            XCTAssertEqual(error as? PairingProblem, .revoked)
        }
    }

    func testASignInForARemovedComputerStoresNoTicket() async throws {
        let (end, lanEnds) = AsyncStream.makeStream(of: Result<SessionTicket, Error>.self)
        let late = await signInAtLAN(endingWith: end)
        credentials.computer = nil
        lanEnds.yield(.success(Self.ticket("lan")))
        _ = try await late.value
        XCTAssertNil(credentials.header(), "the ticket of a removed computer must not be kept")
    }

    func testARefusalDropsOnlyTheTicketItWasFor() {
        var request = URLRequest(url: lan)
        request.setValue(Self.ticket("old").header, forHTTPHeaderField: "Authorization")
        credentials.adopt(Self.ticket("new"))
        credentials.dropTicket(refused: request)
        XCTAssertEqual(credentials.header(), Self.ticket("new").header, "a ticket signed for since then stays")
        credentials.adopt(Self.ticket("old"))
        credentials.dropTicket(refused: request)
        XCTAssertNil(credentials.header())
    }

    /// Starts a sign-in at the silent LAN address and returns once it is out.
    private func signInAtSilentLAN() async -> Task<SessionTicket, Error> {
        let asked = expectation(description: "the LAN address was asked")
        SignInStub.hold("lan.test") { asked.fulfill() }
        let task = Task { [credentials, lan] in try await credentials!.ticket(base: lan) }
        await fulfillment(of: [asked], timeout: 5)
        return task
    }

    func testAnAddressThatAnswersDoesNotWaitForADeadOne() async throws {
        let dead = await signInAtSilentLAN()
        let signedIn = expectation(description: "both callers have a ticket")
        signedIn.expectedFulfillmentCount = 2
        Task { [credentials, remote] in
            let ticket = try await credentials!.ticket(base: remote)
            XCTAssertEqual(ticket.ticket, "from-remote.test")
            signedIn.fulfill()
        }
        Task {
            let ticket = try await dead.value
            XCTAssertEqual(ticket.ticket, "from-remote.test", "the beaten caller shares the ticket")
            signedIn.fulfill()
        }
        // Less than the 8 s a sign-in waits for a dead address.
        await fulfillment(of: [signedIn], timeout: 5)
        XCTAssertEqual(SignInStub.signedAt, ["remote.test"], "a signature goes only to the address that sent the challenge")
    }

    func testARefusedAddressReportsItsOwnErrorAndLeavesTheOtherSigningIn() async throws {
        let slow = await signInAtSilentLAN()
        SignInStub.refuse("remote.test")
        do {
            _ = try await credentials.ticket(base: remote)
            XCTFail("a refused address must not get a ticket")
        } catch {
            XCTAssertEqual(error as? PairingProblem, PairingProblem(reason: "device_revoked"))
        }
        SignInStub.release()
        let ticket = try await slow.value
        XCTAssertEqual(ticket.ticket, "from-lan.test")
    }

    func testCallersOfOneAddressShareOneSignIn() async throws {
        try await withThrowingTaskGroup(of: SessionTicket.self) { [credentials, remote] group in
            for _ in 0 ..< 8 { group.addTask { try await credentials!.ticket(base: remote) } }
            try await group.waitForAll()
        }
        XCTAssertEqual(SignInStub.signedAt, ["remote.test"])
    }
}

/// The daemon's two sign-in routes, per host: answered, refused, or held.
private final class SignInStub: URLProtocol {
    private static let lock = NSLock()
    nonisolated(unsafe) private static var state = (onHold: [String: () -> Void](), held: [SignInStub](), refused: Set<String>(), signedAt: [String]())

    static var signedAt: [String] { lock.withLock { state.signedAt } }
    static func reset() { lock.withLock { state = ([:], [], [], []) } }
    static func refuse(_ host: String) { lock.withLock { _ = state.refused.insert(host) } }
    static func hold(_ host: String, asked: @escaping () -> Void) { lock.withLock { state.onHold[host] = asked } }
    static func release() {
        let held = lock.withLock { () -> [SignInStub] in
            defer { state.held = []; state.onHold = [:] }
            return state.held
        }
        held.forEach { $0.answer() }
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        let asked = Self.lock.withLock { () -> (() -> Void)? in
            let asked = Self.state.onHold[request.url!.host!]
            if asked != nil { Self.state.held.append(self) }
            return asked
        }
        if let asked { asked() } else { answer() }
    }

    private func answer() {
        let host = request.url!.host!
        guard request.url!.path == "/api/auth/session" else { return send(200, ["nonce": "n"]) }
        let refused = Self.lock.withLock { () -> Bool in
            Self.state.signedAt.append(host)
            return Self.state.refused.contains(host)
        }
        if refused { send(401, ["reason": "device_revoked"]) } else { send(200, ["ticket": "from-\(host)", "expires_in": 43_200]) }
    }

    private func send(_ status: Int, _ object: [String: Any]) {
        client?.urlProtocol(self, didReceive: HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: nil)!, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: (try? JSONSerialization.data(withJSONObject: object)) ?? Data())
        client?.urlProtocolDidFinishLoading(self)
    }
}
#endif
