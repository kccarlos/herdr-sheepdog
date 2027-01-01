import Foundation

// The web address under a tap in the terminal. An agent wrote what is there, so the window shows the
// whole address before anything opens it.

public enum TerminalLink {
    /// One row of the screen.
    public struct Row: Sendable {
        /// One character for each cell that holds one; the end of the row may be left off.
        public var text: String
        /// Each cell's width: 0 for the right half of a wide character.
        public var widths: [Int]
        /// The row goes on from the one above.
        public var wrapped: Bool

        public init(text: String, widths: [Int], wrapped: Bool = false) {
            self.text = text
            self.widths = widths
            self.wrapped = wrapped
        }

        fileprivate var cells: [String] {
            var rest = text.makeIterator()
            return widths.map { width -> String in width == 0 ? "" : rest.next().map { String($0) } ?? " " }
        }
    }

    private static let allowed = #"A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%"#

    private static func isAddress(_ cell: String) -> Bool {
        cell.range(of: "^[\(allowed)]$", options: .regularExpression) != nil
    }

    /// The http or https address at a cell of the screen, or nil. An address that reaches the last
    /// column goes on in the next row: herdr draws a screen cell by cell and marks no row as wrapped.
    public static func url(col: Int, row: Int, in rows: [Row]) -> URL? {
        guard rows.indices.contains(row), rows[row].widths.indices.contains(col) else { return nil }
        func joins(_ above: Int) -> Bool {
            rows[above + 1].wrapped || (rows[above].cells.last.map(isAddress) == true && rows[above + 1].cells.first.map(isAddress) == true)
        }
        var first = row, last = row
        while first > 0, joins(first - 1) { first -= 1 }
        while last < rows.count - 1, joins(last) { last += 1 }
        var text = ""
        var tapped = 0
        for y in first ... last {
            for (x, cell) in rows[y].cells.enumerated() {
                // The right half of a wide character is no address: it needs no offset of its own.
                if y == row, x == col { tapped = text.utf16.count }
                text += cell
            }
        }
        guard let pattern = try? NSRegularExpression(pattern: "https?://[\(allowed)]+", options: .caseInsensitive) else { return nil }
        for match in pattern.matches(in: text, range: NSRange(text.startIndex..., in: text)) {
            guard let range = Range(match.range, in: text) else { continue }
            let address = trimmed(String(text[range]))
            guard NSLocationInRange(tapped, NSRange(location: match.range.location, length: address.utf16.count)) else { continue }
            guard let url = URL(string: address), url.host()?.isEmpty == false else { return nil }
            return url
        }
        return nil
    }

    /// Without the full stop or the bracket of the sentence it stands in.
    private static func trimmed(_ address: String) -> String {
        var address = address
        while let last = address.last {
            let unopened = (last == ")" && address.filter { $0 == "(" }.count < address.filter { $0 == ")" }.count)
                || (last == "]" && address.filter { $0 == "[" }.count < address.filter { $0 == "]" }.count)
            guard ".,;:!?'".contains(last) || unopened else { break }
            address.removeLast()
        }
        return address
    }

    /// An address of the computer the agent runs on, which the phone does not reach by it.
    public static func isLocal(_ url: URL) -> Bool {
        let host = (url.host() ?? "").lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        return host == "localhost" || host.hasSuffix(".localhost") || host == "0.0.0.0" || host == "::1"
            || host.range(of: #"^127(\.[0-9]+){3}$"#, options: .regularExpression) != nil
    }
}
