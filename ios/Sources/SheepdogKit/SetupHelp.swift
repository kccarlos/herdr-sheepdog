import Foundation

/// The words and links a first-time user needs when the app cannot reach
/// their daemon. The app has no server and no account: everything it needs
/// is a sheepdog daemon on the user's own computer, set up with
/// `sheepdog setup`. The links point at the daemon repository's user docs, and
/// the privacy policy at the website.
public enum SetupHelp {
    /// Where everything starts: the daemon's project page, with every way
    /// to install it.
    public static let projectURL = URL(string: "https://github.com/kccarlos/herdr-sheepdog")!
    /// The iPhone app's page in the daemon's user docs (install, pair).
    public static let appGuideURL = URL(string: "https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/phone.md")!
    /// What Show screen needs on the Mac, and each error's fix.
    public static let screenSharingURL = URL(string: "https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/show-screen.md#what-the-mac-needs")!
    /// The privacy policy, also the App Store Connect privacy URL.
    public static let privacyURL = URL(string: "https://sheepdog.top/privacy/")!
    /// Same Wi-Fi, Tailscale, the token: what to check when the phone
    /// cannot reach the computer.
    public static let remoteAccessURL = URL(string: "https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/remote-access.md")!

    /// What the phone needs from the computer, in one sentence.
    public static let requirement = "Sheepdog needs the sheepdog daemon running on your computer. Install it as the setup guide shows, then run `sheepdog setup` and turn on phone access there: it shows a pairing code to scan."

    /// The plain fix for a daemon the phone cannot reach.
    public static let unreachableFix = "Check that sheepdog is running on your computer (`sheepdog status`) and that this phone is on the same network as your computer (the same Wi-Fi, or a VPN such as Tailscale)."
    /// The plain fix for a phone the daemon turned down.
    public static let pairFix = "Run `sheepdog pair` on your computer, or open its setup page, and scan the new code."
    /// Something answered, but not sheepdog.
    public static let notSheepdogFix = "Check the address: scan the code from `sheepdog pair` again."

    /// The page that explains the fix for this error, if one does.
    public static func helpURL(for error: DaemonError) -> URL? {
        switch error {
        case .unreachable, .unauthorized, .notSheepdog: return remoteAccessURL
        case .http, .malformed, .pendingGone, .editChanged, .rejected, .pairing, .timedOut, .untrusted: return nil
        }
    }
}
