import SheepdogKit
import SwiftUI

/// Find in the chat, in the place of the field, whose words are kept (`ChatFindController`).
struct ChatFindBar: View {
    @Bindable var find: ChatFindController
    @FocusState private var isFocused: Bool
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.horizontalSizeClass) private var sizeClass

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if let line = find.line { over(line) }
            if textSize.isAccessibilitySize {
                field
                HStack(spacing: 0) {
                    count
                    Spacer(minLength: 8)
                    arrows
                    done
                }
            } else {
                HStack(spacing: 0) {
                    field
                    arrows
                    done
                }
            }
        }
        .padding(.horizontal, sizeClass == .regular ? 20 : 12)
        .padding(.top, 8)
        .padding(.bottom, 6)
        // As the field it stands for.
        .dynamicTypeSize(...DynamicTypeSize.accessibility2)
        .overlay(alignment: .top) { Divider() }
        .onAppear { isFocused = true }
        .onChange(of: find.cardTaps) { isFocused = false }
        .onChange(of: find.asks) { isFocused = true }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Find in chat")
        .accessibilityIdentifier("chatFind")
    }

    private var field: some View {
        let shape = RoundedRectangle(cornerRadius: 22, style: .continuous)
        return HStack(spacing: 9) {
            Image(systemName: "magnifyingglass")
                .font(.subheadline)
                .foregroundStyle(Theme.muted)
                .accessibilityHidden(true)
            TextField("Find in this chat", text: $find.typed)
                .focused($isFocused)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .submitLabel(.search)
                // Return takes the keyboard from a field; here the next place is wanted.
                .onSubmit {
                    find.step(1)
                    isFocused = true
                }
                .onKeyPress(keys: [.return, .escape], phases: .down) { press in
                    // They are for a Chinese word that is being chosen.
                    !UIResponder.isComposing && find.pressed(press.key, shift: press.modifiers.contains(.shift)) ? .handled : .ignored
                }
                .accessibilityIdentifier("chatFind.field")
            if !textSize.isAccessibilitySize { count }
        }
        .padding(.horizontal, 14)
        .frame(minHeight: 44)
        .background(shape.fill(Theme.pillFill))
        .overlay(shape.strokeBorder(Theme.line))
        .contentShape(shape)
        .onTapGesture { isFocused = true }
    }

    @ViewBuilder private var count: some View {
        if !find.count.shown.isEmpty {
            Text(find.count.shown)
                .font(.footnote)
                .monospacedDigit()
                .foregroundStyle(Theme.muted)
                .fixedSize()
                .accessibilityLabel(find.count.said)
                .accessibilityIdentifier("chatFind.count")
        }
    }

    private var arrows: some View {
        HStack(spacing: 0) {
            arrow("chevron.up", "The one before", "chatFind.older", isOn: find.canOlder, steps: 1)
            arrow("chevron.down", "The next one", "chatFind.newer", isOn: find.canNewer, steps: -1)
        }
    }

    private func arrow(_ symbol: String, _ label: String, _ id: String, isOn: Bool, steps: Int) -> some View {
        Button { find.step(steps) } label: {
            Image(systemName: symbol)
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.ink.opacity(isOn ? 1 : 0.35))
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!isOn)
        .accessibilityLabel(label)
        .accessibilityIdentifier(id)
    }

    private var done: some View { link("Done", "chatFind.done") { find.close() } }

    private func link(_ title: String, _ id: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title)
                .font(.body.weight(.semibold))
                .foregroundStyle(Theme.primaryText)
                .fixedSize()
                .frame(minWidth: 44, minHeight: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier(id)
    }

    private func over(_ line: ChatFindController.Line) -> some View {
        HStack(spacing: 9) {
            if line == .looking { ProgressView().controlSize(.small) }
            Text(words(line))
                .font(.subheadline)
                .foregroundStyle(line == .failed ? Theme.ink : Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("chatFind.line")
            Spacer(minLength: 4)
            if line == .failed { link("Try again", "chatFind.again") { find.retry() } }
        }
        .padding(.leading, 4)
        .frame(minHeight: line == .failed ? 44 : 28)
        .onChange(of: line, initial: true) { AccessibilityNotification.Announcement(words(line)).post() }
    }

    private func words(_ line: ChatFindController.Line) -> String {
        switch line {
        case .looking: "Looking in older messages…"
        case .failed: "Could not load older messages."
        case .offline: "Only what is on this \(UIDevice.current.userInterfaceIdiom == .pad ? "iPad" : "phone")."
        }
    }
}

