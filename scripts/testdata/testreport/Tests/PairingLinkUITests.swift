final class PairingLinkUITests: XCTestCase {
    // slow: walks the whole pairing flow on purpose
    @MainActor
    func testPairingWalkthrough() throws {}

    func testPairingLinkOverSettingsIsQueuedNotDropped() throws {}
}

final class SettingsMenuUITests: XCTestCase {
    func testSettingsIsAShallowMenuWithNoSaveOrCancel() throws {}
}

// The same name in another class: its marker is not SettingsMenuUITests'.
final class OtherMenuUITests: XCTestCase {
    // slow: another class's test
    func testSettingsIsAShallowMenuWithNoSaveOrCancel() throws {}
}
