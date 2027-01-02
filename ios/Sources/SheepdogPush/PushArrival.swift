import Foundation
import UserNotifications

/// What the Notification Service Extension still does to an alert once its
/// words are readable (`PushE2E.rewrite`): the number on the app's icon, and an
/// alert that came after its question was answered.
public enum PushArrival {
    public static let answeredBody = "Already answered."

    public static func finish(_ content: UNNotificationContent, numbers: NeedsYouStore = NeedsYouStore(),
                              settled: SettledQuestions = SettledQuestions(), silentPush: Bool = SilentPush.isOn,
                              now: Date = Date()) -> UNNotificationContent {
        guard let sheepdog = content.userInfo["sheepdog"] as? [String: Any],
              let computer = sheepdog["computer"] as? String,
              let out = content.mutableCopy() as? UNMutableNotificationContent
        else { return content }
        // An older daemon says no number: the icon stays as it is.
        if let count = (sheepdog["needs_you"] as? NSNumber)?.intValue, let at = (sheepdog["at"] as? NSNumber)?.int64Value {
            numbers.record(count, at: at, computer: computer)
            out.badge = NSNumber(value: numbers.total(now: now))
        }
        if silentPush, let id = sheepdog["pending_id"] as? String, settled.contains(pendingID: id, computer: computer) {
            answered(out, sheepdog)
        }
        return out
    }

    /// No sound and no buttons. The pending id stays: the app takes the alert
    /// away by it when it opens.
    private static func answered(_ out: UNMutableNotificationContent, _ sheepdog: [String: Any]) {
        out.body = answeredBody
        out.sound = nil
        out.interruptionLevel = .passive
        out.categoryIdentifier = PushE2E.agentCategory
        var said = sheepdog
        said.removeValue(forKey: "options")
        var info = out.userInfo
        info["sheepdog"] = said
        out.userInfo = info
    }
}
