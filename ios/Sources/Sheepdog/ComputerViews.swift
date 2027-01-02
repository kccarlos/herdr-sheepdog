import SheepdogKit
import SwiftUI

/// A computer's header on the Agents page, All agents and the iPad sidebar
/// (UI reach pass A, `ComputerHeader`): the name (a fold button with
/// several computers), the voice glyph, the summary, and Show screen.
struct ComputerSectionHeader: View {
    enum Style: Equatable {
        case section
        case sidebar
    }

    let header: ComputerHeader
    var style: Style = .section
    let isExpanded: Bool
    let toggleExpanded: () -> Void
    var retry: () -> Void = {}
    let showScreen: () -> Void

    @Environment(\.dynamicTypeSize) private var typeSize

    private var surface: String { style == .sidebar ? "sidebar" : "section" }

    private var retries: Bool { header.retries && style == .section }
    /// At the largest sizes the words need the whole width, so Try now stands under them.
    private var retriesBeside: Bool { retries && !typeSize.isAccessibilitySize }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            heading
            if retries, !retriesBeside { retryButton }
        }
        // Every header is leading-aligned, including when a long name wraps;
        // in the sidebar, with the space headings under it.
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.leading, style == .sidebar ? 10 : 0)
        .padding(.top, style == .section ? 4 : 12)
        .padding(.bottom, 2)
    }

    private var retryButton: some View {
        Button(action: retry) {
            Text("Try now")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(Theme.primaryText)
                .fixedSize()
                .frame(minHeight: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Try now, \(header.name)")
        .accessibilityIdentifier("computer.retry.\(header.id)")
    }

    private var heading: some View {
        HStack(alignment: .top, spacing: 8) {
            Group {
                if header.foldable {
                    Button(action: toggleExpanded) { titles.contentShape(Rectangle()) }
                        .buttonStyle(.plain)
                        .accessibilityValue(isExpanded ? "Expanded" : "Collapsed")
                        .accessibilityHint(isExpanded ? "Hide its agents" : "Show its agents")
                } else {
                    titles.accessibilityElement(children: .ignore)
                }
            }
            .accessibilityLabel(header.accessibilityLabel)
            .accessibilityAddTraits(.isHeader)
            .accessibilityIdentifier("computerLabel.\(surface).\(header.id)")
            Spacer(minLength: 8)
            if retriesBeside {
                retryButton
            } else if header.showsScreen, !retries {
                Button(action: showScreen) {
                    Image(systemName: "display")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(Theme.ink)
                        .frame(width: 30, height: 30)
                        .background(Circle().fill(Theme.card))
                        .overlay(Circle().strokeBorder(Theme.line, lineWidth: 1))
                        .frame(width: 44, height: 44)
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .hoverEffect()
                .accessibilityLabel("Show \(header.name)'s screen")
                .accessibilityIdentifier("computer.showScreen.\(surface).\(header.id)")
            }
        }
    }

    /// The name, the glyph and the chevron in one text, so they wrap
    /// together at the largest sizes; the summary under them.
    private var titles: some View {
        let glyph = header.voice == .none ? Text("") : Text(" \(Image(systemName: "waveform"))")
            .foregroundStyle(header.voice == .here ? Theme.primaryText : Theme.muted)
        let chevron = header.foldable ? Text(" \(Image(systemName: isExpanded ? "chevron.down" : "chevron.right"))")
            .font(.caption2.weight(.semibold)).foregroundStyle(Theme.muted) : Text("")
        return VStack(alignment: .leading, spacing: 2) {
            Text("\(Text(header.name))\(glyph)\(chevron)")
                .font(style == .section ? .title3.weight(.semibold) : .subheadline.weight(.semibold))
                .fontDesign(.rounded)
                .foregroundStyle(header.offline ? Theme.muted : Theme.ink)
                .fixedSize(horizontal: false, vertical: true)
            Label {
                Text(header.summary)
            } icon: {
                if header.offline { Image(systemName: header.needsUpdate ? "arrow.down.app" : "wifi.slash") }
            }
            .labelStyle(SummaryLabelStyle())
            .font(style == .section ? .footnote : .caption)
            .foregroundStyle(Theme.muted)
            .fixedSize(horizontal: false, vertical: true)
        }
    }
}

/// The summary with the offline icon before it, none otherwise.
private struct SummaryLabelStyle: LabelStyle {
    func makeBody(configuration: Configuration) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 4) {
            configuration.icon
            configuration.title
        }
    }
}

