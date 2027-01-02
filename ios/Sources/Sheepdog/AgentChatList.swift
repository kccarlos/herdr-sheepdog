import SheepdogKit
import SwiftUI
import UIKit
import UIKit.UIGestureRecognizerSubclass

/// The chat's rows on a UICollectionView, with SwiftUI in the cells. Not a `LazyVStack` as the
/// conversation has: that one guesses the height of the rows it has not drawn, has come up blank
/// (`BlankWatch`), and moves what the reader sees when rows come in above. Here every row that
/// crosses the bounds is built in the same layout pass, and the offset is ours to put right.
struct AgentChatList: UIViewControllerRepresentable {
    let rows: [AgentChatRow]
    let chat: AgentChatController
    let agent: String
    /// The height of the line over the list that comes and goes (`OfflineBar`).
    var top: CGFloat = 0
    let show: (AgentChatItem.Picture) -> Void

    func makeUIViewController(context: Context) -> AgentChatListController {
        let list = AgentChatListController(chat: chat)
        list.take(self)
        // A new list opens at the end, wherever the one before it was left.
        Task { chat.endReached(list.follows) }
        return list
    }

    func updateUIViewController(_ list: AgentChatListController, context: Context) {
        list.take(self)
        list.isCovered = context.environment.chatIsCovered
    }
}

extension EnvironmentValues {
    /// Something lies over the chat. `accessibilityHidden` does not reach the cells of a UIKit list: VoiceOver
    /// found the row under the finger in the chat, not the one it was on.
    @Entry var chatIsCovered = false
}

/// Says when its rows get another width, and when a layout pass is over.
private final class AgentChatCollectionView: UICollectionView {
    var beforeNewWidth: (() -> Void)?
    var afterLayout: (() -> Void)?
    private var width: CGFloat = 0

    override func layoutSubviews() {
        if width > 0, abs(bounds.width - width) > 0.5 { beforeNewWidth?() }
        width = bounds.width
        super.layoutSubviews()
        afterLayout?()
    }
}

/// Keeps a pull on the chat from closing the window. The phone's window zooms open, and that
/// transition closes it again when a list at its top is pulled down: where a reader pulls for
/// earlier messages. It only goes first: the list scrolls as before, and a drag sideways still goes back.
private final class AgentChatPullGuard: UIPanGestureRecognizer, UIGestureRecognizerDelegate {
    static func make() -> AgentChatPullGuard {
        let pull = AgentChatPullGuard(target: nil, action: nil)
        pull.cancelsTouchesInView = false
        pull.delaysTouchesEnded = false
        pull.delegate = pull
        return pull
    }

    private func isInList(_ other: UIGestureRecognizer) -> Bool {
        guard let list = view, let place = other.view else { return false }
        return place.isDescendant(of: list)
    }

    func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        let speed = velocity(in: view)
        return abs(speed.y) > abs(speed.x)
    }

    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool { isInList(other) }

    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldBeRequiredToFailBy other: UIGestureRecognizer) -> Bool {
        other is UIPanGestureRecognizer && !(other is UIScreenEdgePanGestureRecognizer) && !isInList(other)
    }
}

/// Notes when a finger comes down and when it leaves, for the buttons that must not take a touch from
/// before they changed (`OutboxTouch`). It sees each touch at once, where a button in a list hears of it
/// only later, and never takes one.
private final class AgentChatTouchClock: UIGestureRecognizer, UIGestureRecognizerDelegate {
    var down: (() -> Void)?
    var up: (() -> Void)?
    private var fingers = 0

    static func make() -> AgentChatTouchClock {
        let clock = AgentChatTouchClock(target: nil, action: nil)
        clock.cancelsTouchesInView = false
        clock.delaysTouchesBegan = false
        clock.delaysTouchesEnded = false
        clock.delegate = clock
        return clock
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
        fingers += touches.count
        down?()
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent) { left(touches) }
    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent) { left(touches) }

    private func left(_ touches: Set<UITouch>) {
        fingers = max(0, fingers - touches.count)
        guard fingers == 0 else { return }
        up?()
        state = .failed
    }

    override func reset() {
        super.reset()
        if fingers > 0 { up?() }
        fingers = 0
    }

    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool { true }
}

/// Holds the list at its end while the reader is there, and the reader's place everywhere else.
@MainActor
final class AgentChatListController: UIViewController, UICollectionViewDelegate {
    private let chat: AgentChatController
    private var agent = ""
    private var showPicture: (AgentChatItem.Picture) -> Void = { _ in }

