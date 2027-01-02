import Foundation

/// What every status surface shows for one computer's link: the chip, the
/// Settings row, the inline copy where the data would be, Health, and
/// whether the data is live and the buttons work
/// (dev/design/0009-ios-state-architecture.md 3.2 "What the UI shows" and
/// 3.10). The chip, Settings, the Agents empty state and the sidebar all
/// render this one value, so they cannot disagree.
///
/// With one computer the copy has no names ("your computer"); with several
/// the caller passes the computer's name.
public struct LinkPresentation: Equatable, Sendable {
    public enum Action: Equatable, Sendable {
        case tryNow
        case tryAgain
        case useAnotherAddress
        case scan
    }

    public struct Inline: Equatable, Sendable {
        public var message: String
        public var actions: [Action]
    }

    /// How the data on screen is shown.
    public enum DataStyle: Equatable, Sendable {
        case live
        /// The last data, shown normally (a blip, or connecting).
        case lastKnown
        /// The last data, dimmed, "as of" the last time anything succeeded.
        case dimmed(asOf: String?)
        /// Nothing to show: the credentials are gone.
        case cleared
    }

    /// Whether a control works, and the hint when it does not.
    public enum Availability: Equatable, Sendable {
        case enabled
        case disabled(String)
        case hidden
    }

    /// A colour name, kept as a word so SheepdogKit stays free of UIKit and
    /// SwiftUI; the app maps it to a `Color`.
    public enum Tint: Equatable, Sendable {
        case green, amber, red, grey
    }

    public var chip: String
    /// The computer cannot be reached now (offline, no network, not
    /// verified, refused, incompatible): the voice capsule says offline and
    /// its orb retries, instead of offering to start the voice.
    public var computerUnreachable: Bool
    public var tint: Tint
    /// A spinner belongs next to the chip's word.
    public var isBusy: Bool
    /// The status without the computer's name: Settings ▸ Computers' row
    /// for this computer, which shows the name beside it.
    public var status: String
    /// Settings ▸ Connection, and another computer's row: `status`, after
    /// the computer's name once a second computer is paired.
    public var statusLine: String
    public var inline: Inline?
    /// Health only (a degraded link still shows Connected).
    public var health: String?
    public var data: DataStyle
    /// Answer buttons on questions.
    public var answers: Availability
    /// The composer's Send.
    public var composer: Availability

    public static let reconnectToAnswer = "Reconnect to answer"
    public static let reconnectToSend = "Reconnect to send"

    /// - Parameters:
    ///   - name: the computer's name once a second computer is paired; nil
    ///     with one computer.
    ///   - voiceOn: the voice runs on this computer (Settings says
    ///     "Talking here").
    ///   - time: formats a moment as a short time ("9:12").
    public init(_ link: ComputerLink, name: String? = nil, voiceOn: Bool = false, time: (Date) -> String = LinkPresentation.shortTime) {
        let computer = name ?? "your computer"
        let lastSeen = link.lastSeen.map(time)
        let dimmed = DataStyle.dimmed(asOf: lastSeen)

        func offlineInline() -> Inline {
            var message = "Can't reach \(computer)."
            if let lastSeen { message += " Last seen \(lastSeen)." }
            message += " Is it awake with sheepdog running (`sheepdog status`), and is this phone on a network that reaches it?"
            return Inline(message: message, actions: [.tryNow])
        }

        health = nil
        inline = nil
        switch link.state {
        case .idle:
            chip = "Not connected"
            tint = .grey
            isBusy = false
            data = .lastKnown
            answers = .disabled(Self.reconnectToAnswer)
            composer = .disabled(Self.reconnectToSend)
            statusLine = chip
        case let .connecting(_, outage):
            if let outage, outage.long {
                chip = "Offline"
                tint = .red
                inline = offlineInline()
                data = dimmed
                answers = .disabled(Self.reconnectToAnswer)
                composer = .disabled(Self.reconnectToSend)
                statusLine = "Offline since \(time(outage.since))"
            } else if outage != nil {
                chip = "Reconnecting…"
                tint = .amber
                data = .lastKnown
                answers = .enabled
                composer = .enabled
                statusLine = chip
            } else {
                chip = "Connecting…"
                tint = .amber
                data = .lastKnown
                // Never act on cached questions.
                answers = .disabled(chip)
                composer = .enabled
                statusLine = chip
            }
            isBusy = true
        case let .online(address, _):
            chip = "Connected"
            tint = .green
            isBusy = false
            data = .live
            answers = .enabled
            composer = .enabled
            statusLine = voiceOn ? "Talking here · \(address)" : chip
        case let .degraded(address, _, why):
            chip = "Connected"
            tint = .green
            isBusy = false
            health = why == .liveUpdates ? "Live updates are reconnecting" : "Replies are slow"
            data = .live
            answers = .enabled
            composer = .enabled
            statusLine = voiceOn ? "Talking here · \(address)" : chip
        case .waiting:
            chip = "Reconnecting…"
            tint = .amber
            isBusy = true
            data = .lastKnown
            answers = .enabled
            composer = .enabled
            statusLine = chip
        case let .offline(_, _, outage):
            chip = "Offline"
            tint = .red
            isBusy = false
            inline = offlineInline()
            data = dimmed
            answers = .disabled(Self.reconnectToAnswer)
            composer = .disabled(Self.reconnectToSend)
            statusLine = "Offline since \(time(outage.since))"
        case .noNetwork:
            chip = "No network"
            tint = .grey
            isBusy = false
            inline = Inline(message: "This phone is offline. Sheepdog reconnects when the network is back.", actions: [])
            data = dimmed
            answers = .disabled(Self.reconnectToAnswer)
            composer = .disabled(Self.reconnectToSend)
            statusLine = chip
        case .untrustedAnswer:
            chip = "Not verified"
            tint = .red
            isBusy = false
            inline = Inline(message: "Something on this network answered instead of \(computer), so Sheepdog didn't connect.", actions: [.tryAgain, .useAnotherAddress])
            data = dimmed
            answers = .hidden
            composer = .disabled(Self.reconnectToSend)
            statusLine = chip
        case let .refused(problem):
            chip = "Scan again"
            tint = .red
            isBusy = false
            inline = Inline(message: problem.message, actions: [.scan])
            data = .cleared
            answers = .hidden
            composer = .disabled(Self.reconnectToSend)
            statusLine = chip
        case let .incompatible(message):
            chip = "Update needed"
            tint = .red
            isBusy = false
            inline = Inline(message: message, actions: [])
            data = .lastKnown
            answers = .disabled(Self.reconnectToAnswer)
            composer = .disabled(Self.reconnectToSend)
            statusLine = chip
        }
        status = statusLine
        computerUnreachable = link.state.isUnreachable
        if let name { statusLine = "\(name) · \(statusLine)" }
    }

