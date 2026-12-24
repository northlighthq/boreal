import CoreText
import UIKit

struct Glyph {
    let font: CTFont
    let index: CGGlyph
}

@MainActor
final class GlyphCache {
    private struct Key: Hashable {
        let rune: UInt32
        let style: UInt16
    }

    private static let names: [CellStyle: String] = [
        []: "JetBrainsMono-Regular",
        .bold: "JetBrainsMono-Bold",
        .italic: "JetBrainsMono-Italic",
        [.bold, .italic]: "JetBrainsMono-BoldItalic",
    ]

    let cell: CGSize
    let ascent: CGFloat

    private let fonts: [CellStyle: CTFont]
    private var glyphs: [Key: Glyph?] = [:]

    init(size: CGFloat, scale: CGFloat) {
        fonts = Self.names.mapValues { name in
            CTFontCreateWithName(name as CFString, size, nil)
        }

        let regular = fonts[[]] ?? CTFontCreateWithName("Menlo-Regular" as CFString, size, nil)
        var letter: UniChar = 77
        var index: CGGlyph = 0
        CTFontGetGlyphsForCharacters(regular, &letter, &index, 1)

        let advance = CTFontGetAdvancesForGlyphs(regular, .horizontal, &index, nil, 1)
        ascent = ceil(CTFontGetAscent(regular))
        cell = CGSize(width: max((advance * scale).rounded() / scale, 1), height: max(ascent + ceil(CTFontGetDescent(regular)), 1))
    }

    func glyph(for cell: Cell) -> Glyph? {
        let style = cell.style.intersection([.bold, .italic])
        let key = Key(rune: cell.rune, style: style.rawValue)

        if let known = glyphs[key] {
            return known
        }

        let found = find(cell.rune, style)
        glyphs[key] = .some(found)
        return found
    }

    private func find(_ rune: UInt32, _ style: CellStyle) -> Glyph? {
        guard let font = fonts[style], let scalar = Unicode.Scalar(rune) else { return nil }

        let text = String(Character(scalar))
        let units = Array(text.utf16)

        if let index = Self.index(of: units, in: font) {
            return Glyph(font: font, index: index)
        }

        let substitute = CTFontCreateForString(font, text as CFString, CFRange(location: 0, length: units.count))
        return Self.index(of: units, in: substitute).map { Glyph(font: substitute, index: $0) }
    }

    private static func index(of units: [UniChar], in font: CTFont) -> CGGlyph? {
        var indexes = [CGGlyph](repeating: 0, count: units.count)
        CTFontGetGlyphsForCharacters(font, units, &indexes, units.count)
        return indexes.first { $0 != 0 }
    }
}
