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
    }

    required init?(coder: NSCoder) { nil }

    override func willMove(toWindow newWindow: UIWindow?) {
        super.willMove(toWindow: newWindow)
        if newWindow == nil { letGo() }
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .began) }
    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .moved) }
    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .ended) }
    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) { forward(touches, .cancelled) }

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
