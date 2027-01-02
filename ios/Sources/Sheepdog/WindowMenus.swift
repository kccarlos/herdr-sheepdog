import SheepdogKit
import SwiftUI
import UIKit

/// The agent window's ⋯ menu, built from plain values only.
///
/// The window re-renders on every screen push (`AgentWindowController`) and
/// on every change of the session; a menu built there had its items rebuilt
/// each time, and an open menu flickered. As an `Equatable` view (closures
/// left out of `==`), it re-renders only when what it shows changes. In the
/// iPhone's navigation bar it is a UIKit button (`BarMenuButton`): SwiftUI
/// refreshes an open toolbar `Menu` on every update around it, which dims it.
struct AgentWindowMenu: View, Equatable {
    enum Item: Equatable {
        case takeOver, copy, files, changes, background, resetTextSize, showScreen
        case shell(cwd: String)
        case action(AgentWindowAction)
        case switchTo(String)
        case carrier(String)
        case view(AgentWindowMode)
        case find
        /// A pick of Model or Effort: words to type to the agent.
        case line(String)
        case putAway, bringBack
        case later(LaterTime)
        case extra
    }

    /// iPad's Open in New Window, or a window's Close Window: an item the
    /// pane's chrome adds first (its action is left out of `==`).
    struct Extra: Equatable {
        var title: String
        var image: String
        var id: String
        var perform: () -> Void

        static func == (a: Self, b: Self) -> Bool { a.title == b.title && a.image == b.image && a.id == b.id }
    }

    struct Other: Equatable {
        var paneID: String
        var name: String
        var blocked: Bool
    }

    /// The iPhone's navigation bar, or an iPad pane's header.
    enum Style: Equatable { case toolbar, pane }

    var style: Style
    var observing: Bool
    /// Open shell here: the agent's folder, when the shell is offered.
    var shellCwd: String?
    var canResetTextSize: Bool
    var actionsAvailable: Bool
    /// The daemon lists feature `files`.
    var filesAvailable: Bool
    var changesAvailable = true
    /// Background work: the computer says what its agents started, and how much of it runs now.
    var hasBackground = false
    var backgroundLine: String?
    var working: Bool
    /// Show screen: the Mac the agent runs on (`ScreenEntry.showScreenTarget`).
    var showScreen = false
    /// The window shows the agent's chat, not its terminal; nil when the agent has no chat.
    var showsChat: Bool?
    /// The chat has something to look through.
    var canFind = false
    /// A session without a terminal of its own, and the agent whose terminal carries it.
    var viewOnly = false
    var terminal: String?
    var others: [Other]
    /// The commands the computer marks for this menu (`AgentCommand.menu`).
    var picks: [AgentCommand] = []
    /// Words can be typed now.
    var canType = true
    /// What can be done with its row in the list (`Agent.rowMove`), and whether it was moved.
    var rowMove: RowMove?
    var isMoved = false
    var laterTimes: [LaterTime.Kind] = []
    /// The pane's extra item (fixed for a pane's life).
    var extra: Extra?
    var perform: (Item) -> Void

    static func == (a: Self, b: Self) -> Bool {
        a.style == b.style && a.observing == b.observing && a.shellCwd == b.shellCwd
            && a.canResetTextSize == b.canResetTextSize && a.actionsAvailable == b.actionsAvailable
            && a.filesAvailable == b.filesAvailable && a.changesAvailable == b.changesAvailable
            && a.working == b.working && a.showScreen == b.showScreen && a.showsChat == b.showsChat && a.viewOnly == b.viewOnly && a.terminal == b.terminal && a.others == b.others && a.extra == b.extra && a.picks == b.picks && a.canType == b.canType
            && a.hasBackground == b.hasBackground && a.backgroundLine == b.backgroundLine && a.rowMove == b.rowMove && a.isMoved == b.isMoved && a.canFind == b.canFind && a.laterTimes == b.laterTimes
    }

