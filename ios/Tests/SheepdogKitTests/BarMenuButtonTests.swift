#if os(iOS)
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The window menus in the iPhone's navigation bar (`BarMenuButton`): the
/// UIKit menu keeps the items' states and ids, and is set again only when
/// the items change (setting it redraws an open menu, which dims it).
@MainActor
final class BarMenuButtonTests: XCTestCase {
    private func agentMenu(working: Bool) -> AgentWindowMenu {
        AgentWindowMenu(style: .toolbar, observing: false, shellCwd: nil, canResetTextSize: false, actionsAvailable: true,
                        filesAvailable: false, changesAvailable: false, working: working, showScreen: false,
                        others: [.init(paneID: "p2", name: "other", blocked: false)], extra: nil, perform: { _ in })
    }

    /// The inline sections, each as its actions' titles.
    private func sections(_ elements: [UIMenuElement]) -> [[String]] {
        elements.map { ($0 as? UIMenu)?.children.map(\.title) ?? [] }
    }

    private func action(_ elements: [UIMenuElement], _ title: String) -> UIAction? {
        for element in elements {
            if let action = element as? UIAction, action.title == title { return action }
            if let menu = element as? UIMenu, let found = action(menu.children, title) { return found }
        }
        return nil
    }

    func testTheAgentMenuKeepsStatesIdsAndSections() {
        let idle = BarMenuButton<AgentWindowMenu.Item>.elements(agentMenu(working: false).entries) { _ in }
        XCTAssertEqual(sections(idle), [["Copy screen", "Reset text size", "Rename"], ["Stop current turn", "Close agent", "Switch agent"]])
        XCTAssertEqual(action(idle, "Copy screen")?.accessibilityIdentifier, "agentScreen.menu.copy")
        XCTAssertEqual(action(idle, "Close agent")?.accessibilityIdentifier, "agentScreen.menu.close")
        XCTAssertTrue(action(idle, "Reset text size")?.attributes.contains(.disabled) == true)
        XCTAssertTrue(action(idle, "Stop current turn")?.attributes.contains(.disabled) == true, "Stop is off while the agent is idle")
        XCTAssertTrue(action(idle, "Close agent")?.attributes.contains(.destructive) == true)
        XCTAssertFalse(action(idle, "Rename")?.attributes.contains(.destructive) == true)
        XCTAssertNotNil(action(idle, "other"), "Switch agent lists the other agent")

        let busy = BarMenuButton<AgentWindowMenu.Item>.elements(agentMenu(working: true).entries) { _ in }
        XCTAssertFalse(action(busy, "Stop current turn")?.attributes.contains(.disabled) == true, "Stop is on while the agent works")
    }

    func testTheShellMenuKeepsStatesIdsAndSections() {
        let menu = ShellWindowMenu(canResetTextSize: true, canClose: false, perform: { _ in })
        let elements = BarMenuButton<ShellWindowMenu.Item>.elements(menu.entries) { _ in }
        XCTAssertEqual(sections(elements), [["Copy screen", "Reset text size"], ["Close shell"]])
        XCTAssertEqual(action(elements, "Copy screen")?.accessibilityIdentifier, "shell.menu.copy")
        XCTAssertEqual(action(elements, "Close shell")?.accessibilityIdentifier, "shell.menu.close")
        XCTAssertFalse(action(elements, "Reset text size")?.attributes.contains(.disabled) == true)
        XCTAssertTrue(action(elements, "Close shell")?.attributes.contains(.disabled) == true)
        XCTAssertTrue(action(elements, "Close shell")?.attributes.contains(.destructive) == true)
    }

    /// The menu follows a change (Stop turns on) and is left alone when
    /// nothing changed.
    func testTheMenuIsSetAgainOnlyWhenItsItemsChange() {
        let coordinator = BarMenuButton<AgentWindowMenu.Item>.Coordinator()
        let button = UIButton(type: .system)
        coordinator.update(button, entries: agentMenu(working: false).entries, perform: { _ in })
        let first = button.menu
        XCTAssertNotNil(first)
        coordinator.update(button, entries: agentMenu(working: false).entries, perform: { _ in })
        XCTAssertTrue(button.menu === first, "the same items leave the menu as it is")
        coordinator.update(button, entries: agentMenu(working: true).entries, perform: { _ in })
        XCTAssertFalse(button.menu === first, "a change sets a new menu")
        XCTAssertFalse(action(button.menu?.children ?? [], "Stop current turn")?.attributes.contains(.disabled) == true, "the new menu has Stop on")
    }

    /// The heading alone changing (the split menu's "Show beside <name>" on a
    /// rename) sets the menu again; the same heading leaves it.
    func testTheMenuIsSetAgainWhenOnlyItsHeadingChanges() {
        let coordinator = BarMenuButton<String>.Coordinator()
        let button = UIButton(type: .system)
        let entries: [MenuEntry<String>] = [.button("p2", title: "other", image: "terminal", id: "pane.split.other")]
        coordinator.update(button, entries: entries, title: "Show beside a", perform: { _ in })
        let first = button.menu
        coordinator.update(button, entries: entries, title: "Show beside a", perform: { _ in })
        XCTAssertTrue(button.menu === first, "the same heading leaves the menu as it is")
        coordinator.update(button, entries: entries, title: "Show beside b", perform: { _ in })
        XCTAssertFalse(button.menu === first, "a new heading sets a new menu")
        XCTAssertEqual(button.menu?.title, "Show beside b")
    }

