final class T: XCTestCase {
    func testA() {
        for _ in 0..<10 {
            guard let b = btn else { return }
            XCTAssertTrue(sheet.exists)
            usleep(200_000) // reported
        }
    }
}
