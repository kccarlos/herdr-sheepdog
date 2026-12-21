import QuartzCore
import SheepdogKit
import UIKit
import XCTest

/// R2 of dev/design/0006-phone-terminal.md, measured on the simulator only:
/// how long the parser takes per herdr frame. The design's pass mark
/// (under 4 ms of main-thread time per frame, on an iPhone 12-class device)
/// needs a device; the headless test prints the simulator's numbers ("R2: …")
/// and fails only far above any budget, so a slow CI machine does not flake.
/// The drawn surface is checked by what it draws, not by how long it takes.
final class TerminalThroughputTests: XCTestCase {
    /// The recorded bursts plus a worst-case synthetic frame: every cell of
    /// a 58×30 screen a different true colour, half of them CJK.
    private func workload() throws -> [(String, [RecordedFrame])] {
        [
            ("burst (seq 1 200000)", try TerminalFixture.frames("burst")),
            ("colour (3000 lines)", try TerminalFixture.frames("colour")),
            ("worst case (every cell recoloured)", [Self.worstCaseFrame(cols: 58, rows: 30)]),
        ]
    }

    func testHeadlessFeedTimePerFrame() throws {
        for (name, frames) in try workload() {
            let grid = TerminalRenderer.makeGrid(cols: frames[0].cols, rows: frames[0].rows)
            let rounds = 50
            var times: [Double] = []
            for _ in 0..<rounds {
                for frame in frames {
                    let t0 = CACurrentMediaTime()
                    grid.feed(frame.bytes)
                    times.append((CACurrentMediaTime() - t0) * 1000)
                }
            }
            let s = Stats(times)
            print(String(format: "R2: headless feed, %@: %d frames, %.0f bytes/frame, p50 %.3f ms, p99 %.3f ms, max %.3f ms",
                         name, times.count, Double(frames.map(\.bytes.count).reduce(0, +)) / Double(frames.count),
                         s.p50, s.p99, s.max))
            XCTAssertLessThan(s.p50, 50, "\(name): parsing one frame should take far less than a display refresh")
        }
    }

    /// A full draw of the surface's view puts every grid row on screen, in
    /// order, and a new frame repaints them: each row is fed a background of
    /// its own, and one pixel column read down the drawn image must show
    /// exactly those colours, top to bottom. It fails if the terminal view
    /// stops following the container's size, if `feed` stops reaching it, or
    /// if a renderer update skips or reorders a row. No timing.
    @MainActor
    func testFullDrawShowsEveryRowAndRepaintsOnFeed() {
        let size = CGSize(width: 402, height: 874)
        // In a shown window: SwiftTerm draws from a snapshot it refreshes on
        // display-link ticks, which it suspends for a view with no window.
        let window = UIWindow(frame: CGRect(origin: .zero, size: size))
        let surface = TerminalRenderer.makeSurface()
        surface.view.frame = window.bounds
        window.addSubview(surface.view)
        window.isHidden = false
        defer { window.isHidden = true }
        surface.view.layoutIfNeeded()
        surface.view.subviews.first?.layoutIfNeeded()
        let rows = TerminalRenderer.geometry(fontSize: surface.fontSize, scale: UIScreen.main.scale).grid(for: size).rows

        let forward = (0..<rows).map(Self.rowColour)
        surface.feed(Self.paintedRows(forward, cols: surface.cols))
        XCTAssertEqual(drawnRows(surface, palette: forward, until: forward), forward, "first frame, \(rows) rows")

        let backward = Array(forward.reversed())
        surface.feed(Self.paintedRows(backward, cols: surface.cols))
        XCTAssertEqual(drawnRows(surface, palette: forward, until: backward), backward, "second frame repaints every row")
    }

    /// Row `r`'s colour: red and green step by 25 per row (100 rows apart),
    /// blue fixed, so neighbours differ by far more than the tolerance and
    /// none is near either theme's background.
    private static func rowColour(_ r: Int) -> [UInt8] {
        [UInt8(10 + (r % 10) * 25), UInt8(10 + (r / 10) * 25), 120]
    }

    /// One synchronized frame: every row filled with spaces on its colour.
    private static func paintedRows(_ colours: [[UInt8]], cols: Int) -> [UInt8] {
        var s = "\u{1b}[?2026h"
        for (row, c) in colours.enumerated() {
            s += "\u{1b}[\(row + 1);1H\u{1b}[48;2;\(c[0]);\(c[1]);\(c[2])m" + String(repeating: " ", count: cols)
        }
        s += "\u{1b}[0m\u{1b}[?2026l"
        return Array(s.utf8)
    }

