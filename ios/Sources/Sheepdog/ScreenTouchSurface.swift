import RemoteDesktopCore
import RemoteDesktopInteraction
import SheepdogKit
import SwiftUI
import UIKit

extension View {
    /// The touch layer over the Mac's picture (board 5's gestures). The
    /// session view (PR 6) puts this on its renderer host and wires
    /// `input.onViewportChanged` to the renderer's geometry and
    /// `input.onPointerMoved` to its local pointer; this layer reports the
    /// view's size and safe area to `input`, never the keyboard.
    func screenTouchInput(_ input: ScreenTouchInput, computerName: String) -> some View {
        overlay {
            ScreenTouchSurface(input: input, computerName: computerName)
                .ignoresSafeArea(.keyboard)
        }
    }
}

extension ScreenTouchInput {
    /// A session's touch input, each event sent marked for the TouchToFrame
    /// measurement (`Signposts.marks()`).
    convenience init<Interval>(sink: any InputSink, marks: ScreenFrameMarks<Interval>) {
        self.init(sink: sink, inputSent: { marks.inputSent() })
    }
}

struct ScreenTouchSurface: UIViewRepresentable {
    let input: ScreenTouchInput
    let computerName: String

    func makeUIView(context: Context) -> ScreenTouchView {
        let view = ScreenTouchView()
        view.input = input
        input.onFeedback = { [weak view] in view?.play($0) }
        return view
    }

    func updateUIView(_ view: ScreenTouchView, context: Context) {
        // Board 10: VoiceOver users touch the picture directly and drive the
        // Mac with its keys and shortcuts.
        view.accessibilityLabel = "\(computerName)'s screen"
        if view.input !== input {
            view.input?.cancel()
            view.input = input
            input.onFeedback = { [weak view] in view?.play($0) }
            view.setNeedsLayout()
        }
    }

    static func dismantleUIView(_ view: ScreenTouchView, coordinator: ()) {
        view.input?.cancel()
    }
}

/// Hands UIKit's touches to `ScreenTouchInput`: one batch per callback (two
/// fingers landing or moving together arrive together), each finger with a
/// stable id from began to ended, on `UITouch.timestamp`'s clock (system
/// uptime, the input's default `now`).
final class ScreenTouchView: UIView {
    var input: ScreenTouchInput?
    private var ids: [ObjectIdentifier: Int] = [:]
    private var nextID = 0
    private let light = UIImpactFeedbackGenerator(style: .light)
    private let medium = UIImpactFeedbackGenerator(style: .medium)

    override init(frame: CGRect) {
        super.init(frame: frame)
        isMultipleTouchEnabled = true
        backgroundColor = .clear
        isAccessibilityElement = true
        accessibilityTraits = .allowsDirectInteraction
        NotificationCenter.default.addObserver(
            self, selector: #selector(letGo), name: UIApplication.willResignActiveNotification, object: nil)
    }

    required init?(coder: NSCoder) { nil }

    override func layoutSubviews() {
        super.layoutSubviews()
        let insets = safeAreaInsets
        input?.layout(
            viewSize: ViewSize(width: bounds.width, height: bounds.height),
            safeAreaInsets: ViewInsets(top: insets.top, left: insets.left, bottom: insets.bottom, right: insets.right),
            deviceScale: traitCollection.displayScale)
    }

    override func safeAreaInsetsDidChange() {
        super.safeAreaInsetsDidChange()
        setNeedsLayout()
    }

    override func willMove(toWindow newWindow: UIWindow?) {
        super.willMove(toWindow: newWindow)
        if newWindow == nil { letGo() }
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .began) }
    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .moved) }
    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .ended) }
    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .cancelled) }

    func play(_ feedback: InteractionEffect.Feedback) {
        switch feedback {
        case .longPress, .dragBegan: medium.impactOccurred()
        case .secondaryClick, .click, .dragEnded: light.impactOccurred()
        }
    }

    /// Nothing stays held on the Mac when the app or the view goes away.
    @objc private func letGo() {
        ids = [:]
        input?.cancel()
    }

    private func forward(_ touches: Set<UITouch>, _ phase: TouchSample.Phase) {
        let samples = touches.map { touch -> TouchSample in
            let key = ObjectIdentifier(touch)
            let id = ids[key] ?? nextID
            if ids[key] == nil { nextID += 1 }
            ids[key] = phase == .ended || phase == .cancelled ? nil : id
            let point = touch.location(in: self)
            return TouchSample(id: id, phase: phase, location: ViewPoint(x: point.x, y: point.y), timestamp: touch.timestamp)
        }
        input?.handle(samples)
    }
}
