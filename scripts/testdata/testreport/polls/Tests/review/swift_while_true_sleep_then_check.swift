final class T: XCTestCase {
    func testA() {
        while true {
            if Date() > deadline { break }
            usleep(1000) // reported
        }
    }
}
