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
    private let device: @MainActor (_ computer: String) -> String?
    private let allowed: @MainActor () -> Bool
    private let send: @MainActor (_ computer: String, BannerCall) async throws -> Void
    private var toldStart: (computer: String, device: String?, token: String)?
    private var toldBanner: (computer: String, device: String?, call: BannerCall)?
    /// The computers that may have the start token, on disk: one that was
    /// off when the app left it is told later.
    private var holders: Set<String> {
        get { Set(defaults.stringArray(forKey: "push.bannerHolders") ?? []) }
        set { defaults.set(newValue.sorted(), forKey: "push.bannerHolders") }
    }
    private let defaults: UserDefaults
    private var rounds = 0
    /// The last round; the next waits for it (tests await it).
    private(set) var telling: Task<Void, Never>?

    /// `computer`: the current one, nil when none is paired. `device`: this
    /// phone's id there; paired again it is another, which the computer
    /// knows no token of. `allowed`: the user wants a banner when an agent
    /// waits. `send` throws unless the computer took the call.
    public init(computer: @escaping @MainActor () -> String?,
                device: @escaping @MainActor (_ computer: String) -> String? = { _ in nil }, allowed: @escaping @MainActor () -> Bool,
                defaults: UserDefaults = .standard,
                send: @escaping @MainActor (_ computer: String, BannerCall) async throws -> Void) {
        self.computer = computer
        self.device = device
        self.allowed = allowed
        self.defaults = defaults
        self.send = send
    }

    /// Something may be different: the current computer, the setting, a
    /// token, or whether the computer answers.
    public func changed() {
        let previous = telling
        rounds += 1
        let round = rounds
        // iOS may have woken the app only to hand it a token.
        let done = ActionRunner.background?.begin("sheepdog banner")
        telling = Task {
            await previous?.value
            await tell(round)
            done?()
        }
    }

    private func tell(_ round: Int) async {
        let current = computer(), device = current.flatMap(self.device)
        if let last = toldBanner, last.computer != current || banner == nil {
            try? await send(last.computer, .noBanner)
            toldBanner = nil
        }
        if let current, let banner {
            let call = BannerCall.banner(token: banner.token, waitingOnly: banner.waitingOnly)
            if toldBanner?.call != call || toldBanner?.device != device, await sent(call, to: current) { toldBanner = (current, device, call) }
        }
        let holder = allowed() ? current : nil
        if let holder, let startToken, toldStart?.computer != holder || toldStart?.device != device || toldStart?.token != startToken {
            holders.insert(holder)
            if await sent(.allowStart(token: startToken), to: holder) { toldStart = (holder, device, startToken) }
        }
        // Last, and not while something newer waits: a computer that is off
        // takes its time to fail.
        for other in holders where other != holder {
            guard round == rounds else { return }
            // Before the answer, which can get lost.
            if toldStart?.computer == other { toldStart = nil }
            if await sent(.forbidStart, to: other) { holders.remove(other) }
        }
    }

    private func sent(_ call: BannerCall, to computer: String) async -> Bool {
        do { try await send(computer, call) } catch { return false }
        return true
    }
}
