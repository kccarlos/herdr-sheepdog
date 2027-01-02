import SheepdogKit
import SwiftUI
import UIKit

// What New agent, New project and New factory project have in common: the row "Computer" with its list and
// the line under it, and one style of labels and rows.

extension SessionViewModel {
    /// What the computer can do, as it said now or the last time.
    func startFacts(_ id: String) -> StartFacts {
        (fleet.model(id)?.facts ?? StartFacts()).filled(from: starts.facts(of: id))
    }

    /// Whether this computer's Sheepdog lists the feature. The demo has the agent actions alone.
    func offers(_ feature: String, on id: String) -> Bool {
        demo != nil ? feature == AgentAction.feature : startFacts(id).offers(feature)
    }

    func startComputers(_ sheet: StartSheet) -> StartComputers {
        StartComputers(fleet.models.map { model in
            guard demo == nil, let link = observedLink(model.id) else { return StartComputer(id: model.id, name: model.name) }
            return StartComputer(id: model.id, name: model.name, link: link.state, facts: startFacts(model.id), sheet: sheet)
        })
    }

    /// Asked once, when the sheet opens: from then on only a tap changes the computer.
    func firstComputer(_ sheet: StartSheet) -> String? {
        startComputers(sheet).first(lastStarted: starts.last(sheet), current: fleet.currentID)
    }
}

/// "Where", over the rows it belongs to.
struct SheetLabel: View {
    let title: String
    /// "(optional)"
    var aside: String?
    /// "Step 1 of 2", at the right.
    var step: String?

    init(_ title: String, aside: String? = nil, step: String? = nil) {
        self.title = title
        self.aside = aside
        self.step = step
    }

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            (Text(title).fontWeight(.semibold).foregroundStyle(Theme.ink) + Text(aside.map { " \($0)" } ?? "").foregroundStyle(Theme.muted))
                .font(.subheadline)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
            if let step {
                Spacer(minLength: 0)
                Text(step).font(.footnote).foregroundStyle(Theme.muted)
            }
        }
        .textCase(nil)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// A row of a sheet that leads to a choice: what it is, and what is chosen.
struct PlaceRow: View {
    let symbol: String
    let title: String
    var detail = ""
    /// Nil: nothing can be chosen now.
    var chevron: String?
    var isWrong = false
    var isOff = false

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        ValueRow(symbol: symbol, title: title, value: detail, chevron: chevron, isOff: isOff)
            .background(shape.fill(Theme.pillFill))
            .overlay(shape.strokeBorder(isWrong ? Theme.danger : Theme.line))
    }
}

/// What it is at the start, what is chosen at the end; one under the other at the largest text.
struct ValueRow: View {
    var symbol: String?
    let title: String
    var value = ""
    var chevron: String?
    var isOff = false
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        let isLarge = textSize.isAccessibilitySize
        let layout = isLarge ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(spacing: 8))
        HStack(spacing: 12) {
            if let symbol { RowSign(symbol, color: isOff ? Theme.muted : Theme.ink) }
            layout {
                Text(title).foregroundStyle(isOff ? Theme.muted : Theme.ink).lineLimit(isLarge ? nil : 1).layoutPriority(1)
                if !isLarge { Spacer(minLength: 8) }
                if !value.isEmpty {
                    Text(value).foregroundStyle(Theme.muted).lineLimit(isLarge ? 3 : 1).truncationMode(.head)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let chevron { RowArrow(chevron) }
        }
        .font(.body)
        .padding(.horizontal, 14)
        .padding(.vertical, isLarge ? 10 : 0)
        .frame(minHeight: 50)
        .contentShape(Rectangle())
    }
}

/// The sign of a row, in one column. The words need the room of the largest text, the signs do not.
private struct RowSign: View {
    let symbol: String
    let color: Color

    init(_ symbol: String, color: Color) { (self.symbol, self.color) = (symbol, color) }

    static let width: CGFloat = 24

    var body: some View {
        Image(systemName: symbol).dynamicTypeSize(...DynamicTypeSize.xxxLarge).foregroundStyle(color).frame(minWidth: Self.width).accessibilityHidden(true)
    }
}

private struct RowArrow: View {
    let symbol: String

    init(_ symbol: String) { self.symbol = symbol }

    var body: some View {
        Image(systemName: symbol).dynamicTypeSize(...DynamicTypeSize.xxxLarge).font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
            .accessibilityHidden(true)
    }
}

/// A space or a folder in a list: its name, and under it where it is or who works there.
struct FolderRow: View {
    var symbol = "folder"
    let name: String
    var detail = ""
    /// An act, not a name.
    var isPlain = false
    var isOff = false
    var leadsOn = false

