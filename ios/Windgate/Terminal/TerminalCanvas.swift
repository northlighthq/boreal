import CoreText
import UIKit

@MainActor
final class TerminalCanvas: UIView {
    static let padding = CGPoint(x: 8, y: 6)

    var frameData: Frame?
    var cache: GlyphCache?
    var selection: ClosedRange<GridPoint>?
    var cursorShape = CursorShape.block
    var cursorHidden = false
    var hasFocus = false
    var firstRow = 0

    var drawsBackground = true {
        didSet { isOpaque = drawsBackground }
    }

    override init(frame: CGRect) {
        super.init(frame: frame)
        isOpaque = true
        isUserInteractionEnabled = false
        contentMode = .redraw
        isAccessibilityElement = true
        accessibilityLabel = "Terminal"
        accessibilityTraits = .updatesFrequently
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) is not used")
    }

    override var accessibilityValue: String? {
        get { frameData?.text }
        set {}
    }

    override func draw(_ rect: CGRect) {
        guard let context = UIGraphicsGetCurrentContext(), let frameData, let cache else { return }

        if drawsBackground {
            context.setFillColor(UIColor(packed: frameData.background).cgColor)
            context.fill(bounds)
        }

        context.translateBy(x: Self.padding.x, y: Self.padding.y - CGFloat(firstRow) * cache.cell.height)

        for row in firstRow..<frameData.rows {
            let cells = frameData.cells(row: row)
            paintFills(cells, row, frameData, cache, context)
            paintSelection(row, frameData, cache, context)
            paintGlyphs(cells, row, cache, context)
            paintLines(cells, row, cache, context)
        }

        paintCursor(frameData, cache, context)
    }

    private func paintFills(_ cells: [Cell], _ row: Int, _ frame: Frame, _ cache: GlyphCache, _ context: CGContext) {
        var start = 0

        while start < cells.count {
            let fill = cells[start].fill
            let end = cells[start...].firstIndex { $0.fill != fill } ?? cells.count

            if fill != frame.background {
                context.setFillColor(UIColor(packed: fill).cgColor)
                context.fill(area(row, start..<end, cache))
            }

            start = end
        }
    }

    private func paintSelection(_ row: Int, _ frame: Frame, _ cache: GlyphCache, _ context: CGContext) {
        let line = frame.topLine + row

        guard let selection, line >= selection.lowerBound.line, line <= selection.upperBound.line else { return }

        let first = line == selection.lowerBound.line ? selection.lowerBound.column : 0
        let last = line == selection.upperBound.line ? selection.upperBound.column : frame.columns - 1

        guard first <= last else { return }

        context.setFillColor(UIColor(packed: frame.selection).cgColor)
        context.fill(area(row, first..<last + 1, cache))
    }

    private func paintGlyphs(_ cells: [Cell], _ row: Int, _ cache: GlyphCache, _ context: CGContext) {
        for (column, cell) in cells.enumerated() where cell.width > 0 && !cell.isBlank {
            paint(cell, UIColor(packed: cell.ink), row, column, cache, context)
        }
    }

    private func paint(_ cell: Cell, _ ink: UIColor, _ row: Int, _ column: Int, _ cache: GlyphCache, _ context: CGContext) {
        guard let glyph = cache.glyph(for: cell) else { return }

        var index = glyph.index
        var origin = CGPoint.zero

        context.saveGState()
        context.setFillColor(ink.cgColor)
        context.translateBy(x: CGFloat(column) * cache.cell.width, y: CGFloat(row) * cache.cell.height + cache.ascent)
        context.scaleBy(x: 1, y: -1)
        context.textMatrix = .identity
        CTFontDrawGlyphs(glyph.font, &index, &origin, 1, context)
        context.restoreGState()
    }

    private func paintLines(_ cells: [Cell], _ row: Int, _ cache: GlyphCache, _ context: CGContext) {
        let top = CGFloat(row) * cache.cell.height

        for (column, cell) in cells.enumerated() where !cell.style.isDisjoint(with: [.anyUnderline, .strike]) {
            let left = CGFloat(column) * cache.cell.width
            context.setFillColor(UIColor(packed: cell.ink).cgColor)

            if !cell.style.isDisjoint(with: .anyUnderline) {
                context.fill(CGRect(x: left, y: top + cache.ascent + 2, width: cache.cell.width, height: 1))
            }

            if cell.style.contains(.doubleUnderline) {
                context.fill(CGRect(x: left, y: top + cache.ascent + 4, width: cache.cell.width, height: 1))
            }

            if cell.style.contains(.strike) {
                context.fill(CGRect(x: left, y: top + cache.cell.height / 2, width: cache.cell.width, height: 1))
            }
        }
    }

    private func paintCursor(_ frame: Frame, _ cache: GlyphCache, _ context: CGContext) {
        guard frame.cursorVisible, frame.offset == 0, frame.cursorRow < frame.rows, frame.cursorColumn < frame.columns else { return }

        let cell = frame.cells(row: frame.cursorRow)[frame.cursorColumn]
        let width = max(Int(cell.width), 1)
        let box = area(frame.cursorRow, frame.cursorColumn..<frame.cursorColumn + width, cache)
        let tint = UIColor(packed: frame.cursor)

        guard hasFocus else {
            context.setStrokeColor(tint.cgColor)
            context.stroke(box.insetBy(dx: 0.5, dy: 0.5), width: 1)
            return
        }

        guard !cursorHidden else { return }

        context.setFillColor(tint.cgColor)

        switch frame.cursorCustom ? frame.cursorShape : cursorShape {
        case .bar:
            context.fill(CGRect(x: box.minX, y: box.minY, width: 2, height: box.height))
        case .underline:
            context.fill(CGRect(x: box.minX, y: box.maxY - 2, width: box.width, height: 2))
        case .block:
            context.fill(box)

            if !cell.isBlank {
                paint(cell, UIColor(packed: frame.cursorText), frame.cursorRow, frame.cursorColumn, cache, context)
            }
        }
    }

    private func area(_ row: Int, _ columns: Range<Int>, _ cache: GlyphCache) -> CGRect {
        CGRect(
            x: CGFloat(columns.lowerBound) * cache.cell.width,
            y: CGFloat(row) * cache.cell.height,
            width: CGFloat(columns.count) * cache.cell.width,
            height: cache.cell.height
        )
    }
}
