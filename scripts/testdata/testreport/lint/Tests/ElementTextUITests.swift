final class ElementTextUITests: XCTestCase {
    func testWaits() {
        expectation(for: NSPredicate(format: "value CONTAINS 'done'"), evaluatedWith: row)
        let read = NSPredicate(format: "label == %@", "Agents, 1 waiting on you")
        expectation(for: read, evaluatedWith: row)
        let gone = NSPredicate(format: "exists == false")
        expectation(for: gone, evaluatedWith: row)
        // expectation(for: read, evaluatedWith: row)
        waitForText(app.buttons, "row", "label == %@", "Agents", timeout: 5)
    }
}