    var body: some View {
        HStack(spacing: 12) {
            RowSign(symbol, color: isOff ? Theme.muted : Theme.ink)
            VStack(alignment: .leading, spacing: 2) {
                Text(name).font(.body.weight(isPlain || isOff ? .regular : .semibold)).foregroundStyle(isOff ? Theme.muted : Theme.ink)
                if !detail.isEmpty { Text(detail).font(.footnote).foregroundStyle(Theme.muted) }
            }
            .multilineTextAlignment(.leading)
            .frame(maxWidth: .infinity, alignment: .leading)
            if leadsOn { RowArrow("chevron.right") }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
        .frame(minHeight: 56)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }

    /// Between two of them, from where the words begin.
    static var divider: some View { Rectangle().fill(Theme.line).frame(height: 1).padding(.leading, 14 + RowSign.width + 12) }
}

/// One of a few, like the agent's model: a row with a menu.
struct ChoiceRow: View {
    struct Option: Equatable {
        let value: String
        var name: String
    }

    let title: String
    let options: [Option]
    @Binding var chosen: String
    let identifier: String

    /// The program's own choice, then what can be named.
    static func list(_ names: [String], last: Option? = nil) -> [Option] {
        [Option(value: "", name: "Default")] + names.map { Option(value: $0, name: $0) } + (last.map { [$0] } ?? [])
    }

    var body: some View {
        let name = options.first { $0.value == chosen }?.name ?? chosen
        ValueRow(title: title, value: name, chevron: "chevron.up.chevron.down")
            .accessibilityHidden(true)
            .overlay {
                // Not a `Menu`, for the same reason as the computer's.
                BarMenuButton(entries: options.map { .choice($0.value, title: $0.name, chosen: $0.value == chosen, id: "\(identifier).\($0.value)") },
                              identifier: identifier, image: nil, label: "\(title), \(name)", order: .fixed, opensAtEnd: true) { chosen = $0 }
            }
    }
}

/// Rows on one card, with a line between them.
struct SheetCard<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        VStack(alignment: .leading, spacing: 0) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(shape.fill(Theme.pillFill))
            .overlay(shape.strokeBorder(Theme.line))
            .clipShape(shape)
    }
}

/// Why something cannot go on now, in ink and grey: waiting is not a question, and nothing is broken.
struct TroubleNote: View {
    let symbol: String
    let title: String
    var text: String?

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Image(systemName: symbol).font(.subheadline).foregroundStyle(Theme.muted).frame(minWidth: 20).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text(title).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink)
                if let text { Text(text).font(.subheadline).foregroundStyle(Theme.muted) }
            }
            .fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }

    static func symbol(_ reason: StartComputer.Reason) -> String {
        switch reason {
        case .noNetwork, .offline: "wifi.slash"
        case .update, .newerApp: "arrow.down.circle"
        case .restart, .connecting: "arrow.clockwise"
        case .cannotStart, .notVerified: "exclamationmark.triangle"
        case .scanAgain: "qrcode.viewfinder"
        }
    }
}

extension TroubleNote {
    init(_ note: StartComputers.Note) { self.init(symbol: Self.symbol(note.reason), title: note.title, text: note.text) }
}

/// "Where", and the row "Computer", the same in the three sheets: there as soon as two computers are paired. Its list
/// has all of them, with the reason where one cannot be used. Nothing but a tap changes the computer.
struct StartComputerRow: View {
    let sheet: StartSheet
    /// "Step 1 of 2"
    var step: String?
    /// Nil after its computer was unpaired: nothing is chosen for the owner.
    @Binding var chosen: String?
    /// While it starts.
    var isLocked = false
    /// Under the row, why the chosen computer cannot be used.
    var showsNote = true
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private struct Said: Equatable { var computer: String?, note: StartComputers.Note? }

    var body: some View {
        let computers = model.startComputers(sheet)
        let note = computers.note(for: chosen)
        let name = computers.computer(chosen)?.name
        VStack(alignment: .leading, spacing: 8) {
            SheetLabel("Where", step: step)
            if computers.hasRow || name == nil {
                PlaceRow(symbol: "desktopcomputer", title: name == nil ? "Choose a computer" : "Computer", detail: name ?? "",
                         chevron: isLocked ? nil : "chevron.up.chevron.down", isOff: isLocked)
                    .accessibilityHidden(true)
                    .overlay {
                        // A `Menu` of SwiftUI is drawn again on every update around it, and its open list flickers.
                        BarMenuButton(entries: entries(computers), identifier: "start.computer", image: nil,
                                      label: name.map { "Computer, \($0)" } ?? "Choose a computer",
                                      hint: note.map { [$0.title, $0.text].compactMap { $0 }.joined(separator: ". ") }, order: .fixed, opensAtEnd: true) { chosen = $0 }
                            .disabled(isLocked)
                    }
            }
            if showsNote, let note {
                TroubleNote(note)
                    .padding(.horizontal, 4)
                    .accessibilityIdentifier("start.computer.note")
                    .transition(.opacity)
            }
        }
        .animation(reduceMotion ? nil : Theme.ease, value: note)
        .onChange(of: computers.all.map(\.id), initial: true) { if let chosen, computers.computer(chosen) == nil { self.chosen = nil } }
        .onChange(of: Said(computer: chosen, note: note)) { old, new in
            guard old.computer == new.computer, UIAccessibility.isVoiceOverRunning else { return }
            if let note = new.note {
                AccessibilityNotification.Announcement([note.title, note.text].compactMap { $0 }.joined(separator: ". ")).post()
            } else if let name {
                AccessibilityNotification.Announcement("\(name) is back").post()
            }
        }
        // What another computer's Sheepdog can do is read when it is first needed.
        .task(id: Said(computer: chosen, note: note)) {
            if note == nil, let chosen { await model.learnStart(on: chosen) }
        }
    }

