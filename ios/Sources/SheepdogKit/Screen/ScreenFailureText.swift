import Foundation

// What each page says (design boards 7, 8, 13): the title says what
// happened, the message the fix. `mac` is the computer's name.
extension ScreenFailurePage {
    public func title(computer: String) -> String { text(computer).title }
    public func message(computer: String) -> String { text(computer).message }

    private func text(_ mac: String) -> (title: String, message: String) {
        switch kind {
        case .wrongPassword: ("Sign in to \(mac)", "\(mac) didn't accept that account name and password. Use the ones you sign in to the Mac with.")
        case .screenSharingOff: ("Screen Sharing is off on \(mac)", "\(mac) answered, but refused the screen sharing connection. On the Mac, open System Settings ▸ General ▸ Sharing and turn on Screen Sharing.")
        case .cantReach: ("Can't reach \(mac) directly", "Screen sharing goes straight from this device to the Mac: be on the same Wi-Fi, or turn on Tailscale on both.")
        case .asleep: ("\(mac) may be asleep", "Neither sheepdog nor Screen Sharing answers. Wake the Mac, or let it wake for the network: System Settings ▸ Energy ▸ Wake for network access.")
        case .pictureBlocked: ("The picture can't reach this device", "\(mac) signed you in, but High Performance's picture, which travels over UDP ports 5900–5902, stopped getting through. Try again tries once more, and switches to Standard by itself (slower, no Mac sound, and people at the Mac can see the screen) if the picture still can't get through. For High Performance: on Wi-Fi, check the Mac's firewall; over Tailscale, the path must be direct, not relayed.")
        case .notAMac: ("This isn't a Mac's Screen Sharing", "Something answers on port 5900, but it isn't macOS Screen Sharing. Sheepdog shows Mac screens only.")
        case .turnedAway: ("\(mac) turned the connection away", "Screen Sharing answered, then refused before sign-in. On the Mac, open System Settings ▸ General ▸ Sharing ▸ Screen Sharing and allow your account, or All users.")
        case .noSafeSignIn: ("\(mac) didn't offer a safe sign-in", "Sheepdog signs in only with Apple's SRP, so your password is never sent in a form someone could read. \(mac) offered only older sign-ins, so Sheepdog stopped and sent nothing.")
        case .notProven: ("This might not be \(mac)", "The computer couldn't prove it knows your Mac password. Sheepdog stopped and sent nothing more. Check you are on your own network.")
        case .localNetworkOff: ("Sheepdog can't use the local network", "iOS has Local Network turned off for Sheepdog, so it can't reach a Mac on this Wi-Fi. Settings ▸ Privacy & Security ▸ Local Network ▸ Sheepdog.")
        case .stoppedHalfway: ("Screen sharing stopped halfway", "\(mac) answered, but didn't finish setting up the screen in time. If its display is asleep, wake the Mac, then try again. If it keeps happening, restart Screen Sharing on the Mac.")
        case .endedOnMac: ("\(mac) ended screen sharing", "Someone at the Mac stopped sharing, the account logged out, or the Mac restarted.")
        }
    }
}

extension ScreenSessionMachine {
    /// Board 14 c: back after more than 60 s, the session ended; `unlock`
    /// (Face ID, Touch ID or the passcode) first, then the screen comes back.
    public static func backAfter(_ seconds: TimeInterval, computer: String, unlock: String) -> (title: String, message: String) {
        let minutes = max(1, Int((seconds / 60).rounded()))
        return ("Connecting to \(computer) again",
                "You were away for \(minutes) minute\(minutes == 1 ? "" : "s"), so the session ended. \(unlock) first, then the screen comes back.")
    }
}
