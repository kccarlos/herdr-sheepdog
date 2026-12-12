import AppKit
import Foundation
import SheepdogKit

/// Answers a factory question from this Mac (docs/dev/design/herdr-app.md
/// section 5). The panel's **Answer…** opens `sheepdog://answer/<id>`; the
/// link names only the question. The question, its words and its options are
/// read from the daemon; the owner's pick goes out as this Mac's paired device,
/// which the daemon's own rule then checks. A question that is closed sends
/// nothing.

/// What the alert shows for one question, and which option a button means.
/// "Not now" is the first button, so the default (Return) answers nothing.
public struct FactoryAnswerPrompt: Equatable {
    public static let notNow = "Not now"
    public let title: String, message: String, buttons: [String]
    private let options: [Int]

    public init(_ question: PendingAction) {
        let text = [question.summary, question.question].compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }.first { !$0.isEmpty }
        title = text ?? "A factory question is waiting for you."
        let project = question.factory?.project ?? ""
        message = project.isEmpty ? "Your answer goes to the factory." : "Your answer goes to the factory project \(project)."
        let list = question.options ?? []
        buttons = [Self.notNow] + list.map { ($0.title ?? $0.label) + ($0.isRecommended ? " (recommended)" : "") }
        options = list.map(\.index)
    }

    /// The daemon's option index for button `n` (0 is the first), nil for "Not now".
    public func option(forButton n: Int) -> Int? {
        n >= 1 && n <= options.count ? options[n - 1] : nil
    }
}

/// Reads a factory question from the daemon and sends the owner's answer.
public final class FactoryAnswerClient {
    public enum Outcome: Equatable { case answered, closed }
    private let locator: DaemonLocating; let sessions: BrowserPairingSessionProviding; private let urlSession: URLSession

    public init(locator: DaemonLocating, sessions: BrowserPairingSessionProviding, urlSession: URLSession? = nil) {
        self.locator = locator; self.sessions = sessions
        self.urlSession = urlSession ?? URLSession(configuration: DeviceCredentials.ephemeral(timeout: 8))
    }

    /// The open factory question with this id, nil when it is closed. Loopback reads need no
    /// ticket, so opening a link enrols nothing.
    public func question(id: String) async throws -> PendingAction? {
        guard let url = locator.endpoint.url(path: "/api/state") else { throw BrowserPairingError.daemonDown }
        let (data, response) = try await BrowserPairingError.run { try await urlSession.data(from: url) }
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        guard status == 200 else { throw BrowserPairingError.serverError(status: status, message: "") }
        struct Listed: Decodable { var questions: [PendingAction]? }
        let listed = try DaemonClient.decoder.decode(Listed.self, from: data)
        return (listed.questions ?? []).first { $0.id == id && $0.factory != nil }
    }

    /// `POST /api/pending/answer` as this Mac's paired device.
    public func answer(id: String, option: Int) async throws -> Outcome {
        guard let base = locator.endpoint.url(path: ""), let url = locator.endpoint.url(path: "/api/pending/answer") else {
            throw BrowserPairingError.daemonDown
        }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try JSONSerialization.data(withJSONObject: ["id": id, "option": option] as [String: Any])
        let (data, status) = try await DeviceRequest(sessions: sessions, urlSession: urlSession).send(req, base: base)
        if status == 409 { return .closed }
        guard status == 200 else {
            let obj = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] ?? [:]
            throw BrowserPairingError.serverError(status: status, message: obj["error"] as? String ?? "")
        }
        return .answered
    }
}

/// What the owner sees: the question, "Pair it again?", and how it went.
@MainActor
public protocol FactoryAnswerPresenting: AnyObject {
    /// The button pressed, 0 for the first.
    func ask(_ prompt: FactoryAnswerPrompt) -> Int
    /// A repeated link for the question already on screen: bring it forward.
    func focus()
    func confirmPairAgain() -> Bool
    func show(title: String, message: String)
}