    /// The main screen's + and ⋯ (iPhone and iPad): ids, order, the disabled
    /// items without the agent actions or the shell, and New shell's reason.
    func testTheNewAndMoreMenusKeepIdsStatesAndTheShellReason() {
        let on = SessionMenus.BarValue(actionsAvailable: true, shellShown: true)
        let off = SessionMenus.BarValue(actionsAvailable: false, shellShown: false, project: .off("Update Sheepdog there"))
        let new = BarMenuButton<SessionMenus.NewItem>.elements(SessionMenus.newEntries(on)) { _ in }
        XCTAssertEqual(new.map(\.title), ["New agent", "New project", "New factory project", "New shell"])
        XCTAssertEqual(new.compactMap { ($0 as? UIAction)?.accessibilityIdentifier }, ["new.agent", "new.project", "new.factoryProject", "new.shell"])
        XCTAssertFalse(new.contains { ($0 as? UIAction)?.attributes.contains(.disabled) == true })
        XCTAssertNil(action(new, "New shell")?.subtitle)
        let newOff = BarMenuButton<SessionMenus.NewItem>.elements(SessionMenus.newEntries(off)) { _ in }
        XCTAssertTrue(newOff.allSatisfy { ($0 as? UIAction)?.attributes.contains(.disabled) == true })
        XCTAssertEqual(action(newOff, "New shell")?.subtitle, "The shell is off on this computer.")
        XCTAssertEqual(action(newOff, "New project")?.subtitle, "Update Sheepdog there")

        // With several computers the sheets choose one, and say what it cannot do.
        let several = BarMenuButton<SessionMenus.NewItem>.elements(SessionMenus.newEntries(.init(actionsAvailable: false, shellShown: true, computerName: "Work Mac"))) { _ in }
        XCTAssertFalse(several.contains { ($0 as? UIAction)?.attributes.contains(.disabled) == true })
        XCTAssertEqual(action(several, "New shell")?.subtitle, "On Work Mac")
        let demo = SessionMenus.newEntries(.init(actionsAvailable: true, shellShown: true, project: .hidden))
        XCTAssertEqual(BarMenuButton<SessionMenus.NewItem>.elements(demo) { _ in }.map(\.title), ["New agent", "New factory project", "New shell"])

        let more = BarMenuButton<SessionMenus.MoreItem>.elements(SessionMenus.moreEntries(off)) { _ in }
        XCTAssertEqual(more.map(\.title), ["Spaces", "Settings"])
        XCTAssertEqual(more.compactMap { ($0 as? UIAction)?.accessibilityIdentifier }, ["toolbar.spaces", "toolbar.settings"])
        let withUsage = SessionMenus.moreEntries(.init(actionsAvailable: true, shellShown: true, usageShown: true))
        XCTAssertEqual(BarMenuButton<SessionMenus.MoreItem>.elements(withUsage) { _ in }.map(\.title), ["Spaces", "Usage", "Settings"])
        XCTAssertTrue(action(more, "Spaces")?.attributes.contains(.disabled) == true, "Spaces needs the agent actions")
        XCTAssertFalse(action(more, "Settings")?.attributes.contains(.disabled) == true, "Settings is always there")
    }

    /// An iPad pane's ⋯: Open in New Window first, and another extra item
    /// differs (`==`), so the menu is rebuilt.
    func testThePaneMenuPutsItsExtraItemFirst() {
        var menu = agentMenu(working: false)
        menu.extra = .init(title: "Open in New Window", image: "macwindow.badge.plus", id: "agentScreen.menu.newWindow") {}
        let elements = BarMenuButton<AgentWindowMenu.Item>.elements(menu.entries) { _ in }
        XCTAssertEqual(sections(elements).first?.first, "Open in New Window")
        XCTAssertEqual(action(elements, "Open in New Window")?.accessibilityIdentifier, "agentScreen.menu.newWindow")
        var other = menu
        other.extra = .init(title: "Close Window", image: "xmark.rectangle", id: "agentWindow.closeWindow") {}
        XCTAssertFalse(menu == other, "the extra item is part of what the menu shows")
    }

    /// Spaces' + menu: the folders, then the folder picker, under its heading.
    func testTheSpacesMenuListsTheFoldersUnderItsHeading() {
        let folders = [SpacesView.Folder(name: "website", path: "/src/website", git: true)]
        let coordinator = BarMenuButton<SpacesSheet.NewSpaceItem>.Coordinator()
        let button = UIButton(type: .system)
        coordinator.update(button, entries: SpacesSheet.newSpaceEntries(folders), title: "New space in", perform: { _ in })
        XCTAssertEqual(button.menu?.title, "New space in")
        XCTAssertEqual(button.menu?.children.map(\.title), ["website", "Choose another folder…"])
        XCTAssertEqual(action(button.menu?.children ?? [], "Choose another folder…")?.accessibilityIdentifier, "spaces.chooseFolder")
    }
}
#endif