    private func entries(_ computers: StartComputers) -> [MenuEntry<String>] {
        computers.all.map {
            .choice($0.id, title: $0.name, subtitle: $0.reason?.words, chosen: $0.id == chosen, enabled: $0.reason == nil, id: "start.computer.\($0.name)")
        }
    }
}

extension SessionViewModel {
    func learnStart(on id: String) async {
        guard demo == nil, let computer = fleet.model(id) else { return }
        // Without it New project cannot say whether it needs a goal: a lost answer is asked for again.
        for _ in 0 ..< 5 where computer.hello == nil && !Task.isCancelled {
            await learnHello(computer)
            if computer.hello == nil { try? await Task.sleep(for: .seconds(3)) }
        }
    }
}

/// The button that starts something. Off it is grey, never a pale orange: nothing asks for the owner.
struct StartButtonStyle: ButtonStyle {
    /// It works on it: not off.
    var isBusy = false
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        let isOn = isEnabled || isBusy
        configuration.label
            .font(.body.weight(.semibold))
            .foregroundStyle(isOn ? Theme.onAccent : Theme.mutedOnFill)
            .multilineTextAlignment(.center)
            .padding(.horizontal, 18)
            .padding(.vertical, 11)
            .frame(maxWidth: .infinity, minHeight: 50)
            .background(Capsule().fill(isOn ? Color.accentColor : Theme.fill))
            .contentShape(Capsule())
            .opacity(configuration.isPressed ? 0.7 : 1)
    }
}

/// The paper of these sheets. On an iPad in dark they lie on the dimmed page, which is as dark as they are:
/// there they are one step lighter, with a thin edge.
private struct SheetPaper: ViewModifier {
    @Environment(\.colorScheme) private var scheme
    private static let corner: CGFloat = 36

    static func isLifted(_ scheme: ColorScheme) -> Bool { scheme == .dark && UIDevice.current.userInterfaceIdiom == .pad }
    static func color(_ scheme: ColorScheme) -> Color { isLifted(scheme) ? Theme.card : Theme.surface }

    func body(content: Content) -> some View {
        if Self.isLifted(scheme) {
            content
                .modifier(SolidBar())
                .background(Self.color(scheme))
                .presentationCornerRadius(Self.corner)
                .overlay {
                    RoundedRectangle(cornerRadius: Self.corner, style: .continuous).strokeBorder(Theme.outline.opacity(0.6))
                        .ignoresSafeArea().allowsHitTesting(false)
                }
        } else {
            content.modifier(SolidBar()).background(Self.color(scheme))
        }
    }

    /// At the largest text the words that scroll under the bar are as large as its buttons: they end there.
    private struct SolidBar: ViewModifier {
        @Environment(\.colorScheme) private var scheme
        @Environment(\.dynamicTypeSize) private var textSize

        func body(content: Content) -> some View {
            if textSize.isAccessibilitySize {
                content.toolbarBackground(SheetPaper.color(scheme), for: .navigationBar).toolbarBackground(.visible, for: .navigationBar)
            } else {
                content
            }
        }
    }
}

/// What stays at the bottom of a sheet, on its paper: the button that starts, and why it cannot.
struct SheetFoot<Content: View>: View {
    @ViewBuilder var content: Content
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        VStack(spacing: 8) { content }
            .frame(maxWidth: 620)
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 20)
            .padding(.top, 10)
            .padding(.bottom, 8)
            .background(SheetPaper.color(scheme))
            .overlay(alignment: .top) { Rectangle().fill(Theme.line).frame(height: 1) }
    }
}

/// The computer of a pushed page: under its title, or the first line of the page where the bar has no room.
private struct ComputerUnderTitle: ViewModifier {
    let name: String
    @Environment(\.dynamicTypeSize) private var textSize

    func body(content: Content) -> some View { content.navigationSubtitle(textSize.isAccessibilitySize ? "" : name) }
}

struct ComputerLine: View {
    let name: String
    @Environment(\.dynamicTypeSize) private var textSize

    init(_ name: String) { self.name = name }

    var body: some View {
        if textSize.isAccessibilitySize { Text("On \(name)").font(.subheadline).foregroundStyle(Theme.muted) }
    }
}

extension View {
    func sheetPaper() -> some View { modifier(SheetPaper()) }
    func computerUnderTitle(_ name: String) -> some View { modifier(ComputerUnderTitle(name: name)) }
}
