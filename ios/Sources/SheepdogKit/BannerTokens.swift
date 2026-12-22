import Foundation

/// What a computer is told about the Lock Screen banner's push tokens
/// (dev/reference/push.md "Live Activity updates").
public enum BannerCall: Equatable, Sendable {
    /// Lets the computer start the banner while the app is closed.
    case allowStart(token: String)
    case forbidStart
    /// The token of the banner that is up now. `waitingOnly`: no voice
    /// runs, so the computer also ends it when nobody waits any more.
    case banner(token: String, waitingOnly: Bool)
    case noBanner
}

/// Tells the current computer the banner's push tokens, one call at a time
/// and only what it does not know yet. What fails is sent again at the next
/// `changed()`: the app comes to the front, or the computer answers again.
@MainActor
public final class BannerTokens {
    /// iOS's push-to-start token; nil until it gives one.
    public var startToken: String? { didSet { changed() } }
    /// The banner that is up; nil: none.
    public var banner: (token: String, waitingOnly: Bool)? { didSet { changed() } }

    private let computer: @MainActor () -> String?
    private let allowed: @MainActor () -> Bool
    private let send: @MainActor (_ computer: String, BannerCall) async throws -> Void
    private var toldStart: (computer: String, call: BannerCall)?
    private var toldBanner: (computer: String, call: BannerCall)?
    /// The last round; the next waits for it (tests await it).
    private(set) var telling: Task<Void, Never>?

    /// `computer`: the current one, nil when none is paired. `allowed`: the
    /// user wants a banner when an agent waits.
    public init(computer: @escaping @MainActor () -> String?, allowed: @escaping @MainActor () -> Bool,
                send: @escaping @MainActor (_ computer: String, BannerCall) async throws -> Void) {
        self.computer = computer
        self.allowed = allowed
        self.send = send
    }

    /// Something may be different: the current computer, the setting, a
    /// token, or whether the computer answers.
    public func changed() {
        let previous = telling
        // iOS may have woken the app only to hand it a token.
        let done = ActionRunner.background?.begin("sheepdog banner")
        telling = Task {
            await previous?.value
            await tell()
            done?()
        }
    }

    private func tell() async {
        guard let computer = computer() else { return }
        if !allowed() {
            toldStart = await tell(.forbidStart, to: computer, told: toldStart, forget: .forbidStart)
        } else if let startToken {
            toldStart = await tell(.allowStart(token: startToken), to: computer, told: toldStart, forget: .forbidStart)
        }
        if let banner {
            toldBanner = await tell(.banner(token: banner.token, waitingOnly: banner.waitingOnly), to: computer, told: toldBanner, forget: .noBanner)
        } else if toldBanner != nil {
            toldBanner = await tell(.noBanner, to: computer, told: toldBanner, forget: .noBanner)
        }
    }

    private func tell(_ call: BannerCall, to computer: String, told: (computer: String, call: BannerCall)?, forget: BannerCall) async -> (computer: String, call: BannerCall)? {
        var told = told
        if let last = told, last.computer != computer {
            // The computer the app left must not push here any more.
            if last.call != forget { try? await send(last.computer, forget) }
            told = nil
        }
        if let told, told.call == call { return told }
        do {
            try await send(computer, call)
            return (computer, call)
        } catch {
            return told
        }
    }
}
