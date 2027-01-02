import Foundation

/// Which columns a project's page has on iPad, from the width of its own place: not the screen's, which the
/// sidebar and a call share. The detail is one thread, or what the lead wrote about a suggested one.
public enum ProjectColumns: Equatable, Sendable {
    case conversation
    /// "Where it stands", the threads and the notes beside it.
    case aside
    /// The detail beside it, this wide, the line between them included.
    case beside(CGFloat)
    /// The detail in its place.
    case detail

    /// From here on there is room for the conversation and the detail.
    public static let two: CGFloat = 780
    /// From here on the aside stands beside the conversation while nothing is open.
    public static let withAside: CGFloat = 960
    public static let asideWidth: CGFloat = 320
    /// The conversation is never narrower beside a detail.
    public static let conversationWidth: CGFloat = 400

    /// - Parameters:
    ///   - isLarge: one of the accessibility text sizes, which need the whole width.
    ///   - wantsAside: the aside was not hidden, and has something to show.
    public static func of(width: CGFloat, isLarge: Bool, isOpen: Bool, wantsAside: Bool) -> ProjectColumns {
        if isOpen {
            guard !isLarge, width >= two else { return .detail }
            return .beside(min(520, max(380, (width * 0.42).rounded()), width - conversationWidth))
        }
        return !isLarge && wantsAside && width >= withAside ? .aside : .conversation
    }

    /// What the detail takes from the conversation.
    public var detailWidth: CGFloat? { if case let .beside(width) = self { width } else { nil } }

    /// How the project stands is in the header: the line under it, which opens the threads, is not needed.
    public var hasLineInHeader: Bool { self == .aside || detailWidth != nil }
}
