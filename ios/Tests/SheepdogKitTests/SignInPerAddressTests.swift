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
        _ = try DeviceKey.loadOrCreate(daemonID: id)
        addTeardownBlock { DeviceKey.delete(daemonID: id) }
        credentials = DeviceCredentials(daemonID: id, secrets: InMemorySecretStore())
        credentials.computer = PairedComputer(daemonID: id, name: "Mac", addresses: ["lan.test", "remote.test"], pin: "pin", deviceID: "dev", pairedAt: Date())
        credentials.protocolClasses = [SignInStub.self]
        SignInStub.reset()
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