extension UIResponder {
    private static weak var first: UIResponder?

    /// Letters stand in the focused field that are not a word yet.
    static var isComposing: Bool {
        first = nil
        UIApplication.shared.sendAction(#selector(noteFirst), to: nil, from: nil, for: nil)
        return (first as? UITextInput)?.markedTextRange != nil
    }

    @objc private func noteFirst() { UIResponder.first = self }
}

/// ⌘F for the chat in a window (`SceneUI.chatFind`). The window has it from its start, not the chat: iOS
/// keeps ⌘F for itself until a key was pressed after the app asked for it, so with a button that comes with
/// the chat, ⌘1 and then ⌘F did nothing.
struct ChatFindKey: View {
    let ui: SceneUI

    var body: some View {
        Button("Find in Chat") { ui.chatFind?.open() }
            .keyboardShortcut("f", modifiers: .command)
            .opacity(0)
            .frame(width: 0, height: 0)
            .accessibilityHidden(true)
            .allowsHitTesting(false)
    }
}

/// Makes this chat the one ⌘F looks in, and takes Esc also when the bar's field has lost the keyboard.
struct ChatFindShortcut: ViewModifier {
    let find: ChatFindController
    let isOn: Bool
    @Environment(SceneUI.self) private var ui: SceneUI?

    func body(content: Content) -> some View {
        content
            .background {
                if isOn, find.isOpen {
                    Button("Done") { find.close() }
                        .keyboardShortcut(.cancelAction)
                        .opacity(0)
                        .accessibilityHidden(true)
                }
            }
            .onAppear { ui?.findsIn(find, isOn) }
            .onChange(of: isOn) { ui?.findsIn(find, isOn) }
            .onDisappear { ui?.findsIn(find, false) }
    }
}

extension EnvironmentValues {
    /// What find in the chat marks in the words of a message; nil for nothing.
    @Entry var chatFound: ChatFound? = nil
}

/// The place the reader is at, in a `Text`: so a row can tell where in it that stands.
struct FoundHere: TextAttribute {
    /// The first line of it, as the view around the texts sees it.
    static func place(_ texts: Text.LayoutKey.Value, _ proxy: GeometryProxy) -> CGRect? {
        for text in texts {
            for line in text.layout {
                if let run = line.first(where: { $0[FoundHere.self] != nil }) {
                    let origin = proxy[text.origin]
                    return run.typographicBounds.rect.offsetBy(dx: origin.x, dy: origin.y)
                }
            }
        }
        return nil
    }
}

extension Text {
    /// The words with what find marks in them, and the names of threads as links with their signs.
    /// - Parameter source: the Markdown of the words. `isBold`: all of them are, so a name is no lighter.
    init(_ words: AttributedString, finding found: ChatFound?, names: ChatNames?, source: String, isBold: Bool) {
        let links = names?.links.links(in: names?.text ?? 0, source: source) ?? []
        guard let looks = names?.looks, !links.isEmpty else {
            self.init(words, finding: found)
            return
        }
        // Find counts the letters of the message, so its places come first. One in what a link takes away is its title.
        let places = (found?.places(in: String(words.characters)) ?? []).map { place in
            let link = links.first { place.range.clamped(to: $0.range) == place.range && !place.range.overlaps($0.title) }
            return (range: link?.title ?? place.range, isHere: place.isHere)
        }
        var out = words
        for link in links {
            let title = out.scalars(link.title)
            out[title].link = ThreadLinks.url(for: link.run)
            out[title].foregroundColor = Theme.ink
        }
        for place in places { out.mark(place.range, isHere: place.isHere) }
        let here = places.first { $0.isHere }?.range

        var line = LocalizedStringKey.StringInterpolation(literalCapacity: 0, interpolationCount: links.count * 4 + 1)
        var at = 0
        for link in links {
            line.appendInterpolation(Text(out, only: at ..< link.range.lowerBound, here: here))
            at = link.range.upperBound
            var name = Text(out, only: link.title, here: here).underline(color: Theme.muted)
            if !isBold, out[out.scalars(link.title)].runs.allSatisfy({ $0.inlinePresentationIntent?.contains(.stronglyEmphasized) != true }) {
                name = name.fontWeight(.medium)
            }
            if let look = looks[link.run] {
                line.appendInterpolation(Text(look.sign).baselineOffset(-look.drop))
                line.appendLiteral("\u{2060}") // no line ends between the sign and the name
                line.appendInterpolation(name)
                // For VoiceOver: "New header, done, link". A label on a part of a text is not read, and one on a
                // picture is not in the link; these letters are, and have no width.
                var state = AttributedString(", \(look.state)")
                state.link = ThreadLinks.url(for: link.run)
                state.font = .system(size: 0.01)
                state.foregroundColor = .clear
                line.appendInterpolation(Text(state))
            } else {
                line.appendInterpolation(name)
            }
        }
        line.appendInterpolation(Text(out, only: at ..< out.unicodeScalars.count, here: here))
        self.init(LocalizedStringKey(stringInterpolation: line))
    }