/// `ComputerSectionHeader` from the session: Show screen opens that
/// computer's (`showScreen(computerID:from:)`), and a computer that comes
/// online over a local address has its Screen Sharing probed, at most once
/// a minute (`ScreenEntry.probeOnConnect`).
struct ComputerHeaderRow: View {
    let id: String
    var style: ComputerSectionHeader.Style = .section
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let probe = model.screenProbeOnConnect(id)
        ComputerSectionHeader(
            header: model.computerHeader(id),
            style: style,
            isExpanded: model.isComputerExpanded(id),
            toggleExpanded: { withAnimation(Theme.ease(reduceMotion: reduceMotion)) { model.agentsModel.toggleComputer(id) } },
            retry: { model.perform(.tryNow, on: id) },
            showScreen: { model.showScreen(computerID: id, from: sceneID) }
        )
        .task(id: probe) { if let probe { _ = await ScreenEntryShared.probe(model, id: id, only: probe) } }
    }
}

/// The end of the list with one computer (UI reach pass A, option a): one
/// quiet row that opens Settings ▸ Add a computer; in the demo, the way out
/// to pairing. It goes once a second computer is paired.
struct AddComputerRow: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    /// The iPad shows the sidebar's and All agents' rows together.
    var identifier = "agents.addComputer"

    var body: some View {
        if model.computerCount <= 1, model.showsComputerHeader {
            VStack(alignment: .leading, spacing: 0) {
                Divider()
                Button(action: add) {
                    HStack(alignment: .firstTextBaseline, spacing: 10) {
                        Image(systemName: "plus.circle").foregroundStyle(Theme.muted).accessibilityHidden(true)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(model.isDemo ? "Pair your computer" : "Add a computer")
                                .font(.subheadline.weight(.semibold)).foregroundStyle(Theme.primaryText)
                            Text(model.isDemo ? "This is a demo. Pair a Mac or Linux machine to see your own agents."
                                 : "Agents on your other Macs or Linux machines show up here too.")
                                .font(.footnote).foregroundStyle(Theme.muted).fixedSize(horizontal: false, vertical: true)
                        }
                        Spacer(minLength: 0)
                    }
                    .padding(.vertical, 10)
                    .frame(minHeight: 44)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier(identifier)
            }
        }
    }

    private func add() {
        if model.isDemo { return model.leaveDemo() }
        SceneCoordinator.shared.request(from: sceneID)
        model.navigation.settingsRoute = .addComputer
        model.presentation.present(.settings)
    }
}

/// A computer that does not answer, or needs an update: one dashed row with Retry. Its
/// last-known agents are not shown as if they were live.
struct OfflineComputerRow: View {
    let name: String
    /// "Last seen 9:12.", nil when it never answered.
    let lastSeen: String?
    /// What to update, when that is why (`ComputerSnapshot.updateMessage`).
    var update: String?
    let retry: () -> Void

    private var message: String {
        update ?? ["Can't reach \(name).", lastSeen, "Is it awake with sheepdog running (`sheepdog status`), and is this phone on a network that reaches it?"].compactMap { $0 }.joined(separator: " ")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Image(systemName: update == nil ? "wifi.slash" : "arrow.down.app")
                    .foregroundStyle(Theme.muted)
                    .accessibilityHidden(true)
                Text(message)
                    .font(.subheadline)
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Button(action: retry) {
                Text("Retry")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                    .padding(.horizontal, 16)
                    .frame(minHeight: 36)
                    .overlay(Capsule().strokeBorder(Theme.ink, lineWidth: 1.5))
                    .frame(minHeight: 44)
                    .contentShape(Capsule())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Retry \(name)")
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .overlay(
            RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
                .strokeBorder(Theme.line, style: StrokeStyle(lineWidth: 1.5, dash: [5, 4]))
        )
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("computerLabel.offline.\(name)")
    }
}
