import Foundation

/// Where the iPad's voice capsule goes when the detail cannot take it
/// (dev/reference/app-architecture.md, "The dock").
public enum IPadCapsulePlace {
    /// The capsule waits at the foot of the sidebar when a terminal is in
    /// front (its keys are at the detail's foot) or a page is pushed over
    /// the detail, and only while the sidebar shows: with the sidebar
    /// hidden there is none, a clean view.
    public static func sidebarDocks(rootTakesCapsule: Bool, pagePushed: Bool, sidebarShown: Bool) -> Bool {
        sidebarShown && (!rootTakesCapsule || pagePushed)
    }
}
