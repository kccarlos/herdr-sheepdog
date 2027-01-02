#if DEBUG
import Foundation
import SheepdogKit

/// A UI test takes the demo's computer away and brings it back: it posts a Darwin notification, the only
/// thing that reaches this process from the test's. Only for a demo opened by a test
/// (`-sheepdogDemoConnection`).
enum DemoConnection {
    static let lost = "sheepdog.demo.connection.lost", back = "sheepdog.demo.connection.back"

    static func listen() {
        guard ProcessInfo.processInfo.arguments.contains("-sheepdogDemoConnection") else { return }
        let center = CFNotificationCenterGetDarwinNotifyCenter()
        for name in [lost, back] {
            CFNotificationCenterAddObserver(center, nil, { _, _, name, _, _ in
                DemoDaemon.current?.setReachable(name.map { $0.rawValue as String } == DemoConnection.back)
            }, name as CFString, nil, .deliverImmediately)
        }
    }
}
#endif
