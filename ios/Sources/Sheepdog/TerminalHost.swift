import SheepdogKit
import SwiftUI
import UIKit

/// "Connecting…": a few placeholder rows where the terminal will be.
struct TerminalSkeleton: View {
    let name: String
    let reduceMotion: Bool
    var message: String?
    @State private var dim = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(Array([0.7, 0.45, 0.85, 0.3, 0.6].enumerated()), id: \.offset) { _, width in
                RoundedRectangle(cornerRadius: 4, style: .continuous)
                    .fill(Color(.tertiarySystemFill))
                    .frame(height: 10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .scaleEffect(x: width, y: 1, anchor: .leading)
            }
            Text(message ?? "Connecting to \(name)…")
                .font(.footnote)
                .foregroundStyle(.secondary)
                .padding(.top, 6)
        }
        .padding(16)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .opacity(dim ? 0.5 : 1)
        .onAppear {
            guard !reduceMotion, !debugNoAnimations else { return }
            withAnimation(.easeInOut(duration: 0.9).repeatForever(autoreverses: true)) { dim = true }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(message ?? "Connecting to \(name)")
        .accessibilityIdentifier("agentScreen.connecting")
    }
}

/// The renderer's view in SwiftUI. Its accessibility value (the visible
/// text) is set by the window's controller, at most twice a second, not
/// through SwiftUI.
struct TerminalHost: UIViewRepresentable {
    let surface: SwiftTermSurface
    /// Hidden from VoiceOver. Not by `.accessibilityHidden`: even with false it stretched the terminal's
    /// accessibility frame under the iPad's sidebar.
    var covered = false

    func makeUIView(context: Context) -> UIView {
        let view = surface.view
        view.accessibilityIdentifier = "agentScreen.terminal"
        return view
    }

    func updateUIView(_ view: UIView, context: Context) { view.accessibilityElementsHidden = covered }

    static func dismantleUIView(_ view: UIView, coordinator: ()) {
        view.removeFromSuperview()
    }
}

extension Color {
    init(_ rgb: TerminalRGB) {
        self.init(red: Double(rgb.r) / 255, green: Double(rgb.g) / 255, blue: Double(rgb.b) / 255)
    }
}

/// The terminal's height while it is the one shown. Read only while the chat covers it, so a change
/// draws nothing anew in between.
@Observable
final class TerminalHeight {
    var value: CGFloat?
}
