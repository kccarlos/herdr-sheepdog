import SheepdogKit
import SwiftUI

/// An agent window as an iPad pane (canvas "AgentPane"): its header is
/// drawn in the pane, not in a navigation bar, so two panes each have one.
struct PaneChrome {
    /// Before the title: Show sidebar, when the sidebar is hidden.
    var leading: AnyView?
    /// The pane's ✕ (only when there are two).
    var onClose: (() -> Void)?
    /// "Show another agent beside this one": the agents it offers.
    var splitCandidates: [Agent] = []
    var onSplit: ((String) -> Void)?
    /// The focused pane of two: a 3 pt ink line on top.
    var focused = false
    /// Its keyboard shortcuts are on: the only pane, or the focused one of two.
    var takesKeys = true
    /// The window ended (closed, gone): what Back does.
    var onGone: () -> Void
    /// ⋯ ▸ Switch agent shows it in this pane.
    var onSwitch: ((String) -> Void)?
    /// The ⋯ menu's first item (Open in New Window, Close Window).
    var extraMenu: AgentWindowMenu.Extra?
    /// A tap or a key in this pane focuses it.
    var onInteract: (() -> Void)?
    /// Which of two panes (the closures act on it).
    var index = 0

    /// Of two panes the focused one has the keyboard, and a pane that is alone.
    static func takesKeys(_ index: Int, of count: Int, focused: Int) -> Bool { count < 2 || index == focused }

    /// Everything the pane's chrome shows or acts on, without the
    /// closures: the window re-renders only when this changes.
    struct Key: Equatable {
        var index: Int
        var focused: Bool
        var takesKeys: Bool
        var closable: Bool
        var splitCandidates: [AgentWindowMenu.Other]
        var hasLeading: Bool
        var hasExtraMenu: Bool
        var interactive: Bool
    }

    var key: Key {
        Key(
            index: index,
            focused: focused,
            takesKeys: takesKeys,
            closable: onClose != nil,
            splitCandidates: onSplit == nil ? [] : splitCandidates.inNameOrder.map { .init(paneID: $0.paneID, name: $0.alias, blocked: $0.state == .blocked) },
            hasLeading: leading != nil,
            hasExtraMenu: extraMenu != nil,
            interactive: onInteract != nil
        )
    }
}

/// What an agent window shows from the session, as values: the window's
/// content re-renders only when one of these changes, never because the
/// session changed something else (`AgentWindowView`).
struct AgentWindowInputs: Equatable {
    /// The agent as the app lists it now.
    var live: Agent
    var approval: ApprovalFlow.Card?
    /// Its place among all open questions, and the next of them; nil while it is the only one.
    var queue: QuestionQueue?
    /// Its question has just been answered here; the agent goes on in a moment.
    var justAnswered = false
    /// The question the voice is on.
    var voiceQuestionID: String?
    /// "Work Mac · webapp" under the name, several computers only.
    var computerLine: String?
    var shellShown: Bool
    var actionsAvailable: Bool
    /// ⋯ ▸ Files.
    var filesAvailable: Bool
    /// ⋯ ▸ Switch agent.
    var others: [AgentWindowMenu.Other]
    var handshake: ProtocolHandshake.State
    var pane: PaneChrome.Key?
    var coordinator: FactoryCoordinatorWindow?
    /// ⋯ ▸ Show screen: the Mac the agent runs on, nil for no item.
    var showScreen: String?
    /// ⋯ ▸ View as chat / View terminal.
    var chatOffered = false
    /// ⋯ ▸ Model and Effort.
    var picks: [AgentCommand] = []
    /// "Send when done" beside Send, while the agent works.
    var holdOffered = false
    /// ⋯ ▸ Background work, and its part of the bar over the chat.
    var runningOffered = false
    /// "Usage" on the card of a limit.
    var usageOffered = false
    /// "Talk to it" in the empty field; nil for none.
    var call: VoiceCallOffer?
    /// The agent's own computer, by its name.
    var computerName = ""
    /// Its computer cannot be used now.
    var offline: OfflineLine?
    /// When its list was last live.
    var listAsOf: Date?
    /// Nothing came from its computer yet: the agent is as it was last seen.
    var isKept = false
    /// The first seconds of an outage.
    var isReconnecting = false
    /// Keys, Stop and answers can go out.
    var isReachable: Bool { offline == nil && !isReconnecting && !isKept }
    /// Words that are sent wait for the connection, or behind those that wait already.
    var waits = false
    /// The messages that wait for it.
    var outbox = AgentOutbox()

    /// A fresh answer of the computer does not know the agent any more.
    var isClosed: Bool { outbox.situation.link == .online && !outbox.situation.isHere }
}
