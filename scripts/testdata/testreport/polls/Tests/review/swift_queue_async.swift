final class T: XCTestCase {
    func testA() {
        while Date() < deadline && !done {
            queue.async {
                usleep(1000) // reported
            }
        }
    }
}