    /// "9:12" in the user's locale.
    public static func shortTime(_ date: Date) -> String {
        date.appFormatted(date: .omitted, time: .shortened)
    }
}

/// The line over a page while its computer cannot be used: one for a list, a chat and the sidebar. Nil
/// while it can, and in the first 30 s of an outage, which the title says ("Reconnecting…").
public struct OfflineLine: Equatable, Sendable {
    /// "Offline", "This phone is offline", or the link's own sentence.
    public var words: String
    public var actions: [LinkPresentation.Action]
    /// The time of what is shown stands behind the words.
    public var hasTime = true
    /// The kept chat and list are not to be seen: the computer turned this phone down.
    public var hidesKept = false

    public init?(_ link: ComputerLink, name: String?) {
        switch link.state {
        case .offline:
            (words, actions) = ("Offline", [.tryNow])
        case let .connecting(_, outage) where outage?.long == true:
            (words, actions) = ("Offline", [.tryNow])
        case .noNetwork:
            (words, actions) = ("This phone is offline", [])
        case .untrustedAnswer, .incompatible, .refused:
            let inline = LinkPresentation(link, name: name).inline
            (words, actions, hasTime) = (inline?.message ?? "Offline", inline?.actions ?? [], false)
            if case .refused = link.state { hidesKept = true }
        case .idle, .connecting, .online, .degraded, .waiting:
            return nil
        }
    }

    /// - Parameter asOf: when what the page shows was last live; nil with nothing kept for it.
    public func text(asOf: Date?, now: Date = Date(), calendar: Calendar = .current) -> String {
        guard hasTime, let asOf else { return words }
        return "\(words) · as of \(Self.time(asOf, now: now, calendar: calendar))"
    }

    /// An outage in its first 30 s.
    public static func isReconnecting(_ link: ComputerLink) -> Bool {
        switch link.state {
        case .waiting: true
        case let .connecting(_, outage): outage.map { !$0.long } ?? false
        default: false
        }
    }

    /// "14:32", on another day "Dec 30, 14:32", as the phone writes them.
    public static func time(_ date: Date, now: Date, calendar: Calendar = .current, locale: Locale = .app()) -> String {
        var style = Date.FormatStyle(date: .omitted, time: .shortened, locale: locale, calendar: calendar, timeZone: calendar.timeZone)
        if !calendar.isDate(date, inSameDayAs: now) { style = style.month(.abbreviated).day() }
        return date.formatted(style)
    }
}

extension OutboxSituation.Link {
    /// A computer's, read from its link.
    public init(_ link: ComputerLink) {
        switch link.state {
        case .online, .degraded: self = .online
        case .untrustedAnswer, .incompatible, .refused: self = .shut
        case .idle, .connecting, .waiting, .offline, .noNetwork: self = .away
        }
    }
}
