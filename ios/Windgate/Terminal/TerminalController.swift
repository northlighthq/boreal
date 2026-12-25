import Observation
import UIKit

private struct TextInput: Encodable {
    let id: String
    let text: String
    let mods: Int
}

private struct KeyInput: Encodable {
    let id: String
    let key: String
    let mods: Int
}

private struct SizeInput: Encodable {
    let id: String
    let cols: Int
    let rows: Int
}

private struct PasteInput: Encodable {
    let id: String
    let text: String
    let force: Bool
}

private struct WheelInput: Encodable {
    let id: String
    let lines: Int
    let col: Int
    let row: Int
}

private struct CopyInput: Encodable {
    let id: String
    let fromLine: Int
    let fromCol: Int
    let toLine: Int
    let toCol: Int
}

struct PendingPaste: Identifiable {
    let id = UUID()
    let text: String
    let question: PasteQuestion
}

struct GridPoint: Comparable {
    var line: Int
    var column: Int

    static func < (first: GridPoint, second: GridPoint) -> Bool {
        (first.line, first.column) < (second.line, second.column)
    }
}

@MainActor
@Observable
final class TerminalController {
    let id: String
    var latched: KeyModifiers = []
    var pendingPaste: PendingPaste?
    var keyboardShown = false

    @ObservationIgnored weak var view: TerminalView?
    @ObservationIgnored private(set) var wantsKeyboard = false

    init(id: String) {
        self.id = id
    }

    func type(_ text: String) {
        send("session.text", TextInput(id: id, text: text, mods: takeLatched().rawValue))
    }

    func press(_ key: String, _ modifiers: KeyModifiers = []) {
        send("session.key", KeyInput(id: id, key: key, mods: modifiers.union(takeLatched()).rawValue))
    }

    func type(_ text: String, _ modifiers: KeyModifiers) {
        send("session.text", TextInput(id: id, text: text, mods: modifiers.union(takeLatched()).rawValue))
    }

    func perform(_ action: BarKey.Action) {
        switch action {
        case let .key(key): press(key)
        case let .text(text): type(text)
        case let .latch(modifier): latched.formSymmetricDifference(modifier)
        }
    }

    func resize(columns: Int, rows: Int) {
        try? Core.call("session.resize", SizeInput(id: id, cols: columns, rows: rows))
    }

    func scroll(lines: Int, column: Int, row: Int) {
        try? Core.call("session.wheel", WheelInput(id: id, lines: lines, col: column, row: row))
    }

    func paste() {
        guard let text = UIPasteboard.general.string, !text.isEmpty else { return }
        paste(text, force: false)
    }

    func confirm(_ paste: PendingPaste) {
        self.paste(paste.text, force: true)
    }

    func text(from first: GridPoint, to last: GridPoint) -> String {
        let range = CopyInput(id: id, fromLine: first.line, fromCol: first.column, toLine: last.line, toCol: last.column)
        let copied: CopiedText? = try? Core.get("session.copy", range)
        return copied?.text ?? ""
    }

    func copyScreen() {
        UIPasteboard.general.string = view?.visibleText ?? ""
    }

    func showKeyboard() {
        guard let view, view.window != nil else {
            wantsKeyboard = true
            return
        }

        wantsKeyboard = false
        _ = view.becomeFirstResponder()
    }

    func toggleKeyboard() {
        guard let view else { return }
        _ = view.isFirstResponder ? view.resignFirstResponder() : view.becomeFirstResponder()
    }

    private func paste(_ text: String, force: Bool) {
        view?.scrollToEnd()

        guard let question: PasteQuestion = (try? Core.find("session.paste", PasteInput(id: id, text: text, force: force))) ?? nil else { return }
        pendingPaste = PendingPaste(text: text, question: question)
    }

    private func send(_ method: String, _ input: some Encodable) {
        view?.scrollToEnd()
        try? Core.call(method, input)
    }

    private func takeLatched() -> KeyModifiers {
        defer { latched = [] }
        return latched
    }
}
