import CoreGraphics

/// Side-by-side vs stacked board layout rule for regular-width iPad windows.
public struct FactoryBoardLayout: Equatable, Sendable {
    public static let minSideBySideWidth: CGFloat = 680
    public let sideBySide: Bool
    public let listWidth: CGFloat?

    public init(isRegular: Bool, isAccessibilitySize: Bool, availableWidth: CGFloat) {
        sideBySide = isRegular && !isAccessibilitySize && availableWidth >= Self.minSideBySideWidth
        listWidth = sideBySide ? min(340, max(280, ((availableWidth - 48) * 0.42).rounded(.down))) : nil
    }
}