    var body: some View {
        #if DEBUG
        let _ = RenderProbe.hit("menu.agent")
        #endif
        switch style {
        case .toolbar:
            // No `extra` here: only a pane has one (`pane?.extraMenu`), and a pane uses `.pane`.
            BarMenuButton(entries: entries, identifier: "agentScreen.menu", image: "ellipsis", pointSize: 17, weight: .semibold, perform: perform)
        case .pane:
            BarMenuButton(entries: entries, identifier: "agentScreen.menu", image: "ellipsis", label: "Agent actions",
                          tint: UIColor(named: "Ink"), pointSize: 17, weight: .semibold, perform: perform)
        }
    }

    /// What the menu shows, top to bottom.
    var entries: [MenuEntry<Item>] {
        var entries: [MenuEntry<Item>] = []
        if let extra { entries.append(.button(.extra, title: extra.title, image: extra.image, id: extra.id)) }
        if observing { entries.append(.button(.takeOver, title: "Take over", image: "hand.raised", id: "agentScreen.menu.takeover")) }
        if viewOnly {
            if let terminal {
                entries.append(.button(.carrier(terminal), title: "Open the terminal it runs in", image: "terminal", id: "agentScreen.menu.carrier"))
            }
        } else if showsChat == true {
            entries.append(.button(.view(.terminal), title: "View terminal", image: "terminal", id: "agentScreen.menu.viewTerminal"))
        } else if showsChat == false {
            entries.append(.button(.view(.chat), title: "View as chat", image: "bubble.left.and.bubble.right", id: "agentScreen.menu.viewChat"))
        }
        if canFind { entries.append(.button(.find, title: "Find in chat", image: "magnifyingglass", id: "agentScreen.menu.find")) }
        // What acts on the terminal is not offered while the chat covers it.
        let overTerminal = showsChat != true && !viewOnly
        if overTerminal { entries.append(.button(.copy, title: "Copy screen", image: "doc.on.doc", id: "agentScreen.menu.copy")) }
        if filesAvailable { entries.append(.button(.files, title: "Files", image: "folder", id: "agentScreen.menu.files")) }
        if changesAvailable { entries.append(.button(.changes, title: "Changes", image: "plusminus", id: "agentScreen.menu.changes")) }
        if hasBackground, !viewOnly {
            entries.append(.button(.background, title: BackgroundWords.title, image: "square.stack.3d.up", id: "agentScreen.menu.background", subtitle: backgroundLine))
        }
        if let shellCwd {
            entries.append(.button(.shell(cwd: shellCwd), title: "Open shell here", image: "apple.terminal", id: "agentScreen.menu.shell"))
        }
        if showScreen { entries.append(.button(.showScreen, title: "Show screen", image: "display", id: "agentScreen.menu.showScreen")) }
        if overTerminal {
            entries.append(.button(.resetTextSize, title: "Reset text size", image: "textformat.size", id: "agentScreen.menu.textSize",
                                   enabled: canResetTextSize))
        }
        if !viewOnly {
            for command in picks {
                guard let heading = command.menu, let args = command.args else { continue }
                var choices = args.map { arg in
                    MenuEntry<Item>.button(.line("\(command.name) \(arg)"), title: arg, image: nil,
                                           id: "agentScreen.menu\(command.name).\(arg)", enabled: canType)
                }
                // What a pick changes, said where it is picked.
                if let about = command.about {
                    choices.insert(.button(.line(""), title: about, image: nil, enabled: false), at: 0)
                }
                entries.append(.submenu(title: heading, image: command.name == "/model" ? "cpu" : "speedometer", choices))
            }
        }
        if actionsAvailable, !viewOnly {
            entries += [
                .button(.action(.rename), title: "Rename", image: "pencil", id: "agentScreen.menu.rename"),
                .divider,
                .button(.action(.stop), title: "Stop current turn", image: "stop.circle", id: "agentScreen.menu.stop", enabled: working),
                .button(.action(.close), title: "Close agent", image: "xmark.circle", id: "agentScreen.menu.close", destructive: true),
            ]
        }
        if !others.isEmpty {
            entries.append(.submenu(title: "Switch agent", image: "rectangle.stack", others.map {
                .button(.switchTo($0.paneID), title: $0.name, image: $0.blocked ? "hand.raised.fill" : "terminal")
            }))
        }
        entries += rowEntries
        return entries
    }
}

