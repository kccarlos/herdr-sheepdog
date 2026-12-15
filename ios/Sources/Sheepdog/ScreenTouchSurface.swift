import RemoteDesktopCore
import RemoteDesktopInteraction
import SheepdogKit
import SwiftUI
import UIKit

extension View {
    /// The touch layer over the renderer host (PR 6 wires `onViewportChanged`
    /// and `onPointerMoved` to the renderer). It covers what the picture
    /// covers, safe area included, so touches and the picture share one
    /// coordinate space; the session model lays the input out.
    func screenTouchInput(_ input: ScreenTouchInput, computerName: String) -> some View {
        overlay {
            ScreenTouchSurface(input: input, computerName: computerName)
                .ignoresSafeArea()
        }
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
        // Board 10: a direct-touch area for VoiceOver.
        view.accessibilityLabel = "\(computerName)'s screen"
        if view.input !== input {
            view.input?.cancel()
            view.input = input
            input.onFeedback = { [weak view] in view?.play($0) }
        }
    }

    static func dismantleUIView(_ view: ScreenTouchView, coordinator: ()) {
        view.input?.cancel()
    }
}

/// UIKit touches → `ScreenTouchInput`, one batch per callback, a stable id per finger.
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
        // An iPad's mouse or trackpad (board 17). None of these takes a finger.
        let hover = UIHoverGestureRecognizer(target: self, action: #selector(hovered))
        hover.allowedTouchTypes = [UITouch.TouchType.indirectPointer.rawValue as NSNumber]
        let scroll = UIPanGestureRecognizer(target: self, action: #selector(scrolled))
        scroll.allowedScrollTypesMask = .all
        scroll.allowedTouchTypes = []
        let pinch = UIPinchGestureRecognizer(target: self, action: #selector(pinched))
        pinch.allowedTouchTypes = []
        for recognizer in [hover, scroll, pinch] as [UIGestureRecognizer] {
            recognizer.cancelsTouchesInView = false
            recognizer.delaysTouchesEnded = false
            addGestureRecognizer(recognizer)
        }
        addInteraction(pointerInteraction)
    }

    private lazy var pointerInteraction = UIPointerInteraction(delegate: self)
    /// The picture's frame the hidden-pointer region was made for (review S2).
    private var regionFrame: CGRect?

    required init?(coder: NSCoder) { nil }

    override func willMove(toWindow newWindow: UIWindow?) {
        super.willMove(toWindow: newWindow)
        if newWindow == nil { letGo() }
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .began, event) }
    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .moved, event) }
    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .ended, event) }
    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .cancelled, event) }

    func play(_ feedback: InteractionEffect.Feedback) {
        #if DEBUG
        ScreenSessionLog.write("screen gesture \(feedback)")   // what the device UI tests did
        #endif
        switch feedback {
        case .longPress, .dragBegan: medium.impactOccurred()
        case .secondaryClick, .click, .dragEnded: light.impactOccurred()
        }
    }

    @objc private func letGo() {
        ids = [:]
        input?.cancel()
    }

    private func forward(_ touches: Set<UITouch>, _ phase: TouchSample.Phase, _ event: UIEvent?) {
        // A mouse or trackpad click is buttons on the one pointer, not a finger;
        // when it ends, nothing is held.
        if let click = touches.first(where: { $0.type == .indirectPointer }) {
            let at = viewPoint(click.location(in: self))
            switch phase {
            case .cancelled: input?.pointerCancelled()
            case .ended: input?.pointerButtons([], at: at)
            default: input?.pointerButtons(PointerButtons(event?.buttonMask ?? []), at: at)
            }
        }
        let samples = touches.filter { $0.type != .indirectPointer }.map { touch -> TouchSample in
            let key = ObjectIdentifier(touch)
            let id = ids[key] ?? nextID
            if ids[key] == nil { nextID += 1 }
            ids[key] = phase == .ended || phase == .cancelled ? nil : id
            return TouchSample(id: id, phase: phase, location: viewPoint(touch.location(in: self)), timestamp: touch.timestamp)
        }
        if !samples.isEmpty { input?.handle(samples) }
    }

    @objc private func hovered(_ hover: UIHoverGestureRecognizer) {
        guard hover.state == .began || hover.state == .changed else { return }
        // A zoom or pan moved the picture: the region where the pointer hides is made again.
        if let frame = input?.context.viewport.contentFrame,
           CGRect(x: frame.x, y: frame.y, width: frame.width, height: frame.height) != regionFrame {
            pointerInteraction.invalidate()
        }
        input?.pointerMoved(to: viewPoint(hover.location(in: self)))
    }

    /// Two fingers on a trackpad or a wheel, in steps.
    @objc private func scrolled(_ pan: UIPanGestureRecognizer) {
        let step = pan.translation(in: self)
        pan.setTranslation(.zero, in: self)
        let phase: ScrollEvent.Phase = switch pan.state {
        case .began: .began
        case .changed: .changed
        case .ended: .ended
        default: .cancelled
        }
        input?.pointerScroll(by: ViewVector(dx: step.x, dy: step.y), at: viewPoint(pan.location(in: self)),
                             phase: phase, isPrecise: true)
    }

    @objc private func pinched(_ pinch: UIPinchGestureRecognizer) {
        let ended = pinch.state != .began && pinch.state != .changed
        input?.pointerMagnify(by: pinch.scale, at: viewPoint(pinch.location(in: self)), ended: ended)
        pinch.scale = 1
    }

    private func viewPoint(_ point: CGPoint) -> ViewPoint { ViewPoint(x: point.x, y: point.y) }
}

/// The iPad's own pointer hides over the Mac's picture, where the Mac draws
/// its pointer, and shows over the black edges and the toolbar (decision 8).
extension ScreenTouchView: UIPointerInteractionDelegate {
    func pointerInteraction(_ interaction: UIPointerInteraction, regionFor request: UIPointerRegionRequest,
                            defaultRegion: UIPointerRegion) -> UIPointerRegion? {
        guard let frame = input?.context.viewport.contentFrame else { return nil }
        regionFrame = CGRect(x: frame.x, y: frame.y, width: frame.width, height: frame.height)
        let picture = regionFrame!.intersection(bounds)
        return picture.contains(request.location) ? UIPointerRegion(rect: picture) : nil
    }

    func pointerInteraction(_ interaction: UIPointerInteraction, styleFor region: UIPointerRegion) -> UIPointerStyle? {
        .hidden()
    }
}

extension PointerButtons {
    /// A mouse's buttons: primary, secondary and the middle one (button 3);
    /// the Mac gets no others.
    init(_ mask: UIEvent.ButtonMask) {
        self = []
        if mask.contains(.primary) { insert(.primary) }
        if mask.contains(.secondary) { insert(.secondary) }
        if mask.contains(.button(3)) { insert(.middle) }
    }
}