    /// The rows drawn once the frame has reached SwiftTerm's draw snapshot,
    /// which it refreshes on display-link ticks: the view is drawn again on
    /// every tick until it shows `expected`. A passing run ends at the first
    /// tick that shows the frame; the timeout only bounds a failing run.
    @MainActor
    private func drawnRows(_ surface: SwiftTermSurface, palette: [[UInt8]], until expected: [[UInt8]]) -> [[UInt8]] {
        var drawn = drawnRowColours(surface, palette: palette)
        guard drawn != expected else { return drawn }
        let shown = expectation(description: "the frame is drawn")
        let ticker = FrameTicker { [unowned self] in
            drawn = drawnRowColours(surface, palette: palette)
            guard drawn == expected else { return true }
            shown.fulfill()
            return false
        }
        wait(for: [shown], timeout: 10)
        ticker.stop()
        return drawn
    }

    /// Draws the whole view with `layer.render(in:)` and reads the pixel
    /// column at mid-width from top to bottom: the palette colours it passes
    /// through, one entry per row. Pixels near no palette colour (the
    /// background below the last row, blended edges) are skipped.
    @MainActor
    private func drawnRowColours(_ surface: SwiftTermSurface, palette: [[UInt8]]) -> [[UInt8]] {
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let bounds = surface.view.bounds
        let image = UIGraphicsImageRenderer(bounds: bounds, format: format).image { ctx in
            surface.view.layer.render(in: ctx.cgContext)
        }
        guard let cg = image.cgImage else { return [] }
        let width = cg.width, height = cg.height
        var pixels = [UInt8](repeating: 0, count: width * height * 4)
        let context = CGContext(data: &pixels, width: width, height: height, bitsPerComponent: 8, bytesPerRow: width * 4,
                                space: CGColorSpace(name: CGColorSpace.sRGB)!,
                                bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
        context.draw(cg, in: CGRect(x: 0, y: 0, width: width, height: height))
        // Runs of the same match, so a one-pixel blend at a row edge that
        // happens to land near another palette colour is not read as a row.
        var runs: [(colour: [UInt8]?, length: Int)] = []
        let x = width / 2
        for y in 0..<height {
            let i = (y * width + x) * 4
            let pixel = [pixels[i], pixels[i + 1], pixels[i + 2]]
            let match = palette.first { c in zip(c, pixel).allSatisfy { abs(Int($0) - Int($1)) <= 8 } }
            if let last = runs.last, last.colour == match {
                runs[runs.count - 1].length += 1
            } else {
                runs.append((match, 1))
            }
        }
        var rows: [[UInt8]] = []
        for run in runs where run.length >= 3 {
            if let colour = run.colour, rows.last != colour { rows.append(colour) }
        }
        return rows
    }

    static func worstCaseFrame(cols: Int, rows: Int) -> RecordedFrame {
        var s = "\u{1b}[?2026h\u{1b}[2J"
        for row in 0..<rows {
            s += "\u{1b}[\(row + 1);1H"
            var col = 0
            while col < cols {
                let r = (row * 37 + col * 11) % 256, g = (col * 53) % 256, b = (row * 97) % 256
                s += "\u{1b}[0;38;2;\(r);\(g);\(b);48;2;\(b);\(r);\(g)m"
                if col % 2 == 0, col + 2 <= cols {
                    s += "中"
                    col += 2
                } else {
                    s += "x"
                    col += 1
                }
            }
        }
        s += "\u{1b}[0m\u{1b}[?2026l"
        return RecordedFrame(seq: 1, cols: cols, rows: rows, full: true, bytes: Array(s.utf8))
    }
}

/// Calls `onFrame` on every display refresh until it returns false or
/// `stop()` is called.
@MainActor
private final class FrameTicker: NSObject {
    private var link: CADisplayLink?
    private let onFrame: () -> Bool

    init(_ onFrame: @escaping () -> Bool) {
        self.onFrame = onFrame
        super.init()
        let link = CADisplayLink(target: self, selector: #selector(tick))
        link.add(to: .main, forMode: .common)
        self.link = link
    }

    @objc private func tick() {
        if !onFrame() { stop() }
    }

    func stop() {
        link?.invalidate()
        link = nil
    }
}

private struct Stats {
    let p50: Double
    let p99: Double
    let max: Double

    init(_ values: [Double]) {
        let sorted = values.sorted()
        p50 = sorted[sorted.count / 2]
        p99 = sorted[min(sorted.count - 1, Int(Double(sorted.count) * 0.99))]
        max = sorted.last ?? 0
    }
}
