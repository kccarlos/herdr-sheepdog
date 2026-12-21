final class T: XCTestCase {
    func testA() {
        while Date() < deadline && !done {
            defer { usleep(1000) } // reported
            tap()
        }
    }
}
