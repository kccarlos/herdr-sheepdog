import SheepdogKit
import SwiftUI

/// The iPhone window's title: the name, the state chip and, under them, where
/// the code stands and, with several computers, the computer line. From values only, so it stays still
/// while the session or the terminal changes anything else.
struct AgentWindowHeader: View, Equatable {
    let name: String
    let state: Agent.State
    /// What it does now is not known.
    var isOffline = false
    let line: String?
    let pullRequest: Agent.PullRequest?

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 8) {
                if isOffline { HollowDot() } else if state == .exited { HollowDot().accessibilityHidden(false).accessibilityLabel(StillRow.closed) }
                Text(name)
                    .font(.headline)
                    .lineLimit(1)
                    .truncationMode(.middle)
                if !isOffline, state != .exited { StateChip(state: state) }
            }
            AgentCodeLine(line: line, pullRequest: pullRequest)
        }
        .dynamicTypeSize(...DynamicTypeSize.accessibility1)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("agentScreen.header")
    }
}

/// The line under an open agent's name, and its pull request, which opens in
/// the browser. Where both do not fit, the line is cut.
struct AgentCodeLine: View {
    let line: String?
    let pullRequest: Agent.PullRequest?

    var body: some View {
        HStack(spacing: 6) {
            if let line {
                Text(line)
                    .foregroundStyle(Theme.muted)
                    .accessibilityIdentifier("computerLabel.window")
            }
            if let pullRequest, let link = pullRequest.link {
                Link(destination: link) {
                    Text(pullRequest.line)
                        .foregroundStyle(Theme.primaryText)
                        // A finger needs more than the height of the words.
                        .padding(.vertical, 12)
                        .contentShape(Rectangle())
                }
                .padding(.vertical, -12)
                .layoutPriority(1)
                .accessibilityIdentifier("agentScreen.pullRequest")
            }
        }
        .font(.caption)
        .lineLimit(1)
    }
}

/// The state dot and word.
private struct StateChip: View {
    let state: Agent.State

    var body: some View {
        HStack(spacing: 4) {
            Circle().fill(Theme.color(for: state)).frame(width: 7, height: 7)
            Text(Theme.word(for: state))
                .font(.caption.weight(.semibold))
                .foregroundStyle(Theme.textColor(for: state))
        }
        .padding(.horizontal, 7)
        .padding(.vertical, 3)
        .background(Theme.color(for: state).opacity(0.14), in: Capsule())
        .accessibilityIdentifier("agentScreen.state")
    }
}

/// The one slim line under the header.
struct NoticeBar: View {
    let notice: AgentWindowState.Notice
    let text: String
    var actionTitle: String? = nil
    let fill: Color
    let action: (() -> Void)?

    private var symbol: String {
        switch notice {
        case .otherDevice: return "eye"
        case .gone, .notTracked: return "xmark.circle"
        case .herdrDown: return "exclamationmark.triangle"
        case .snapshotOnly: return "camera.viewfinder"
        case .tooMany: return "square.stack.3d.up"
        case .reconnecting: return "arrow.triangle.2.circlepath"
        case .shellOff: return "lock"
        case .shellFolder: return "folder.badge.questionmark"
        case .shellClosed: return "xmark.circle"
        }
    }

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            label
            Spacer(minLength: 4)
            button
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(fill)
        .dynamicTypeSize(...DynamicTypeSize.accessibility2)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("agentScreen.notice")
    }

    private var label: some View {
        Label(text, systemImage: symbol)
            .font(.footnote)
            .foregroundStyle(notice == .herdrDown ? Theme.blockedText : .primary)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("agentScreen.notice.text")
    }

    @ViewBuilder private var button: some View {
        if let action, let title = actionTitle ?? notice.action {
            Button(title, action: action)
                .font(.footnote.weight(.semibold))
                .fixedSize()
                .foregroundStyle(Theme.primaryText)
                .accessibilityIdentifier("agentScreen.notice.action")
        }
    }
}