    /// A part of the words, with the place the reader is at.
    private init(_ marked: AttributedString, only range: Range<Int>, here: Range<Int>?) {
        let place = here?.clamped(to: range) ?? range.lowerBound ..< range.lowerBound
        self.init(AttributedString(marked[marked.scalars(range)]),
                  here: place.isEmpty ? nil : place.lowerBound - range.lowerBound ..< place.upperBound - range.lowerBound)
    }

    /// The words with what find marks in them.
    init(_ words: AttributedString, finding found: ChatFound?) {
        let here = found?.places(in: String(words.characters)).first { $0.isHere }?.range
        self.init(words.marking(found), here: here)
    }

    /// A step's line. It has the words once; nil when its command shows them.
    static func step(_ tool: AgentChatItem.Tool, _ found: ChatFound?) -> Text? {
        guard let found, let range = ChatFind.lineMark(tool, for: found.want) else { return nil }
        var line = AttributedString(tool.line)
        line.mark(range, isHere: found.at != nil)
        return Text(line, here: found.at == nil ? nil : range)
    }

    private init(_ marked: AttributedString, here: Range<Int>?) {
        guard let here, !here.isEmpty else {
            self.init(marked)
            return
        }
        let from = marked.unicodeScalars.index(marked.startIndex, offsetBy: here.lowerBound)
        let to = marked.unicodeScalars.index(from, offsetBy: here.count)
        let before = Text(AttributedString(marked[..<from])), after = Text(AttributedString(marked[to...]))
        let place = Text(AttributedString(marked[from ..< to])).customAttribute(FoundHere())
        self.init("\(before)\(place)\(after)")
    }
}

/// Lines that are not wrapped and scroll sideways, by themselves to the place the reader was taken to.
struct SidewaysText: View {
    let text: Text
    let inset: CGFloat
    @State private var position = ScrollPosition(edge: .leading)
    @State private var width: CGFloat = 0
    @State private var place: Place?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    /// From left to right, in lines so wide.
    private struct Place: Equatable { var from, to, of: CGFloat }

    var body: some View {
        ScrollView(.horizontal) {
            text
                .fixedSize()
                .textSelection(.enabled)
                .padding(inset)
                .overlayPreferenceValue(Text.LayoutKey.self) { texts in
                    GeometryReader { proxy in
                        let found = FoundHere.place(texts, proxy).map { Place(from: $0.minX, to: $0.maxX, of: proxy.size.width) }
                        Color.clear.onChange(of: found, initial: true) { place = found }
                    }
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
                }
        }
        .scrollPosition($position)
        .scrollIndicators(.hidden)
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
        .onChange(of: place) { bring() }
        .onChange(of: width) { bring() }
    }

    private func bring() {
        guard let place, width > 0 else { return }
        let x = place.to + inset <= width ? 0 : max(0, min((place.from + place.to - width) / 2, place.of - width))
        withAnimation(reduceMotion ? nil : Theme.ease) { position.scrollTo(x: x) }
    }
}

extension AttributedString {
    /// The place the reader is at is ink, the others are grey. Never orange: that is an agent that needs you.
    func marking(_ found: ChatFound?) -> AttributedString {
        guard let found else { return self }
        var out = self
        for place in found.places(in: String(characters)) { out.mark(place.range, isHere: place.isHere) }
        return out
    }

    /// `range` counts Unicode scalars.
    fileprivate func scalars(_ range: Range<Int>) -> Range<AttributedString.Index> {
        let from = unicodeScalars.index(startIndex, offsetBy: range.lowerBound)
        return from ..< unicodeScalars.index(from, offsetBy: range.count)
    }

    /// `range` counts Unicode scalars.
    fileprivate mutating func mark(_ range: Range<Int>, isHere: Bool) {
        let range = scalars(range)
        self[range].backgroundColor = isHere ? Theme.ink : Theme.ink.opacity(0.22)
        if isHere { self[range].foregroundColor = Theme.surface }
    }
}
