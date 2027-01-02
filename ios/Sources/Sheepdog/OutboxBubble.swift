import SheepdogKit
import SwiftUI

/// A message that waits for the computer: the person's own bubble, pale, with its line and its buttons.
/// What sends stands in a row of its own over Edit and Delete, and Delete never moves
/// (`AgentOutbox`); whether a tap counts is the chat's to say (`OutboxTouch`).
struct OutboxBubble: View {
    let row: OutboxRow
    let chat: AgentChatController
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.horizontalSizeClass) private var sizeClass

    private var isLarge: Bool { textSize.isAccessibilitySize }
    private var fraction: CGFloat { isLarge ? 1 : sizeClass == .regular ? 0.7 : 0.8 }
    private var side: HorizontalAlignment { isLarge ? .leading : .trailing }

    var body: some View {
        VStack(alignment: side, spacing: 0) {
            said
            if !row.above.isEmpty { sending.padding(.top, 8) }
            if !row.last.isEmpty { last }
        }
        .frame(maxWidth: .infinity, alignment: isLarge ? .leading : .trailing)
    }

    /// The words and their line, read as one. Its buttons are its actions too.
    private var said: some View {
        VStack(alignment: side, spacing: 0) {
            BubbleWidth(fraction: fraction, trailing: true) {
                Text(row.text)
                    .font(.body)
                    // Pale, and still 4.5 to 1 on the pale bubble, which the grey is not.
                    .foregroundStyle(Theme.ink.opacity(0.7))
                    .lineLimit(12)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 9)
                    .background(bubbleShape(you: true).fill(Theme.bubble.opacity(0.6)))
            }
            if let line = row.line {
                words(line)
                    .multilineTextAlignment(isLarge ? .leading : .trailing)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.top, 6)
                    .padding(.horizontal, isLarge ? 0 : 6)
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(row.spoken)
        .accessibilityActions {
            ForEach((row.canSend ? row.above : []) + row.last, id: \.self) { button in
                Button(button.title) { press(button) }
            }
        }
        .accessibilityIdentifier("agentChat.waiting")
    }

    private func words(_ line: OutboxRow.Line) -> Text {
        switch line {
        case let .refused(why):
            Text("\(Text(OutboxRow.Line.failed).foregroundStyle(Color(.systemRed))) \(why)").font(.subheadline).foregroundStyle(Theme.ink)
        default:
            Text(line.text).font(line.asksYou ? .subheadline : .footnote).foregroundStyle(line.asksYou ? Theme.ink : Theme.muted)
        }
    }

    /// The one that sends at the edge, the way to the terminal before it.
    @ViewBuilder private var sending: some View {
        if isLarge {
            VStack(spacing: 8) { ForEach(row.above, id: \.self) { pill($0, full: true) } }
        } else {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 8) { ForEach(row.above, id: \.self) { pill($0, full: false).fixedSize() } }
                VStack(alignment: .trailing, spacing: 8) { ForEach(row.above, id: \.self) { pill($0, full: false) } }
            }
        }
    }

    private func pill(_ button: OutboxRow.Button, full: Bool) -> some View {
        Button(button.title) { press(button) }
            .buttonStyle(PillButtonStyle(fullWidth: full))
            .disabled(!row.canSend && button != .terminal)
            .accessibilityIdentifier("agentChat.waiting.\(button.rawValue)")
    }

    /// Delete stands at the same place in every state: the place before it is as wide as its widest word,
    /// also where it is empty.
    private var last: some View {
        HStack(spacing: 0) {
            ZStack {
                ForEach([OutboxRow.Button.edit, .copy], id: \.self) { label($0).hidden().accessibilityHidden(true) }
                if let first = row.last.first, first != .delete { link(first) }
            }
            link(.delete)
        }
        // The words, not their touch areas, end at the bubble's edge.
        .padding(.horizontal, isLarge ? -9 : -7)
    }

    private func label(_ button: OutboxRow.Button) -> some View {
        Text(button.title)
            .font(.subheadline.weight(.medium))
            .foregroundStyle(Theme.primaryText)
            .fixedSize()
            .padding(.horizontal, 9)
            .frame(minWidth: 44, minHeight: 44)
            .contentShape(Rectangle())
    }

    private func link(_ button: OutboxRow.Button) -> some View {
        Button { press(button) } label: { label(button) }
            .buttonStyle(.plain)
            .accessibilityIdentifier("agentChat.waiting.\(button.rawValue)")
    }

    private func press(_ button: OutboxRow.Button) { chat.pressed(button, on: row.id) }
}
