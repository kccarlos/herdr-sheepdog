final class T: XCTestCase {
    func testA() {
        while Date() < deadline && !done {
            items.forEach {
                usleep(1000) // reported
            }
        }
    }
}
