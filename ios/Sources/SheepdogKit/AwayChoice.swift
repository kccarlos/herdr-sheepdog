import Foundation

/// Settings ▸ Notifications ▸ When I'm at the computer: whether alerts wait
/// while the user sits at the computer the agent runs on.
public enum AwayChoice {
    /// The group is there when at least one computer knows the choice.
    public static func isOffered(_ statuses: [PushStatus]) -> Bool { statuses.contains(where: \.awayChoice) }

    /// One line for each computer on which the second answer changes nothing.
    /// A computer that did not answer has none: nothing is known of it.
    public static func notes(_ computers: [(name: String, status: PushStatus?)]) -> [String] {
        computers.compactMap { name, status in
            guard let status else { return nil }
            if !status.awayChoice { return "Update Sheepdog on \(name) to use this." }
            return status.knowsPresence ? nil : "\(name) cannot tell if you are there, so it always notifies you."
        }
    }
}