extension AgentWindowMenu {
    /// Last, after a line: Later with its times, Put away, or Bring back. They move its row in the list, never the agent.
    private var rowEntries: [MenuEntry<Item>] {
        if isMoved { return [.divider, .button(.bringBack, title: LaterWords.bringBack, image: "arrow.uturn.backward", id: "agentScreen.menu.bringBack")] }
        switch rowMove {
        case .putAway?: return [.divider, .button(.putAway, title: LaterWords.putAway, image: "tray", id: "agentScreen.menu.putAway")]
        case .later?:
            return [.divider, .submenu(title: LaterWords.later, image: "clock", LaterTime.choices(from: Date()).filter { laterTimes.contains($0.kind) }.map { time in
                // "In 1 hour" counts from the tap, so it names no time.
                .button(.later(time), title: time.title, image: nil, id: "agentScreen.menu.later.\(time.id)",
                        subtitle: time.kind == .hour ? nil : time.until.appFormatted(date: .omitted, time: .shortened))
            })]
        case nil: return []
        }
    }
}

/// The shell window's ⋯ menu, from plain values for the same reason as
/// `AgentWindowMenu`.
struct ShellWindowMenu: View, Equatable {
    enum Item { case copy, resetTextSize, close }

    var canResetTextSize: Bool
    var canClose: Bool
    var perform: (Item) -> Void

    static func == (a: Self, b: Self) -> Bool {
        a.canResetTextSize == b.canResetTextSize && a.canClose == b.canClose
    }

    var entries: [MenuEntry<Item>] {
        [
            .button(.copy, title: "Copy screen", image: "doc.on.doc", id: "shell.menu.copy"),
            .button(.resetTextSize, title: "Reset text size", image: "textformat.size", enabled: canResetTextSize),
            .divider,
            .button(.close, title: "Close shell", image: "xmark.circle", id: "shell.menu.close", enabled: canClose, destructive: true),
        ]
    }

    var body: some View {
        BarMenuButton(entries: entries, identifier: "shell.menu", image: "ellipsis", pointSize: 17, weight: .semibold, perform: perform)
    }
}

/// One item of a `BarMenuButton`'s menu as a value: the menu is set again
/// only when the list changes.
indirect enum MenuEntry<Item: Equatable>: Equatable {
    case button(Item, title: String, image: String?, id: String? = nil, enabled: Bool = true, destructive: Bool = false, subtitle: String? = nil,
                spoken: String? = nil)
    /// One of several, with a tick at the chosen one.
    case choice(Item, title: String, subtitle: String? = nil, chosen: Bool, enabled: Bool = true, id: String? = nil)
    case divider
    case submenu(title: String, image: String, [MenuEntry])
}

private final class MenuButton: UIButton {
    var opensAtEnd = false

    override func menuAttachmentPoint(for configuration: UIContextMenuConfiguration) -> CGPoint {
        guard opensAtEnd else { return super.menuAttachmentPoint(for: configuration) }
        return CGPoint(x: effectiveUserInterfaceLayoutDirection == .rightToLeft ? bounds.minX : bounds.maxX, y: bounds.maxY)
    }
}

/// A bar button with a menu: the main screen's + and ⋯, the voice capsule, the ⋯ of a window
/// (iPhone's navigation bar, iPad pane), the Spaces "+" and an iPad pane's split. SwiftUI
/// refreshes an open toolbar `Menu` (`updateVisibleMenu`) on every update
/// of the screen around it, though nothing in it changed, and each refresh
/// dims the open menu's text; a session announcement is enough. This
/// button's UIMenu is set only when its entries change.
///
/// With no `image` it is a clear button that fills the view it overlays:
/// the voice capsule's name and status stay SwiftUI text under it.
struct BarMenuButton<Item: Equatable>: UIViewRepresentable {
    let entries: [MenuEntry<Item>]
    let identifier: String
    var image: String? = "ellipsis.circle"
    /// The button's VoiceOver label.
    var label = "More"
    var hint: String?
    /// The open menu's heading, if any.
    var title = ""
    /// The symbol's colour: ink, never the app's tint, which means that an agent needs the user.
    var tint = UIColor(named: "Ink")
    /// A fixed symbol size, as the SwiftUI buttons beside it; else it follows the body text style.
    var pointSize: CGFloat?
    var weight: UIImage.SymbolWeight = .regular
    var order: UIContextMenuConfiguration.ElementOrder = .automatic
    /// The menu opens at the end of a wide row, by the value that it changes.
    var opensAtEnd = false
    let perform: (Item) -> Void

