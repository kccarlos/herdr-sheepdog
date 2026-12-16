final class PairingLinkUITests: XCTestCase {
    // slow: walks the whole pairing flow on purpose
    @MainActor
    func testPairingWalkthrough() throws {}

    func testPairingLinkOverSettingsIsQueuedNotDropped() throws {}
}
