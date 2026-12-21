final class T: XCTestCase {
    func testA() async {
        while Date() < deadline && !done {
            group.addTask {
                usleep(1000) // reported
            }
        }
    }
}
