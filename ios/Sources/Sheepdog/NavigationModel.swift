import Foundation
import SheepdogKit
import SwiftUI

/// Where the main screen is and where it is asked to go: the pane it shows,
/// the agent the Agents pane scrolls to, the navigation stack, the screen
/// Settings opens on, and the agent window a card asked for. Split out of
/// `SessionViewModel` (phase 8), so switching panes or pushing a window
/// re-renders the views that read these and nothing else. Views bind to
/// them with `Bindable(model.navigation)`.
@MainActor
@Observable
final class NavigationModel {
    /// Which pane the main screen shows; a notification tap switches it.
    var pane: MainPane = .conversation
    /// The agent the Agents pane should scroll to (a notification tap).
    var focusedAgent: AgentFocus?
    var focusedAgentPaneID: String? {
        get { focusedAgent?.paneID }
        set { focusedAgent = newValue.map { AgentFocus(paneID: $0) } }
    }
    /// The main screen's navigation stack (a card's "Open window" pushes
    /// onto it).
    var path = NavigationPath()
    /// Where Settings opens: nil for its top, `.models` from Health's
    /// "Change in Settings ›". Consumed (reset) by SettingsView.
    var settingsRoute: SettingsRoute?
    /// The pane whose space Spaces opens on (a card's or a sidebar
    /// heading's space link). Consumed (reset) by SpacesSheet.
    var spacePane: String?
    /// An agent's window the session asked for (a card's Open window, a
    /// Live Activity row): the presenting window's layout opens it (a push
    /// on iPhone, the detail on iPad), then clears it.
    var windowRequest: WindowRequest?
    /// The window being opened starts on the chat, whatever the last one showed: the words were found
    /// there. Consumed by that window.
    @ObservationIgnored var opensChat: AgentWindowRoute?
    /// The same for the terminal: what was tapped said "Terminal".
    @ObservationIgnored var opensTerminal: AgentWindowRoute?
    /// The window the line after an answer opens: its keys come where that line was, so at first it
    /// takes no touch. Consumed by that window.
    @ObservationIgnored var opensNext: AgentWindowRoute?
}
