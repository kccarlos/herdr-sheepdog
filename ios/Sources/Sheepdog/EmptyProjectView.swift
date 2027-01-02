import SheepdogKit
import SwiftUI

/// The page of a project that has not started: what the first message does, and two ways to begin.
struct EmptyProjectView: View {
    let head: ProjectHead
    let computerName: String
    let canSend: Bool
    let begin: (ProjectBeginning.Starter) -> Void
    @Environment(\.dynamicTypeSize) private var textSize
    @AccessibilityFocusState private var isSpoken: Bool

    private var isLarge: Bool { textSize.isAccessibilitySize }
    private var folder: String { FilePath.name(of: head.folder) }

    var body: some View {
        GeometryReader { room in
            ScrollView {
                VStack(alignment: isLarge ? .leading : .center, spacing: 8) {
                    Text(head.archived ? "Not started" : "What should be done first?")
                        .font(.title3.weight(.bold))
                        .fontDesign(.rounded)
                        .foregroundStyle(Theme.ink)
                        .accessibilityAddTraits(.isHeader)
                        .accessibilityFocused($isSpoken)
                    if !head.archived {
                        (Text("Your first message starts an agent in ") + Text(folder).font(.callout.monospaced()) + Text(" on \(computerName). Nothing runs until then."))
                            .font(.subheadline)
                            .foregroundStyle(Theme.muted)
                            .frame(maxWidth: isLarge ? .infinity : 330, alignment: isLarge ? .leading : .center)
                        starters.padding(.top, 12)
                    }
                }
                .multilineTextAlignment(isLarge ? .leading : .center)
                .fixedSize(horizontal: false, vertical: true)
                .padding(16)
                .frame(maxWidth: .infinity, minHeight: isLarge ? nil : room.size.height, alignment: isLarge ? .leading : .center)
            }
            .scrollBounceBehavior(.basedOnSize)
            .scrollDismissesKeyboard(.interactively)
        }
        .onAppear { isSpoken = true }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("project.begin")
    }

    private var starters: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) { buttons }.fixedSize(horizontal: true, vertical: false)
            VStack(spacing: 8) { buttons }
        }
    }

    private var buttons: some View {
        ForEach(ProjectBeginning.Starter.allCases) { starter in
            Button { begin(starter) } label: {
                HStack(spacing: 8) {
                    Image(systemName: starter == .plan ? "checklist" : "clock.arrow.circlepath")
                    Text(starter.title).multilineTextAlignment(.leading)
                }
                .font(.subheadline.weight(.medium))
                .foregroundStyle(canSend ? Theme.ink : Theme.mutedOnFill)
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .frame(maxWidth: isLarge ? .infinity : nil, minHeight: 44, alignment: .leading)
                .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.fill))
                .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).strokeBorder(Theme.line))
                .contentShape(Rectangle())
            }
            .buttonStyle(UndimmedButtonStyle())
            .disabled(!canSend)
            .accessibilityHint("Sends it as your first message")
            .accessibilityIdentifier("project.begin.\(starter.rawValue)")
        }
    }
}