    final class Coordinator {
        var entries: [MenuEntry<Item>]?
        var title: String?
        var perform: (Item) -> Void = { _ in }

        /// Sets the button's menu only when the items changed: setting it
        /// while the menu is open redraws it (`BarMenuButtonTests`).
        func update(_ button: UIButton, entries: [MenuEntry<Item>], title: String = "", perform: @escaping (Item) -> Void) {
            self.perform = perform
            guard self.entries != entries || self.title != title else { return }
            self.entries = entries
            self.title = title
            button.menu = UIMenu(title: title, children: BarMenuButton.elements(entries) { [weak self] in self?.perform($0) })
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeUIView(context: Context) -> UIButton {
        let button = MenuButton(type: .system)
        button.opensAtEnd = opensAtEnd
        button.setImage(image.flatMap { UIImage(systemName: $0) }, for: .normal)
        let symbol = pointSize.map { UIImage.SymbolConfiguration(pointSize: $0, weight: weight) } ?? UIImage.SymbolConfiguration(textStyle: .body)
        button.setPreferredSymbolConfiguration(symbol, forImageIn: .normal)
        button.showsMenuAsPrimaryAction = true
        button.preferredMenuElementOrder = order
        button.isPointerInteractionEnabled = true  // the iPad pointer's hover, as a SwiftUI Menu had
        button.accessibilityIdentifier = identifier
        button.accessibilityHint = hint
        if let tint { button.tintColor = tint }
        return button
    }

    /// The symbol's own size, at least a 44 pt target: without it the bar
    /// gives the button all the width it has. A clear button takes it all.
    func sizeThatFits(_ proposal: ProposedViewSize, uiView button: UIButton, context: Context) -> CGSize? {
        if image == nil { return proposal.replacingUnspecifiedDimensions() }
        let size = button.intrinsicContentSize
        let side = max(44, size.width, size.height)
        return CGSize(width: side, height: side)
    }

    func updateUIView(_ button: UIButton, context: Context) {
        if button.accessibilityLabel != label { button.accessibilityLabel = label } // the voice's name can change
        if button.accessibilityHint != hint { button.accessibilityHint = hint }
        if button.isEnabled != context.environment.isEnabled { button.isEnabled = context.environment.isEnabled }
        context.coordinator.update(button, entries: entries, title: title, perform: perform)
    }

    /// A divider starts a new inline section.
    static func elements(_ entries: [MenuEntry<Item>], _ perform: @escaping (Item) -> Void) -> [UIMenuElement] {
        var sections: [[UIMenuElement]] = [[]]
        for entry in entries {
            switch entry {
            case let .button(item, title, image, id, enabled, destructive, subtitle, spoken):
                var attributes: UIMenuElement.Attributes = []
                if !enabled { attributes.insert(.disabled) }
                if destructive { attributes.insert(.destructive) }
                let action = UIAction(title: title, image: image.flatMap { UIImage(systemName: $0) }, attributes: attributes) { _ in perform(item) }
                action.accessibilityIdentifier = id
                action.subtitle = subtitle
                action.accessibilityLabel = spoken
                sections[sections.count - 1].append(action)
            case let .choice(item, title, subtitle, chosen, enabled, id):
                let action = UIAction(title: title, subtitle: subtitle, attributes: enabled ? [] : .disabled, state: chosen ? .on : .off) { _ in perform(item) }
                action.accessibilityIdentifier = id
                sections[sections.count - 1].append(action)
            case .divider:
                sections.append([])
            case let .submenu(title, image, children):
                sections[sections.count - 1].append(UIMenu(title: title, image: UIImage(systemName: image), children: elements(children, perform)))
            }
        }
        return sections.count == 1 ? sections[0] : sections.map { UIMenu(options: .displayInline, children: $0) }
    }
}

