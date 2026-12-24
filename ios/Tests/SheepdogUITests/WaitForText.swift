import XCTest

extension XCTestCase {
    /// Waits until the element of `query` with this identifier has a label or
    /// value that matches `format` (`"label == %@"`, `"value CONTAINS %@"`).
    ///
    /// Not `expectation(for:evaluatedWith:)` on the element: while that is not
    /// true, XCTest asks the app for a description of the element between two
    /// looks. On a slow runner one description took the whole 15 s, with the
    /// right label on the screen (FactoryAgentsUITests, 2026-12-22). A query
    /// that matches nothing yet has nothing to describe.
    func waitForText(_ query: XCUIElementQuery, _ identifier: String, _ format: String, _ text: String,
                     timeout: TimeInterval, file: StaticString = #filePath, line: UInt = #line) {
        let elements = query.matching(identifier: identifier)
        if elements.matching(NSPredicate(format: format, text)).firstMatch.waitForExistence(timeout: timeout) { return }
        let last = (try? elements.firstMatch.snapshot()).map { "label \"\($0.label)\", value \"\($0.value ?? "")\"" } ?? "not in the tree"
        XCTFail("\(identifier) never had \(format.replacingOccurrences(of: "%@", with: "\"\(text)\"")) in \(timeout) s; it is: \(last)", file: file, line: line)
    }
}
