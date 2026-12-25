import Foundation

struct CellStyle: OptionSet, Hashable, Sendable {
    let rawValue: UInt16

    static let bold = CellStyle(rawValue: 1 << 0)
    static let faint = CellStyle(rawValue: 1 << 1)
    static let italic = CellStyle(rawValue: 1 << 2)
    static let underline = CellStyle(rawValue: 1 << 3)
    static let strike = CellStyle(rawValue: 1 << 7)
    static let doubleUnderline = CellStyle(rawValue: 1 << 8)
    static let curlyUnderline = CellStyle(rawValue: 1 << 9)
    static let anyUnderline: CellStyle = [.underline, .doubleUnderline, .curlyUnderline]
}

struct Cell: Sendable {
    let rune: UInt32
    let ink: UInt32
    let fill: UInt32
    let style: CellStyle
    let width: UInt8

    var character: Character? {
        guard rune > 0, let scalar = Unicode.Scalar(rune) else { return nil }
        return Character(scalar)
    }

    var isBlank: Bool {
        rune == 0 || rune == 32
    }
}

struct Frame: Sendable {
    private struct Flags: OptionSet {
        let rawValue: UInt32

        static let cursorVisible = Flags(rawValue: 1 << 0)
        static let altScreen = Flags(rawValue: 1 << 1)
        static let mouse = Flags(rawValue: 1 << 2)
        static let cursorBlink = Flags(rawValue: 1 << 3)
        static let cursorCustom = Flags(rawValue: 1 << 4)
    }

    private static let headerWords = 16
    private static let cellBytes = 16

    let columns: Int
    let rows: Int
    let cursorColumn: Int
    let cursorRow: Int
    let cursorShape: CursorShape
    let scrollback: Int
    let offset: Int
    let topLine: Int
    let foreground: UInt32
    let background: UInt32
    let cursor: UInt32
    let cursorText: UInt32
    let selection: UInt32
    private let flags: Flags
    private let data: Data

    var cursorVisible: Bool { flags.contains(.cursorVisible) }
    var cursorBlink: Bool { flags.contains(.cursorBlink) }
    var cursorCustom: Bool { flags.contains(.cursorCustom) }
    var handlesScrolling: Bool { flags.contains(.altScreen) || flags.contains(.mouse) }

    init?(_ data: Data) {
        guard data.count >= Self.headerWords * 4 else { return nil }

        let words = data.withUnsafeBytes { bytes in
            (0..<Self.headerWords).map { UInt32(littleEndian: bytes.loadUnaligned(fromByteOffset: $0 * 4, as: UInt32.self)) }
        }

        columns = Int(words[0])
        rows = Int(words[1])

        guard data.count == Self.headerWords * 4 + columns * rows * Self.cellBytes else { return nil }

        cursorColumn = Int(Int32(bitPattern: words[2]))
        cursorRow = Int(Int32(bitPattern: words[3]))
        cursorShape = [.block, .underline, .bar][min(Int(words[4]), 2)]
        flags = Flags(rawValue: words[5])
        scrollback = Int(words[6])
        offset = Int(words[7])
        topLine = Int(Int32(bitPattern: words[8]))
        foreground = words[9]
        background = words[10]
        cursor = words[11]
        cursorText = words[12]
        selection = words[13]
        self.data = data
    }

    func cells(row: Int) -> [Cell] {
        data.withUnsafeBytes { bytes in
            (0..<columns).map { column in
                let start = Self.headerWords * 4 + (row * columns + column) * Self.cellBytes

                return Cell(
                    rune: UInt32(littleEndian: bytes.loadUnaligned(fromByteOffset: start, as: UInt32.self)),
                    ink: UInt32(littleEndian: bytes.loadUnaligned(fromByteOffset: start + 4, as: UInt32.self)),
                    fill: UInt32(littleEndian: bytes.loadUnaligned(fromByteOffset: start + 8, as: UInt32.self)),
                    style: CellStyle(rawValue: UInt16(littleEndian: bytes.loadUnaligned(fromByteOffset: start + 12, as: UInt16.self))),
                    width: bytes[start + 14]
                )
            }
        }
    }

    func text(row: Int) -> String {
        let line = cells(row: row).filter { $0.width > 0 }.map { $0.character ?? " " }
        return String(line).replacingOccurrences(of: "\\s+$", with: "", options: .regularExpression)
    }

    var text: String {
        (0..<rows).map(text(row:)).joined(separator: "\n").trimmingCharacters(in: .newlines)
    }

    var lastUsedRow: Int {
        let written = (0..<rows).last { row in cells(row: row).contains { !$0.isBlank } } ?? 0
        return min(max(written, cursorRow), rows - 1)
    }

    func word(row: Int, column: Int) -> ClosedRange<Int> {
        let line = cells(row: row)

        guard line.indices.contains(column), !line[column].isBlank else { return column...column }

        var first = column
        var last = column

        while first > 0, !line[first - 1].isBlank { first -= 1 }
        while last < line.count - 1, !line[last + 1].isBlank { last += 1 }

        return first...last
    }
}