    private lazy var list = AgentChatCollectionView(frame: .zero, collectionViewLayout: AgentChatListController.layout())
    /// VoiceOver does not see it.
    var isCovered = false {
        didSet { if isCovered != oldValue { list.accessibilityElementsHidden = isCovered } }
    }
    private var source: UICollectionViewDiffableDataSource<Int, String>!
    private var ids: [String] = []
    private var rows: [String: AgentChatRow] = [:]

    /// The list stays at its end as the chat grows. Only the reader changes it.
    private(set) var follows = true
    private var saidAtEnd = true
    /// The offset is being moved here, not by the reader.
    private var isAdjusting = false
    /// The row that was tapped open or shut: it stays under the finger.
    private var heldRow: String?
    private var placeBeforeNewWidth: Place?
    /// The sizes the last layout pass left: with others, UIKit moves the offset itself.
    private var settled = (content: CGFloat(0), bounds: CGFloat(0))
    private var lastOffset: CGFloat = 0
    /// What stands over the list and moves it down.
    private var top: CGFloat = 0
    /// Where find in the chat has taken the reader: a row, and how far down in it, from 0 to 1. It stays in
    /// sight when a card or the keyboard takes room, until the reader goes on.
    private var found: (row: String, part: CGFloat, hit: ChatFinder.Hit?)?
    /// Where the row says that a place stands: `part` is a guess, by the number of letters.
    private var standing: (row: String, at: AgentChatRowView.Stands)?
    private var standsAnew = false
    /// The way there, while it is on the screen.
    private var glide: (link: CADisplayLink, began: CFTimeInterval, by: CGFloat, gone: CGFloat)?

    static let readable: CGFloat = 680
    /// Nearer the end than this counts as the end for the Latest button.
    private static let endSlack: CGFloat = 40
    /// A drag that ends nearer than this follows again.
    private static let followSlack: CGFloat = 8
    /// Nearer the first row than this, the page before it is asked for.
    private static let topReach: CGFloat = 700
    /// A place found keeps so much free over it and under it.
    private static let foundOver: CGFloat = 24, foundUnder: CGFloat = 72
    private static let glideTime: CFTimeInterval = 0.2

    init(chat: AgentChatController) {
        self.chat = chat
        super.init(nibName: nil, bundle: nil)
        // Turning an iPad makes the whole window's views anew (`SplitStyle`): the one still on the screen
        // knows where the reader is.
        if let last = chat.list, last.isViewLoaded, last.view.window != nil, !last.follows {
            placeBeforeNewWidth = last.place()
            (follows, saidAtEnd) = (false, false)
        }
        chat.list = self
    }

    @available(*, unavailable) required init?(coder: NSCoder) { fatalError() }

    private static func layout() -> UICollectionViewLayout {
        UICollectionViewCompositionalLayout { _, environment in
            let size = NSCollectionLayoutSize(widthDimension: .fractionalWidth(1), heightDimension: .estimated(160))
            let group = NSCollectionLayoutGroup.vertical(layoutSize: size, subitems: [NSCollectionLayoutItem(layoutSize: size)])
            let section = NSCollectionLayoutSection(group: group)
            // The iPad reads in a column, not edge to edge.
            let side = max(16, (environment.container.effectiveContentSize.width - AgentChatListController.readable) / 2)
            section.contentInsets = NSDirectionalEdgeInsets(top: 4, leading: side, bottom: 12, trailing: side)
            return section
        }
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .clear
        list.frame = view.bounds
        list.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        list.backgroundColor = .clear
        list.alwaysBounceVertical = true
        list.allowsSelection = false
        list.keyboardDismissMode = .onDrag
        // SwiftUI lays the chat out clear of the bars.
        list.contentInsetAdjustmentBehavior = .never
        list.accessibilityIdentifier = "agentChat.list"
        list.delegate = self
        list.addGestureRecognizer(AgentChatPullGuard.make())
        let clock = AgentChatTouchClock.make()
        clock.down = { [chat] in chat.touch.down(at: Date()) }
        clock.up = { [chat] in chat.touch.up(at: Date()) }
        list.addGestureRecognizer(clock)
        list.beforeNewWidth = { [weak self] in
            guard let self, !self.follows else { return }
            self.placeBeforeNewWidth = self.place()
        }
        list.afterLayout = { [weak self] in self?.laidOut() }
        view.addSubview(list)

        let cells = UICollectionView.CellRegistration<UICollectionViewCell, String> { [weak self] cell, _, id in
            guard let self, let row = self.rows[id] else { return }
            cell.backgroundConfiguration = .clear()
            cell.contentConfiguration = UIHostingConfiguration {
                // A cell is used again for another row: its state must not be.
                AgentChatRowView(row: row, agent: self.agent, chat: self.chat, show: self.showPicture).id(id)
            }
            .margins(.all, 0)
            // Else no row is lower than 44 points, a time or a notice included.
            .minSize(width: 0, height: 0)
        }
        source = UICollectionViewDiffableDataSource<Int, String>(collectionView: list) { list, indexPath, id in
            list.dequeueConfiguredReusableCell(using: cells, for: indexPath, item: id)
        }
        draw(changed: [])
    }

