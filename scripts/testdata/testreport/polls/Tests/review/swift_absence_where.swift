final class T: XCTestCase {
    func testA() {
        for _ in 0..<10 where true {
            XCTAssertTrue(sheet.exists)
            usleep(200_000) // reported
        }
    }
}