@MainActor
public final class FactoryAnswerFlow {
    static let closed = (title: "This question is closed", message: "It was answered or has gone. Nothing was sent.")
    private let client: FactoryAnswerClient; private let presenter: FactoryAnswerPresenting; private let log: AppLogging
    /// One flow per question: a double click or a looping program opens one alert, not a stack.
    private var inFlight: Set<String> = []

    public init(client: FactoryAnswerClient, presenter: FactoryAnswerPresenting, log: AppLogging) {
        self.client = client; self.presenter = presenter; self.log = log
    }

    public func open(id: String) async {
        guard inFlight.insert(id).inserted else { return presenter.focus() }
        defer { inFlight.remove(id) }
        do {
            guard let question = try await client.question(id: id) else { return presenter.show(title: Self.closed.title, message: Self.closed.message) }
            let prompt = FactoryAnswerPrompt(question)
            let pressed = presenter.ask(prompt)
            guard let option = prompt.option(forButton: pressed) else { return }
            await send(id: id, option: option, label: prompt.buttons[pressed], again: true)
        } catch {
            fail(error)
        }
    }

    private func send(id: String, option: Int, label: String, again: Bool) async {
        do {
            switch try await client.answer(id: id, option: option) {
            case .answered: presenter.show(title: "Answered", message: "You chose \(label).")
            case .closed: presenter.show(title: Self.closed.title, message: Self.closed.message)
            }
        } catch BrowserPairingError.removed where again {
            guard presenter.confirmPairAgain() else { return }
            client.sessions.pairAgain()
            await send(id: id, option: option, label: label, again: false)
        } catch {
            fail(error)
        }
    }

    private func fail(_ error: Error) {
        let failure = BrowserPairingError.map(error)
        log.log("factory answer failed: \(failure.title)")
        let title = failure == .daemonDown ? failure.title : "Sheepdog couldn't send your answer"
        presenter.show(title: title, message: failure.message.replacingOccurrences(of: "choose Pair browser… again", with: "press Answer… again in the panel"))
    }
}

@MainActor
public final class FactoryAnswerAlertPresenter: FactoryAnswerPresenting {
    private let pairing = BrowserPairingAlertPresenter()
    public init() {}

    public func ask(_ prompt: FactoryAnswerPrompt) -> Int {
        NSApp?.activate(ignoringOtherApps: true)
        let alert = Self.makeAlert(prompt)
        // Escape is Not now. AppKit gives Escape to a button titled "Cancel" and
        // Cmd-D to "Don't Save", and an option may carry either label.
        let escape = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { event in
            guard event.keyCode == 53 else { return event }
            NSApp.stopModal(withCode: .alertFirstButtonReturn)
            return nil
        }
        defer { escape.map(NSEvent.removeMonitor) }
        return alert.runModal().rawValue - NSApplication.ModalResponse.alertFirstButtonReturn.rawValue
    }

    /// Not now first, the default (Return); no option button has a key. Not now
    /// also takes the focus, so with Keyboard navigation on a Space typed as the
    /// alert opens presses Not now, never an option.
    static func makeAlert(_ prompt: FactoryAnswerPrompt) -> NSAlert {
        let alert = NSAlert()
        alert.alertStyle = .informational; alert.messageText = prompt.title; alert.informativeText = prompt.message
        prompt.buttons.forEach { alert.addButton(withTitle: $0) }
        for (n, button) in alert.buttons.enumerated() {
            button.keyEquivalent = n == 0 ? "\r" : ""
            button.keyEquivalentModifierMask = []
        }
        alert.layout()
        alert.window.initialFirstResponder = alert.buttons.first
        return alert
    }

    public func focus() {
        NSApp?.activate(ignoringOtherApps: true)
        NSApp?.modalWindow?.makeKeyAndOrderFront(nil)
    }

    public func confirmPairAgain() -> Bool { pairing.confirmPairAgain() }

    public func show(title: String, message: String) {
        _ = BrowserPairingAlertPresenter.runAlert(.informational, title: title, message: message, accessory: nil, buttons: ["OK"])
    }
}
