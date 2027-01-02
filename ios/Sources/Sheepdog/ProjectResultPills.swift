import SheepdogKit
import SwiftUI

/// Under the state of a thread: how many files it names, and its pull request. A list opens under them, in
/// place.
struct ProjectResultPills: View {
    let result: ProjectResult
    @Binding var list: ProjectDetailPlace.List?
    /// Somebody can read its files.
    let canOpen: Bool
    let open: (String) -> Void
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var isLarge: Bool { textSize.isAccessibilitySize }

    var body: some View {
        let files = result.files, pulls = ProjectPull.among(result.links).pulls
        if !files.isEmpty || !pulls.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                if isLarge {
                    VStack(alignment: .leading, spacing: 12) { pills(files, pulls) }
                } else {
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 8) { pills(files, pulls) }.fixedSize()
                        VStack(alignment: .leading, spacing: 12) { pills(files, pulls) }
                    }
                }
                switch list {
                case .files where !files.isEmpty: rows { ForEach(files, id: \.self) { file($0) } }
                case .pulls where pulls.count > 1: rows { ForEach(pulls) { pull($0) } }
                default: EmptyView()
                }
            }
        }
    }

    @ViewBuilder private func pills(_ files: [String], _ pulls: [ProjectPull]) -> some View {
        if !files.isEmpty { opener(.files, result.filesWords, id: "project.result.files") }
        if pulls.count > 1 {
            opener(.pulls, "\(pulls.count) pull requests", id: "project.result.pulls")
        } else if let pull = pulls.first {
            Link(destination: pull.address) { pill(pull.words, .pulls) { ProjectOutMark() } }
                .buttonStyle(UndimmedButtonStyle())
                .padding(.vertical, -6)
                .accessibilityLabel(pull.spoken)
                .accessibilityIdentifier("project.result.pull")
        }
    }

    private func opener(_ kind: ProjectDetailPlace.List, _ words: String, id: String) -> some View {
        let isOpen = list == kind
        return Button {
            withAnimation(reduceMotion ? nil : .easeOut(duration: 0.15)) { list = isOpen ? nil : kind }
        } label: {
            pill(words, kind) {
                Image(systemName: "chevron.down").font(.caption2.weight(.bold)).rotationEffect(.degrees(isOpen ? 180 : 0))
            }
        }
        .buttonStyle(UndimmedButtonStyle())
        .padding(.vertical, -6)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(words)
        .accessibilityValue(isOpen ? "Open" : "Closed")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier(id)
    }

    /// 32 high for the eye, 44 for the finger.
    private func pill<Mark: View>(_ words: String, _ kind: ProjectDetailPlace.List, @ViewBuilder mark: () -> Mark) -> some View {
        let shape = RoundedRectangle(cornerRadius: isLarge ? 26 : 16, style: .continuous)
        return HStack(spacing: 7) {
            switch kind {
            case .files: Image(systemName: "doc").font(.footnote.weight(.medium))
            case .pulls: ProjectPullMark()
            }
            Text(words).font(.subheadline.weight(.medium)).multilineTextAlignment(.leading)
                .frame(maxWidth: isLarge ? .infinity : nil, alignment: .leading)
            mark()
        }
        .foregroundStyle(Theme.ink)
        .padding(.horizontal, isLarge ? 18 : 12)
        .padding(.vertical, isLarge ? 8 : 4)
        .frame(minHeight: 32)
        .background(Theme.pillFill, in: shape)
        .overlay(shape.strokeBorder(Theme.line))
        .padding(.vertical, 6)
        .contentShape(Rectangle())
    }

    private func rows<Rows: View>(@ViewBuilder _ rows: () -> Rows) -> some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        return VStack(spacing: 0, content: rows)
            .background(Theme.card, in: shape)
            .clipShape(shape)
            .overlay(shape.strokeBorder(Theme.line))
            .transition(reduceMotion ? .identity : .opacity)
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("project.result.list")
    }

    @ViewBuilder private func file(_ path: String) -> some View {
        if canOpen, !result.isMissing(path) {
            Button { open(path) } label: { line(path, opens: true) }
                .buttonStyle(UndimmedButtonStyle())
                .accessibilityElement(children: .combine)
                .accessibilityHint("Opens the file")
                .accessibilityIdentifier("project.result.file")
        } else {
            line(path, opens: false).accessibilityElement(children: .combine)
        }
    }

    private func line(_ path: String, opens: Bool) -> some View {
        let isMissing = result.isMissing(path)
        let name = Text(path).font(.footnote.monospaced())
        let missing = Text("not found").font(.footnote).foregroundStyle(Theme.danger)
        return HStack(spacing: 10) {
            Image(systemName: "doc").font(.subheadline)
            if isLarge {
                VStack(alignment: .leading, spacing: 2) {
                    name
                    if isMissing { missing }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            } else {
                name.frame(maxWidth: .infinity, alignment: .leading)
                if isMissing { missing.fixedSize() }
            }
            if opens { Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron) }
        }
        .multilineTextAlignment(.leading)
        .foregroundStyle(opens ? Theme.ink : Theme.muted)
        .modifier(InList())
    }

    private func pull(_ pull: ProjectPull) -> some View {
        Link(destination: pull.address) {
            HStack(spacing: 10) {
                ProjectPullMark()
                Text(pull.wordsInList).font(.subheadline).multilineTextAlignment(.leading).frame(maxWidth: .infinity, alignment: .leading)
                ProjectOutMark()
            }
            .foregroundStyle(Theme.ink)
            .modifier(InList())
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityLabel(pull.spoken)
    }

    private struct InList: ViewModifier {
        func body(content: Content) -> some View {
            content
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
        }
    }
}

/// It opens in the browser.
private struct ProjectOutMark: View {
    var body: some View { Image(systemName: "arrow.up.right.square").font(.caption.weight(.medium)).foregroundStyle(Theme.mutedOnFill) }
}

/// The sign of a pull request everybody knows. SF Symbols has only a thin arrow for it.
private struct ProjectPullMark: View {
    @ScaledMetric(relativeTo: .subheadline) private var side: CGFloat = 18

    var body: some View {
        Lines().stroke(style: StrokeStyle(lineWidth: side * 0.085, lineCap: .round, lineJoin: .round)).frame(width: side, height: side)
    }

    /// In a square of 24, as on the web.
    private struct Lines: Shape {
        func path(in rect: CGRect) -> Path {
            var path = Path()
            for (x, y) in [(6.5, 6.0), (6.5, 18), (17.5, 18)] { path.addEllipse(in: CGRect(x: x - 2, y: y - 2, width: 4, height: 4)) }
            path.addLines([CGPoint(x: 6.5, y: 8), CGPoint(x: 6.5, y: 16)])
            path.move(to: CGPoint(x: 17.5, y: 16))
            path.addArc(tangent1End: CGPoint(x: 17.5, y: 6), tangent2End: CGPoint(x: 11.5, y: 6), radius: 4)
            path.addLine(to: CGPoint(x: 11.5, y: 6))
            path.addLines([CGPoint(x: 14, y: 3.5), CGPoint(x: 11.5, y: 6), CGPoint(x: 14, y: 8.5)])
            return path.applying(CGAffineTransform(scaleX: rect.width / 24, y: rect.height / 24).concatenating(CGAffineTransform(translationX: rect.minX, y: rect.minY)))
        }
    }
}
