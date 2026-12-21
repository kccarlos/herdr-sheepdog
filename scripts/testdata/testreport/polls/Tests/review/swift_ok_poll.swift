final class T: XCTestCase {
    func testA() {
        while !el.exists && Date() < deadline {
            usleep(1000) // accepted
        }
    }
}