    // MARK: - Rows

    func take(_ next: AgentChatList) {
        showPicture = next.show
        moved(down: next.top - top)
        top = next.top
        // Once this pass is on the screen.
        defer { DispatchQueue.main.async { [chat] in chat.drawn(next.rows) } }
        let renamed = agent != next.agent
        agent = next.agent
        // An id met twice is drawn once: a snapshot traps on the second.
        var seen = Set<String>()
        let unique = next.rows.filter { seen.insert($0.id).inserted }
        let changed = unique.filter { row in rows[row.id].map { renamed || $0 != row } ?? false }.map(\.id)
        let held = heldRow
        heldRow = nil
        guard !changed.isEmpty || unique.map(\.id) != ids else { return }
        rows = Dictionary(unique.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        ids = unique.map(\.id)
        guard isViewLoaded else { return }
        if held != nil { follows = false }
        let place: Place? = follows ? nil : self.place(at: held)
        let isLaidOut = list.bounds.height > 0
        adjusting {
            draw(changed: changed)
            if isLaidOut { list.layoutIfNeeded() }
        }
        guard isLaidOut else { return }
        if follows { goToEnd() } else if let place { restore(place) }
        if held != nil, distanceToEnd <= 1, chat.mayFollow { follows = true }
        drawAgain(changed)
        report()
    }

    /// SwiftUI hands over the rows in the middle of its own update. A cell that is changed there gets its
    /// new height, but what is new in it gets no layer before the cell's next layout, which came only
    /// with the next change: a hole stood where a message's line and buttons were to be. So these cells
    /// are laid out once more, in the same frame, after that update.
    private func drawAgain(_ changed: [String]) {
        for id in changed {
            if let path = source.indexPath(for: id) { list.cellForItem(at: path)?.contentView.setNeedsLayout() }
        }
    }

    private func draw(changed: [String]) {
        var snapshot = NSDiffableDataSourceSnapshot<Int, String>()
        snapshot.appendSections([0])
        snapshot.appendItems(ids, toSection: 0)
        snapshot.reconfigureItems(changed)
        source.apply(snapshot, animatingDifferences: false)
    }

    /// The line over the list came or went: the words stay where they are, and the list gives the room.
    private func moved(down by: CGFloat) {
        guard by != 0, isViewLoaded, !follows, list.bounds.height > 0 else { return }
        adjusting { list.contentOffset.y = min(max(0, list.contentOffset.y + by), max(0, endOffset + max(0, by))) }
    }

    // MARK: - Where the reader is

    private var isMoving: Bool { list.isTracking || list.isDragging || list.isDecelerating }
    private var endOffset: CGFloat { max(0, list.contentSize.height + list.contentInset.bottom - list.bounds.height) }

    /// Room under the last rows while `topRow` is to stand at the top and too little follows it. It goes
    /// as more comes.
    private func makeRoom() {
        var room: CGFloat = 0
        if let top = chat.topRow, let path = source.indexPath(for: top), let row = list.layoutAttributesForItem(at: path)?.frame {
            room = max(0, list.bounds.height - (list.contentSize.height - row.minY))
        }
        if abs(room - list.contentInset.bottom) > 0.5 { list.contentInset.bottom = room }
    }
    private var distanceToEnd: CGFloat { endOffset - list.contentOffset.y }

    /// The rows on screen, top first, and how far below the top edge each was.
    private struct Place { var rows: [(id: String, y: CGFloat, height: CGFloat)] }

    private func place(at row: String? = nil) -> Place {
        let top = list.contentOffset.y
        let onScreen = list.visibleCells
            .compactMap { cell -> (id: String, y: CGFloat, height: CGFloat)? in
                guard let path = list.indexPath(for: cell), let id = source.itemIdentifier(for: path) else { return nil }
                return (id: id, y: cell.frame.minY - top, height: cell.frame.height)
            }
            .sorted { $0.y < $1.y }
        guard let row, let held = onScreen.first(where: { $0.id == row }) else { return Place(rows: onScreen) }
        return Place(rows: [held] + onScreen)
    }

    /// Puts the first of the place's rows that is still there back where it was, again as the rows
    /// around it take their real heights. With another width a row that begins over the edge has its words in
    /// other lines: then the same part of it stands at the edge.
    private func restore(_ place: Place, isNewWidth: Bool = false) {
        adjusting {
            for _ in 0 ..< 4 {
                guard let row = place.rows.first(where: { $0.id != AgentChatRow.older.id && rows[$0.id] != nil }),
                      let path = source.indexPath(for: row.id), let frame = list.layoutAttributesForItem(at: path)?.frame else { return }
                let y = isNewWidth && row.y < 0 && row.height > 0 ? row.y * frame.height / row.height : row.y
                let target = min(max(0, frame.minY - y), endOffset)
                guard abs(target - list.contentOffset.y) > 0.5 else { return }
                // The property, not setContentOffset: a finger or a fling keeps its hold.
                list.contentOffset.y = target
                list.layoutIfNeeded()
            }
        }
    }

    /// To the end, and still there once the rows that came into view have their real heights.
    private func goToEnd() {
        adjusting {
            for _ in 0 ..< 8 {
                makeRoom()
                list.setContentOffset(CGPoint(x: 0, y: endOffset), animated: false)
                list.layoutIfNeeded()
                if abs(distanceToEnd) <= 0.5 { return }
            }
        }
    }

    private func adjusting(_ move: () -> Void) {
        let outer = isAdjusting
        isAdjusting = true
        move()
        isAdjusting = outer
        lastOffset = list.contentOffset.y
        settled = (list.contentSize.height, list.bounds.height)
    }

    /// After every layout pass: the keyboard, a picture that got its size, another width.
    private func laidOut() {
        guard !isAdjusting, !ids.isEmpty, list.bounds.height > 0 else { return }
        if follows {
            if !isMoving {
                adjusting { makeRoom() }
                if abs(distanceToEnd) > 0.5 { goToEnd() }
            }
        } else if let place = placeBeforeNewWidth {
            restore(place, isNewWidth: true)
        } else if found != nil, glide == nil, standsAnew || abs(settled.bounds - list.bounds.height) > 0.5 {
            bringFound()
        }
        placeBeforeNewWidth = nil
        settled = (list.contentSize.height, list.bounds.height)
        report()
    }

    private func report() {
        let atEnd = distanceToEnd <= Self.endSlack
        if atEnd != saidAtEnd {
            saidAtEnd = atEnd
            // Not inside a layout pass, which can be SwiftUI's own update.
            Task { [chat] in chat.endReached(atEnd) }
        }
        if list.contentOffset.y < Self.topReach { chat.nearsTop(byReader: !follows) }
        if distanceToEnd < Self.topReach, chat.away != nil { chat.widen(1) }
    }

    // MARK: - A place that was found

    /// To this row, which the chat has: in 200 ms, and farther than two screens without movement.
    func go(to row: String, part: CGFloat, hit: ChatFinder.Hit? = nil, calm: Bool) {
        guard isViewLoaded else { return }
        endGlide()
        follows = false
        // The rows can be newer than what SwiftUI has handed over.
        take(AgentChatList(rows: chat.rows, chat: chat, agent: agent, top: top, show: showPicture))
        found = (row, part, hit)
        guard list.bounds.height > 0, let target = wayToFound() else { return }
        let by = target - list.contentOffset.y
        if calm || abs(by) > 2 * list.bounds.height {
            bringFound()
            report()
        } else {
            let link = CADisplayLink(target: self, selector: #selector(glides(_:)))
            glide = (link, CACurrentMediaTime(), by, 0)
            link.add(to: .main, forMode: .common)
        }
    }

    /// The row has drawn the place, or has it elsewhere now.
    func stands(_ at: AgentChatRowView.Stands, in row: String) {
        standing = (row, at)
        guard found?.row == row, found?.hit == at.hit else { return }
        standsAnew = true
        list.setNeedsLayout()
    }

    /// Where the place is, in the list's content.
    private var foundPlace: (from: CGFloat, to: CGFloat)? {
        guard let found, let path = source.indexPath(for: found.row), let frame = list.layoutAttributesForItem(at: path)?.frame else { return nil }
        if let standing, standing.row == found.row, standing.at.hit == found.hit { return (frame.minY + standing.at.from, frame.minY + standing.at.to) }
        let y = frame.minY + found.part * frame.height
        return (y, y)
    }

    /// How far below the list's top edge the place is that the row has drawn; nil before that.
    var foundInSight: ClosedRange<CGFloat>? {
        guard let standing, standing.at.hit == found?.hit, let place = foundPlace else { return nil }
        return place.from - list.contentOffset.y ... place.to - list.contentOffset.y
    }

    /// The offset that shows the place in the middle; nil when it is in sight already.
    private func wayToFound() -> CGFloat? {
        guard let (from, to) = foundPlace else { return nil }
        // Between a card and the keyboard there can be room for one line: then it gets all of it.
        let height = list.bounds.height, free = max(0, height - (to - from))
        let over = min(Self.foundOver, free / 2), under = min(Self.foundUnder, free / 2)
        let top = from - list.contentOffset.y, end = to - list.contentOffset.y
        if top >= over - 0.5, end <= height - under + 0.5 { return nil }
        let target = min(max(0, (from + to - height) / 2), endOffset)
        return abs(target - list.contentOffset.y) > 0.5 ? target : nil
    }

    /// Without movement, again as the rows that came into view take their real heights.
    private func bringFound() {
        standsAnew = false
        adjusting {
            for _ in 0 ..< 6 {
                guard let target = wayToFound() else { return }
                list.contentOffset.y = target
                list.layoutIfNeeded()
            }
        }
    }

    /// Step by step from where it is: older messages can come in above meanwhile.
    @objc private func glides(_ link: CADisplayLink) {
        guard var now = glide else { return link.invalidate() }
        let part = min(1, max(0, (CACurrentMediaTime() - now.began) / Self.glideTime))
        let to = now.by * CGFloat(1 - pow(1 - part, 4))
        adjusting { list.contentOffset.y = min(max(0, list.contentOffset.y + to - now.gone), endOffset) }
        now.gone = to
        glide = now
        guard part >= 1 else { return }
        endGlide()
        bringFound()
        report()
    }

    private func endGlide() {
        glide?.link.invalidate()
        glide = nil
    }

    /// The reader goes on by hand.
    private func letGo() {
        endGlide()
        found = nil
        guard chat.holdsPlace else { return }
        chat.letGo()
        saidAtEnd = false
    }

    // MARK: - What the chat asks for

    func scrollToEnd() {
        endGlide()
        found = nil
        follows = true
        guard isViewLoaded, !ids.isEmpty, list.bounds.height > 0 else { return }
        goToEnd()
        report()
    }

    /// The row was tapped and is about to change its height.
    func hold(_ row: String) { heldRow = row }

    // MARK: - Scrolling

    func scrollViewWillBeginDragging(_ scrollView: UIScrollView) {
        follows = false
        letGo()
    }

    func scrollViewShouldScrollToTop(_ scrollView: UIScrollView) -> Bool {
        follows = false
        letGo()
        return true
    }

    func scrollViewDidScroll(_ scrollView: UIScrollView) {
        guard !isAdjusting else { return }
        let offset = scrollView.contentOffset.y
        let sameSize = settled.content == scrollView.contentSize.height && settled.bounds == scrollView.bounds.height
        // Up without a drag: VoiceOver, a trackpad, the keyboard.
        if follows, sameSize, offset < lastOffset - 1, distanceToEnd > Self.endSlack { follows = false }
        if sameSize, abs(offset - lastOffset) > 1 { letGo() }
        lastOffset = offset
        if sameSize { report() }
    }

    func scrollViewDidEndDragging(_ scrollView: UIScrollView, willDecelerate decelerate: Bool) {
        if !decelerate { cameToRest() }
    }

    func scrollViewDidEndDecelerating(_ scrollView: UIScrollView) { cameToRest() }
    func scrollViewDidEndScrollingAnimation(_ scrollView: UIScrollView) { cameToRest() }

    /// At rest at the end, the list follows again, however it got there.
    private func cameToRest() {
        if distanceToEnd <= Self.followSlack, chat.mayFollow { follows = true }
        list.setNeedsLayout()
    }
}
