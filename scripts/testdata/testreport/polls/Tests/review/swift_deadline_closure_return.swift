final class T: XCTestCase {
    func testA() {
        let end = Date().addingTimeInterval(1)
        while Date() < end {
            let x = items.first(where: { $0.a }).map { return $0 }
            XCTAssertFalse(sheet.exists)
            usleep(200_000) // reported
        }
    }
}
