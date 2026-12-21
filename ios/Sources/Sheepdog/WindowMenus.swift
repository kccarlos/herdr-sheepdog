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
        case takeOver, copy, files, changes, resetTextSize, showScreen
        case shell(cwd: String)
        case action(AgentWindowAction)
        case switchTo(String)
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
    var working: Bool
    /// Show screen: the Mac the agent runs on (`ScreenEntry.showScreenTarget`).
    var showScreen = false
    var others: [Other]
    /// iPad's Open in New Window (fixed for a pane's life).
    var extra: AnyView?
    var perform: (Item) -> Void

    static func == (a: Self, b: Self) -> Bool {
        a.style == b.style && a.observing == b.observing && a.shellCwd == b.shellCwd
            && a.canResetTextSize == b.canResetTextSize && a.actionsAvailable == b.actionsAvailable
            && a.filesAvailable == b.filesAvailable && a.changesAvailable == b.changesAvailable
            && a.working == b.working && a.showScreen == b.showScreen && a.others == b.others && (a.extra == nil) == (b.extra == nil)
    }

    var body: some View {
        #if DEBUG
        let _ = RenderProbe.hit("menu.agent")
        #endif
        switch style {
        case .toolbar:
            // No `extra` here: only a pane has one (`pane?.extraMenu`), and a pane uses `.pane`.
            BarMenuButton(entries: entries, identifier: "agentScreen.menu", perform: perform)
        case .pane:
            Menu {
                if let extra { extra }
                MenuEntries(entries: entries, perform: perform)
            } label: {
                Image(systemName: "ellipsis")
                    .font(.system(size: 17, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                    .frame(width: 44, height: 44)
                    .contentShape(Circle())
                    .hoverEffect()
            }
            .accessibilityLabel("Agent actions")
            .accessibilityIdentifier("agentScreen.menu")
        }
    }

    /// What the menu shows, top to bottom.
    var entries: [MenuEntry<Item>] {
        var entries: [MenuEntry<Item>] = []
        if observing { entries.append(.button(.takeOver, title: "Take over", image: "hand.raised", id: "agentScreen.menu.takeover")) }
        entries.append(.button(.copy, title: "Copy screen", image: "doc.on.doc", id: "agentScreen.menu.copy"))
        if filesAvailable { entries.append(.button(.files, title: "Files", image: "folder", id: "agentScreen.menu.files")) }
        if changesAvailable { entries.append(.button(.changes, title: "Changes", image: "plusminus", id: "agentScreen.menu.changes")) }
        if let shellCwd {
            entries.append(.button(.shell(cwd: shellCwd), title: "Open shell here", image: "apple.terminal", id: "agentScreen.menu.shell"))
        }
        if showScreen { entries.append(.button(.showScreen, title: "Show screen", image: "display", id: "agentScreen.menu.showScreen")) }
        entries.append(.button(.resetTextSize, title: "Reset text size", image: "textformat.size", id: "agentScreen.menu.textSize",
                               enabled: canResetTextSize))
        if actionsAvailable {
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
        return entries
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
        BarMenuButton(entries: entries, identifier: "shell.menu", perform: perform)
    }
}

/// One item of a window's ⋯ menu as a value, so the same list draws in
/// SwiftUI (an iPad pane, `MenuEntries`) and in UIKit (the iPhone's
/// navigation bar, `BarMenuButton`).
indirect enum MenuEntry<Item: Equatable>: Equatable {
    case button(Item, title: String, image: String?, id: String? = nil, enabled: Bool = true, destructive: Bool = false)
    case divider
    case submenu(title: String, image: String, [MenuEntry])
}

/// The entries as SwiftUI menu items.
struct MenuEntries<Item: Equatable>: View {
    let entries: [MenuEntry<Item>]
    let perform: (Item) -> Void

    var body: some View {
        ForEach(entries.indices, id: \.self) { index in
            switch entries[index] {
            case let .button(item, title, image, id, enabled, destructive):
                Button(role: destructive ? .destructive : nil) { perform(item) } label: {
                    if let image { Label(title, systemImage: image) } else { Text(title) }
                }
                    .disabled(!enabled)
                    .accessibilityIdentifier(id ?? "")
            case .divider:
                Divider()
            case let .submenu(title, image, children):
                Menu { MenuEntries(entries: children, perform: perform) } label: { Label(title, systemImage: image) }
            }
        }
    }
}

/// A bar button with a menu: the ⋯ of a window in the iPhone's navigation
/// bar, the Spaces "+" (iPhone and iPad) and an iPad pane's split. SwiftUI
/// refreshes an open toolbar `Menu` (`updateVisibleMenu`) on every update
/// of the screen around it, though nothing in it changed, and each refresh
/// dims the open menu's text; a session announcement is enough. This
/// button's UIMenu is set only when its entries change.
struct BarMenuButton<Item: Equatable>: UIViewRepresentable {
    let entries: [MenuEntry<Item>]
    let identifier: String
    var image = "ellipsis.circle"
    /// The button's VoiceOver label.
    var label = "More"
    /// The open menu's heading, if any.
    var title = ""
    /// The symbol's colour; the app's tint if nil.
    var tint: UIColor?
    /// A fixed symbol size, as the SwiftUI buttons beside it; else it follows the body text style.
    var pointSize: CGFloat?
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
        let button = UIButton(type: .system)
        button.setImage(UIImage(systemName: image), for: .normal)
        let symbol = pointSize.map { UIImage.SymbolConfiguration(pointSize: $0) } ?? UIImage.SymbolConfiguration(textStyle: .body)
        button.setPreferredSymbolConfiguration(symbol, forImageIn: .normal)
        button.showsMenuAsPrimaryAction = true
        button.isPointerInteractionEnabled = true  // the iPad pointer's hover, as a SwiftUI Menu had
        button.accessibilityIdentifier = identifier
        button.accessibilityLabel = label
        if let tint { button.tintColor = tint }
        return button
    }

    /// The symbol's own size, at least a 44 pt target: without it the bar
    /// gives the button all the width it has.
    func sizeThatFits(_ proposal: ProposedViewSize, uiView button: UIButton, context: Context) -> CGSize? {
        let size = button.intrinsicContentSize
        let side = max(44, size.width, size.height)
        return CGSize(width: side, height: side)
    }

    func updateUIView(_ button: UIButton, context: Context) {
        context.coordinator.update(button, entries: entries, title: title, perform: perform)
    }

    /// A divider starts a new inline section.
    static func elements(_ entries: [MenuEntry<Item>], _ perform: @escaping (Item) -> Void) -> [UIMenuElement] {
        var sections: [[UIMenuElement]] = [[]]
        for entry in entries {
            switch entry {
            case let .button(item, title, image, id, enabled, destructive):
                var attributes: UIMenuElement.Attributes = []
                if !enabled { attributes.insert(.disabled) }
                if destructive { attributes.insert(.destructive) }
                let action = UIAction(title: title, image: image.flatMap { UIImage(systemName: $0) }, attributes: attributes) { _ in perform(item) }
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

