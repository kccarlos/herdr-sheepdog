/// Builds an `AgentWindowController` on first use and keeps it in the
/// view's `@State`. `@StateObject` took an autoclosure and ran it once;
/// a `@State` initial value is built on every `init` of the view, and a
/// controller owns a terminal surface, so only this small box is.
@MainActor
final class LazyWindow {
    private var make: (() -> AgentWindowController)?
    private var built: AgentWindowController?

    init(_ make: @escaping () -> AgentWindowController) { self.make = make }

    var controller: AgentWindowController {
        if let built { return built }
        let controller = make!()
        built = controller
        make = nil
        return controller
    }
}
