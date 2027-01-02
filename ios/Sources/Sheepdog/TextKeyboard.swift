import Combine
import SwiftUI
import UIKit

/// Whether typed keys go to text: a field, or anything else that takes them, as a terminal does.
/// Its own ⌘Z and letters are then not the app's.
@MainActor
enum TextKeyboard {
    fileprivate static weak var first: UIResponder?

    static var isTaken: Bool {
        first = nil
        // Without a target an action goes to the first responder.
        UIApplication.shared.sendAction(#selector(UIResponder.sheepdogIsFirst), to: nil, from: nil, for: nil)
        return first is UIKeyInput
    }

    /// A field was entered or left.
    static let changes = [UITextField.textDidBeginEditingNotification, UITextField.textDidEndEditingNotification,
                          UITextView.textDidBeginEditingNotification, UITextView.textDidEndEditingNotification]
}

private extension UIResponder {
    @objc func sheepdogIsFirst() { TextKeyboard.first = self }
}

/// ⌘Z for what stands on the screen, and only while no text has the keyboard: there it takes back
/// what was typed.
struct UndoKey: ViewModifier {
    let isOn: Bool
    let undo: () -> Void
    @State private var typing = false

    func body(content: Content) -> some View {
        content
            .background {
                // A button of its own: the one on the screen can be tapped while a field has the keyboard.
                Button("") { if !TextKeyboard.isTaken { undo() } }
                    .keyboardShortcut(typing || !isOn ? nil : KeyboardShortcut("z", modifiers: .command))
                    .opacity(0)
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
            }
            .onAppear { typing = TextKeyboard.isTaken }
            .onReceive(Publishers.MergeMany(TextKeyboard.changes.map { NotificationCenter.default.publisher(for: $0) })) { _ in
                // The field has the keyboard, or has let it go, once the notification is over.
                Task { typing = TextKeyboard.isTaken }
            }
    }
}
