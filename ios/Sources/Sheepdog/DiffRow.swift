import SheepdogKit
import SwiftUI

/// One line of a diff: in Changes, and in the change a question is about.
struct DiffRow: View {
    let line: DiffLine
    let wrap: Bool
    var commented = false

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 0) {
            Text(marker)
                .foregroundStyle(markerColor)
                .frame(width: 18, alignment: .center)
                .accessibilityHidden(true)
            styled
                .fixedSize(horizontal: !wrap, vertical: true)
                .frame(maxWidth: wrap ? .infinity : nil, alignment: .leading)
            if commented {
                Image(systemName: "text.bubble.fill")
                    .foregroundStyle(Theme.primaryText)
                    .padding(.leading, 6)
            }
        }
        .font(.system(.footnote, design: .monospaced))
        .padding(.vertical, line.kind == .hunk ? 6 : 1)
        .padding(.trailing, 12)
        .background(fill)
        .contentShape(Rectangle())
        .padding(.top, line.kind == .hunk && line.id > 0 ? 10 : 0)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Self.spoken(line))
    }

    private var styled: Text {
        if line.kind == .hunk {
            return Text(line.text).foregroundColor(.secondary)
        }
        let wordFill = line.kind == .added ? DiffColors.addedWord : DiffColors.removedWord
        var out = AttributedString()
        for seg in line.segments {
            var part = AttributedString(seg.text.replacingOccurrences(of: "\t", with: "    "))
            if seg.changed { part.backgroundColor = wordFill }
            out += part
        }
        if line.text.isEmpty { out = AttributedString(" ") }
        return Text(out).foregroundColor(line.kind == .meta ? .secondary : .primary)
    }

    private var marker: String {
        switch line.kind {
        case .added: "+"
        case .removed: "−"
        default: " "
        }
    }

    private var markerColor: Color {
        line.kind == .added ? DiffColors.added : DiffColors.removed
    }

    private var fill: Color {
        switch line.kind {
        case .added: DiffColors.addedFill
        case .removed: DiffColors.removedFill
        case .hunk: Color(.secondarySystemBackground)
        default: .clear
        }
    }

    static func spoken(_ line: DiffLine) -> String {
        switch line.kind {
        case .added: "Added: \(line.text)"
        case .removed: "Removed: \(line.text)"
        case .hunk: "Section \(line.text)"
        default: line.text
        }
    }
}
