import AppleScreenSharing
import RemoteDesktopCore
import RemoteDesktopInteraction
import RemoteDesktopRender
import RemoteDesktopTransport

/// The one place the app touches the vendored Marionette packages
/// (ios/Vendor/Marionette) for now, so that the build compiles and links
/// them. Nothing calls it yet; the screen-sharing view will replace it.
enum ScreenSharingLink {
    /// "Screen Sharing", from the back end's own descriptor.
    static var backendName: String { AppleScreenSharingBackend().descriptor.displayName }

    /// A direct path to the Mac's Screen Sharing server at `host`
    /// (its LAN or Tailscale address), on the back end's default port.
    static func directTransport(host: String) -> any TransportProvider {
        DirectTransportProvider(peer: Endpoint(host: host, port: AppleScreenSharingBackend().descriptor.defaultPort))
    }

    /// The Metal renderer a session's frames are drawn with.
    static func makeRenderer() -> DisplayRenderer { DisplayRenderer() }

    /// Turns touches into pointer events on the remote display.
    static let pointerInterpreter: PointerInterpreter.Type = PointerInterpreter.self
}
